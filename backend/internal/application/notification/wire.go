package notification

import "github.com/google/wire"

var ProviderSet = wire.NewSet(NewEmailService, NewNotificationEmailService, ProvideEmailQueueService)

// ProvideEmailQueueService creates EmailQueueService with default worker count
func ProvideEmailQueueService(emailService *EmailService) *EmailQueueService {
	return NewEmailQueueService(emailService, 3)
}
