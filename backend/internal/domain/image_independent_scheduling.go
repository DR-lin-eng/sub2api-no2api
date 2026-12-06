package domain

import (
	"context"
)

type ImageIndependentSchedulingKey struct{}

type ImageSchedulingPolicy struct {
	Enabled      bool `json:"-" yaml:"-"`
	ImageRequest bool `json:"-" yaml:"-"`
}

func ImageIndependentSchedulingFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	policy, _ := ctx.Value(ImageIndependentSchedulingKey{}).(ImageSchedulingPolicy)
	return policy.Enabled && policy.ImageRequest
}
