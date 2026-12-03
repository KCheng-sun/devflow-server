package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"devflow/server/internal/mail"
	"devflow/server/internal/store"
)

type Config struct {
	Store   *store.Store
	Mailer  mail.Mailer
	BaseURL string
}

type API struct {
	store   *store.Store
	mailer  mail.Mailer
	baseURL string
}

// New 组装全部路由；Store/Mailer 为 nil 时仅 health 可用（Task 1 脚手架态）
func New(cfg Config) *chi.Mux {
	a := &API{store: cfg.Store, mailer: cfg.Mailer, baseURL: cfg.BaseURL}
	r := chi.NewRouter()

	r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})

	// 公开 + 限流（每 IP 每分钟 5 次）
	r.Group(func(r chi.Router) {
		r.Use(rateLimit(5))
		r.Post("/api/auth/register", a.register)
		r.Post("/api/auth/login", a.login)
		r.Get("/verify/{code}", a.verifyLanding)
	})

	if a.store == nil {
		return r // 脚手架态：到此为止
	}

	r.Group(func(r chi.Router) {
		r.Use(a.requireAuth)
		r.Use(rateLimit(5))
		r.Post("/api/auth/resend", a.resend)
	})

	r.Group(func(r chi.Router) {
		r.Use(a.requireAuth)
		r.Post("/api/auth/logout", a.logout)
		r.Get("/api/me", a.me)
		r.Get("/api/me/tasks", a.myTasks)
		r.Get("/api/me/settings", a.getSettings)
		r.Put("/api/me/settings", a.putSettings)
		r.Post("/api/join/{token}", a.joinProject)

		r.Post("/api/projects", a.createProject)
		r.Get("/api/projects", a.listProjects)

		r.Route("/api/projects/{projectID}", func(r chi.Router) {
			r.Use(a.requireMember)
			r.Get("/members", a.listMembers)
			r.Get("/statuses", a.listStatuses)
			r.Get("/tasks", a.listTasks)
			r.Get("/events", a.listEvents)
			r.Post("/tasks", a.createTask)
			r.Post("/tasks/archive", a.archiveBatch)

			r.Group(func(r chi.Router) {
				r.Use(a.requireAdmin)
				r.Post("/invites", a.createInvite)
				r.Put("/statuses", a.saveStatuses)
				r.Put("/members/{userID}", a.setMemberRole)
				r.Delete("/members/{userID}", a.removeMember)
				r.Patch("/", a.renameProject)  // owner only（handler 内校验）
				r.Delete("/", a.deleteProject) // owner only（handler 内校验）
			})
		})

		r.Route("/api/tasks/{taskID}", func(r chi.Router) {
			r.Patch("/", a.patchTask)
			r.Post("/move", a.moveTask)
			r.Post("/progress", a.setProgress)
			r.Post("/archive", a.archiveTask)
			r.Post("/unarchive", a.unarchiveTask)
			r.Delete("/", a.deleteTask)
			r.Post("/remind/{kind}", a.ackReminder)
		})
	})

	// 邀请落地页（公开）
	r.Get("/join/{token}", a.joinLanding)
	return r
}

var _ = store.ErrNotFound // 保持 store 引用（脚手架态编译）
