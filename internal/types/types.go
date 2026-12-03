package types

//go:generate go run github.com/gzuidhof/tygo generate

// API 契约类型：单一事实来源，tygo 生成 ../devflow/src/shared/api-types.ts。
// json tag 即 API 字段名，改动需同步重新生成。

type User struct {
	ID            int64  `json:"id"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
}

type Project struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"` // owner | admin | member
	CreatedAt string `json:"created_at"`
}

type Member struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	JoinedAt string `json:"joined_at"`
}

type Status struct {
	ID              int64    `json:"id"`
	Name            string   `json:"name"`
	Position        int64    `json:"position"`
	Color           *string  `json:"color"`
	IsDone          bool     `json:"is_done"`
	ProgressEnabled bool     `json:"progress_enabled"`
	AllowedNext     []int64  `json:"allowed_next"`
}

type StatusInput struct {
	Key             string   `json:"key"`
	ID              *int64   `json:"id"`
	Name            string   `json:"name"`
	Color           *string  `json:"color"`
	IsDone          bool     `json:"is_done"`
	ProgressEnabled bool     `json:"progress_enabled"`
	AllowedNext     []string `json:"allowed_next"` // 引用同批次 key
}

type Task struct {
	ID               int64   `json:"id"`
	ProjectID        int64   `json:"project_id"`
	StatusID         int64   `json:"status_id"`
	AssigneeID       int64   `json:"assignee_id"`
	AssigneeUsername string  `json:"assignee_username"`
	CreatedBy        int64   `json:"created_by"`
	Title            string  `json:"title"`
	Description      string  `json:"description"`
	Position         int64   `json:"position"`
	Progress         int64   `json:"progress"`
	ArchivedAt       *string `json:"archived_at"`
	StartAt          *string `json:"start_at"`
	DueAt            *string `json:"due_at"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
	CompletedAt      *string `json:"completed_at"`
}

type TaskCreate struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	StatusID    int64   `json:"status_id"`
	AssigneeID  int64   `json:"assignee_id"`
	StartAt     *string `json:"start_at"`
	DueAt       *string `json:"due_at"`
}

type TaskPatch struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	AssigneeID  *int64  `json:"assignee_id"`
	StartAt     *string `json:"start_at"`
	DueAt       *string `json:"due_at"`
}

type TaskMove struct {
	StatusID  int64   `json:"status_id"`
	ColumnIDs []int64 `json:"column_ids"` // 目标列完整新顺序（含被移任务）；空 = 追加列尾
}

type TaskProgress struct {
	Progress int64 `json:"progress"`
}

type TaskUnarchive struct {
	StatusID int64 `json:"status_id"`
}

type ArchiveBatch struct {
	IDs []int64 `json:"ids"`
}

type MyTask struct {
	Task            Task `json:"task"`
	RemindedUpcoming bool `json:"reminded_upcoming"`
	RemindedDue     bool `json:"reminded_due"`
}

type TaskEvent struct {
	ID           int64  `json:"id"`
	ProjectID    int64  `json:"project_id"`
	TaskID       int64  `json:"task_id"`
	ActorID      int64  `json:"actor_id"`
	ActorUsername string `json:"actor_username"`
	TaskTitle    string `json:"task_title"`
	Type         string `json:"type"` // created | moved | progress | archived | unarchived
	Detail       string `json:"detail"`
	CreatedAt    string `json:"created_at"`
}

type Invite struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expires_at"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
