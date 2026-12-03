package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

// NewToken 生成 32 字节随机 token 及其 SHA-256 hex。
// 库里只存 sha（泄库不至于直接盗会话），token 只出现在响应与客户端。
func NewToken() (token, sha string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	token = hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:]), nil
}
