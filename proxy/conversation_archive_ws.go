package proxy

import (
	"strings"
	"time"

	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// buildResponsesWebSocketConversationRecord 从一次 Responses WebSocket 轮次构造会话存档。
// 只保存最终可见的助手文本；thinking / 工具调用 / 纯工具轮次不落库。
// 工具调用轮次即使没有可见文本，只要带了新用户消息，也要落下用户轮次作为
// 后续续轮的合并锚点。
func (h *Handler) buildResponsesWebSocketConversationRecord(c *gin.Context, rawBody, completedPayload []byte, assistantDelta, model, policyEventID string, started time.Time) *database.ConversationRecordInput {
	if h == nil || h.convArchiver == nil || c == nil || len(completedPayload) == 0 {
		return nil
	}
	response := gjson.GetBytes(completedPayload, "response")
	if !response.Exists() {
		return nil
	}
	userText, requestTruncated := archiveRequestText(rawBody, "responses")
	if isInternalArchiveUserText(userText) {
		return nil
	}
	if isEnvironmentArchiveUserText(userText) {
		userText = ""
	}
	if len(rawBody) > archiveMaxRequestBytes {
		requestTruncated = true
	}
	assistant := strings.TrimSpace(assistantDelta)
	if assistant == "" {
		assistant = strings.TrimSpace(responsesOutputText(response.Get("output")))
	}
	toolCall := responsesOutputHasToolCall(response.Get("output"))
	if assistant == "" && (!toolCall || strings.TrimSpace(userText) == "") {
		return nil
	}

	machineID := ""
	if h.convArchiver.exclude.needsMachineID() {
		machineID = archiveRequestMachineID(c, rawBody)
	}
	row := apiKeyRowFromContext(c)
	apiKeyID := requestAPIKeyID(c)
	clientID, _ := resolveAPIKeyClientID(c, row)
	if dimension := h.convArchiver.exclude.match(archiveIdentity{
		MachineID: machineID,
		ClientID:  clientID,
		ClientIP:  archiveExclusionClientIP(c),
		APIKeyID:  apiKeyID,
	}); dimension != "" {
		h.convArchiver.exclude.logHit(dimension)
		return nil
	}

	if model == "" {
		model = strings.TrimSpace(response.Get("model").String())
	}
	responseID := strings.TrimSpace(response.Get("id").String())
	requestID := responseID
	if requestID == "" {
		requestID = strings.TrimSpace(policyEventID)
	}
	if requestID == "" {
		requestID = requestIDFromContext(c)
	}
	if requestID == "" {
		return nil
	}
	previousID := strings.TrimSpace(gjson.GetBytes(rawBody, "previous_response_id").String())
	if previousID == "" {
		previousID = strings.TrimSpace(response.Get("previous_response_id").String())
	}
	sessionID := ""
	if c.Request != nil {
		sessionID = resolveConversationSessionIDFromHeaders(c.Request.Header, rawBody)
	}
	if sessionID == "" {
		sessionID = previousID
	}
	if sessionID == "" {
		sessionID = responseID
	}
	if sessionID == "" {
		sessionID = requestID
	}
	if isInternalConversationSession(sessionID) {
		return nil
	}

	status := database.ConversationStatusCompleted
	if strings.TrimSpace(gjson.GetBytes(completedPayload, "type").String()) == "response.incomplete" {
		status = database.ConversationStatusIncomplete
	}
	if toolCall && status == database.ConversationStatusCompleted {
		status = database.ConversationStatusPartial
	}
	apiKeyName := ""
	if row != nil {
		apiKeyName = strings.TrimSpace(row.Name)
	}
	createdAt := started.UTC()
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	completedAt := time.Now().UTC()
	var completedPtr *time.Time
	if status != database.ConversationStatusPartial {
		completedPtr = &completedAt
	}
	return &database.ConversationRecordInput{
		RequestID:          requestID,
		SessionID:          sessionID,
		APIKeyID:           apiKeyID,
		APIKeyName:         apiKeyName,
		ClientID:           normalizeConversationIdentifier(clientID, 128, "client"),
		ClientIP:           normalizeConversationIdentifier(archiveExclusionClientIP(c), 64, "ip"),
		ResponseID:         responseID,
		PreviousResponseID: previousID,
		Endpoint:           "/v1/responses",
		Model:              truncateArchiveText(model, 100),
		UserMessage:        userText,
		AssistantMessage:   assistant,
		Status:             status,
		StatusCode:         200,
		InputTokens:        int(response.Get("usage.input_tokens").Int()),
		OutputTokens:       int(response.Get("usage.output_tokens").Int()),
		DurationMs:         int(time.Since(createdAt).Milliseconds()),
		Stream:             true,
		Truncated:          requestTruncated,
		CreatedAt:          createdAt,
		UpdatedAt:          completedAt,
		CompletedAt:        completedPtr,
	}
}
