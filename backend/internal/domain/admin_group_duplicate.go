package domain

func CloneGroupModelPricing(value []ChannelModelPricing) []ChannelModelPricing {
	if value == nil {
		return nil
	}
	cloned := make([]ChannelModelPricing, len(value))
	for i := range value {
		cloned[i] = value[i].Clone()
	}
	return cloned
}
