package domain

import (
	"encoding/json"
)

// ImageTaskRecord is the private Redis representation of an asynchronous image
// request. Ownership fields are intentionally omitted from the public view.
type ImageTaskRecord struct {
	// Skip the poll cache when its normal lifetime could hide an entire result.
	ShortResultRetention bool  `json:"short_result_retention,omitempty"`
	ExecutionUntil       int64 `json:"execution_until,omitempty"`
	// An upload claim is private. A reader sees processing until its owner
	// publishes a terminal record. Never re-upload after a lost response.
	UploadClaim string          `json:"upload_claim,omitempty"`
	UploadUntil int64           `json:"upload_until,omitempty"`
	ID          string          `json:"id"`
	UserID      int64           `json:"user_id"`
	APIKeyID    int64           `json:"api_key_id"`
	Status      string          `json:"status"`
	HTTPStatus  int             `json:"http_status,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	Error       json.RawMessage `json:"error,omitempty"`
	CreatedAt   int64           `json:"created_at"`
	CompletedAt *int64          `json:"completed_at,omitempty"`
	ExpiresAt   int64           `json:"expires_at"`
}

// ImageTask is the API-safe task representation returned to callers.
type ImageTask struct {
	ID          string          `json:"id"`
	TaskID      string          `json:"task_id"`
	Object      string          `json:"object"`
	Status      string          `json:"status"`
	HTTPStatus  int             `json:"http_status,omitempty"`
	ImageURL    string          `json:"image_url,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	Error       json.RawMessage `json:"error,omitempty"`
	CreatedAt   int64           `json:"created_at"`
	CompletedAt *int64          `json:"completed_at,omitempty"`
	ExpiresAt   int64           `json:"expires_at"`
}

type ImageTaskOwner struct {
	UserID   int64
	APIKeyID int64
}

func (task *ImageTaskRecord) Expired(nowMillis int64) bool {
	until := task.ExecutionUntil
	if task.UploadClaim != "" {
		until = task.UploadUntil
	}
	return task.Status == "processing" && until > 0 && nowMillis >= until
}
