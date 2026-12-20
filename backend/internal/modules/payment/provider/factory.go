package provider

import (
	"fmt"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
)

// CreateProvider creates a Provider from a provider key, instance ID and decrypted config.
func CreateProvider(providerKey string, instanceID string, config map[string]string) (payment.Provider, error) {
	switch providerKey {
	case payment.TypeBinance, payment.TypeOKX:
		return NewExchange(providerKey, instanceID, config)
	case payment.TypeCrypto:
		return NewTronWallet(instanceID, config)
	case payment.TypeBEpusdt:
		return NewBEpusdt(instanceID, config)
	case payment.TypeBinancePay:
		return NewBinancePay(instanceID, config)
	case payment.TypeEasyPay:
		return NewEasyPay(instanceID, config)
	case payment.TypeAlipay:
		return NewAlipay(instanceID, config)
	case payment.TypeWxpay:
		return NewWxpay(instanceID, config)
	case payment.TypeStripe:
		return NewStripe(instanceID, config)
	case payment.TypeAirwallex:
		return NewAirwallex(instanceID, config)
	default:
		return nil, fmt.Errorf("unknown provider key: %s", providerKey)
	}
}
