package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCryptoFetchCacheSharesWorkAndBoundsEntries(t *testing.T) {
	ctx := t.Context()
	var cache cryptoFetchCache[int]
	var calls atomic.Int64
	load := func(context.Context) (*int, error) {
		calls.Add(1)
		n := 123
		return &n, nil
	}
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			v, err := cache.fetch(ctx, "same", time.Minute, time.Second, load)
			if err != nil || v == nil || *v != 123 {
				t.Errorf("unexpected cache result: %v, %v", v, err)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, calls.Load())
	for i := range 80 {
		_, err := cache.fetch(ctx, fmt.Sprint(i), time.Minute, time.Second, load)
		require.NoError(t, err)
	}
	require.LessOrEqual(t, len(cache.entries), 64)
	failure := errors.New("rate limited")
	for range 2 {
		_, err := cache.fetch(ctx, "failed", time.Minute, time.Second, func(context.Context) (*int, error) {
			calls.Add(1)
			return nil, failure
		})
		require.ErrorIs(t, err, failure)
	}
	require.EqualValues(t, 82, calls.Load())
	cache.entries["failed"] = cryptoCacheEntry[int]{err: failure, expires: time.Now().Add(-time.Second)}
	_, err := cache.fetch(ctx, "failed", time.Minute, time.Second, load)
	require.NoError(t, err)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = cache.fetch(cancelled, "same", time.Minute, time.Second, load)
	require.ErrorIs(t, err, context.Canceled)
}

func TestTronWalletSharedListingRetainsExactTimeWindows(t *testing.T) {
	ctx := t.Context()
	var listings cryptoFetchCache[tronPage]
	var calls atomic.Int64
	from := time.Now().Truncate(time.Hour).Add(-time.Hour)
	for i := range 3 {
		key := "merchant-A"
		if i == 2 {
			key = "merchant-B"
		}
		wallet, err := NewTronWallet(fmt.Sprint(i), map[string]string{"address": testTronDestination, "tronGridKey": key, "fixedRate": "1"})
		require.NoError(t, err)
		wallet.index = &listings
		wallet.client.Transport = cryptoRoundTrip(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			// This transfer predates both orders even though it is in the shared bucket.
			return cryptoMockResponse(fmt.Sprintf(`{"success":true,"data":[{"transaction_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","token_info":{"address":"%s","decimals":6},"to":"%s","from":"%s","block_timestamp":%d,"type":"Transfer","value":"10000000"}]}`, tronUSDT, testTronDestination, testTronSender, from.UnixMilli())), nil
		})
		quote, err := QuoteCrypto(ctx, wallet.settlement, "10")
		require.NoError(t, err)
		quote.Address = testTronDestination
		result, err := wallet.QueryWalletOrder(ctx, "order", *quote, from.Add(time.Duration(i+1)*time.Minute), from.Add(30*time.Minute))
		require.NoError(t, err)
		require.Equal(t, "pending", result.Status)
	}
	require.EqualValues(t, 2, calls.Load())
}
