package server

import (
	"encoding/json"
	"fmt"
	"testing"

)

// Review Focus 3：member 请求 scope=all → 服务端强制 mine
func TestMemberScopeAllForcedToMine(t *testing.T) {
	r, st, fm := newTestServer(t)
	ownerTok := registerAndLogin(t, r, fm, "chief")
	memberTok := registerAndLogin(t, r, fm, "worker")
	pid := createProjectByName(t, r, ownerTok, "工地")
	addMemberDirect(t, st, pid, "worker", "member")

	s1 := firstStatusID(t, r, ownerTok, pid)
	mustCreateTask(t, r, ownerTok, pid, s1, 0, "老板的任务") // owner 自指派
	mustCreateTask(t, r, memberTok, pid, s1, 0, "工人的任务")

	var mine, all []map[string]any
	w := do(t, r, "GET", fmt.Sprintf("/api/projects/%d/tasks?scope=mine", pid), nil, memberTok)
	_ = json.Unmarshal(w.Body.Bytes(), &mine)
	w = do(t, r, "GET", fmt.Sprintf("/api/projects/%d/tasks?scope=all", pid), nil, memberTok)
	_ = json.Unmarshal(w.Body.Bytes(), &all)
	if len(mine) != 1 || len(all) != 1 {
		t.Fatalf("member scope=all must equal mine: mine=%d all=%d", len(mine), len(all))
	}
	// 管理层 scope=all 能看到 2 条
	w = do(t, r, "GET", fmt.Sprintf("/api/projects/%d/tasks?scope=all", pid), nil, ownerTok)
	_ = json.Unmarshal(w.Body.Bytes(), &all)
	if len(all) != 2 {
		t.Fatalf("owner scope=all: %d", len(all))
	}
	// 管理层 scope=mine 只看自己
	w = do(t, r, "GET", fmt.Sprintf("/api/projects/%d/tasks?scope=mine", pid), nil, ownerTok)
	_ = json.Unmarshal(w.Body.Bytes(), &mine)
	if len(mine) != 1 {
		t.Fatalf("owner scope=mine: %d", len(mine))
	}
}

// Review Focus 4：move 违反 allowed_next → 400
func TestMoveRejectedOutsideAllowedNext(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "mover")
	pid := createProjectByName(t, r, tok, "流水线")
	sts := statusesOf(t, r, tok, pid)
	s1, s4 := statusIDAt(sts, 0), statusIDAt(sts, 3) // 待办 → 完成：不在 allowed_next
	taskID := mustCreateTask(t, r, tok, pid, s1, 0, "跳级任务")
	w := do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", taskID), map[string]any{"status_id": s4}, tok)
	if w.Code != 400 {
		t.Fatalf("illegal move: got %d %s", w.Code, w.Body.String())
	}
	// 合法移动：待办 → 进行中
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", taskID), map[string]any{"status_id": statusIDAt(sts, 1)}, tok)
	if w.Code != 200 {
		t.Fatalf("legal move: got %d %s", w.Code, w.Body.String())
	}
	// 非法：目标状态不存在
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", taskID), map[string]any{"status_id": 99999}, tok)
	if w.Code != 400 {
		t.Fatalf("unknown status: got %d", w.Code)
	}
}

// 列重排：column_ids 决定顺序；完成态置 completed_at、progress 清零；流出完成态清空
func TestMoveColumnReorderAndCompletedAt(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "sorter")
	pid := createProjectByName(t, r, tok, "排序场")
	sts := statusesOf(t, r, tok, pid)
	s1, s2, s4 := statusIDAt(sts, 0), statusIDAt(sts, 1), statusIDAt(sts, 3)
	a := mustCreateTask(t, r, tok, pid, s1, 0, "A")
	b := mustCreateTask(t, r, tok, pid, s1, 0, "B")

	// A 移到 s2，带 column_ids [B, A]（B 也在同一目标列？B 还在 s1 —— column_ids 只应含目标列成员）
	// 正确用法：把 B 也移过去后整列重排
	do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", b), map[string]any{"status_id": s2}, tok)
	w := do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", a), map[string]any{"status_id": s2, "column_ids": []int64{b, a}}, tok)
	if w.Code != 200 {
		t.Fatalf("move with column: %d %s", w.Code, w.Body.String())
	}
	tasks := tasksOf(t, r, tok, pid)
	pos := map[string]float64{}
	for _, tk := range tasks {
		pos[tk["title"].(string)] = tk["position"].(float64)
	}
	if pos["B"] >= pos["A"] {
		t.Fatalf("column order not applied: %v", pos)
	}

	// 流入完成态（合法链：进行中 → 待验证 → 完成）
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/progress", a), map[string]any{"progress": 50}, tok)
	if w.Code != 200 {
		t.Fatalf("progress: %d", w.Code)
	}
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", a), map[string]any{"status_id": statusIDAt(sts, 2)}, tok)
	if w.Code != 200 {
		t.Fatalf("move to verify: %d %s", w.Code, w.Body.String())
	}
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", a), map[string]any{"status_id": s4}, tok)
	if w.Code != 200 {
		t.Fatalf("move to done: %d %s", w.Code, w.Body.String())
	}
	for _, tk := range tasksOf(t, r, tok, pid) {
		if tk["title"] == "A" {
			if tk["completed_at"] == nil || tk["progress"].(float64) != 0 {
				t.Fatalf("completed_at/progress after done: %v", tk)
			}
		}
	}
	// 流出完成态 → completed_at 清空
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", a), map[string]any{"status_id": s2}, tok)
	if w.Code != 200 {
		t.Fatalf("move out of done: %d", w.Code)
	}
	for _, tk := range tasksOf(t, r, tok, pid) {
		if tk["title"] == "A" && tk["completed_at"] != nil {
			t.Fatalf("completed_at should be cleared: %v", tk)
		}
	}
}

// 进度打满 100 自动流转（v1 语义：progress_enabled 状态）
func TestProgressAutoFlow(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "driver")
	pid := createProjectByName(t, r, tok, "自动线")
	sts := statusesOf(t, r, tok, pid)
	// 给「进行中」开 progress_enabled
	w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/statuses", pid), buildStatusInputs(sts, func(i int, in map[string]any) {
		if sts[i]["name"] == "进行中" {
			in["progress_enabled"] = true
		}
	}), tok)
	if w.Code != 200 {
		t.Fatalf("save statuses: %d %s", w.Code, w.Body.String())
	}
	s2 := statusIDAt(sts, 1)
	taskID := mustCreateTask(t, r, tok, pid, s2, 0, "自动流转任务")
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/progress", taskID), map[string]any{"progress": 100}, tok)
	if w.Code != 200 {
		t.Fatalf("progress 100: %d %s", w.Code, w.Body.String())
	}
	for _, tk := range tasksOf(t, r, tok, pid) {
		if tk["id"].(float64) == float64(taskID) {
			if tk["status_id"].(float64) != float64(statusIDAt(sts, 2)) { // → 待验证
				t.Fatalf("auto-flow target: %v", tk["status_id"])
			}
		}
	}
}

// Review Focus 5：due_at 修改后提醒标志清零
func TestDueChangeResetsReminders(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "sleeper")
	pid := createProjectByName(t, r, tok, "闹钟厂")
	s1 := firstStatusID(t, r, tok, pid)
	taskID := mustCreateTask(t, r, tok, pid, s1, 0, "有期限的任务")

	// 先确认提醒（标志位 true）
	if w := do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/remind/due", taskID), nil, tok); w.Code != 204 {
		t.Fatalf("ack: %d %s", w.Code, w.Body.String())
	}
	mt := myTasksOf(t, r, tok)
	if len(mt) != 1 || !mt[0]["reminded_due"].(bool) {
		t.Fatalf("reminded_due should be true: %v", mt)
	}
	// 改 due_at → 标志清零
	w := do(t, r, "PATCH", fmt.Sprintf("/api/tasks/%d", taskID), map[string]any{"due_at": "2030-06-01T00:00:00Z"}, tok)
	if w.Code != 200 {
		t.Fatalf("patch due: %d %s", w.Code, w.Body.String())
	}
	mt = myTasksOf(t, r, tok)
	if len(mt) != 1 || mt[0]["reminded_due"].(bool) {
		t.Fatalf("reminded_due should be reset: %v", mt)
	}
	// 非被指派人不能确认提醒
	otherTok := registerAndLogin(t, r, fm, "nosy")
	if w := do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/remind/due", taskID), nil, otherTok); w.Code != 403 && w.Code != 404 {
		t.Fatalf("non-assignee ack: %d", w.Code)
	}
}

// 指派规则：member 建卡强制指自己；admin 可改指派；member 改指派 403；指派非成员 400
func TestAssigneeRules(t *testing.T) {
	r, st, fm := newTestServer(t)
	ownerTok := registerAndLogin(t, r, fm, "queen")
	memberTok := registerAndLogin(t, r, fm, "pawn")
	pid := createProjectByName(t, r, ownerTok, "棋盘")
	addMemberDirect(t, st, pid, "pawn", "member")
	s1 := firstStatusID(t, r, ownerTok, pid)

	// member 建卡时试图指派给 owner → 强制自己
	w := do(t, r, "POST", fmt.Sprintf("/api/projects/%d/tasks", pid), map[string]any{
		"title": " pawn 卡 ", "status_id": s1, "assignee_id": userIDOf(t, st, "queen"),
	}, memberTok)
	if w.Code != 201 {
		t.Fatalf("member create: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		AssigneeUsername string `json:"assignee_username"`
		Title            string `json:"title"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.AssigneeUsername != "pawn" || created.Title != "pawn 卡" {
		t.Fatalf("member task forced self / title trimmed: %s", w.Body.String())
	}
	taskID := int64(0)
	for _, tk := range tasksOf(t, r, memberTok, pid) {
		taskID = int64(tk["id"].(float64))
	}
	// member 改指派 → 403
	w = do(t, r, "PATCH", fmt.Sprintf("/api/tasks/%d", taskID), map[string]any{"assignee_id": userIDOf(t, st, "queen")}, memberTok)
	if w.Code != 403 {
		t.Fatalf("member reassign: got %d", w.Code)
	}
	// admin/owner 改指派给非成员 → 400
	w = do(t, r, "PATCH", fmt.Sprintf("/api/tasks/%d", taskID), map[string]any{"assignee_id": 99999}, ownerTok)
	if w.Code != 400 {
		t.Fatalf("assign non-member: got %d %s", w.Code, w.Body.String())
	}
	// owner 改指派 → 落库生效（回归：UPDATE 曾漏写 assignee_id）
	w = do(t, r, "PATCH", fmt.Sprintf("/api/tasks/%d", taskID), map[string]any{"assignee_id": userIDOf(t, st, "queen")}, ownerTok)
	if w.Code != 200 {
		t.Fatalf("owner reassign: got %d %s", w.Code, w.Body.String())
	}
	var reassigned struct {
		AssigneeUsername string `json:"assignee_username"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &reassigned)
	if reassigned.AssigneeUsername != "queen" {
		t.Fatalf("reassign not persisted: %s", w.Body.String())
	}
	// member 编辑别人的任务 → 403（admin 建卡指派给自己）
	ownerTask := mustCreateTask(t, r, ownerTok, pid, s1, userIDOf(t, st, "queen"), "owner 自己的卡")
	w = do(t, r, "PATCH", fmt.Sprintf("/api/tasks/%d", ownerTask), map[string]any{"title": "篡改"}, memberTok)
	if w.Code != 403 {
		t.Fatalf("member edits others task: got %d", w.Code)
	}
	// member 对他人任务 move → 403
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/move", ownerTask), map[string]any{"status_id": s1}, memberTok)
	if w.Code != 403 {
		t.Fatalf("member moves others task: got %d", w.Code)
	}
}

// 归档/恢复/批量归档/删除 + 事件记录
func TestArchiveUnarchiveDeleteAndEvents(t *testing.T) {
	r, st, fm := newTestServer(t)
	ownerTok := registerAndLogin(t, r, fm, "archivist")
	memberTok := registerAndLogin(t, r, fm, "dig")
	pid := createProjectByName(t, r, ownerTok, "档案库")
	addMemberDirect(t, st, pid, "dig", "member")
	s1 := firstStatusID(t, r, ownerTok, pid)
	var s2 int64
	sts := statusesOf(t, r, ownerTok, pid)
	s2 = statusIDAt(sts, 1)

	t1 := mustCreateTask(t, r, ownerTok, pid, s1, 0, "归档我")
	t2 := mustCreateTask(t, r, memberTok, pid, s1, 0, "成员的卡")

	// member 归档 owner 的卡 → 403
	if w := do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/archive", t1), nil, memberTok); w.Code != 403 {
		t.Fatalf("member archives others: %d", w.Code)
	}
	// owner 归档 → 看板消失、archived 列表可见
	if w := do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/archive", t1), nil, ownerTok); w.Code != 204 {
		t.Fatalf("archive: %d %s", w.Code, w.Body.String())
	}
	w := do(t, r, "GET", fmt.Sprintf("/api/projects/%d/tasks?archived=1", pid), nil, ownerTok)
	var archived []map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &archived)
	if len(archived) != 1 || archived[0]["title"] != "归档我" {
		t.Fatalf("archived list: %s", w.Body.String())
	}
	// 恢复到任意状态（不走流转校验）
	w = do(t, r, "POST", fmt.Sprintf("/api/tasks/%d/unarchive", t1), map[string]any{"status_id": s2}, ownerTok)
	if w.Code != 200 {
		t.Fatalf("unarchive: %d %s", w.Code, w.Body.String())
	}
	// member 的卡 member 自己批量归档
	if w := do(t, r, "POST", fmt.Sprintf("/api/projects/%d/tasks/archive", pid), map[string]any{"ids": []int64{t2}}, memberTok); w.Code != 204 {
		t.Fatalf("batch archive: %d %s", w.Code, w.Body.String())
	}
	// member 归档他人卡 → 403
	if w := do(t, r, "POST", fmt.Sprintf("/api/projects/%d/tasks/archive", pid), map[string]any{"ids": []int64{t1}}, memberTok); w.Code != 403 {
		t.Fatalf("member batch archives others: %d", w.Code)
	}
	// 删除
	if w := do(t, r, "DELETE", fmt.Sprintf("/api/tasks/%d", t1), nil, ownerTok); w.Code != 204 {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	// 事件：created/moved/archived/unarchived 都在（member 视角只看自己的）
	w = do(t, r, "GET", fmt.Sprintf("/api/projects/%d/events?from=2000-01-01T00:00:00Z&to=2100-01-01T00:00:00Z", pid), nil, ownerTok)
	var events []map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &events)
	types := map[string]bool{}
	for _, e := range events {
		types[e["type"].(string)] = true
	}
	for _, want := range []string{"created", "archived", "unarchived"} {
		if !types[want] {
			t.Fatalf("missing event type %s in %v", want, types)
		}
	}
	// member 的事件视图：不含 owner actor 的事件
	w = do(t, r, "GET", fmt.Sprintf("/api/projects/%d/events?from=2000-01-01T00:00:00Z&to=2100-01-01T00:00:00Z", pid), nil, memberTok)
	_ = json.Unmarshal(w.Body.Bytes(), &events)
	for _, e := range events {
		if e["actor_username"] == "archivist" {
			t.Fatalf("member sees owner events: %v", e)
		}
	}
}
