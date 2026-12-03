package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/scrypt"
)

const (
	scryptN = 16384
	scryptR = 8
	scryptP = 1
	saltLen = 16
	keyLen  = 32
)

// HashPassword 生成 scrypt 哈希，格式 scrypt$N$r$p$salt$hash（salt/key 为 hex）
func HashPassword(pw string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := scrypt.Key([]byte(pw), salt, scryptN, scryptR, scryptP, keyLen)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("scrypt$%d$%d$%d$%s$%s", scryptN, scryptR, scryptP,
		hex.EncodeToString(salt), hex.EncodeToString(key)), nil
}

// VerifyPassword 常数时间比较；格式坏一律 false
func VerifyPassword(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "scrypt" {
		return false
	}
	n, err1 := strconv.Atoi(parts[1])
	r, err2 := strconv.Atoi(parts[2])
	p, err3 := strconv.Atoi(parts[3])
	if err1 != nil || err2 != nil || err3 != nil || n <= 0 || r <= 0 || p <= 0 {
		return false
	}
	salt, err4 := hex.DecodeString(parts[4])
	key, err5 := hex.DecodeString(parts[5])
	if err4 != nil || err5 != nil || len(salt) == 0 || len(key) == 0 {
		return false
	}
	calc, err := scrypt.Key([]byte(pw), salt, n, r, p, len(key))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(calc, key) == 1
}
