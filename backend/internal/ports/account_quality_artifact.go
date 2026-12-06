package ports

import (
	"context"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type AccountQualityArtifactRepository interface {
	Save(context.Context, *domain.AccountQualityRun) error
	ListPublic(context.Context, time.Time, int) ([]domain.AccountQualityRun, error)
	GetPublicImage(context.Context, string, string) ([]byte, string, error)
}
