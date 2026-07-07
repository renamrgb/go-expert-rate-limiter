package middleware

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/renamrgb/go-expert-rate-limiter/internal/limiter"
)

const blockedMessage = "you have reached the maximum number of requests or actions allowed within a certain time frame"

// RateLimiter is HTTP middleware that enforces per-IP and per-token request limits.
// Token limits always take precedence over IP limits when the API_KEY header is present.
type RateLimiter struct {
	limiter          *limiter.Limiter
	maxRequestsIP    int
	maxRequestsToken int
}

func NewRateLimiter(l *limiter.Limiter, maxRequestsIP, maxRequestsToken int) *RateLimiter {
	return &RateLimiter{
		limiter:          l,
		maxRequestsIP:    maxRequestsIP,
		maxRequestsToken: maxRequestsToken,
	}
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("API_KEY")

		var key string
		var limit int

		if token != "" {
			// Token present: use token bucket — token limit overrides IP limit.
			key = fmt.Sprintf("token:%s", token)
			limit = rl.maxRequestsToken
		} else {
			key = fmt.Sprintf("ip:%s", clientIP(r))
			limit = rl.maxRequestsIP
		}

		allowed, err := rl.limiter.IsAllowed(key, limit)
		if err != nil {
			log.Printf("[rate-limiter] ERROR key=%s: %v", key, err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		if !allowed {
			log.Printf("[rate-limiter] BLOCKED  key=%-40s limit=%d → 429", key, limit)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprintln(w, blockedMessage)
			return
		}

		log.Printf("[rate-limiter] ALLOWED  key=%-40s limit=%d → 200", key, limit)
		next.ServeHTTP(w, r)
	})
}

// clientIP extracts the real client IP, honouring X-Forwarded-For for proxy setups.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if ip := strings.TrimSpace(strings.SplitN(xff, ",", 2)[0]); ip != "" {
			return ip
		}
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}
