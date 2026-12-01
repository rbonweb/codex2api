package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/codex2api/database"
	"github.com/gin-gonic/gin"
)

func decodeAccountsPage(t *testing.T, recorder *httptest.ResponseRecorder) accountsPageResponse {
	t.Helper()
	var page accountsPageResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode page: %v body=%s", err, recorder.Body.String())
	}
	return page
}

// findAccountRow returns the row with the given account ID from a decoded page.
func findAccountRow(t *testing.T, page accountsPageResponse, id int64) accountResponse {
	t.Helper()
	for _, account := range page.Accounts {
		if account.ID == id {
			return account
		}
	}
	t.Fatalf("account %d is not on the page (accounts=%d)", id, len(page.Accounts))
	return accountResponse{}
}

// listAccountsPageAsync runs the paged list off the test goroutine so a scan
// that still blocks the handler fails the deadline instead of the test binary.
func listAccountsPageAsync(handler *Handler, target string) <-chan *httptest.ResponseRecorder {
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		recorder := httptest.NewRecorder()
		ginContext, _ := gin.CreateTestContext(recorder)
		ginContext.Request = httptest.NewRequest(http.MethodGet, target, nil)
		handler.ListAccounts(ginContext)
		done <- recorder
	}()
	return done
}

func blockPageRequestCounts(t *testing.T, handler *Handler, counts map[int64]*database.AccountRequestCount) func() {
	t.Helper()
	release := make(chan struct{})
	var once sync.Once
	unlock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unlock)
	handler.pageRequestCountHook = func(ctx context.Context, _ []int64) (map[int64]*database.AccountRequestCount, error) {
		select {
		case <-release:
			return counts, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return unlock
}

func TestListAccountsPageDoesNotBlockOnRequestCountScan(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, codexIDs := newPagedAccountsHandler(t)
	accountID := codexIDs[0]
	releaseScan := blockPageRequestCounts(t, handler, map[int64]*database.AccountRequestCount{
		accountID: {
			AccountID:          accountID,
			SuccessCount:       4,
			ErrorCount:         1,
			ErrorStatusCounts:  map[int]int64{500: 1},
			SuccessModelCounts: map[string]int64{"gpt-test": 4},
		},
	})

	const target = "/api/admin/accounts?view=page&channel=codex&page=1&page_size=20"
	started := time.Now()
	select {
	case recorder := <-listAccountsPageAsync(handler, target):
		if elapsed := time.Since(started); elapsed > time.Second {
			t.Fatalf("paged account list took %s; request-count scan must not block it", elapsed)
		}
		if recorder.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		page := decodeAccountsPage(t, recorder)
		if page.Total != len(codexIDs) || len(page.Accounts) != len(codexIDs) {
			t.Fatalf("total=%d accounts=%d, want the %d codex rows", page.Total, len(page.Accounts), len(codexIDs))
		}
		account := findAccountRow(t, page, accountID)
		if account.Name != "codex-1" || account.Email != "codex1@example.com" {
			t.Fatalf("account id=%d name=%q email=%q", account.ID, account.Name, account.Email)
		}
		if account.SuccessRequests != 0 || page.StatsState == "ready" {
			t.Fatalf("success_requests=%d stats_state=%q, want zeros while the scan is detached", account.SuccessRequests, page.StatsState)
		}
	case <-time.After(time.Second):
		t.Fatal("paged account list blocked on the usage-log request-count scan")
	}

	// Unblock the detached scan. The list must then serve those counts from
	// the cache instead of aggregating usage_logs again on the request path.
	releaseScan()

	deadline := time.Now().Add(3 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatal("request counts were not served after the detached scan finished")
		}
		recorder := invokeListAccounts(t, handler, target)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		page := decodeAccountsPage(t, recorder)
		if len(page.Accounts) == len(codexIDs) {
			account := findAccountRow(t, page, accountID)
			if account.SuccessRequests == 4 &&
				account.ErrorStatusCounts["500"] == 1 &&
				account.SuccessModelCounts["gpt-test"] == 4 {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestListAccountsPageServesCachedRequestCountsWithoutWaiting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, codexIDs := newPagedAccountsHandler(t)
	accountID := codexIDs[0]
	handler.storeRequestCountCache(database.UpstreamChannelCodex, map[int64]*database.AccountRequestCount{
		accountID: {
			AccountID:          accountID,
			SuccessCount:       9,
			ErrorCount:         2,
			ErrorStatusCounts:  map[int]int64{429: 2},
			SuccessModelCounts: map[string]int64{"gpt-test": 9},
		},
	}, map[int64]*database.AccountTimeRangeUsage{}, time.Time{}, true, codexIDs)
	blockPageRequestCounts(t, handler, nil)

	started := time.Now()
	select {
	case recorder := <-listAccountsPageAsync(handler, "/api/admin/accounts?view=page&channel=codex&page=1&page_size=20"):
		if elapsed := time.Since(started); elapsed > time.Second {
			t.Fatalf("cached paged list took %s", elapsed)
		}
		if recorder.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		page := decodeAccountsPage(t, recorder)
		if len(page.Accounts) != len(codexIDs) {
			t.Fatalf("accounts=%d", len(page.Accounts))
		}
		account := findAccountRow(t, page, accountID)
		if account.SuccessRequests != 9 || account.ErrorRequests != 2 ||
			account.ErrorStatusCounts["429"] != 2 || account.SuccessModelCounts["gpt-test"] != 9 {
			t.Fatalf("cached counts were not served: success=%d error=%d status=%v models=%v",
				account.SuccessRequests, account.ErrorRequests, account.ErrorStatusCounts, account.SuccessModelCounts)
		}
		if page.StatsState != "ready" {
			t.Fatalf("stats_state=%q, want ready when the breakdown cache covers the page", page.StatsState)
		}
	case <-time.After(time.Second):
		t.Fatal("paged account list blocked even though request counts were cached")
	}
}
