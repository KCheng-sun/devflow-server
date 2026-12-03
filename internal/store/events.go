package store

type EventRow struct {
	ID            int64
	ProjectID     int64
	TaskID        int64
	ActorID       int64
	ActorUsername string
	TaskTitle     string
	Type          string
	Detail        string
	CreatedAt     string
}

// ListEvents 时间范围 [from, to) 内事件，升序；actorID 非空 = 只看某人的事件
func (s *Store) ListEvents(projectID int64, actorID *int64, from, to string) ([]EventRow, error) {
	q := `SELECT e.id, e.project_id, e.task_id, e.actor_id, u.username, e.task_title, e.type, e.detail, e.created_at
		FROM task_events e JOIN users u ON u.id = e.actor_id
		WHERE e.project_id = ? AND e.created_at >= ? AND e.created_at < ?`
	args := []any{projectID, from, to}
	if actorID != nil {
		q += ` AND e.actor_id = ?`
		args = append(args, *actorID)
	}
	q += ` ORDER BY e.created_at, e.id`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EventRow
	for rows.Next() {
		var e EventRow
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.TaskID, &e.ActorID, &e.ActorUsername, &e.TaskTitle, &e.Type, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
