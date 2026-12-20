package provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func (e *Exchange) okxGet(ctx context.Context, path string, params url.Values, result any) error {
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	stamp := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	mac := hmac.New(sha256.New, []byte(e.secret))
	_, _ = mac.Write([]byte(stamp + http.MethodGet + path))
	headers := map[string]string{"OK-ACCESS-KEY": e.apiKey, "OK-ACCESS-SIGN": base64.StdEncoding.EncodeToString(mac.Sum(nil)),
		"OK-ACCESS-TIMESTAMP": stamp, "OK-ACCESS-PASSPHRASE": e.passphrase}
	var payload struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := e.do(ctx, http.MethodGet, e.origin+path, nil, headers, &payload); err != nil {
		return err
	}
	if payload.Code != "0" || json.Unmarshal(payload.Data, result) != nil {
		return errors.New("OKX account query rejected")
	}
	return nil
}

func (e *Exchange) okxUID(ctx context.Context) (*string, error) {
	var accounts []struct {
		UID        string `json:"uid"`
		Permission string `json:"perm"`
	}
	if err := e.okxGet(ctx, "/api/v5/account/config", nil, &accounts); err != nil {
		return nil, err
	}
	if len(accounts) != 1 || (accounts[0].Permission != "" && accounts[0].Permission != "read_only") {
		return nil, errors.New("OKX requires a read-only account key")
	}
	return &accounts[0].UID, nil
}

type okxTransfer struct {
	BillID         string      `json:"billId"`
	Currency       string      `json:"ccy"`
	Amount         json.Number `json:"balChg"`
	At             json.Number `json:"ts"`
	Type           json.Number `json:"type"`
	DepositID      string      `json:"depId"`
	DepositAmount  json.Number `json:"amt"`
	FromWithdrawal string      `json:"fromWdId"`
	To             string      `json:"to"`
	State          json.Number `json:"state"`
}

// OKX funding bills type 72 represent tokens received. Type 1 also
// includes on-chain deposits, so use the internal-only deposit endpoint
// and a final successful state for those receipts.
func (e *Exchange) okxHistory(ctx context.Context, asset string, start, end int64) ([]exchangeReceipt, error) {
	var transfers []exchangeReceipt
	seen := make(map[string]bool)
	for _, path := range []string{"/api/v5/asset/bills", "/api/v5/asset/deposit-history"} {
		deposit := path == "/api/v5/asset/deposit-history"
		params := url.Values{"ccy": {asset}, "limit": {"100"}, "before": {strconv.FormatInt(start-1, 10)}, "type": {"72"}}
		if deposit {
			params.Set("type", "3")
			params.Set("state", "2")
		}
		cursor := end + 1
		for page := 0; page < 5; page++ {
			params.Set("after", strconv.FormatInt(cursor, 10))
			var rows []okxTransfer
			if err := e.okxGet(ctx, path, params, &rows); err != nil {
				return nil, err
			}
			if rows == nil {
				return nil, errors.New("missing OKX history")
			}
			oldest := cursor
			for _, row := range rows {
				at, err := row.At.Int64()
				if err != nil || at <= 0 {
					continue
				}
				if at < oldest {
					oldest = at
				}
				if at < start || at > end || row.Currency != asset {
					continue
				}
				id, amount, prefix := row.BillID, row.Amount.String(), "bill-"
				if deposit {
					if row.State != "2" || row.FromWithdrawal == "" || row.To != "" || (row.Type != "" && row.Type != "3") {
						continue
					}
					id, amount, prefix = row.DepositID, row.DepositAmount.String(), "deposit-"
				} else if row.Type != "72" {
					continue
				}
				if seen[prefix+id] {
					continue
				}
				if receipt, ok := newExchangeReceipt(id, asset, amount, at); ok {
					receipt.id = prefix + id
					seen[receipt.id] = true
					transfers = append(transfers, receipt)
				}
			}
			if len(rows) < 100 || oldest < start {
				break
			}
			// 'after' excludes that timestamp. Overlap one millisecond to avoid
			// losing same-time receipts. A stuck cursor fails closed.
			if page == 4 || oldest+1 >= cursor {
				return nil, errors.New("incomplete OKX transfer history")
			}
			cursor = oldest + 1
		}
	}
	return transfers, nil
}
