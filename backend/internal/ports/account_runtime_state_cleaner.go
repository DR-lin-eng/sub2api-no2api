package ports

type AccountRuntimeStateCleaner interface {
	DeleteAccountRuntimeState(accountID int64)
}
