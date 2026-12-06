package scheduler

import "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

var ErrSchedulerBucketRetired = domain.ErrSchedulerBucketRetired

var ErrSchedulerBucketWriteFenced = domain.ErrSchedulerBucketWriteFenced

var ErrSchedulerGroupLifecycleLeaseInvalid = domain.ErrSchedulerGroupLifecycleLeaseInvalid

var ErrSchedulerGroupLifecycleLeaseLost = domain.ErrSchedulerGroupLifecycleLeaseLost

var ParseSchedulerBucket = domain.ParseSchedulerBucket
