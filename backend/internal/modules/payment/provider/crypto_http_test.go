package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/stretchr/testify/require"
)

type cryptoRoundTrip func(*http.Request) (*http.Response, error)

func (f cryptoRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func cryptoMockResponse(raw string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(raw)), Header: make(http.Header)}
}

func TestCryptoGatewayHTTPBoundaries(t *testing.T) {
	for _, u := range []string{"http://pay.example.org", "https://foo:bar@pay.example.org", "https://127.0.0.1:8443", "https://[::1]", "https://169.254.169.254", "javascript:invalid"} {
		_, err := cryptoHTTPS(u)
		require.Error(t, err)
	}
	h, err := newCryptoHTTP(true)
	require.NoError(t, err)
	for _, status := range []int{200, 301, 502, 403, 429} {
		h.client.Transport = cryptoRoundTrip(func(*http.Request) (*http.Response, error) {
			resp := cryptoMockResponse(`{"error":"fixture-private-marker"}` + strings.Repeat(" ", 1<<20))
			resp.Header.Set("Location", "https://different.example.com/")
			resp.StatusCode = status
			return resp, nil
		})
		var result any
		err = h.do(t.Context(), "POST", "https://pay.example.com", []byte("{}"), nil, &result)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "fixture-private-marker")
	}
	h.client.Transport = cryptoRoundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("fixture-secret") })
	var data any
	require.ErrorContains(t, h.do(context.Background(), "GET", "https://pay.example.com", nil, nil, &data), "unavailable")
}

func TestCoinLorePricesAndFixedQuotes(t *testing.T) {
	now := time.Now().UTC()
	var prices coinLorePrices
	require.NoError(t, json.Unmarshal([]byte(`{"data":{"518":{"id":"518","symbol":"USDT","prices":{"CNY":"6.705893823711287","USD":"1.0001230"}}}}`), &prices))
	prices.Meta.SyncedAt = now
	got, err := prices.rate("USDT", "CNY", now)
	require.NoError(t, err)
	require.Equal(t, "6.705893823711287", got)
	got, err = prices.rate("USDT", "USD", now)
	require.NoError(t, err)
	require.Equal(t, "1.000123", got)
	for _, pair := range [][2]string{{"USDC", "USD"}, {"BTC", "USD"}, {"USDT", "CAD"}} {
		_, err = prices.rate(pair[0], pair[1], now)
		require.Error(t, err)
	}
	for _, when := range []time.Time{now.Add(6 * time.Minute), now.Add(-2 * time.Minute)} {
		_, err = prices.rate("USDT", "USD", when)
		require.Error(t, err)
	}
	coin := prices.Data["518"]
	for _, price := range []string{"", "0", "-0.5", "9e1000", "infinite"} {
		coin.Prices["CNY"] = price
		_, err = prices.rate("USDT", "CNY", now)
		require.Error(t, err)
	}
	coin.Symbol = "USDC"
	prices.Data["518"] = coin
	_, err = prices.rate("USDT", "USD", now)
	require.Error(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	settings, err := payment.CryptoSettings(payment.TypeCrypto, map[string]string{"fixedRate": "7"})
	require.NoError(t, err)
	quote, err := QuoteCrypto(ctx, settings, "10")
	require.NoError(t, err)
	require.Equal(t, "1.428572", quote.Amount)
	require.Equal(t, payment.FixedSource, quote.RateSource)
}
