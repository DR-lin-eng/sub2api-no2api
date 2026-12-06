package service

import appsupportchat "github.com/DR-lin-eng/sub2api-no2api/internal/application/supportchat"

// Compatibility names retain the pre-migration application API.
var ErrSupportChatTransferInvalid = appsupportchat.ErrSupportChatTransferInvalid

var NewSupportChatRetentionService = appsupportchat.NewSupportChatRetentionService

var NewSupportChatTransferService = appsupportchat.NewSupportChatTransferService

var ProvideSupportChatRetentionService = appsupportchat.ProvideSupportChatRetentionService

type SupportChatRetentionService = appsupportchat.SupportChatRetentionService

type SupportChatTransferResult = appsupportchat.SupportChatTransferResult

type SupportChatTransferService = appsupportchat.SupportChatTransferService
