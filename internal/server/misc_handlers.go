package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"devflow/server/internal/types"
)

// GET /api/projects/{projectID}/events?from&to —— 时间段事件（member 只看自己的）
func (a *API) listEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if from == "" || to == "" {
		writeErr(w, 400, "bad_request", "需要 from 与 to 参数")
		return
	}
	var actor *int64
	if rank(roleFrom(r)) < 2 {
		u := userFrom(r)
		actor = &u.ID
	}
	rows, err := a.store.ListEvents(projectIDFrom(r), actor, from, to)
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	out := make([]types.TaskEvent, len(rows))
	for i, e := range rows {
		out[i] = types.TaskEvent{
			ID: e.ID, ProjectID: e.ProjectID, TaskID: e.TaskID, ActorID: e.ActorID,
			ActorUsername: e.ActorUsername, TaskTitle: e.TaskTitle, Type: e.Type,
			Detail: e.Detail, CreatedAt: e.CreatedAt,
		}
	}
	writeJSON(w, 200, out)
}

// GET /api/me/tasks —— 所有项目中指派给我的未归档任务 + 提醒标志
func (a *API) myTasks(w http.ResponseWriter, r *http.Request) {
	rows, err := a.store.ListMyTasks(userFrom(r).ID)
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	out := make([]types.MyTask, len(rows))
	for i, m := range rows {
		out[i] = types.MyTask{
			Task:            toTaskType(m.Task, m.AssigneeUsername),
			RemindedUpcoming: m.RemindedUpcoming,
			RemindedDue:     m.RemindedDue,
		}
	}
	writeJSON(w, 200, out)
}

// POST /api/tasks/{taskID}/remind/{kind} —— 提醒确认（仅被指派人，幂等）
func (a *API) ackReminder(w http.ResponseWriter, r *http.Request) {
	task, _, ok := a.taskAccess(w, r)
	if !ok {
		return
	}
	user := userFrom(r)
	if task.AssigneeID != user.ID {
		writeErr(w, 403, "forbidden", "只能确认自己任务的提醒")
		return
	}
	kind := chi.URLParam(r, "kind")
	if err := a.store.AckReminder(task.ID, user.ID, kind); err != nil {
		mapStoreErr(w, err, 400)
		return
	}
	w.WriteHeader(204)
}

// GET /api/me/settings
func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	m, err := a.store.GetSettings(userFrom(r).ID)
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	writeJSON(w, 200, m)
}

// PUT /api/me/settings —— 部分更新（白名单键）
func (a *API) putSettings(w http.ResponseWriter, r *http.Request) {
	var m map[string]string
	if err := decodeBody(r, &m); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	if err := a.store.SetSettings(userFrom(r).ID, m); err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	w.WriteHeader(204)
}
