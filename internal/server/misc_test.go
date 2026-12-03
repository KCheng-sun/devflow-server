package server

import (
	"encoding/json"
	"strconv"
	"testing"
)

// Task 12：设置默认值 + 部分更新
func TestSettingsRoundTrip(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "prefs")
	w := do(t, r, "GET", "/api/me/settings", nil, tok)
	if w.Code != 200 {
		t.Fatalf("get: %d %s", w.Code, w.Body.String())
	}
	var m map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	if m["reminder_lead_minutes"] != "1440" {
		t.Fatalf("default lead: %v", m)
	}
	// 更新（白名单键）
	if w := do(t, r, "PUT", "/api/me/settings", map[string]string{"reminder_lead_minutes": "60"}, tok); w.Code != 204 {
		t.Fatalf("put: %d %s", w.Code, w.Body.String())
	}
	w = do(t, r, "GET", "/api/me/settings", nil, tok)
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	if m["reminder_lead_minutes"] != "60" {
		t.Fatalf("updated lead: %v", m)
	}
	// 非白名单键静默忽略
	_ = do(t, r, "PUT", "/api/me/settings", map[string]string{"evil_key": "x"}, tok)
	w = do(t, r, "GET", "/api/me/settings", nil, tok)
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	if _, ok := m["evil_key"]; ok {
		t.Fatalf("non-whitelisted key stored: %v", m)
	}
}

// 事件接口缺 from/to → 400
func TestEventsRequireRange(t *testing.T) {
	r, _, fm := newTestServer(t)
	tok := registerAndLogin(t, r, fm, "viewer")
	pid := createProjectByName(t, r, tok, "区间")
	if w := do(t, r, "GET", "/api/projects/"+strconv.FormatInt(pid, 10)+"/events", nil, tok); w.Code != 400 {
		t.Fatalf("missing range: %d", w.Code)
	}
}
