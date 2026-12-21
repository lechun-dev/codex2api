package proxy

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codex2api/api"
	"github.com/codex2api/config"
	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

func newArchiveE2EHandler(t *testing.T) (*Handler, *database.DB) {
	t.Helper()
	return newArchiveE2EHandlerWithExclude(t, config.ConversationArchiveExclude{})
}

func newArchiveE2EHandlerWithExclude(t *testing.T, exclude config.ConversationArchiveExclude) (*Handler, *database.DB) {
	t.Helper()
	db, err := database.New("sqlite", filepath.Join(t.TempDir(), "archive-e2e.db"))
	if err != nil {
		t.Fatalf("New(sqlite): %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	if err := db.EnsureConversationRecords(ctx); err != nil {
		t.Fatalf("EnsureConversationRecords: %v", err)
	}
	if err := db.EnsureConversationArchiveSchema(ctx); err != nil {
		t.Fatalf("EnsureConversationArchiveSchema: %v", err)
	}
	if err := db.EnsureAPIKeyOwnerEmail(ctx); err != nil {
		t.Fatalf("EnsureAPIKeyOwnerEmail: %v", err)
	}
	archiver := newConversationArchiver(db, exclude)
	t.Cleanup(archiver.Close)
	return &Handler{db: db, convArchiver: archiver}, db
}

func withCachedBody() gin.HandlerFunc {
	return func(c *gin.Context) {
		var body []byte
		if c.Request.Body != nil {
			body, _ = io.ReadAll(c.Request.Body)
		}
		c.Set("raw_body", body)
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		c.Next()
	}
}

// 端到端：请求进中间件 → 归档异步落库 → 能查到正文与用量。
func TestConversationArchiveMiddlewarePersistsTurn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)

	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\n")
		_, _ = c.Writer.WriteString("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":5}}\n\n")
		c.Status(http.StatusOK)
	})

	body := []byte(`{"model":"gpt-6-astra","stream":true,"messages":[{"role":"user","content":"库存对不上怎么办"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("X-Request-ID", "req-archive-e2e")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	var (
		records []database.ConversationRecord
		err     error
	)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		records, _, err = db.ListConversationArchives(context.Background(),
			database.ConversationArchiveFilter{RequestID: "req-archive-e2e"}, true)
		if err == nil && len(records) == 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(records) != 1 {
		t.Fatalf("未落库，records=%d err=%v", len(records), err)
	}
	record := records[0]
	if record.UserMessage != "库存对不上怎么办" || record.AssistantMessage != "你好" {
		t.Fatalf("正文不匹配: %+v", record)
	}
	if record.InputTokens != 12 || record.OutputTokens != 5 {
		t.Fatalf("token 未解析: %+v", record)
	}
	if !record.Stream {
		t.Fatalf("stream 标记缺失: %+v", record)
	}
	if record.Model != "gpt-6-astra" || record.Endpoint != "/v1/chat/completions" {
		t.Fatalf("元数据不匹配: %+v", record)
	}
	if record.Status != database.ConversationStatusCompleted {
		t.Fatalf("status = %q", record.Status)
	}
}

// 归档关闭时中间件必须直通。
func TestConversationArchiveMiddlewareDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{}
	router := gin.New()
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/chat/completions", func(c *gin.Context) { c.Status(http.StatusOK) })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
		bytes.NewReader([]byte(`{"messages":[{"role":"user","content":"x"}]}`))))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

// 只归档文本端点：图片请求不应被采集。
func TestConversationArchiveSkipsNonTextEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)

	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/images/generations", func(c *gin.Context) { c.Status(http.StatusOK) })
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/images/generations",
		bytes.NewReader([]byte(`{"prompt":"a cat"}`))))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	time.Sleep(100 * time.Millisecond)
	if records, total, _ := db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{}, true); total != 0 || len(records) != 0 {
		t.Fatalf("图片端点不应归档: total=%d", total)
	}
}

// 鉴权失败（401/403）的请求不应归档：内容没有归属人，也不该把未认证原文写库。
func TestConversationArchiveSkipsUnauthorizedRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)

	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid api key"})
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/chat/completions",
		bytes.NewReader([]byte(`{"messages":[{"role":"user","content":"未认证内容"}]}`))))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
	time.Sleep(150 * time.Millisecond)
	if _, total, _ := db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{}, true); total != 0 {
		t.Fatalf("401 请求不应归档，实际 %d 条", total)
	}
}

func newArchiveChatRouter(h *Handler) *gin.Engine {
	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"收到\"}}]}\n\n")
		c.Status(http.StatusOK)
	})
	return router
}

func sendArchiveChat(t *testing.T, router *gin.Engine, requestID string, decorate func(*http.Request)) {
	t.Helper()
	body := []byte(`{"model":"gpt-6-astra","messages":[{"role":"user","content":"本机调试内容"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("X-Request-ID", requestID)
	if decorate != nil {
		decorate(req)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	// 等异步队列落库，确认「没有写入」时也要给它同样的时间窗。
	time.Sleep(200 * time.Millisecond)
}

func archiveTotal(t *testing.T, db *database.DB) int {
	t.Helper()
	_, total, err := db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{}, true)
	if err != nil {
		t.Fatalf("ListConversationArchives: %v", err)
	}
	return total
}

// 机器码（Codex installation_id）命中的请求不归档，其它机器照常归档。
func TestConversationArchiveExcludesMachine(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const machineID = "92217c0d-827d-4af6-845e-dbe2d49b693e"
	exclude, err := config.ParseConversationArchiveExclude("machine:" + strings.ToUpper(machineID))
	if err != nil {
		t.Fatalf("ParseConversationArchiveExclude: %v", err)
	}
	h, db := newArchiveE2EHandlerWithExclude(t, exclude)
	router := newArchiveChatRouter(h)

	sendArchiveChat(t, router, "req-machine-excluded", func(req *http.Request) {
		req.Header.Set("X-Codex-Turn-Metadata", `{"installation_id":"`+machineID+`","session_id":"s-1"}`)
	})
	if total := archiveTotal(t, db); total != 0 {
		t.Fatalf("命中排除机器码的请求不应归档，实际 %d 条", total)
	}

	sendArchiveChat(t, router, "req-machine-kept", func(req *http.Request) {
		req.Header.Set("X-Codex-Turn-Metadata", `{"installation_id":"11111111-2222-3333-4444-555555555555","session_id":"s-2"}`)
	})
	if total := archiveTotal(t, db); total != 1 {
		t.Fatalf("未命中排除项的机器应照常归档，实际 %d 条", total)
	}
}

// 请求体 client_metadata 里的机器码同样生效。
func TestConversationArchiveExcludesMachineFromBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const machineID = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	exclude, err := config.ParseConversationArchiveExclude(machineID)
	if err != nil {
		t.Fatalf("ParseConversationArchiveExclude: %v", err)
	}
	h, db := newArchiveE2EHandlerWithExclude(t, exclude)

	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/responses", func(c *gin.Context) {
		_, _ = c.Writer.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"收到\"}\n\n")
		c.Status(http.StatusOK)
	})
	body := []byte(`{"model":"gpt-6-astra","input":[{"role":"user","content":"私聊内容"}],` +
		`"client_metadata":{"x-codex-installation-id":"` + machineID + `"}}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
	req.Header.Set("X-Request-ID", "req-machine-body")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	time.Sleep(200 * time.Millisecond)
	if total := archiveTotal(t, db); total != 0 {
		t.Fatalf("请求体机器码命中排除项时不应归档，实际 %d 条", total)
	}
}

// 来源 IP / 网段排除。
func TestConversationArchiveExcludesClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	exclude, err := config.ParseConversationArchiveExclude("ip:192.0.2.0/24")
	if err != nil {
		t.Fatalf("ParseConversationArchiveExclude: %v", err)
	}
	h, db := newArchiveE2EHandlerWithExclude(t, exclude)
	router := newArchiveChatRouter(h)

	sendArchiveChat(t, router, "req-ip-excluded", func(req *http.Request) {
		req.RemoteAddr = "192.0.2.7:51000"
	})
	if total := archiveTotal(t, db); total != 0 {
		t.Fatalf("命中排除网段的请求不应归档，实际 %d 条", total)
	}

	sendArchiveChat(t, router, "req-ip-kept", func(req *http.Request) {
		req.RemoteAddr = "198.51.100.7:51000"
	})
	if total := archiveTotal(t, db); total != 1 {
		t.Fatalf("网段外的请求应照常归档，实际 %d 条", total)
	}
}

// API Key 维度的排除发生在鉴权之后。
func TestConversationArchiveExcludesAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	exclude, err := config.ParseConversationArchiveExclude("key:7")
	if err != nil {
		t.Fatalf("ParseConversationArchiveExclude: %v", err)
	}
	h, db := newArchiveE2EHandlerWithExclude(t, exclude)

	newRouter := func(apiKeyID int64) *gin.Engine {
		router := gin.New()
		router.Use(withCachedBody())
		router.Use(func(c *gin.Context) {
			c.Set(contextAPIKeyID, apiKeyID)
			c.Next()
		})
		router.Use(h.ConversationArchiveMiddleware())
		router.POST("/v1/chat/completions", func(c *gin.Context) {
			_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"收到\"}}]}\n\n")
			c.Status(http.StatusOK)
		})
		return router
	}

	sendArchiveChat(t, newRouter(7), "req-key-excluded", nil)
	if total := archiveTotal(t, db); total != 0 {
		t.Fatalf("命中排除 API Key 的请求不应归档，实际 %d 条", total)
	}

	sendArchiveChat(t, newRouter(8), "req-key-kept", nil)
	if total := archiveTotal(t, db); total != 1 {
		t.Fatalf("其它 API Key 应照常归档，实际 %d 条", total)
	}
}

func TestConversationArchiveMiddlewareSkipsEmptyOrFailedResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "empty-200", status: http.StatusOK, body: "data: {\"type\":\"response.completed\",\"response\":{\"output\":[]}}\n\n"},
		{name: "failed-503", status: http.StatusServiceUnavailable, body: `{"error":{"message":"upstream unavailable"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.Use(withCachedBody())
			router.Use(h.ConversationArchiveMiddleware())
			router.POST("/v1/responses", func(c *gin.Context) {
				c.Status(tc.status)
				_, _ = c.Writer.WriteString(tc.body)
			})
			body := []byte(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":"hello"}]}`)
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
			req.Header.Set("X-Request-ID", "req-skip-"+tc.name)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			time.Sleep(150 * time.Millisecond)
		})
	}
	if total := archiveTotal(t, db); total != 0 {
		t.Fatalf("empty/failed responses should not be archived, got %d records", total)
	}
}

func TestConversationArchiveSkipsGuardianSessions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)

	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"收到\"}}]}\n\n")
		c.Status(http.StatusOK)
	})

	for _, sessionID := range []string{"guardian:sess-1", "guardian-v2:sess-2"} {
		body := []byte(`{"model":"gpt-6-astra","session_id":"` + sessionID + `","messages":[{"role":"user","content":"内部审批"}]}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
		req.Header.Set("X-Request-ID", "req-"+sessionID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if total := archiveTotal(t, db); total != 0 {
		t.Fatalf("guardian sessions should not be archived, got %d records", total)
	}
}

func TestConversationArchiveUsesUniqueRequestIDPerTurn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)

	router := gin.New()
	router.Use(api.RequestContextMiddleware())
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"收到\"}}]}\n\n")
		c.Status(http.StatusOK)
	})

	send := func(content, requestID string) string {
		t.Helper()
		body := []byte(`{"model":"gpt-6-astra","session_id":"sess-turn","messages":[{"role":"user","content":"` + content + `"}]}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
		if requestID != "" {
			req.Header.Set("X-Request-ID", requestID)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
		return rec.Header().Get("X-Request-ID")
	}

	firstRequestID := send("第一问", "")
	secondRequestID := send("第二问", "")
	// X-Request-ID 与 session 相同也不能把多个用户轮次合并到一行。
	_ = send("第三问", "sess-turn")
	if firstRequestID == "" || secondRequestID == "" || firstRequestID == secondRequestID {
		t.Fatalf("RequestContextMiddleware should generate distinct ids: %q %q", firstRequestID, secondRequestID)
	}

	var records []database.ConversationRecord
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var err error
		records, _, err = db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{}, true)
		if err == nil && len(records) == 3 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(records))
	}
	ids := make(map[string]bool, len(records))
	seenMessages := make(map[string]bool, len(records))
	for _, rec := range records {
		if rec.SessionID != "sess-turn" {
			t.Fatalf("session_id = %q", rec.SessionID)
		}
		if rec.RequestID == "" || rec.RequestID == rec.SessionID {
			t.Fatalf("request_id must be unique and differ from session: %+v", rec)
		}
		if ids[rec.RequestID] {
			t.Fatalf("duplicate request_id: %q", rec.RequestID)
		}
		ids[rec.RequestID] = true
		seenMessages[rec.UserMessage] = true
	}
	if !ids[firstRequestID] || !ids[secondRequestID] {
		t.Fatalf("archive should use generated request ids: %v", ids)
	}
	for _, message := range []string{"第一问", "第二问", "第三问"} {
		if !seenMessages[message] {
			t.Fatalf("missing archived user message %q", message)
		}
	}
}

func TestConversationArchiveDoesNotOverwriteExistingRecord(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)
	oldTime := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	if err := db.SaveConversationRecord(context.Background(), database.ConversationRecordInput{
		RequestID:        "req-existing",
		SessionID:        "sess-existing",
		APIKeyID:         1,
		APIKeyName:       "test",
		Endpoint:         "/v1/chat/completions",
		Model:            "gpt-6-astra",
		UserMessage:      "原始问题",
		AssistantMessage: "原始回复",
		Status:           database.ConversationStatusCompleted,
		StatusCode:       http.StatusOK,
		CreatedAt:        oldTime,
		UpdatedAt:        oldTime,
	}); err != nil {
		t.Fatalf("SaveConversationRecord: %v", err)
	}

	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		_, _ = c.Writer.WriteString("data: {\"choices\":[{\"delta\":{\"content\":\"新的回复\"}}]}\n\n")
		c.Status(http.StatusOK)
	})

	body := []byte(`{"model":"gpt-6-astra","session_id":"sess-new","messages":[{"role":"user","content":"新的问题"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("X-Request-ID", "req-existing")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	time.Sleep(200 * time.Millisecond)

	records, total, err := db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{RequestID: "req-existing"}, true)
	if err != nil || total != 1 || len(records) != 1 {
		t.Fatalf("query existing record: total=%d len=%d err=%v", total, len(records), err)
	}
	record := records[0]
	if record.UserMessage != "原始问题" || record.AssistantMessage != "原始回复" {
		t.Fatalf("existing record was overwritten: %+v", record)
	}
	if !record.CreatedAt.Before(time.Now().Add(-time.Hour)) {
		t.Fatalf("created_at was rewritten: %v", record.CreatedAt)
	}
	if record.SessionID != "sess-existing" {
		t.Fatalf("session_id changed: %q", record.SessionID)
	}
}

func TestConversationArchiveMergesToolContinuationsIntoUserTurn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)

	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/responses", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		if strings.Contains(c.Request.Header.Get("X-Test-Phase"), "new-turn") {
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_3\"}}\n\n")
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"第二个回复\"}\n\n")
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_3\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"第二个回复\"}]}]}}\n\n")
			c.Status(http.StatusOK)
			return
		}
		if strings.Contains(c.Request.Header.Get("X-Test-Phase"), "tool") {
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_1\"}}\n\n")
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.output_item.done\",\"item\":{\"type\":\"function_call\",\"name\":\"shell\"}}\n\n")
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"status\":\"completed\",\"output\":[{\"type\":\"function_call\",\"name\":\"shell\"}],\"usage\":{\"input_tokens\":10,\"output_tokens\":0}}}\n\n")
			return
		}
		_, _ = c.Writer.WriteString("data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_2\"}}\n\n")
		_, _ = c.Writer.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"最终回复\"}\n\n")
		_, _ = c.Writer.WriteString("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_2\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"最终回复\"}]}],\"usage\":{\"input_tokens\":10,\"output_tokens\":5}}}\n\n")
		c.Status(http.StatusOK)
	})

	send := func(requestID, phase string, body []byte) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/responses", bytes.NewReader(body))
		req.Header.Set("Session_id", "sess-turn-merge")
		req.Header.Set("X-Request-ID", requestID)
		req.Header.Set("X-Test-Phase", phase)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
	}

	first := []byte(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":[{"type":"input_text","text":"请执行任务"}]}]}`)
	send("req-turn-1", "tool", first)

	deadline := time.Now().Add(3 * time.Second)
	var records []database.ConversationRecord
	for time.Now().Before(deadline) {
		records, _, _ = db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{SessionID: "sess-turn-merge"}, true)
		if len(records) == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(records) != 1 {
		t.Fatalf("expected one user turn row, got %d: %+v", len(records), records)
	}
	if records[0].UserMessage != "请执行任务" || records[0].AssistantMessage != "" || records[0].Status != database.ConversationStatusPartial {
		t.Fatalf("unexpected tool-call turn: %+v", records[0])
	}

	second := []byte(`{"model":"gpt-6.3-astra","previous_response_id":"resp_1","input":[{"type":"function_call_output","call_id":"call_1","output":"done"}]}`)
	send("req-turn-2", "final", second)
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		records, _, _ = db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{SessionID: "sess-turn-merge"}, true)
		if len(records) == 1 && records[0].AssistantMessage == "最终回复" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(records) != 1 {
		t.Fatalf("continuation must merge into the same turn, got %d rows", len(records))
	}
	if records[0].UserMessage != "请执行任务" || records[0].AssistantMessage != "最终回复" {
		t.Fatalf("continuation did not preserve/update turn: %+v", records[0])
	}
	if records[0].Status != database.ConversationStatusCompleted {
		t.Fatalf("status = %q", records[0].Status)
	}
	if records[0].InputTokens != 20 || records[0].OutputTokens != 5 {
		t.Fatalf("tokens should accumulate: %+v", records[0])
	}

	third := []byte(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":[{"type":"input_text","text":"第二个问题"}]}]}`)
	send("req-turn-3", "new-turn", third)
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		records, _, _ = db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{SessionID: "sess-turn-merge"}, true)
		if len(records) == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(records) != 2 {
		t.Fatalf("a new user message must start a new turn, got %d rows", len(records))
	}
}

func TestConversationArchiveSkipsContinuationWithoutUserTurn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)
	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/responses", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		_, _ = c.Writer.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"孤立续轮\"}\n\n")
		_, _ = c.Writer.WriteString("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_orphan\",\"status\":\"completed\",\"output\":[]}}\n\n")
		c.Status(http.StatusOK)
	})
	body := []byte(`{"model":"gpt-6.3-astra","previous_response_id":"resp_missing","input":[{"type":"function_call_output","call_id":"call_1","output":"done"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/responses", bytes.NewReader(body))
	req.Header.Set("Session_id", "sess-orphan")
	req.Header.Set("X-Request-ID", "req-orphan")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	time.Sleep(250 * time.Millisecond)
	if total := archiveTotal(t, db); total != 0 {
		t.Fatalf("continuation without user turn should be skipped, got %d rows", total)
	}
}

func TestConversationArchiveSkipsCompactionHandoff(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)
	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/responses", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		_, _ = c.Writer.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"交接摘要\"}\n\n")
		_, _ = c.Writer.WriteString("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_compact\",\"status\":\"completed\",\"output\":[]}}\n\n")
		c.Status(http.StatusOK)
	})
	body := []byte(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":"You are performing a CONTEXT CHECKPOINT COMPACTION. Create a handoff summary."}]}`)
	req := httptest.NewRequest(http.MethodPost, "/responses", bytes.NewReader(body))
	req.Header.Set("Session_id", "sess-compact")
	req.Header.Set("X-Request-ID", "req-compact")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	time.Sleep(250 * time.Millisecond)
	if total := archiveTotal(t, db); total != 0 {
		t.Fatalf("compaction handoff should not be archived, got %d rows", total)
	}
}

func TestConversationArchiveMergesEnvironmentContextContinuation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, db := newArchiveE2EHandler(t)
	router := gin.New()
	router.Use(withCachedBody())
	router.Use(h.ConversationArchiveMiddleware())
	router.POST("/responses", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		if c.Request.Header.Get("X-Test-Phase") == "env" {
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"继续执行完成\"}\n\n")
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_env_2\",\"status\":\"completed\",\"output\":[]}}\n\n")
		} else {
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.output_text.delta\",\"delta\":\"第一段回复\"}\n\n")
			_, _ = c.Writer.WriteString("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_env_1\",\"status\":\"completed\",\"output\":[]}}\n\n")
		}
		c.Status(http.StatusOK)
	})
	send := func(requestID, phase string, body []byte) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/responses", bytes.NewReader(body))
		req.Header.Set("Session_id", "sess-env")
		req.Header.Set("X-Request-ID", requestID)
		req.Header.Set("X-Test-Phase", phase)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
	}
	send("req-env-1", "normal", []byte(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":"真实问题"}]}`))
	send("req-env-2", "env", []byte(`{"model":"gpt-6.3-astra","previous_response_id":"resp_env_1","input":[{"role":"user","content":"<environment_context>resume</environment_context>"}]}`))
	deadline := time.Now().Add(3 * time.Second)
	var records []database.ConversationRecord
	for time.Now().Before(deadline) {
		records, _, _ = db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{SessionID: "sess-env"}, true)
		if len(records) == 1 && records[0].AssistantMessage == "继续执行完成" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(records) != 1 {
		t.Fatalf("environment context should merge as continuation, got %d rows", len(records))
	}
	if records[0].UserMessage != "真实问题" || records[0].AssistantMessage != "继续执行完成" {
		t.Fatalf("unexpected merged turn: %+v", records[0])
	}
}
