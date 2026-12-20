package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
)

const (
	tronGridBase  = "https://api.trongrid.io"
	tronUSDT      = "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	transferTopic = "ddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
)

// TronWallet is watch-only. No wallet keys or user-submitted transaction
// IDs are accepted. Only confirmed mainnet USDT transfers can settle orders.
type TronWallet struct {
	cryptoGateway
	address string
	headers map[string]string
	index   *cryptoFetchCache[tronPage]
}

func NewTronWallet(instanceID string, cfg map[string]string) (*TronWallet, error) {
	gateway, err := newCryptoGateway(payment.TypeCrypto, instanceID, cfg)
	if err != nil {
		return nil, err
	}
	address := strings.TrimSpace(cfg["address"])
	if tronHexAddress(address) == "" || address == tronUSDT || strings.Trim(tronHexAddress(address), "0") == "" {
		return nil, errors.New("invalid TRON receiving address")
	}
	headers := map[string]string{}
	if cfg["tronGridKey"] != "" {
		if err := cryptoRequired(cfg, "tronGridKey"); err != nil {
			return nil, err
		}
		headers["TRON-PRO-API-KEY"] = cfg["tronGridKey"]
	}
	return &TronWallet{cryptoGateway: gateway, address: address, headers: headers, index: &tronPages}, nil
}

func (*TronWallet) Name() string { return "USDT · TRC20" }
func (w *TronWallet) CreatePayment(_ context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if err := w.validateQuote(req); err != nil {
		return nil, err
	}
	if req.CryptoQuote.Address != w.address {
		return nil, errors.New("wallet reservation mismatch")
	}
	return &payment.CreatePaymentResponse{QRCode: w.address, CryptoQuote: req.CryptoQuote, Currency: w.settlement.Currency}, nil
}
func (*TronWallet) VerifyNotification(context.Context, string, map[string]string) (*payment.PaymentNotification, error) {
	return nil, errors.New("wallet has no inbound callback")
}
func (*TronWallet) QueryOrder(context.Context, string) (*payment.QueryOrderResponse, error) {
	return nil, errors.New("wallet lookup requires a reserved quote")
}

// Validate Base58Check and the TRON prefix, then return the 20-byte address
// used in TVM event logs.
func tronHexAddress(address string) string {
	if len(address) != 34 || address[0] != 'T' {
		return ""
	}
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	var n big.Int
	base := big.NewInt(58)
	for _, r := range address {
		digit := strings.IndexRune(alphabet, r)
		if digit < 0 {
			return ""
		}
		n.Mul(&n, base).Add(&n, big.NewInt(int64(digit)))
	}
	raw := n.Bytes()
	if len(raw) != 25 || raw[0] != 0x41 {
		return ""
	}
	first := sha256.Sum256(raw[:21])
	checksum := sha256.Sum256(first[:])
	if !bytes.Equal(raw[21:], checksum[:4]) {
		return ""
	}
	return hex.EncodeToString(raw[1:21])
}

type tronTransfer struct {
	ID    string `json:"transaction_id"`
	Token struct {
		Address  string `json:"address"`
		Decimals int    `json:"decimals"`
	} `json:"token_info"`
	At    int64  `json:"block_timestamp"`
	From  string `json:"from"`
	To    string `json:"to"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type tronPage struct {
	Success bool           `json:"success"`
	Data    []tronTransfer `json:"data"`
	Meta    struct {
		Fingerprint string `json:"fingerprint"`
	} `json:"meta"`
}

var tronPages cryptoFetchCache[tronPage]

func (w *TronWallet) transferPage(ctx context.Context, params url.Values) (*tronPage, error) {
	endpoint := tronGridBase + "/v1/accounts/" + w.address + "/transactions/trc20?" + params.Encode()
	key := sha256.Sum256([]byte(endpoint + "\x00" + w.headers["TRON-PRO-API-KEY"]))
	return w.index.fetch(ctx, string(key[:]), 15*time.Second, 8*time.Second, func(fetchCtx context.Context) (*tronPage, error) {
		var result tronPage
		if err := w.do(fetchCtx, http.MethodGet, endpoint, nil, w.headers, &result); err != nil {
			return nil, err
		}
		if !result.Success || result.Data == nil || len(result.Data) > 200 {
			return nil, errors.New("TRON transfer lookup unavailable")
		}
		return &result, nil
	})
}

func (w *TronWallet) QueryWalletOrder(ctx context.Context, orderID string, q payment.CryptoQuote, created, expires time.Time) (*payment.QueryOrderResponse, error) {
	amount, err := payment.ParseCryptoDecimal(q.Amount)
	if err != nil || !amount.IsPositive() || amount.Exponent() < -6 || q.Asset != "USDT" || q.Network != "TRC20" || q.Address != w.address || !expires.After(created) {
		return nil, errors.New("invalid wallet order")
	}
	units := amount.Shift(6).String()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// Round out the query window for sharing, never the match window.
	params := url.Values{"only_confirmed": {"true"}, "only_to": {"true"}, "contract_address": {tronUSDT}, "limit": {"200"},
		"min_timestamp": {strconv.FormatInt(created.Truncate(time.Hour).UnixMilli(), 10)},
		"max_timestamp": {strconv.FormatInt(expires.Truncate(time.Hour).Add(time.Hour).UnixMilli(), 10)}}
	for page := 0; page < 5; page++ {
		result, err := w.transferPage(ctx, params)
		if err != nil {
			return nil, err
		}
		for _, tx := range result.Data {
			when := time.UnixMilli(tx.At)
			if tx.To != w.address || tx.From == w.address || tx.Type != "Transfer" || tx.Token.Address != tronUSDT || tx.Token.Decimals != 6 ||
				tx.Value != units || when.Before(created) || when.After(expires) || when.After(time.Now()) || len(tx.ID) != 64 {
				continue
			}
			if _, err := hex.DecodeString(tx.ID); err != nil {
				continue
			}
			if err := w.verifyReceipt(ctx, tx); err != nil {
				return nil, err
			}
			return &payment.QueryOrderResponse{TradeNo: strings.ToLower(tx.ID), Status: payment.ProviderStatusPaid,
				PaidAt: when.UTC().Format(time.RFC3339Nano), Metadata: w.metadata(orderID, q.Amount, q.Address)}, nil
		}
		if result.Meta.Fingerprint == "" {
			return &payment.QueryOrderResponse{Status: payment.ProviderStatusPending}, nil
		}
		if len(result.Meta.Fingerprint) > 2048 || result.Meta.Fingerprint == params.Get("fingerprint") {
			break
		}
		// Never follow arbitrary pagination URLs with a merchant API key.
		params.Set("fingerprint", result.Meta.Fingerprint)
	}
	return nil, errors.New("incomplete TRON transfer search")
}

// Recheck the solidified transaction itself. The account index can include
// approvals and representations of unrelated or unsuccessful calls.
func (w *TronWallet) verifyReceipt(ctx context.Context, tx tronTransfer) error {
	var info struct {
		ID      string `json:"id"`
		Result  string `json:"result"`
		At      int64  `json:"blockTimeStamp"`
		Receipt struct {
			Result string `json:"result"`
		} `json:"receipt"`
		Logs []struct {
			Address string   `json:"address"`
			Topics  []string `json:"topics"`
			Data    string   `json:"data"`
		} `json:"log"`
	}
	body, _ := json.Marshal(map[string]string{"value": tx.ID})
	if err := w.do(ctx, http.MethodPost, tronGridBase+"/walletsolidity/gettransactioninfobyid", body, w.headers, &info); err != nil {
		return err
	}
	if info.ID != tx.ID || info.At != tx.At || info.Receipt.Result != "SUCCESS" || (info.Result != "" && info.Result != "SUCESS" && info.Result != "SUCCESS") {
		return errors.New("TRON transaction not confirmed")
	}
	from, to, contract := tronHexAddress(tx.From), tronHexAddress(w.address), tronHexAddress(tronUSDT)
	value, ok := new(big.Int).SetString(tx.Value, 10)
	if !ok || from == "" || from == to || strings.Trim(from, "0") == "" {
		return errors.New("invalid TRON transfer")
	}
	for _, log := range info.Logs {
		if len(log.Topics) == 3 && strings.EqualFold(log.Address, contract) && strings.EqualFold(log.Topics[0], transferTopic) &&
			strings.EqualFold(log.Topics[1], strings.Repeat("0", 24)+from) && strings.EqualFold(log.Topics[2], strings.Repeat("0", 24)+to) &&
			strings.EqualFold(log.Data, fmt.Sprintf("%064x", value)) {
			return nil
		}
	}
	return errors.New("USDT transfer event not found in confirmed receipt")
}
