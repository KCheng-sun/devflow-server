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
	if m.Port == "465" { // 隐式 TLS 端口：net/smtp 的 SendMail 只做 STARTTLS
		return m.sendTLS(addr, auth, email, msg)
	}
	return smtp.SendMail(addr, auth, m.From, []string{email}, []byte(msg))
}

func (m SMTPMailer) sendTLS(addr string, auth smtp.Auth, to, msg string) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}
	defer conn.Close()
	c, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(m.From); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

var _ Mailer = SMTPMailer{}
var _ Mailer = LogMailer{}

// tlsConfig 供外部按需启用（当前未用，保留给将来 implicit TLS 端口）
var tlsConfig = &tls.Config{ServerName: "", MinVersion: tls.VersionTLS12}
