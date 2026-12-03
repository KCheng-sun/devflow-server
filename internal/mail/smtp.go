package mail

import (
	"crypto/tls"
	"fmt"
	"net/smtp"
)

// SMTPMailer 生产发信（StartTLS；有凭据则 PLAIN 认证）
type SMTPMailer struct {
	Host     string // 不含端口
	Port     string
	Username string
	Password string
	From     string
}

func (m SMTPMailer) SendVerification(email, link string) error {
	addr := m.Host + ":" + m.Port
	subject := "DevFlow 邮箱验证"
	body := "点击链接完成验证（24 小时内有效）：\n\n" + link + "\n\n如果你没有注册过 DevFlow，请忽略本邮件。"
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		m.From, email, subject, body)

	var auth smtp.Auth
	if m.Username != "" {
		auth = smtp.PlainAuth("", m.Username, m.Password, m.Host)
	}
	return smtp.SendMail(addr, auth, m.From, []string{email}, []byte(msg))
}

var _ Mailer = SMTPMailer{}
var _ Mailer = LogMailer{}

// tlsConfig 供外部按需启用（当前未用，保留给将来 implicit TLS 端口）
var tlsConfig = &tls.Config{ServerName: "", MinVersion: tls.VersionTLS12}
