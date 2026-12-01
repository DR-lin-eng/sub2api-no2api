//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVertexAPIHost(t *testing.T) {
	t.Parallel()
	require.Equal(t, "aiplatform.googleapis.com", vertexAPIHost("global"))
	require.Equal(t, "aiplatform.us.rep.googleapis.com", vertexAPIHost("us"))
	require.Equal(t, "aiplatform.eu.rep.googleapis.com", vertexAPIHost("eu"))
	require.Equal(t, "us-central1-aiplatform.googleapis.com", vertexAPIHost("us-central1"))
}

func TestBuildVertexGeminiURLMultiRegionKeepsLocationPath(t *testing.T) {
	t.Parallel()
	u, err := buildVertexGeminiURL("proj", "eu", "gemini-2.5-pro", "generateContent", false)
	require.NoError(t, err)
	require.Equal(t, "https://aiplatform.eu.rep.googleapis.com/v1/projects/proj/locations/eu/publishers/google/models/gemini-2.5-pro:generateContent", u)
}
