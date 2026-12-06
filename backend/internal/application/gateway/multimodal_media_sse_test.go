//go:build unit

package gateway

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/mediaprotocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestForwardMultimodalMediaImageSSERejectsUnpricedOutputBeforeDelivery(t *testing.T) {
	for _, stream := range []bool{false, true} {
		body := []byte(`{"model":"seedream","stream":` + strconv.FormatBool(stream) + `}`)
		wire := "data: {\"data\":[{\"b64_json\":\"unpriced-image\",\"size\":\"3840x2160\"}],\"error\":null}\n\n"
		svc, c, recorder, _, account := multimodalImageForwardFixture(t, body, "application/json", strings.NewReader(wire))
		price := 0.01
		group := &domain.Group{ID: 12, Platform: domain.PlatformMultimodal, ModelPricing: []domain.ChannelModelPricing{{
			Models: []string{"seedream"}, BillingMode: domain.BillingModeImage,
			Intervals: []domain.PricingInterval{{TierLabel: domain.ImageBillingSize1K, PerRequestPrice: &price}},
		}}}
		group.CompileModelPricingIndex()
		c.Set("api_key", &domain.APIKey{ID: 2, UserID: 3, GroupID: &group.ID, Group: group})
		svc.billingService = nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(&config.Config{}, nil))
		svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](appbilling.NewModelPricingResolver(nil, gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService)))
		_, err := svc.ForwardMultimodalMedia(context.Background(), c, account, mediaprotocol.ImageGenerate, "", body, "application/json", nil)
		require.ErrorIs(t, err, appbilling.ErrImagePriceNotConfigured)
		require.NotContains(t, recorder.Body.String(), "unpriced-image")
	}
}

func multimodalImageForwardFixture(t *testing.T, request []byte, contentType string, response io.Reader) (*OpenAIGatewayService, *gin.Context, *httptest.ResponseRecorder, *testutil.HttpUpstreamRecorder, *domain.Account) {
	t.Helper()

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", bytes.NewReader(request))
	c.Request.Header.Set("Content-Type", contentType)
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}, "X-Request-Id": {"req-multimodal"}},
		Body:       io.NopCloser(response),
	}}
	account := &domain.Account{ID: 17, Platform: domain.PlatformMultimodal, Type: domain.AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "fixture-key", "base_url": "https://media.example/v1"}}
	return &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}, c, recorder, upstream, account
}
