package gateway

import (
	"encoding/json"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

var codexTerraMetadata = func() modelcatalog.Descriptor {
	var descriptor modelcatalog.Descriptor
	if err := json.Unmarshal(openai.CodexGPT61TerraMetadata, &descriptor); err != nil {
		panic(err)
	}
	return descriptor
}()

var codexGPT63AstraMetadata = func() modelcatalog.Descriptor {
	var descriptor modelcatalog.Descriptor
	if err := json.Unmarshal(openai.CodexGPT63AstraMetadata, &descriptor); err != nil {
		panic(err)
	}
	return descriptor
}()

// Return a request-owned descriptor; upstream presence and administrator overrides still win.
func CodexKnownModelFallback(id string) modelcatalog.Descriptor {
	fallback := modelcatalog.KnownFallback(id)
	if openai.IsGPT61TerraModelSpelling(id) {
		fallback = modelcatalog.Fill(codexTerraMetadata, fallback)
	}
	if openai.IsGPT63AstraModelSpelling(id) {
		fallback = modelcatalog.Fill(codexGPT63AstraMetadata, fallback)
	}
	switch id {
	case "gpt-6.2-sol":
		fallback["priority"] = json.RawMessage("2")
	case "gpt-6.2-astra":
		fallback["priority"] = json.RawMessage("3")
	case "gpt-6.1-terra":
		fallback["priority"] = json.RawMessage("4")
	case "gpt-6.1-sol":
		fallback["priority"] = json.RawMessage("5")
	}
	return fallback
}
