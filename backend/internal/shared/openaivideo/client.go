package openaivideo

import (
	"context"
	"errors"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/tidwall/gjson"
)

// ClientRead recognizes the public Responses tool, including stateless
// continuation with tool results. A function named video_read is unrelated.
// Never dereference video_id, open media URLs, or interpret them as file IDs.
func ClientRead(body []byte) bool {
	if !MayContainVideoReference(body) {
		return false
	}
	root := jsonview.ParseRaw(body)
	tools := root.Get("tools")
	client := false
	if tools.IsArray() {
		tools.ForEach(func(_, tool gjson.Result) bool {
			client = tool.Get("type").Str == "video_read" && tool.Get("execution").Str == "client"
			return !client
		})
	}
	return client || hasVideoInput(root.Get("input"), true)
}

// IsCallItem covers both halves of the two Responses video operations.
func IsCallItem(typ string) bool {
	switch strings.TrimSpace(typ) {
	case "video_read_call", "video_read_call_output", "video_metadata_call", "video_metadata_call_output":
		return true
	}
	return false
}

// HasVideoInput checks a Responses input array before a lossy Chat conversion.
// A quoted marker in text or a custom function name is not a video.
func HasVideoInput(input []byte) bool {
	return MayContainVideoReference(input) && hasVideoInput(jsonview.ParseRaw(input), false)
}

func hasVideoInput(input gjson.Result, clientOnly bool) bool {
	if !input.IsArray() {
		return false
	}
	found := false
	matches := func(part gjson.Result) bool {
		if !clientOnly {
			return true
		}
		return part.Get("execution").Str == "client" || (part.Get("execution").Type == gjson.Null && !part.Get("file_id").Exists() && (part.Get("video_id").Str != "" || strings.HasSuffix(part.Get("type").Str, "_call_output")))
	}
	input.ForEach(func(_, item gjson.Result) bool {
		typ := item.Get("type").Str
		if IsCallItem(typ) || typ == "input_video_reference" {
			found = matches(item)
		} else if typ == "" || typ == "message" {
			if parts := item.Get("content"); parts.IsArray() {
				parts.ForEach(func(_, part gjson.Result) bool {
					found = part.Get("type").Str == "input_video_reference" && matches(part)
					return !found
				})
			}
		}
		return !found
	})
	return found
}

// CheckClientInput accepts only inline frames and audio. The API body limit
// applies before parsing. A second bound caps moderation work across replay.
func CheckClientInput(ctx context.Context, body []byte, moderate FrameModeratorFunc) error {
	var err error
	count := 0
	var frames []string
	root := jsonview.ParseRaw(body)
	root.Get("tools").ForEach(func(_, tool gjson.Result) bool {
		if tool.Get("type").Str == "video_read" && tool.Get("execution").Str != "client" {
			err = errors.New("video_read execution modes cannot be mixed")
		}
		return err == nil
	})
	if err != nil {
		return err
	}
	root.Get("input").ForEach(func(_, item gjson.Result) bool {
		switch item.Get("type").Str {
		case "input_video_reference":
			err = checkClientReference(item)
		case "video_read_call", "video_metadata_call":
			if item.Get("file_id").Exists() || (item.Get("execution").Type != gjson.Null && item.Get("execution").Str != "client") {
				err = errors.New("client video calls cannot reference server files")
			}
		case "video_read_call_output", "video_metadata_call_output":
			if item.Get("execution").Str != "client" || strings.TrimSpace(item.Get("call_id").Str) == "" {
				err = errors.New("client video results require execution=client and call_id")
				return false
			}
			item.Get("output.frames").ForEach(func(_, frame gjson.Result) bool {
				count++
				image := frame.Get("image_url").Str
				if count > 64 || (!strings.HasPrefix(image, "data:image/jpeg;base64,") && !strings.HasPrefix(image, "data:image/png;base64,")) {
					err = errors.New("client video reads allow at most 64 inline JPEG or PNG frames per request")
					return false
				}
				if moderate != nil {
					frames = append(frames, image)
				}
				return true
			})
			if audio := item.Get("output.audio.audio_url"); audio.Exists() && !strings.HasPrefix(audio.Str, "data:audio/") {
				err = errors.New("client video audio must be inline")
			}
		case "message", "":
			item.Get("content").ForEach(func(_, part gjson.Result) bool {
				if part.Get("type").Str == "input_video_reference" {
					err = checkClientReference(part)
				}
				return err == nil
			})
		}
		return err == nil
	})
	if err == nil && len(frames) > 0 {
		err = moderate(ctx, frames)
	}
	return err
}

func checkClientReference(part gjson.Result) error {
	if part.Get("execution").Str != "client" || strings.TrimSpace(part.Get("video_id").Str) == "" || part.Get("file_id").Exists() {
		return errors.New("client video references require execution=client and video_id without file_id")
	}
	return nil
}
