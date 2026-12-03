package server

import (
	"strings"
	"testing"
)

// Task 1: health 端点（脚手架态，Store=nil）
func TestHealth(t *testing.T) {
	r := New(Config{})
	w := do(t, r, "GET", "/api/health", nil, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ok"`) {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}
