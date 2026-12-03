package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"devflow/server/internal/store"
)

// Task 8：建项目 → owner 角色 + 默认状态播种
func TestCreateProjectSeedsStatuses(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "owner1")
	pid := createProjectByName(t, r, tok, "项目A")
	w := do(t, r, "GET", fmt.Sprintf("/api/projects/%d/statuses", pid), nil, tok)
	var statuses []struct {
		Name   string `json:"name"`
		IsDone bool   `json:"is_done"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &statuses)
	if len(statuses) != 4 || statuses[3].Name != "完成" || !statuses[3].IsDone {
		t.Fatalf("default statuses not seeded: %s", w.Body.String())
	}
	// 我的项目列表角色 = owner
	w = do(t, r, "GET", "/api/projects", nil, tok)
	var ps []struct {
		Role string `json:"role"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &ps)
	if len(ps) != 1 || ps[0].Role != "owner" {
		t.Fatalf("role: %s", w.Body.String())
	}
}

// Task 8 权限矩阵：member 改名 403；owner 提拔 admin 后 admin 可改名；admin 任免 admin 403
func TestProjectRoleMatrix(t *testing.T) {
	r, st, fm := newTestServer(t)
	ownerTok := registerAndLogin(t, r, fm, "boss")
	adminTok := registerAndLogin(t, r, fm, "lieutenant")
	memberTok := registerAndLogin(t, r, fm, "soldier")
	outsideTok := registerAndLogin(t, r, fm, "outsider")
	pid := createProjectByName(t, r, ownerTok, "舰队")
	addMemberDirect(t, st, pid, "lieutenant", "admin")
	addMemberDirect(t, st, pid, "soldier", "member")

	// member 改名 → 403
	if w := do(t, r, "PATCH", fmt.Sprintf("/api/projects/%d", pid), map[string]string{"name": "x"}, memberTok); w.Code != 403 {
		t.Fatalf("member rename: got %d", w.Code)
	}
	// admin 改名 → 403（spec：编辑项目名仅 owner）
	if w := do(t, r, "PATCH", fmt.Sprintf("/api/projects/%d", pid), map[string]string{"name": "x"}, adminTok); w.Code != 403 {
		t.Fatalf("admin rename: got %d", w.Code)
	}
	// owner 改名 → 204
	if w := do(t, r, "PATCH", fmt.Sprintf("/api/projects/%d", pid), map[string]string{"name": "新名"}, ownerTok); w.Code != 204 {
		t.Fatalf("owner rename: got %d %s", w.Code, w.Body.String())
	}
	// admin 任免 admin → 403（owner only）
	bossID := userIDOf(t, st, "boss")
	ltID := userIDOf(t, st, "lieutenant")
	if w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/members/%d", pid, ltID), map[string]string{"role": "admin"}, adminTok); w.Code != 403 {
		t.Fatalf("admin appoint admin: got %d", w.Code)
	}
	// owner 把 soldier 提成 admin → 204
	sdID := userIDOf(t, st, "soldier")
	if w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/members/%d", pid, sdID), map[string]string{"role": "admin"}, ownerTok); w.Code != 204 {
		t.Fatalf("owner promote: got %d %s", w.Code, w.Body.String())
	}
	// owner 不能动自己的角色
	if w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/members/%d", pid, bossID), map[string]string{"role": "member"}, ownerTok); w.Code != 403 {
		t.Fatalf("owner self role change: got %d", w.Code)
	}
	// admin 移除 owner → 403
	if w := do(t, r, "DELETE", fmt.Sprintf("/api/projects/%d/members/%d", pid, bossID), nil, adminTok); w.Code != 403 {
		t.Fatalf("admin removes owner: got %d", w.Code)
	}
	// admin 移除自己 → 403
	if w := do(t, r, "DELETE", fmt.Sprintf("/api/projects/%d/members/%d", pid, ltID), nil, adminTok); w.Code != 403 {
		t.Fatalf("admin removes self: got %d", w.Code)
	}
	// admin 移除普通成员 → 204
	m2Tok := registerAndLogin(t, r, fm, "rookie")
	addMemberDirect(t, st, pid, "rookie", "member")
	rkID := userIDOf(t, st, "rookie")
	if w := do(t, r, "DELETE", fmt.Sprintf("/api/projects/%d/members/%d", pid, rkID), nil, adminTok); w.Code != 204 {
		t.Fatalf("admin removes member: got %d %s", w.Code, w.Body.String())
	}
	// 名下有任务的成员不能移除；改派后才能移除
	registerAndLogin(t, r, fm, "porter")
	addMemberDirect(t, st, pid, "porter", "member")
	pfID := userIDOf(t, st, "porter")
	s1 := firstStatusID(t, r, ownerTok, pid)
	tk := mustCreateTask(t, r, ownerTok, pid, s1, pfID, "porter 的卡")
	if w := do(t, r, "DELETE", fmt.Sprintf("/api/projects/%d/members/%d", pid, pfID), nil, ownerTok); w.Code != 409 {
		t.Fatalf("remove member with tasks: got %d %s", w.Code, w.Body.String())
	}
	if w := do(t, r, "PATCH", fmt.Sprintf("/api/tasks/%d", tk), map[string]any{"assignee_id": bossID}, ownerTok); w.Code != 200 {
		t.Fatalf("reassign porters task: got %d %s", w.Code, w.Body.String())
	}
	if w := do(t, r, "DELETE", fmt.Sprintf("/api/projects/%d/members/%d", pid, pfID), nil, ownerTok); w.Code != 204 {
		t.Fatalf("remove after reassign: got %d %s", w.Code, w.Body.String())
	}

	// 非成员 404（不暴露存在性）
	if w := do(t, r, "GET", fmt.Sprintf("/api/projects/%d/members", pid), nil, outsideTok); w.Code != 404 {
		t.Fatalf("outsider list members: got %d", w.Code)
	}
	// 被移除者再访问 → 404
	if w := do(t, r, "GET", fmt.Sprintf("/api/projects/%d/members", pid), nil, m2Tok); w.Code != 404 {
		t.Fatalf("removed member still has access: got %d", w.Code)
	}
	// owner 删除项目 → 204
	if w := do(t, r, "DELETE", fmt.Sprintf("/api/projects/%d", pid), nil, ownerTok); w.Code != 204 {
		t.Fatalf("owner delete project: got %d %s", w.Code, w.Body.String())
	}
}

func userIDOf(t *testing.T, st *store.Store, name string) int64 {
	t.Helper()
	u, err := st.UserByEmailOrAccount(name)
	if err != nil || u == nil {
		t.Fatalf("find user %s: %v", name, err)
	}
	return u.ID
}
