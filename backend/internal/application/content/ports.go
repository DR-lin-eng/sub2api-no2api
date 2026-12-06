package content

import (
	"context"

	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

// EmailSender exposes only delivery and the optional template sender to moderation.
type EmailSender interface {
	SendEmail(context.Context, string, string, string) error
	NotificationSender() ports.NotificationEmailSender
}
