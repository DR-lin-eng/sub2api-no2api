// Package protocol provides business logic and domain services for the application.
package domain

const (
	// AccountAutoEnableSourceExtraKey marks a persistent scheduling pause that
	// may be reversed by a narrowly scoped automatic recovery policy.
	AccountAutoEnableSourceExtraKey = "account_auto_enable_source"
	// AccountAutoEnableAtExtraKey stores the upstream-confirmed quota reset Unix time.
	AccountAutoEnableAtExtraKey = "account_auto_enable_at"
	// AccountAutoEnableSourceOpenAIOAuthFailure identifies the OAuth failure circuit.
	AccountAutoEnableSourceOpenAIOAuthFailure = "openai_oauth_failure_circuit"
)
