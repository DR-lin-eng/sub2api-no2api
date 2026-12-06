//go:build unit

package content

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func typeSafeModerationAnswers(score float64) map[string]any {
	answers := make(map[string]any, len(typeSafeModerationRules))
	for category := range typeSafeModerationRules {
		answers[category] = map[string]any{"type": "noul", "noul": score}
	}
	return answers
}

func TestContentModerationEngineDefaultsToOpenAI(t *testing.T) {
	cfg := &ContentModerationConfig{}
	cfg.normalize()
	require.Equal(t, domain.ContentModerationEngineOpenAI, cfg.Engine)

	cfg = &ContentModerationConfig{Engine: "unknown"}
	cfg.normalize()
	require.Equal(t, domain.ContentModerationEngineOpenAI, cfg.Engine)
}

func TestCallTypeSafeModerationMapsNoulScores(t *testing.T) {
	var got typeSafeModerationRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/systemone", r.URL.Path)
		require.Equal(t, "Bearer ts-key", r.Header.Get("Authorization"))
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		answers := typeSafeModerationAnswers(0.01)
		answers["violence"] = map[string]any{"type": "noul", "noul": 0.93}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "ts-1", "answers": answers})
	}))
	defer server.Close()

	cfg := DefaultContentModerationConfig()
	cfg.Engine = domain.ContentModerationEngineTypeSafe
	cfg.BaseURL = server.URL
	cfg.Model = "ts-1"
	svc := NewContentModerationService(nil, nil, nil, nil, nil, nil, nil)
	status := 0
	input := []moderationAPIInputPart{{Type: "text", Text: "hello"}, {Type: "image_url"}, {Type: "text", Text: "world"}}
	result, err := svc.callModerationOnceWithInput(context.Background(), cfg, "ts-key", input, &status)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "hello\nworld", got.State)
	require.Equal(t, "ts-1", got.Model)
	require.Len(t, got.Questions, len(typeSafeModerationRules))
	require.InDelta(t, 0.93, result.CategoryScores["violence"], 1e-9)

	flagged, category, _ := evaluateModerationScores(result.CategoryScores, map[string]float64{"violence": 0.5, "hate": 0.5})
	require.True(t, flagged)
	require.Equal(t, "violence", category)
}

func TestCallTypeSafeModerationRejectsInvalidOrMissingInput(t *testing.T) {
	svc := NewContentModerationService(nil, nil, nil, nil, nil, nil, nil)
	cfg := DefaultContentModerationConfig()
	cfg.Engine = domain.ContentModerationEngineTypeSafe
	_, err := svc.callModerationOnceWithInput(context.Background(), cfg, "k", []moderationAPIInputPart{{Type: "image_url"}}, nil)
	require.ErrorIs(t, err, errTypeSafeModerationNoText)

	answers := typeSafeModerationAnswers(0.1)
	answers["hate"] = map[string]any{"type": "noul", "noul": 1.5}
	body, _ := json.Marshal(map[string]any{"model": "m", "answers": answers})
	_, err = parseTypeSafeModerationScores(body)
	require.Error(t, err)

	delete(answers, "hate")
	body, _ = json.Marshal(map[string]any{"model": "m", "answers": answers})
	_, err = parseTypeSafeModerationScores(body)
	require.Error(t, err)
}

func TestUpdateContentModerationConfigRejectsUnknownEngine(t *testing.T) {
	svc := NewContentModerationService(&testutil.ContentModerationTestSettingRepo{Values: map[string]string{}}, &testutil.ContentModerationTestRepo{}, nil, nil, nil, nil, nil)
	engine := "bogus"
	_, err := svc.UpdateConfig(context.Background(), UpdateContentModerationConfigInput{Engine: &engine})
	require.ErrorIs(t, err, ErrContentModerationEngineInvalid)
}
