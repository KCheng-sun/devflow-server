package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Task 9：完整邀请流 + 一次性 + 落地页
func TestInviteFlow(t *testing.T) {
	r, st, fm := newTestServer(t)
	ownerTok := registerAndLogin(t, r, fm, "captain")
	pid := createProjectByName(t, r, ownerTok, "远征队")

	w := do(t, r, "POST", fmt.Sprintf("/api/projects/%d/invites", pid), nil, ownerTok)
	if w.Code != 201 {
		t.Fatalf("create invite: %d %s", w.Code, w.Body.String())
	}
	var inv struct {
		URL       string `json:"url"`
		ExpiresAt string `json:"expires_at"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &inv)
	if !strings.HasPrefix(inv.URL, "http://test.local/join/") || inv.ExpiresAt == "" {
		t.Fatalf("invite shape: %s", w.Body.String())
	}
	token := strings.TrimPrefix(inv.URL, "http://test.local/join/")

	// 落地页（公开，含项目名）
	w = do(t, r, "GET", "/join/"+token, nil, "")
	if !strings.Contains(w.Body.String(), "远征队") {
		t.Fatalf("landing page: %s", w.Body.String())
	}

	// 第二用户凭 token 加入 → member
	newbieTok := registerAndLogin(t, r, fm, "newbie")
	w = do(t, r, "POST", "/api/join/"+token, nil, newbieTok)
	if w.Code != 204 {
		t.Fatalf("join: %d %s", w.Code, w.Body.String())
	}
	if role, ok := st.MemberRole(pid, userIDOf(t, st, "newbie")); !ok || role != "member" {
		t.Fatalf("joined role: %s %v", role, ok)
	}

	// Review Focus 2：同 token 再用 → 410
	w = do(t, r, "POST", "/api/join/"+token, nil, registerAndLogin(t, r, fm, "another"))
	if w.Code != 410 {
		t.Fatalf("reuse invite: got %d %s", w.Code, w.Body.String())
	}
}

// member 生成邀请 → 403
func TestInviteRequiresAdmin(t *testing.T) {
	r, st, fm := newTestServer(t)
	ownerTok := registerAndLogin(t, r, fm, "chief")
	memberTok := registerAndLogin(t, r, fm, "tribe")
	pid := createProjectByName(t, r, ownerTok, "部落")
	addMemberDirect(t, st, pid, "tribe", "member")
	w := do(t, r, "POST", fmt.Sprintf("/api/projects/%d/invites", pid), nil, memberTok)
	if w.Code != 403 {
		t.Fatalf("member invite: got %d", w.Code)
	}
}

// 注册带邀请码：直接入项目
func TestRegisterWithInviteToken(t *testing.T) {
	r, st, fm := newTestServer(t)
	ownerTok := registerAndLogin(t, r, fm, "skipper")
	pid := createProjectByName(t, r, ownerTok, "夜航船")
	w := do(t, r, "POST", fmt.Sprintf("/api/projects/%d/invites", pid), nil, ownerTok)
	var inv struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &inv)
	token := strings.TrimPrefix(inv.URL, "http://test.local/join/")

	w = do(t, r, "POST", "/api/auth/register", map[string]string{
		"username": "stowaway", "email": "stowaway@t.cn", "password": "pass12345", "invite_token": token,
	}, "")
	if w.Code != 201 {
		t.Fatalf("register with invite: %d %s", w.Code, w.Body.String())
	}
	if role, ok := st.MemberRole(pid, userIDOf(t, st, "stowaway")); !ok || role != "member" {
		t.Fatalf("auto-joined role: %s %v", role, ok)
	}
}
