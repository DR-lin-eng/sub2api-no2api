package domain

type VideoBalanceCapture struct {
	HoldKey  string
	Billing  *UsageBillingCommand
	UsageLog *UsageLog
}

type VideoBalanceCaptureResult struct {
	Record  *BalanceHoldRecord
	Billing *UsageBillingApplyResult
}
