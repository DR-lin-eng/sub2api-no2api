package gateway

import (
	"context"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
)

type openAIRequestCurrentCheckKey struct{}

// A session's check must run after asynchronous admission, proof and device
// preparation, immediately before the HTTP port can send the request.
func withOpenAIRequestCurrentCheck(ctx context.Context, check func(context.Context) error) context.Context {
	return context.WithValue(ctx, openAIRequestCurrentCheckKey{}, check)
}

func checkOpenAIRequestCurrent(ctx context.Context) error {
	if check, ok := ctx.Value(openAIRequestCurrentCheckKey{}).(func(context.Context) error); ok {
		return check(ctx)
	}
	return nil
}

func (s *chatGPTImageSession) assertCurrent(ctx context.Context) error {
	if err := checkOpenAIDispatch(ctx); err != nil {
		return err
	}
	current := s.account
	if s.gateway.accountRepo != nil && !s.account.IsShadow() {
		var err error
		current, err = s.gateway.accountRepo.GetByID(ctx, s.account.ID)
		if stopped := checkOpenAIDispatch(ctx); stopped != nil {
			return stopped
		}
		if err != nil {
			return err
		}
	}
	if current == nil {
		return openaiupstream.NewOpenAIOAuthPrincipalChangedError()
	}
	owner, err := gatewayprotocol.ResolveCredentialAccount(ctx, s.gateway.accountRepo, current)
	if stopped := checkOpenAIDispatch(ctx); stopped != nil {
		return stopped
	}
	if err != nil {
		return err
	}
	if owner == nil || !owner.IsOpenAIOAuth() {
		return openaiupstream.NewOpenAIOAuthPrincipalChangedError()
	}
	if err := openaiupstream.ValidateOpenAIOAuthRefreshPrincipal(s.credential, owner); err != nil {
		return err
	}
	if err := openaiupstream.ValidateOpenAIOAuthRequestPrincipal(owner, s.token); err != nil {
		return err
	}
	return checkOpenAIDispatch(ctx)
}
