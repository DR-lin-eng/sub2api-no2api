package requestmodel

import "testing"

func TestHasExtendedNameParamUsesMediaTypeWhitespace(t *testing.T) {
	tests := []struct {
		name        string
		disposition string
		want        bool
	}{
		{name: "unspaced", disposition: "form-data;name*=UTF-8''model", want: true},
		{name: "ascii whitespace", disposition: "form-data; \tname*=UTF-8''model", want: true},
		{name: "unicode whitespace", disposition: "form-data;\u00a0name*=UTF-8''model", want: true},
		{name: "quoted filename content", disposition: `form-data; filename="name*=model"; name="model"`, want: false},
		{name: "filename extended parameter", disposition: "form-data; filename*=UTF-8''model", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := hasExtendedNameParam(test.disposition); got != test.want {
				t.Fatalf("hasExtendedNameParam(%q) = %v, want %v", test.disposition, got, test.want)
			}
		})
	}
}
