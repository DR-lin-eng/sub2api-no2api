package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
)

// geminiCachedContentLockNamespace scopes per-API-key advisory locks.
const geminiCachedContentLockNamespace int64 = 0x67636163 << 32

// geminiCachedContentRetention keeps expired or deleted rows briefly before
// pruning them during the owner's next create.
const geminiCachedContentRetention = 24 * time.Hour

type geminiCachedContentRepository struct {
	db *sql.DB
}

func NewGeminiCachedContentRepository(_ *dbent.Client, sqlDB *sql.DB) service.GeminiCachedContentRepository {
	return &geminiCachedContentRepository{db: sqlDB}
}

const geminiCachedContentColumns = `id, public_id, user_id, api_key_id, group_id, account_id, upstream_name,
	model, upstream_model, display_name, total_token_count, expire_time, created_at, updated_at`

func (r *geminiCachedContentRepository) CreateBounded(ctx context.Context, record *service.GeminiCachedContent, maxActive int, now time.Time) (created bool, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() {
		if !created || err != nil {
			_ = tx.Rollback()
		}
	}()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, geminiCachedContentLockNamespace^record.APIKeyID); err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `
		DELETE FROM gemini_cached_contents
		WHERE api_key_id = $1 AND (expire_time < $2 OR deleted_at < $2)`,
		record.APIKeyID, now.Add(-geminiCachedContentRetention)); err != nil {
		return false, err
	}
	var active int
	if err = tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM gemini_cached_contents
		WHERE api_key_id = $1 AND deleted_at IS NULL AND expire_time > $2`,
		record.APIKeyID, now).Scan(&active); err != nil {
		return false, err
	}
	if maxActive > 0 && active >= maxActive {
		return false, nil
	}
	if err = tx.QueryRowContext(ctx, `
		INSERT INTO gemini_cached_contents (
			public_id, user_id, api_key_id, group_id, account_id, upstream_name,
			model, upstream_model, display_name, total_token_count, expire_time, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		RETURNING id, created_at, updated_at`,
		record.PublicID, record.UserID, record.APIKeyID, record.GroupID, record.AccountID, record.UpstreamName,
		record.Model, record.UpstreamModel, record.DisplayName, record.TotalTokenCount, record.ExpireTime, now,
	).Scan(&record.ID, &record.CreatedAt, &record.UpdatedAt); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (r *geminiCachedContentRepository) CountActiveForAPIKey(ctx context.Context, apiKeyID int64, now time.Time) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM gemini_cached_contents
		WHERE api_key_id = $1 AND deleted_at IS NULL AND expire_time > $2`, apiKeyID, now).Scan(&n)
	return n, err
}

func (r *geminiCachedContentRepository) GetActiveForOwner(ctx context.Context, apiKeyID int64, publicID string, now time.Time) (*service.GeminiCachedContent, error) {
	row := r.db.QueryRowContext(ctx, `SELECT `+geminiCachedContentColumns+`
		FROM gemini_cached_contents
		WHERE public_id = $1 AND api_key_id = $2 AND deleted_at IS NULL AND expire_time > $3`,
		publicID, apiKeyID, now)
	record, err := scanGeminiCachedContent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return record, err
}

func (r *geminiCachedContentRepository) ListActiveForOwner(ctx context.Context, apiKeyID, groupID int64, now time.Time, beforeID int64, limit int) ([]*service.GeminiCachedContent, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+geminiCachedContentColumns+`
		FROM gemini_cached_contents
		WHERE api_key_id = $1 AND group_id = $2 AND deleted_at IS NULL AND expire_time > $3
		  AND ($4 = 0 OR id < $4)
		ORDER BY id DESC
		LIMIT $5`, apiKeyID, groupID, now, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*service.GeminiCachedContent, 0, limit)
	for rows.Next() {
		record, err := scanGeminiCachedContent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

func (r *geminiCachedContentRepository) UpdateExpireTime(ctx context.Context, id int64, expireTime time.Time) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE gemini_cached_contents SET expire_time = $2, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, id, expireTime)
	return err
}

func (r *geminiCachedContentRepository) SoftDelete(ctx context.Context, id int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE gemini_cached_contents SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`, id)
	return err
}

type geminiCachedContentScanner interface {
	Scan(dest ...any) error
}

func scanGeminiCachedContent(row geminiCachedContentScanner) (*service.GeminiCachedContent, error) {
	record := &service.GeminiCachedContent{}
	err := row.Scan(&record.ID, &record.PublicID, &record.UserID, &record.APIKeyID, &record.GroupID, &record.AccountID,
		&record.UpstreamName, &record.Model, &record.UpstreamModel, &record.DisplayName, &record.TotalTokenCount,
		&record.ExpireTime, &record.CreatedAt, &record.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return record, nil
}
