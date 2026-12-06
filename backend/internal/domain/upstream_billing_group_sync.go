package domain

// BillingGroupInfo contains the display text for the group bound to an API key.
type BillingGroupInfo struct {
	Name        string `json:"group_name"`
	Description string `json:"group_description"`
}
