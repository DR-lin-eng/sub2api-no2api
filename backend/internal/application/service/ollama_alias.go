package service

import appollama "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/ollama"

// Compatibility names retain the pre-migration application API.
var NewOllamaCloudUsageService = appollama.NewOllamaCloudUsageService

const OllamaCloudUsageModelWindowFiveHour = appollama.OllamaCloudUsageModelWindowFiveHour

const OllamaCloudUsageModelWindowSevenDay = appollama.OllamaCloudUsageModelWindowSevenDay

type OllamaCloudUsageService = appollama.OllamaCloudUsageService

type OllamaCloudUsageState = appollama.OllamaCloudUsageState

var OllamaCloudUsageStateFromAccount = appollama.OllamaCloudUsageStateFromAccount

type OllamaUsageSettings = appollama.OllamaUsageSettings

var ProvideOllamaCloudUsageService = appollama.ProvideOllamaCloudUsageService
