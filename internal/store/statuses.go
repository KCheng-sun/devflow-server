package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"devflow/server/internal/types"
)

type StatusRow struct {
	ID              int64
	ProjectID       int64
	Name            string
	Position        int64
	Color           *string
	IsDone          bool
	ProgressEnabled bool
	AllowedNext     string // JSON 文本，服务端出口处再转 []int64
}

func (s *Store) ListStatuses(projectID int64) ([]StatusRow, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, name, position, color, is_done, progress_enabled, allowed_next
		 FROM statuses WHERE project_id = ? ORDER BY position`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StatusRow
	for rows.Next() {
		var r StatusRow
		var isDone, progressEnabled int
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Name, &r.Position, &r.Color, &isDone, &progressEnabled, &r.AllowedNext); err != nil {
			return nil, err
		}
		r.IsDone = isDone == 1
		r.ProgressEnabled = progressEnabled == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) StatusRowByID(statusID int64) (*StatusRow, error) {
	var r StatusRow
	var isDone, progressEnabled int
	err := s.db.QueryRow(
		`SELECT id, project_id, name, position, color, is_done, progress_enabled, allowed_next
		 FROM statuses WHERE id = ?`, statusID).
		Scan(&r.ID, &r.ProjectID, &r.Name, &r.Position, &r.Color, &isDone, &progressEnabled, &r.AllowedNext)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r.IsDone = isDone == 1
	r.ProgressEnabled = progressEnabled == 1
	return &r, nil
}

// SaveStatuses 整表保存（v1 语义）：校验 → 两阶段改名 → 回写 allowed_next → 删多余行
func (s *Store) SaveStatuses(projectID int64, input []types.StatusInput) ([]StatusRow, error) {
	// ① 全量校验
	if len(input) == 0 {
		return nil, Invalid("至少需要一个状态")
	}
	names := make([]string, len(input))
	for i, item := range input {
		names[i] = strings.TrimSpace(item.Name)
	}
	seen := map[string]bool{}
	for _, n := range names {
		if n == "" {
			return nil, Invalid("状态名不能为空")
		}
		if seen[n] {
			return nil, Invalid("状态名不能重复")
		}
		seen[n] = true
	}
	hasDone := false
	for _, item := range input {
		if item.IsDone {
			hasDone = true
			break
		}
	}
	if !hasDone {
		return nil, Invalid("至少需要一个完成态状态")
	}
	dbRows, err := s.ListStatuses(projectID)
	if err != nil {
		return nil, err
	}
	dbIDs := map[int64]bool{}
	for _, r := range dbRows {
		dbIDs[r.ID] = true
	}
	keptIDs := map[int64]bool{}
	for _, item := range input {
		if item.ID != nil {
			if !dbIDs[*item.ID] {
				return nil, Invalid(fmt.Sprintf("未知状态 id: %d", *item.ID))
			}
			keptIDs[*item.ID] = true
		}
	}
	for _, row := range dbRows {
		if keptIDs[row.ID] {
			continue
		}
		var c int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE status_id = ?`, row.ID).Scan(&c); err != nil {
			return nil, err
		}
		if c > 0 {
			return nil, Invalid(fmt.Sprintf("状态「%s」上还有 %d 个任务，不能删除", row.Name, c))
		}
	}

	// ② 事务：两阶段写名（临时名避开 UNIQUE 换名腾位），再回写真名
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	keyToID := map[string]int64{}
	type realName struct {
		id   int64
		name string
	}
	var realNames []realName
	for idx, item := range input {
		tempName := fmt.Sprintf("__tmp_%d__", idx)
		pos := idx + 1
		if item.ID != nil {
			if _, err := tx.Exec(
				`UPDATE statuses SET name = ?, position = ?, color = ?, is_done = ?, progress_enabled = ? WHERE id = ?`,
				tempName, pos, item.Color, btoi(item.IsDone), btoi(item.ProgressEnabled), *item.ID); err != nil {
				return nil, err
			}
			keyToID[item.Key] = *item.ID
			realNames = append(realNames, realName{*item.ID, names[idx]})
		} else {
			r, err := tx.Exec(
				`INSERT INTO statuses (project_id, name, position, color, is_done, progress_enabled, allowed_next)
				 VALUES (?, ?, ?, ?, ?, ?, '[]')`,
				projectID, tempName, pos, item.Color, btoi(item.IsDone), btoi(item.ProgressEnabled))
			if err != nil {
				if isDup(err) {
					return nil, Invalid("状态名不能重复")
				}
				return nil, err
			}
			newID, err := r.LastInsertId()
			if err != nil {
				return nil, err
			}
			keyToID[item.Key] = newID
			realNames = append(realNames, realName{newID, names[idx]})
		}
	}
	// ②5 先删不在最终集合的旧行（此时存量行都已是临时名或待删，腾出名字给真名阶段）。
	// 放到真名阶段之后会在整表换名时撞 UNIQUE（迁移场景：新行复用出厂状态名）
	var finalIDs []int64
	for _, id := range keyToID {
		finalIDs = append(finalIDs, id)
	}
	ph := strings.Repeat("?,", len(finalIDs))
	ph = ph[:len(ph)-1]
	args := make([]any, len(finalIDs)+1)
	args[0] = projectID
	for i, id := range finalIDs {
		args[i+1] = id
	}
	if _, err := tx.Exec(`DELETE FROM statuses WHERE project_id = ? AND id NOT IN (`+ph+`)`, args...); err != nil {
		return nil, err
	}
	for _, rn := range realNames {
		if _, err := tx.Exec(`UPDATE statuses SET name = ? WHERE id = ?`, rn.name, rn.id); err != nil {
			return nil, err
		}
	}
	// ③ 回写 allowed_next（悬空 key 丢弃 = 删除状态时清理引用）
	for _, item := range input {
		var ids []int64
		for _, k := range item.AllowedNext {
			if id, ok := keyToID[k]; ok {
				ids = append(ids, id)
			}
		}
		j, _ := json.Marshal(ids)
		if _, err := tx.Exec(`UPDATE statuses SET allowed_next = ? WHERE id = ?`, string(j), keyToID[item.Key]); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListStatuses(projectID)
}
