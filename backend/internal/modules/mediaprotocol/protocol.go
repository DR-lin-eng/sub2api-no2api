// Package mediaprotocol translates gateway media operations to native provider protocols.
package mediaprotocol

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type Operation string

const (
	ImageGenerate Operation = "images_generations"
	ImageEdit     Operation = "images_edits"
	VideoGenerate Operation = "videos_generations"
	VideoEdit     Operation = "videos_edits"
	VideoExtend   Operation = "videos_extensions"
	VideoStatus   Operation = "video_status"
	VideoContent  Operation = "video_content"
	// VideoCancel cancels a queued task or deletes a finished task record.
	VideoCancel Operation = "video_cancel"
)

func (o Operation) IsImageRequest() bool { return o == ImageGenerate || o == ImageEdit }

func (o Operation) IsVideoGenerationRequest() bool {
	return o == VideoGenerate || o == VideoEdit || o == VideoExtend
}

func (o Operation) IsVideoLookupRequest() bool { return o == VideoStatus || o == VideoContent }

// IsVideoTaskRequest reports operations addressed to an existing task ID.
func (o Operation) IsVideoTaskRequest() bool { return o.IsVideoLookupRequest() || o == VideoCancel }
func (o Operation) IsGenerationRequest() bool {
	return o.IsImageRequest() || o.IsVideoGenerationRequest()
}
func (o Operation) RequiresRequestBody() bool { return o.IsGenerationRequest() }

// Driver translates a selected account's media protocol. The gateway retains
// ownership of network access, authorization, model mapping and settlement.
type Driver interface {
	Name() string
	URL(base string, operation Operation, upstreamID string) (string, error)
	Encode(operation Operation, fields map[string]any) ([]byte, error)
	DecodeImages(body []byte, format string) ([]byte, error)
	DecodeTask(operation Operation, body []byte, expectedID string) (Task, error)
}

var ErrUnsupported = errors.New("unsupported media request")

type Task struct {
	ID         string
	Status     string
	Progress   int
	Seconds    int
	Resolution string
	CreatedAt  int64
	Error      string
	Artifact   string
	// CompletionTokens is provider-reported output usage, when present.
	CompletionTokens int
}

func IsRelay(name string) bool {
	name = strings.TrimSpace(name)
	return name == "" || name == "relay"
}

// Select returns nil for the existing compatible relay.
func Select(name string) (Driver, error) {
	if IsRelay(name) {
		return nil, nil
	}
	switch strings.TrimSpace(name) {
	case ArkProtocol:
		return ark{}, nil
	case ThirdPartyVideo:
		return thirdPartyVideo{}, nil
	}
	return nil, fmt.Errorf("unknown media protocol %q", name)
}

// Ark reached through /v1/videos uses the same upstream driver but the
// Videos client's authenticated byte delivery contract. Only the gateway
// can select this task tag. It is not a configurable account protocol.
const arkVideosTag = "ark_videos"

type arkVideos struct{ ark }

func ArkForVideos() Driver { return arkVideos{} }

func ProxiesVideo(d Driver) bool {
	_, viaVideos := d.(arkVideos)
	return viaVideos || (d != nil && d.Name() == ThirdPartyVideo)
}

// ProxiedTaskID identifies the delivery contract of an already owned task.
// Lookup must validate the tag and account before any upstream access.
func ProxiedTaskID(id string) bool {
	return strings.HasPrefix(id, "s2m1."+ThirdPartyVideo+".") || strings.HasPrefix(id, "s2m1."+arkVideosTag+".")
}

// The key/hold binding is the authority. The tag distinguishes equal upstream
// IDs on different accounts and preserves the submit protocol across edits.
func PublicTaskID(d Driver, accountID int64, raw string) (string, error) {
	if accountID <= 0 || !validTaskID(raw) {
		return "", errors.New("invalid upstream video task ID")
	}
	tag := d.Name()
	if _, viaVideos := d.(arkVideos); viaVideos {
		tag = arkVideosTag
	}
	scope := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%s", tag, accountID, raw)))
	return fmt.Sprintf("s2m1.%s.%x.%s", tag, scope[:8], raw), nil
}

// Lookup is called only after resolving the original account. Untagged IDs
// (including pre-upgrade work on an account now using a driver) use the relay.
func Lookup(accountID int64, id string) (Driver, string) {
	if !strings.HasPrefix(id, "s2m1.") {
		return nil, id
	}
	parts := strings.SplitN(id, ".", 4)
	if len(parts) == 4 && parts[0] == "s2m1" {
		var driver Driver
		if parts[1] == arkVideosTag {
			driver = ArkForVideos()
		} else {
			driver, _ = Select(parts[1])
		}
		if driver != nil {
			if encoded, err := PublicTaskID(driver, accountID, parts[3]); err == nil && encoded == id {
				return driver, parts[3]
			}
		}
	}
	return nil, id
}

func validTaskID(id string) bool {
	if len(id) == 0 || len(id) > 200 {
		return false
	}
	for _, c := range id {
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		digit := c >= '0' && c <= '9'
		if !letter && !digit && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func validArtifactURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" &&
		!strings.ContainsAny(raw, "\r\n\\")
}
