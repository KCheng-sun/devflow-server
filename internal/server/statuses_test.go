package server

import (
	"fmt"
	"strings"
	"testing"
)

// Task 10：状态整表保存校验（v1 同款规则）
func TestStatusesValidation(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "validator")
	pid := createProjectByName(t, r, tok, "校验场")
	sts := statusesOf(t, r, tok, pid)

	// 空列表 → 400
	if w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/statuses", pid), []map[string]any{}, tok); w.Code != 400 {
		t.Fatalf("empty statuses: %d", w.Code)
	}
	// 无 is_done → 400
	bad := buildStatusInputs(sts, func(i int, in map[string]any) {
		in["is_done"] = false
	})
	if w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/statuses", pid), bad, tok); w.Code != 400 {
		t.Fatalf("no done status: %d", w.Code)
	}
	// 重名 → 400
	dup := buildStatusInputs(sts, func(i int, in map[string]any) {
		if i == 1 {
			in["name"] = "待办"
		}
	})
	if w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/statuses", pid), dup, tok); w.Code != 400 {
		t.Fatalf("dup names: %d", w.Code)
	}
	// 合法整表保存（改名走两阶段路径）
	renamed := buildStatusInputs(sts, func(i int, in map[string]any) {
		if i == 0 {
			in["name"] = "新待办"
		}
	})
	if w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/statuses", pid), renamed, tok); w.Code != 200 {
		t.Fatalf("rename via full-save: %d %s", w.Code, w.Body.String())
	}
	if sts2 := statusesOf(t, r, tok, pid); sts2[0]["name"] != "新待办" {
		t.Fatalf("rename not applied: %v", sts2[0])
	}
	// 非成员保存 → 404
	memberTok := registerAndLogin(t, r, fm, "guest")
	if w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/statuses", pid), renamed, memberTok); w.Code != 404 {
		t.Fatalf("non-member save statuses: %d", w.Code)
	}
}

// 删除被任务占用的状态 → 400
func TestDeleteReferencedStatusRejected(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "cleaner")
	pid := createProjectByName(t, r, tok, "清理间")
	sts := statusesOf(t, r, tok, pid)
	mustCreateTask(t, r, tok, pid, statusIDAt(sts, 0), 0, "占住状态的任务")

	// 整表保存时不带状态 0 → 应 400
	dropFirst := buildStatusInputs(sts[1:], func(_ int, _ map[string]any) {})
	w := do(t, r, "PUT", fmt.Sprintf("/api/projects/%d/statuses", pid), dropFirst, tok)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "不能删除") {
		t.Fatalf("drop referenced status: %d %s", w.Code, w.Body.String())
	}
}
