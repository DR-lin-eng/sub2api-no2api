package domain

import (
	"errors"
)

type grokCredentialFailureSnapshotError struct {
	cause    error
	snapshot GrokCredentialMutationSnapshot
}

func (e *grokCredentialFailureSnapshotError) Error() string { return e.cause.Error() }

func (e *grokCredentialFailureSnapshotError) Unwrap() error { return e.cause }

func WithGrokCredentialFailureSnapshot(err error, account *Account) error {
	if err == nil || account == nil || !account.IsGrokOAuth() {
		return err
	}
	var existing *grokCredentialFailureSnapshotError
	if errors.As(err, &existing) {
		return err
	}
	return &grokCredentialFailureSnapshotError{cause: err, snapshot: InternalGrokCredentialMutationSnapshot(account)}
}

func GrokCredentialFailureSnapshot(err error) (GrokCredentialMutationSnapshot, bool) {
	var snapshotErr *grokCredentialFailureSnapshotError
	if !errors.As(err, &snapshotErr) || snapshotErr == nil {
		return GrokCredentialMutationSnapshot{}, false
	}
	return snapshotErr.snapshot, true
}

func GrokOAuthRequestAccountEligibilityError(account *Account) error {
	if account == nil || !account.IsGrokOAuth() || !account.IsSchedulable() {
		return ErrOAuthRefreshAccountStateChanged
	}
	if account.ProxyID != nil && account.Proxy == nil {
		return ErrGrokOAuthConfiguredProxyMissing
	}
	return nil
}

var ErrGrokOAuthRefreshTokenMissing = errors.New("grok oauth refresh token is missing")
var ErrGrokOAuthConfiguredProxyMissing = errors.New("grok oauth configured proxy is missing")
