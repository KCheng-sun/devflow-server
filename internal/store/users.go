package store

import "database/sql"

type UserRow struct {
	ID            int64
	Username      string
	Email         string
	PasswordHash  string
	EmailVerified bool
}

func scanUser(row *sql.Row) (*UserRow, error) {
	var u UserRow
	var verified int
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &verified)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.EmailVerified = verified == 1
	return &u, nil
}

// CreateUser 创建未验证用户；用户名/邮箱冲突返回 ErrDuplicate
func (s *Store) CreateUser(username, email, passwordHash string) (int64, error) {
	r, err := s.db.Exec(
		`INSERT INTO users (username, email, password_hash, created_at) VALUES (?, ?, ?, ?)`,
		username, email, passwordHash, nowISO())
	if err != nil {
		if isDup(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return r.LastInsertId()
}

// UserByEmailOrAccount 按用户名或邮箱精确匹配
func (s *Store) UserByEmailOrAccount(account string) (*UserRow, error) {
	return scanUser(s.db.QueryRow(
		`SELECT id, username, email, password_hash, email_verified FROM users WHERE username = ? OR email = ?`,
		account, account))
}

func (s *Store) UserByID(id int64) (*UserRow, error) {
	return scanUser(s.db.QueryRow(
		`SELECT id, username, email, password_hash, email_verified FROM users WHERE id = ?`, id))
}

func (s *Store) SetEmailVerified(userID int64) error {
	_, err := s.db.Exec(`UPDATE users SET email_verified = 1 WHERE id = ?`, userID)
	return err
}

// DeleteUser 注册邮件发送失败时回滚半截账号（连带验证码，外键不强制）
func (s *Store) DeleteUser(userID int64) error {
	if _, err := s.db.Exec(`DELETE FROM verify_codes WHERE user_id = ?`, userID); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM users WHERE id = ?`, userID)
	return err
}
