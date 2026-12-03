package store

import (
	"testing"

	"devflow/server/internal/types"
)

// 三态语义：JSON 缺省 = 不改；"" = 清空；ISO = 设置
func TestUpdateTaskEmptyStringClearsDates(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.CreateUser("alice", "a@x.dev", "hashhash"); err != nil {
		t.Fatal(err)
	}
	proj, err := s.CreateProject(1, "p")
	if err != nil {
		t.Fatal(err)
	}
	statuses, err := s.ListStatuses(proj.ID) // CreateProject 已播种默认状态
	if err != nil {
		t.Fatal(err)
	}

	due := "2026-12-10T10:00:00Z"
	task, err := s.CreateTask(proj.ID, 1, 1, types.TaskCreate{Title: "t", StatusID: statuses[0].ID, DueAt: &due})
	if err != nil {
		t.Fatal(err)
	}
	if task.DueAt == nil {
		t.Fatal("创建时应带 due_at")
	}

	empty := ""
	patched, err := s.UpdateTask(task.ID, types.TaskPatch{DueAt: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if patched.DueAt != nil {
		t.Fatalf("空串应清空 due_at，得到 %q", *patched.DueAt)
	}

	// 只改标题：nil patch 不改日期
	title := "t2"
	p2, err := s.UpdateTask(task.ID, types.TaskPatch{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	if p2.DueAt != nil {
		t.Fatalf("缺省不应改日期，得到 %q", *p2.DueAt)
	}

	// 建任务时就传 ""：存 NULL
	tk, err := s.CreateTask(proj.ID, 1, 1, types.TaskCreate{Title: "u", StatusID: statuses[0].ID, StartAt: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if tk.StartAt != nil {
		t.Fatalf("创建时空串应存 NULL，得到 %q", *tk.StartAt)
	}
}
