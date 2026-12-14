package ports

// BalanceAlertSink receives only upstream account IDs. Neither gateway error
// handling nor the balance probe waits for network delivery.
type BalanceAlertSink interface {
	BalanceAlertsEnabled() bool
	NotifyBalance(accountID int64)
}
