package gemini

import (
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

func cleanToolSchema(schema any) any {
	return gatewayprotocol.CleanToolSchemaNodeForTarget(schema, true, false)
}
