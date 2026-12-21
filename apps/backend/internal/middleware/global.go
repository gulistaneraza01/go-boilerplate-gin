package middleware

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/errs"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/server"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/sqlerr"
	"github.com/rs/zerolog"
)

type GlobalMiddlewares struct {
	server *server.Server
}

func NewGlobalMiddlewares(s *server.Server) *GlobalMiddlewares {
	return &GlobalMiddlewares{
		server: s,
	}
}

func (global *GlobalMiddlewares) CORS() gin.HandlerFunc {
	return cors.New(cors.Config{
		AllowOrigins: global.server.Config.Server.CORSAllowedOrigins,
		AllowMethods: []string{
			http.MethodGet, http.MethodHead, http.MethodPut,
			http.MethodPatch, http.MethodPost, http.MethodDelete,
		},
		AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization", RequestIDHeader},
	})
}

func (global *GlobalMiddlewares) RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		statusCode := c.Writer.Status()
		var requestErr error
		if len(c.Errors) > 0 {
			requestErr = c.Errors.Last().Err
		}

		logger := GetLogger(c)
		var e *zerolog.Event
		switch {
		case statusCode >= 500:
			e = logger.Error().Err(requestErr)
		case statusCode >= 400:
			e = logger.Warn()
		default:
			e = logger.Info()
		}

		if requestID := GetRequestID(c); requestID != "" {
			e = e.Str("request_id", requestID)
		}
		if userID := GetUserID(c); userID != "" {
			e = e.Str("user_id", userID)
		}

		e.
			Dur("latency", time.Since(start)).
			Int("status", statusCode).
			Str("method", c.Request.Method).
			Str("uri", c.Request.URL.RequestURI()).
			Str("host", c.Request.Host).
			Str("ip", c.ClientIP()).
			Str("user_agent", c.Request.UserAgent()).
			Msg("API")
	}
}

func (global *GlobalMiddlewares) Recover() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		c.Abort()
		global.GlobalErrorHandler(fmt.Errorf("panic: %v", recovered), c)
	})
}

func (global *GlobalMiddlewares) Secure() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("X-XSS-Protection", "1; mode=block")
		c.Writer.Header().Set("X-Content-Type-Options", "nosniff")
		c.Writer.Header().Set("X-Frame-Options", "SAMEORIGIN")
		c.Next()
	}
}

func (global *GlobalMiddlewares) ErrorHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) > 0 {
			global.GlobalErrorHandler(c.Errors.Last().Err, c)
		}
	}
}

func (global *GlobalMiddlewares) GlobalErrorHandler(err error, c *gin.Context) {
	originalErr := err

	var httpErr *errs.HTTPError
	if !errors.As(err, &httpErr) {
		err = sqlerr.HandleError(err)
	}

	status := http.StatusInternalServerError
	code := errs.MakeUpperCaseWithUnderscores(http.StatusText(status))
	message := http.StatusText(status)
	var fieldErrors []errs.FieldError
	var action *errs.Action

	if errors.As(err, &httpErr) {
		status = httpErr.Status
		code = httpErr.Code
		message = httpErr.Message
		fieldErrors = httpErr.Errors
		action = httpErr.Action
	}

	logger := *GetLogger(c)
	logger.Error().Stack().
		Err(originalErr).
		Int("status", status).
		Str("error_code", code).
		Msg(message)

	if !c.Writer.Written() {
		c.JSON(status, errs.HTTPError{
			Code:     code,
			Message:  message,
			Status:   status,
			Override: httpErr != nil && httpErr.Override,
			Errors:   fieldErrors,
			Action:   action,
		})
	}
}
