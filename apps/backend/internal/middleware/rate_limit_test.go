package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/errs"
	"github.com/gulistaneraza01/go-boilerplate-gin/internal/middleware"
	"golang.org/x/time/rate"
)

func TestRateLimit(t *testing.T) {
	t.Run("limits each IP independently", func(t *testing.T) {
		r := newRateLimitedRouter(rate.Limit(0))

		for i := range 20 {
			w := performRateLimitRequest(r, "192.0.2.1:1000")
			if w.Code != http.StatusNoContent {
				t.Fatalf("request %d status = %d, want 204", i+1, w.Code)
			}
		}

		w := performRateLimitRequest(r, "192.0.2.1:1000")
		if w.Code != http.StatusTooManyRequests {
			t.Fatalf("request 21 status = %d, want 429; body = %s", w.Code, w.Body.String())
		}
		var response errs.HTTPError
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("429 response is not the error envelope: %v", err)
		}
		if response.Code != "TOO_MANY_REQUESTS" || response.Message != "Rate limit exceeded" {
			t.Fatalf("429 response = %+v", response)
		}

		if otherIP := performRateLimitRequest(r, "192.0.2.2:1000"); otherIP.Code != http.StatusNoContent {
			t.Fatalf("independent IP status = %d, want 204", otherIP.Code)
		}
	})

	t.Run("is safe for concurrent requests", func(t *testing.T) {
		r := newRateLimitedRouter(rate.Limit(0))
		const requestCount = 40
		statuses := make(chan int, requestCount)
		var wg sync.WaitGroup

		for range requestCount {
			wg.Add(1)
			go func() {
				defer wg.Done()
				statuses <- performRateLimitRequest(r, "192.0.2.3:1000").Code
			}()
		}
		wg.Wait()
		close(statuses)

		counts := map[int]int{}
		for status := range statuses {
			counts[status]++
		}
		if counts[http.StatusNoContent] != 20 || counts[http.StatusTooManyRequests] != 20 {
			t.Fatalf("status counts = %v, want 20 allowed and 20 limited", counts)
		}
	})
}

func newRateLimitedRouter(limit rate.Limit) *gin.Engine {
	global := middleware.NewGlobalMiddlewares(newMiddlewareTestServer())
	limiter := middleware.NewRateLimitMiddleware(newMiddlewareTestServer())
	r := newMiddlewareTestRouter()
	if err := r.SetTrustedProxies(nil); err != nil {
		panic(err)
	}
	r.Use(global.ErrorHandler(), limiter.Limit(limit))
	r.GET("/", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	return r
}

func performRateLimitRequest(handler http.Handler, remoteAddr string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remoteAddr
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}
