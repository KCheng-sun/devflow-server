package store

import (
	"database/sql"
	"time"

	"devflow/server/internal/auth"
)

const inviteTTL = 7 * 24 * time.Hour

// CreateInvite 生成一次性 7 天有效的邀请 token
func (s *Store) CreateInvite(projectID, createdBy int64) (token, expiresAt string, err error) {
	token, _, err = auth.NewToken()
	if err != nil {
		return "", "", err
	}
	expiresAt = time.Now().UTC().Add(inviteTTL).Format(time.RFC3339)
	_, err = s.db.Exec(
		`INSERT INTO invites (token, project_id, created_by, expires_at) VALUES (?, ?, ?, ?)`,
		token, projectID, createdBy, expiresAt)
	return token, expiresAt, err
}

// InviteProject 校验未用未过期，返回项目 id 与名称
func (s *Store) InviteProject(token string) (int64, string, error) {
	var projectID int64
	var name, expires string
	var used *string
	err := s.db.QueryRow(
		`SELECT i.project_id, p.name, i.expires_at, i.used_at
		 FROM invites i JOIN projects p ON p.id = i.project_id WHERE i.token = ?`, token).
		Scan(&projectID, &name, &expires, &used)
	if err == sql.ErrNoRows {
		return 0, "", ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	if used != nil || expired(expires) {
		return 0, "", ErrNotFound
	}
	return projectID, name, nil
}

// ConsumeInvite 凭 token 加入项目（member）；已是成员则幂等成功（不消费 token）
func (s *Store) ConsumeInvite(token string, userID int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var projectID int64
	var expires string
	var used *string
	err = tx.QueryRow(
		`SELECT project_id, expires_at, used_at FROM invites WHERE token = ?`, token).
		Scan(&projectID, &expires, &used)
	if err == sql.ErrNoRows || used != nil || expired(expires) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var exists int
	if err := tx.QueryRow(
		`SELECT COUNT(*) FROM members WHERE project_id = ? AND user_id = ?`, projectID, userID).
		Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		if _, err := tx.Exec(
			`INSERT INTO members (project_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`,
			projectID, userID, nowISO()); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE invites SET used_at = ? WHERE token = ?`, nowISO(), token); err != nil {
		return err
	}
	return tx.Commit()
}
