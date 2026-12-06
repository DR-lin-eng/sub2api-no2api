package billing

import (
	"fmt"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func RequestTypeFromInt16(v int16) domain.RequestType {
	return domain.RequestType(v).Normalize()
}

func ParseUsageRequestType(value string) (domain.RequestType, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "unknown":
		return domain.RequestTypeUnknown, nil
	case "sync":
		return domain.RequestTypeSync, nil
	case "stream":
		return domain.RequestTypeStream, nil
	case "ws_v2":
		return domain.RequestTypeWSV2, nil
	case "cyber":
		return domain.RequestTypeCyberBlocked, nil
	case "live":
		return domain.RequestTypeLive, nil
	default:
		return domain.RequestTypeUnknown, fmt.Errorf("invalid request_type, allowed values: unknown, sync, stream, ws_v2, cyber, live")
	}
}

func UsageFirstTokenMs(firstTokenMs *int, imageCount int) *int {
	if imageCount > 0 {
		return nil
	}
	return firstTokenMs
}
