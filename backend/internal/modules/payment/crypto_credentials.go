package payment

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
)

// Older nodes decrypt the outer config and return every field of an unknown
// provider in the admin list. Keep that wire format readable, but protect the
// whole new configuration inside it. Bind the inner key to the provider type.
const sealedCollectionConfig = "_sealed_payment_v1"

func collectionKey(key []byte, providerKey string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("sub2api/payment/collection/v1/" + providerKey))
	return mac.Sum(nil)
}

func EncodeInstanceConfig(providerKey, raw string, key []byte) (string, error) {
	if IsCryptoProvider(providerKey) {
		if len(key) != AES256KeySize {
			return "", errors.New("invalid merchant configuration key")
		}
		protected, err := Encrypt(raw, collectionKey(key, providerKey))
		if err != nil {
			return "", err
		}
		envelope, err := json.Marshal(map[string]string{sealedCollectionConfig: protected})
		if err != nil {
			return "", err
		}
		raw = string(envelope)
	}
	return Encrypt(raw, key)
}

func DecodeInstanceConfig(providerKey, stored string, key []byte) (map[string]string, error) {
	cfg, err := DecodeProviderConfig(stored, key)
	if err != nil || !IsCryptoProvider(providerKey) {
		return cfg, err
	}
	protected, ok := cfg[sealedCollectionConfig]
	if !ok {
		return cfg, nil
	}
	if len(cfg) != 1 || len(key) != AES256KeySize {
		return nil, errors.New("invalid merchant configuration envelope")
	}
	raw, err := Decrypt(protected, collectionKey(key, providerKey))
	if err != nil {
		return nil, errors.New("merchant configuration cannot be decrypted")
	}
	var result map[string]string
	if json.Unmarshal([]byte(raw), &result) != nil {
		return nil, errors.New("invalid merchant configuration")
	}
	return result, nil
}
