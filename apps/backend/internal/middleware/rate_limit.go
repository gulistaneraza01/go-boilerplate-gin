package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/errs"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/server"
	"golang.org/x/time/rate"
)

const (
	rateLimitBurst           = 20
	rateLimitCleanupInterval = time.Minute
	rateLimitVisitorTTL      = 10 * time.Minute
)

type rateVisitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type RateLimitMiddleware struct {
	server      *server.Server
	mu          sync.Mutex
	visitors    map[string]*rateVisitor
	lastCleanup time.Time
}

func NewRateLimitMiddleware(s *server.Server) *RateLimitMiddleware {
	return &RateLimitMiddleware{
		server:      s,
		visitors:    make(map[string]*rateVisitor),
		lastCleanup: time.Now(),
	}
}

// Limit applies a per-instance, per-IP limit.
// ponytail: use a Redis-backed limiter if replicas need one shared limit.
func (r *RateLimitMiddleware) Limit(limit rate.Limit) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		now := time.Now()

		r.mu.Lock()
		if now.Sub(r.lastCleanup) >= rateLimitCleanupInterval {
			for visitorIP, visitor := range r.visitors {
				if now.Sub(visitor.lastSeen) >= rateLimitVisitorTTL {
					delete(r.visitors, visitorIP)
				}
			}
			r.lastCleanup = now
		}

		visitor, ok := r.visitors[ip]
		if !ok {
			visitor = &rateVisitor{limiter: rate.NewLimiter(limit, rateLimitBurst)}
			r.visitors[ip] = visitor
		}
		visitor.lastSeen = now
		allowed := visitor.limiter.AllowN(now, 1)
		r.mu.Unlock()

		if !allowed {
			r.RecordRateLimitHit(c.FullPath())
			r.server.Logger.Warn().
				Str("request_id", GetRequestID(c)).
				Str("identifier", ip).
				Str("path", c.FullPath()).
				Str("method", c.Request.Method).
				Str("ip", ip).
				Msg("rate limit exceeded")

			_ = c.Error(&errs.HTTPError{
				Code:    errs.MakeUpperCaseWithUnderscores(http.StatusText(http.StatusTooManyRequests)),
				Message: "Rate limit exceeded",
				Status:  http.StatusTooManyRequests,
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

func (r *RateLimitMiddleware) RecordRateLimitHit(endpoint string) {
	if r.server.LoggerService != nil && r.server.LoggerService.GetApplication() != nil {
		r.server.LoggerService.GetApplication().RecordCustomEvent("RateLimitHit", map[string]interface{}{
			"endpoint": endpoint,
		})
	}
}
