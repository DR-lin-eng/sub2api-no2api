package domain

import (
	"strings"
)

// AccountExtraOpenAIImageSizeTiers 是账号允许承接的生图尺寸档位列表，档位口径与
// ClassifyImageBillingTier 一致（1K/2K/4K）。缺省、空列表或三档齐全表示不限。
const AccountExtraOpenAIImageSizeTiers = "openai_image_size_tiers"

var OpenAIImageSizeTierOrder = []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K}

// openAIImageSizeTestSizes 是测试连接按账号最低允许档位发送的尺寸，各档取该档内的常用尺寸。
var openAIImageSizeTestSizes = map[string]string{
	ImageBillingSize1K: "1024x1024",
	ImageBillingSize2K: "1536x1024",
	ImageBillingSize4K: "3840x2160",
}

// OpenAIImageSizeTiers 按 1K、2K、4K 顺序返回账号限定的尺寸档位；不限时返回 nil。
func (a *Account) OpenAIImageSizeTiers() []string {
	if a == nil || a.Extra == nil {
		return nil
	}
	mask := a.OpenAIImageSizeMask()
	if mask == 0 || mask == 7 {
		return nil
	}
	tiers := make([]string, 0, 3)
	for i, tier := range OpenAIImageSizeTierOrder {
		if mask&(1<<i) != 0 {
			tiers = append(tiers, tier)
		}
	}
	return tiers
}

func (a *Account) OpenAIImageSizeMask() uint8 {
	if a == nil {
		return 0
	}
	var mask uint8
	add := func(value string) {
		for i, tier := range OpenAIImageSizeTierOrder {
			if strings.EqualFold(strings.TrimSpace(value), tier) {
				mask |= 1 << i
				return
			}
		}
	}
	switch raw := a.Extra[AccountExtraOpenAIImageSizeTiers].(type) {
	case []any:
		for _, item := range raw {
			if value, ok := item.(string); ok {
				add(value)
			}
		}
	case []string:
		for _, value := range raw {
			add(value)
		}
	}
	return mask
}

func OpenAIImageSizeMaskSupports(mask uint8, tier string) bool {
	if mask == 0 || mask == 7 {
		return true
	}
	for i, value := range OpenAIImageSizeTierOrder {
		if tier == value {
			return mask&(1<<i) != 0
		}
	}
	return false
}

// SupportsOpenAIImageSizeTier 报告账号是否允许承接该尺寸档位。
func (a *Account) SupportsOpenAIImageSizeTier(tier string) bool {
	return OpenAIImageSizeMaskSupports(a.OpenAIImageSizeMask(), tier)
}

// OpenAIImageTestSize 返回测试连接应发送的尺寸：不限档位时为空（沿用上游默认），
// 否则取账号最低允许档位的代表尺寸。
func (a *Account) OpenAIImageTestSize() string {
	tiers := a.OpenAIImageSizeTiers()
	if len(tiers) == 0 {
		return ""
	}
	return openAIImageSizeTestSizes[tiers[0]]
}
