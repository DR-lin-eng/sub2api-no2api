package domain

type UserSubscriptionListFilter struct {
	UserID       *int64
	GroupID      *int64
	Status       string
	Platform     string
	SortBy       string
	SortOrder    string
	ExpiringSoon bool
}
