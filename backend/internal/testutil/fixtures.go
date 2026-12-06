//go:build unit

package testutil

import (
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// NewTestUser 创建一个可用的测试用户，可通过 opts 覆盖默认值。
func NewTestUser(opts ...func(*domain.User)) *domain.User {
	u := &domain.User{
		ID:          1,
		Email:       "test@example.com",
		Username:    "testuser",
		Role:        "user",
		Balance:     100.0,
		Concurrency: 5,
		Status:      domain.StatusActive,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	for _, opt := range opts {
		opt(u)
	}
	return u
}

// NewTestAccount 创建一个可用的测试账户，可通过 opts 覆盖默认值。
func NewTestAccount(opts ...func(*domain.Account)) *domain.Account {
	a := &domain.Account{
		ID:          1,
		Name:        "test-account",
		Platform:    domain.PlatformAnthropic,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 5,
		Priority:    1,
	}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

// NewTestAPIKey 创建一个可用的测试 API Key，可通过 opts 覆盖默认值。
func NewTestAPIKey(opts ...func(*domain.APIKey)) *domain.APIKey {
	groupID := int64(1)
	k := &domain.APIKey{
		ID:        1,
		UserID:    1,
		Key:       "sk-test-key-12345678",
		Name:      "test-key",
		GroupID:   &groupID,
		Status:    domain.StatusActive,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	for _, opt := range opts {
		opt(k)
	}
	return k
}

// NewTestGroup 创建一个可用的测试分组，可通过 opts 覆盖默认值。
func NewTestGroup(opts ...func(*domain.Group)) *domain.Group {
	g := &domain.Group{
		ID:       1,
		Platform: domain.PlatformAnthropic,
		Status:   domain.StatusActive,
		Hydrated: true,
	}
	for _, opt := range opts {
		opt(g)
	}
	return g
}
