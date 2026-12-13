package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/pgsql"
)

var _ ports.UserEmailBlacklistRepository = (*userRepository)(nil)

// listActiveUsersByEmailAliasProbeKeysSQL 把每个用户邮箱折成与 appadmin.EmailAliasProbeKey
// 相同的形态（小写、去首尾空白与域名根点、本地部分去 "+后缀"、本地与域名都去点）后与探针键做
// 哈希连接；去点会在 Gmail 系之外过度匹配，由 service 层按收件箱身份复核。
const listActiveUsersByEmailAliasProbeKeysSQL = `
WITH probes AS (
	SELECT DISTINCT unnest($1::text[]) AS probe
), candidates AS (
	SELECT id, email, username,
		split_part(RTRIM(LOWER(TRIM(email)), '.'), '@', 1) AS local_part,
		split_part(RTRIM(LOWER(TRIM(email)), '.'), '@', 2) AS domain_part
	FROM users
	WHERE deleted_at IS NULL AND status = $2 AND role <> $3
)
SELECT c.id, c.email, c.username
FROM candidates c
JOIN probes p ON p.probe =
	REPLACE(
		CASE WHEN c.domain_part IN ('gmail.com','googlemail.com') AND strpos(c.local_part, '+') > 1 THEN split_part(c.local_part, '+', 1) ELSE c.local_part END,
		'.', ''
	) || '@' || REPLACE(c.domain_part, '.', '')
ORDER BY c.id
LIMIT 20001`

// ListActiveUsersByEmailAliasProbeKeys 见 ports.UserEmailBlacklistRepository。
func (r *userRepository) ListActiveUsersByEmailAliasProbeKeys(ctx context.Context, keys []string) ([]domain.User, error) {
	if len(keys) == 0 {
		return []domain.User{}, nil
	}
	if r.sql == nil {
		return nil, fmt.Errorf("sql executor is not configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := r.sql.QueryContext(ctx, listActiveUsersByEmailAliasProbeKeysSQL, pgsql.Array(keys), domain.StatusActive, domain.RoleAdmin)
	if err != nil {
		return nil, fmt.Errorf("list users by email alias probes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	users := make([]domain.User, 0)
	for rows.Next() {
		var user domain.User
		if err := rows.Scan(&user.ID, &user.Email, &user.Username); err != nil {
			return nil, fmt.Errorf("scan user by email alias probe: %w", err)
		}
		user.Status = domain.StatusActive
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate users by email alias probes: %w", err)
	}
	if len(users) > appsettings.MaxRegistrationEmailBlacklistSize {
		return nil, fmt.Errorf("too many matching users; check a smaller email batch")
	}
	return users, nil
}

// BatchDisableUsers 见 ports.UserEmailBlacklistRepository。
//
// 与 userRepository.Update 停用单个用户的口径一致：停用与吊销 MCP 授权在同一事务内分两条语句
// 执行，恢复账号后旧授权不会复活。吊销语句在停用语句拿到用户行锁之后才取快照，能看到持有该行锁
// 并发新建、随后提交的授权。
func (r *userRepository) BatchDisableUsers(ctx context.Context, userIDs []int64) ([]int64, error) {
	if len(userIDs) == 0 {
		return []int64{}, nil
	}
	if r.client == nil {
		return nil, fmt.Errorf("ent client is not configured")
	}
	tx, err := r.client.Tx(ctx)
	if err != nil && !errors.Is(err, dbent.ErrTxStarted) {
		return nil, err
	}
	txCtx := ctx
	if err == nil {
		defer func() { _ = tx.Rollback() }()
		txCtx = dbent.NewTxContext(ctx, tx)
	}
	exec := txAwareSQLExecutor(txCtx, r.sql, r.client)
	if exec == nil {
		return nil, fmt.Errorf("sql executor is not configured")
	}

	disabled, err := batchDisableUserRows(txCtx, exec, userIDs)
	if err != nil {
		return nil, err
	}
	if len(disabled) > 0 {
		if _, err := exec.ExecContext(txCtx,
			`UPDATE mcp_oauth_grants SET revoked_at = $2 WHERE user_id = ANY($1) AND revoked_at IS NULL`,
			pgsql.Array(disabled), time.Now().UTC(),
		); err != nil {
			return nil, fmt.Errorf("revoke mcp grants of disabled users: %w", err)
		}
	}
	if tx != nil {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	return disabled, nil
}

func batchDisableUserRows(ctx context.Context, exec sqlQueryExecutor, userIDs []int64) ([]int64, error) {
	rows, err := exec.QueryContext(ctx, `
UPDATE users SET status = $1, updated_at = NOW()
WHERE id = ANY($2) AND deleted_at IS NULL AND role <> $3 AND status <> $1
RETURNING id`, domain.StatusDisabled, pgsql.Array(userIDs), domain.RoleAdmin)
	if err != nil {
		return nil, fmt.Errorf("batch disable users: %w", err)
	}
	defer func() { _ = rows.Close() }()

	disabled := make([]int64, 0, len(userIDs))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan disabled user id: %w", err)
		}
		disabled = append(disabled, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate disabled user ids: %w", err)
	}
	slices.Sort(disabled)
	return disabled, nil
}
