package proxy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/codex2api/auth"
	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func TestResponsesWebSocketArchivesFinalReply(t *testing.T) {
	gin.SetMode(gin.TestMode)
	previousExec := WebsocketExecuteFunc
	t.Cleanup(func() { WebsocketExecuteFunc = previousExec })

	sse := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"final answer\"}\n\n" +
		"data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_ws_archive_test\",\"model\":\"gpt-5.5\",\"output\":[{\"type\":\"message\",\"content\":[{\"type\":\"output_text\",\"text\":\"final answer\"}]}],\"usage\":{\"input_tokens\":10,\"output_tokens\":5}}}\n\n"
	WebsocketExecuteFunc = func(context.Context, *auth.Account, []byte, string, string, string, *DeviceProfileConfig, http.Header, string) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(sse)),
		}, nil
	}

	handler, _, _ := setupLifecycleTestHandler(t, "https://upstream.example", "", "gpt-5.5")
	if err := handler.db.EnsureConversationRecords(context.Background()); err != nil {
		t.Fatalf("EnsureConversationRecords: %v", err)
	}
	if err := handler.db.EnsureConversationArchiveSchema(context.Background()); err != nil {
		t.Fatalf("EnsureConversationArchiveSchema: %v", err)
	}
	t.Cleanup(handler.Close)

	router := gin.New()
	router.GET("/v1/responses", handler.ResponsesWebSocket)
	server := httptest.NewServer(router)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/v1/responses"
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"model":"gpt-5.5","input":"hello"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, _, readErr := conn.ReadMessage()
		if readErr != nil {
			t.Fatalf("read completed: %v", readErr)
		}
		// response.completed triggers async archive; reading until completion is enough.
		var deadline = time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			records, total, listErr := handler.db.ListConversationArchives(context.Background(), database.ConversationArchiveFilter{Limit: 10}, true)
			if listErr == nil && total > 0 {
				if records[0].AssistantMessage != "final answer" || records[0].UserMessage != "hello" {
					t.Fatalf("unexpected archive: %#v", records[0])
				}
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("archive record not written after response.completed")
	}
}
