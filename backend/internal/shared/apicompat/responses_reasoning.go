package apicompat

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// responsesReasoningText prefers the visible summary, falling back to raw
// reasoning text from compatible upstreams that leave the summary empty.
func responsesReasoningText(joiner *ReasoningJoiner, index int, item ResponsesOutput) string {
	var text strings.Builder
	for part, summary := range item.Summary {
		if summary.Type == "summary_text" {
			_, _ = text.WriteString(joiner.Join(index, part, summary.Text))
		}
	}
	if text.Len() == 0 {
		for _, part := range item.Content {
			if part.Type == "reasoning_text" {
				_, _ = text.WriteString(joiner.Join(index, 0, part.Text))
			}
		}
	}
	return text.String()
}

// ReasoningJoiner separates distinct summary paragraphs while preserving
// whitespace already supplied by the upstream.
type ReasoningJoiner struct {
	item, part int
	last       rune
}

func (j *ReasoningJoiner) Join(item, part int, text string) string {
	if text == "" {
		return ""
	}
	first, _ := utf8.DecodeRuneInString(text)
	moved := j.last != 0 && (item != j.item || part != j.part)
	if moved && !unicode.IsSpace(j.last) && !unicode.IsSpace(first) {
		text = "\n\n" + text
	}
	j.item, j.part = item, part
	j.last, _ = utf8.DecodeLastRuneInString(text)
	return text
}
