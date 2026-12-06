package accounts

import (
	"context"
)

// QualityArtifact is the immutable result of rendering an account's generated
// SVG/HTML. The quality service assigns the verdict from source-code matching.
type QualityArtifact struct {
	Label        string
	Confidence   float64
	ModelVersion string
	PNG          []byte
	WebP         []byte
}

type AccountQualityArtifactProcessor interface {
	Process(context.Context, string) (*QualityArtifact, error)
}
