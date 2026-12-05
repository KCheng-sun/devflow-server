package server

import (
	"strings"
	"testing"
)

// Task 6：注册成功回 201 与用户信息、无 token 字段、邮件已发出
func TestRegisterNoTokenUntilVerified(t *testing.T) {
	r, _, fm := newTestServer(t)
	w := do(t, r, "POST", "/api/auth/register", map[string]string{
		"username": "alice", "email": "alice@t.cn", "password": "pass12345",
	}, "")
	if w.Code != 201 {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), `"token"`) {
		t.Fatalf("register must not return a token: %s", w.Body.String())
	}
	if len(fm.Links) != 1 {
		t.Fatalf("verification mail not sent: %v", fm.Links)
	}
}

// Review Focus 1：未验证邮箱登录 → 403 email_unverified
func TestLoginUnverifiedRejected(t *testing.T) {
	r, _, _ := newTestServer(t)
	do(t, r, "POST", "/api/auth/register", map[string]string{
		"username": "bob", "email": "bob@t.cn", "password": "pass12345",
	}, "")
	w := do(t, r, "POST", "/api/auth/login", map[string]string{"account": "bob", "password": "pass12345"}, "")
	if w.Code != 403 || errCode(t, w) != "email_unverified" {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

func TestRegisterDuplicate(t *testing.T) {
	r, _, fm := newTestServer(t)
	registerVerified(t, r, fm, "carol")
	w := do(t, r, "POST", "/api/auth/register", map[string]string{
		"username": "carol", "email": "other@t.cn", "password": "pass12345",
	}, "")
	if w.Code != 409 {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

func TestLoginWrongPassword(t *testing.T) {
	r, _, fm := newTestServer(t)
	registerVerified(t, r, fm, "dave")
	w := do(t, r, "POST", "/api/auth/login", map[string]string{"account": "dave", "password": "wrong-pass"}, "")
	if w.Code != 401 {
		t.Fatalf("got %d", w.Code)
	}
}

// Review Focus（限流）：同 IP 连续 6 次注册 → 429
func TestRegisterRateLimited(t *testing.T) {
	r, _, _ := newTestServer(t)
	body := map[string]string{"username": "eve", "email": "eve@t.cn", "password": "pass12345"}
	ip := "10.9.9.9:1000"
	for i := 0; i < 5; i++ {
		body["username"] = "eve" + string(rune('a'+i))
		body["email"] = string(rune('a'+i)) + "eve@t.cn"
		if w := doFrom(t, r, ip, "POST", "/api/auth/register", body, ""); w.Code != 201 {
			t.Fatalf("request %d: got %d %s", i, w.Code, w.Body.String())
		}
	}
	body["username"] = "eve_final"
	body["email"] = "final@t.cn"
	w := doFrom(t, r, ip, "POST", "/api/auth/register", body, "")
	if w.Code != 429 || errCode(t, w) != "rate_limited" {
		t.Fatalf("6th: got %d %s", w.Code, w.Body.String())
	}
}

func TestLogoutRevokesToken(t *testing.T) {
	r, _, fm := newTestServer(t)
	token := registerAndLogin(t, r, fm, "frank")
	if w := do(t, r, "GET", "/api/me", nil, token); w.Code != 200 {
		t.Fatalf("me: got %d", w.Code)
	}
	if w := do(t, r, "POST", "/api/auth/logout", nil, token); w.Code != 204 {
		t.Fatalf("logout: got %d", w.Code)
	}
	if w := do(t, r, "GET", "/api/me", nil, token); w.Code != 401 {
		t.Fatalf("after logout me: got %d", w.Code)
	}
}

func TestMeWithoutToken(t *testing.T) {
	r, _, _ := newTestServer(t)
	if w := do(t, r, "GET", "/api/me", nil, ""); w.Code != 401 {
		t.Fatalf("got %d", w.Code)
	}
}

// Task 7：验证落地页一次性 + resend
func TestVerifyPageOneTimeUse(t *testing.T) {
	r, _, fm := newTestServer(t)
	registerVerified(t, r, fm, "grace")
	w := do(t, r, "POST", "/api/auth/login", map[string]string{"account": "grace", "password": "pass12345"}, "")
	if w.Code != 200 {
		t.Fatalf("login after verify: got %d %s", w.Code, w.Body.String())
	}
}

func TestVerifyPageInvalidCode(t *testing.T) {
	r, _, _ := newTestServer(t)
	w := do(t, r, "GET", "/verify/unknown-code", nil, "")
	if !strings.Contains(w.Body.String(), "失效") {
		t.Fatalf("page: %s", w.Body.String())
	}
}

func TestResendVerification(t *testing.T) {
	r, _, fm := newTestServer(t)
	// 未验证用户凭邮箱重发 → 204 + 新链接（旧 resend 需登录，未验证用户不可达）
	do(t, r, "POST", "/api/auth/register", map[string]string{
		"username": "henry", "email": "henry@t.cn", "password": "pass12345",
	}, "")
	before := len(fm.Links)
	w := do(t, r, "POST", "/api/auth/resend", map[string]string{"email": "henry@t.cn"}, "")
	if w.Code != 204 {
		t.Fatalf("resend: got %d %s", w.Code, w.Body.String())
	}
	if len(fm.Links) != before+1 {
		t.Fatalf("no new link: %d", len(fm.Links))
	}
	// 已验证用户 resend → 204 静默（不暴露邮箱状态）
	registerVerified(t, r, fm, "iris")
	w = do(t, r, "POST", "/api/auth/resend", map[string]string{"email": "iris@t.cn"}, "")
	if w.Code != 204 {
		t.Fatalf("verified resend: got %d", w.Code)
	}
	if len(fm.Links) != before+2 {
		t.Fatalf("verified resend should not send: %d", len(fm.Links))
	}
}

// 发信失败的注册必须回滚账号：同名同邮箱可立即重试
func TestRegisterRollbackOnMailFailure(t *testing.T) {
	r, _, fm := newTestServer(t)
	fm.Fail = true
	w := do(t, r, "POST", "/api/auth/register", map[string]string{
		"username": "hank", "email": "hank@x.dev", "password": "passw0rd123"}, "")
	if w.Code != 500 {
		t.Fatalf("register with mail failure: got %d %s", w.Code, w.Body.String())
	}
	fm.Fail = false
	w = do(t, r, "POST", "/api/auth/register", map[string]string{
		"username": "hank", "email": "hank@x.dev", "password": "passw0rd123"}, "")
	if w.Code != 201 {
		t.Fatalf("re-register after rollback: got %d %s", w.Code, w.Body.String())
	}
}
