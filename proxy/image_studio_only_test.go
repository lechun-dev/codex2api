package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

func TestRejectImageStudioOnlyIngressAllowsOnlyImageStudio(t *testing.T) {
	gin.SetMode(gin.TestMode)
	row := &database.APIKeyRow{Limits: database.APIKeyLimits{ImageStudioOnly: true}}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if rejectImageStudioOnlyIngress(c, row) {
			c.Abort()
			return
		}
		c.Next()
	})
	engine.POST("/api/image-studio/jobs", func(c *gin.Context) { c.Status(http.StatusOK) })
	engine.POST("/v1/responses", func(c *gin.Context) { c.Status(http.StatusOK) })
	engine.GET("/v1/models", func(c *gin.Context) { c.Status(http.StatusOK) })

	cases := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodPost, "/api/image-studio/jobs", http.StatusOK},
		{http.MethodPost, "/v1/responses", http.StatusForbidden},
		{http.MethodGet, "/v1/models", http.StatusForbidden},
	}
	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(tc.method, tc.path, nil)
		engine.ServeHTTP(recorder, request)
		if recorder.Code != tc.want {
			t.Fatalf("%s %s: got %d, want %d", tc.method, tc.path, recorder.Code, tc.want)
		}
	}
}

func TestRejectImageStudioOnlyIngressAllowsNormalKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	row := &database.APIKeyRow{}
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if rejectImageStudioOnlyIngress(c, row) {
			c.Abort()
			return
		}
		c.Next()
	})
	engine.POST("/v1/responses", func(c *gin.Context) { c.Status(http.StatusOK) })
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/responses", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("normal key should pass, got %d", recorder.Code)
	}
}
