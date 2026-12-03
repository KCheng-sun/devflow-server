package server

import (
	"html/template"
	"net/http"

	"github.com/go-chi/chi/v5"
)

var pageTpl = template.Must(template.New("p").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>{{.Title}}</title>
<style>body{font-family:'Segoe UI','Microsoft YaHei',sans-serif;background:#f3f4f6;display:flex;
align-items:center;justify-content:center;height:100vh;margin:0}
.card{background:#fff;border-radius:12px;padding:32px 40px;box-shadow:0 4px 16px rgba(0,0,0,.08);max-width:420px;text-align:center}
h1{font-size:20px;color:#111827;margin:0 0 12px}p{color:#6b7280;font-size:14px;line-height:1.6;margin:0}
code{background:#f3f4f6;padding:2px 6px;border-radius:4px;font-size:13px}</style></head>
<body><div class="card"><h1>{{.Title}}</h1><p>{{.Body}}</p></div></body></html>`))

func writePage(w http.ResponseWriter, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = pageTpl.Execute(w, map[string]string{"Title": title, "Body": body})
}

// GET /verify/{code} —— 邮箱验证落地页
func (a *API) verifyLanding(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")
	uid, err := a.store.ConsumeVerifyCode(code)
	if err != nil {
		writePage(w, "验证失败", "链接无效或已失效，请回客户端重新发送验证邮件。")
		return
	}
	if err := a.store.SetEmailVerified(uid); err != nil {
		writePage(w, "验证失败", "服务器繁忙，请稍后重试。")
		return
	}
	writePage(w, "验证成功", "邮箱验证完成，请回 DevFlow 客户端登录。")
}

// GET /join/{token} —— 邀请落地页（公开）
func (a *API) joinLanding(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	_, name, err := a.store.InviteProject(token)
	if err != nil {
		writePage(w, "邀请失效", "链接无效、已被使用或已过期，请联系项目管理员重新生成。")
		return
	}
	writePage(w, "加入项目「"+template.HTMLEscapeString(name)+"」",
		"新用户：在 DevFlow 客户端注册页粘贴本链接里的邀请码即可注册并加入。<br>已注册用户：打开客户端，在「加入项目」里粘贴本链接。<br><br><code>"+template.HTMLEscapeString(token)+"</code>")
}

// POST /api/join/{token} —— 已登录用户凭 token 加入项目
func (a *API) joinProject(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if err := a.store.ConsumeInvite(token, userFrom(r).ID); err != nil {
		writeErr(w, 410, "invite_invalid", "邀请链接无效、已被使用或已过期")
		return
	}
	w.WriteHeader(204)
}
