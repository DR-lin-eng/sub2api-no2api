package repository

import (
	"context"
	"encoding/json"
	"errors"
)

// Voice ownership is scoped to the authenticated caller, group and original
// account. Only metadata returned by a successful create/update is stored.
func (r *accountRepository) SaveGrokVoice(ctx context.Context, user, key, group, account int64, id string, metadata []byte) error {
	result, err := r.sql.ExecContext(ctx, `INSERT INTO grok_voice_owners(user_id,api_key_id,group_id,account_id,voice_id,metadata)
 VALUES($1,$2,$3,$4,$5,$6::jsonb)
 ON CONFLICT(user_id,api_key_id,group_id,voice_id) DO UPDATE SET metadata=EXCLUDED.metadata
 WHERE grok_voice_owners.account_id=EXCLUDED.account_id`, user, key, group, account, id, string(metadata))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("voice binding conflict")
	}
	return nil
}

func (r *accountRepository) DeleteGrokVoice(ctx context.Context, user, key, group, account int64, id string) error {
	_, err := r.sql.ExecContext(ctx, `DELETE FROM grok_voice_owners WHERE user_id=$1 AND api_key_id=$2 AND group_id=$3 AND account_id=$4 AND voice_id=$5`, user, key, group, account, id)
	return err
}

func (r *accountRepository) GrokVoiceOwner(ctx context.Context, user, key, group int64, id string) (int64, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT account_id FROM grok_voice_owners WHERE user_id=$1 AND api_key_id=$2 AND group_id=$3 AND voice_id=$4`, user, key, group, id)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var account int64
	if rows.Next() {
		if err := rows.Scan(&account); err != nil {
			return 0, err
		}
	}
	return account, rows.Err()
}

func (r *accountRepository) ListGrokVoices(ctx context.Context, user, key, group int64, after string, limit int) ([]json.RawMessage, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT metadata FROM grok_voice_owners WHERE user_id=$1 AND api_key_id=$2 AND group_id=$3 AND voice_id>$4 ORDER BY voice_id LIMIT $5`, user, key, group, after, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]json.RawMessage, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, rows.Err()
}
