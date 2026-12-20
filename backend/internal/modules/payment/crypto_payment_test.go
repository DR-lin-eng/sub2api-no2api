package payment

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCryptoSettings(t *testing.T) {
	for _, k := range []string{TypeCrypto, TypeBEpusdt, TypeBinancePay, TypeBinance, TypeOKX} {
		s, err := CryptoSettings(k, nil)
		require.NoError(t, err)
		require.Equal(t, "CNY", s.Currency)
		require.Equal(t, "USDT", s.Asset)
		require.Empty(t, s.FixedRate)
		require.Empty(t, s.FeeRate)
		require.True(t, IsCryptoMethod(s.Method))
		s, err = CryptoSettings(k, map[string]string{"currency": "usd", "feeRate": "0", "fixedRate": "1.05000"})
		require.NoError(t, err)
		require.Equal(t, "USD", s.Currency)
		require.Equal(t, "1.05", s.FixedRate)
		require.Equal(t, "0", s.FeeRate)
	}
	for _, pair := range []string{"usdt.solana", "usdc.base", "usdt.bep20", "usdt.erc20", "usdc.polygon", "tron.trx", "bsc.bnb", "ethereum.eth"} {
		s, err := CryptoSettings(TypeBEpusdt, map[string]string{"tradeType": pair})
		require.NoError(t, err)
		require.True(t, IsCryptoMethod(s.Method))
		require.NotEmpty(t, s.Asset)
		require.NotEmpty(t, s.Network)
	}
	for _, cfg := range []map[string]string{
		{"tradeType": "usdc.plasma"}, {"tradeType": "usdt.base"}, {"tradeType": "btc.unknown"}, {"tradeType": "usdt.bep20&other=foo"},
		{"feeRate": "100.01"}, {"feeRate": "0.001"}, {"fixedRate": "-1"}, {"fixedRate": "0"}, {"fixedRate": "1e3000"}, {"fixedRate": "0.0000000000001"}, {"currency": "USDT"}, {"currency": "EUR"},
	} {
		_, err := CryptoSettings(TypeBEpusdt, cfg)
		require.Error(t, err)
	}
	for _, method := range []string{"crypto_", "crypto_unknown", "crypto_usdt.trc20", "crypto", "bepusdt", "usdt_trc20", "alipay", "card"} {
		require.False(t, IsCryptoMethod(method), method)
	}
}

func TestCryptoAmountRoundsInAssetUnits(t *testing.T) {
	for _, tc := range []struct {
		fiat, rate, want string
		precision        int32
	}{
		{"10.50", "7", "1.5", 6}, {"1", "3", "0.333334", 6}, {"1", "3", "0.33333334", 8},
		{"12.00", "11.999999999999999999", "1.00000001", 8},
		{"1", "0.000001", "1000000", 6}, {"999999.99", "1.00", "999999.99", 6},
	} {
		got, err := CryptoAmount(tc.fiat, tc.rate, tc.precision)
		require.NoError(t, err)
		require.Equal(t, tc.want, got)
	}
	for _, invalid := range []string{"0", "-1", "", ".", "1e3", "NaN", "Inf", "0.000000000000000000000000001", "9999999999999999999999999999"} {
		_, err := CryptoAmount("1", invalid, 6)
		require.Error(t, err, invalid)
	}
}
