package openaiws

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestInvalidEncryptedLineageIsolationAndExpiry(t *testing.T) {
	var store InvalidEncryptedLineage
	now := time.Unix(100, 0)
	scope := InvalidEncryptedScope{GroupID: 1, APIKeyID: 2, AccountID: 3, Session: "thread-a"}
	accountScope := scope
	accountScope.Session = ""
	store.markAt(accountScope, []string{"targeted"}, time.Minute, now)
	store.markAt(scope, []string{"generic"}, time.Minute, now)
	want := map[string]struct{}{"targeted": {}, "generic": {}}
	require.Equal(t, want, store.getAt(scope, now))
	other := scope
	other.Session = "thread-b"
	require.Equal(t, map[string]struct{}{"targeted": {}}, store.getAt(other, now))
	for _, changed := range []InvalidEncryptedScope{
		{GroupID: 2, APIKeyID: 2, AccountID: 3, Session: "thread-a"},
		{GroupID: 1, APIKeyID: 9, AccountID: 3, Session: "thread-a"},
		{GroupID: 1, APIKeyID: 2, AccountID: 9, Session: "thread-a"},
	} {
		require.Empty(t, store.getAt(changed, now))
	}
	store.markAt(accountScope, []string{"later"}, time.Minute, now.Add(30*time.Second))
	require.Equal(t, map[string]struct{}{"later": {}}, store.getAt(scope, now.Add(time.Minute)))
	require.Empty(t, store.getAt(scope, now.Add(90*time.Second)))
	require.Zero(t, store.digests)
}

func TestInvalidEncryptedLineageBoundsAndConcurrentCopies(t *testing.T) {
	var store InvalidEncryptedLineage
	scope := InvalidEncryptedScope{APIKeyID: 1, AccountID: 1, Session: "a"}
	var workers sync.WaitGroup
	for i := range 32 {
		workers.Go(func() {
			store.Mark(scope, []string{fmt.Sprint(i)}, time.Minute)
			got := store.Get(scope)
			delete(got, fmt.Sprint(i))
		})
	}
	workers.Wait()
	require.Len(t, store.Get(scope), 32)
	var digests []string
	for i := range 1024 {
		digests = append(digests, fmt.Sprint(i))
	}
	store.Mark(scope, digests, time.Minute)
	require.Len(t, store.Get(scope), invalidEncryptedMaxPerScope)
	for i := range invalidEncryptedMaxScopes + 1 {
		scope.Session = fmt.Sprint(i)
		store.Mark(scope, []string{"one"}, time.Minute)
	}
	require.LessOrEqual(t, len(store.scopes), invalidEncryptedMaxScopes)
	require.LessOrEqual(t, store.digests, invalidEncryptedMaxDigests)
}
