package gateway

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
)

const multimodalVideoOwnerLookupTimeout = 2 * time.Second

// ResolveMultimodalVideoTaskOwner resolves only a task already owned by this
// authenticated key and group. Composite lookups have no model to route by.
// A persisted hold is the authority in balance mode; subscription/simple modes
// retain the owner-scoped sticky binding used when the task was submitted.
func (s *OpenAIGatewayService) ResolveMultimodalVideoTaskOwner(ctx context.Context, apiKey *domain.APIKey, requestID string) (int64, error) {
	requestID = strings.TrimSpace(requestID)
	if s == nil || apiKey == nil || apiKey.UserID <= 0 || apiKey.ID <= 0 ||
		apiKey.GroupID == nil || apiKey.Group == nil || apiKey.Group.ID != *apiKey.GroupID ||
		requestID == "" || len(requestID) > 255 {
		return 0, nil
	}
	if apiKey.Group.Platform != domain.PlatformComposite && apiKey.Group.Platform != domain.PlatformMultimodal {
		return 0, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	lookupCtx, cancel := context.WithTimeout(ctx, multimodalVideoOwnerLookupTimeout)
	defer cancel()
	if s.MultimodalVideoBalanceHoldEnabled(apiKey) {
		record, err := s.lookupMultimodalVideoBalance(lookupCtx, requestID)
		if err != nil {
			return 0, err
		}
		if record == nil || record.UserID != apiKey.UserID || record.APIKeyID != apiKey.ID ||
			record.GroupID != *apiKey.GroupID || record.AccountID <= 0 ||
			(record.Status != appbilling.BalanceHoldStatusPending && record.Status != appbilling.BalanceHoldStatusSettled) {
			return 0, nil
		}
		return record.AccountID, nil
	}
	accountID, err := s.ResolveMultimodalMediaVideoRequestAccount(lookupCtx, apiKey.GroupID, requestID, apiKey.UserID, apiKey.ID)
	if errors.Is(err, ErrStickySessionNotFound) {
		return 0, nil
	}
	return accountID, err
}

// Composite and native submissions without a PostgreSQL hold need an
// owner-scoped cache binding before the public task can be delivered.
func (s *OpenAIGatewayService) bindMultimodalVideoOwnerBeforeDelivery(ctx context.Context, c *gin.Context, account *domain.Account, responseBody []byte, native bool) error {
	apiKey := gatewayprotocol.GetAPIKeyFromContext(c)
	if !native && (apiKey == nil || apiKey.Group == nil || apiKey.Group.Platform != domain.PlatformComposite) {
		return nil
	}
	requestID := grokupstream.ExtractGrokMediaVideoRequestID(responseBody)
	if apiKey == nil || apiKey.GroupID == nil || account == nil || requestID == "" {
		return appbilling.ErrBalanceHoldFailed.WithCause(fmt.Errorf("multimodal video response has no recoverable owner"))
	}
	if err := s.BindMultimodalMediaVideoRequestAccount(ctx, apiKey.GroupID, requestID, apiKey.UserID, apiKey.ID, account.ID); err != nil {
		return appbilling.ErrBalanceHoldFailed.WithCause(err)
	}
	return nil
}
