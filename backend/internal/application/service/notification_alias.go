package service

import appnotification "github.com/DR-lin-eng/sub2api-no2api/internal/application/notification"

// Compatibility names retain the pre-migration application API.
type EmailQueueService = appnotification.EmailQueueService

type EmailService = appnotification.EmailService

type EmailTask = appnotification.EmailTask

var ErrEmailNotConfigured = appnotification.ErrEmailNotConfigured

var ErrInvalidResetToken = appnotification.ErrInvalidResetToken

var ErrInvalidVerifyCode = appnotification.ErrInvalidVerifyCode

var ErrVerifyCodeMaxAttempts = appnotification.ErrVerifyCodeMaxAttempts

var ErrVerifyCodeTooFrequent = appnotification.ErrVerifyCodeTooFrequent

var NewEmailQueueService = appnotification.NewEmailQueueService

var NewEmailService = appnotification.NewEmailService

var NewNotificationEmailService = appnotification.NewNotificationEmailService

type NotificationEmailEventInfo = appnotification.NotificationEmailEventInfo

type NotificationEmailPreview = appnotification.NotificationEmailPreview

type NotificationEmailPreviewInput = appnotification.NotificationEmailPreviewInput

type NotificationEmailService = appnotification.NotificationEmailService

type NotificationEmailTemplate = appnotification.NotificationEmailTemplate

type NotificationEmailUnsubscribeResult = appnotification.NotificationEmailUnsubscribeResult

var ProvideEmailQueueService = appnotification.ProvideEmailQueueService

type SMTPConfig = appnotification.SMTPConfig

const TaskTypePasswordReset = appnotification.TaskTypePasswordReset

const TaskTypeVerifyCode = appnotification.TaskTypeVerifyCode
