package provider

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
)

// CoinLore v2 returns decimal strings in the requested fiat units. Request a
// fixed, bounded set, independent of checkout traffic, order size or user ID.
const coinLoreURL = "https://api.coinlore.net/api/v2/price/?ids=518,33285,80,2713,2710&vs=usd,cny"

var coinLoreIDs = map[string]string{"USDT": "518", "USDC": "33285", "ETH": "80", "TRX": "2713", "BNB": "2710"}

type coinLorePrices struct {
	Data map[string]struct {
		ID     string            `json:"id"`
		Symbol string            `json:"symbol"`
		Prices map[string]string `json:"prices"`
	} `json:"data"`
	Meta struct {
		SyncedAt time.Time `json:"synced_at"`
	} `json:"meta"`
}

func (p *coinLorePrices) rate(asset, fiat string, now time.Time) (string, error) {
	id := coinLoreIDs[asset]
	coin := p.Data[id]
	age := now.Sub(p.Meta.SyncedAt)
	if id == "" || coin.ID != id || coin.Symbol != asset || age > 5*time.Minute || age < -time.Minute {
		return "", errors.New("missing or stale CoinLore price")
	}
	price, err := payment.ParseCryptoDecimal(coin.Prices[fiat])
	if err != nil || !price.IsPositive() {
		return "", errors.New("invalid CoinLore price")
	}
	return price.String(), nil
}

var livePrices cryptoFetchCache[coinLorePrices]

func loadCoinLore(ctx context.Context) (*coinLorePrices, error) {
	client, err := newCryptoHTTP(false)
	if err != nil {
		return nil, err
	}
	var p coinLorePrices
	if err := client.do(ctx, http.MethodGet, coinLoreURL, nil, nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// QuoteCrypto is called before taking database locks. Missing prices fail
// closed. A configured fixed rate never contacts CoinLore.
func QuoteCrypto(ctx context.Context, settings payment.CryptoSettlement, fiatAmount string) (*payment.CryptoQuote, error) {
	q := &payment.CryptoQuote{Asset: settings.Asset, Network: settings.Network, Rate: settings.FixedRate, RateTime: time.Now().UTC(), RateSource: payment.FixedSource}
	if q.Rate == "" {
		prices, err := livePrices.fetch(ctx, "v2", time.Minute, 5*time.Second, loadCoinLore)
		if err != nil {
			return nil, err
		}
		q.Rate, err = prices.rate(settings.Asset, settings.Currency, time.Now())
		if err != nil {
			return nil, err
		}
		q.RateSource = payment.CoinLoreSource
		q.RateTime = prices.Meta.SyncedAt
	}
	precision := int32(8)
	if settings.Method == payment.TRC20Method || settings.Network == "Binance" || settings.Network == "OKX" {
		precision = 6
	}
	amount, err := payment.CryptoAmount(fiatAmount, q.Rate, precision)
	if err != nil {
		return nil, err
	}
	q.Amount = amount
	return q, nil
}
