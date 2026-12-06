package settings

import "github.com/DR-lin-eng/sub2api-no2api/internal/domain"

type OpsQueryMode = domain.OpsQueryMode

var ParseOpsQueryMode = domain.ParseOpsQueryMode

const OpsQueryModeAuto = domain.OpsQueryModeAuto
const OpsQueryModeRaw = domain.OpsQueryModeRaw
const OpsQueryModePreagg = domain.OpsQueryModePreagg
