package domain

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// GroupLocaleText 是分组名称与描述在某个界面语言下的译文。
// 字段为空表示该语言沿用分组自身的 name/description。
type GroupLocaleText struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// GroupI18n 以界面语言代码（如 "en"、"zh"）为键保存分组展示文案的译文。
// 仅用于页面展示；分组的唯一性、搜索与各类日志仍以 name 为准。
type GroupI18n map[string]GroupLocaleText

// Localize 返回 name、description 在请求首选语言下的版本；该语言没有译文的字段保持原值。
// acceptLanguage 是 Accept-Language 请求头。只采用其中优先级最高的语言：原字段的语言
// 未知，退到次选语言的译文不一定比原字段更合适。
func (m GroupI18n) Localize(acceptLanguage, name, description string) (string, string) {
	if len(m) == 0 || acceptLanguage == "" {
		return name, description
	}
	text, ok := m.lookup(preferredLanguage(acceptLanguage))
	if !ok {
		return name, description
	}
	if text.Name != "" {
		name = text.Name
	}
	if text.Description != "" {
		description = text.Description
	}
	return name, description
}

// LocalizeName 是只需要名称时的 Localize。
func (m GroupI18n) LocalizeName(acceptLanguage, name string) string {
	name, _ = m.Localize(acceptLanguage, name, "")
	return name
}

// CanonicalLocale 按 BCP 47 的惯用大小写书写语言代码：主语言小写，4 位文字代码首字母大写，
// 2 位地区代码大写，其余小写（zh-hant-tw -> zh-Hant-TW）；单字母扩展标记之后的部分全部小写。
// 只调整大小写，不校验代码是否合法。
func CanonicalLocale(locale string) string {
	subtags := strings.Split(locale, "-")
	extension := false
	for i, subtag := range subtags {
		subtag = strings.ToLower(subtag)
		switch {
		case i == 0 || extension:
		case len(subtag) == 1:
			extension = true
		case len(subtag) == 2:
			subtag = strings.ToUpper(subtag)
		case len(subtag) == 4:
			subtag = strings.ToUpper(subtag[:1]) + subtag[1:]
		}
		subtags[i] = subtag
	}
	return strings.Join(subtags, "-")
}

// lookup 先按完整语言代码匹配（zh-TW），再按主语言匹配（zh-CN -> zh），不区分大小写。
// 写入时语言代码已统一为 CanonicalLocale，同一语言只有一个键；若存有仅大小写不同的多个键，
// 规范写法的键优先，其余按字节序取最小者，保证同一请求语言的结果固定。
func (m GroupI18n) lookup(tag string) (GroupLocaleText, bool) {
	if tag == "" || len(m) == 0 {
		return GroupLocaleText{}, false
	}
	primary, _, _ := strings.Cut(tag, "-")
	for _, candidate := range []string{tag, primary} {
		candidate = CanonicalLocale(candidate)
		if text, ok := m[candidate]; ok {
			return text, true
		}
		matched := ""
		for locale := range m {
			if strings.EqualFold(locale, candidate) && (matched == "" || locale < matched) {
				matched = locale
			}
		}
		if matched != "" {
			return m[matched], true
		}
	}
	return GroupLocaleText{}, false
}

// preferredLanguage 取 Accept-Language 中权重最高的语言代码，权重相同取靠前者；
// 通配符 * 与 q=0 的条目不参与。
func preferredLanguage(acceptLanguage string) string {
	best, bestQ := "", 0.0
	for _, part := range strings.Split(acceptLanguage, ",") {
		tag, params, _ := strings.Cut(part, ";")
		tag = strings.ReplaceAll(strings.TrimSpace(tag), "_", "-")
		if tag == "" || tag == "*" {
			continue
		}
		q := 1.0
		if value, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || parsed < 0 || parsed > 1 {
				continue
			}
			q = parsed
		}
		if q > bestQ {
			best, bestQ = tag, q
		}
	}
	return best
}

// groupI18nNameMaxRunes 与 groups.name 的长度上限一致。
const groupI18nNameMaxRunes = 100

// 语言代码只校验 BCP 47 形态（en、zh、zh-TW）；具体提供哪些语言由前端语言包决定。
var groupI18nLocalePattern = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

// normalizeGroupI18n 把语言代码统一为 domain.CanonicalLocale 的写法，去除译文首尾空白，
// 并丢弃名称与描述都为空的语言。统一写法后重复的语言代码（如 en 与 EN）直接拒绝，
// 不在其中任选一份。返回值始终非 nil，落库为 JSON 对象。
func NormalizeGroupI18n(in GroupI18n) (GroupI18n, error) {
	out := make(GroupI18n, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, raw := range slices.Sorted(maps.Keys(in)) {
		if !groupI18nLocalePattern.MatchString(raw) {
			return nil, infraerrors.BadRequest("INVALID_GROUP_I18N", fmt.Sprintf("invalid locale %q in i18n", raw))
		}
		locale := CanonicalLocale(raw)
		if _, dup := seen[locale]; dup {
			return nil, infraerrors.BadRequest("INVALID_GROUP_I18N", fmt.Sprintf("duplicate locale %q in i18n", locale))
		}
		seen[locale] = struct{}{}
		text := in[raw]
		name := strings.TrimSpace(text.Name)
		description := strings.TrimSpace(text.Description)
		if utf8.RuneCountInString(name) > groupI18nNameMaxRunes {
			return nil, infraerrors.BadRequest("INVALID_GROUP_I18N", fmt.Sprintf("i18n name for locale %q must be at most %d characters", locale, groupI18nNameMaxRunes))
		}
		if name == "" && description == "" {
			continue
		}
		out[locale] = GroupLocaleText{Name: name, Description: description}
	}
	return out, nil
}

// cloneGroupI18nForDuplicate 复制译文中的描述。名称译文不随复制带走：
// 副本的 name 已改写，沿用源分组的名称译文会让两个分组在该语言下同名。
func CloneGroupI18nForDuplicate(in GroupI18n) GroupI18n {
	out := make(GroupI18n, len(in))
	for locale, text := range in {
		if text.Description == "" {
			continue
		}
		out[locale] = GroupLocaleText{Description: text.Description}
	}
	return out
}
