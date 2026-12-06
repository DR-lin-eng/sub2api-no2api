package scheduler

import (
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// openAIUpstreamChannelKey groups API-key accounts by their normalized upstream
// endpoint. Subscription accounts remain independent because they do not share
// an upstream API-key channel even when their request host is the same.
func OpenAIUpstreamChannelKey(account *domain.Account) string {
	if account == nil {
		return "account:nil"
	}
	if account.Type != domain.AccountTypeAPIKey {
		return "account:" + strconv.FormatInt(account.ID, 10)
	}

	var baseURL string
	switch account.Platform {
	case domain.PlatformGrok:
		baseURL = account.GetGrokBaseURL()
	default:
		baseURL = account.GetOpenAIBaseURL()
	}
	return "apikey:" + account.Platform + ":" + NormalizeOpenAIUpstreamEndpoint(baseURL)
}

func NormalizeOpenAIUpstreamEndpoint(raw string) string {
	raw = strings.TrimSpace(raw)
	if normalized, ok := normalizeCommonHTTPUpstreamEndpoint(raw); ok {
		return normalized
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil || parsed.Scheme == "" || parsed.Hostname() == "" {
		return strings.ToLower(strings.TrimRight(raw, "/"))
	}

	scheme := strings.ToLower(parsed.Scheme)
	hostname := strings.ToLower(parsed.Hostname())
	if strings.Contains(hostname, ":") {
		hostname = "[" + hostname + "]"
	}
	port := parsed.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	host := hostname
	if port != "" {
		host += ":" + port
	}
	path := strings.TrimRight(parsed.EscapedPath(), "/")
	path = strings.TrimSuffix(path, "/v1")
	return scheme + "://" + host + path
}

func normalizeCommonHTTPUpstreamEndpoint(raw string) (string, bool) {
	if strings.ContainsAny(raw, "%\\ \t\r\n") {
		return "", false
	}
	schemeEnd := strings.Index(raw, "://")
	if schemeEnd <= 0 {
		return "", false
	}
	scheme := raw[:schemeEnd]
	switch {
	case strings.EqualFold(scheme, "https"):
		scheme = "https"
	case strings.EqualFold(scheme, "http"):
		scheme = "http"
	default:
		return "", false
	}

	rest := raw[schemeEnd+3:]
	authorityEnd := len(rest)
	if idx := strings.IndexAny(rest, "/?#"); idx >= 0 {
		authorityEnd = idx
	}
	authority := rest[:authorityEnd]
	if authority == "" || strings.ContainsAny(authority, "@[]") {
		return "", false
	}

	host, port := authority, ""
	if colon := strings.LastIndexByte(authority, ':'); colon >= 0 {
		if strings.IndexByte(authority, ':') != colon {
			return "", false
		}
		host, port = authority[:colon], authority[colon+1:]
		if host == "" || port == "" {
			return "", false
		}
		for _, digit := range port {
			if digit < '0' || digit > '9' {
				return "", false
			}
		}
	}
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}

	path := ""
	if authorityEnd < len(rest) && rest[authorityEnd] == '/' {
		path = rest[authorityEnd:]
		if end := strings.IndexAny(path, "?#"); end >= 0 {
			path = path[:end]
		}
		path = strings.TrimRight(path, "/")
		path = strings.TrimSuffix(path, "/v1")
	}

	host = strings.ToLower(host)
	var normalized strings.Builder
	normalized.Grow(len(raw))
	_, _ = normalized.WriteString(scheme)
	_, _ = normalized.WriteString("://")
	_, _ = normalized.WriteString(host)
	if port != "" {
		_ = normalized.WriteByte(':')
		_, _ = normalized.WriteString(port)
	}
	_, _ = normalized.WriteString(path)
	return normalized.String(), true
}

type openAIChannelCandidateGroup struct {
	key        string
	candidates []gatewayprotocol.OpenAIAccountCandidateScore
}

type openAICandidatePriorityLevel struct {
	streamTier int
	priority   int
}

func openAICandidatePriorityLevelFor(candidate gatewayprotocol.OpenAIAccountCandidateScore) openAICandidatePriorityLevel {
	return openAICandidatePriorityLevel{
		streamTier: openAICandidateStreamTier(candidate),
		priority:   gatewayprotocol.OpenAIAccountSchedulingPriority(candidate.Account),
	}
}

func openAICandidateChannelKey(candidate gatewayprotocol.OpenAIAccountCandidateScore) string {
	if candidate.ChannelKey != "" {
		return candidate.ChannelKey
	}
	return OpenAIUpstreamChannelKey(candidate.Account)
}

func hasMultipleOpenAIAPIKeyChannels(candidates []gatewayprotocol.OpenAIAccountCandidateScore) bool {
	firstChannel := ""
	for _, candidate := range candidates {
		if candidate.Account == nil || candidate.Account.Type != domain.AccountTypeAPIKey {
			continue
		}
		channel := openAICandidateChannelKey(candidate)
		if firstChannel == "" {
			firstChannel = channel
			continue
		}
		if channel != firstChannel {
			return true
		}
	}
	return false
}

func groupOpenAIAccountCandidatesByChannel(candidates []gatewayprotocol.OpenAIAccountCandidateScore) []openAIChannelCandidateGroup {
	if len(candidates) == 0 {
		return nil
	}
	capacityHint := min(len(candidates), 32)
	groups := make([]openAIChannelCandidateGroup, 0, capacityHint)
	groupIndex := make(map[string]int, capacityHint)
	keys := make([]string, len(candidates))
	counts := make([]int, 0, capacityHint)
	for i, candidate := range candidates {
		key := openAICandidateChannelKey(candidate)
		keys[i] = key
		idx, ok := groupIndex[key]
		if !ok {
			idx = len(groups)
			groupIndex[key] = idx
			groups = append(groups, openAIChannelCandidateGroup{key: key})
			counts = append(counts, 0)
		}
		counts[idx]++
	}
	for i := range groups {
		groups[i].candidates = make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, counts[i])
	}
	for i, candidate := range candidates {
		idx := groupIndex[keys[i]]
		groups[idx].candidates = append(groups[idx].candidates, candidate)
	}
	return groups
}

func openAICandidatePriorityLevels(candidates []gatewayprotocol.OpenAIAccountCandidateScore) []openAICandidatePriorityLevel {
	if len(candidates) == 0 {
		return nil
	}
	levels := make([]openAICandidatePriorityLevel, 0, min(len(candidates), 8))
	seen := make(map[openAICandidatePriorityLevel]struct{}, min(len(candidates), 8))
	for _, candidate := range candidates {
		priority := openAICandidatePriorityLevelFor(candidate)
		if _, ok := seen[priority]; ok {
			continue
		}
		seen[priority] = struct{}{}
		levels = append(levels, priority)
	}
	sort.Slice(levels, func(i, j int) bool {
		if levels[i].streamTier != levels[j].streamTier {
			return levels[i].streamTier < levels[j].streamTier
		}
		return levels[i].priority < levels[j].priority
	})
	return levels
}

// selectTopKOpenAICandidatesByChannel fills top-K in channel rounds. The best
// account from each upstream is considered before a second account from an
// already represented upstream, preventing a large channel from crowding every
// other channel out of the candidate pool.
func SelectTopKOpenAICandidatesByChannel(candidates []gatewayprotocol.OpenAIAccountCandidateScore, topK int) []gatewayprotocol.OpenAIAccountCandidateScore {
	if len(candidates) == 0 {
		return nil
	}
	if topK <= 0 {
		topK = 1
	}
	if topK > len(candidates) {
		topK = len(candidates)
	}

	priorityLevels := openAICandidatePriorityLevels(candidates)
	if len(priorityLevels) <= 1 {
		return selectTopKOpenAICandidatesByChannelWithinPriority(candidates, topK)
	}

	selected := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, topK)
	for _, priority := range priorityLevels {
		priorityCandidates := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(candidates))
		for _, candidate := range candidates {
			if openAICandidatePriorityLevelFor(candidate) == priority {
				priorityCandidates = append(priorityCandidates, candidate)
			}
		}
		remaining := topK - len(selected)
		selected = append(selected, selectTopKOpenAICandidatesByChannelWithinPriority(priorityCandidates, remaining)...)
		if len(selected) >= topK {
			break
		}
	}
	return selected
}

func selectTopKOpenAICandidatesByChannelWithinPriority(candidates []gatewayprotocol.OpenAIAccountCandidateScore, topK int) []gatewayprotocol.OpenAIAccountCandidateScore {
	if len(candidates) == 0 || topK <= 0 {
		return nil
	}
	if !hasMultipleOpenAIAPIKeyChannels(candidates) {
		return SelectTopKOpenAICandidates(candidates, topK)
	}
	if topK > len(candidates) {
		topK = len(candidates)
	}

	groups := groupOpenAIAccountCandidatesByChannel(candidates)
	for i := range groups {
		// Only top-K entries from one channel can contribute to the final top-K.
		// The bounded selector keeps small pools allocation-light and preserves
		// O(n log k) behavior for channels containing large account pools.
		groups[i].candidates = SelectTopKOpenAICandidates(groups[i].candidates, topK)
	}

	selected := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, topK)
	for round := 0; len(selected) < topK; round++ {
		roundCandidates := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(groups))
		for _, group := range groups {
			if round < len(group.candidates) {
				roundCandidates = append(roundCandidates, group.candidates[round])
			}
		}
		if len(roundCandidates) == 0 {
			break
		}
		remaining := topK - len(selected)
		roundCandidates = SelectTopKOpenAICandidates(roundCandidates, remaining)
		selected = append(selected, roundCandidates...)
	}
	return selected
}

func finiteOpenAICandidateScore(score float64) float64 {
	if math.IsNaN(score) || math.IsInf(score, 0) {
		return 0
	}
	return score
}

func openAICandidateSchedulingShare(candidate gatewayprotocol.OpenAIAccountCandidateScore) float64 {
	if candidate.Account == nil {
		return 1
	}
	share := candidate.Account.EffectiveLoadFactor()
	if share < 1 {
		share = 1
	}
	return float64(share)
}

func minFiniteOpenAICandidateScore(candidates []gatewayprotocol.OpenAIAccountCandidateScore) float64 {
	if len(candidates) == 0 {
		return 0
	}
	minScore := finiteOpenAICandidateScore(candidates[0].Score)
	for i := 1; i < len(candidates); i++ {
		if score := finiteOpenAICandidateScore(candidates[i].Score); score < minScore {
			minScore = score
		}
	}
	return minScore
}

func openAICandidateWeight(candidate gatewayprotocol.OpenAIAccountCandidateScore, minScore float64) float64 {
	quality := finiteOpenAICandidateScore(candidate.Score) - minScore + 1
	weight := quality * openAICandidateSchedulingShare(candidate)
	if math.IsNaN(weight) || math.IsInf(weight, 0) || weight <= 0 {
		return 1
	}
	return weight
}

func openAICandidateWeights(candidates []gatewayprotocol.OpenAIAccountCandidateScore) []float64 {
	weights := make([]float64, len(candidates))
	if len(candidates) == 0 {
		return weights
	}
	minScore := minFiniteOpenAICandidateScore(candidates)
	for i, candidate := range candidates {
		weights[i] = openAICandidateWeight(candidate, minScore)
	}
	return weights
}

func weightedOpenAIIndex(weights []float64, rng *openAISelectionRNG) int {
	if len(weights) <= 1 {
		return 0
	}
	total := 0.0
	for _, weight := range weights {
		total += weight
	}
	if total <= 0 || math.IsNaN(total) || math.IsInf(total, 0) {
		return int(rng.nextUint64() % uint64(len(weights)))
	}
	target := rng.nextFloat64() * total
	accumulated := 0.0
	for i, weight := range weights {
		accumulated += weight
		if target < accumulated {
			return i
		}
	}
	return len(weights) - 1
}

func openAIChannelWeight(group openAIChannelCandidateGroup, minScore float64) float64 {
	if len(group.candidates) == 0 {
		return 0
	}
	maxAccountWeight := 0.0
	for _, candidate := range group.candidates {
		if weight := openAICandidateWeight(candidate, minScore); weight > maxAccountWeight {
			maxAccountWeight = weight
		}
	}
	// Explicit account share remains linear. Channel cardinality is moderated so
	// adding equivalent keys behind one upstream does not multiply its traffic.
	return math.Max(1, maxAccountWeight) * math.Sqrt(float64(len(group.candidates)))
}

// buildOpenAIChannelAwareWeightedSelectionOrder creates a weighted channel
// permutation per round, then picks one weighted account from every channel in
// that round. Retries therefore cross upstream boundaries before returning to
// another account on the same upstream.
func buildOpenAIChannelAwareWeightedSelectionOrder(
	candidates []gatewayprotocol.OpenAIAccountCandidateScore,
	req domain.OpenAIAccountScheduleRequest,
) []gatewayprotocol.OpenAIAccountCandidateScore {
	if len(candidates) <= 1 {
		return append([]gatewayprotocol.OpenAIAccountCandidateScore(nil), candidates...)
	}
	if !hasMultipleOpenAIAPIKeyChannels(candidates) {
		return buildOpenAILegacyWeightedSelectionOrder(candidates, req)
	}

	groups := groupOpenAIAccountCandidatesByChannel(candidates)
	minScore := minFiniteOpenAICandidateScore(candidates)
	rng := newOpenAISelectionRNG(deriveOpenAISelectionSeed(req))
	order := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(candidates))
	for len(groups) > 0 {
		roundGroups := append([]openAIChannelCandidateGroup(nil), groups...)
		channelOrder := make([]openAIChannelCandidateGroup, 0, len(roundGroups))
		for len(roundGroups) > 0 {
			weights := make([]float64, len(roundGroups))
			for i, group := range roundGroups {
				weights[i] = openAIChannelWeight(group, minScore)
			}
			idx := weightedOpenAIIndex(weights, &rng)
			channelOrder = append(channelOrder, roundGroups[idx])
			roundGroups = append(roundGroups[:idx], roundGroups[idx+1:]...)
		}

		remaining := make([]openAIChannelCandidateGroup, 0, len(groups))
		for _, selectedGroup := range channelOrder {
			idx := -1
			for i := range groups {
				if groups[i].key == selectedGroup.key {
					idx = i
					break
				}
			}
			if idx < 0 || len(groups[idx].candidates) == 0 {
				continue
			}
			accountWeights := openAICandidateWeights(groups[idx].candidates)
			accountIdx := weightedOpenAIIndex(accountWeights, &rng)
			order = append(order, groups[idx].candidates[accountIdx])
			groups[idx].candidates = append(groups[idx].candidates[:accountIdx], groups[idx].candidates[accountIdx+1:]...)
		}
		for _, group := range groups {
			if len(group.candidates) > 0 {
				remaining = append(remaining, group)
			}
		}
		groups = remaining
	}
	return order
}

func buildOpenAILegacyWeightedSelectionOrder(
	candidates []gatewayprotocol.OpenAIAccountCandidateScore,
	req domain.OpenAIAccountScheduleRequest,
) []gatewayprotocol.OpenAIAccountCandidateScore {
	pool := append([]gatewayprotocol.OpenAIAccountCandidateScore(nil), candidates...)
	weights := openAICandidateWeights(pool)

	order := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(pool))
	rng := newOpenAISelectionRNG(deriveOpenAISelectionSeed(req))
	for len(pool) > 0 {
		selectedIdx := weightedOpenAIIndex(weights, &rng)
		order = append(order, pool[selectedIdx])
		pool = append(pool[:selectedIdx], pool[selectedIdx+1:]...)
		weights = append(weights[:selectedIdx], weights[selectedIdx+1:]...)
	}
	return order
}
