package service

import appupdate "github.com/DR-lin-eng/sub2api-no2api/internal/application/update"

// Compatibility names retain the pre-migration application API.
var NewUpdateService = appupdate.NewUpdateService

var ProvideUpdateService = appupdate.ProvideUpdateService

type UpdateService = appupdate.UpdateService

const UpdateSigningPublicKey = appupdate.UpdateSigningPublicKey
