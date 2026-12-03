package store

type MemberInfo struct {
	UserID   int64
	Username string
	Role     string
	JoinedAt string
}

// MemberRole 返回 (role, 是否成员)
func (s *Store) MemberRole(projectID, userID int64) (string, bool) {
	var role string
	err := s.db.QueryRow(
		`SELECT role FROM members WHERE project_id = ? AND user_id = ?`, projectID, userID).Scan(&role)
	if err != nil {
		return "", false
	}
	return role, true
}

func (s *Store) AddMember(projectID, userID int64, role string) error {
	_, err := s.db.Exec(
		`INSERT INTO members (project_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`,
		projectID, userID, role, nowISO())
	if isDup(err) {
		return ErrDuplicate
	}
	return err
}

func (s *Store) ListMembers(projectID int64) ([]MemberInfo, error) {
	rows, err := s.db.Query(
		`SELECT m.user_id, u.username, m.role, m.created_at
		 FROM members m JOIN users u ON u.id = m.user_id
		 WHERE m.project_id = ? ORDER BY m.created_at, m.user_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemberInfo
	for rows.Next() {
		var m MemberInfo
		if err := rows.Scan(&m.UserID, &m.Username, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) SetMemberRole(projectID, userID int64, role string) error {
	if role != "admin" && role != "member" {
		return Invalid("角色只能是 admin 或 member")
	}
	r, err := s.db.Exec(`UPDATE members SET role = ? WHERE project_id = ? AND user_id = ?`, role, projectID, userID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CountMemberTasks 该成员在项目名下的任务数（含归档，都算占用）
func (s *Store) CountMemberTasks(projectID, userID int64) (int64, error) {
	var n int64
	err := s.db.QueryRow(
		`SELECT COUNT(*) FROM tasks WHERE project_id = ? AND assignee_id = ?`,
		projectID, userID).Scan(&n)
	return n, err
}

func (s *Store) RemoveMember(projectID, userID int64) error {
	r, err := s.db.Exec(`DELETE FROM members WHERE project_id = ? AND user_id = ?`, projectID, userID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
