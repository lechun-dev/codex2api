package proxy

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

func TestBuildResponsesWebSocketConversationRecord(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{convArchiver: &conversationArchiver{}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)

	rawBody := []byte(`{"type":"response.create","model":"gpt-6-luna","previous_response_id":"resp_prev","input":[{"role":"user","content":[{"type":"input_text","text":"hello"}]}]}`)
	completed := []byte(`{"type":"response.completed","response":{"id":"resp_1","model":"gpt-6-luna","output":[{"type":"message","content":[{"type":"output_text","text":"final answer"}]}],"usage":{"input_tokens":10,"output_tokens":5}}}`)
	started := time.Now().Add(-2 * time.Second)
	record := h.buildResponsesWebSocketConversationRecord(c, rawBody, completed, "", "gpt-6-luna", "evt_1", started)
	if record == nil {
		t.Fatal("expected record")
	}
	if record.AssistantMessage != "final answer" || record.UserMessage != "hello" {
		t.Fatalf("unexpected messages: %#v", record)
	}
	if record.RequestID != "resp_1" || record.SessionID != "resp_prev" {
		t.Fatalf("unexpected ids: %#v", record)
	}
	if record.InputTokens != 10 || record.OutputTokens != 5 || record.Status != "completed" {
		t.Fatalf("unexpected usage/status: %#v", record)
	}
}

func TestBuildResponsesWebSocketConversationRecordKeepsToolOnlyUserTurn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{convArchiver: &conversationArchiver{}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)

	rawBody := []byte(`{"type":"response.create","model":"gpt-6-luna","input":[{"role":"user","content":[{"type":"input_text","text":"hello"}]}]}`)
	completed := []byte(`{"type":"response.completed","response":{"id":"resp_2","model":"gpt-6-luna","output":[{"type":"function_call","name":"shell","arguments":"{}"}]}}`)
	record := h.buildResponsesWebSocketConversationRecord(c, rawBody, completed, "", "gpt-6-luna", "evt_2", time.Now())
	if record == nil || record.UserMessage != "hello" || record.AssistantMessage != "" || record.Status != database.ConversationStatusPartial {
		t.Fatalf("tool-only user turn should be kept as partial: %#v", record)
	}
}

func TestBuildResponsesWebSocketConversationRecordUsesDeltaFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{convArchiver: &conversationArchiver{}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)

	rawBody := []byte(`{"type":"response.create","model":"gpt-6-luna","input":[{"role":"user","content":[{"type":"input_text","text":"hello"}]}]}`)
	completed := []byte(`{"type":"response.completed","response":{"id":"resp_3","model":"gpt-6-luna","output":[]}}`)
	record := h.buildResponsesWebSocketConversationRecord(c, rawBody, completed, "final answer", "gpt-6-luna", "evt_3", time.Now())
	if record == nil || record.AssistantMessage != "final answer" {
		t.Fatalf("expected delta fallback record, got %#v", record)
	}
}

func TestBuildResponsesWebSocketConversationRecordSkipsGuardian(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handler{convArchiver: &conversationArchiver{}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)

	rawBody := []byte(`{"type":"response.create","model":"gpt-6-luna","session_id":"guardian-v2:s-1","input":[{"role":"user","content":[{"type":"input_text","text":"hello"}]}]}`)
	completed := []byte(`{"type":"response.completed","response":{"id":"resp_g","model":"gpt-6-luna","output":[{"type":"message","content":[{"type":"output_text","text":"final answer"}]}],"usage":{"input_tokens":10,"output_tokens":5}}}`)
	if record := h.buildResponsesWebSocketConversationRecord(c, rawBody, completed, "", "gpt-6-luna", "evt_g", time.Now()); record != nil {
		t.Fatalf("guardian session should not be archived: %#v", record)
	}
}
