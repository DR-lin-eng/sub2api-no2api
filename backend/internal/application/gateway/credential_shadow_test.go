package gateway

import (
	"context"

	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
)

func newStubCredRepo(parent *domain.Account) ports.AccountRepository {
	return &stubCredRepo{parent: parent}
}

// stubCredRepo 是最小化 AccountRepository stub，仅实现 GetByID，供 credential_shadow_test 使用。
// 嵌入接口满足完整方法集；未实现的方法若被调用会 panic，从而快速暴露误调用。
type stubCredRepo struct {
	ports.AccountRepository
	parent *domain.Account
}

func (s *stubCredRepo) GetByID(_ context.Context, _ int64) (*domain.Account, error) {
	return s.parent, nil
}
