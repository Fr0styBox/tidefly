// Package hosts decides which domain names a route may be built from.
package hosts

import (
	"regexp"
	"strings"
)

const maxLength = 253

var hostName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Valid reports whether the domain is a plain host name. Anything else could
// change the meaning of a route rule. Case does not matter.
func Valid(domain string) bool {
	return len(domain) <= maxLength && hostName.MatchString(strings.ToLower(domain))
}

// Own lists the domains Tidefly serves itself under the base domain.
func Own(base string) []string {
	if base == "" {
		return nil
	}
	base = strings.ToLower(base)
	return []string{"dashboard." + base, "traefik." + base}
}
