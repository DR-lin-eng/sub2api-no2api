package openai

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"sync"
	"testing"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
	"github.com/stretchr/testify/require"
)

func newTestAgentIdentityKey(t *testing.T) (AgentIdentityKey, string) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(privateKey)
	require.NoError(t, err)
	return AgentIdentityKey{
		runtimeID:  "runtime-test",
		privateKey: privateKey,
		taskID:     "task-test",
	}, base64.StdEncoding.EncodeToString(der)
}

func cloneAgentIdentityTestAccount(account *domain.Account) *domain.Account {
	copy := *account
	copy.Credentials = maputil.ShallowCopyMap(account.Credentials)
	return &copy
}

type agentIdentityCredentialsRepo struct {
	ports.AccountRepository
	credentials map[string]any
	account     *domain.Account
	mu          sync.Mutex
}

func (r *agentIdentityCredentialsRepo) GetByID(_ context.Context, _ int64) (*domain.Account, error) {
	return r.account, nil
}

func (r *agentIdentityCredentialsRepo) UpdateCredentials(_ context.Context, _ int64, credentials map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.credentials = credentials
	return nil
}
