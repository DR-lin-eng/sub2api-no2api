package domain

// tokenPriceOverrides 标记 override 文件显式写入（非负，含 0）的 token 单价字段。
type TokenPriceOverrides struct {
	Input     bool `json:"-" yaml:"-"`
	Output    bool `json:"-" yaml:"-"`
	CacheRead bool `json:"-" yaml:"-"`
}
