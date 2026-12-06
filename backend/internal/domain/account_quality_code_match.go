package domain

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/qualityrender"
)

// AccountQualityCodeMatch records the policy used for this particular answer.
// Historical records retain the old verdict even after an administrator edits it.
type AccountQualityCodeMatch struct {
	qualityrender.CodeMatch
	NormalClass string `json:"normal_class"`
}
