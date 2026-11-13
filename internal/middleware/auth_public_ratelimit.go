package middleware

import (
	"net/http"
	"sync"
	"time"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/gin-gonic/gin"
)

const publicAuthRateLimitWindow = 60 * time.Second

// publicAuthRateLimitMax is the request budget per IP per window for
// each endpoint instance. 30/min comfortably covers a real user
// retrying a failed registration while clamping enumeration
// throughput to ~half a request per second.
const publicAuthRateLimitMax = 30

// publicAuthRateLimitCleanupInterval bounds map growth from one-off
// IPs that never come back.
const publicAuthRateLimitCleanupInterval = 2 * time.Minute

type ipRateLimiter struct {
	mu      sync.Mutex
	window  time.Duration
	max     int
	buckets map[string][]time.Time
}

func newIPRateLimiter(window time.Duration, max int) *ipRateLimiter {
	l := &ipRateLimiter{window: window, max: max, buckets: make(map[string][]time.Time)}
	go l.cleanupLoop()
	return l
}

func (l *ipRateLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)
	timestamps := l.buckets[ip]
	first := 0
	for first < len(timestamps) && !timestamps[first].After(cutoff) {
		first++
	}
	timestamps = timestamps[first:]
	if len(timestamps) >= l.max {
		return false
	}
	l.buckets[ip] = append(timestamps, now)
	return true
}

func (l *ipRateLimiter) cleanupLoop() {
	ticker := time.NewTicker(publicAuthRateLimitCleanupInterval)
	defer ticker.Stop()
	for now := range ticker.C {
		cutoff := now.Add(-l.window)
		l.mu.Lock()
		for ip, timestamps := range l.buckets {
			if !timestamps[len(timestamps)-1].After(cutoff) {
				delete(l.buckets, ip)
			}
		}
		l.mu.Unlock()
	}
}

var (
	publicAuthLimiter = newIPRateLimiter(publicAuthRateLimitWindow, publicAuthRateLimitMax)
	loginLimiter      = newIPRateLimiter(time.Minute, 15)
	refreshLimiter    = newIPRateLimiter(time.Minute, 120)
)

func PublicAuthRateLimit() gin.HandlerFunc {
	return authRateLimit(publicAuthLimiter)
}

func LoginRateLimit() gin.HandlerFunc {
	return authRateLimit(loginLimiter)
}

func RefreshRateLimit() gin.HandlerFunc {
	return authRateLimit(refreshLimiter)
}

func authRateLimit(limiter *ipRateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		if !limiter.allow(ip) {
			c.Header("Retry-After", "60")
			c.Error(&apperrors.AppError{
				Code:     apperrors.ErrTooManyRequests,
				Message:  "too many requests; please retry shortly",
				HTTPCode: http.StatusTooManyRequests,
			})
			c.Abort()
			return
		}
		c.Next()
	}
}
