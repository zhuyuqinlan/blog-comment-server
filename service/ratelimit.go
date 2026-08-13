package service

import (
	"net"
	"sync"
	"time"
)

// RateLimiter 基于 IP 的内存限流器
type RateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*ipBucket
	perMin   int
	enabled  bool
}

type ipBucket struct {
	count     int
	resetAt   time.Time
}

func NewRateLimiter(perMinute int, enabled bool) *RateLimiter {
	rl := &RateLimiter{
		buckets: make(map[string]*ipBucket),
		perMin:  perMinute,
		enabled: enabled,
	}
	// 每分钟清理过期桶
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			rl.reap()
		}
	}()
	return rl
}

// Allow 检查是否允许请求。返回 true 表示放行。
func (rl *RateLimiter) Allow(ip string) bool {
	if !rl.enabled {
		return true
	}

	// 提取真实 IP（处理 X-Forwarded-For 等）
	ip = cleanIP(ip)

	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	b, ok := rl.buckets[ip]
	if !ok || now.After(b.resetAt) {
		rl.buckets[ip] = &ipBucket{count: 1, resetAt: now.Add(time.Minute)}
		return true
	}

	b.count++
	return b.count <= rl.perMin
}

func (rl *RateLimiter) reap() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	for ip, b := range rl.buckets {
		if now.After(b.resetAt) {
			delete(rl.buckets, ip)
		}
	}
}

func cleanIP(ip string) string {
	host, _, err := net.SplitHostPort(ip)
	if err == nil {
		return host
	}
	return ip
}
