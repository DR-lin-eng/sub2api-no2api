package testutil

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type InMemoryIdempotencyRepo struct {
	Mu     sync.Mutex `json:"-" yaml:"-"`
	nextID int64
	Data   map[string]*domain.IdempotencyRecord `json:"-" yaml:"-"`
}

func NewInMemoryIdempotencyRepo() *InMemoryIdempotencyRepo {
	return &InMemoryIdempotencyRepo{
		nextID: 1,
		Data:   make(map[string]*domain.IdempotencyRecord),
	}
}

func (r *InMemoryIdempotencyRepo) Key(scope, hash string) string {
	return scope + "|" + hash
}

func CloneRecord(in *domain.IdempotencyRecord) *domain.IdempotencyRecord {
	if in == nil {
		return nil
	}
	out := *in
	if in.ResponseStatus != nil {
		v := *in.ResponseStatus
		out.ResponseStatus = &v
	}
	if in.ResponseBody != nil {
		v := *in.ResponseBody
		out.ResponseBody = &v
	}
	if in.ErrorReason != nil {
		v := *in.ErrorReason
		out.ErrorReason = &v
	}
	if in.LockedUntil != nil {
		v := *in.LockedUntil
		out.LockedUntil = &v
	}
	return &out
}

func (r *InMemoryIdempotencyRepo) CreateProcessing(_ context.Context, record *domain.IdempotencyRecord) (bool, error) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	k := r.Key(record.Scope, record.IdempotencyKeyHash)
	if _, ok := r.Data[k]; ok {
		return false, nil
	}
	rec := CloneRecord(record)
	rec.ID = r.nextID
	rec.CreatedAt = time.Now()
	rec.UpdatedAt = rec.CreatedAt
	r.nextID++
	r.Data[k] = rec
	record.ID = rec.ID
	record.CreatedAt = rec.CreatedAt
	record.UpdatedAt = rec.UpdatedAt
	return true, nil
}

func (r *InMemoryIdempotencyRepo) GetByScopeAndKeyHash(_ context.Context, scope, keyHash string) (*domain.IdempotencyRecord, error) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	return CloneRecord(r.Data[r.Key(scope, keyHash)]), nil
}

func (r *InMemoryIdempotencyRepo) TryReclaim(_ context.Context, id int64, fromStatus string, now, newLockedUntil, newExpiresAt time.Time) (bool, error) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	for _, rec := range r.Data {
		if rec.ID != id {
			continue
		}
		if rec.Status != fromStatus {
			return false, nil
		}
		if rec.LockedUntil != nil && rec.LockedUntil.After(now) {
			return false, nil
		}
		rec.Status = domain.IdempotencyStatusProcessing
		rec.LockedUntil = &newLockedUntil
		rec.ExpiresAt = newExpiresAt
		rec.ErrorReason = nil
		rec.UpdatedAt = time.Now()
		return true, nil
	}
	return false, nil
}

func (r *InMemoryIdempotencyRepo) ExtendProcessingLock(_ context.Context, id int64, requestFingerprint string, newLockedUntil, newExpiresAt time.Time) (bool, error) {
	r.Mu.Lock()
	defer r.Mu.Unlock()

	for _, rec := range r.Data {
		if rec.ID != id {
			continue
		}
		if rec.Status != domain.IdempotencyStatusProcessing || rec.RequestFingerprint != requestFingerprint {
			return false, nil
		}
		rec.LockedUntil = &newLockedUntil
		rec.ExpiresAt = newExpiresAt
		rec.UpdatedAt = time.Now()
		return true, nil
	}
	return false, nil
}

func (r *InMemoryIdempotencyRepo) MarkSucceeded(_ context.Context, id int64, responseStatus int, responseBody string, expiresAt time.Time) error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	for _, rec := range r.Data {
		if rec.ID != id {
			continue
		}
		rec.Status = domain.IdempotencyStatusSucceeded
		rec.LockedUntil = nil
		rec.ExpiresAt = expiresAt
		rec.UpdatedAt = time.Now()
		rec.ErrorReason = nil
		rec.ResponseStatus = &responseStatus
		rec.ResponseBody = &responseBody
		return nil
	}
	return errors.New("record not found")
}

func (r *InMemoryIdempotencyRepo) MarkFailedRetryable(_ context.Context, id int64, errorReason string, lockedUntil, expiresAt time.Time) error {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	for _, rec := range r.Data {
		if rec.ID != id {
			continue
		}
		rec.Status = domain.IdempotencyStatusFailedRetryable
		rec.LockedUntil = &lockedUntil
		rec.ExpiresAt = expiresAt
		rec.UpdatedAt = time.Now()
		rec.ErrorReason = &errorReason
		return nil
	}
	return errors.New("record not found")
}

func (r *InMemoryIdempotencyRepo) DeleteExpired(_ context.Context, now time.Time, _ int) (int64, error) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	var deleted int64
	for k, rec := range r.Data {
		if !rec.ExpiresAt.After(now) {
			delete(r.Data, k)
			deleted++
		}
	}
	return deleted, nil
}

type FailingIdempotencyRepo struct{}

func (FailingIdempotencyRepo) CreateProcessing(context.Context, *domain.IdempotencyRecord) (bool, error) {
	return false, errors.New("store unavailable")
}

func (FailingIdempotencyRepo) GetByScopeAndKeyHash(context.Context, string, string) (*domain.IdempotencyRecord, error) {
	return nil, errors.New("store unavailable")
}

func (FailingIdempotencyRepo) TryReclaim(context.Context, int64, string, time.Time, time.Time, time.Time) (bool, error) {
	return false, errors.New("store unavailable")
}

func (FailingIdempotencyRepo) ExtendProcessingLock(context.Context, int64, string, time.Time, time.Time) (bool, error) {
	return false, errors.New("store unavailable")
}

func (FailingIdempotencyRepo) MarkSucceeded(context.Context, int64, int, string, time.Time) error {
	return errors.New("store unavailable")
}

func (FailingIdempotencyRepo) MarkFailedRetryable(context.Context, int64, string, time.Time, time.Time) error {
	return errors.New("store unavailable")
}

func (FailingIdempotencyRepo) DeleteExpired(context.Context, time.Time, int) (int64, error) {
	return 0, errors.New("store unavailable")
}
