package util

import (
	"regexp"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// maxBareTLDLength is the longest ending a scheme-less value may have without
// being checked against the public suffix list.
const maxBareTLDLength = 5

var urlPattern = regexp.MustCompile(`^(http://www\.|https://www\.|http://|https://)?([a-z0-9]+([\-\.][a-z0-9]+)*\.[a-z]{2,63}|((25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?))(:[0-9]{1,5})?(/.*)?$`)

// UrlPattern exposes the shared URL matcher for legacy callers that still need regexp semantics.
func UrlPattern() *regexp.Regexp {
	return urlPattern
}

// IsUrl keeps Wox's URL recognition rule in one place so direct URL queries
// and clipboard link filtering do not drift. Without a scheme, a long ending
// must be a real top-level domain, so "mastodon.social" is a URL while
// "report.markdown" stays plain text.
func IsUrl(raw string) bool {
	value := strings.TrimSpace(raw)
	// Every supported host contains a dot. Avoid running the regexp over large
	// clipboard texts that cannot possibly match it.
	if !strings.Contains(value, ".") {
		return false
	}
	match := urlPattern.FindStringSubmatch(value)
	if match == nil {
		return false
	}
	scheme, host := match[1], match[2]
	tld := host[strings.LastIndexByte(host, '.')+1:]
	if scheme != "" || len(tld) <= maxBareTLDLength {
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
	if strings.HasPrefix(normalized, "http://") || strings.HasPrefix(normalized, "https://") {
		return normalized
	}
	return "https://" + normalized
}
