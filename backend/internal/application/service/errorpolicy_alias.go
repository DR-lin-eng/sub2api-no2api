package service

import errorpolicy "github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"

// Compatibility names retain the pre-migration application API.
var BindErrorPassthroughService = errorpolicy.BindErrorPassthroughService

type ErrorPassthroughService = errorpolicy.ErrorPassthroughService

var NewErrorPassthroughService = errorpolicy.NewErrorPassthroughService
