package gateway

import (
	"net/http"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
)

// SetTLSFingerprintProfileService attaches the shared account Profile resolver
// after construction. Keeping this as a setter preserves the existing public
// constructor used by focused service tests while allowing Wire to provide the
// transport profile service in production.
func (s *OpenAIGatewayService) SetTLSFingerprintProfileService(profileService GatewayTLSProfileResolver) {
	if s != nil {
		s.tlsFPProfileService = nilcontract.Normalize[GatewayTLSProfileResolver](profileService)
	}
}

func (s *OpenAIGatewayService) resolveTLSProfile(account *domain.Account) *tlsfingerprint.Profile {
	if s == nil || s.tlsFPProfileService == nil {
		return nil
	}
	return ResolveGatewayTLSProfile(s.tlsFPProfileService, account)
}

// doAccountHTTPUpstream sends an OpenAI gateway request with the profile
// resolved for the selected account. Keeping this at the service boundary
// covers auxiliary paths (images, embeddings, live bridge, search and probes)
// that do not use the main Responses request builder.
func (s *OpenAIGatewayService) doAccountHTTPUpstream(
	req *http.Request,
	proxyURL string,
	account *domain.Account,
) (*http.Response, error) {
	oauth := req != nil && account != nil && account.IsOpenAIOAuth()
	if oauth {
		if err := checkOpenAIDispatch(req.Context()); err != nil {
			return nil, err
		}
	}
	if req != nil {
		req = req.Clone(req.Context())
		s.applyOpenAILocationHeader(req.Context(), req.Header, account)
	}
	if req != nil {
		req = req.WithContext(accounttransport.WithHTTPUpstreamTLSProfile(req.Context(), s.resolveTLSProfile(account)))
	}
	if openaiupstream.IsOpenAIOAuthGatewayModelRequest(req, account) {
		if err := s.AdmitOpenAIOAuthGatewayModelRequest(req.Context(), account); err != nil {
			return nil, err
		}
	}
	if oauth {
		if err := checkOpenAIDispatch(req.Context()); err != nil {
			return nil, err
		}
		// Cloning the headers avoids races with the keepalive goroutine and
		// preserves the same original request for a bounded recovery retry.
		req = req.Clone(req.Context())
		proofCtx, err := s.prepareOpenAIOAuthProof(req.Context(), account, req.URL.String(), req.Header)
		if err != nil {
			return nil, err
		}
		req = req.WithContext(proofCtx)
		owner, err := gatewayprotocol.ResolveCredentialAccount(req.Context(), s.accountRepo, account)
		if err != nil {
			return nil, err
		}
		if err := s.attachDesktopDeviceCheck(req, account, owner); err != nil {
			return nil, err
		}
	}
	if req != nil {
		if err := checkOpenAIRequestCurrent(req.Context()); err != nil {
			return nil, err
		}
	}
	if oauth {
		if err := checkOpenAIDispatch(req.Context()); err != nil {
			return nil, err
		}
	}
	if openaiupstream.IsOpenAIUsageModelCall(req, account) {
		s.notifyOpenAIUsageActivity(account)
	}
	resp, err := accounttransport.DoAccountHTTPUpstream(s.httpUpstream, req, proxyURL, account)
	if req != nil && resp != nil {
		s.captureIntegrityState(req.Context(), resp.Header)
	}
	return resp, err
}
