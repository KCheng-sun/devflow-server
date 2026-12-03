package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"devflow/server/internal/store"
	"devflow/server/internal/types"
)

// taskAccess 取任务并做成员校验：返回 (task, 我的项目角色, 是否放行)。
// 未命中：已写好响应；命中：调用方再按 assignee/admin 细分
func (a *API) taskAccess(w http.ResponseWriter, r *http.Request) (*store.TaskRow, string, bool) {
	taskID, err := strconv.ParseInt(chi.URLParam(r, "taskID"), 10, 64)
	if err != nil {
		writeErr(w, 400, "bad_request", "任务 id 无效")
		return nil, "", false
	}
	task, err := a.store.GetTask(taskID)
	if err != nil {
		mapStoreErr(w, err, 404)
		return nil, "", false
	}
	if task == nil {
		writeErr(w, 404, "not_found", "任务不存在")
		return nil, "", false
	}
	role, ok := a.store.MemberRole(task.ProjectID, userFrom(r).ID)
	if !ok {
		// 非项目成员：与项目接口一致，不暴露存在性
		writeErr(w, 404, "not_found", "任务不存在")
		return nil, "", false
	}
	return task, role, true
}

// canEdit 任务操作权：被指派人本人，或 admin/owner
func canEdit(role string, task *store.TaskRow, userID int64) bool {
	return rank(role) >= 2 || task.AssigneeID == userID
}

// GET /api/projects/{projectID}/tasks?scope=mine|all&archived=1
// member 强制 mine（服务端不信客户端的 scope 参数）
func (a *API) listTasks(w http.ResponseWriter, r *http.Request) {
	pid := projectIDFrom(r)
	role := roleFrom(r)
	user := userFrom(r)
	scope := r.URL.Query().Get("scope")
	archived := r.URL.Query().Get("archived") == "1"

	var assignee *int64
	if scope == "all" && rank(role) >= 2 {
		// 管理层：不加过滤（全部，含未指派/他人）
	} else {
		assignee = &user.ID // member 或显式 mine
	}
	rows, err := a.store.ListTasks(pid, assignee, archived)
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	out := make([]types.Task, len(rows))
	for i, t := range rows {
		out[i] = toTaskType(t.Task, t.AssigneeUsername)
	}
	writeJSON(w, 200, out)
}

// POST /api/projects/{projectID}/tasks —— 建卡
// member 建卡自动指派自己；admin/owner 可指派任意成员
func (a *API) createTask(w http.ResponseWriter, r *http.Request) {
	var in types.TaskCreate
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	pid := projectIDFrom(r)
	role := roleFrom(r)
	user := userFrom(r)
	assignee := user.ID
	if rank(role) >= 2 && in.AssigneeID != 0 {
		assignee = in.AssigneeID
		if _, ok := a.store.MemberRole(pid, assignee); !ok {
			writeErr(w, 400, "invalid", "被指派人不是项目成员")
			return
		}
	}
	task, err := a.store.CreateTask(pid, assignee, user.ID, in)
	if err != nil {
		mapStoreErr(w, err, 400)
		return
	}
	username, _ := a.store.UserByID(assignee)
	name := ""
	if username != nil {
		name = username.Username
	}
	writeJSON(w, 201, toTaskType(task, name))
}

// PATCH /api/tasks/{taskID} —— 编辑字段（被指派人；改指派仅管理层）
func (a *API) patchTask(w http.ResponseWriter, r *http.Request) {
	task, role, ok := a.taskAccess(w, r)
	if !ok {
		return
	}
	user := userFrom(r)
	var patch types.TaskPatch
	if err := decodeBody(r, &patch); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	if patch.AssigneeID != nil {
		if rank(role) < 2 {
			writeErr(w, 403, "forbidden", "只有项目管理员可以改指派")
			return
		}
		if _, ok := a.store.MemberRole(task.ProjectID, *patch.AssigneeID); !ok {
			writeErr(w, 400, "invalid", "被指派人不是项目成员")
			return
		}
	}
	if !canEdit(role, task, user.ID) {
		writeErr(w, 403, "forbidden", "只能编辑指派给自己的任务")
		return
	}
	updated, err := a.store.UpdateTask(task.ID, patch)
	if err != nil {
		mapStoreErr(w, err, 404)
		return
	}
	writeJSON(w, 200, a.taskWithAssignee(updated))
}

// POST /api/tasks/{taskID}/move —— 流转 + 可选整列重排
func (a *API) moveTask(w http.ResponseWriter, r *http.Request) {
	task, role, ok := a.taskAccess(w, r)
	if !ok {
		return
	}
	if !canEdit(role, task, userFrom(r).ID) {
		writeErr(w, 403, "forbidden", "只能流转指派给自己的任务")
		return
	}
	var in types.TaskMove
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	updated, err := a.store.MoveTask(task.ID, in.StatusID, userFrom(r).ID, in.ColumnIDs)
	if err != nil {
		mapStoreErr(w, err, 400)
		return
	}
	writeJSON(w, 200, a.taskWithAssignee(updated))
}

// POST /api/tasks/{taskID}/progress —— 设进度（0-100，打满自动流转，v1 语义）
func (a *API) setProgress(w http.ResponseWriter, r *http.Request) {
	task, role, ok := a.taskAccess(w, r)
	if !ok {
		return
	}
	if !canEdit(role, task, userFrom(r).ID) {
		writeErr(w, 403, "forbidden", "只能更新指派给自己的任务")
		return
	}
	var in types.TaskProgress
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	updated, err := a.store.SetProgress(task.ID, userFrom(r).ID, in.Progress)
	if err != nil {
		mapStoreErr(w, err, 404)
		return
	}
	writeJSON(w, 200, a.taskWithAssignee(updated))
}

// POST /api/tasks/{taskID}/archive —— 单卡归档
func (a *API) archiveTask(w http.ResponseWriter, r *http.Request) {
	task, role, ok := a.taskAccess(w, r)
	if !ok {
		return
	}
	if !canEdit(role, task, userFrom(r).ID) {
		writeErr(w, 403, "forbidden", "只能归档指派给自己的任务")
		return
	}
	if err := a.store.ArchiveTasks([]int64{task.ID}, userFrom(r).ID); err != nil {
		mapStoreErr(w, err, 404)
		return
	}
	w.WriteHeader(204)
}

// POST /api/projects/{projectID}/tasks/archive —— 批量归档（成员只能归档自己的，管理层任意）
func (a *API) archiveBatch(w http.ResponseWriter, r *http.Request) {
	pid := projectIDFrom(r)
	role := roleFrom(r)
	user := userFrom(r)
	var in types.ArchiveBatch
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	ids := make([]int64, 0, len(in.IDs))
	for _, id := range in.IDs {
		t, err := a.store.GetTask(id)
		if err != nil || t == nil || t.ProjectID != pid {
			continue // 脏 id 跳过，归档是幂等操作
		}
		if !canEdit(role, t, user.ID) {
			writeErr(w, 403, "forbidden", "只能归档指派给自己的任务")
			return
		}
		ids = append(ids, id)
	}
	if err := a.store.ArchiveTasks(ids, user.ID); err != nil {
		mapStoreErr(w, err, 404)
		return
	}
	w.WriteHeader(204)
}

// POST /api/tasks/{taskID}/unarchive —— 恢复到任意状态（不走流转校验）
func (a *API) unarchiveTask(w http.ResponseWriter, r *http.Request) {
	task, role, ok := a.taskAccess(w, r)
	if !ok {
		return
	}
	if !canEdit(role, task, userFrom(r).ID) {
		writeErr(w, 403, "forbidden", "只能恢复指派给自己的任务")
		return
	}
	var in types.TaskUnarchive
	if err := decodeBody(r, &in); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	updated, err := a.store.UnarchiveTask(task.ID, in.StatusID, userFrom(r).ID)
	if err != nil {
		mapStoreErr(w, err, 400)
		return
	}
	writeJSON(w, 200, a.taskWithAssignee(updated))
}

// DELETE /api/tasks/{taskID}
func (a *API) deleteTask(w http.ResponseWriter, r *http.Request) {
	task, role, ok := a.taskAccess(w, r)
	if !ok {
		return
	}
	if !canEdit(role, task, userFrom(r).ID) {
		writeErr(w, 403, "forbidden", "只能删除指派给自己的任务")
		return
	}
	if err := a.store.DeleteTask(task.ID); err != nil {
		mapStoreErr(w, err, 404)
		return
	}
	w.WriteHeader(204)
}

func toTaskType(t store.TaskRow, assigneeUsername string) types.Task {
	return types.Task{
		ID: t.ID, ProjectID: t.ProjectID, StatusID: t.StatusID,
		AssigneeID: t.AssigneeID, AssigneeUsername: assigneeUsername, CreatedBy: t.CreatedBy,
		Title: t.Title, Description: t.Description, Position: t.Position, Progress: t.Progress,
		ArchivedAt: t.ArchivedAt, StartAt: t.StartAt, DueAt: t.DueAt,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, CompletedAt: t.CompletedAt,
	}
}

// taskWithAssignee 补齐 assignee 用户名（响应里管理员视图要看）
func (a *API) taskWithAssignee(t store.TaskRow) types.Task {
	name := ""
	if u, err := a.store.UserByID(t.AssigneeID); err == nil && u != nil {
		name = u.Username
	}
	return toTaskType(t, name)
}
