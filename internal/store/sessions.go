package store

import (
	"database/sql"
	"time"

	"devflow/server/internal/auth"
)

const sessionTTL = 30 * 24 * time.Hour

// CreateSession 发放 30 天会话，返回明文 token（库里只存 sha256）
func (s *Store) CreateSession(userID int64) (string, error) {
	token, sha, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	_, err = s.db.Exec(
		`INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		sha, userID, time.Now().UTC().Add(sessionTTL).Format(time.RFC3339), nowISO())
	if err != nil {
		return "", err
	}
	return token, nil
}

// SessionUser 按 token sha 查会话所属用户；不存在/过期返回 nil, nil
func (s *Store) SessionUser(tokenSha string) (*UserRow, error) {
	var expires string
	var u UserRow
	var verified int
	err := s.db.QueryRow(
		`SELECT u.id, u.username, u.email, u.password_hash, u.email_verified, s.expires_at
		 FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ?`,
		tokenSha).Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &verified, &expires)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if expired(expires) {
		return nil, nil
	}
	u.EmailVerified = verified == 1
	return &u, nil
}

func (s *Store) RevokeSession(tokenSha string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, tokenSha)
	return err
}

func expired(iso string) bool {
	t, err := time.Parse(time.RFC3339, iso)
	return err != nil || t.Before(time.Now().UTC())
}
