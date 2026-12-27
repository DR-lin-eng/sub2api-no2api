package apicompat

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

var ErrUnsupportedInputAudio = errors.New("input_audio is not supported on this conversion route")

func ChatCompletionsToResponsesForGemini(req *ChatCompletionsRequest) (*ResponsesRequest, error) {
	return ChatCompletionsToResponsesForGeminiWithMinOutputTokens(req, DefaultMinMaxOutputTokens)
}

func ChatCompletionsToResponsesForGeminiWithMinOutputTokens(req *ChatCompletionsRequest, minOutputTokens int) (*ResponsesRequest, error) {
	return chatCompletionsToResponsesWithAudio(req, true, ChatCompletionsToResponsesOptions{MinOutputTokens: minOutputTokens})
}

func chatCompletionsToResponsesWithAudio(req *ChatCompletionsRequest, allowAudio bool, opts ChatCompletionsToResponsesOptions) (*ResponsesRequest, error) {
	if req.ambiguousInputAudio {
		if !allowAudio {
			return nil, newInputAudioValidationError("duplicate input_audio message or content fields: %w", ErrUnsupportedInputAudio)
		}
		return nil, newInputAudioValidationError("invalid input_audio: duplicate message or content fields")
	}
	converted := *req
	var audioMessages map[int]map[int]string
	for index, message := range req.Messages {
		if !bytes.Contains(message.Content, []byte("input_audio")) && !bytes.Contains(message.Content, []byte(`\u`)) {
			continue
		}
		hasAudio, ambiguous := chatContentAudioStatus(message.Content)
		if !hasAudio {
			continue
		}
		if !allowAudio || message.Role != "user" {
			return nil, newInputAudioValidationError("%w", ErrUnsupportedInputAudio)
		}
		if ambiguous {
			return nil, newInputAudioValidationError("invalid input_audio: duplicate content fields")
		}
		var rawParts []json.RawMessage
		if err := json.Unmarshal(message.Content, &rawParts); err != nil {
			return nil, newInputAudioValidationError("invalid input_audio message content: %w", err)
		}
		if err := validateChatAudioParts(rawParts); err != nil {
			return nil, newInputAudioValidationError("invalid input_audio message content: %w", err)
		}
		var parts []ChatContentPart
		if err := json.Unmarshal(message.Content, &parts); err != nil {
			return nil, newInputAudioValidationError("invalid input_audio message content: %w", err)
		}
		if audioMessages == nil {
			audioMessages = make(map[int]map[int]string)
			converted.Messages = append([]ChatMessage(nil), req.Messages...)
		}
		audioParts := make(map[int]string)
		responseIndex := 0
		for partIndex, part := range parts {
			if part.Type != "input_audio" {
				responseIndex += len(convertChatContentPartsToResponses(parts[partIndex : partIndex+1]))
				continue
			}
			var audio struct {
				Data   string `json:"data"`
				Format string `json:"format"`
			}
			if err := json.Unmarshal(part.InputAudio, &audio); err != nil {
				return nil, newInputAudioValidationError("invalid input_audio: expected data and format strings")
			}
			mimeType := map[string]string{"wav": "audio/wav", "mp3": "audio/mpeg", "ogg": "audio/ogg", "flac": "audio/flac", "aac": "audio/aac", "mp4": "audio/mp4", "m4a": "audio/mp4"}[audio.Format]
			if mimeType == "" {
				return nil, newInputAudioValidationError("unsupported input_audio format %q", audio.Format)
			}
			decodedBytes, err := io.Copy(io.Discard, base64.NewDecoder(base64.StdEncoding.Strict(), strings.NewReader(audio.Data)))
			if err != nil || decodedBytes == 0 {
				return nil, newInputAudioValidationError("invalid input_audio data: expected non-empty base64")
			}
			parts[partIndex] = ChatContentPart{Type: "file", File: &ChatFile{FileData: "data:" + mimeType + ";base64," + audio.Data}}
			audioParts[responseIndex] = parts[partIndex].File.FileData
			responseIndex++
		}
		content, err := json.Marshal(parts)
		if err != nil {
			return nil, err
		}
		converted.Messages[index].Content = content
		audioMessages[index] = audioParts
	}
	return chatCompletionsToResponsesBase(&converted, opts, audioMessages)
}

func validateChatAudioParts(parts []json.RawMessage) error {
	for _, raw := range parts {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
			return fmt.Errorf("expected content part object")
		}
		var part ChatContentPart
		if err := json.Unmarshal(raw, &part); err != nil {
			return err
		}
		switch part.Type {
		case "input_audio":
		case "text":
			var rawText json.RawMessage
			for name, value := range fields {
				if strings.EqualFold(name, "text") {
					rawText = value
					break
				}
			}
			var text *string
			if err := json.Unmarshal(rawText, &text); err != nil || text == nil {
				return fmt.Errorf("expected text string")
			}
		case "image_url":
			if part.ImageURL == nil || part.ImageURL.URL == "" || isEmptyBase64DataURI(part.ImageURL.URL) {
				return fmt.Errorf("expected non-empty image_url")
			}
		case "file":
			if part.File == nil || (part.File.FileData == "" && part.File.FileID == "") {
				return fmt.Errorf("expected file_data or file_id")
			}
		default:
			return fmt.Errorf("unsupported content part type %q", part.Type)
		}
	}
	return nil
}
