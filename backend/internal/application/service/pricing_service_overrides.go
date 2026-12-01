package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
)

// aboveTierPricePattern 匹配 LiteLLM 长上下文绝对价字段名（input_cost_per_token_above_272k_tokens 等）。
// 带 _flex/_priority 后缀的变体与 cache 侧字段不参与折算。
var aboveTierPricePattern = regexp.MustCompile(`^(input|output)_cost_per_token_above_(\d+)k_tokens$`)

// tokenPriceOverrides 标记 override 文件显式写入（非负，含 0）的 token 单价字段。
type tokenPriceOverrides struct {
	input     bool
	output    bool
	cacheRead bool
}

// buildPricingData 解析目录正文并依次叠加 fallback、override 两层，返回合并结果与
// 叠加层文件指纹。指纹在读取之前采样：并发改文件只会让指纹落后于数据，下一轮会再次重建。
func (s *PricingService) buildPricingData(body []byte, applyCatalogCorrections bool) (map[string]*LiteLLMModelPricing, string, error) {
	fingerprint := s.customPricingFilesFingerprint()
	overrides := s.loadPricingOverrideEntries()
	data, err := s.parsePricingDataWithOverrides(body, overrides, applyCatalogCorrections)
	if err != nil {
		return nil, "", err
	}
	data = s.mergeFallbackPricingDataWithOverrides(data, overrides)
	if applyCatalogCorrections {
		s.correctCatalogPricingPreservingOverrides(data, overrides)
	}
	data = s.mergeOverrideOnlyModels(data, overrides)
	return data, fingerprint, nil
}

// correctCatalogPricingPreservingOverrides 执行默认目录的窄范围价格修正，但 override
// 文件显式写入的字段保留运营者的值；同条目未写入的字段仍采用修正后的价格。
func (s *PricingService) correctCatalogPricingPreservingOverrides(data map[string]*LiteLLMModelPricing, overrides map[string]json.RawMessage) {
	saved := make(map[string][]byte, len(overrides))
	for name, patch := range overrides {
		p := data[name]
		if p == nil {
			continue
		}
		if fields := overriddenPricingFields(p, patch); fields != nil {
			saved[name] = fields
		}
	}
	s.correctDefaultCatalogPricing(data)
	for name, fields := range saved {
		if p := data[name]; p != nil {
			_ = json.Unmarshal(fields, p)
		}
	}
}

// precorrectOverriddenCatalogEntries 对 override 触及的原始目录条目先执行默认目录修正，
// 把修正改动的字段写回原始条目。仅解析被 override 的少量条目。
func (s *PricingService) precorrectOverriddenCatalogEntries(rawData map[string]json.RawMessage, overrides map[string]json.RawMessage) {
	subset := make(map[string]json.RawMessage)
	for name := range overrides {
		if raw, ok := rawData[name]; ok {
			subset[name] = raw
		}
	}
	if len(subset) == 0 {
		return
	}
	body, err := json.Marshal(subset)
	if err != nil {
		return
	}
	parsed, err := s.parsePricingDataWithOverrides(body, nil, false)
	if err != nil {
		return
	}
	before := make(map[string]map[string]json.RawMessage, len(parsed))
	for name, p := range parsed {
		before[name] = pricingJSONFields(p)
	}
	s.correctDefaultCatalogPricing(parsed)
	for name, p := range parsed {
		changed := make(map[string]json.RawMessage)
		for key, value := range pricingJSONFields(p) {
			if !bytes.Equal(before[name][key], value) {
				changed[key] = value
			}
		}
		if len(changed) == 0 {
			continue
		}
		patch, err := json.Marshal(changed)
		if err != nil {
			continue
		}
		if merged, ok := mergePricingOverrideEntry(rawData[name], patch); ok {
			rawData[name] = merged
		}
	}
}

func pricingJSONFields(p *LiteLLMModelPricing) map[string]json.RawMessage {
	body, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil
	}
	return fields
}

// overriddenPricingFields 返回 p 中被 patch 写入的字段（JSON 对象），用于修正后回填。
func overriddenPricingFields(p *LiteLLMModelPricing, patch json.RawMessage) []byte {
	var patchKeys map[string]json.RawMessage
	if err := json.Unmarshal(patch, &patchKeys); err != nil || len(patchKeys) == 0 {
		return nil
	}
	current, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	var currentFields map[string]json.RawMessage
	if err := json.Unmarshal(current, &currentFields); err != nil {
		return nil
	}
	kept := make(map[string]json.RawMessage, len(patchKeys))
	for key := range patchKeys {
		if value, ok := currentFields[key]; ok {
			kept[key] = value
		}
	}
	if len(kept) == 0 {
		return nil
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return nil
	}
	return out
}

// loadPricingOverrideEntries 读取 override 文件的原始条目。未配置返回 nil；
// 读取或解析失败打日志并跳过，不影响目录加载。
func (s *PricingService) loadPricingOverrideEntries() map[string]json.RawMessage {
	if s == nil || s.cfg == nil {
		return nil
	}
	path := strings.TrimSpace(s.cfg.Pricing.OverrideFile)
	if path == "" {
		return nil
	}
	body, err := os.ReadFile(path)
	if err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Warning: override merge skipped: %v", err)
		return nil
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(body, &entries); err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Warning: override merge skipped: %v", err)
		return nil
	}
	return entries
}

// applyPricingOverrides 把 override 条目逐字段修补进已存在的原始条目。目录/回退都没有的
// 模型由 mergeOverrideOnlyModels 在两层合并后并入，避免挡住回退文件中的完整条目。
func applyPricingOverrides(rawData map[string]json.RawMessage, overrides map[string]json.RawMessage) (map[string]json.RawMessage, map[string]tokenPriceOverrides) {
	if len(overrides) == 0 {
		return rawData, nil
	}
	priceOverrides := make(map[string]tokenPriceOverrides, len(overrides))
	for name, patch := range overrides {
		base, ok := rawData[name]
		if !ok {
			continue
		}
		merged, valid := mergePricingOverrideEntry(base, patch)
		if !valid {
			logger.LegacyPrintf("service.pricing", "[Pricing] Warning: override entry %q skipped: not a JSON object", name)
			continue
		}
		rawData[name] = merged
		priceOverrides[name] = tokenPriceOverridesFromPatch(patch)
	}
	return rawData, priceOverrides
}

func tokenPriceOverridesFromPatch(patch json.RawMessage) tokenPriceOverrides {
	var fields map[string]json.RawMessage
	if json.Unmarshal(patch, &fields) != nil {
		return tokenPriceOverrides{}
	}
	explicitRate := func(field string) bool {
		var rate *float64
		return json.Unmarshal(fields[field], &rate) == nil && rate != nil && *rate >= 0
	}
	return tokenPriceOverrides{
		input:     explicitRate("input_cost_per_token"),
		output:    explicitRate("output_cost_per_token"),
		cacheRead: explicitRate("cache_read_input_token_cost"),
	}
}

// mergePricingOverrideEntry 在 JSON 字段层浅合并：patch 字段覆盖 base 同名字段，
// 值为 null 的字段从结果中删除。patch 不是 JSON 对象时返回 ok=false。
func mergePricingOverrideEntry(base, patch json.RawMessage) (json.RawMessage, bool) {
	var patchFields map[string]json.RawMessage
	if err := json.Unmarshal(patch, &patchFields); err != nil || patchFields == nil {
		return nil, false
	}
	merged := make(map[string]json.RawMessage, len(patchFields))
	if len(base) > 0 {
		if err := json.Unmarshal(base, &merged); err != nil || merged == nil {
			merged = make(map[string]json.RawMessage, len(patchFields))
		}
	}
	for k, v := range patchFields {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	out, err := json.Marshal(merged)
	if err != nil {
		return nil, false
	}
	return out, true
}

// mergeOverrideOnlyModels 把目录/回退都不存在的 override 模型作为独立条目并入（须自带价格字段），
// 仍未生效的条目打 WARN，避免模型名拼错时静默失效。
func (s *PricingService) mergeOverrideOnlyModels(data map[string]*LiteLLMModelPricing, overrides map[string]json.RawMessage) map[string]*LiteLLMModelPricing {
	if len(overrides) == 0 {
		return data
	}
	if data == nil {
		data = make(map[string]*LiteLLMModelPricing)
	}
	leftover := make(map[string]json.RawMessage)
	for name, patch := range overrides {
		if _, ok := data[name]; !ok {
			leftover[name] = patch
		}
	}
	if len(leftover) == 0 {
		return data
	}
	if body, err := json.Marshal(leftover); err == nil {
		if parsed, err := s.parsePricingDataWithOverrides(body, nil, false); err == nil {
			for name, pricing := range parsed {
				pricing.priceOverrides = tokenPriceOverridesFromPatch(leftover[name])
				data[name] = pricing
			}
		}
	}
	var missing []string
	for name := range leftover {
		if _, ok := data[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		logger.LegacyPrintf("service.pricing", "[Pricing] Warning: override had no effect for %d model(s): %s (unknown model name, or patch-only entry without price fields)", len(missing), strings.Join(missing, ", "))
	}
	return data
}

// deriveLongContextFromAboveTierFields 在 pricing.derive_long_context_from_catalog 开启时，
// 把 *_above_XXXk_tokens 绝对价折算为阈值+倍率：阈值取最小档，倍率 = above 价 ÷ 基础价。
// above 价都不高于基础价时不生成阶梯。返回是否生成了阶梯。
func deriveLongContextFromAboveTierFields(rawEntry json.RawMessage, pricing *LiteLLMModelPricing) bool {
	if pricing == nil || pricing.LongContextInputTokenThreshold > 0 ||
		pricing.LongContextInputCostMultiplier > 0 || pricing.LongContextOutputCostMultiplier > 0 {
		return false
	}
	if !bytes.Contains(rawEntry, []byte("_above_")) {
		return false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rawEntry, &fields); err != nil {
		return false
	}
	type tierPrices struct{ input, output float64 }
	tiers := make(map[int]*tierPrices)
	for key, value := range fields {
		m := aboveTierPricePattern.FindStringSubmatch(key)
		if m == nil {
			continue
		}
		var price float64
		if err := json.Unmarshal(value, &price); err != nil || price <= 0 {
			continue
		}
		thousands, err := strconv.Atoi(m[2])
		if err != nil || thousands <= 0 {
			continue
		}
		threshold := thousands * 1000
		tp := tiers[threshold]
		if tp == nil {
			tp = &tierPrices{}
			tiers[threshold] = tp
		}
		if m[1] == "input" {
			tp.input = price
		} else {
			tp.output = price
		}
	}
	threshold := 0
	for t := range tiers {
		if threshold == 0 || t < threshold {
			threshold = t
		}
	}
	if threshold == 0 {
		return false
	}
	tp := tiers[threshold]
	inputMultiplier, outputMultiplier := 1.0, 1.0
	if tp.input > 0 && pricing.InputCostPerToken > 0 {
		inputMultiplier = tp.input / pricing.InputCostPerToken
	}
	if tp.output > 0 && pricing.OutputCostPerToken > 0 {
		outputMultiplier = tp.output / pricing.OutputCostPerToken
	}
	if inputMultiplier <= 1 && outputMultiplier <= 1 {
		return false
	}
	pricing.LongContextInputTokenThreshold = threshold
	pricing.LongContextInputCostMultiplier = inputMultiplier
	pricing.LongContextOutputCostMultiplier = outputMultiplier
	return true
}

// isLopsidedLongContextLadder 判断折算阶梯是否只有一侧带附加费；这通常意味着基础价与
// above 档来自不同价格版本。
func isLopsidedLongContextLadder(pricing *LiteLLMModelPricing) bool {
	if pricing == nil || pricing.LongContextInputTokenThreshold <= 0 {
		return false
	}
	return (pricing.LongContextInputCostMultiplier > 1) != (pricing.LongContextOutputCostMultiplier > 1)
}

func warnLopsidedLongContextLadders(entries []string) {
	if len(entries) == 0 {
		return
	}
	logger.LegacyPrintf("service.pricing", "[Pricing] Warning: %d model(s) derive a one-sided long-context ladder; verify base and above-tier prices: %s", len(entries), joinSortedLimited(entries, 20))
}

// warnDroppedLongContextLadders 对比新旧数据：原有长上下文阶梯在新数据中丢失时打 WARN。
// 调用方需持有 s.mu 写锁。
func warnDroppedLongContextLadders(old, next map[string]*LiteLLMModelPricing) {
	if len(old) == 0 {
		return
	}
	var dropped []string
	for name, prev := range old {
		if prev == nil || prev.LongContextInputTokenThreshold <= 0 {
			continue
		}
		if cur, ok := next[name]; ok && (cur == nil || cur.LongContextInputTokenThreshold <= 0) {
			dropped = append(dropped, name)
		}
	}
	if len(dropped) == 0 {
		return
	}
	logger.LegacyPrintf("service.pricing", "[Pricing] Long-context ladder dropped for %d model(s) after reload: %s", len(dropped), joinSortedLimited(dropped, 20))
}

func joinSortedLimited(entries []string, limit int) string {
	sorted := append([]string(nil), entries...)
	sort.Strings(sorted)
	if len(sorted) > limit {
		sorted = append(sorted[:limit], "...")
	}
	return strings.Join(sorted, ", ")
}

// hasCustomPricingFiles 报告是否配置了 fallback/override 任一文件路径（不要求文件存在）。
func (s *PricingService) hasCustomPricingFiles() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	return strings.TrimSpace(s.cfg.Pricing.FallbackFile) != "" || strings.TrimSpace(s.cfg.Pricing.OverrideFile) != ""
}

// customPricingFilesFingerprint 返回 fallback、override 文件内容的联合 sha256；
// 每个文件以“长度前缀 + 正文”参与计算，不可读文件按空正文处理。
func (s *PricingService) customPricingFilesFingerprint() string {
	if !s.hasCustomPricingFiles() {
		return ""
	}
	h := sha256.New()
	for _, path := range []string{s.cfg.Pricing.FallbackFile, s.cfg.Pricing.OverrideFile} {
		var body []byte
		if p := strings.TrimSpace(path); p != "" {
			body, _ = os.ReadFile(p)
		}
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(body)))
		_, _ = h.Write(size[:])
		_, _ = h.Write(body)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// validateCustomPricingFiles 要求已存在的 fallback/override 文件可读且为 JSON 对象；
// 文件不存在视为该层为空。
func (s *PricingService) validateCustomPricingFiles() error {
	for _, path := range []string{s.cfg.Pricing.FallbackFile, s.cfg.Pricing.OverrideFile} {
		p := strings.TrimSpace(path)
		if p == "" {
			continue
		}
		body, err := os.ReadFile(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		var entries map[string]json.RawMessage
		if err := json.Unmarshal(body, &entries); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

// reloadIfCustomFilesChanged 指纹变化时从本地目录缓存重建内存价格；文件不可读或不是
// JSON 对象时保留当前数据且不更新指纹，下一轮重试。
func (s *PricingService) reloadIfCustomFilesChanged() {
	fingerprint := s.customPricingFilesFingerprint()
	s.mu.RLock()
	unchanged := fingerprint == s.customFilesHash
	s.mu.RUnlock()
	if unchanged {
		return
	}
	if err := s.reloadCustomPricingLayers(); err != nil {
		logger.LegacyPrintf("service.pricing", "[Pricing] Custom pricing file changed but reload failed: %v", err)
	}
}

// reloadCustomPricingLayers 读取本地目录缓存并重新叠加 fallback/override，只替换内存数据
// 与叠加层指纹；构建期间文件被替换时丢弃混合快照并重试。
func (s *PricingService) reloadCustomPricingLayers() error {
	pricingFile := s.getPricingFilePath()
	var data map[string]*LiteLLMModelPricing
	var fingerprint string
	for attempt := 0; ; attempt++ {
		if err := s.validateCustomPricingFiles(); err != nil {
			return fmt.Errorf("validate custom pricing files: %w", err)
		}
		body, err := os.ReadFile(pricingFile)
		if err != nil {
			return fmt.Errorf("read file failed: %w", err)
		}
		data, fingerprint, err = s.buildPricingData(body, true)
		if err != nil {
			return fmt.Errorf("parse pricing data: %w", err)
		}
		if err := s.validateCustomPricingFiles(); err != nil {
			return fmt.Errorf("validate custom pricing files: %w", err)
		}
		if s.customPricingFilesFingerprint() == fingerprint {
			break
		}
		if attempt == 2 {
			return fmt.Errorf("custom pricing files changed during reload")
		}
	}

	identifiedIndex := buildIdentifiedModelPricingIndex(data)
	s.mu.Lock()
	warnDroppedLongContextLadders(s.pricingData, data)
	s.pricingData = data
	s.identifiedPricingIndex = identifiedIndex
	s.customFilesHash = fingerprint
	s.mu.Unlock()

	logger.LegacyPrintf("service.pricing", "[Pricing] Custom pricing files changed, reloaded %d models from %s", len(data), pricingFile)
	return nil
}
