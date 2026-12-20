package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpclient"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
)

type cryptoHTTP struct {
	client *http.Client
}

// Only the administrator's BEpusdt base is variable. The official
// origins are constants and use standard TLS, including on fake-IP networks.
// No client follows redirects, which could otherwise change that boundary.
func newCryptoHTTP(customOrigin bool) (cryptoHTTP, error) {
	shared, err := httpclient.GetClient(httpclient.Options{Timeout: 8 * time.Second, ValidateResolvedIP: customOrigin, MaxConnsPerHost: 12})
	if err != nil {
		return cryptoHTTP{}, err
	}
	// Share only the transport, never a cookie jar or mutable redirect policy.
	return cryptoHTTP{client: &http.Client{Transport: shared.Transport, Timeout: shared.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c cryptoHTTP) do(ctx context.Context, method, endpoint string, body []byte, headers map[string]string, result any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid payment endpoint")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return errors.New("payment gateway unavailable")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("payment gateway HTTP %d", resp.StatusCode)
	}
	const maxBody = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(raw) > maxBody || json.Unmarshal(raw, result) != nil {
		return errors.New("invalid payment gateway response")
	}
	return nil
}

func cryptoHTTPS(raw string) (*url.URL, error) {
	value, err := urlvalidator.ValidatePublicHTTPURL(raw, false)
	if err != nil || len(value) > 4096 || strings.ContainsAny(value, "\\\r\n") {
		return nil, errors.New("payment endpoint must be a public HTTPS URL")
	}
	u, err := url.Parse(value)
	if err != nil || u.Fragment != "" {
		return nil, errors.New("invalid payment endpoint")
	}
	return u, nil
}

func cryptoRequired(cfg map[string]string, keys ...string) error {
	for _, key := range keys {
		v := cfg[key]
		if v == "" || strings.TrimSpace(v) != v || strings.ContainsAny(v, "\x00\r\n") || len(v) > 4096 {
			return fmt.Errorf("missing or invalid %s", key)
		}
	}
	return nil
}

type cryptoGateway struct {
	cryptoHTTP
	key, instanceID, merchantID string
	settlement                  payment.CryptoSettlement
}

func newCryptoGateway(key, instanceID string, cfg map[string]string) (cryptoGateway, error) {
	settings, err := payment.CryptoSettings(key, cfg)
	if err != nil {
		return cryptoGateway{}, err
	}
	client, err := newCryptoHTTP(key == payment.TypeBEpusdt)
	return cryptoGateway{cryptoHTTP: client, key: key, instanceID: instanceID, merchantID: payment.CryptoMerchantIdentity(key, cfg), settlement: settings}, err
}

func (g cryptoGateway) ProviderKey() string { return g.key }
func (g cryptoGateway) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{g.settlement.Method}
}
func (g cryptoGateway) Refund(context.Context, payment.RefundRequest) (*payment.RefundResponse, error) {
	return nil, errors.New("automatic cryptocurrency refunds are not supported")
}
func (g cryptoGateway) validateQuote(req payment.CreatePaymentRequest) error {
	q := req.CryptoQuote
	if q == nil || req.PaymentType != g.settlement.Method || q.Asset != g.settlement.Asset || q.Network != g.settlement.Network || !req.ExpiresAt.After(time.Now()) {
		return errors.New("missing or mismatched cryptocurrency quote")
	}
	amount, err := payment.ParseCryptoDecimal(q.Amount)
	if err != nil || !amount.IsPositive() {
		return errors.New("invalid cryptocurrency quote")
	}
	return nil
}

// Record the instance and original merchant order on both notification and
// reconciliation paths. Asset units stay decimal strings until compared.
func (g cryptoGateway) metadata(orderID, amount, address string) map[string]string {
	return map[string]string{
		"merchant_id": g.merchantID, "instance_id": g.instanceID, "order_id": orderID, "crypto_amount": amount, "asset": g.settlement.Asset,
		"network": g.settlement.Network, "address": address, "currency": g.settlement.Currency,
	}
}

func confirmCryptoNotification(ctx context.Context, p payment.Provider, n *payment.PaymentNotification) error {
	result, err := p.QueryOrder(ctx, n.TradeNo)
	if err != nil {
		return err
	}
	if result == nil || result.Status != payment.ProviderStatusPaid || result.TradeNo != n.TradeNo ||
		result.Amount != n.Amount || result.Metadata["order_id"] != n.OrderID {
		return errors.New("cryptocurrency order not confirmed")
	}
	for _, key := range []string{"merchant_id", "instance_id", "crypto_amount", "asset", "network", "address", "currency"} {
		if n.Metadata[key] != result.Metadata[key] {
			return errors.New("cryptocurrency confirmation mismatch")
		}
	}
	return nil
}
