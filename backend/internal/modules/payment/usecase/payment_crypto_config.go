package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/ent/paymentproviderinstance"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment/provider"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// The public checkout projection deliberately omits credentials and wallet
// addresses. The latter are only shown on an actual user's reserved order.
type CryptoMethodInfo struct {
	Asset     string   `json:"asset"`
	Network   string   `json:"network"`
	FixedRate string   `json:"fixed_rate,omitempty"`
	FeeRate   *float64 `json:"fee_rate,omitempty"`
}

func cryptoConfigKeyAllowed(providerKey, key string) bool {
	switch key {
	case "currency", "fixedRate", "feeRate":
		return true
	case "uid", "asset":
		return payment.IsExchange(providerKey)
	case "passphrase", "region":
		return providerKey == payment.TypeOKX
	case "address":
		return providerKey == payment.TypeCrypto || providerKey == payment.TypeBEpusdt
	case "notifyUrl", "returnUrl":
		return providerKey == payment.TypeBinancePay || providerKey == payment.TypeBEpusdt
	case "tronGridKey":
		return providerKey == payment.TypeCrypto
	case "apiBase", "apiToken", "tradeType":
		return providerKey == payment.TypeBEpusdt
	case "apiKey", "secretKey":
		return providerKey == payment.TypeBinancePay || payment.IsExchange(providerKey)
	}
	return false
}

func (s *PaymentConfigService) cryptoProviderTypes(ctx context.Context, id int64, key string, cfg map[string]string, types []string, enabled, refund bool) ([]string, error) {
	if refund {
		return nil, infraerrors.BadRequest("REFUND_DISABLED", "automatic cryptocurrency refunds are not supported")
	}
	for k := range cfg {
		if !cryptoConfigKeyAllowed(key, k) {
			return nil, infraerrors.BadRequest("INVALID_CRYPTO_CONFIG", "unsupported cryptocurrency configuration field")
		}
	}
	settings, err := payment.CryptoSettings(key, cfg)
	if err != nil {
		return nil, infraerrors.BadRequest("INVALID_CRYPTO_CONFIG", err.Error())
	}
	if types != nil && (len(types) != 1 || types[0] != settings.Method) {
		return nil, infraerrors.BadRequest("INVALID_CRYPTO_CONFIG", "payment type does not match the configured network")
	}
	if enabled {
		others, err := s.cryptoInstances(ctx, settings.Method, id)
		if err != nil {
			return nil, err
		}
		if len(others) > 0 {
			other, err := s.aggregateCryptoSettings(settings.Method, others)
			if err != nil || settings != other {
				return nil, cryptoSettingsConflict()
			}
		}
	}
	if enabled && payment.IsExchange(key) {
		if err := verifyExchangeAccount(ctx, key, cfg); err != nil {
			return nil, err
		}
	}
	return []string{settings.Method}, nil
}

func cryptoSettingsConflict() error {
	return infraerrors.Conflict("CRYPTO_METHOD_CONFLICT", "enabled providers for this network must agree on settlement currency, exchange rate and fee")
}

func (s *PaymentConfigService) cryptoInstances(ctx context.Context, method string, exclude int64) ([]*dbent.PaymentProviderInstance, error) {
	return s.entClient.PaymentProviderInstance.Query().Where(
		paymentproviderinstance.EnabledEQ(true), paymentproviderinstance.IDNEQ(exclude),
		paymentproviderinstance.SupportedTypesEQ(method),
	).All(ctx)
}

func (s *PaymentConfigService) aggregateCryptoSettings(method string, instances []*dbent.PaymentProviderInstance) (payment.CryptoSettlement, error) {
	var result payment.CryptoSettlement
	if len(instances) == 0 {
		return result, errors.New("cryptocurrency method unavailable")
	}
	for i, inst := range instances {
		cfg, err := s.decryptInstanceConfig(inst)
		if err != nil {
			return result, err
		}
		settings, err := payment.CryptoSettings(inst.ProviderKey, cfg)
		if err != nil || settings.Method != method || inst.SupportedTypes != method || (i > 0 && settings != result) {
			return result, cryptoSettingsConflict()
		}
		result = settings
	}
	return result, nil
}

func (s *PaymentConfigService) decorateCryptoMethod(ml *MethodLimits, instances []*dbent.PaymentProviderInstance) bool {
	if !payment.IsCryptoMethod(ml.PaymentType) {
		return true
	}
	settings, err := s.aggregateCryptoSettings(ml.PaymentType, instances)
	if err != nil {
		return false
	}
	ml.Crypto = &CryptoMethodInfo{Asset: settings.Asset, Network: settings.Network, FixedRate: settings.FixedRate}
	if settings.FeeRate != "" {
		rate, _ := strconv.ParseFloat(settings.FeeRate, 64)
		ml.FeeRate = rate
		ml.Crypto.FeeRate = &rate
	}
	ml.DisplayName = settings.DisplayName()
	return true
}

// Resolve the fee before provider admission. In particular an explicit 0%
// overrides the global rate, and never gets added to it a second time.
func (s *PaymentConfigService) cryptoCheckout(ctx context.Context, method string, globalFee float64) (payment.CryptoSettlement, float64, error) {
	instances, err := s.cryptoInstances(ctx, method, 0)
	if err != nil {
		return payment.CryptoSettlement{}, 0, err
	}
	if len(instances) == 0 {
		return payment.CryptoSettlement{}, 0, infraerrors.ServiceUnavailable("NO_AVAILABLE_INSTANCE", "cryptocurrency method unavailable")
	}
	settings, err := s.aggregateCryptoSettings(method, instances)
	if err != nil {
		return settings, 0, cryptoSettingsConflict()
	}
	if settings.FeeRate != "" {
		globalFee, _ = strconv.ParseFloat(settings.FeeRate, 64)
	}
	return settings, globalFee, nil
}

func verifyExchangeAccount(ctx context.Context, key string, cfg map[string]string) error {
	ex, err := provider.NewExchange(key, "_verify_", cfg)
	if err != nil {
		return infraerrors.BadRequest("INVALID_CRYPTO_CONFIG", err.Error())
	}
	if err := ex.CheckAccount(ctx); err != nil {
		return infraerrors.ServiceUnavailable("CRYPTO_ACCOUNT_UNVERIFIED", "exchange account could not be verified")
	}
	return nil
}

// The existing budget lookup treats a missing method key as unlimited.
// Reject stale limits when an API client switches an instance to another asset.
func validateCryptoLimits(raw, method string) error {
	if raw == "" {
		return nil
	}
	var limits payment.InstanceLimits
	if json.Unmarshal([]byte(raw), &limits) != nil {
		return infraerrors.BadRequest("INVALID_CRYPTO_CONFIG", "invalid cryptocurrency limits")
	}
	for key, limit := range limits {
		if key != method || limit.SingleMin < 0 || limit.SingleMax < 0 || limit.DailyLimit < 0 || (limit.SingleMax > 0 && limit.SingleMin > limit.SingleMax) {
			return infraerrors.BadRequest("INVALID_CRYPTO_CONFIG", "invalid limits for the configured asset and network")
		}
	}
	return nil
}
