package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
)

// AccountListLiteItem is the compact `/admin/accounts?lite=1` row used by
// selectors and state diagnostics. It never carries credentials or extra, and
// lite responses skip the optional per-row runtime enrichments.
type AccountListLiteItem struct {
	ID                       int64   `json:"id"`
	Name                     string  `json:"name"`
	Platform                 string  `json:"platform"`
	Type                     string  `json:"type"`
	Status                   string  `json:"status"`
	ErrorMessage             string  `json:"error_message"`
	Schedulable              bool    `json:"schedulable"`
	SchedulingDisabledReason string  `json:"scheduling_disabled_reason,omitempty"`
	TempUnschedulableReason  string  `json:"temp_unschedulable_reason"`
	Concurrency              int     `json:"concurrency"`
	Priority                 int     `json:"priority"`
	CurrentConcurrency       int     `json:"current_concurrency"`
	GroupIDs                 []int64 `json:"group_ids,omitempty"`
	ParentAccountID          *int64  `json:"parent_account_id,omitempty"`
}

func (h *AccountHandler) buildAccountListLiteItems(ctx context.Context, accounts []service.Account, accountIDs []int64) []AccountListLiteItem {
	var concurrencyCounts map[int64]int
	if h.concurrencyService != nil && len(accountIDs) > 0 {
		if counts, err := h.concurrencyService.GetAccountConcurrencyBatch(ctx, accountIDs); err == nil {
			concurrencyCounts = counts
		}
	}
	items := make([]AccountListLiteItem, len(accounts))
	for i := range accounts {
		account := &accounts[i]
		items[i] = AccountListLiteItem{
			ID:                       account.ID,
			Name:                     account.Name,
			Platform:                 account.Platform,
			Type:                     account.Type,
			Status:                   account.Status,
			ErrorMessage:             account.ErrorMessage,
			Schedulable:              account.Schedulable,
			SchedulingDisabledReason: account.SchedulingDisabledReason(),
			TempUnschedulableReason:  account.TempUnschedulableReason,
			Concurrency:              account.Concurrency,
			Priority:                 account.Priority,
			CurrentConcurrency:       concurrencyCounts[account.ID],
			GroupIDs:                 account.GroupIDs,
			ParentAccountID:          account.ParentAccountID,
		}
	}
	return items
}

func buildAccountsListLiteETag(items []AccountListLiteItem, total int64, page, pageSize int, filters ...string) string {
	raw, err := json.Marshal(struct {
		Total    int64                 `json:"total"`
		Page     int                   `json:"page"`
		PageSize int                   `json:"page_size"`
		Filters  []string              `json:"filters"`
		Items    []AccountListLiteItem `json:"items"`
	}{Total: total, Page: page, PageSize: pageSize, Filters: filters, Items: items})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "\"lite-" + hex.EncodeToString(sum[:]) + "\""
}
