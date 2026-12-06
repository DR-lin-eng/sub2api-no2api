package refresh

type ProviderConfigurationRefreshError struct {
	Err error `json:"-" yaml:"-"`
}

type ProviderCycleContainmentRefreshError struct {
	Err error `json:"-" yaml:"-"`
}

func (e *ProviderConfigurationRefreshError) Error() string {
	return "provider OAuth configuration rejected"
}

func (e *ProviderCycleContainmentRefreshError) Error() string {
	return "provider OAuth failure contained for this cycle"
}

func (e *ProviderCycleContainmentRefreshError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (e *ProviderConfigurationRefreshError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}
