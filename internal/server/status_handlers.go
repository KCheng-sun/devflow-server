package server

import (
	"encoding/json"
	"net/http"

	"devflow/server/internal/store"
	"devflow/server/internal/types"
)

// GET /api/projects/{projectID}/statuses
func (a *API) listStatuses(w http.ResponseWriter, r *http.Request) {
	rows, err := a.store.ListStatuses(projectIDFrom(r))
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	writeJSON(w, 200, statusesToTypes(rows))
}

// PUT /api/projects/{projectID}/statuses —— 整表保存（admin+，校验规则同 v1）
func (a *API) saveStatuses(w http.ResponseWriter, r *http.Request) {
	var inputs []types.StatusInput
	if err := decodeBody(r, &inputs); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	rows, err := a.store.SaveStatuses(projectIDFrom(r), inputs)
	if err != nil {
		mapStoreErr(w, err, 400)
		return
	}
	writeJSON(w, 200, statusesToTypes(rows))
}

func statusesToTypes(rows []store.StatusRow) []types.Status {
	out := make([]types.Status, len(rows))
	for i, s := range rows {
		var next []int64
		_ = json.Unmarshal([]byte(s.AllowedNext), &next)
		if next == nil {
			next = []int64{}
		}
		out[i] = types.Status{
			ID: s.ID, Name: s.Name, Position: s.Position, Color: s.Color,
			IsDone: s.IsDone, ProgressEnabled: s.ProgressEnabled, AllowedNext: next,
		}
	}
	return out
}
