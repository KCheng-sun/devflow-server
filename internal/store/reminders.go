package store

import "fmt"

// AckReminder 标记已提醒（upsert，幂等）；kind: upcoming | due
func (s *Store) AckReminder(taskID, userID int64, kind string) error {
	col := "upcoming"
	if kind == "due" {
		col = "due"
	} else if kind != "upcoming" {
		return Invalid(fmt.Sprintf("未知的提醒类型: %s", kind))
	}
	_, err := s.db.Exec(
		fmt.Sprintf(`INSERT INTO reminders (task_id, user_id, %s) VALUES (?, ?, 1)
			ON CONFLICT(task_id, user_id) DO UPDATE SET %s = 1`, col, col),
		taskID, userID)
	return err
}

// DeleteReminders due_at 变更时清空该任务的全部提醒标志（延期后重新进入提醒窗口）
func (s *Store) DeleteReminders(taskID int64) error {
	_, err := s.db.Exec(`DELETE FROM reminders WHERE task_id = ?`, taskID)
	return err
}

type MyTaskRow struct {
	Task            TaskRow
	AssigneeUsername string
	RemindedUpcoming bool
	RemindedDue      bool
}

// ListMyTasks 所有项目中指派给我的未归档任务 + 我的提醒标志
func (s *Store) ListMyTasks(userID int64) ([]MyTaskRow, error) {
	rows, err := s.db.Query(
		`SELECT `+taskColsJoined(`t.`)+`, u.username,
			COALESCE(r.upcoming, 0), COALESCE(r.due, 0)
		 FROM tasks t
		 JOIN users u ON u.id = t.assignee_id
		 LEFT JOIN reminders r ON r.task_id = t.id AND r.user_id = ?
		 WHERE t.assignee_id = ? AND t.archived_at IS NULL
		 ORDER BY t.due_at IS NULL, t.due_at, t.created_at`,
		userID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MyTaskRow
	for rows.Next() {
		var m MyTaskRow
		var upcoming, due int
		if err := rows.Scan(&m.Task.ID, &m.Task.ProjectID, &m.Task.StatusID, &m.Task.AssigneeID,
			&m.Task.CreatedBy, &m.Task.Title, &m.Task.Description, &m.Task.Position, &m.Task.Progress,
			&m.Task.ArchivedAt, &m.Task.StartAt, &m.Task.DueAt, &m.Task.CreatedAt, &m.Task.UpdatedAt,
			&m.Task.CompletedAt, &m.AssigneeUsername, &upcoming, &due); err != nil {
			return nil, err
		}
		m.RemindedUpcoming = upcoming == 1
		m.RemindedDue = due == 1
		out = append(out, m)
	}
	return out, rows.Err()
}

func taskColsJoined(prefix string) string {
	cols := []string{"id", "project_id", "status_id", "assignee_id", "created_by", "title", "description",
		"position", "progress", "archived_at", "start_at", "due_at", "created_at", "updated_at", "completed_at"}
	out := ""
	for i, c := range cols {
		if i > 0 {
			out += ", "
		}
		out += prefix + c
	}
	return out
}
