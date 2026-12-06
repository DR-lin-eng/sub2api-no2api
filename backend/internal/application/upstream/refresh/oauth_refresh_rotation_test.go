//go:build unit

package refresh

import (
	"context"
	"reflect"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/maputil"
)

func (r *refreshAPIAccountRepo) UpdateOpenAIOAuthCredentialsIfUnchanged(
	ctx context.Context,
	id int64,
	expectedCredentials map[string]any,
	expectedProxyID *int64,
	credentials map[string]any,
) (bool, error) {
	r.openAISuccessCASCalls++
	r.openAIPersistCtxErr = ctx.Err()
	r.openAIPersistDeadline, _ = ctx.Deadline()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	r.lastExpectedCredentials = maputil.ShallowCopyMap(expectedCredentials)
	r.lastExpectedProxyID = expectedProxyID
	if r.beforeSuccessCAS != nil {
		r.beforeSuccessCAS(r)
	}
	if r.updateErr != nil {
		return false, r.updateErr
	}
	if r.account == nil || r.account.ID != id || r.account.Platform != domain.PlatformOpenAI ||
		r.account.Type != domain.AccountTypeOAuth || r.account.IsCredentialShadow() ||
		!reflect.DeepEqual(r.account.Credentials, expectedCredentials) ||
		!reflect.DeepEqual(r.account.ProxyID, expectedProxyID) {
		return false, nil
	}
	r.updateCalls++
	r.updateCredentialsCalls++
	r.account.Credentials = maputil.ShallowCopyMap(credentials)
	return true, nil
}
