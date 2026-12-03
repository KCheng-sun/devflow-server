package mail

import "log"

// Mailer 发验证邮件的唯一出口；测试用 FakeMailer，未配 SMTP 时用 LogMailer
type Mailer interface {
	SendVerification(email, link string) error
}

// LogMailer SMTP 未配置时降级：验证链接打进服务端日志（本地联调用）
type LogMailer struct{}

func (LogMailer) SendVerification(email, link string) error {
	log.Printf("[mail] 验证邮件 -> %s 链接: %s", email, link)
	return nil
}
