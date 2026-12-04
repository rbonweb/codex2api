package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/codex2api/auth"
	"github.com/codex2api/database"
	"github.com/codex2api/proxy"
	"github.com/codex2api/security"
)

func normalizeCodexModelList(values []string) ([]string, error) {
	models := auth.NormalizeAccountModels(values)
	if len(models) > 200 {
		return nil, errors.New("the model count must not exceed 200")
	}
	for _, model := range models {
		if err := security.ValidateModelName(model); err != nil {
			return nil, fmt.Errorf("invalid model name: %s", model)
		}
	}
	return models, nil
}

// Verify the entire list before using omissions to remove previously usable models.
func codexManifestAllowlist(body []byte) ([]string, error) {
	var manifest struct {
		Models []struct {
			Slug string `json:"slug"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &manifest); err != nil || len(manifest.Models) == 0 {
		return nil, errors.New("the upstream model list is empty or malformed")
	}
	models := make([]string, 0, len(manifest.Models))
	for _, item := range manifest.Models {
		if strings.TrimSpace(item.Slug) == "" {
			return nil, errors.New("the upstream model list is missing a model ID")
		}
		models = append(models, item.Slug)
	}
	return normalizeCodexModelList(models)
}

func (h *Handler) saveManualCodexModelsByID(ctx context.Context, id int64, models []string) error {
	normalized, err := normalizeCodexModelList(models)
	if err != nil {
		return err
	}
	state, _, err := h.db.SaveCodexAccountModels(ctx, id, normalized, nil, false, false)
	if err == nil {
		h.store.ApplyCodexAccountModelState(id, state)
	}
	return err
}

func (h *Handler) saveManualCodexModels(ctx context.Context, account *auth.Account, models []string) error {
	return h.saveManualCodexModelsByID(ctx, account.ID(), models)
}

func (h *Handler) saveObservedCodexModels(ctx context.Context, account *auth.Account, observation database.CodexAccountModelState, models []string, explicit bool) (bool, error) {
	mode := h.store.GetCodexModelAutoSyncMode()
	if !explicit && (mode == auth.CodexModelAutoSyncOff || !h.store.ShouldAutoSyncCodexModels(account.GetPlanType())) {
		return false, nil
	}
	validated, err := normalizeCodexModelList(models)
	if err != nil {
		return false, err
	}
	if len(validated) == 0 {
		return false, errors.New("the upstream model list returned no usable models")
	}
	state, saved, err := h.db.SaveCodexAccountModels(ctx, account.ID(), validated, &observation, explicit, !explicit && mode == auth.CodexModelAutoSyncFree)
	if err == nil || errors.Is(err, database.ErrCodexModelsChanged) {
		h.store.ApplyCodexAccountModelState(account.ID(), state)
	}
	return saved, err
}

// fetchCodexAccountModelList performs a credentialed GET, records the capability
// observations from that response, and returns only the current response's slugs.
func (h *Handler) fetchCodexAccountModelList(ctx context.Context, account *auth.Account) ([]string, error) {
	daybreak := account.BeginDaybreakObservation()
	manifest, err := proxy.FetchCodexModelsManifest(ctx, account, h.store.ResolveProxyForAccount(account), "", "", nil)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch the upstream model list: %w", err)
	}
	proxy.RecordResponsesLiteSupportFromManifest(manifest.Body)
	capabilityErr := manifest.SaveCapabilities(ctx, h.db)
	if err := (proxy.DaybreakObservation{Account: account, Snapshot: daybreak, Body: manifest.Body}).Save(ctx, h.db); err != nil {
		return nil, fmt.Errorf("failed to save Daybreak capability: %w", err)
	}
	if _, err := proxy.LearnModelsFromManifest(ctx, h.db, manifest.Body, time.Now()); err != nil {
		log.Printf("[account %d] model list learning failed: %s", account.ID(), security.SanitizeLog(err.Error()))
	}
	if capabilityErr != nil {
		return nil, fmt.Errorf("failed to save the Codex capability snapshot: %w", capabilityErr)
	}
	return codexManifestAllowlist(manifest.Body)
}

func (h *Handler) loadCodexAccountModelList(ctx context.Context, account *auth.Account) ([]string, error) {
	if h.readCodexAccountModelList != nil {
		return h.readCodexAccountModelList(ctx, account)
	}
	return h.fetchCodexAccountModelList(ctx, account)
}

func (h *Handler) syncCodexModels(ctx context.Context, account *auth.Account, explicit bool) ([]string, bool, error) {
	if !isCodexOAuthAccount(account) || account.IsCodexAgentIdentity() {
		return nil, false, errors.New("this account does not support OAuth model list sync")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	observed := account.CodexModelObservation()
	models, err := h.loadCodexAccountModelList(ctx, account)
	if err != nil {
		return nil, false, err
	}
	saved, err := h.saveObservedCodexModels(ctx, account, observed, models, explicit)
	return models, saved, err
}

func (h *Handler) syncAndSaveCodexModels(ctx context.Context, account *auth.Account) ([]string, error) {
	models, _, err := h.syncCodexModels(ctx, account, true)
	return models, err
}

func (h *Handler) queueCodexModelSyncAfterRefresh(account *auth.Account) {
	if !isCodexOAuthAccount(account) || account.IsCodexAgentIdentity() || !h.store.ShouldAutoSyncCodexModels(account.GetPlanType()) || account.CodexModelObservation().Source == database.CodexModelsManual {
		return
	}
	h.runImportProbeTask(func(ctx context.Context) {
		current := h.store.FindByID(account.ID())
		if current == nil || !h.store.ShouldAutoSyncCodexModels(current.GetPlanType()) || current.CodexModelObservation().Source == database.CodexModelsManual {
			return
		}
		if _, _, err := h.syncCodexModels(ctx, current, false); err != nil {
			log.Printf("[account %d] model sync after refresh failed, keeping the existing allowlist: %s", account.ID(), security.SanitizeLog(err.Error()))
		}
	})
}
