//go:build integration

package repository

import (
	"context"
	"sort"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/adminaccess"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pagination"
	"github.com/stretchr/testify/require"
)

func TestAdminResourceScopeFiltersListsAndTotals(t *testing.T) {
	tx := testEntTx(t)
	client := tx.Client()
	accounts := newAccountRepositoryWithSQL(client, tx, nil)
	groups := newGroupRepositoryWithSQL(client, tx)

	openaiGroup := mustCreateGroup(t, client, &service.Group{Name: "scope-openai", Platform: service.PlatformOpenAI})
	otherGroup := mustCreateGroup(t, client, &service.Group{Name: "scope-other", Platform: service.PlatformOpenAI})
	geminiGroup := mustCreateGroup(t, client, &service.Group{Name: "scope-gemini", Platform: service.PlatformGemini})

	create := func(name, platform, accountType string, groupIDs ...int64) {
		account := mustCreateAccount(t, client, &service.Account{Name: name, Platform: platform, Type: accountType})
		for _, id := range groupIDs {
			mustBindAccountToGroup(t, client, account.ID, id, 1)
		}
	}
	create("in-oauth", service.PlatformOpenAI, service.AccountTypeOAuth, openaiGroup.ID)
	create("in-shared", service.PlatformOpenAI, service.AccountTypeOAuth, openaiGroup.ID, otherGroup.ID)
	create("in-apikey", service.PlatformOpenAI, service.AccountTypeAPIKey, openaiGroup.ID)
	create("other", service.PlatformOpenAI, service.AccountTypeOAuth, otherGroup.ID)
	create("ungrouped", service.PlatformOpenAI, service.AccountTypeOAuth)
	create("gemini", service.PlatformGemini, service.AccountTypeOAuth, geminiGroup.ID)

	list := func(policy *adminaccess.Policy) ([]string, int64) {
		ctx := adminaccess.WithPolicy(context.Background(), policy)
		rows, page, err := accounts.ListWithFilters(ctx, pagination.PaginationParams{Page: 1, PageSize: 100}, "", "", "", "", 0, "")
		require.NoError(t, err)
		names := make([]string, 0, len(rows))
		for _, row := range rows {
			names = append(names, row.Name)
		}
		sort.Strings(names)
		return names, page.Total
	}

	names, total := list(&adminaccess.Policy{Rules: []adminaccess.Rule{
		{GroupIDs: []int64{openaiGroup.ID}, AccountTypes: []string{service.AccountTypeOAuth}},
	}})
	require.Equal(t, []string{"in-oauth", "in-shared"}, names)
	require.EqualValues(t, 2, total)

	// Conditions of different rules are not combined.
	names, _ = list(&adminaccess.Policy{Rules: []adminaccess.Rule{
		{GroupIDs: []int64{openaiGroup.ID}, AccountTypes: []string{service.AccountTypeAPIKey}},
		{GroupIDs: []int64{geminiGroup.ID}, Platforms: []string{service.PlatformGemini}},
	}})
	require.Equal(t, []string{"gemini", "in-apikey"}, names)

	names, _ = list(&adminaccess.Policy{Rules: []adminaccess.Rule{{AllGroups: true}}})
	require.NotContains(t, names, "ungrouped")
	require.Len(t, names, 5)

	names, _ = list(&adminaccess.Policy{Rules: []adminaccess.Rule{{IncludeUngrouped: true}}})
	require.Equal(t, []string{"ungrouped"}, names)

	names, total = list(&adminaccess.Policy{Rules: []adminaccess.Rule{}})
	require.Empty(t, names)
	require.Zero(t, total)

	names, _ = list(nil)
	require.Len(t, names, 6)

	groupNames := func(policy *adminaccess.Policy) []string {
		ctx := adminaccess.WithPolicy(context.Background(), policy)
		rows, page, err := groups.ListWithFilters(ctx, pagination.PaginationParams{Page: 1, PageSize: 100}, "", "", "scope-", nil)
		require.NoError(t, err)
		active, err := groups.ListActive(ctx)
		require.NoError(t, err)
		out := make([]string, 0, len(rows))
		for _, row := range rows {
			out = append(out, row.Name)
		}
		require.EqualValues(t, len(out), page.Total)
		scoped := 0
		for _, row := range active {
			if len(row.Name) > 6 && row.Name[:6] == "scope-" {
				scoped++
			}
		}
		require.Equal(t, len(out), scoped)
		sort.Strings(out)
		return out
	}
	require.Equal(t, []string{"scope-openai"}, groupNames(&adminaccess.Policy{Rules: []adminaccess.Rule{{GroupIDs: []int64{openaiGroup.ID, geminiGroup.ID}, Platforms: []string{service.PlatformOpenAI}}}}))
	require.Equal(t, []string{"scope-gemini"}, groupNames(&adminaccess.Policy{Rules: []adminaccess.Rule{{AllGroups: true, Platforms: []string{service.PlatformGemini}}}}))
	require.Len(t, groupNames(&adminaccess.Policy{Rules: []adminaccess.Rule{{AllGroups: true}}}), 3)
	require.Empty(t, groupNames(&adminaccess.Policy{Rules: []adminaccess.Rule{{IncludeUngrouped: true}}}))
	require.Len(t, groupNames(nil), 3)
}
