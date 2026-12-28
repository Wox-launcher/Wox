package util

import (
	"regexp"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Keep the historical behavior for short suffixes, including private ones.
const maxUncheckedBareTLDLength = 5

var urlPattern = regexp.MustCompile(`^(?i:http://www\.|https://www\.|http://|https://)?([a-zA-Z0-9]+([\-\.][a-zA-Z0-9]+)*\.[a-zA-Z]{2,63}|((25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?))(:[0-9]{1,5})?([/?#].*)?$`)

func hasHTTPScheme(value string) bool {
	scheme, _, found := strings.Cut(value, "://")
	return found && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https"))
}

// IsUrl keeps Wox's URL recognition rule in one place so direct URL queries
// and clipboard link filtering do not drift. Without a scheme, a long ending
// must be a real top-level domain, so "example.social" is a URL while
// "report.markdown" stays plain text.
func IsUrl(raw string) bool {
	value := strings.TrimSpace(raw)
	// Every supported host contains a dot. Avoid running the regexp over large
	// clipboard texts that cannot possibly match it.
	if !strings.Contains(value, ".") || !urlPattern.MatchString(value) {
		return false
	}
	if hasHTTPScheme(value) {
		return true
	}

	// Only the host matters for suffix checks. Avoid allocating regexp captures
	// for every match when filtering clipboard history.
	host := value
	if end := strings.IndexAny(host, ":/?#"); end >= 0 {
		host = host[:end]
	}
	// Mixed-case text without a scheme is more likely a file or type name.
	if host != strings.ToLower(host) {
		return false
	}
	tld := host[strings.LastIndexByte(host, '.')+1:]
	if len(tld) <= maxUncheckedBareTLDLength {
		return true
	}
	_, isICANN := publicsuffix.PublicSuffix(tld)
	return isICANN
}

// NormalizeUrl prepares a URL-like value for shell opening. Bare domains and IP
// addresses keep the URL plugin's existing HTTPS default, while explicit HTTP
// and HTTPS links are left unchanged.
func NormalizeUrl(raw string) string {
	normalized := strings.TrimSpace(raw)
	if hasHTTPScheme(normalized) {
		return normalized
	}
	return "https://" + normalized
}
