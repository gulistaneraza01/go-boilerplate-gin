package middleware

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/logger"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/server"
	"github.com/newrelic/go-agent/v3/integrations/nrgin"
	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/rs/zerolog"
)

const (
	UserIDKey   = "user_id"
	UserRoleKey = "user_role"
	LoggerKey   = "logger"
)

type ctxKey string

const loggerCtxKey ctxKey = LoggerKey

type ContextEnhancer struct {
	server *server.Server
}

func NewContextEnhancer(s *server.Server) *ContextEnhancer {
	return &ContextEnhancer{server: s}
}

func (ce *ContextEnhancer) EnhanceContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := GetRequestID(c)
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}

		contextLogger := ce.server.Logger.With().
			Str("request_id", requestID).
			Str("method", c.Request.Method).
			Str("path", path).
			Str("ip", c.ClientIP()).
			Logger()

		if txn := nrgin.Transaction(c); txn != nil {
			c.Request = newrelic.RequestWithTransactionContext(c.Request, txn)
			contextLogger = logger.WithTraceContext(contextLogger, txn)
		}

		if userID := ce.extractUserID(c); userID != "" {
			contextLogger = contextLogger.With().Str("user_id", userID).Logger()
		}
		if userRole := ce.extractUserRole(c); userRole != "" {
			contextLogger = contextLogger.With().Str("user_role", userRole).Logger()
		}

		c.Set(LoggerKey, &contextLogger)
		ctx := context.WithValue(c.Request.Context(), loggerCtxKey, &contextLogger)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func (ce *ContextEnhancer) extractUserID(c *gin.Context) string {
	if userID, ok := c.Get(UserIDKey); ok {
		if userIDStr, ok := userID.(string); ok {
			return userIDStr
		}
	}
	return ""
}

func (ce *ContextEnhancer) extractUserRole(c *gin.Context) string {
	if userRole, ok := c.Get(UserRoleKey); ok {
		if userRoleStr, ok := userRole.(string); ok {
			return userRoleStr
		}
	}
	return ""
}

func GetUserID(c *gin.Context) string {
	if userID, ok := c.Get(UserIDKey); ok {
		if userIDStr, ok := userID.(string); ok {
			return userIDStr
		}
	}
	return ""
}

func GetLogger(c *gin.Context) *zerolog.Logger {
	if value, ok := c.Get(LoggerKey); ok {
		if contextLogger, ok := value.(*zerolog.Logger); ok {
			return contextLogger
		}
	}
	logger := zerolog.Nop()
	return &logger
}
