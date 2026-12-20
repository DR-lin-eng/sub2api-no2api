package sitemigration

import (
	"bytes"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/payment"
	"github.com/stretchr/testify/require"
)

func TestCryptoProviderPortableCredentials(t *testing.T) {
	source, target := bytes.Repeat([]byte{3}, 32), bytes.Repeat([]byte{8}, 32)
	stored, err := payment.EncodeInstanceConfig(payment.TypeOKX, `{"uid":"123","apiKey":"fixture","passphrase":"testing"}`, source)
	require.NoError(t, err)
	r := row{}
	r.set("provider_key", payment.TypeOKX)
	r.set("config", stored)
	require.NoError(t, portableSecrets("payment_provider_instances", r, source, true))
	require.NoError(t, portableSecrets("payment_provider_instances", r, target, false))
	encrypted := r.str("config")
	originalReader, err := payment.DecodeProviderConfig(encrypted, target)
	require.NoError(t, err)
	require.NotContains(t, originalReader, "apiKey")
	require.NotContains(t, originalReader, "passphrase")
	decoded, err := payment.DecodeInstanceConfig(payment.TypeOKX, encrypted, target)
	require.NoError(t, err)
	require.Equal(t, "testing", decoded["passphrase"])
	_, err = payment.DecodeInstanceConfig(payment.TypeBinance, encrypted, target)
	require.Error(t, err)
	_, err = payment.DecodeInstanceConfig(payment.TypeOKX, encrypted, source)
	require.Error(t, err)
}
