package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/codex2api/api"
	"github.com/codex2api/auth"
	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

// modelCompatibilityCreatedUnix is used when an upstream has no persistent
// first-seen timestamp. It is deliberately constant: /v1/models must not
// change on every request just because a legacy source lacks that metadata.
const modelCompatibilityCreatedUnix int64 = 1700000000

type modelBacking uint8

const (
	modelBackingCodex modelBacking = 1 << iota
)

type scopedModelRecord struct {
	id      string
	created int64
	backing modelBacking
	alias   bool
}

func stableModelCreated(t time.Time) int64 {
	if t.IsZero() {
		return modelCompatibilityCreatedUnix
	}
	return t.UTC().Unix()
}

func addScopedModel(records map[string]*scopedModelRecord, id string, backing modelBacking, firstSeen time.Time, alias bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return
	}
	key := strings.ToLower(id)
	created := stableModelCreated(firstSeen)
	if current := records[key]; current != nil {
		current.backing |= backing
		current.alias = current.alias || alias
		if created < current.created {
			current.created = created
		}
		// Make casing deterministic even if account insertion order changes.
		if id < current.id {
			current.id = id
		}
		return
	}
	records[key] = &scopedModelRecord{id: id, created: created, backing: backing, alias: alias}
}

func scopedModelOwner(record *scopedModelRecord) string {
	if record == nil || record.alias {
		return "codex2api"
	}
	switch record.backing {
	case modelBackingCodex:
		return "openai"
	default:
		return "codex2api"
	}
}

func (h *Handler) accountVisibleToAPIKey(account *auth.Account, apiKeyID int64, now time.Time) bool {
	if h == nil || h.store == nil || account == nil || (!account.ModelCatalogEligible() && !account.DaybreakCatalogEligible()) {
		return false
	}
	if !account.AllowsAPIKey(apiKeyID) || !h.store.APIKeyAllowsAccount(apiKeyID, account) {
		return false
	}
	return true
}

func intersectModelIDs(candidates, allow []string) []string {
	if len(allow) == 0 {
		return candidates
	}
	allowed := make(map[string]struct{}, len(allow))
	for _, value := range allow {
		if value = strings.ToLower(strings.TrimSpace(value)); value != "" {
			allowed[value] = struct{}{}
		}
	}
	result := make([]string, 0, len(candidates))
	for _, value := range candidates {
		if _, ok := allowed[strings.ToLower(strings.TrimSpace(value))]; ok {
			result = append(result, value)
		}
	}
	return result
}

func exactModelAliases(mappingJSON string, targetExists func(string) bool) []string {
	var aliases []string
	for _, rule := range parseModelMappingRules(mappingJSON) {
		if rule.Wildcard || !targetExists(rule.To) {
			continue
		}
		aliases = append(aliases, rule.From)
	}
	return aliases
}

func (h *Handler) scopedModelRecords(ctx context.Context, row *database.APIKeyRow, manifest *codexManifestPolicy) map[string]*scopedModelRecord {
	records := make(map[string]*scopedModelRecord)
	if h == nil || h.store == nil || row == nil {
		return records
	}
	h.syncAPIKeyAllowedGroups(row)
	now := time.Now()
	accounts := h.store.Accounts()
	sort.SliceStable(accounts, func(i, j int) bool {
		if accounts[i] == nil {
			return false
		}
		if accounts[j] == nil {
			return true
		}
		return accounts[i].DBID < accounts[j].DBID
	})

	catalog, _ := ListModelCatalog(ctx, h.db)
	efforts, _ := parseReasoningEffortModelEntries(h.store.GetReasoningEffortModels(), nil, false)
	effortAliases := make(map[string]bool, len(efforts))
	for _, entry := range efforts {
		alias := strings.ToLower(ReasoningEffortModelAlias(entry.Model, entry.Effort))
		effortAliases[alias] = true
		if manifest != nil {
			manifest.registered[alias] = true
		}
	}
	if manifest != nil {
		for _, item := range catalog.Items {
			manifest.registered[strings.ToLower(item.ID)] = true
		}
	}
	routeableTargets := make(map[string]struct{})
	addTarget := func(id string) {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			routeableTargets[id] = struct{}{}
		}
	}
	targetExists := func(id string) bool {
		_, ok := routeableTargets[strings.ToLower(strings.TrimSpace(id))]
		return ok
	}

	for _, account := range accounts {
		if !h.accountVisibleToAPIKey(account, row.ID, now) {
			continue
		}
		supplement := manifest != nil && (manifest.sourceRestricted || account.HasCodexModelAllowlist())
		for _, item := range catalog.Items {
			if !account.ModelCatalogEligible() || !item.Enabled {
				continue
			}
			// Program and effort aliases are added below from their eligible base
			// models. A registry entry for the alias alone cannot grant access.
			if _, program := auth.ParseDaybreakAlias(item.ID); program != "" || effortAliases[strings.ToLower(item.ID)] {
				continue
			}
			// Image models are a separate capability: the Images path schedules them with imageCapableAccountFilter and ignores the account's text model allowlist (upstream issue #826). Discovery follows the same rule, otherwise a text-only allowlist hides image models the account can actually serve.
			if !isImageModelInfo(item) && !account.SupportsCodexModel(item.ID) {
				continue
			}
			if item.ProOnly && !isSparkPlanCandidate(account.GetPlanType()) {
				continue
			}
			// The upstream rejected this model for this account ("not supported
			// when using Codex with a ChatGPT account") and the scheduler already
			// skips it, so listing it would only send clients to a guaranteed 400.
			// Transient cooldowns (rate limits) keep the list stable.
			if cooldown, ok := account.ModelCooldownFor(item.ID); ok && cooldown.Reason == auth.ModelCooldownReasonUnsupported {
				continue
			}
			addScopedModel(records, item.ID, modelBackingCodex, time.Time{}, false)
			if supplement && !isImageModelInfo(item) {
				manifest.additions[strings.ToLower(item.ID)] = true
			}
			addTarget(item.ID)
		}
		addDaybreakScopedModels(records, account, catalog.Items)
		for _, alias := range account.DaybreakAliases() {
			if records[alias] != nil {
				addTarget(alias)
			}
		}
	}

	// Global exact aliases are visible only when their concrete target is
	// routeable in this key's account snapshot. Wildcards are patterns, not
	// model IDs, and therefore never appear in /v1/models.
	for _, mapping := range []string{h.store.GetCodexModelMapping(), h.store.GetModelMapping()} {
		for _, rule := range parseModelMappingRules(mapping) {
			if rule.Wildcard {
				continue
			}
			if manifest != nil {
				manifest.registered[strings.ToLower(rule.From)] = true
			}
			if targetExists(rule.To) {
				addScopedModel(records, rule.From, 0, time.Time{}, true)
			}
		}
	}
	if len(efforts) > 0 {
		for _, entry := range efforts {
			if !targetExists(entry.Model) {
				continue
			}
			if alias := ReasoningEffortModelAlias(entry.Model, entry.Effort); alias != "" {
				addScopedModel(records, alias, 0, time.Time{}, true)
			}
		}
	}

	// Model allow/deny applies to the name the downstream client requests. An
	// alias may therefore remain visible while its hidden target is denied; the
	// request path applies the same source-name policy before mapping.
	// Daybreak 另外校验目标程序模型，避免映射绕过该 Key 的权限名单。
	for key, record := range records {
		if checkAPIKeyModel(record.id, row.Limits) != "" || h.daybreakMappedModelDenied(record.id, row.Limits) {
			delete(records, key)
		}
	}
	if row.Limits.AllowLive {
		for _, id := range liveModelAliases {
			if liveModelExplicitlyDenied(id, row.Limits.ModelDeny) {
				continue
			}
			addScopedModel(records, id, modelBackingCodex, time.Time{}, true)
		}
	}
	return records
}

// Without a downstream key, plan rules still apply to the accounts available
// to anonymous traffic. An unconfigured deployment retains its global catalog.
func (h *Handler) modelDiscoveryKey(c *gin.Context) *database.APIKeyRow {
	row := apiKeyRowFromContext(c)
	if row == nil && h != nil && h.store != nil && h.store.HasCodexPlanModelRules() {
		return &database.APIKeyRow{}
	}
	return row
}

func (h *Handler) scopedModels(ctx context.Context, row *database.APIKeyRow) []api.Model {
	records := h.scopedModelRecords(ctx, row, nil)
	models := make([]api.Model, 0, len(records))
	for _, record := range records {
		models = append(models, api.Model{
			ID: record.id, Object: "model", Created: record.created, OwnedBy: scopedModelOwner(record),
		})
	}
	sort.Slice(models, func(i, j int) bool {
		left, right := strings.ToLower(models[i].ID), strings.ToLower(models[j].ID)
		if left == right {
			return models[i].ID < models[j].ID
		}
		return left < right
	})
	return models
}

func (h *Handler) scopedCodexManifestAccounts(row *database.APIKeyRow, planRules bool) []*auth.Account {
	if h == nil || h.store == nil {
		return nil
	}
	if row != nil {
		h.syncAPIKeyAllowedGroups(row)
	}
	apiKeyID := int64(0)
	if row != nil {
		apiKeyID = row.ID
	}
	accounts := h.store.Accounts()
	sort.SliceStable(accounts, func(i, j int) bool {
		if accounts[i] == nil {
			return false
		}
		if accounts[j] == nil {
			return true
		}
		return accounts[i].DBID < accounts[j].DBID
	})
	visible := accounts[:0]
	now := time.Now()
	for _, account := range accounts {
		if account == nil || !h.accountVisibleToAPIKey(account, apiKeyID, now) {
			continue
		}
		visible = append(visible, account)
		if !planRules {
			break
		}
	}
	return visible
}

func codexManifestNeedsFiltering(row *database.APIKeyRow, account *auth.Account) bool {
	if row != nil && (len(row.Limits.ModelAllow) > 0 || len(row.Limits.ModelDeny) > 0) {
		return true
	}
	return account != nil && account.HasCodexModelAllowlist()
}

func codexManifestModelAllowed(row *database.APIKeyRow, account *auth.Account, slug string) bool {
	if strings.TrimSpace(slug) == "" || account == nil || !account.SupportsCodexModel(slug) {
		return false
	}
	if isProOnlyModel(slug) && !isSparkPlanCandidate(account.GetPlanType()) {
		return false
	}
	return row == nil || checkAPIKeyModel(slug, row.Limits) == ""
}

// filterCodexManifest accepts only the known {"models":[{"slug":...}]} shape.
// Any ambiguous item fails closed rather than accidentally broadening a
// restricted key. Unknown fields are retained as raw JSON.
func filterCodexManifest(body []byte, upstreamETag string, allowed func(string) bool) ([]byte, string, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, "", fmt.Errorf("invalid codex manifest JSON: %w", err)
	}
	rawModels, exists := root["models"]
	if !exists {
		return nil, "", fmt.Errorf("unsupported codex manifest schema: models is missing")
	}
	var models []json.RawMessage
	if err := json.Unmarshal(rawModels, &models); err != nil {
		return nil, "", fmt.Errorf("unsupported codex manifest schema: models is not an array")
	}
	filtered := make([]json.RawMessage, 0, len(models))
	for _, raw := range models {
		var item map[string]json.RawMessage
		if err := json.Unmarshal(raw, &item); err != nil || item == nil {
			return nil, "", fmt.Errorf("unsupported codex manifest schema: invalid model item")
		}
		var slug string
		if value, ok := item["slug"]; !ok || json.Unmarshal(value, &slug) != nil || strings.TrimSpace(slug) == "" {
			return nil, "", fmt.Errorf("unsupported codex manifest schema: model slug is missing")
		}
		if allowed(slug) {
			filtered = append(filtered, raw)
		}
	}
	encodedModels, err := json.Marshal(filtered)
	if err != nil {
		return nil, "", err
	}
	root["models"] = encodedModels
	filteredBody, err := json.Marshal(root)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(append(append([]byte("codex2api-manifest-v1\x00"+upstreamETag+"\x00"), filteredBody...), '\n'))
	return filteredBody, `"codex2api-` + hex.EncodeToString(sum[:]) + `"`, nil
}

func etagHeaderMatches(header, current string) bool {
	current = strings.TrimSpace(current)
	if current == "" {
		return false
	}
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || candidate == current || strings.TrimPrefix(candidate, "W/") == strings.TrimPrefix(current, "W/") {
			return true
		}
	}
	return false
}
