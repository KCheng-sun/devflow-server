package store

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func tokenSha(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Task 2：11 张表全部存在 + 重复 Open 幂等
func TestSchemaTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()
	// 再开一次同库（迁移幂等）
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()

	want := []string{
		"users", "sessions", "verify_codes", "projects", "members",
		"invites", "statuses", "tasks", "task_events", "reminders", "user_settings",
	}
	for _, table := range want {
		var name string
		err := s.db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
		if err != nil {
			t.Fatalf("table %s missing: %v", table, err)
		}
	}
}

// 外键约束开着：坏 status_id 插任务必须失败
func TestForeignKeysEnforced(t *testing.T) {
	s := openTestStore(t)
	uid, err := s.CreateUser("fkuser", "fk@t.cn", "scrypt$N$r$p$s$h")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	pinfo, err := s.CreateProject(uid, "FK")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	_ = pinfo
	_, err = s.db.Exec(`INSERT INTO tasks (project_id, status_id, assignee_id, created_by, title, position, progress, created_at, updated_at)
		VALUES (1, 999, ?, ?, 'x', 1, 0, ?, ?)`, uid, uid, nowISO(), nowISO())
	if err == nil {
		t.Fatal("expected FK violation for bad status_id")
	}
}

// Task 5：用户重复（用户名/邮箱）→ ErrDuplicate
func TestUserDuplicate(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.CreateUser("dup", "dup@t.cn", "h1"); err != nil {
		t.Fatalf("first: %v", err)
	}
	if _, err := s.CreateUser("dup", "other@t.cn", "h2"); err != ErrDuplicate {
		t.Fatalf("same username: %v", err)
	}
	if _, err := s.CreateUser("other", "dup@t.cn", "h3"); err != ErrDuplicate {
		t.Fatalf("same email: %v", err)
	}
}

// Task 5：会话过期/吊销后失效
func TestSessionExpiryAndRevoke(t *testing.T) {
	s := openTestStore(t)
	uid, _ := s.CreateUser("sess", "sess@t.cn", "h")
	token, _ := s.CreateSession(uid)
	if _, err := s.SessionUser(tokenSha(token)); err != nil {
		t.Fatalf("valid session: %v", err)
	}
	// 造一条过期会话（expires_at 已过）
	if _, err := s.db.Exec(`INSERT INTO sessions (token_hash, user_id, expires_at, created_at)
		VALUES (?, ?, '2000-01-01T00:00:00Z', '2000-01-01T00:00:00Z')`, tokenSha("expired-token"), uid); err != nil {
		t.Fatalf("seed expired session: %v", err)
	}
	if u, err := s.SessionUser(tokenSha("expired-token")); err != nil || u != nil {
		t.Fatalf("expired session should be nil: %v %v", u, err)
	}
	if err := s.RevokeSession(tokenSha(token)); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if u, err := s.SessionUser(tokenSha(token)); err != nil || u != nil {
		t.Fatalf("revoked session should be nil: %v %v", u, err)
	}
}

// Task 7：验证码一次性 + 过期失效
func TestVerifyCodeExpiryAndOneShot(t *testing.T) {
	s := openTestStore(t)
	uid, _ := s.CreateUser("ver", "ver@t.cn", "h")
	code, _ := s.CreateVerifyCode(uid)
	if _, err := s.ConsumeVerifyCode(code); err != nil {
		t.Fatalf("consume: %v", err)
	}
	if _, err := s.ConsumeVerifyCode(code); err == nil {
		t.Fatal("code must be single-use")
	}
	// 造一条过期码
	if _, err := s.db.Exec(`INSERT INTO verify_codes (code, user_id, expires_at)
		VALUES ('oldcode', ?, '2000-01-01T00:00:00Z')`, uid); err != nil {
		t.Fatalf("seed expired code: %v", err)
	}
	if _, err := s.ConsumeVerifyCode("oldcode"); err == nil {
		t.Fatal("expired code must fail")
	}
}

// Task 9：邀请过期失效 + 一次性
func TestInviteExpiryAndReuse(t *testing.T) {
	s := openTestStore(t)
	uid, _ := s.CreateUser("inv", "inv@t.cn", "h")
	pinfo, _ := s.CreateProject(uid, "邀请测试")
	pid := pinfo.ID
	token, _, err := s.CreateInvite(pid, uid)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	if err := s.ConsumeInvite(token, uid); err != nil {
		t.Fatalf("consume invite: %v", err)
	}
	if err := s.ConsumeInvite(token, uid); err == nil {
		t.Fatal("invite must be single-use")
	}
	// 造一条过期邀请
	if _, err := s.db.Exec(`INSERT INTO invites (token, project_id, created_by, expires_at)
		VALUES ('oldtoken', ?, ?, '2000-01-01T00:00:00Z')`, pid, uid); err != nil {
		t.Fatalf("seed expired invite: %v", err)
	}
	if err := s.ConsumeInvite("oldtoken", uid); err == nil {
		t.Fatal("expired invite must fail")
	}
}
