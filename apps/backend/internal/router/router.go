package router

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/errs"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/handler"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/middleware"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/server"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/service"
	"golang.org/x/time/rate"
)

func NewRouter(s *server.Server, h *handler.Handlers, services *service.Services) *gin.Engine {
	middlewares := middleware.NewMiddlewares(s)

	if s.Config.Primary.Env != "local" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.HandleMethodNotAllowed = true

	// Trust forwarded IP headers only from loopback/private-network proxies, so
	// direct clients can't spoof their IP to dodge the rate limiter.
	if err := router.SetTrustedProxies([]string{
		"127.0.0.1", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
	}); err != nil {
		panic(fmt.Errorf("failed to configure trusted proxies: %w", err))
	}

	router.Use(
		middlewares.Global.Recover(),
		middleware.RequestID(),
		middlewares.Tracing.NewRelicMiddleware(),
		middlewares.ContextEnhancer.EnhanceContext(),
		middlewares.Global.RequestLogger(),
		middlewares.Tracing.EnhanceTracing(),
		middlewares.Global.ErrorHandler(),
		middlewares.RateLimit.Limit(rate.Limit(20)),
		middlewares.Global.CORS(),
		middlewares.Global.Secure(),
	)

	router.NoRoute(func(c *gin.Context) {
		_ = c.Error(errs.NewNotFoundError("Route not found", false, nil))
		c.Abort()
	})
	router.NoMethod(func(c *gin.Context) {
		_ = c.Error(&errs.HTTPError{
			Code:    errs.MakeUpperCaseWithUnderscores(http.StatusText(http.StatusMethodNotAllowed)),
			Message: http.StatusText(http.StatusMethodNotAllowed),
			Status:  http.StatusMethodNotAllowed,
		})
		c.Abort()
	})

	// register system routes
	registerSystemRoutes(router, h)

	// register versioned routes
	router.Group("/api/v1")

	return router
}
