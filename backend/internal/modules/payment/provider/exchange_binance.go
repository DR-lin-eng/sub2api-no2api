package provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func (e *Exchange) binanceGet(ctx context.Context, path string, params url.Values, result any) error {
	params.Set("timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
	params.Set("recvWindow", "5000")
	query := params.Encode()
	mac := hmac.New(sha256.New, []byte(e.secret))
	_, _ = mac.Write([]byte(query))
	endpoint := e.origin + path + "?" + query + "&signature=" + hex.EncodeToString(mac.Sum(nil))
	return e.do(ctx, http.MethodGet, endpoint, nil, map[string]string{"X-MBX-APIKEY": e.apiKey}, result)
}

func (e *Exchange) binanceUID(ctx context.Context) (*string, error) {
	var account struct {
		UID json.Number `json:"uid"`
	}
	if err := e.binanceGet(ctx, "/api/v3/account", url.Values{"omitZeroBalances": {"true"}}, &account); err != nil {
		return nil, err
	}
	uid := account.UID.String()
	return &uid, nil
}

type binanceTransfer struct {
	ID       string      `json:"transactionId"`
	At       json.Number `json:"transactionTime"`
	Type     string      `json:"orderType"`
	Amount   json.Number `json:"amount"`
	Currency string      `json:"currency"`
	Receiver struct {
		ID   string `json:"binanceId"`
		Type string `json:"type"`
	} `json:"receiverInfo"`
}

// Pay history uses a signed order amount: positive is income. fundsDetail
// describes the payer's source assets, which can differ from what was received.
func (e *Exchange) binanceHistory(ctx context.Context, start, end int64) ([]exchangeReceipt, error) {
	if end < start || end-start > (90*24*time.Hour).Milliseconds() {
		return nil, errors.New("invalid Binance history window")
	}
	type window struct{ start, end int64 }
	windows := []window{{start, end}}
	var transfers []exchangeReceipt
	// Binance provides no cursor. Split full pages at millisecond boundaries
	// with an explicit call budget to avoid unbounded API weight.
	for count := 0; len(windows) > 0; count++ {
		if count >= 7 {
			return nil, errors.New("incomplete Binance transfer history")
		}
		current := windows[0]
		windows = windows[1:]
		params := url.Values{"startTime": {strconv.FormatInt(current.start, 10)}, "endTime": {strconv.FormatInt(current.end, 10)}, "limit": {"100"}}
		var result struct {
			Code    string            `json:"code"`
			Success bool              `json:"success"`
			Data    []binanceTransfer `json:"data"`
		}
		if err := e.binanceGet(ctx, "/sapi/v1/pay/transactions", params, &result); err != nil {
			return nil, err
		}
		if !result.Success || result.Code != "000000" || result.Data == nil {
			return nil, errors.New("unable to query Binance transfer history")
		}
		if len(result.Data) >= 100 {
			if current.start == current.end {
				return nil, errors.New("ambiguous Binance transfer page")
			}
			mid := current.start + (current.end-current.start)/2
			windows = append(windows, window{current.start, mid}, window{mid + 1, current.end})
			continue
		}
		for _, row := range result.Data {
			personal := row.Type == "C2C" || (row.Type == "PAY" && row.Receiver.Type == "USER")
			if row.Receiver.ID != e.uid || !personal {
				continue
			}
			at, err := row.At.Int64()
			if err != nil || at < current.start || at > current.end {
				continue
			}
			if receipt, ok := newExchangeReceipt(row.ID, row.Currency, row.Amount.String(), at); ok {
				transfers = append(transfers, receipt)
			}
		}
	}
	return transfers, nil
}
