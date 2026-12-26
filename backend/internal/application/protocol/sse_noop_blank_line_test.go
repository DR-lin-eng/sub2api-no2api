package protocol

import "testing"

func TestSSENoopBlankLineFilter(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		keep  []bool
	}{
		{
			name:  "bare heartbeats",
			lines: []string{"", "\n", "\r", "\r\n", ""},
			keep:  []bool{false, false, false, false, false},
		},
		{
			name:  "event boundary",
			lines: []string{"\n", "event: response.output_text.delta", `data: {"delta":"\n\n"}`, "", "\n"},
			keep:  []bool{false, true, true, true, false},
		},
		{
			name:  "multiline data and comments",
			lines: []string{"data: {\n", "data:\n", ": comment\n", "data: }\n", "\n", "\n", ": ping\n", "\n", "\n"},
			keep:  []bool{true, true, true, true, true, false, true, true, false},
		},
		{
			name:  "whitespace is a field",
			lines: []string{" \n", "\n", "\t\r\n", "\r\n", "\r\n"},
			keep:  []bool{true, true, true, true, false},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			byteFilter := NewSSENoopBlankLineFilter()
			stringFilter := NewSSENoopBlankLineFilter()
			for i, line := range tc.lines {
				if got := byteFilter.KeepLine([]byte(line)); got != tc.keep[i] {
					t.Errorf("KeepLine(%q) at index %d = %v, want %v", line, i, got, tc.keep[i])
				}
				if got := stringFilter.KeepString(line); got != tc.keep[i] {
					t.Errorf("KeepString(%q) at index %d = %v, want %v", line, i, got, tc.keep[i])
				}
			}
		})
	}
}
