package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"devflow/server/internal/types"
)

type TaskRow struct {
	ID          int64
	ProjectID   int64
	StatusID    int64
	AssigneeID  int64
	CreatedBy   int64
	Title       string
	Description string
	Position    int64
	Progress    int64
	ArchivedAt  *string
	StartAt     *string
	DueAt       *string
	CreatedAt   string
	UpdatedAt   string
	CompletedAt *string
}

const taskCols = `id, project_id, status_id, assignee_id, created_by, title, description,
	position, progress, archived_at, start_at, due_at, created_at, updated_at, completed_at`

func scanTask(sc interface{ Scan(...any) error }) (*TaskRow, error) {
	var t TaskRow
	err := sc.Scan(&t.ID, &t.ProjectID, &t.StatusID, &t.AssigneeID, &t.CreatedBy,
		&t.Title, &t.Description, &t.Position, &t.Progress,
		&t.ArchivedAt, &t.StartAt, &t.DueAt, &t.CreatedAt, &t.UpdatedAt, &t.CompletedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) GetTask(id int64) (*TaskRow, error) {
	return scanTask(s.db.QueryRow(`SELECT `+taskCols+` FROM tasks WHERE id = ?`, id))
}

func (s *Store) GetTaskByUsername(id int64) (*TaskRow, string, error) {
	t, err := s.GetTask(id)
	if err != nil || t == nil {
		return nil, "", err
	}
	var name string
	if err := s.db.QueryRow(`SELECT username FROM users WHERE id = ?`, t.AssigneeID).Scan(&name); err != nil {
		return nil, "", err
	}
	return t, name, nil
}

// ListTasks 未归档（archived=false）或仅归档（archived=true）；assignee 非空 = 只看某人。
// 附带 assignee 用户名（看板卡片/管理层视图需要）
func (s *Store) ListTasks(projectID int64, assignee *int64, archived bool) ([]TaskWithAssignee, error) {
	q := `SELECT ` + taskColsJoined(`t.`) + `, u.username FROM tasks t JOIN users u ON u.id = t.assignee_id WHERE t.project_id = ? AND `
	args := []any{projectID}
	if assignee != nil {
		q += `t.assignee_id = ? AND `
		args = append(args, *assignee)
	}
	if archived {
		q += `t.archived_at IS NOT NULL ORDER BY t.archived_at DESC, t.id DESC`
	} else {
		q += `t.archived_at IS NULL ORDER BY t.status_id, t.position, t.id`
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TaskWithAssignee
	for rows.Next() {
		var t TaskWithAssignee
		if err := rows.Scan(&t.Task.ID, &t.Task.ProjectID, &t.Task.StatusID, &t.Task.AssigneeID,
			&t.Task.CreatedBy, &t.Task.Title, &t.Task.Description, &t.Task.Position, &t.Task.Progress,
			&t.Task.ArchivedAt, &t.Task.StartAt, &t.Task.DueAt, &t.Task.CreatedAt, &t.Task.UpdatedAt,
			&t.Task.CompletedAt, &t.AssigneeUsername); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type TaskWithAssignee struct {
	Task             TaskRow
	AssigneeUsername string
}

// 校验标题与时间（v1：due <= start 拒绝；字符串比较，客户端保证格式一致）
func validateTask(title *string, start, due *string) error {
	if title != nil && strings.TrimSpace(*title) == "" {
		return Invalid("标题不能为空")
	}
	if start != nil && due != nil && *start != "" && *due != "" && *due <= *start {
		return Invalid("截止时间必须晚于开始时间")
	}
	return nil
}

func nextPosition(tx *sql.Tx, statusID int64) (int64, error) {
	var m sql.NullInt64
	if err := tx.QueryRow(`SELECT MAX(position) FROM tasks WHERE status_id = ?`, statusID).Scan(&m); err != nil {
		return 0, err
	}
	return m.Int64 + 1, nil
}

// CreateTask 建卡（assignee 由 handler 定），列尾落位，事件 created
func (s *Store) CreateTask(projectID, assigneeID, actorID int64, in types.TaskCreate) (TaskRow, error) {
	title := strings.TrimSpace(in.Title)
	dummyTitle := title
	// 客户端清空日期 = 空字符串（JSON null/缺省与“不改”无法区分，定 "" 为清空信号）
	in.StartAt, in.DueAt = normDate(in.StartAt), normDate(in.DueAt)
	if err := validateTask(&dummyTitle, in.StartAt, in.DueAt); err != nil {
		return TaskRow{}, err
	}
	st, err := s.StatusRowByID(in.StatusID)
	if err != nil {
		return TaskRow{}, err
	}
	if st == nil || st.ProjectID != projectID {
		return TaskRow{}, Invalid(fmt.Sprintf("状态不存在: %d", in.StatusID))
	}
	tx, err := s.db.Begin()
	if err != nil {
		return TaskRow{}, err
	}
	defer tx.Rollback()
	pos, err := nextPosition(tx, in.StatusID)
	if err != nil {
		return TaskRow{}, err
	}
	ts := nowISO()
	r, err := tx.Exec(
		`INSERT INTO tasks (project_id, status_id, assignee_id, created_by, title, description,
		   position, start_at, due_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, in.StatusID, assigneeID, actorID, title, in.Description, pos, in.StartAt, in.DueAt, ts, ts)
	if err != nil {
		return TaskRow{}, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return TaskRow{}, err
	}
	if err := insertEventTx(tx, projectID, id, actorID, title, "created",
		fmt.Sprintf(`{"status":%q}`, st.Name)); err != nil {
		return TaskRow{}, err
	}
	if err := tx.Commit(); err != nil {
		return TaskRow{}, err
	}
	t, err := s.GetTask(id)
	if err != nil || t == nil {
		return TaskRow{}, err
	}
	return *t, nil
}

// UpdateTask 合并字段（不含 status_id）；改 due_at 时清空该任务全部提醒标志
func (s *Store) UpdateTask(id int64, patch types.TaskPatch) (TaskRow, error) {
	current, err := s.GetTask(id)
	if err != nil || current == nil {
		return TaskRow{}, ErrNotFound
	}
	if err := validateTask(patch.Title, or(patch.StartAt, current.StartAt), or(patch.DueAt, current.DueAt)); err != nil {
		return TaskRow{}, err
	}
	title := or(patch.Title, strp(current.Title))
	if patch.Title != nil {
		t := strings.TrimSpace(*patch.Title)
		title = &t
	}
	desc := or(patch.Description, strp(current.Description))
	assignee := current.AssigneeID
	if patch.AssigneeID != nil {
		assignee = *patch.AssigneeID
	}
	// 三态：nil=不改；""=清空；ISO=设置
	start := current.StartAt
	if patch.StartAt != nil {
		start = normDate(patch.StartAt)
	}
	due := current.DueAt
	if patch.DueAt != nil {
		due = normDate(patch.DueAt)
	}
	dueChanged := (due == nil) != (current.DueAt == nil) || (due != nil && current.DueAt != nil && *due != *current.DueAt)
	_, err = s.db.Exec(
		`UPDATE tasks SET title = ?, description = ?, start_at = ?, due_at = ?, assignee_id = ?, updated_at = ? WHERE id = ?`,
		title, desc, start, due, assignee, nowISO(), id)
	if err != nil {
		return TaskRow{}, err
	}
	if dueChanged {
		if err := s.DeleteReminders(id); err != nil {
			return TaskRow{}, err
		}
	}
	t, err := s.GetTask(id)
	if err != nil || t == nil {
		return TaskRow{}, ErrNotFound
	}
	return *t, nil
}

// SetProgress 夹取 0-100；打满 100 且状态启用进度时自动流转到 allowed_next 首个有效目标（v1 语义）
func (s *Store) SetProgress(id, actorID, progress int64) (TaskRow, error) {
	current, err := s.GetTask(id)
	if err != nil || current == nil {
		return TaskRow{}, ErrNotFound
	}
	p := clamp(progress)
	if p != current.Progress {
		ts := nowISO()
		if _, err := s.db.Exec(`UPDATE tasks SET progress = ?, updated_at = ? WHERE id = ?`, p, ts, id); err != nil {
			return TaskRow{}, err
		}
		if err := s.insertEvent(current.ProjectID, id, actorID, current.Title, "progress",
			fmt.Sprintf(`{"from":%d,"to":%d}`, current.Progress, p)); err != nil {
			return TaskRow{}, err
		}
	}
	if p == 100 {
		st, err := s.StatusRowByID(current.StatusID)
		if err != nil || st == nil {
			return TaskRow{}, err
		}
		if st.ProgressEnabled {
			var allowed []int64
			_ = json.Unmarshal([]byte(st.AllowedNext), &allowed)
			for _, targetID := range allowed {
				target, err := s.StatusRowByID(targetID)
				if err != nil || target == nil {
					continue
				}
				ts := nowISO()
				pos, err := s.nextPositionLive(target.ID)
				if err != nil {
					return TaskRow{}, err
				}
				var completed any
				if target.IsDone {
					completed = ts
				}
				if _, err := s.db.Exec(
					`UPDATE tasks SET status_id = ?, position = ?, progress = 0, completed_at = ?, updated_at = ? WHERE id = ?`,
					target.ID, pos, completed, ts, id); err != nil {
					return TaskRow{}, err
				}
				if err := s.insertEvent(current.ProjectID, id, actorID, current.Title, "moved",
					fmt.Sprintf(`{"from":%q,"to":%q}`, st.Name, target.Name)); err != nil {
					return TaskRow{}, err
				}
				break
			}
		}
	}
	t, err := s.GetTask(id)
	if err != nil || t == nil {
		return TaskRow{}, ErrNotFound
	}
	return *t, nil
}

// MoveTask 换列流转（allowed_next 校验）+ 可选整列重排。
// target == 当前状态 = 纯重排（免校验）；columnIDs 为目标列完整新顺序，空 = 追加列尾
func (s *Store) MoveTask(id, targetStatusID, actorID int64, columnIDs []int64) (TaskRow, error) {
	task, err := s.GetTask(id)
	if err != nil || task == nil {
		return TaskRow{}, ErrNotFound
	}
	target, err := s.StatusRowByID(targetStatusID)
	if err != nil {
		return TaskRow{}, err
	}
	if target == nil || target.ProjectID != task.ProjectID {
		return TaskRow{}, Invalid(fmt.Sprintf("状态不存在: %d", targetStatusID))
	}
	current, err := s.StatusRowByID(task.StatusID)
	if err != nil || current == nil {
		return TaskRow{}, err
	}

	sameStatus := target.ID == task.StatusID
	if !sameStatus {
		var allowed []int64
		_ = json.Unmarshal([]byte(current.AllowedNext), &allowed)
		ok := false
		for _, a := range allowed {
			if a == targetStatusID {
				ok = true
				break
			}
		}
		if !ok {
			return TaskRow{}, Invalid(fmt.Sprintf("「%s」不允许流转到「%s」", current.Name, target.Name))
		}
	}

	ts := nowISO()
	tx, err := s.db.Begin()
	if err != nil {
		return TaskRow{}, err
	}
	defer tx.Rollback()

	pos, err := positionInColumn(columnIDs, id, tx, targetStatusID)
	if err != nil {
		return TaskRow{}, err
	}
	var completed any
	if sameStatus {
		// 纯重排：不动 status/progress/completed，只改位置与时间戳
		if _, err := tx.Exec(`UPDATE tasks SET position = ?, updated_at = ? WHERE id = ?`, pos, ts, id); err != nil {
			return TaskRow{}, err
		}
	} else {
		if target.IsDone {
			completed = ts
		}
		if _, err := tx.Exec(
			`UPDATE tasks SET status_id = ?, position = ?, progress = 0, completed_at = ?, updated_at = ? WHERE id = ?`,
			targetStatusID, pos, completed, ts, id); err != nil {
			return TaskRow{}, err
		}
	}
	if err := rewriteColumn(tx, targetStatusID, columnIDs, task.ProjectID); err != nil {
		return TaskRow{}, err
	}
	if !sameStatus {
		if err := insertEventTx(tx, task.ProjectID, id, actorID, task.Title, "moved",
			fmt.Sprintf(`{"from":%q,"to":%q}`, current.Name, target.Name)); err != nil {
			return TaskRow{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return TaskRow{}, err
	}
	t, err := s.GetTask(id)
	if err != nil || t == nil {
		return TaskRow{}, ErrNotFound
	}
	return *t, nil
}

// positionInColumn 计算落位：columnIDs 中任务自身的序号；否则列尾
func positionInColumn(columnIDs []int64, taskID int64, tx *sql.Tx, statusID int64) (int64, error) {
	for i, cid := range columnIDs {
		if cid == taskID {
			return int64(i + 1), nil
		}
	}
	return nextPosition(tx, statusID)
}

// rewriteColumn 按 columnIDs 重写目标列 position（最后写入为准）；空则不动
func rewriteColumn(tx *sql.Tx, statusID int64, columnIDs []int64, projectID int64) error {
	for i, cid := range columnIDs {
		var pid int64
		if err := tx.QueryRow(`SELECT project_id FROM tasks WHERE id = ?`, cid).Scan(&pid); err != nil {
			continue // 未知 id 忽略（客户端脏数据不致 500）
		}
		if pid != projectID {
			continue
		}
		if _, err := tx.Exec(`UPDATE tasks SET position = ?, status_id = ? WHERE id = ?`, i+1, statusID, cid); err != nil {
			return err
		}
	}
	return nil
}

// ArchiveTasks 批量归档（单卡传 [id]），事件 archived
func (s *Store) ArchiveTasks(ids []int64, actorID int64) error {
	for _, id := range ids {
		t, err := s.GetTask(id)
		if err != nil {
			return err
		}
		if t == nil || t.ArchivedAt != nil {
			continue
		}
		ts := nowISO()
		if _, err := s.db.Exec(
			`UPDATE tasks SET archived_at = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL`, ts, ts, id); err != nil {
			return err
		}
		if err := s.insertEvent(t.ProjectID, id, actorID, t.Title, "archived", `{}`); err != nil {
			return err
		}
	}
	return nil
}

// UnarchiveTask 恢复到任意状态（不走流转校验，v1 语义）；回完成态保留/补完成时间
func (s *Store) UnarchiveTask(id, targetStatusID, actorID int64) (TaskRow, error) {
	task, err := s.GetTask(id)
	if err != nil || task == nil {
		return TaskRow{}, ErrNotFound
	}
	target, err := s.StatusRowByID(targetStatusID)
	if err != nil {
		return TaskRow{}, err
	}
	if target == nil || target.ProjectID != task.ProjectID {
		return TaskRow{}, Invalid(fmt.Sprintf("状态不存在: %d", targetStatusID))
	}
	tx, err := s.db.Begin()
	if err != nil {
		return TaskRow{}, err
	}
	defer tx.Rollback()
	pos, err := nextPosition(tx, targetStatusID)
	if err != nil {
		return TaskRow{}, err
	}
	ts := nowISO()
	var completed any
	if target.IsDone {
		if task.CompletedAt != nil {
			completed = *task.CompletedAt
		} else {
			completed = ts
		}
	}
	if _, err := tx.Exec(
		`UPDATE tasks SET archived_at = NULL, status_id = ?, position = ?, progress = 0, completed_at = ?, updated_at = ? WHERE id = ?`,
		targetStatusID, pos, completed, ts, id); err != nil {
		return TaskRow{}, err
	}
	if err := insertEventTx(tx, task.ProjectID, id, actorID, task.Title, "unarchived",
		fmt.Sprintf(`{"to":%q}`, target.Name)); err != nil {
		return TaskRow{}, err
	}
	if err := tx.Commit(); err != nil {
		return TaskRow{}, err
	}
	t, err := s.GetTask(id)
	if err != nil || t == nil {
		return TaskRow{}, ErrNotFound
	}
	return *t, nil
}

// DeleteTask 连带事件与提醒一起删
func (s *Store) DeleteTask(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		// task_events 不删：事件是审计快照，任务删除后仍可读（spec）
		`DELETE FROM reminders WHERE task_id = ?`,
		`DELETE FROM tasks WHERE id = ?`,
	} {
		r, err := tx.Exec(q, id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 && q == `DELETE FROM tasks WHERE id = ?` {
			return ErrNotFound
		}
	}
	return tx.Commit()
}

func (s *Store) nextPositionLive(statusID int64) (int64, error) {
	var m sql.NullInt64
	if err := s.db.QueryRow(`SELECT MAX(position) FROM tasks WHERE status_id = ?`, statusID).Scan(&m); err != nil {
		return 0, err
	}
	return m.Int64 + 1, nil
}

func (s *Store) insertEvent(projectID, taskID, actorID int64, taskTitle, typ, detail string) error {
	_, err := s.db.Exec(
		`INSERT INTO task_events (project_id, task_id, actor_id, task_title, type, detail, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		projectID, taskID, actorID, taskTitle, typ, detail, nowISO())
	return err
}

func insertEventTx(tx *sql.Tx, projectID, taskID, actorID int64, taskTitle, typ, detail string) error {
	_, err := tx.Exec(
		`INSERT INTO task_events (project_id, task_id, actor_id, task_title, type, detail, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		projectID, taskID, actorID, taskTitle, typ, detail, nowISO())
	return err
}

func clamp(v int64) int64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func or[T any](p *T, fallback *T) *T {
	if p != nil {
		return p
	}
	return fallback
}

func strp(s string) *string { return &s }

// normDate 空字符串（客户端清空日期）→ nil；其余原样
func normDate(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
