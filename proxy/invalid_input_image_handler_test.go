package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/codex2api/auth"
	"github.com/codex2api/config"
	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

// The Codex upstream is an httptest server reached through the Resin forwarder (see codex_restored_test.go).
// Tests that swap Resin or the runtime settings must not call t.Parallel().
func TestInvalidInputImageResponsesReturnsWithoutReplay(t *testing.T) {
	for _, stream := range []bool{false, true} {
		for _, upstreamStream := range []bool{false, true} {
			t.Run(fmt.Sprintf("stream=%t/upstreamStream=%t", stream, upstreamStream), func(t *testing.T) {
				gin.SetMode(gin.TestMode)
				previous := CurrentRuntimeSettings()
				t.Cleanup(func() { ApplyRuntimeSettings(previous) })
				settings := previous
				settings.ContinuousRetryPolicy = database.ContinuousRetryPolicy{Enabled: true, CatchAll: true}
				ApplyRuntimeSettings(settings)
				var calls atomic.Int32
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					if upstreamStream {
						w.Header().Set("Content-Type", "text/event-stream")
						_, _ = io.WriteString(w, "event: response.failed\ndata: "+`{"type":"response.failed","response":{"status":"failed","error":`+invalidInputImageTestProblem+`}}`+"\n\n")
					} else {
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusBadRequest)
						_, _ = io.WriteString(w, `{"error":`+invalidInputImageTestProblem+`}`)
					}
				}))
				t.Cleanup(upstream.Close)
				codexRestoredUseResin(t, upstream.URL)
				store := auth.NewStore(nil, nil, &database.SystemSettings{MaxConcurrency: 2, MaxRetries: 2, TestConcurrency: 1, TestModel: "gpt-5.5"})
				t.Cleanup(store.Stop)
				store.AddAccount(&auth.Account{DBID: 1, AccessToken: "at-1", PlanType: "pro", AccountID: "acct-1"})
				store.AddAccount(&auth.Account{DBID: 2, AccessToken: "at-2", PlanType: "pro", AccountID: "acct-2"})
				handler := NewHandler(store, nil, &config.Config{AllowAnonymousV1: true}, nil)
				recorder := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(recorder)
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewBufferString(fmt.Sprintf(`{"model":"gpt-5.5","input":"synthetic image rejection","stream":%t}`, stream))).WithContext(ctx)
				c.Request.Header.Set("Content-Type", "application/json")
				handler.Responses(c)
				if calls.Load() != 1 {
					t.Fatalf("upstream calls = %d, want 1", calls.Load())
				}
				body := recorder.Body.String()
				if !strings.Contains(body, "invalid_value") || !strings.Contains(body, "does not represent a valid image") || strings.Contains(body, "response.completed") {
					t.Fatalf("terminal image error lost or masked: status=%d body=%s", recorder.Code, body)
				}
				if !upstreamStream && recorder.Code != http.StatusBadRequest {
					t.Fatalf("upstream HTTP 400 became %d", recorder.Code)
				}
				if ctx.Err() != nil {
					t.Fatal("terminal response waited for timeout")
				}
			})
		}
	}
}
