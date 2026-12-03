package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"devflow/server/internal/store"
)

type ctxKey int

const (
	ctxUser ctxKey = iota
	ctxTokenSha
	ctxRole
	ctxProjectID
)

func userFrom(r *http.Request) *store.UserRow {
	u, _ := r.Context().Value(ctxUser).(*store.UserRow)
	return u
}

func roleFrom(r *http.Request) string {
	role, _ := r.Context().Value(ctxRole).(string)
	return role
}

func projectIDFrom(r *http.Request) int64 {
	pid, _ := r.Context().Value(ctxProjectID).(int64)
	return pid
}

func rank(role string) int {
	switch role {
	case "owner":
		return 3
	case "admin":
		return 2
	default:
		return 1
	}
}

// requireAuth Bearer token → 用户；未登录/会话失效 401
func (a *API) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("Authorization")
		if len(token) < 8 || token[:7] != "Bearer " {
			writeErr(w, 401, "unauthorized", "未登录")
			return
		}
		sum := sha256.Sum256([]byte(token[7:]))
		sha := hex.EncodeToString(sum[:])
		user, err := a.store.SessionUser(sha)
		if err != nil {
			log.Printf("[http] session 查询失败: %v", err)
			writeErr(w, 500, "internal", "服务开小差了")
			return
		}
		if user == nil {
			writeErr(w, 401, "unauthorized", "登录已失效，请重新登录")
			return
		}
		ctx := context.WithValue(r.Context(), ctxUser, user)
		ctx = context.WithValue(ctx, ctxTokenSha, sha)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireMember 项目成员（member 及以上）；非成员 404（不暴露项目存在性），角色入 ctx
func (a *API) requireMember(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pid, err := strconv.ParseInt(chi.URLParam(r, "projectID"), 10, 64)
		if err != nil {
			writeErr(w, 400, "bad_request", "项目 id 无效")
			return
		}
		role, ok := a.store.MemberRole(pid, userFrom(r).ID)
		if !ok {
			writeErr(w, 404, "not_found", "项目不存在")
			return
		}
		ctx := context.WithValue(r.Context(), ctxRole, role)
		ctx = context.WithValue(ctx, ctxProjectID, pid)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireAdmin admin 及以上
func (a *API) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rank(roleFrom(r)) < 2 {
			writeErr(w, 403, "forbidden", "需要项目管理员权限")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"code": code, "message": msg})
}

func decodeBody(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

// mapStoreErr store 错误 → HTTP 状态码；未识别的按 500
func mapStoreErr(w http.ResponseWriter, err error, notFoundStatus int) bool {
	switch e := err.(type) {
	case nil:
		return false
	case *store.ValidationError:
		writeErr(w, 400, "invalid", e.Msg)
		return true
	}
	if err == store.ErrDuplicate {
		writeErr(w, 409, "duplicate", "已存在")
		return true
	}
	if err == store.ErrNotFound {
		writeErr(w, notFoundStatus, "not_found", "不存在或已失效")
		return true
	}
	log.Printf("[http] 未识别的 store 错误: %v", err)
	writeErr(w, 500, "internal", "服务开小差了")
	return true
}
