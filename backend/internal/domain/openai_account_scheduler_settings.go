package domain

type OpenAIStickyEscapeConfig struct {
	Enabled   bool    `json:"-" yaml:"-"`
	TtftMs    float64 `json:"-" yaml:"-"`
	ErrorRate float64 `json:"-" yaml:"-"`
}
