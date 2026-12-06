package testutil

import (
	"context"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type LockingRenewalRepo struct {
	UserSubRepoNoop
	mu        sync.Mutex
	Stale     domain.UserSubscription `json:"-" yaml:"-"`
	Current   domain.UserSubscription `json:"-" yaml:"-"`
	LockReads int                     `json:"-" yaml:"-"`
}

func (r *LockingRenewalRepo) ExistsByUserIDAndGroupID(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *LockingRenewalRepo) GetByUserIDAndGroupID(context.Context, int64, int64) (*domain.UserSubscription, error) {
	copy := r.Stale
	return &copy, nil
}

func (r *LockingRenewalRepo) GetByID(_ context.Context, _ int64) (*domain.UserSubscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := r.Current
	return &copy, nil
}

func (r *LockingRenewalRepo) GetByIDForUpdate(_ context.Context, _ int64) (*domain.UserSubscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.LockReads++
	copy := r.Current
	return &copy, nil
}

func (r *LockingRenewalRepo) ExtendExpiry(_ context.Context, _ int64, expiresAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Current.ExpiresAt = expiresAt
	return nil
}

func (r *LockingRenewalRepo) UpdateStatus(_ context.Context, _ int64, status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Current.Status = status
	return nil
}

func (r *LockingRenewalRepo) UpdateNotes(_ context.Context, _ int64, notes string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Current.Notes = notes
	return nil
}

func (r *LockingRenewalRepo) Update(_ context.Context, sub *domain.UserSubscription) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Current = *sub
	return nil
}
