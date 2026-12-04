package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/codex2api/database"
	"github.com/codex2api/security"
	"github.com/gin-gonic/gin"
)

type batchCodexModelsRequest struct {
	batchAccountIDsRequest
	Action string    `json:"action"`
	Models *[]string `json:"models"`
}

func (req *batchCodexModelsRequest) validate() error {
	if (req.IDs == nil) == (req.Selector == nil) {
		return errors.New("provide either ids or selector, not both")
	}
	if req.Selector != nil && !strings.EqualFold(strings.TrimSpace(req.Selector.Channel), database.UpstreamChannelCodex) {
		return errors.New("selector.channel must be codex")
	}
	if req.IDs != nil {
		if len(*req.IDs) == 0 {
			return errors.New("ids must not be empty")
		}
		for _, id := range *req.IDs {
			if id <= 0 {
				return errors.New("account IDs must be positive integers")
			}
		}
	}
	switch req.Action {
	case "set":
		if req.Models == nil {
			return errors.New("provide models to set the list, or pass [] explicitly to clear it")
		}
		models, err := normalizeCodexModelList(*req.Models)
		if err != nil {
			return err
		}
		if len(models) == 0 && len(*req.Models) != 0 {
			return errors.New("pass models: [] explicitly to clear the list")
		}
		req.Models = &models
	case "sync":
		if req.Models != nil {
			return errors.New("omit models when syncing from upstream")
		}
	default:
		return errors.New("action must be set or sync")
	}
	return nil
}

// BatchCodexModels snapshots the list selection once. Retrying with failed IDs
// touches only those accounts, including when the original selection spanned pages.
func (h *Handler) BatchCodexModels(c *gin.Context) {
	var req batchCodexModelsRequest
	decoder := json.NewDecoder(c.Request.Body)
	// A misspelled selector field must not broaden an operation to the whole pool.
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		writeError(c, http.StatusBadRequest, "invalid request body or unsupported field")
		return
	}
	if err := req.validate(); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if h.db == nil || h.store == nil {
		writeError(c, http.StatusServiceUnavailable, "account storage is unavailable")
		return
	}
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	var ids []int64
	if req.Selector != nil {
		selectorCtx, stop := context.WithTimeout(ctx, 15*time.Second)
		selected, err := h.resolveAccountOperationSelector(selectorCtx, req.Selector)
		stop()
		if err != nil {
			writeError(c, http.StatusBadRequest, security.SanitizeLog(err.Error()))
			return
		}
		ids = selected
	} else {
		ids = uniqueAccountIDs(*req.IDs)
	}

	state := batchOperationEvent{Type: "start", Action: "batch_codex_models", Total: len(ids)}
	stream := c.Query("stream") == "true"
	if stream {
		setupSSE(c)
		if !sendSSEJSON(c, state) {
			return
		}
	}
	var results []batchOperationEvent
	if !stream {
		results = make([]batchOperationEvent, 0, len(ids))
	}
	for event := range h.runBatchCodexModels(ctx, req, ids) {
		state.Current++
		if event.Status == "success" {
			state.Success++
		} else {
			state.Failed++
		}
		event.Type, event.Action = "progress", state.Action
		event.Current, event.Total = state.Current, state.Total
		event.Success, event.Failed = state.Success, state.Failed
		if stream {
			if ctx.Err() == nil && !sendSSEJSON(c, event) {
				cancel()
			}
		} else {
			results = append(results, event)
		}
	}
	// A disconnected writer may have committed updates before the context was canceled.
	if len(ids) > 0 {
		h.invalidateAccountSnapshotCaches()
	}
	if ctx.Err() != nil {
		return
	}
	state.Type = "complete"
	if stream {
		sendSSEJSON(c, state)
	} else {
		c.JSON(http.StatusOK, struct {
			batchOperationEvent
			Results []batchOperationEvent `json:"results"`
		}{state, results})
	}
}

func (h *Handler) runBatchCodexModels(ctx context.Context, req batchCodexModelsRequest, ids []int64) <-chan batchOperationEvent {
	concurrency := min(len(ids), 4, max(1, h.store.GetUsageProbeConcurrency()))
	results := make(chan batchOperationEvent, concurrency)
	jobs := make(chan int64)
	var workers sync.WaitGroup
	for range concurrency {
		workers.Go(func() {
			for id := range jobs {
				if ctx.Err() != nil {
					return
				}
				event := h.applyBatchCodexModels(ctx, req, id)
				select {
				case results <- event:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() {
	dispatch:
		for _, id := range ids {
			select {
			case jobs <- id:
			case <-ctx.Done():
				break dispatch
			}
		}
		close(jobs)
		workers.Wait()
		close(results)
	}()
	return results
}

func (h *Handler) applyBatchCodexModels(ctx context.Context, req batchCodexModelsRequest, id int64) batchOperationEvent {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	event := batchOperationEvent{AccountID: id, Status: "failed"}
	fail := func(status int, message string) batchOperationEvent {
		event.HTTPStatus, event.Message, event.Error = status, message, message
		return event
	}
	row, err := h.db.GetAccountByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(http.StatusNotFound, "account not found or already deleted")
	}
	if err != nil {
		return fail(http.StatusInternalServerError, "failed to read the account")
	}
	event.AccountName, event.AccountEmail = row.Name, row.GetCredential("email")
	if !row.IsNativeCodexModelRow() {
		return fail(http.StatusBadRequest, "only native Codex accounts are supported")
	}
	if req.Action == "set" {
		if err := h.saveManualCodexModelsByID(ctx, id, *req.Models); err != nil {
			return fail(http.StatusInternalServerError, "failed to save the model list: "+security.SanitizeLog(err.Error()))
		}
		event.Message = fmt.Sprintf("set %d supported models", len(*req.Models))
		if len(*req.Models) == 0 {
			event.Message = "cleared the account list; the plan rule applies again"
		}
	} else {
		account := h.store.FindByID(id)
		if isAgentIdentityCredentialRow(row) {
			return fail(http.StatusBadRequest, "signed (Agent Identity) accounts cannot sync a model list from upstream")
		}
		if account == nil || !isCodexOAuthAccount(account) || account.GetAccessToken() == "" {
			return fail(http.StatusConflict, "the account has no usable access token; refresh it and retry")
		}
		models, err := h.syncAndSaveCodexModels(ctx, account)
		if err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, database.ErrCodexModelsChanged) {
				status = http.StatusConflict
			} else if errors.Is(err, context.DeadlineExceeded) {
				status = http.StatusGatewayTimeout
			}
			return fail(status, "failed to sync the model list: "+security.SanitizeLog(err.Error()))
		}
		event.Message = fmt.Sprintf("synced and saved %d models from upstream", len(models))
	}
	event.Status, event.HTTPStatus = "success", http.StatusOK
	return event
}
