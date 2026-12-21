package handler

import (
	"fmt"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/server"
)

type OpenAPIHandler struct {
	Handler
}

func NewOpenAPIHandler(s *server.Server) *OpenAPIHandler {
	return &OpenAPIHandler{
		Handler: NewHandler(s),
	}
}

func (h *OpenAPIHandler) ServeOpenAPIUI(c *gin.Context) {
	templateBytes, err := os.ReadFile("static/openapi.html")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	if err != nil {
		_ = c.Error(fmt.Errorf("failed to read OpenAPI UI template: %w", err))
		c.Abort()
		return
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", templateBytes)
}
