//go:build unit

package service

import (
	"testing"

	appadmin "github.com/DR-lin-eng/sub2api-no2api/internal/application/admin"
	"github.com/stretchr/testify/require"
)

func TestEmailAliasDedupProbes(t *testing.T) {
	require.ElementsMatch(t,
		[]EmailAliasProbe{{Local: "someone", Domain: "gmailcom", MatchPlusSuffix: true}, {Local: "someone", Domain: "googlemailcom", MatchPlusSuffix: true}},
		appadmin.EmailAliasDedupProbes("Some.One+tag@gmail.com"),
	)
	require.ElementsMatch(t,
		[]EmailAliasProbe{{Local: "daxis2026", Domain: "gmailcom", MatchPlusSuffix: true}, {Local: "daxis2026", Domain: "googlemailcom", MatchPlusSuffix: true}},
		appadmin.EmailAliasDedupProbes("d.axis.2026@googlemail.com."),
	)
	require.Equal(t,
		[]EmailAliasProbe{{Local: "firstlast+tag", Domain: "qqcom"}},
		appadmin.EmailAliasDedupProbes("first.last+tag@qq.com"),
	)
	require.Nil(t, appadmin.EmailAliasDedupProbes("not-an-email"))
	require.Nil(t, appadmin.EmailAliasDedupProbes("...@gmail.com"))
}
