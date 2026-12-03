package server

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// 内存限流：固定窗口，每 IP 每分钟 N 次（单实例部署够用）
type limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	max     int
	window  time.Duration
}

type bucket struct {
	count int
	until time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{buckets: map[string]*bucket{}, max: max, window: window}
}

func (l *limiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b, ok := l.buckets[ip]
	if !ok || now.After(b.until) {
		l.buckets[ip] = &bucket{count: 1, until: now.Add(l.window)}
		// 顺手清理过期桶，防 map 无界增长
		if len(l.buckets) > 10000 {
			for k, v := range l.buckets {
				if now.After(v.until) {
					delete(l.buckets, k)
				}
			}
		}
		return true
	}
	b.count++
	return b.count <= l.max
}

func ipOf(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimit 每分钟 max 次，超出 429
func rateLimit(max int) func(http.Handler) http.Handler {
	l := newLimiter(max, time.Minute)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !l.allow(ipOf(r)) {
				writeErr(w, 429, "rate_limited", "操作太频繁，请稍后再试")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
