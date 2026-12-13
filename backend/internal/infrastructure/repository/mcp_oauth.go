package repository

import (
	"context"
	"database/sql"
	"errors"
	"sync/atomic"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

const mcpOAuthClientIDKeyName = "mcp_oauth_client_id_key"

type mcpOAuthRepository struct {
	client      *dbent.Client
	db          *sql.DB
	clientIDKey atomic.Pointer[[]byte]
}

func NewMCPOAuthRepository(client *dbent.Client, db *sql.DB) ports.MCPOAuthRepository {
	return &mcpOAuthRepository{client: client, db: db}
}

// ClientIDKey loads the key that signs stateless client IDs, creating it on
// first use. It is persisted so issued client IDs and grants survive restarts,
// and instances racing to create it converge on the stored value.
func (r *mcpOAuthRepository) ClientIDKey(ctx context.Context) ([]byte, error) {
	if key := r.clientIDKey.Load(); key != nil {
		return *key, nil
	}
	value, _, err := getOrCreateGeneratedSecuritySecret(ctx, r.client, mcpOAuthClientIDKeyName, 32)
	if err != nil {
		return nil, err
	}
	key := []byte(value)
	r.clientIDKey.Store(&key)
	return key, nil
}

func (r *mcpOAuthRepository) CreateAuthorization(ctx context.Context, grant *domain.MCPOAuthGrant, code *domain.MCPOAuthCode, limit int) error {
	// Grants are the only rows that outlive a request, so each new one performs
	// bounded retention work. It runs before the owner row is locked, keeping
	// cascaded deletes from blocking other updates to that user. Used refresh
	// hashes remain for the entire grant lifetime so replay detection is never
	// shortened by cleanup.
	if _, err := r.db.ExecContext(ctx, `DELETE FROM mcp_oauth_grants WHERE id IN (SELECT id FROM mcp_oauth_grants WHERE expires_at<$1 ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED)`, grant.CreatedAt.Add(-7*24*time.Hour)); err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Serialize the per-user limit with other authorizations for this owner.
	var owner domain.User
	if err := tx.QueryRowContext(ctx, `SELECT id,email,password_hash,role,status,totp_enabled FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, grant.UserID).Scan(&owner.ID, &owner.Email, &owner.PasswordHash, &owner.Role, &owner.Status, &owner.TotpEnabled); err != nil {
		return mcpOAuthSQLError(err)
	}
	if !owner.IsActive() || grant.TokenVersion != identity.MCPUserTokenVersion(&owner) ||
		(grant.Scope == identity.MCPScopeAdmin && (!owner.IsAdmin() || (!grant.ReadOnly && !owner.TotpEnabled))) {
		return identity.ErrMCPOAuthInvalidToken
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM mcp_oauth_grants WHERE user_id=$1 AND revoked_at IS NULL AND expires_at>$2`, grant.UserID, grant.CreatedAt).Scan(&count); err != nil {
		return err
	}
	if count >= limit {
		return identity.ErrMCPOAuthGrantLimit
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO mcp_oauth_grants (id,client_id,client_name,user_id,token_version,resource,scope,read_only,created_at,expires_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		grant.ID, grant.ClientID, grant.ClientName, grant.UserID, grant.TokenVersion, grant.Resource, grant.Scope, grant.ReadOnly, grant.CreatedAt, grant.ExpiresAt)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO mcp_oauth_codes (code_hash,grant_id,client_id,redirect_uri,resource,code_challenge,expires_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		code.Hash, code.GrantID, code.ClientID, code.RedirectURI, code.Resource, code.CodeChallenge, code.ExpiresAt)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *mcpOAuthRepository) GetCode(ctx context.Context, hash string) (*domain.MCPOAuthCode, error) {
	code := &domain.MCPOAuthCode{}
	err := r.db.QueryRowContext(ctx, `SELECT code_hash,grant_id,client_id,redirect_uri,resource,code_challenge,expires_at,consumed_at FROM mcp_oauth_codes WHERE code_hash=$1`, hash).
		Scan(&code.Hash, &code.GrantID, &code.ClientID, &code.RedirectURI, &code.Resource, &code.CodeChallenge, &code.ExpiresAt, &code.ConsumedAt)
	if err != nil {
		return nil, mcpOAuthSQLError(err)
	}
	return code, nil
}

func (r *mcpOAuthRepository) GetCredential(ctx context.Context, hash string) (*domain.MCPOAuthCredential, error) {
	credential := &domain.MCPOAuthCredential{}
	err := r.db.QueryRowContext(ctx, `SELECT key_hash,grant_id,kind,expires_at,used_at FROM mcp_oauth_credentials WHERE key_hash=$1`, hash).
		Scan(&credential.Hash, &credential.GrantID, &credential.Kind, &credential.ExpiresAt, &credential.UsedAt)
	if err != nil {
		return nil, mcpOAuthSQLError(err)
	}
	return credential, nil
}

const mcpOAuthGrantColumns = `id,client_id,client_name,user_id,token_version,resource,scope,read_only,created_at,expires_at,last_used_at,revoked_at`

func scanMCPOAuthGrant(row interface{ Scan(...any) error }) (*domain.MCPOAuthGrant, error) {
	grant := &domain.MCPOAuthGrant{}
	err := row.Scan(&grant.ID, &grant.ClientID, &grant.ClientName, &grant.UserID, &grant.TokenVersion, &grant.Resource, &grant.Scope, &grant.ReadOnly, &grant.CreatedAt, &grant.ExpiresAt, &grant.LastUsedAt, &grant.RevokedAt)
	if err != nil {
		return nil, mcpOAuthSQLError(err)
	}
	return grant, nil
}

func (r *mcpOAuthRepository) GetGrant(ctx context.Context, id string) (*domain.MCPOAuthGrant, error) {
	return scanMCPOAuthGrant(r.db.QueryRowContext(ctx, `SELECT `+mcpOAuthGrantColumns+` FROM mcp_oauth_grants WHERE id=$1`, id))
}

func (r *mcpOAuthRepository) ListGrants(ctx context.Context, userID int64) ([]*domain.MCPOAuthGrant, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+mcpOAuthGrantColumns+` FROM mcp_oauth_grants WHERE user_id=$1 ORDER BY (revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP) DESC,created_at DESC LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	grants := []*domain.MCPOAuthGrant{}
	for rows.Next() {
		grant, err := scanMCPOAuthGrant(rows)
		if err != nil {
			return nil, err
		}
		grants = append(grants, grant)
	}
	return grants, rows.Err()
}

func (r *mcpOAuthRepository) ExchangeCode(ctx context.Context, hash, grantID string, at time.Time, access, refresh *domain.MCPOAuthCredential) error {
	return r.consumeAndIssue(ctx, hash, grantID, at, access, refresh, false)
}

func (r *mcpOAuthRepository) RotateRefresh(ctx context.Context, hash, grantID string, at time.Time, access, refresh *domain.MCPOAuthCredential) error {
	return r.consumeAndIssue(ctx, hash, grantID, at, access, refresh, true)
}

func (r *mcpOAuthRepository) consumeAndIssue(ctx context.Context, hash, grantID string, at time.Time, access, refresh *domain.MCPOAuthCredential, rotating bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Always lock the grant first: rotation, code exchange, and revocation
	// serialize on the same family without code/refresh lock-order inversion.
	var revokedAt *time.Time
	var grantExpiry time.Time
	if err := tx.QueryRowContext(ctx, `SELECT revoked_at,expires_at FROM mcp_oauth_grants WHERE id=$1 FOR UPDATE`, grantID).Scan(&revokedAt, &grantExpiry); err != nil {
		return mcpOAuthSQLError(err)
	}
	if revokedAt != nil || !at.Before(grantExpiry) {
		return identity.ErrMCPOAuthNotFound
	}
	var expiresAt time.Time
	var usedAt *time.Time
	query := `SELECT expires_at,consumed_at FROM mcp_oauth_codes WHERE code_hash=$1 AND grant_id=$2 FOR UPDATE`
	if rotating {
		query = `SELECT expires_at,used_at FROM mcp_oauth_credentials WHERE key_hash=$1 AND grant_id=$2 AND kind='refresh' FOR UPDATE`
	}
	if err := tx.QueryRowContext(ctx, query, hash, grantID).Scan(&expiresAt, &usedAt); err != nil {
		return mcpOAuthSQLError(err)
	}
	if usedAt != nil {
		// Do not return before committing: rolling back here would leave all
		// newer credentials usable after a detected replay.
		if _, err := tx.ExecContext(ctx, `UPDATE mcp_oauth_grants SET revoked_at=$2 WHERE id=$1`, grantID, at); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return identity.ErrMCPOAuthNotFound
	}
	if !at.Before(expiresAt) {
		return identity.ErrMCPOAuthNotFound
	}
	query = `UPDATE mcp_oauth_codes SET consumed_at=$2 WHERE code_hash=$1`
	if rotating {
		query = `UPDATE mcp_oauth_credentials SET used_at=$2 WHERE key_hash=$1`
	}
	if _, err := tx.ExecContext(ctx, query, hash, at); err != nil {
		return err
	}
	for _, credential := range []*domain.MCPOAuthCredential{access, refresh} {
		if credential == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO mcp_oauth_credentials (key_hash,grant_id,kind,expires_at) VALUES ($1,$2,$3,$4)`, credential.Hash, grantID, credential.Kind, credential.ExpiresAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *mcpOAuthRepository) TouchGrant(ctx context.Context, id string, at time.Time) error {
	// Advisory touch uses a conditional update: concurrent readers of an old
	// timestamp do not all rewrite the grant. Authority was checked by the
	// preceding fresh database read; the timestamp is not an authorization cache.
	_, err := r.db.ExecContext(ctx, `UPDATE mcp_oauth_grants SET last_used_at=$2 WHERE id=$1 AND revoked_at IS NULL AND expires_at>$2 AND (last_used_at IS NULL OR last_used_at<=$3)`, id, at, at.Add(-identity.MCPOAuthTouchInterval))
	return err
}

func (r *mcpOAuthRepository) RevokeGrant(ctx context.Context, userID int64, id string, at time.Time) error {
	return mcpOAuthResult(r.db.ExecContext(ctx, `UPDATE mcp_oauth_grants SET revoked_at=COALESCE(revoked_at,$3) WHERE id=$1 AND user_id=$2`, id, userID, at))
}

func (r *mcpOAuthRepository) RevokeUserGrants(ctx context.Context, userID int64, at time.Time) error {
	return revokeMCPGrants(ctx, r.db, userID, false, at)
}

// revokeMCPGrants persists revocation instead of relying on per-request user
// checks, so restoring an account or role cannot revive earlier grants.
func revokeMCPGrants(ctx context.Context, exec sqlExecutor, userID int64, adminOnly bool, at time.Time) error {
	query := `UPDATE mcp_oauth_grants SET revoked_at=$2 WHERE user_id=$1 AND revoked_at IS NULL`
	if adminOnly {
		query += ` AND scope='admin'`
	}
	_, err := exec.ExecContext(ctx, query, userID, at)
	return err
}

func mcpOAuthSQLError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrMCPOAuthNotFound
	}
	return err
}

func mcpOAuthResult(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return identity.ErrMCPOAuthNotFound
	}
	return nil
}
