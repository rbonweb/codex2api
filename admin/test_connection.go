package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/codex2api/auth"
	"github.com/codex2api/internal/i18n"
	"github.com/codex2api/proxy"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

var batchTestAccountTimeout = 30 * time.Second
var batchTestWhamTimeout = 5 * time.Second

// testEvent SSE 测试事件
type testEvent struct {
	Type    string `json:"type"`              // test_start | content | diagnostics | test_complete | error
	Text    string `json:"text,omitempty"`    // 内容文本
	Model   string `json:"model,omitempty"`   // 测试模型
	Success bool   `json:"success,omitempty"` // 是否成功
	Error   string `json:"error,omitempty"`   // 错误信息
	// Codex/Responses 测连诊断对象。
	CodexDiagnostics *codexTestDiagnostics `json:"codex_diagnostics,omitempty"`
	// Interrupted 标记 error 事件是传输/流中断(连接失败、读流失败、无终态即断开),
	// 而非上游明确拒绝;降智检测据此决定是否自动重试及展示"已中断"。
	Interrupted bool `json:"interrupted,omitempty"`
}

type responsesTerminalOutcome uint8

const (
	responsesTerminalUnknown responsesTerminalOutcome = iota
	responsesTerminalSuccess
	responsesTerminalFailed
	responsesTerminalUsageLimited
)

func classifyResponsesTerminalEvent(data []byte) responsesTerminalOutcome {
	eventType := gjson.GetBytes(data, "type").String()
	switch eventType {
	case "response.completed":
		status := strings.ToLower(strings.TrimSpace(gjson.GetBytes(data, "response.status").String()))
		if status == "failed" || status == "incomplete" {
			if proxy.IsUsageLimitReachedError(data) {
				return responsesTerminalUsageLimited
			}
			return responsesTerminalFailed
		}
		return responsesTerminalSuccess
	case "response.failed", "error":
		if proxy.IsUsageLimitReachedError(data) {
			return responsesTerminalUsageLimited
		}
		return responsesTerminalFailed
	default:
		return responsesTerminalUnknown
	}
}

func (h *Handler) applyResponsesUsageLimitFailure(account *auth.Account, resp *http.Response, model string, payload []byte) bool {
	if h == nil || h.store == nil || account == nil || !proxy.IsUsageLimitReachedError(payload) {
		return false
	}
	proxy.Apply429Cooldown(h.store, account, payload, resp, model)
	return true
}

// TestConnection 测试账号连接（SSE 流式返回）
// GET /api/admin/accounts/:id/test
func (h *Handler) TestConnection(c *gin.Context) {
	h.testConnection(c, nil)
}

func (h *Handler) testConnection(c *gin.Context, quality *qualityTestRequest) {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, "无效的账号 ID")
		return
	}

	// 查找运行时账号；回收站中的账号不在运行时池，构建临时账号做连通性
	// 测试（不参与调度，测试结果不回写账号状态）。
	account := h.store.FindByID(id)
	isTransient := false
	if account == nil {
		if quality != nil {
			writeError(c, http.StatusNotFound, "账号不在运行时池中")
			return
		}
		transient, buildErr := h.store.BuildTransientAccountByID(c.Request.Context(), id)
		if buildErr != nil || transient == nil {
			writeError(c, http.StatusNotFound, "账号不在运行时池中")
			return
		}
		account = transient
		isTransient = true
	}
	// 连接测试虽是 SSE GET，却会写入未授权、错误、限流或恢复状态。等流结束后
	// 再失效列表/分析快照，避免账号页继续把已判定的 401 账号显示为“未采样”。
	if !isTransient {
		defer h.invalidateAccountSnapshotCaches()
	}

	// Agent Identity 无 AT，凭私钥动态签名，跳过 AT 预检（请求走 Codex 执行器动态签名）。
	if !isOpenAIResponsesAccount && !isAntigravityAccount && !account.IsCodexAgentIdentity() && account.GetAccessToken() == "" {
		writeError(c, http.StatusBadRequest, "账号没有可用的 Access Token，请先刷新")
		return
	}
	// Antigravity OAuth 号的 AT 会过期；测连前若已无 AT，先用 RT 换一次，
	// 让操作者看到的是推理结果而不是必然的 401。回收站里的临时账号不回写凭据。
	if isAntigravityAccount && !isTransient && account.AntigravityAuthKind() == auth.AntigravityAuthKindOAuth {
		if _, bearer := account.AntigravityCredentials(); bearer == "" {
			if refreshErr := h.store.RefreshAntigravityAccount(c.Request.Context(), account); refreshErr != nil {
				writeError(c, http.StatusBadRequest, "Antigravity 账号没有可用的 Access Token，刷新失败: "+refreshErr.Error())
				return
			}
		}
	}
	if !isTransient {
		if err := h.ensureKiroBearer(c.Request.Context(), account); err != nil {
			writeError(c, http.StatusBadRequest, "Kiro 账号令牌刷新失败: "+err.Error())
			return
		}
	}

	requestedModel := strings.TrimSpace(c.Query("model"))
	if quality != nil {
		requestedModel = quality.Model
		if err := h.validateQualityTestForAccount(c.Request.Context(), account, *quality); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
	}
	testModel, err := h.connectionTestModelForAccount(c.Request.Context(), account, requestedModel)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	prompt := c.Query("prompt")
	hasPrompt := quality == nil && c.Request.URL.Query().Has("prompt")
	if hasPrompt && (strings.TrimSpace(prompt) == "" || len([]rune(prompt)) > auth.MaxTestContentRunes) {
		writeError(c, http.StatusBadRequest, fmt.Sprintf("测试内容不能为空，且不能超过 %d 个字符", auth.MaxTestContentRunes))
		return
	}
	payload := h.buildAccountConnectionTestPayload(c.Request.Context(), account, testModel)
	if quality != nil {
		payload, err = buildQualityTestPayload(account, testModel, *quality)
		if err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
	} else if hasPrompt {
		payload = buildTestPayloadWithContent(testModel, prompt)
	}

	// 探针本身也进用量记录:测连 / 降智检测各有独立内部原因,用量页据此打标。
	usageReason := connectionTestReason(quality)
	if c.GetBool(scheduledTestContextKey) {
		usageReason = "scheduled_connection_test"
		// Codex Responses models do not all expose the same reasoning tiers.
		// `none` is the lowest-cost tier supported by gpt-6-luna and avoids
		// sending the unsupported `minimal` value to the upstream API.
		payload, _ = sjson.SetBytes(payload, "reasoning.effort", "none")
	}
	usageEndpoint := connectionTestEndpoint(account)
	usageEffort := connectionTestReasoningEffort(payload)

	// 设置 SSE 响应头
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Writer.Flush()

	// 发送 test_start
	sendTestEvent(c, testEvent{Type: "test_start", Model: testModel})

	// 回收站账号：记录最近测试结果；restore_on_success=true 时测试通过自动恢复。
	restoreOnSuccess := isTransient && strings.EqualFold(strings.TrimSpace(c.Query("restore_on_success")), "true")
	transientOutcome := "failed"
	if isTransient {
		defer func() {
			h.persistRecycleBinTestResult(id, transientOutcome)
		}()
	}

	// 构建最小测试请求体（参考 sub2api createOpenAITestPayload）
	// 发送请求
	start := time.Now()
	var resp *http.Response
	var reqErr error
	if quality != nil || c.GetBool(scheduledTestContextKey) {
		// 降智检测和定时激活均使用独立 HTTP SSE，不依赖 WS 续链或重连；
		// 不受"强制 WebSocket"影响,也不占用/依赖池化长连接。
		resp, reqErr = proxy.ExecuteRequest(c.Request.Context(), account, payload, "", h.store.ResolveProxyForAccount(account), "", nil, nil, false)
	} else {
		resp, reqErr = proxy.ExecuteRequest(c.Request.Context(), account, payload, "", h.store.ResolveProxyForAccount(account), "", nil, nil)
	}
	if reqErr != nil {
		h.logConnectionTestTransportFailure(c, account, usageReason, usageEndpoint, testModel, usageEffort, start, reqErr)
		event := testEvent{Type: "error", Error: fmt.Sprintf("请求失败: %s", reqErr.Error()), Interrupted: true}
		failed := newCodexTestRecorder(nil, testModel, account, start)
		event.CodexDiagnostics = failed.finish()
		event.Error = sanitizeCodexTestText(event.Error, failed.secrets)
		sendTestEvent(c, event)
		return
	}
	defer resp.Body.Close()
	// Codex/Responses 测连诊断:拿到响应头即先推一帧(状态码、用量窗口头),流结束后
	// 再补最终帧(耗时、终态、usage、正文预览)。最终帧在终止事件之后,客户端要读到
	// SSE 关闭再刷新账号快照。
	recorder := newCodexTestRecorder(resp, testModel, account, start)
	defer func() {
		diagnostics := recorder.finish()
		sendTestEvent(c, testEvent{Type: "diagnostics", CodexDiagnostics: diagnostics})
		usage := connectionTestUsageFromCodex(diagnostics, testModel)
		usage.Reason, usage.Endpoint, usage.ReasoningEffort = usageReason, usageEndpoint, usageEffort
		h.logConnectionTestUsage(c, account, usage)
	}()
	sendTestEvent(c, testEvent{Type: "diagnostics", CodexDiagnostics: recorder.details})

	if resp.StatusCode != http.StatusOK {
		if !isTransient {
			proxy.SyncCodexUsageState(h.store, account, resp)
		}
		errBody, _ := io.ReadAll(resp.Body)
		recorder.observe(errBody)
		errMsg := fmt.Sprintf("上游返回 %d: %s", resp.StatusCode, truncate(string(errBody), 500))
		if !isTransient {
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				h.store.MarkCooldownWithError(account, 24*time.Hour, "unauthorized", errMsg)
			case http.StatusPaymentRequired:
				// 测连 402 是账号侧计费/工作区拒绝，标成错误，避免继续显示成「未采样」。
				if proxy.IsDeactivatedWorkspaceError(errBody) {
					h.store.MarkDeactivatedWorkspace(account, errMsg)
				} else {
					h.store.MarkError(account, errMsg)
				}
			case http.StatusForbidden:
				if proxy.IsAgentRuntimeDeletedError(errBody) {
					h.store.MarkCooldownWithErrorExactDuration(account, 24*time.Hour, "unauthorized", errMsg)
				} else if proxy.IsDeactivatedWorkspaceError(errBody) {
					h.store.MarkDeactivatedWorkspace(account, errMsg)
				} else if account.IsKiro() {
					proxy.ApplyKiroCooldown(h.store, account, resp.StatusCode, errBody)
				} else if account.IsOpenCode() {
					proxy.ApplyOpenCodeCooldown(h.store, account, resp.StatusCode, errBody, resp)
				}
			case http.StatusTooManyRequests:
				// Grok 虽是 relay 风格，但有自己的免费额度语义（free-usage-exhausted → 24h），
				// 不能并入"relay 一律 1 分钟 rate_limited"，否则耗尽会被标成短冷却、1 分钟即恢复。
				// Antigravity 的 429 带 Google 结构化配额状态，按（账号,模型）冷却并取上游重试提示。
				if isAntigravityAccount {
					proxy.ApplyAntigravityCooldown(h.store, account, resp.StatusCode, errBody, resp, testModel)
				} else if account.IsKiro() {
					proxy.ApplyKiroCooldown(h.store, account, resp.StatusCode, errBody)
				} else if account.IsOpenCode() {
					proxy.ApplyOpenCodeCooldown(h.store, account, resp.StatusCode, errBody, resp)
				} else if isOpenAIResponsesAccount && !account.IsGrokAPI() {
					h.store.MarkCooldown(account, time.Minute, "rate_limited")
				} else {
					proxy.Apply429Cooldown(h.store, account, errBody, resp, testModel)
				}
			case http.StatusServiceUnavailable:
				// Cloud Code 用 503 表达共享容量耗尽（MODEL_CAPACITY_EXHAUSTED），只做模型级短冷却。
				if isAntigravityAccount {
					proxy.ApplyAntigravityCooldown(h.store, account, resp.StatusCode, errBody, resp, testModel)
				}
			}
		}
		// 429 限流代表账号有效、只是被限流，不计为失败。
		if isTransient && resp.StatusCode == http.StatusTooManyRequests {
			transientOutcome = "rate_limited"
		}
		sendTestEvent(c, testEvent{Type: "error", Error: errMsg})
		return
	}

	var usageState proxy.CodexUsageSyncResult
	usageStore := h.store
	if isTransient {
		usageStore = nil // 临时账号只读取用量头用于展示，不写入存储
	}
	usageState = proxy.SyncCodexUsageState(usageStore, account, resp)
	if !isTransient {
		applyUsageLimitedTestState(h.store, account, usageState)
	}
	if msg, limited := formatUsageLimitedTestError(usageState); limited {
		// 用量耗尽属于限流类，不计为失败。
		if isTransient {
			transientOutcome = "rate_limited"
		}
		sendTestEvent(c, testEvent{Type: "error", Error: msg})
		return
	}

	// 解析 SSE 流
	hasContent := false
	gotTerminal := false
	sentTerminal := false
	var lastUpstreamEvent []byte
	emitContent := func(text string) {
		hasContent = true
		recorder.contentReceived()
		sendTestEvent(c, testEvent{Type: "content", Text: text})
	}
	readErr := proxy.ReadSSEStream(resp.Body, func(data []byte) bool {
		lastUpstreamEvent = append(lastUpstreamEvent[:0], data...)
		recorder.observe(data)
		eventType := gjson.GetBytes(data, "type").String()

		switch eventType {
		case "response.output_text.delta":
			delta := gjson.GetBytes(data, "delta").String()
			if delta != "" {
				emitContent(delta)
			}
		case "response.output_text.done":
			if !hasContent {
				text := gjson.GetBytes(data, "text").String()
				if text != "" {
					emitContent(text)
				}
			}
		case "response.content_part.done":
			if !hasContent {
				text := gjson.GetBytes(data, "part.text").String()
				if text != "" {
					emitContent(text)
				}
			}
		case "response.output_item.done":
			if !hasContent {
				text := extractOutputItemText(gjson.GetBytes(data, "item"))
				if text != "" {
					emitContent(text)
				}
			}
		case "response.completed":
			gotTerminal = true
			if status := gjson.GetBytes(data, "response.status").String(); status == "failed" || status == "incomplete" {
				sentTerminal = true
				if !isTransient {
					h.applyResponsesUsageLimitFailure(account, resp, testModel, data)
				}
				if isTransient && proxy.IsUsageLimitReachedError(data) {
					transientOutcome = "rate_limited"
				}
				sendTestEvent(c, testEvent{Type: "error", Error: formatUpstreamTestError(data, "上游返回 "+status)})
				return false
			}
			if !hasContent {
				text := extractCompletedOutputText(data)
				if text != "" {
					emitContent(text)
				}
			}
			if !hasContent {
				sentTerminal = true
				sendTestEvent(c, testEvent{Type: "error", Error: formatNoOutputUpstreamError(data)})
				return false
			}
			// 测试成功即重置失败/冷却状态，用量限制由调度器自行判断；
			// 临时账号（回收站）不回写任何调度状态。
			if !isTransient && (usageState.UsageWindowLimitsIgnored || (!usageState.Premium5hRateLimited && (!usageState.HasUsage7d || usageState.UsagePct7d < 100))) {
				h.store.RecordManualTestSuccess(account, time.Since(start))
			}
			if isTransient {
				transientOutcome = "success"
				if restoreOnSuccess {
					restoreCtx, restoreCancel := context.WithTimeout(context.Background(), 5*time.Second)
					restoreErr := h.restoreAccountByID(restoreCtx, id)
					restoreCancel()
					if restoreErr != nil {
						sendTestEvent(c, testEvent{Type: "content", Text: "\n\n--- 自动恢复失败: " + restoreErr.Error() + " ---"})
					}
				}
			}
			if quality == nil {
				duration := time.Since(start).Milliseconds()
				sendTestEvent(c, testEvent{
					Type: "content",
					Text: fmt.Sprintf("\n\n--- 耗时 %dms ---", duration),
				})
			}
			sendTestEvent(c, testEvent{Type: "test_complete", Success: true})
			sentTerminal = true
			return false
		case "response.failed":
			gotTerminal = true
			sentTerminal = true
			if !isTransient {
				h.applyResponsesUsageLimitFailure(account, resp, testModel, data)
			}
			if isTransient && proxy.IsUsageLimitReachedError(data) {
				transientOutcome = "rate_limited"
			}
			sendTestEvent(c, testEvent{Type: "error", Error: formatUpstreamTestError(data, "上游返回 response.failed")})
			return false
		case "error":
			gotTerminal = true
			sentTerminal = true
			if !isTransient {
				h.applyResponsesUsageLimitFailure(account, resp, testModel, data)
			}
			if isTransient && proxy.IsUsageLimitReachedError(data) {
				transientOutcome = "rate_limited"
			}
			sendTestEvent(c, testEvent{Type: "error", Error: formatUpstreamTestError(data, "上游返回 error 事件")})
			return false
		}
		return true
	})

	if readErr != nil && !sentTerminal {
		sendTestEvent(c, testEvent{Type: "error", Error: "读取上游流失败: " + readErr.Error(), Interrupted: true})
		return
	}
	if !gotTerminal && !sentTerminal {
		sendTestEvent(c, testEvent{Type: "error", Error: formatMissingTerminalUpstreamError(lastUpstreamEvent), Interrupted: true})
	}
}

func buildConnectionTestPayload(store *auth.Store, model string) []byte {
	content := auth.DefaultTestContent
	if store != nil {
		content = store.GetTestContent()
	}
	// 多行内容按行随机抽取 + 变量展开（issue #320），减少批量账号
	// 共用同一句测活内容的指纹特征。单行配置行为不变。
	return buildTestPayloadWithContent(model, auth.RenderTestContent(content))
}

// connectionTestContentForAccount 返回测连应发送的用户输入（已做多行抽取与变量展开），取全局测活内容。
func (h *Handler) connectionTestContentForAccount(ctx context.Context, account *auth.Account) string {
	content := auth.DefaultTestContent
	if h != nil && h.store != nil {
		content = h.store.GetTestContent()
	}
	return auth.RenderTestContent(content)
}

// buildAccountConnectionTestPayload 构造 Responses 形状的测连请求体；用户输入取全局测活内容。
func (h *Handler) buildAccountConnectionTestPayload(ctx context.Context, account *auth.Account, model string) []byte {
	content := h.connectionTestContentForAccount(ctx, account)
	return buildTestPayloadWithContent(model, content)
}

// buildTestPayload 构建默认最小测试请求体
func buildTestPayload(model string) []byte {
	return buildTestPayloadWithContent(model, auth.DefaultTestContent)
}

// buildTestPayloadWithContent 构建带自定义用户输入内容的最小测试请求体
func buildTestPayloadWithContent(model string, content string) []byte {
	content = auth.NormalizeTestContent(content)
	payload := []byte(`{}`)
	payload, _ = sjson.SetBytes(payload, "model", model)
	payload, _ = sjson.SetBytes(payload, "input", []map[string]any{
		{
			"role": "user",
			"content": []map[string]any{
				{
					"type": "input_text",
					"text": content,
				},
			},
		},
	})
	payload, _ = sjson.SetBytes(payload, "stream", true)
	payload, _ = sjson.SetBytes(payload, "store", false)
	payload, _ = sjson.SetBytes(payload, "instructions", "You are a helpful assistant. Reply briefly.")
	return payload
}

func formatUsageLimitedTestError(state proxy.CodexUsageSyncResult) (string, bool) {
	if state.UsageWindowLimitsIgnored {
		return "", false
	}
	if state.Premium5hRateLimited {
		remaining := time.Until(state.Reset5hAt).Round(time.Second)
		if remaining < 0 {
			remaining = 0
		}
		return fmt.Sprintf("上游探针返回 200，但 Codex 5h 用量头已达 %.0f%%，账号已保持限流状态，预计 %s 后恢复。", state.UsagePct5h, remaining), true
	}
	if state.HasUsage7d && state.UsagePct7d >= 100 {
		return fmt.Sprintf("上游探针返回 200，但 Codex 7d 用量头已达 %.0f%%，账号已标记为限流/用量耗尽状态。", state.UsagePct7d), true
	}
	return "", false
}

func applyUsageLimitedAccountState(store *auth.Store, account *auth.Account, state proxy.CodexUsageSyncResult) bool {
	if store == nil || account == nil {
		return false
	}
	if state.UsageWindowLimitsIgnored {
		return false
	}
	if state.Premium5hRateLimited || state.Usage7dRateLimited {
		return true
	}
	if state.HasUsage7d && state.UsagePct7d >= 100 {
		return store.MarkUsage7dRateLimited(account)
	}
	return false
}

func applyUsageLimitedTestState(store *auth.Store, account *auth.Account, state proxy.CodexUsageSyncResult) {
	applyUsageLimitedAccountState(store, account, state)
}

// sendTestEvent 发送 SSE 事件
func sendTestEvent(c *gin.Context, event testEvent) {
	rememberConnectionTestError(c, event)
	event.Error = i18n.ForRequest(c.Request, event.Error)
	data, err := json.Marshal(event)
	if err != nil {
		log.Printf("序列化测试事件失败: %v", err)
		return
	}
	if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", data); err != nil {
		log.Printf("写入 SSE 事件失败: %v", err)
		return
	}
	c.Writer.Flush()
}

// truncate 截断字符串
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func extractCompletedOutputText(data []byte) string {
	if text := gjson.GetBytes(data, "response.output_text").String(); text != "" {
		return text
	}
	return extractOutputItemText(gjson.GetBytes(data, "response"))
}

func extractOutputItemText(item gjson.Result) string {
	var b strings.Builder
	writeTextFromOutputItem(&b, item)
	return b.String()
}

func writeTextFromOutputItem(b *strings.Builder, item gjson.Result) {
	if !item.Exists() {
		return
	}
	switch item.Get("type").String() {
	case "output_text", "text":
		b.WriteString(item.Get("text").String())
	case "message", "assistant":
		writeTextFromContentArray(b, item.Get("content"))
	default:
		if output := item.Get("output"); output.IsArray() {
			output.ForEach(func(_, child gjson.Result) bool {
				writeTextFromOutputItem(b, child)
				return true
			})
		}
		writeTextFromContentArray(b, item.Get("content"))
	}
}

func writeTextFromContentArray(b *strings.Builder, content gjson.Result) {
	if !content.IsArray() {
		return
	}
	content.ForEach(func(_, part gjson.Result) bool {
		partType := part.Get("type").String()
		if partType == "output_text" || partType == "text" {
			b.WriteString(part.Get("text").String())
		}
		return true
	})
}

func formatUpstreamTestError(data []byte, fallback string) string {
	msg := firstNonEmptyGJSONString(data,
		"response.status_details.error.message",
		"response.error.message",
		"error.message",
		"message",
		"response.incomplete_details.reason",
		"response.status_details.message",
	)
	if msg == "" {
		msg = fallback
	}

	code := firstNonEmptyGJSONString(data,
		"response.status_details.error.code",
		"response.error.code",
		"error.code",
	)
	if code != "" && !strings.Contains(msg, code) {
		msg += " (code: " + code + ")"
	}

	return formatUpstreamEventDetail(msg, data)
}

func formatNoOutputUpstreamError(data []byte) string {
	msg := "上游已完成但没有返回文本输出"
	if status := gjson.GetBytes(data, "response.status").String(); status != "" && status != "completed" {
		msg = "上游响应状态: " + status
	}
	if reason := gjson.GetBytes(data, "response.incomplete_details.reason").String(); reason != "" {
		msg += " (" + reason + ")"
	}
	return formatUpstreamEventDetail(msg, data)
}

func formatMissingTerminalUpstreamError(lastEvent []byte) string {
	if len(lastEvent) == 0 {
		return "上游流结束但未收到任何事件"
	}
	return formatUpstreamEventDetail("上游流提前结束，未收到 response.completed 或 response.failed", lastEvent)
}

func firstNonEmptyGJSONString(data []byte, paths ...string) string {
	for _, path := range paths {
		if value := strings.TrimSpace(gjson.GetBytes(data, path).String()); value != "" {
			return value
		}
	}
	return ""
}

func formatUpstreamEventDetail(message string, data []byte) string {
	if len(data) == 0 {
		return message
	}
	detail := string(data)
	var parsed any
	if err := json.Unmarshal(data, &parsed); err == nil {
		if pretty, err := json.MarshalIndent(parsed, "", "  "); err == nil {
			detail = string(pretty)
		}
	}
	return message + "\n\n上游事件:\n" + truncate(detail, 3000)
}

func isSupportedConnectionTestModel(model string) bool {
	if strings.Contains(strings.ToLower(model), "image") {
		return false
	}
	for _, supported := range proxy.SupportedModels {
		if model == supported {
			return true
		}
	}
	return false
}

func (h *Handler) connectionTestModel(ctx context.Context) string {
	model := strings.TrimSpace(h.store.GetTestModel())
	if proxy.IsTextTestModelID(ctx, h.db, model) {
		return model
	}
	models := proxy.TextTestModelIDs(ctx, h.db)
	if len(models) > 0 {
		return models[0]
	}
	return auth.DefaultTestModel
}

func (h *Handler) connectionTestModelForAccount(ctx context.Context, account *auth.Account, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return h.connectionTestModel(ctx), nil
	}
	if !proxy.IsTextTestModelID(ctx, h.db, requested) {
		return "", fmt.Errorf("不支持的测试模型: %s", requested)
	}
	if account != nil && account.IsKiro() {
		return kiroConnectionTestModel(account, requested, h.channelTestSettingsForAccount(ctx, account).TestModel)
	}
	if account != nil && account.IsOpenCode() {
		return openCodeConnectionTestModel(account, requested, h.channelTestSettingsForAccount(ctx, account).TestModel)
	}
	if account == nil || !account.IsRelayStyle() {
		if requested == "" {
			return h.connectionTestModel(ctx), nil
		}
		if !proxy.IsTextTestModelID(ctx, h.db, requested) {
			return "", fmt.Errorf("不支持的测试模型: %s", requested)
		}
		return requested, nil
	}

	models := account.OpenAIResponsesModels()
	textModels := make([]string, 0, len(models))
	for _, model := range models {
		if isTextConnectionModel(model) {
			textModels = append(textModels, strings.TrimSpace(model))
		}
	}
	// Grok 账号常不预声明 models（依赖上游 /v1/models），回落到常见文本模型。
	if len(textModels) == 0 && account.IsGrokAPI() {
		textModels = append(textModels, defaultGrokConnectionTestModels(account)...)
	}
	if len(textModels) == 0 {
		return "", fmt.Errorf("该 Responses API 账号没有可用于测试的文本模型")
	}
	if requested != "" {
		if mappedModel, ok := proxy.ResolveAccountModelMapping(account, requested); ok && mappedModel != "" {
			for _, model := range textModels {
				if strings.EqualFold(model, mappedModel) {
					return mappedModel, nil
				}
			}
		}
		for _, model := range textModels {
			if strings.EqualFold(model, requested) {
				return model, nil
			}
		}
		return "", fmt.Errorf("该账号不支持测试模型: %s", requested)
	}

	defaultModel := strings.TrimSpace(h.store.GetTestModel())
	for _, model := range textModels {
		if strings.EqualFold(model, defaultModel) {
			return model, nil
		}
	}
	return textModels[0], nil
}

func isTextConnectionModel(model string) bool {
	model = strings.TrimSpace(strings.ToLower(model))
	return model != "" && !strings.Contains(model, "image")
}

// Shared quality-test and channel settings menus offer only active IDs.
func antigravityConnectionTestModels(account *auth.Account) []string {
	return slices.DeleteFunc(antigravityDiagnosticModels(account), proxy.AntigravityDisabledModel)
}

// Only an explicit connection test may target a disabled placeholder still
// present in the account catalog.
func antigravityDiagnosticModels(account *auth.Account) []string {
	if account == nil {
		return nil
	}
	if account.AntigravityAuthKind() == auth.AntigravityAuthKindAPIKey {
		return proxy.AntigravityAccountModelIDs(account)
	}
	published := proxy.AntigravityAdminModelIDs(account.AntigravityModels())
	models := make([]string, 0, len(published))
	for _, model := range published {
		if isTextConnectionModel(model) {
			models = append(models, strings.TrimSpace(model))
		}
	}
	return models
}

// antigravityConnectionTestModel 选定 Antigravity 测连模型。显式指定的模型
// 不受模型级冷却阻拦（手工测试本身就是操作者在主动复探）；自动选模时依次尝试
// 各级默认（渠道设置、全局测试模型），再偏向版本最新的 flash 低档，最后才落到
// 第一个未冷却的模型。
func antigravityConnectionTestModel(account *auth.Account, requested string, defaultModels ...string) (string, error) {
	models := antigravityDiagnosticModels(account)
	if len(models) == 0 {
		return "", fmt.Errorf("该 Antigravity 账号没有可用于测试的文本模型")
	}
	requested = strings.TrimSpace(requested)
	if requested != "" {
		for _, model := range models {
			if strings.EqualFold(model, requested) {
				return model, nil
			}
		}
		return "", fmt.Errorf("该 Antigravity 账号不支持测试模型: %s", requested)
	}
	models = slices.DeleteFunc(models, proxy.AntigravityDisabledModel)
	if len(models) == 0 {
		return "", errAntigravityNoEnabledTestModel
	}
	for _, defaultModel := range defaultModels {
		defaultModel = strings.TrimSpace(defaultModel)
		if defaultModel == "" {
			continue
		}
		for _, model := range models {
			if strings.EqualFold(model, defaultModel) && !account.IsModelRateLimited(model) {
				return model, nil
			}
		}
	}
	if model := preferredAntigravityFlashLowModel(models, account.IsModelRateLimited); model != "" {
		return model, nil
	}
	for _, model := range models {
		if !account.IsModelRateLimited(model) {
			return model, nil
		}
	}
	return models[0], nil
}

// preferredAntigravityFlashLowModel 在 flash 低档里挑版本号最高的那个。账号同步到的
// 目录会长期保留已下线的旧版（如 gemini-3.5-flash 上游只回一句下线提示就断流），
// 老版本排在前面，按目录顺序取首个会把测连默认打到死模型上。
func preferredAntigravityFlashLowModel(models []string, rateLimited func(string) bool) string {
	best := ""
	bestVersion := -1.0
	for _, model := range models {
		lower := strings.ToLower(strings.TrimSpace(model))
		if !strings.Contains(lower, "flash") || !strings.HasSuffix(lower, "-low") {
			continue
		}
		if rateLimited != nil && rateLimited(model) {
			continue
		}
		version := antigravityModelVersion(lower)
		if best == "" || version > bestVersion {
			best, bestVersion = strings.TrimSpace(model), version
		}
	}
	return best
}

// antigravityModelVersion 取 gemini-<major>.<minor>-… 里的数字版本；解析不出返回 0。
func antigravityModelVersion(model string) float64 {
	rest := strings.TrimPrefix(model, "gemini-")
	if rest == model {
		return 0
	}
	end := 0
	for end < len(rest) && (rest[end] == '.' || (rest[end] >= '0' && rest[end] <= '9')) {
		end++
	}
	if end == 0 {
		return 0
	}
	version, err := strconv.ParseFloat(strings.TrimSuffix(rest[:end], "."), 64)
	if err != nil {
		return 0
	}
	return version
}

// executeAntigravityConnectionTest 用 Antigravity 专属执行器跑测连请求，
// 返回的是已归一化成 Responses SSE 的响应，后续可复用 Codex 路径的流解析。
// 与调度路径一致：OAuth 号收到 401 先用 RT 换一次 AT 再重试一次，避免仅因
// AT 过期就把号标成未授权；allowRefresh=false（回收站临时账号）不回写凭据。
func (h *Handler) executeAntigravityConnectionTest(ctx context.Context, account *auth.Account, model string, payload []byte, proxyURL string, allowRefresh bool) (*http.Response, error) {
	validateDisabledModel := func() error {
		if proxy.AntigravityDisabledModel(model) {
			_, err := antigravityConnectionTestModel(account, model)
			return err
		}
		return nil
	}
	if err := validateDisabledModel(); err != nil {
		return nil, err
	}
	execute := h.antigravityProbeExecutor()
	resp, err := execute(ctx, account, model, payload, true, proxyURL)
	if err != nil || resp == nil {
		return resp, err
	}
	if resp.StatusCode != http.StatusUnauthorized || !allowRefresh || h == nil || h.store == nil ||
		account.AntigravityAuthKind() != auth.AntigravityAuthKindOAuth {
		return resp, nil
	}
	if refreshErr := h.store.RefreshAntigravityAccount(ctx, account); refreshErr != nil {
		// 刷新也失败：把原始 401 交给调用方按未授权处理。
		return resp, nil
	}
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
	// Refresh may replace the catalog as well as the token. Do not retry a
	// disabled placeholder that is no longer owned by this account.
	if err := validateDisabledModel(); err != nil {
		return nil, err
	}
	return execute(ctx, account, model, payload, true, proxyURL)
}

type batchTestRequest struct {
	IDs      *[]int64                  `json:"ids"`
	Selector *accountOperationSelector `json:"selector,omitempty"`
	// RestoreOnSuccess 仅回收站批量测试使用：测试通过的账号自动恢复到账号池。
	RestoreOnSuccess bool `json:"restore_on_success"`
}

// persistRecycleBinTestResult 将回收站测试结果写入账号 credentials，供列表展示。
func (h *Handler) persistRecycleBinTestResult(id int64, status string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := h.db.UpdateCredentials(ctx, id, map[string]interface{}{
		"recycle_last_test_status": status,
		"recycle_last_test_at":     time.Now().Format(time.RFC3339),
	}); err != nil {
		log.Printf("写入回收站测试结果失败 (account %d): %v", id, err)
	}
}

type batchOperationEvent struct {
	Type         string `json:"type"` // start | progress | complete
	Action       string `json:"action"`
	Status       string `json:"status,omitempty"`
	HTTPStatus   int    `json:"http_status,omitempty"`
	Current      int    `json:"current"`
	Total        int    `json:"total"`
	Success      int64  `json:"success"`
	Failed       int64  `json:"failed"`
	Banned       int64  `json:"banned,omitempty"`
	RateLimited  int64  `json:"rate_limited,omitempty"`
	Deleted      int64  `json:"deleted,omitempty"`
	AccountID    int64  `json:"account_id,omitempty"`
	AccountName  string `json:"account_name,omitempty"`
	AccountEmail string `json:"account_email,omitempty"`
	Message      string `json:"message,omitempty"`
	Error        string `json:"error,omitempty"`
}

func runtimeAccountOperationIdentity(account *auth.Account) (string, string) {
	if account == nil {
		return "", ""
	}
	account.Mu().RLock()
	email := strings.TrimSpace(account.Email)
	account.Mu().RUnlock()
	return "", email
}

func batchOperationHTTPStatus(status, message string) int {
	if status == "success" {
		return http.StatusOK
	}

	normalized := strings.ToLower(message)
	for _, marker := range []string{
		"上游返回 ",
		"http ",
		"status code ",
		"status ",
		"status=",
		"status:",
		"状态码 ",
	} {
		index := strings.Index(normalized, marker)
		if index < 0 {
			continue
		}
		remainder := strings.TrimLeft(normalized[index+len(marker):], " :=-")
		if len(remainder) < 3 {
			continue
		}
		code, err := strconv.Atoi(remainder[:3])
		if err == nil && code >= 100 && code <= 599 {
			return code
		}
	}
	return 0
}

type batchTestCounts struct {
	Total       int
	Success     int64
	Failed      int64
	Banned      int64
	RateLimited int64
}

func resolveBatchTestAccounts(store *auth.Store, ids *[]int64) ([]*auth.Account, int) {
	if store == nil {
		return nil, 0
	}
	if ids == nil {
		return store.Accounts(), 0
	}

	accounts := make([]*auth.Account, 0, len(*ids))
	missing := 0
	seen := make(map[int64]struct{}, len(*ids))
	for _, id := range *ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		acc := store.FindByID(id)
		if acc == nil {
			missing++
			continue
		}
		accounts = append(accounts, acc)
	}
	return accounts, missing
}

// BatchTest 批量测试账号连接；未传 ids 时测试所有账号，传 ids 时仅测试指定账号。
// POST /api/admin/accounts/batch-test
func (h *Handler) BatchTest(c *gin.Context) {
	var req batchTestRequest
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			writeError(c, http.StatusBadRequest, "请求格式错误")
			return
		}
	}
	if req.IDs != nil && req.Selector != nil {
		writeError(c, http.StatusBadRequest, "ids 与 selector 不能同时提供")
		return
	}
	if req.Selector != nil {
		selectorCtx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
		ids, err := h.resolveAccountOperationSelector(selectorCtx, req.Selector)
		cancel()
		if err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		req.IDs = &ids
	}
	if req.IDs != nil && len(*req.IDs) == 0 {
		writeError(c, http.StatusBadRequest, "请提供要测试的账号 ID 列表")
		return
	}

	accounts, missingCount := resolveBatchTestAccounts(h.store, req.IDs)
	h.serveBatchTest(c, accounts, missingCount, h.runSingleBatchTest)
}

// RecycleBinBatchTest 批量测试回收站账号连接；未传 ids 时测试回收站全部账号。
// 账号以临时对象构建，不参与调度，测试结果不回写任何账号状态。
// POST /api/admin/accounts/recycle-bin/batch-test
func (h *Handler) RecycleBinBatchTest(c *gin.Context) {
	var req batchTestRequest
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			writeError(c, http.StatusBadRequest, "请求格式错误")
			return
		}
	}
	if req.IDs != nil && len(*req.IDs) == 0 {
		writeError(c, http.StatusBadRequest, "请提供要测试的账号 ID 列表")
		return
	}
	if req.Selector != nil {
		writeError(c, http.StatusBadRequest, "回收站批量测试不支持 selector")
		return
	}

	listCtx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	rows, err := h.db.ListDeleted(listCtx)
	cancel()
	if err != nil {
		writeInternalError(c, err)
		return
	}
	binIDs := make(map[int64]struct{}, len(rows))
	for _, row := range rows {
		binIDs[row.ID] = struct{}{}
	}

	wanted := make([]int64, 0, len(rows))
	missing := 0
	if req.IDs == nil {
		for _, row := range rows {
			wanted = append(wanted, row.ID)
		}
	} else {
		seen := make(map[int64]struct{}, len(*req.IDs))
		for _, id := range *req.IDs {
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			if _, ok := binIDs[id]; ok {
				wanted = append(wanted, id)
			} else {
				missing++
			}
		}
	}

	accounts := make([]*auth.Account, 0, len(wanted))
	for _, id := range wanted {
		buildCtx, buildCancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		acc, buildErr := h.store.BuildTransientAccountByID(buildCtx, id)
		buildCancel()
		if buildErr != nil || acc == nil {
			missing++
			continue
		}
		accounts = append(accounts, acc)
	}

	restoreOnSuccess := req.RestoreOnSuccess
	testFn := func(ctx context.Context, acc *auth.Account) (string, string) {
		status, msg := h.runRecycleBinSingleTest(ctx, acc)
		h.persistRecycleBinTestResult(acc.DBID, status)
		if status == "success" && restoreOnSuccess {
			restoreCtx, restoreCancel := context.WithTimeout(context.Background(), 5*time.Second)
			restoreErr := h.restoreAccountByID(restoreCtx, acc.DBID)
			restoreCancel()
			if restoreErr != nil {
				msg = "测试通过，但自动恢复失败: " + restoreErr.Error()
			} else {
				msg = "测试通过，已自动恢复"
			}
		}
		return status, msg
	}
	h.serveBatchTest(c, accounts, missing, testFn)
}

// serveBatchTest 统一处理批量测试的流式/非流式响应；testFn 决定单账号测试行为。
func (h *Handler) serveBatchTest(c *gin.Context, accounts []*auth.Account, missingCount int, testFn func(context.Context, *auth.Account) (string, string)) {
	if strings.EqualFold(c.Query("stream"), "true") {
		h.streamBatchTest(c, accounts, missingCount, testFn)
		return
	}

	if len(accounts) == 0 && missingCount == 0 {
		c.JSON(http.StatusOK, gin.H{"total": 0, "success": 0, "failed": 0, "banned": 0, "rate_limited": 0})
		return
	}

	counts := h.runBatchTest(c.Request.Context(), accounts, missingCount, testFn, nil)
	c.JSON(http.StatusOK, gin.H{
		"total":        counts.Total,
		"success":      counts.Success,
		"failed":       counts.Failed,
		"banned":       counts.Banned,
		"rate_limited": counts.RateLimited,
	})
}

func (h *Handler) streamBatchTest(c *gin.Context, accounts []*auth.Account, missingCount int, testFn func(context.Context, *auth.Account) (string, string)) {
	total := len(accounts) + missingCount
	setupSSE(c)
	sendSSEJSON(c, batchOperationEvent{Type: "start", Action: "batch_test", Total: total})
	if total == 0 {
		sendSSEJSON(c, batchOperationEvent{Type: "complete", Action: "batch_test"})
		return
	}

	events := make(chan batchOperationEvent, len(accounts)+2)
	ctx := c.Request.Context()
	go func() {
		counts := h.runBatchTest(ctx, accounts, missingCount, testFn, func(event batchOperationEvent) {
			select {
			case events <- event:
			case <-ctx.Done():
			}
		})
		select {
		case events <- batchOperationEvent{
			Type:        "complete",
			Action:      "batch_test",
			Current:     counts.Total,
			Total:       counts.Total,
			Success:     counts.Success,
			Failed:      counts.Failed,
			Banned:      counts.Banned,
			RateLimited: counts.RateLimited,
		}:
		case <-ctx.Done():
		}
		close(events)
	}()

	for event := range events {
		sendSSEJSON(c, event)
	}
}

func (h *Handler) runBatchTest(ctx context.Context, accounts []*auth.Account, missingCount int, testFn func(context.Context, *auth.Account) (string, string), onProgress func(batchOperationEvent)) batchTestCounts {
	total := len(accounts) + missingCount
	concurrency := 0
	if h != nil && h.store != nil {
		concurrency = h.store.GetTestConcurrency()
	}
	if concurrency <= 0 {
		concurrency = 1
	}

	var (
		successCount   int64
		failedCount    = int64(missingCount)
		bannedCount    int64
		rateLimitCount int64
		completedCount = int64(missingCount)
		wg             sync.WaitGroup
		sem            = make(chan struct{}, concurrency)
	)

	if missingCount > 0 && onProgress != nil {
		onProgress(batchOperationEvent{
			Type:    "progress",
			Action:  "batch_test",
			Current: missingCount,
			Total:   total,
			Failed:  failedCount,
			Error:   fmt.Sprintf("%d 个账号不在运行时池中", missingCount),
		})
	}

	for _, account := range accounts {
		wg.Add(1)
		go func(acc *auth.Account) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				atomic.AddInt64(&failedCount, 1)
				h.emitBatchTestProgress(onProgress, acc.DBID, total, &completedCount, &successCount, &failedCount, &bannedCount, &rateLimitCount, "failed", "测试已取消")
				return
			}
			defer func() { <-sem }()

			status, message := testFn(ctx, acc)
			switch status {
			case "success":
				atomic.AddInt64(&successCount, 1)
			case "banned":
				atomic.AddInt64(&bannedCount, 1)
			case "rate_limited":
				atomic.AddInt64(&rateLimitCount, 1)
			default:
				atomic.AddInt64(&failedCount, 1)
			}
			h.emitBatchTestProgress(onProgress, acc.DBID, total, &completedCount, &successCount, &failedCount, &bannedCount, &rateLimitCount, status, message)
		}(account)
	}

	wg.Wait()
	return batchTestCounts{
		Total:       total,
		Success:     atomic.LoadInt64(&successCount),
		Failed:      atomic.LoadInt64(&failedCount),
		Banned:      atomic.LoadInt64(&bannedCount),
		RateLimited: atomic.LoadInt64(&rateLimitCount),
	}
}

func (h *Handler) emitBatchTestProgress(
	onProgress func(batchOperationEvent),
	accountID int64,
	total int,
	completedCount *int64,
	successCount *int64,
	failedCount *int64,
	bannedCount *int64,
	rateLimitCount *int64,
	status string,
	message string,
) {
	if onProgress == nil {
		return
	}
	accountName, accountEmail := h.accountOperationIdentity(accountID)
	current := int(atomic.AddInt64(completedCount, 1))
	event := batchOperationEvent{
		Type:         "progress",
		Action:       "batch_test",
		Status:       status,
		HTTPStatus:   batchOperationHTTPStatus(status, message),
		Current:      current,
		Total:        total,
		Success:      atomic.LoadInt64(successCount),
		Failed:       atomic.LoadInt64(failedCount),
		Banned:       atomic.LoadInt64(bannedCount),
		RateLimited:  atomic.LoadInt64(rateLimitCount),
		AccountID:    accountID,
		AccountName:  accountName,
		AccountEmail: accountEmail,
		Message:      message,
	}
	if status == "failed" {
		event.Error = message
	}
	onProgress(event)
}

func (h *Handler) runSingleBatchTest(ctx context.Context, acc *auth.Account) (string, string) {
	testCtx, cancel := context.WithTimeout(ctx, batchTestAccountTimeout)
	defer cancel()
	if acc == nil {
		return "failed", "账号不存在"
	}

	if !acc.IsCodexAgentIdentity() && acc.GetAccessToken() == "" {
		acc.Mu().RLock()
		hasRefreshToken := acc.RefreshToken != ""
		acc.Mu().RUnlock()
		if !hasRefreshToken {
			h.store.MarkError(acc, "批量测试失败: 账号缺少 access_token 和 refresh_token")
		}
		return "failed", "账号缺少 access_token 和 refresh_token"
	}
	if err := h.ensureKiroBearer(testCtx, acc); err != nil {
		return "failed", "Kiro 账号令牌刷新失败: " + err.Error()
	}

	if status, msg, done := h.batchTestSkipDeactivatedWorkspace(acc); done {
		return status, msg
	}

	if status, msg, done := h.batchTestWhamPreflight(testCtx, acc); done {
		return status, msg
	}

	testModel, modelErr := h.connectionTestModelForAccount(testCtx, acc, "")
	if modelErr != nil {
		if msg, ok := batchTestContextFailure(testCtx, modelErr); ok {
			return "failed", msg
		}
		h.store.MarkError(acc, "批量测试失败: "+modelErr.Error())
		return "failed", modelErr.Error()
	}
	payload := h.buildAccountConnectionTestPayload(testCtx, acc, testModel)
	start := time.Now()

	resp, err := proxy.ExecuteRequest(testCtx, acc, payload, "", h.store.ResolveProxyForAccount(acc), "", nil, nil)
	if err != nil {
		if msg, ok := batchTestContextFailure(testCtx, err); ok {
			if errors.Is(testCtx.Err(), context.DeadlineExceeded) {
				h.store.ReportRequestFailure(acc, "timeout", batchTestAccountTimeout)
			}
			return "failed", msg
		}
		h.store.MarkError(acc, "批量测试请求失败: "+err.Error())
		return "failed", err.Error()
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		usageState := proxy.SyncCodexUsageState(h.store, acc, resp)
		applyUsageLimitedTestState(h.store, acc, usageState)
		if msg, limited := formatUsageLimitedTestError(usageState); limited {
			return "rate_limited", msg
		}
		status, msg := h.readBatchTestStreamResult(testCtx, acc, resp, testModel)
		if status != "success" {
			return status, msg
		}
		// 测试成功即重置失败/冷却状态，用量限制由调度器自行判断
		h.store.RecordManualTestSuccess(acc, time.Since(start))
		return "success", msg
	case http.StatusUnauthorized:
		body, readErr := readBatchTestErrorBody(testCtx, resp.Body)
		if readErr != nil {
			return h.handleBatchTestReadError(testCtx, acc, readErr)
		}
		proxy.SyncCodexUsageState(h.store, acc, resp)
		h.store.MarkCooldownWithError(acc, 24*time.Hour, "unauthorized", fmt.Sprintf("上游返回 %d: %s", resp.StatusCode, truncate(string(body), 300)))
		return "banned", "上游返回 401: 账号授权失败"
	case http.StatusTooManyRequests:
		body, readErr := readBatchTestErrorBody(testCtx, resp.Body)
		if readErr != nil {
			return h.handleBatchTestReadError(testCtx, acc, readErr)
		}
		// Grok 走 relay 但有 free-usage-exhausted 语义，须交给 Apply429Cooldown 识别耗尽
		// （→ 24h usage_limited + 落权威用量快照），不能并入 relay 的 1 分钟 rate_limited。
		if acc.IsClaudeOAuth() {
			if proxy.HandleClaudeModelBillingRejection(h.store, acc, testModel, resp.StatusCode, body) {
				return "rate_limited", fmt.Sprintf("上游模型 %s 需要 usage credits，当前账号套餐不可用", testModel)
			}
			proxy.SyncClaudeUsageState(h.store, acc, resp)
		} else if acc.IsAntigravityAPI() {
			proxy.ApplyAntigravityCooldown(h.store, acc, resp.StatusCode, body, resp, testModel)
		} else if acc.IsKiro() {
			proxy.ApplyKiroCooldown(h.store, acc, resp.StatusCode, body)
		} else if acc.IsOpenCode() {
			proxy.ApplyOpenCodeCooldown(h.store, acc, resp.StatusCode, body, resp)
		} else if acc.IsRelayStyle() && !acc.IsGrokAPI() {
			h.store.MarkCooldown(acc, time.Minute, "rate_limited")
		} else {
			if !acc.IsRelayStyle() {
				proxy.SyncCodexUsageState(h.store, acc, resp)
			}
			proxy.Apply429Cooldown(h.store, acc, body, resp, testModel)
		}
		return "rate_limited", "上游返回 429: 账号触发限流"
	default:
		body, readErr := readBatchTestErrorBody(testCtx, resp.Body)
		if readErr != nil {
			return h.handleBatchTestReadError(testCtx, acc, readErr)
		}
		msg := fmt.Sprintf("上游返回 %d: %s", resp.StatusCode, truncate(string(body), 300))
		if resp.StatusCode == http.StatusForbidden && proxy.IsAgentRuntimeDeletedError(body) {
			h.store.MarkCooldownWithErrorExactDuration(acc, 24*time.Hour, "unauthorized", msg)
			return "banned", msg
		}
		if shouldMarkBatchTestAccountError(resp.StatusCode, body) {
			if proxy.IsDeactivatedWorkspaceError(body) {
				h.store.MarkDeactivatedWorkspace(acc, "批量测试"+msg)
			} else {
				h.store.MarkError(acc, "批量测试"+msg)
			}
		}
		return "failed", msg
	}
}

// runRecycleBinSingleTest 测试单个回收站账号的连通性。账号是临时对象，
// 全程不调用任何会回写账号/调度状态的方法（MarkError/MarkCooldown/
// RecordManualTestSuccess 等），测试结果仅用于展示。
func (h *Handler) runRecycleBinSingleTest(ctx context.Context, acc *auth.Account) (string, string) {
	testCtx, cancel := context.WithTimeout(ctx, batchTestAccountTimeout)
	defer cancel()
	if acc == nil {
		return "failed", "账号不存在"
	}

	if !acc.IsCodexAgentIdentity() && acc.GetAccessToken() == "" {
		return "failed", "账号缺少可用的 Access Token"
	}

	testModel, modelErr := h.connectionTestModelForAccount(testCtx, acc, "")
	if modelErr != nil {
		if msg, ok := batchTestContextFailure(testCtx, modelErr); ok {
			return "failed", msg
		}
		return "failed", modelErr.Error()
	}
	payload := h.buildAccountConnectionTestPayload(testCtx, acc, testModel)

	resp, err := proxy.ExecuteRequest(testCtx, acc, payload, "", h.store.ResolveProxyForAccount(acc), "", nil, nil)
	if err != nil {
		if msg, ok := batchTestContextFailure(testCtx, err); ok {
			return "failed", msg
		}
		return "failed", err.Error()
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		// store 传 nil：只解析用量头用于结果展示，不持久化、不改限流状态。
		usageState := proxy.SyncCodexUsageState(nil, acc, resp)
		if msg, limited := formatUsageLimitedTestError(usageState); limited {
			return "rate_limited", msg
		}
		return readRecycleBinTestStream(testCtx, resp)
	case http.StatusUnauthorized:
		body, _ := readBatchTestErrorBody(testCtx, resp.Body)
		return "banned", fmt.Sprintf("上游返回 401: %s", truncate(string(body), 300))
	case http.StatusTooManyRequests:
		body, _ := readBatchTestErrorBody(testCtx, resp.Body)
		return "rate_limited", fmt.Sprintf("上游返回 429: %s", truncate(string(body), 300))
	default:
		body, readErr := readBatchTestErrorBody(testCtx, resp.Body)
		if readErr != nil {
			if msg, ok := batchTestContextFailure(testCtx, readErr); ok {
				return "failed", msg
			}
			return "failed", readErr.Error()
		}
		return "failed", fmt.Sprintf("上游返回 %d: %s", resp.StatusCode, truncate(string(body), 300))
	}
}

// readRecycleBinTestStream 读取测试 SSE 流并判定结果；与
// readBatchTestStreamResult 等价，但不回写任何账号状态。
func readRecycleBinTestStream(ctx context.Context, resp *http.Response) (string, string) {
	hasContent := false
	gotTerminal := false
	resultStatus := ""
	resultMessage := ""
	var lastUpstreamEvent []byte

	readErr := proxy.ReadSSEStream(resp.Body, func(data []byte) bool {
		lastUpstreamEvent = append(lastUpstreamEvent[:0], data...)
		switch gjson.GetBytes(data, "type").String() {
		case "response.output_text.delta":
			if gjson.GetBytes(data, "delta").String() != "" {
				hasContent = true
			}
		case "response.output_text.done":
			if !hasContent && gjson.GetBytes(data, "text").String() != "" {
				hasContent = true
			}
		case "response.content_part.done":
			if !hasContent && gjson.GetBytes(data, "part.text").String() != "" {
				hasContent = true
			}
		case "response.output_item.done":
			if !hasContent && extractOutputItemText(gjson.GetBytes(data, "item")) != "" {
				hasContent = true
			}
		case "response.completed":
			gotTerminal = true
			if status := gjson.GetBytes(data, "response.status").String(); status == "failed" || status == "incomplete" {
				resultStatus = "failed"
				if proxy.IsUsageLimitReachedError(data) {
					resultStatus = "rate_limited"
				}
				resultMessage = formatUpstreamTestError(data, "上游返回 "+status)
				return false
			}
			if !hasContent && extractCompletedOutputText(data) != "" {
				hasContent = true
			}
			if !hasContent {
				resultStatus = "failed"
				resultMessage = formatNoOutputUpstreamError(data)
				return false
			}
			resultStatus = "success"
			resultMessage = "测试通过"
			return false
		case "response.failed":
			gotTerminal = true
			resultStatus = "failed"
			if proxy.IsUsageLimitReachedError(data) {
				resultStatus = "rate_limited"
			}
			resultMessage = formatUpstreamTestError(data, "上游返回 response.failed")
			return false
		case "error":
			gotTerminal = true
			resultStatus = "failed"
			resultMessage = formatUpstreamTestError(data, "上游返回 error 事件")
			return false
		}
		return true
	})

	if readErr != nil {
		if msg, ok := batchTestContextFailure(ctx, readErr); ok {
			return "failed", msg
		}
		return "failed", readErr.Error()
	}
	if resultStatus != "" {
		return resultStatus, resultMessage
	}
	if !gotTerminal {
		return "failed", formatMissingTerminalUpstreamError(lastUpstreamEvent)
	}
	return "failed", "上游测试未返回明确结果"
}

func (h *Handler) batchTestSkipDeactivatedWorkspace(acc *auth.Account) (string, string, bool) {
	if h == nil || h.store == nil || acc == nil {
		return "", "", false
	}
	msg, ok := h.store.LinkedDeactivatedWorkspaceResult(acc)
	if !ok {
		return "", "", false
	}
	if acc.RuntimeStatus() != "error" {
		h.store.MarkError(acc, msg)
	}
	return "failed", msg, true
}

func (h *Handler) batchTestWhamPreflight(ctx context.Context, acc *auth.Account) (string, string, bool) {
	if h == nil || h.store == nil || acc == nil || acc.GetAccessToken() == "" {
		return "", "", false
	}

	whamCtx, cancel := context.WithTimeout(ctx, batchTestWhamTimeout)
	defer cancel()

	usage, resp, err := proxy.QueryWhamUsage(whamCtx, acc, h.store.ResolveProxyForAccount(acc))
	if resp != nil && resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			msg := fmt.Sprintf("WHAM 用量探针返回 %d: %s", resp.StatusCode, truncate(string(body), 300))
			h.store.MarkCooldownWithError(acc, 24*time.Hour, "unauthorized", msg)
			return "banned", msg, true
		default:
			if shouldMarkUsageProbeAccountError(resp.StatusCode, body) {
				msg := fmt.Sprintf("WHAM 用量探针返回 %d: %s", resp.StatusCode, truncate(string(body), 300))
				if proxy.IsDeactivatedWorkspaceError(body) {
					h.store.MarkDeactivatedWorkspace(acc, msg)
				} else {
					h.store.MarkError(acc, msg)
				}
				return "failed", msg, true
			}
		}
	}
	if err != nil || usage == nil {
		return "", "", false
	}

	usageState := proxy.ApplyWhamUsage(h.store, acc, usage)
	// wham 不含订阅到期字段，按需从网页端 /subscriptions 补权威到期时间。(issue #360)
	proxy.MaybeSyncSubscriptionExpiry(ctx, h.store, acc, h.store.ResolveProxyForAccount(acc))
	applyUsageLimitedTestState(h.store, acc, usageState)
	if msg, limited := formatUsageLimitedTestError(usageState); limited {
		return "rate_limited", msg, true
	}
	return "", "", false
}

func (h *Handler) readBatchTestStreamResult(ctx context.Context, acc *auth.Account, resp *http.Response, model string) (string, string) {
	hasContent := false
	gotTerminal := false
	resultStatus := ""
	resultMessage := ""
	var lastUpstreamEvent []byte

	readErr := proxy.ReadSSEStream(resp.Body, func(data []byte) bool {
		lastUpstreamEvent = append(lastUpstreamEvent[:0], data...)
		eventType := gjson.GetBytes(data, "type").String()

		switch eventType {
		case "response.output_text.delta":
			if gjson.GetBytes(data, "delta").String() != "" {
				hasContent = true
			}
		case "response.output_text.done":
			if !hasContent && gjson.GetBytes(data, "text").String() != "" {
				hasContent = true
			}
		case "response.content_part.done":
			if !hasContent && gjson.GetBytes(data, "part.text").String() != "" {
				hasContent = true
			}
		case "response.output_item.done":
			if !hasContent && extractOutputItemText(gjson.GetBytes(data, "item")) != "" {
				hasContent = true
			}
		case "response.completed":
			gotTerminal = true
			if status := gjson.GetBytes(data, "response.status").String(); status == "failed" || status == "incomplete" {
				resultStatus, resultMessage = h.batchTestTerminalFailure(acc, resp, model, data, "上游返回 "+status)
				return false
			}
			if !hasContent && extractCompletedOutputText(data) != "" {
				hasContent = true
			}
			if !hasContent {
				resultStatus = "failed"
				resultMessage = formatNoOutputUpstreamError(data)
				h.markBatchTestStreamFailure(acc, resultMessage)
				return false
			}
			resultStatus = "success"
			resultMessage = "测试通过"
			return false
		case "response.failed":
			gotTerminal = true
			resultStatus, resultMessage = h.batchTestTerminalFailure(acc, resp, model, data, "上游返回 response.failed")
			return false
		case "error":
			gotTerminal = true
			resultStatus, resultMessage = h.batchTestTerminalFailure(acc, resp, model, data, "上游返回 error 事件")
			return false
		}
		return true
	})

	if readErr != nil {
		return h.handleBatchTestReadError(ctx, acc, readErr)
	}
	if resultStatus != "" {
		return resultStatus, resultMessage
	}
	if !gotTerminal {
		msg := formatMissingTerminalUpstreamError(lastUpstreamEvent)
		h.markBatchTestStreamFailure(acc, msg)
		return "failed", msg
	}
	msg := "上游测试未返回明确结果"
	h.markBatchTestStreamFailure(acc, msg)
	return "failed", msg
}

func (h *Handler) batchTestTerminalFailure(acc *auth.Account, resp *http.Response, model string, payload []byte, fallback string) (string, string) {
	message := formatUpstreamTestError(payload, fallback)
	if h.applyResponsesUsageLimitFailure(acc, resp, model, payload) {
		return "rate_limited", message
	}
	h.markBatchTestStreamFailure(acc, message)
	return "failed", message
}

func (h *Handler) markBatchTestStreamFailure(acc *auth.Account, message string) {
	if h == nil || h.store == nil || acc == nil {
		return
	}
	switch acc.RuntimeStatus() {
	case "active", "ready", "refreshing", "error":
		h.store.MarkError(acc, "批量测试失败: "+message)
	}
}

func readBatchTestErrorBody(ctx context.Context, body io.Reader) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(body, 64<<10))
}

func (h *Handler) handleBatchTestReadError(ctx context.Context, acc *auth.Account, err error) (string, string) {
	if msg, ok := batchTestContextFailure(ctx, err); ok {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			h.store.ReportRequestFailure(acc, "timeout", batchTestAccountTimeout)
		}
		return "failed", msg
	}
	h.store.MarkError(acc, "批量测试读取响应失败: "+err.Error())
	return "failed", err.Error()
}

func batchTestContextFailure(ctx context.Context, err error) (string, bool) {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("测试超时: %s 内未完成", batchTestAccountTimeout), true
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return "测试已取消", true
	}
	return "", false
}

func shouldMarkBatchTestAccountError(statusCode int, body []byte) bool {
	msg := strings.ToLower(string(body))
	if statusCode == http.StatusPaymentRequired {
		return true
	}
	if statusCode == http.StatusForbidden {
		return true
	}
	if statusCode == http.StatusBadRequest {
		for _, needle := range []string{
			"invalid_grant",
			"invalid_client",
			"unauthorized_client",
			"access_denied",
			"account_deactivated",
			"unsupported_country_region_territory",
		} {
			if strings.Contains(msg, needle) {
				return true
			}
		}
	}
	return false
}
