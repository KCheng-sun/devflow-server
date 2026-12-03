package store

import (
	"database/sql"
	"time"

	"devflow/server/internal/auth"
)

const verifyTTL = 24 * time.Hour

// CreateVerifyCode 生成 24 小时有效的邮箱验证码
func (s *Store) CreateVerifyCode(userID int64) (string, error) {
	code, _, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	_, err = s.db.Exec(
		`INSERT INTO verify_codes (code, user_id, expires_at) VALUES (?, ?, ?)`,
		code, userID, time.Now().UTC().Add(verifyTTL).Format(time.RFC3339))
	if err != nil {
		return "", err
	}
	return code, nil
}

// ConsumeVerifyCode 消费验证码（一次性）：返回 user_id；不存在/过期/已用返回 ErrNotFound
func (s *Store) ConsumeVerifyCode(code string) (int64, error) {
	var userID int64
	var expires string
	var used *string
	err := s.db.QueryRow(
		`SELECT user_id, expires_at, used_at FROM verify_codes WHERE code = ?`, code).
		Scan(&userID, &expires, &used)
	if err == sql.ErrNoRows {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if used != nil || expired(expires) {
		return 0, ErrNotFound
	}
	if _, err := s.db.Exec(
		`UPDATE verify_codes SET used_at = ? WHERE code = ?`, nowISO(), code); err != nil {
		return 0, err
	}
	return userID, nil
}
