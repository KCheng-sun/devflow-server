package store

// GetSettings 用户设置（含默认值）；只回服务端认识的键
func (s *Store) GetSettings(userID int64) (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM user_settings WHERE user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{"reminder_lead_minutes": "1440"}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetSettings 部分更新（upsert），只接受白名单键
func (s *Store) SetSettings(userID int64, m map[string]string) error {
	for k, v := range m {
		if k != "reminder_lead_minutes" {
			continue
		}
		if _, err := s.db.Exec(
			`INSERT INTO user_settings (user_id, key, value) VALUES (?, ?, ?)
			 ON CONFLICT(user_id, key) DO UPDATE SET value = ?`,
			userID, k, v, v); err != nil {
			return err
		}
	}
	return nil
}
