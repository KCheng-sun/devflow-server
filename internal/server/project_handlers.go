package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"devflow/server/internal/types"
)

type nameReq struct {
	Name string `json:"name"`
}

// POST /api/projects —— 任意已登录用户可建项目（自己成为 owner）
func (a *API) createProject(w http.ResponseWriter, r *http.Request) {
	var req nameReq
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 100 {
		writeErr(w, 400, "invalid", "项目名需 1-100 个字符")
		return
	}
	user := userFrom(r)
	pinfo, err := a.store.CreateProject(user.ID, req.Name)
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	writeJSON(w, 201, types.Project{ID: pinfo.ID, Name: pinfo.Name, Role: pinfo.Role, CreatedAt: pinfo.CreatedAt})
}

// GET /api/projects —— 我参与的 + 我的角色
func (a *API) listProjects(w http.ResponseWriter, r *http.Request) {
	infos, err := a.store.ListMyProjects(userFrom(r).ID)
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	out := make([]types.Project, len(infos))
	for i, p := range infos {
		out[i] = types.Project{ID: p.ID, Name: p.Name, Role: p.Role, CreatedAt: p.CreatedAt}
	}
	writeJSON(w, 200, out)
}

// PATCH /api/projects/{projectID} —— 改名（owner only）
func (a *API) renameProject(w http.ResponseWriter, r *http.Request) {
	if roleFrom(r) != "owner" {
		writeErr(w, 403, "forbidden", "只有项目创建人可以改名")
		return
	}
	var req nameReq
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 100 {
		writeErr(w, 400, "invalid", "项目名需 1-100 个字符")
		return
	}
	if err := a.store.RenameProject(projectIDFrom(r), req.Name); err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	w.WriteHeader(204)
}

// DELETE /api/projects/{projectID} —— 删除项目（owner only，连带全部数据）
func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) {
	if roleFrom(r) != "owner" {
		writeErr(w, 403, "forbidden", "只有项目创建人可以删除项目")
		return
	}
	if err := a.store.DeleteProject(projectIDFrom(r)); err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	w.WriteHeader(204)
}

// GET /api/projects/{projectID}/members
func (a *API) listMembers(w http.ResponseWriter, r *http.Request) {
	ms, err := a.store.ListMembers(projectIDFrom(r))
	if err != nil {
		mapStoreErr(w, err, 500)
		return
	}
	out := make([]types.Member, len(ms))
	for i, m := range ms {
		out[i] = types.Member{UserID: m.UserID, Username: m.Username, Role: m.Role, JoinedAt: m.JoinedAt}
	}
	writeJSON(w, 200, out)
}

type roleReq struct {
	Role string `json:"role"`
}

// PUT /api/projects/{projectID}/members/{userID} —— 任免管理员（owner only）
func (a *API) setMemberRole(w http.ResponseWriter, r *http.Request) {
	if roleFrom(r) != "owner" {
		writeErr(w, 403, "forbidden", "只有项目创建人可以任免管理员")
		return
	}
	uid, err := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
	if err != nil {
		writeErr(w, 400, "bad_request", "用户 id 无效")
		return
	}
	var req roleReq
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	pid := projectIDFrom(r)
	// 不能动 owner（自己）
	targetRole, ok := a.store.MemberRole(pid, uid)
	if !ok {
		writeErr(w, 404, "not_found", "该用户不是项目成员")
		return
	}
	if targetRole == "owner" {
		writeErr(w, 403, "forbidden", "不能变更项目创建人的角色")
		return
	}
	if err := a.store.SetMemberRole(pid, uid, req.Role); err != nil {
		mapStoreErr(w, err, 404)
		return
	}
	w.WriteHeader(204)
}

// DELETE /api/projects/{projectID}/members/{userID} —— 移除成员
// 规则：admin 只能移普通成员；owner 可移除除自己外的任何人
func (a *API) removeMember(w http.ResponseWriter, r *http.Request) {
	uid, err := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
	if err != nil {
		writeErr(w, 400, "bad_request", "用户 id 无效")
		return
	}
	pid := projectIDFrom(r)
	actor := userFrom(r)
	if uid == actor.ID {
		writeErr(w, 403, "forbidden", "不能移除自己")
		return
	}
	targetRole, ok := a.store.MemberRole(pid, uid)
	if !ok {
		writeErr(w, 404, "not_found", "该用户不是项目成员")
		return
	}
	if roleFrom(r) == "admin" && targetRole != "member" {
		writeErr(w, 403, "forbidden", "管理员只能移除普通成员")
		return
	}
	// 名下还有任务（含归档）的成员不能移除，避免任务悬空指派
	if n, err := a.store.CountMemberTasks(pid, uid); err != nil {
		writeErr(w, 500, "internal", "服务器错误")
		return
	} else if n > 0 {
		writeErr(w, 409, "has_tasks", fmt.Sprintf("该成员名下还有 %d 个任务（含归档），先改派或删除后再移除", n))
		return
	}
	if err := a.store.RemoveMember(pid, uid); err != nil {
		mapStoreErr(w, err, 404)
		return
	}
	// 被移除者的会话还在，但下一次请求会因非成员而 404
	w.WriteHeader(204)
}
