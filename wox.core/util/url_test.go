package util

import (
	"strings"
	"testing"
)

// TestIsUrlPreservesRegexpSemantics covers the fast rejection of long non-URLs.
func TestIsUrlPreservesRegexpSemantics(t *testing.T) {
	for _, value := range []string{
		"example.com", " https://example.com/path ", "127.0.0.1:8080/path", "localhost",
		"http://localhost/path.with.dot", "hello world. example", "example.com/a\nb",
		strings.Repeat("a", 128*1024), strings.Repeat("a", 128*1024) + ".com",
	} {
		want := urlPattern.MatchString(strings.TrimSpace(value))
		if got := IsUrl(value); got != want {
			t.Fatalf("IsUrl differs from the original regexp for input of length %d: got %v, want %v", len(value), got, want)
		}
	}
}

// TestIsUrlLongTopLevelDomains covers endings longer than five letters.
func TestIsUrlLongTopLevelDomains(t *testing.T) {
	for value, want := range map[string]bool{
		"https://mastodon.social/@wox":    true,
		"http://example.online:8080":      true,
		"https://www.nic.photography":     true,
		"https://intranet.corporate/wiki": true,
		"mastodon.social":                 true,
		"example.technology/docs":         true,
		"report.markdown":                 false,
		"config.template":                 false,
	} {
		if got := IsUrl(value); got != want {
			t.Errorf("IsUrl(%q) = %v, want %v", value, got, want)
		}
	}
}
