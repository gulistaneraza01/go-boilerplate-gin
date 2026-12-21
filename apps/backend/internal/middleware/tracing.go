package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/newrelic/go-agent/v3/integrations/nrgin"
	"github.com/newrelic/go-agent/v3/integrations/nrpkgerrors"
	"github.com/newrelic/go-agent/v3/newrelic"

	"github.com/gulistaneraza01/go-boilerplate-gin/internal/server"
)

type TracingMiddleware struct {
	server *server.Server
	nrApp  *newrelic.Application
}

func NewTracingMiddleware(s *server.Server, nrApp *newrelic.Application) *TracingMiddleware {
	return &TracingMiddleware{
		server: s,
		nrApp:  nrApp,
	}
}

// NewRelicMiddleware returns the New Relic middleware for Gin.
func (tm *TracingMiddleware) NewRelicMiddleware() gin.HandlerFunc {
	if tm.nrApp == nil {
		return func(c *gin.Context) {
			c.Next()
		}
	}
	return nrgin.Middleware(tm.nrApp)
}

// EnhanceTracing adds custom attributes to New Relic transactions.
func (tm *TracingMiddleware) EnhanceTracing() gin.HandlerFunc {
	return func(c *gin.Context) {
		txn := newrelic.FromContext(c.Request.Context())
		if txn == nil {
			c.Next()
			return
		}

		txn.AddAttribute("http.real_ip", c.ClientIP())
		txn.AddAttribute("http.user_agent", c.Request.UserAgent())

		if requestID := GetRequestID(c); requestID != "" {
			txn.AddAttribute("request.id", requestID)
		}
		if userID, ok := c.Get(UserIDKey); ok {
			if userIDStr, ok := userID.(string); ok {
				txn.AddAttribute("user.id", userIDStr)
			}
		}

		c.Next()

		if len(c.Errors) > 0 {
			txn.NoticeError(nrpkgerrors.Wrap(c.Errors.Last().Err))
		}
		txn.AddAttribute("http.status_code", c.Writer.Status())
	}
}
