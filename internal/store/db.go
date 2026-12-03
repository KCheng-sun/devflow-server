package store

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaFS embed.FS

var (
	ErrDuplicate = errors.New("duplicate") // 唯一约束冲突（用户名/邮箱/状态名等）
	ErrNotFound  = errors.New("not found") // 查无此行/邀请失效等
)

// ValidationError 业务校验失败（含中文文案，可直接进 API message）
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func Invalid(msg string) error { return &ValidationError{Msg: msg} }

type Store struct{ db *sql.DB }

// Open 打开（必要时创建）SQLite 库并确保 schema 就位
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// SQLite 写串行化：单连接避免 database is locked
	db.SetMaxOpenConns(1)
	schema, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(string(schema)); err != nil {
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// nowISO 统一时间格式：UTC 秒级 RFC3339（全库一致，字符串比较即时间比较）
func nowISO() string { return time.Now().UTC().Format(time.RFC3339) }

// isDup 识别 SQLite 唯一约束冲突
func isDup(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint")
}
