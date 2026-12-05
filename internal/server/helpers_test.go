package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"devflow/server/internal/store"
)

// FakeMailer 记录发出的验证链接
type FakeMailer struct {
	mu     sync.Mutex
	Links  []string
	Emails []string
	Fail   bool // 置 true 模拟发信失败
}

func (f *FakeMailer) SendVerification(email, link string) error {
	f.mu.Lock()
	f.Links = append(f.Links, link)
	f.Emails = append(f.Emails, email)
	f.mu.Unlock()
	if f.Fail {
		return errors.New("smtp boom")
	}
	return nil
}

func (f *FakeMailer) lastCode() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.Links) == 0 {
		return ""
	}
	parts := strings.Split(f.Links[len(f.Links)-1], "/verify/")
	return parts[len(parts)-1]
}

var testIPCounter int

// newTestServer 内存库 + FakeMailer 的完整路由
func newTestServer(t *testing.T) (*chi.Mux, *store.Store, *FakeMailer) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	fm := &FakeMailer{}
	r := New(Config{Store: st, Mailer: fm, BaseURL: "http://test.local"})
	return r, st, fm
}

// do 发请求；ip 为空时自动分配唯一 IP（避免限流串扰测试）
func do(t *testing.T, r *chi.Mux, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	testIPCounter++
	return doFrom(t, r, fmt.Sprintf("10.1.%d.%d:1234", testIPCounter/250, testIPCounter%250), method, path, body, token)
}

func doFrom(t *testing.T, r *chi.Mux, ip, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = ip
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// registerVerified 注册 + 完成邮箱验证，返回用户名
func registerVerified(t *testing.T, r *chi.Mux, fm *FakeMailer, username string) {
	t.Helper()
	w := do(t, r, "POST", "/api/auth/register", map[string]string{
		"username": username, "email": username + "@t.cn", "password": "pass12345",
	}, "")
	if w.Code != 201 {
		t.Fatalf("register %s: got %d %s", username, w.Code, w.Body.String())
	}
	code := fm.lastCode()
	if code == "" {
		t.Fatalf("no verification link sent")
	}
	w = do(t, r, "GET", "/verify/"+code, nil, "")
	if !strings.Contains(w.Body.String(), "验证成功") {
		t.Fatalf("verify page: %s", w.Body.String())
	}
}

// registerAndLogin 注册 + 验证 + 登录，返回 token
func registerAndLogin(t *testing.T, r *chi.Mux, fm *FakeMailer, username string) string {
	t.Helper()
	registerVerified(t, r, fm, username)
	return login(t, r, username, "pass12345")
}

func login(t *testing.T, r *chi.Mux, account, password string) string {
	t.Helper()
	w := do(t, r, "POST", "/api/auth/login", map[string]string{"account": account, "password": password}, "")
	if w.Code != 200 {
		t.Fatalf("login %s: got %d %s", account, w.Code, w.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.Token
}

// createProjectByName 建项目并返回 id
func createProjectByName(t *testing.T, r *chi.Mux, token, name string) int64 {
	t.Helper()
	w := do(t, r, "POST", "/api/projects", map[string]string{"name": name}, token)
	if w.Code != 201 {
		t.Fatalf("create project: got %d %s", w.Code, w.Body.String())
	}
	var out struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.ID
}

// addMemberViaInvite owner 生成邀请，目标用户凭 token 加入
func addMemberViaInvite(t *testing.T, r *chi.Mux, ownerToken, memberToken string) {
	t.Helper()
	pid := createProjectByName(t, r, ownerToken, "p-"+fmt.Sprint(testIPCounter))
	w := do(t, r, "POST", fmt.Sprintf("/api/projects/%d/invites", pid), nil, ownerToken)
	if w.Code != 201 {
		t.Fatalf("create invite: %d %s", w.Code, w.Body.String())
	}
	var inv struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &inv)
	token := strings.TrimPrefix(inv.URL, "http://test.local/join/")
	w = do(t, r, "POST", "/api/join/"+token, nil, memberToken)
	if w.Code != 204 {
		t.Fatalf("join: %d %s", w.Code, w.Body.String())
	}
}

// addMemberDirect 直接走 store 加成员（避开邀请流程的测试捷径）
func addMemberDirect(t *testing.T, st *store.Store, pid int64, username string, role string) {
	t.Helper()
	u, err := st.UserByEmailOrAccount(username)
	if err != nil || u == nil {
		t.Fatalf("find user %s: %v", username, err)
	}
	if err := st.AddMember(pid, u.ID, role); err != nil {
		t.Fatalf("add member: %v", err)
	}
}

// mustCreateTask 建卡（assignee 0 = 自己）
func mustCreateTask(t *testing.T, r *chi.Mux, token string, pid, statusID, assignee int64, title string) int64 {
	t.Helper()
	body := map[string]any{"title": title, "status_id": statusID, "assignee_id": assignee}
	w := do(t, r, "POST", fmt.Sprintf("/api/projects/%d/tasks", pid), body, token)
	if w.Code != 201 {
		t.Fatalf("create task: got %d %s", w.Code, w.Body.String())
	}
	var out struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out.ID
}

// firstStatusID 取项目第一个状态 id
func firstStatusID(t *testing.T, r *chi.Mux, token string, pid int64) int64 {
	t.Helper()
	w := do(t, r, "GET", fmt.Sprintf("/api/projects/%d/statuses", pid), nil, token)
	if w.Code != 200 {
		t.Fatalf("list statuses: %d", w.Code)
	}
	var out []struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if len(out) == 0 {
		t.Fatal("no statuses")
	}
	return out[0].ID
}

func errCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var e struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	return e.Code
}

// ---------- 小工具 ----------

// statusIDAt 从 GET /statuses 的 map 列表里取第 i 个 id
func statusIDAt(sts []map[string]any, i int) int64 {
	return int64(sts[i]["id"].(float64))
}

func statusesOf(t *testing.T, r *chi.Mux, tok string, pid int64) []map[string]any {
	t.Helper()
	w := do(t, r, "GET", fmt.Sprintf("/api/projects/%d/statuses", pid), nil, tok)
	if w.Code != 200 {
		t.Fatalf("statuses: %d %s", w.Code, w.Body.String())
	}
	var out []map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func tasksOf(t *testing.T, r *chi.Mux, tok string, pid int64) []map[string]any {
	t.Helper()
	w := do(t, r, "GET", fmt.Sprintf("/api/projects/%d/tasks?scope=all", pid), nil, tok)
	if w.Code != 200 {
		t.Fatalf("tasks: %d %s", w.Code, w.Body.String())
	}
	var out []map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func myTasksOf(t *testing.T, r *chi.Mux, tok string) []map[string]any {
	t.Helper()
	w := do(t, r, "GET", "/api/me/tasks", nil, tok)
	if w.Code != 200 {
		t.Fatalf("my tasks: %d %s", w.Code, w.Body.String())
	}
	var out []map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func buildStatusInputs(sts []map[string]any, mod func(i int, in map[string]any)) []map[string]any {
	idToKey := map[string]string{}
	for i, s := range sts {
		idToKey[fmt.Sprintf("%v", s["id"])] = fmt.Sprintf("k%d", i)
	}
	inputs := make([]map[string]any, len(sts))
	for i, s := range sts {
		var next []string
		if an, ok := s["allowed_next"].([]any); ok {
			for _, v := range an {
				if k, ok2 := idToKey[fmt.Sprintf("%v", v)]; ok2 {
					next = append(next, k)
				}
			}
		}
		in := map[string]any{
			"key": fmt.Sprintf("k%d", i), "id": int64(s["id"].(float64)),
			"name": s["name"], "position": int64(s["position"].(float64)),
			"color": s["color"], "is_done": s["is_done"],
			"progress_enabled": s["progress_enabled"], "allowed_next": next,
		}
		mod(i, in)
		inputs[i] = in
	}
	return inputs
}
