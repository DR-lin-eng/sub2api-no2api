package repository

import "context"

// ListOpenAIAutoResetAccountIDs uses the small opt-in partial index and keyset
// pagination. It does not count every account or fetch credentials/group edges.
func (r *accountRepository) ListOpenAIAutoResetAccountIDs(ctx context.Context, after int64, limit int) ([]int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, `
 SELECT id FROM accounts
 WHERE id > $1 AND deleted_at IS NULL AND platform = 'openai'
 AND type = 'oauth' AND status = 'active' AND schedulable = true
 AND parent_account_id IS NULL AND extra @> '{"auto_reset_credit_enabled": true}'::jsonb
 ORDER BY id LIMIT $2`, after, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	ids := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
