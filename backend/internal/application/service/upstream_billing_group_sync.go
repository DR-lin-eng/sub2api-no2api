package service

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/tidwall/gjson"
)

// UpstreamBillingGroupSyncEnabledExtraKey lets a successful probe copy the upstream
// group's display name and description into accounts.name / accounts.notes.
const UpstreamBillingGroupSyncEnabledExtraKey = "upstream_billing_group_sync_enabled"

// accounts.name is VARCHAR(100) with an Ent byte-length validator.
const upstreamBillingGroupNameMaxBytes = 100

var (
	ErrUpstreamBillingGroupSyncRequiresProbe = infraerrors.BadRequest(
		"UPSTREAM_BILLING_GROUP_SYNC_REQUIRES_PROBE",
		"upstream group sync requires upstream billing probe",
	)
	ErrUpstreamGroupPreviewFailed = infraerrors.New(
		http.StatusBadGateway, "UPSTREAM_GROUP_PREVIEW_FAILED", "could not read group information from the upstream",
	)
	ErrUpstreamGroupPreviewInvalid = infraerrors.New(
		http.StatusBadGateway, "UPSTREAM_GROUP_PREVIEW_INVALID", "invalid upstream billing response",
	)
)

// BillingGroupInfo contains the display text for the group bound to an API key.
type BillingGroupInfo struct {
	Name        string `json:"group_name"`
	Description string `json:"group_description"`
}

type upstreamBillingReply struct {
	body       []byte
	status     int
	retryAfter time.Duration
}

func upstreamBillingGroupSyncEnabled(account *Account) bool {
	if !upstreamBillingProbeEnabled(account) {
		return false
	}
	enabled, _ := account.Extra[UpstreamBillingGroupSyncEnabledExtraKey].(bool)
	return enabled
}

// upstreamBillingGroupInfo validates each remote text field independently. Text that
// PostgreSQL or the Ent validator would reject is dropped so it cannot fail the
// snapshot UPDATE and turn every scheduler tick into a retry.
func upstreamBillingGroupInfo(body []byte) BillingGroupInfo {
	text := func(key string, multiline bool) string {
		value := gjson.GetBytes(body, key)
		if value.Type != gjson.String || !utf8.ValidString(value.Str) {
			return ""
		}
		trimmed := strings.TrimSpace(value.Str)
		for _, r := range trimmed {
			if unicode.IsControl(r) && (!multiline || (r != '\n' && r != '\r' && r != '\t')) {
				return ""
			}
		}
		return trimmed
	}
	name := text("group_name", false)
	if len(name) > upstreamBillingGroupNameMaxBytes {
		name = ""
	}
	return BillingGroupInfo{Name: name, Description: text("group_description", true)}
}

// PreviewGroup fetches the upstream group's display text for the account editor
// without persisting a probe result.
func (s *UpstreamBillingProbeService) PreviewGroup(ctx context.Context, account *Account) (*BillingGroupInfo, error) {
	if s == nil {
		return nil, ErrUpstreamBillingProbeUnavailable
	}
	if !isUpstreamBillingProbeAccount(account) {
		return nil, ErrUpstreamBillingProbeAccountInvalid
	}
	reply, reason, err := s.fetchUpstreamBilling(ctx, account, true, s.currentTime().UTC())
	if err != nil {
		return nil, err
	}
	switch reason {
	case "":
	case "unsupported":
		return &BillingGroupInfo{}, nil
	default:
		return nil, ErrUpstreamGroupPreviewFailed
	}
	if _, err := parseUpstreamBillingProbeResponse(reply.body); err != nil {
		return nil, ErrUpstreamGroupPreviewInvalid
	}
	group := upstreamBillingGroupInfo(reply.body)
	return &group, nil
}

// GetBillingGroupInfo loads localized group display text for /v1/sub2api/billing?include=group.
func (s *APIKeyService) GetBillingGroupInfo(ctx context.Context, groupID int64, acceptLanguage string) (*BillingGroupInfo, error) {
	group, err := s.groupRepo.GetByIDLite(ctx, groupID)
	if err != nil {
		return nil, err
	}
	name, description := group.I18n.Localize(acceptLanguage, group.Name, group.Description)
	return &BillingGroupInfo{Name: name, Description: description}, nil
}
