package service

import appsessions "github.com/DR-lin-eng/sub2api-no2api/internal/application/sessions"

// Compatibility names retain the pre-migration application API.
type DigestSessionStore = appsessions.DigestSessionStore

var NewDigestSessionStore = appsessions.NewDigestSessionStore
