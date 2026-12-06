package protocol

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// customModelJSONAdapterBase 把请求体解码为可参与 merge/replace 的 JSON 对象；
// multipart 请求体先转换为等价的 JSON 结构。
func CustomModelJSONAdapterBase(body []byte, contentType string) (map[string]any, error) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err == nil && strings.EqualFold(mediaType, "multipart/form-data") {
		return openAIImagesMultipartToJSON(body, params["boundary"])
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("custom model JSON adapter requires an object request body: %w", err)
	}
	return payload, nil
}

func openAIImagesMultipartToJSON(body []byte, boundary string) (map[string]any, error) {
	boundary = strings.TrimSpace(boundary)
	if boundary == "" {
		return nil, fmt.Errorf("multipart boundary is required")
	}
	payload := make(map[string]any)
	fileValues := make(map[string][]string)
	reader := multipart.NewReader(bytes.NewReader(body), boundary)
	partCount := 0
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read multipart adapter field: %w", err)
		}
		partCount++
		if partCount > domain.OpenAIImageMaxMultipartParts {
			_ = part.Close()
			return nil, fmt.Errorf("multipart request exceeds %d parts", domain.OpenAIImageMaxMultipartParts)
		}
		name := strings.TrimSpace(part.FormName())
		data, readErr := ReadOpenAIImageMultipartPart(part, name)
		_ = part.Close()
		if readErr != nil {
			return nil, readErr
		}
		if name == "" {
			continue
		}
		if strings.TrimSpace(part.FileName()) != "" {
			contentType := strings.TrimSpace(part.Header.Get("Content-Type"))
			if contentType == "" || strings.EqualFold(contentType, "application/octet-stream") {
				contentType = http.DetectContentType(data)
			}
			fieldName := name
			if strings.HasPrefix(fieldName, "image[") {
				fieldName = "image"
			}
			fileValues[fieldName] = append(fileValues[fieldName],
				"data:"+contentType+";base64,"+base64.StdEncoding.EncodeToString(data))
			continue
		}
		payload[name] = parseCustomModelMultipartScalar(name, strings.TrimSpace(string(data)))
	}
	for name, values := range fileValues {
		payload[name] = values
	}
	return payload, nil
}

func parseCustomModelMultipartScalar(name, value string) any {
	switch name {
	case "n", "output_compression", "partial_images":
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	case "stream", "return_base64":
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	}
	return value
}
