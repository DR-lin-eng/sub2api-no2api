package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/geminicache"
)

// GeminiCachedContent binds a gateway cache ID to its owner and upstream account.
type GeminiCachedContent struct {
	ID              int64
	PublicID        string
	UserID          int64
	APIKeyID        int64
	GroupID         int64
	AccountID       int64
	UpstreamName    string
	Model           string
	UpstreamModel   string
	DisplayName     string
	TotalTokenCount int64
	ExpireTime      time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// PublicName is the resource name returned to clients.
func (r *GeminiCachedContent) PublicName() string { return geminicache.NamePrefix + r.PublicID }

// GeminiCachedContentRepository persists cache bindings.
type GeminiCachedContentRepository interface {
	// CreateBounded inserts the record unless the API key already owns
	// maxActive unexpired caches. It also prunes the key's long-expired rows.
	CreateBounded(ctx context.Context, record *GeminiCachedContent, maxActive int, now time.Time) (bool, error)
	CountActiveForAPIKey(ctx context.Context, apiKeyID int64, now time.Time) (int, error)
	GetActiveForOwner(ctx context.Context, apiKeyID int64, publicID string, now time.Time) (*GeminiCachedContent, error)
	// ListActiveForOwner returns unexpired caches with id < beforeID (0 = no bound), newest first.
	ListActiveForOwner(ctx context.Context, apiKeyID, groupID int64, now time.Time, beforeID int64, limit int) ([]*GeminiCachedContent, error)
	UpdateExpireTime(ctx context.Context, id int64, expireTime time.Time) error
	SoftDelete(ctx context.Context, id int64) error
}
