package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"devflow/server/internal/mail"
	"devflow/server/internal/server"
	"devflow/server/internal/store"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	port := env("PORT", "8080")
	dbPath := env("DB_PATH", "./devflow-server.db")
	baseURL := env("BASE_URL", "http://localhost:"+port)

	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer st.Close()

	// SMTP 未配置 → 验证链接打进日志（本地联调可继续）
	var mailer mail.Mailer = mail.LogMailer{}
	if host := os.Getenv("SMTP_HOST"); host != "" {
		mailer = mail.SMTPMailer{
			Host:     host,
			Port:     env("SMTP_PORT", "587"),
			Username: os.Getenv("SMTP_USER"),
			Password: os.Getenv("SMTP_PASS"),
			From:     env("SMTP_FROM", "devflow@localhost"),
		}
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.New(server.Config{Store: st, Mailer: mailer, BaseURL: baseURL}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("devflow-server 监听 :%s（DB: %s, BaseURL: %s）", port, dbPath, baseURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("监听失败: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Println("正在退出…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
