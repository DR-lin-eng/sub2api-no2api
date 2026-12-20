package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Crypto orders retain the ordinary fiat ledger and provider budgets. Asset
// quantities and rates never pass through the three-decimal fiat column.
type CryptoQuote struct {
	Asset      string    `json:"asset"`
	Network    string    `json:"network"`
	Amount     string    `json:"amount"`
	Rate       string    `json:"rate"`
	RateSource string    `json:"rate_source"`
	RateTime   time.Time `json:"rate_time"`
	Address    string    `json:"address,omitempty"`
	ReceiverID string    `json:"receiver_id,omitempty"`
}

// Direct wallet and exchange transfers have no external merchant order. Look them up by the
// reserved address, exact base units and the original payment window.
type WalletOrderQuerier interface {
	QueryWalletOrder(context.Context, string, CryptoQuote, time.Time, time.Time) (*QueryOrderResponse, error)
}

const (
	TRC20Method    = "crypto_usdt_trc20"
	CoinLoreSource = "coinlore"
	FixedSource    = "fixed"
)

type CryptoSettlement struct {
	Method    string
	Asset     string
	Network   string
	TradeType string
	Currency  string
	FixedRate string
	FeeRate   string
}

func IsCryptoProvider(key string) bool {
	return IsDirectTransfer(key) || key == TypeBEpusdt || key == TypeBinancePay
}

func IsExchange(key string) bool {
	return key == TypeBinance || key == TypeOKX
}

func IsDirectTransfer(key string) bool {
	return key == TypeCrypto || IsExchange(key)
}

func IsCryptoMethod(method string) bool {
	switch method {
	case TypeBinancePay, "crypto_binance_usdt", "crypto_binance_usdc", "crypto_okx_usdt", "crypto_okx_usdc":
		return true
	}
	if !strings.HasPrefix(method, "crypto_") || len(method) > 30 {
		return false
	}
	trade := strings.ReplaceAll(strings.TrimPrefix(method, "crypto_"), "_", ".")
	cfg, err := CryptoSettings(TypeBEpusdt, map[string]string{"tradeType": trade})
	return err == nil && cfg.Method == method
}

func (s CryptoSettlement) DisplayName() string {
	if s.Method == TypeBinancePay {
		return "Binance Pay"
	}
	return s.Asset + " · " + s.Network
}

// Each gateway instance represents one asset/network, so the customer can
// choose it before creating an order and a fixed price never spans assets.
var bepNetworks = map[string]string{
	"trc20": "TRC20", "erc20": "ERC20", "bep20": "BEP20", "polygon": "Polygon",
	"solana": "Solana", "aptos": "Aptos", "xlayer": "X Layer", "arbitrum": "Arbitrum",
	"base": "Base", "plasma": "Plasma", "ton": "TON",
}

func CryptoSettings(key string, cfg map[string]string) (CryptoSettlement, error) {
	s := CryptoSettlement{Asset: "USDT", Network: "TRC20", TradeType: "usdt.trc20", Method: TRC20Method}
	var err error
	s.Currency, err = NormalizePaymentCurrency(cfg["currency"])
	if err != nil || (s.Currency != "CNY" && s.Currency != "USD") {
		return s, errors.New("crypto currency must be CNY or USD")
	}
	switch key {
	case TypeCrypto:
	case TypeBinance, TypeOKX:
		if asset := strings.ToUpper(strings.TrimSpace(cfg["asset"])); asset != "" {
			s.Asset = asset
		}
		if s.Asset != "USDT" && s.Asset != "USDC" {
			return s, errors.New("exchange asset must be USDT or USDC")
		}
		s.Network = "Binance"
		if key == TypeOKX {
			s.Network = "OKX"
		}
		s.Method = "crypto_" + key + "_" + strings.ToLower(s.Asset)
		s.TradeType = ""
	case TypeBinancePay:
		s.Method, s.Network, s.TradeType = TypeBinancePay, "Binance Pay", ""
	case TypeBEpusdt:
		if trade := strings.TrimSpace(cfg["tradeType"]); trade != "" {
			s.TradeType = trade
		}
		switch s.TradeType {
		case "tron.trx":
			s.Asset, s.Network = "TRX", "TRON"
		case "ethereum.eth":
			s.Asset, s.Network = "ETH", "Ethereum"
		case "bsc.bnb":
			s.Asset, s.Network = "BNB", "BSC"
		default:
			coin, network, _ := strings.Cut(s.TradeType, ".")
			if (coin != "usdt" && coin != "usdc") || bepNetworks[network] == "" ||
				(coin == "usdc" && (network == "plasma" || network == "ton")) || (coin == "usdt" && network == "base") {
				return s, errors.New("unsupported BEpusdt trade type")
			}
			s.Asset, s.Network = strings.ToUpper(coin), bepNetworks[network]
		}
		s.Method = "crypto_" + strings.ReplaceAll(s.TradeType, ".", "_")
	default:
		return s, errors.New("unknown cryptocurrency provider")
	}
	if raw := strings.TrimSpace(cfg["fixedRate"]); raw != "" {
		rate, err := ParseCryptoDecimal(raw)
		if err != nil || !rate.IsPositive() || rate.Exponent() < -12 {
			return s, errors.New("fixedRate must be positive with up to 12 decimals")
		}
		s.FixedRate = rate.String()
	}
	if raw := strings.TrimSpace(cfg["feeRate"]); raw != "" {
		fee, err := ParseCryptoDecimal(raw)
		if err != nil || fee.Exponent() < -2 || fee.GreaterThan(decimal.NewFromInt(100)) {
			return s, errors.New("feeRate must be between 0 and 100 with up to 2 decimals")
		}
		s.FeeRate = fee.String()
	}
	return s, nil
}

var cryptoDecimalPattern = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,24})?$`)

// Bound both size and scale before doing arithmetic on remote values.
func ParseCryptoDecimal(raw string) (decimal.Decimal, error) {
	if !cryptoDecimalPattern.MatchString(raw) {
		return decimal.Zero, errors.New("invalid cryptocurrency decimal")
	}
	return decimal.NewFromString(raw)
}

// CryptoAmount rounds up once, without Div's intermediate precision loss.
func CryptoAmount(fiat, rate string, precision int32) (string, error) {
	a, err := ParseCryptoDecimal(fiat)
	if err != nil || !a.IsPositive() {
		return "", errors.New("invalid checkout amount")
	}
	r, err := ParseCryptoDecimal(rate)
	if err != nil || !r.IsPositive() || precision < 0 || precision > 18 {
		return "", errors.New("invalid conversion rate")
	}
	quantity, rem := a.QuoRem(r, precision)
	if rem.IsPositive() {
		quantity = quantity.Add(decimal.New(1, -precision))
	}
	amount := quantity.String()
	if _, err := ParseCryptoDecimal(amount); err != nil {
		return "", err
	}
	return amount, nil
}

// Pin the non-secret identity of the original merchant as well as the
// instance ID. Key rotation must not rebind a cancelled order to a new payee.
func CryptoMerchantIdentity(key string, cfg map[string]string) string {
	identity := strings.TrimSpace(cfg["address"])
	switch key {
	case TypeBinancePay:
		identity = cfg["apiKey"]
	case TypeBinance, TypeOKX:
		identity = cfg["uid"]
		if region := cfg["region"]; region != "" && region != "global" {
			identity = region + ":" + identity
		}
	case TypeBEpusdt:
		identity = strings.TrimRight(cfg["apiBase"], "/")
	}
	digest := sha256.Sum256([]byte(key + "\x00" + identity))
	return hex.EncodeToString(digest[:])
}
