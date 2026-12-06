package protocol

import (
	"fmt"
	"io"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func ReadOpenAIImageMultipartPart(part io.Reader, name string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(part, domain.OpenAIImageMaxUploadPartSize+1))
	if err != nil {
		return nil, fmt.Errorf("read multipart field %s: %w", name, err)
	}
	if len(data) > domain.OpenAIImageMaxUploadPartSize {
		return nil, fmt.Errorf("multipart field %s exceeds %d bytes", name, domain.OpenAIImageMaxUploadPartSize)
	}
	return data, nil
}

func FirstNonEmptyString(values ...any) string {
	for _, value := range values {
		if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
