package proxy

import (
	"context"
	"errors"
	"net/http"

	"github.com/codex2api/api"
	"github.com/codex2api/auth"
	"github.com/gin-gonic/gin"
)

const schedulerQueueFullMessage = "Scheduler wait queue is full. Retry after 1 second."
const schedulerSelectionTimeoutMessage = "Account selection timed out. Retry after 1 second."

func schedulerQueueFullAPIError() *api.APIError {
	return api.NewAPIError(api.ErrCodeServiceUnavailable, schedulerQueueFullMessage, api.ErrorTypeServer)
}

func schedulerSelectionAPIError(err error) *api.APIError {
	switch {
	case errors.Is(err, auth.ErrSchedulerQueueFull):
		return schedulerQueueFullAPIError()
	case errors.Is(err, context.DeadlineExceeded):
		return api.NewAPIError(api.ErrCodeServiceUnavailable, schedulerSelectionTimeoutMessage, api.ErrorTypeServer)
	default:
		return nil
	}
}

// continuousRetryProtocolOf 从请求路径推断对外协议，只服务于没有显式 protocol 参数的
// 出口（native countTokens 与独立的配额 429 出口）。它只判定响应信封，不参与任何
// 配额结论的求值。
func continuousRetryProtocolOf(c *gin.Context) continuousRetryHTTPProtocol {
	if c == nil || c.Request == nil || c.Request.URL == nil {
		return continuousRetryProtocolResponses
	}
	path := c.Request.URL.Path
	switch {
	case strings.HasPrefix(path, "/v1beta/"), strings.HasPrefix(path, "/v1alpha/"):
		return continuousRetryProtocolGemini
	case strings.HasSuffix(path, "/messages"), strings.HasSuffix(path, "/count_tokens"):
		return continuousRetryProtocolAnthropic
	case strings.HasSuffix(path, "/chat/completions"):
		return continuousRetryProtocolChat
	default:
		return continuousRetryProtocolResponses
	}
}

// writeSchedulerQuotaExhaustedError 输出 429 + Retry-After + reason。
// reason 取 "quota_gate"（整池耗尽）或 "quota_gate_bound"（续链保留绑定），
// 与容量类 503、上游真实 429（reason=upstream_429）在日志与响应中可区分。
func writeSchedulerQuotaExhaustedError(c *gin.Context, retryAfterSeconds int, reason string) {
	writeSchedulerQuotaExhaustedErrorForProtocol(c, retryAfterSeconds, reason, continuousRetryProtocolOf(c))
}

// writeSchedulerQuotaExhaustedErrorForProtocol 按指定协议信封格式输出 429 配额阻断错误。
func writeSchedulerQuotaExhaustedErrorForProtocol(c *gin.Context, retryAfterSeconds int, reason string, protocol continuousRetryHTTPProtocol) {
	if c == nil {
		return
	}
	if reason == "" {
		reason = quotaGateReasonPool
	}
	if retryAfterSeconds < quotaGateMinRetryAfterSeconds {
		retryAfterSeconds = quotaGateDefaultRetryAfterSeconds
	}
	if retryAfterSeconds > quotaGateMaxRetryAfterSeconds {
		retryAfterSeconds = quotaGateMaxRetryAfterSeconds
	}
	if !c.Writer.Written() {
		c.Header("Retry-After", strconv.Itoa(retryAfterSeconds))
	}
	message := schedulerQuotaExhaustedMessage(reason)
	switch protocol {
	case continuousRetryProtocolAnthropic:
		sendAnthropicError(c, http.StatusTooManyRequests, "rate_limit_error", message)
	case continuousRetryProtocolChat:
		c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{
			"code":    http.StatusTooManyRequests,
			"type":    quotaGateReasonPool,
			"reason":  reason,
			"message": clientMessage(c, message),
		}})
	case continuousRetryProtocolGemini:
		writeGeminiNativeError(c, http.StatusTooManyRequests, message)
	default:
		c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{
			"code":    http.StatusTooManyRequests,
			"type":    quotaGateReasonPool,
			"reason":  reason,
			"message": clientMessage(c, message),
		}})
	}
}

// Queue overload and selection timeout are local retryable capacity errors.
// Neither should start another quota scan or overwrite committed SSE.
func writeSchedulerQueueError(c *gin.Context, err error, protocol continuousRetryHTTPProtocol) bool {
	apiErr := schedulerSelectionAPIError(err)
	if apiErr == nil {
		return false
	}
	if !claimContinuousRetryTerminal(c, protocol) || c.Request.Context().Err() != nil {
		return true
	}
	if !c.Writer.Written() {
		c.Header("Retry-After", "1")
	}
	message := apiErr.Message
	switch protocol {
	case continuousRetryProtocolChat:
		if !writeCommittedChatRetryError(c, message) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": clientAPIError(c, apiErr)})
		}
	default:
		if !writeCommittedResponsesRetryError(c, message) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": clientAPIError(c, apiErr)})
		}
	}
	return true
}
