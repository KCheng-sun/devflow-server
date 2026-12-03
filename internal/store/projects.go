package store

import (
	"database/sql"
	"encoding/json"
)

type ProjectInfo struct {
	ID        int64
	Name      string
	Role      string
	CreatedAt string
}

// CreateProject 建项目 + 创建人入 members(owner) + 播种默认状态，一个事务
func (s *Store) CreateProject(ownerID int64, name string) (ProjectInfo, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return ProjectInfo{}, err
	}
	defer tx.Rollback()
	ts := nowISO()
	r, err := tx.Exec(`INSERT INTO projects (name, owner_id, created_at) VALUES (?, ?, ?)`, name, ownerID, ts)
	if err != nil {
		return ProjectInfo{}, err
	}
	pid, err := r.LastInsertId()
	if err != nil {
		return ProjectInfo{}, err
	}
	if _, err := tx.Exec(`INSERT INTO members (project_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?)`, pid, ownerID, ts); err != nil {
		return ProjectInfo{}, err
	}
	if err := seedDefaultStatuses(tx, pid); err != nil {
		return ProjectInfo{}, err
	}
	return ProjectInfo{ID: pid, Name: name, Role: "owner", CreatedAt: ts}, tx.Commit()
}

// seedDefaultStatuses v1 出厂流程：待办→进行中→待验证→完成(完成态，可回退进行中)
func seedDefaultStatuses(tx *sql.Tx, projectID int64) error {
	specs := []struct {
		name            string
		color           string
		isDone          bool
		allowedFromName string // allowed_next 引用的状态名（完成→进行中）
	}{
		{"待办", "#6b7280", false, "进行中"},
		{"进行中", "#2563eb", false, "待验证"},
		{"待验证", "#d97706", false, "完成"},
		{"完成", "#16a34a", true, "进行中"},
	}
	ids := map[string]int64{}
	for i, sp := range specs {
		r, err := tx.Exec(
			`INSERT INTO statuses (project_id, name, position, color, is_done, progress_enabled, allowed_next)
			 VALUES (?, ?, ?, ?, ?, 0, '[]')`,
			projectID, sp.name, i+1, sp.color, btoi(sp.isDone))
		if err != nil {
			return err
		}
		id, err := r.LastInsertId()
		if err != nil {
			return err
		}
		ids[sp.name] = id
	}
	for _, sp := range specs {
		next, _ := json.Marshal([]int64{ids[sp.allowedFromName]})
		if _, err := tx.Exec(`UPDATE statuses SET allowed_next = ? WHERE id = ?`, string(next), ids[sp.name]); err != nil {
			return err
		}
	}
	return nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ListMyProjects 我参与的项目 + 我的角色
func (s *Store) ListMyProjects(userID int64) ([]ProjectInfo, error) {
	rows, err := s.db.Query(
		`SELECT p.id, p.name, m.role, p.created_at
		 FROM members m JOIN projects p ON p.id = m.project_id
		 WHERE m.user_id = ? ORDER BY p.created_at, p.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProjectInfo
	for rows.Next() {
		var p ProjectInfo
		if err := rows.Scan(&p.ID, &p.Name, &p.Role, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) RenameProject(projectID int64, name string) error {
	_, err := s.db.Exec(`UPDATE projects SET name = ? WHERE id = ?`, name, projectID)
	return err
}

// DeleteProject 连带删除全部子数据（外键无 cascade，手工事务删）
func (s *Store) DeleteProject(projectID int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmts := []string{
		`DELETE FROM reminders WHERE task_id IN (SELECT id FROM tasks WHERE project_id = ?)`,
		`DELETE FROM task_events WHERE project_id = ?`,
		`DELETE FROM tasks WHERE project_id = ?`,
		`DELETE FROM statuses WHERE project_id = ?`,
		`DELETE FROM invites WHERE project_id = ?`,
		`DELETE FROM members WHERE project_id = ?`,
		`DELETE FROM projects WHERE id = ?`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q, projectID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ProjectName(projectID int64) (string, error) {
	var name string
	err := s.db.QueryRow(`SELECT name FROM projects WHERE id = ?`, projectID).Scan(&name)
	if err == sql.ErrNoRows {
		return "", ErrNotFound
	}
	return name, err
}
