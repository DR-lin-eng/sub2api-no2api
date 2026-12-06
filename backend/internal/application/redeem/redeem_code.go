package redeem

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

const redeemCodeGenerationChunkSize = 200

// generateRedeemCodesInChunks keeps database and allocation spikes bounded while
// allowing callers to choose any positive generation count.
func GenerateRedeemCodesInChunks(
	ctx context.Context,
	repo ports.RedeemCodeRepository,
	count int,
	newCode func() (domain.RedeemCode, error),
) ([]domain.RedeemCode, error) {
	if count <= 0 {
		return nil, errors.New("count must be greater than 0")
	}
	initialCapacity := count
	if initialCapacity > redeemCodeGenerationChunkSize {
		initialCapacity = redeemCodeGenerationChunkSize
	}
	codes := make([]domain.RedeemCode, 0, initialCapacity)

	for generated := 0; generated < count; {
		chunkSize := count - generated
		if chunkSize > redeemCodeGenerationChunkSize {
			chunkSize = redeemCodeGenerationChunkSize
		}
		chunk := make([]domain.RedeemCode, 0, chunkSize)
		for i := 0; i < chunkSize; i++ {
			code, err := newCode()
			if err != nil {
				return nil, err
			}
			chunk = append(chunk, code)
		}
		if err := repo.CreateBatch(ctx, chunk); err != nil {
			return nil, err
		}
		codes = append(codes, chunk...)
		generated += chunkSize
	}

	return codes, nil
}

func GenerateRedeemCode() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
