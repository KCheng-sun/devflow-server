package server

import (
	"log"
	"net/http"
	"regexp"
	"strings"

	"devflow/server/internal/auth"
	"devflow/server/internal/store"
	"devflow/server/internal/types"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

type registerReq struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	Password    string `json:"password"`
	InviteToken string `json:"invite_token"`
}

// POST /api/auth/register —— 注册成功不返回 token，验证邮箱后才能登录
func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	if !usernameRe.MatchString(req.Username) {
		writeErr(w, 400, "invalid", "用户名需 3-32 位字母/数字/下划线")
		return
	}
	if !strings.Contains(req.Email, "@") || len(req.Email) > 255 {
		writeErr(w, 400, "invalid", "邮箱格式不正确")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, 400, "invalid", "密码至少 8 位")
		return
	}
	// 邀请码先行校验，坏码不建用户
	if req.InviteToken != "" {
		if _, _, err := a.store.InviteProject(req.InviteToken); err != nil {
			writeErr(w, 400, "invite_invalid", "邀请链接无效或已失效")
			return
		}
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, 500, "internal", "服务开小差了")
		return
	}
	uid, err := a.store.CreateUser(req.Username, req.Email, hash)
	if err != nil {
		if err == store.ErrDuplicate {
			writeErr(w, 409, "duplicate", "用户名或邮箱已被注册")
			return
		}
		writeErr(w, 500, "internal", "服务开小差了")
		return
	}
	if err := a.sendVerification(uid, req.Email); err != nil {
		log.Printf("[mail] 注册验证邮件发送失败 email=%s err=%v", req.Email, err)
		_ = a.store.DeleteUser(uid) // 回滚半截账号，别占住用户名/邮箱
		writeErr(w, 500, "mail_failed", "验证邮件发送失败，请稍后重试")
		return
	}
	if req.InviteToken != "" {
		if err := a.store.ConsumeInvite(req.InviteToken, uid); err != nil {
			// 注册已成功，入项目失败降级为普通注册（token 竞态被别人用掉）
			_ = err
		}
	}
	user, _ := a.store.UserByID(uid)
	writeJSON(w, 201, map[string]any{"user": toUser(user)})
}

func (a *API) sendVerification(userID int64, email string) error {
	code, err := a.store.CreateVerifyCode(userID)
	if err != nil {
		return err
	}
	return a.mailer.SendVerification(email, a.baseURL+"/verify/"+code)
}

type loginReq struct {
	Account  string `json:"account"`
	Password string `json:"password"`
}

// POST /api/auth/login
func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	user, err := a.store.UserByEmailOrAccount(req.Account)
	if err != nil {
		writeErr(w, 500, "internal", "服务开小差了")
		return
	}
	if user == nil || !auth.VerifyPassword(user.PasswordHash, req.Password) {
		writeErr(w, 401, "unauthorized", "账号或密码错误")
		return
	}
	if !user.EmailVerified {
		writeErr(w, 403, "email_unverified", "邮箱尚未验证，请查收验证邮件")
		return
	}
	token, err := a.store.CreateSession(user.ID)
	if err != nil {
		writeErr(w, 500, "internal", "服务开小差了")
		return
	}
	writeJSON(w, 200, map[string]any{"token": token, "user": toUser(user)})
}

// POST /api/auth/logout —— 吊销当前 token
func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	sha, _ := r.Context().Value(ctxTokenSha).(string)
	if err := a.store.RevokeSession(sha); err != nil {
		writeErr(w, 500, "internal", "服务开小差了")
		return
	}
	w.WriteHeader(204)
}

// GET /api/me
func (a *API) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, toUser(userFrom(r)))
}

// POST /api/auth/resend —— 凭邮箱重发验证邮件（无鉴权：未验证用户拿不到 token）
// 不存在/已验证都回 204，不暴露邮箱是否注册过
func (a *API) resend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, 400, "bad_request", "请求格式错误")
		return
	}
	user, err := a.store.UserByEmailOrAccount(req.Email)
	if err != nil {
		writeErr(w, 500, "internal", "服务开小差了")
		return
	}
	if user == nil || user.EmailVerified {
		w.WriteHeader(204)
		return
	}
	if err := a.sendVerification(user.ID, user.Email); err != nil {
		writeErr(w, 500, "mail_failed", "验证邮件发送失败，请稍后重试")
		return
	}
	w.WriteHeader(204)
}

func toUser(u *store.UserRow) types.User {
	if u == nil {
		return types.User{}
	}
	return types.User{ID: u.ID, Username: u.Username, Email: u.Email, EmailVerified: u.EmailVerified}
}
