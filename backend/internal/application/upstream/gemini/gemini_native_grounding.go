package gemini

import (
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/tidwall/gjson"
)

func geminiPerQueryGrounding(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndexByte(model, '/'); i >= 0 {
		model = model[i+1:]
	}
	version, ok := strings.CutPrefix(model, "gemini-")
	end := strings.IndexAny(version, ".-")
	if !ok || end < 0 {
		return false
	}
	major, err := strconv.Atoi(version[:end])
	return err == nil && major >= 3
}

func configuredGeminiGroundingPrice(key *domain.APIKey) *float64 {
	if key == nil || key.Group == nil || key.Group.Platform != domain.PlatformGemini {
		return nil
	}
	price := key.Group.SearchPricePer1k
	if price == nil || *price <= 0 {
		return nil
	}
	return price
}

type geminiGroundingQueries map[string]struct{}

func (q *geminiGroundingQueries) observe(data []byte) {
	candidates := gjson.GetBytes(data, "candidates")
	if !candidates.IsArray() {
		return
	}
	candidates.ForEach(func(_, candidate gjson.Result) bool {
		queries := candidate.Get("groundingMetadata.webSearchQueries")
		if !queries.IsArray() {
			return true
		}
		queries.ForEach(func(_, query gjson.Result) bool {
			if text := strings.TrimSpace(query.Str); query.Type == gjson.String && text != "" {
				if *q == nil {
					*q = make(geminiGroundingQueries)
				}
				(*q)[text] = struct{}{}
			}
			return true
		})
		return true
	})
}
