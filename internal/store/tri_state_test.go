package store

import (
	"encoding/json"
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

// 整表保存复用出厂状态名（v1 迁移场景）：旧顺序会在真名阶段撞 UNIQUE
func TestSaveStatusesReuseSeededNames(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.CreateUser("bob", "b@x.dev", "hashhash"); err != nil {
		t.Fatal(err)
	}
	proj, err := s.CreateProject(1, "p2")
	if err != nil {
		t.Fatal(err)
	}
	// 无 id 整表写入，名字与出厂的「待办/完成」重叠
	got, err := s.SaveStatuses(proj.ID, []types.StatusInput{
		{Key: "k1", Name: "待办", AllowedNext: []string{"k2"}},
		{Key: "k2", Name: "开发中", AllowedNext: []string{"k1"}},
		{Key: "k3", Name: "完成", IsDone: true},
	})
	if err != nil {
		t.Fatalf("整表同名替换应成功: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("应剩 3 个状态，得到 %d", len(got))
	}
	if got[0].Name != "待办" || got[2].Name != "完成" {
		t.Fatalf("状态名顺序不对: %+v", got)
	}
	// allowed_next 引用已换成新 id
	var ids []int64
	_ = json.Unmarshal([]byte(got[0].AllowedNext), &ids)
	if len(ids) != 1 || ids[0] != got[1].ID {
		t.Fatalf("allowed_next 应指向新行: %+v", ids)
	}
}
