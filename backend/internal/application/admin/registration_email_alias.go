package admin

import (
	"strings"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
)

// EmailAliasProbe describes a shape a stored duplicate can have, expressed on the
// dot-stripped email form used by UserRepository.ExistsByEmailAlias: Local is the
// dot-stripped local part, Domain the dot-stripped candidate domain, and
// MatchPlusSuffix whether stored Gmail suffix variants also need a prefix probe.
// Dots are removed on both sides of that comparison so one probe per domain also
// covers the Gmail dot trick and the FQDN root dot. The over-matching this
// introduces (dots stay significant outside the Gmail family) is filtered by
// re-checking every candidate with NormalizeEmailForAliasDedup.
type EmailAliasProbe struct {
	Local           string
	Domain          string
	MatchPlusSuffix bool
}

// EmailAliasDedupProbes returns the probes covering every stored address that
// could resolve to the same inbox as email: gmail-family domains are mutual
// aliases, every other domain only collides with itself. It returns nil when
// there is nothing to probe (malformed address, or a local part made of dots
// only, which no provider delivers).
func EmailAliasDedupProbes(email string) []EmailAliasProbe {
	local, domain, ok := appsettings.SplitEmailForAliasDedup(email)
	if !ok {
		return nil
	}
	matchPlusSuffix := appsettings.IsGmailFamilyDomain(domain)
	if matchPlusSuffix {
		local = appsettings.StripEmailPlusSuffix(local)
	}
	probeLocal := strings.ReplaceAll(local, ".", "")
	if probeLocal == "" {
		return nil
	}
	domains := []string{domain}
	if appsettings.IsGmailFamilyDomain(domain) {
		domains = []string{"gmail.com", "googlemail.com"}
	}
	probes := make([]EmailAliasProbe, 0, len(domains))
	for _, candidate := range domains {
		probes = append(probes, EmailAliasProbe{
			Local:           probeLocal,
			Domain:          strings.ReplaceAll(candidate, ".", ""),
			MatchPlusSuffix: matchPlusSuffix,
		})
	}
	return probes
}
