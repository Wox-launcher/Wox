package util

import (
	"strings"
	"testing"
)

// TestIsUrl covers whole clipboard values and the boundary between short and verified suffixes.
func TestIsUrl(t *testing.T) {
	longText := strings.Repeat("a", 128*1024)
	for value, want := range map[string]bool{
		"example.com":                                true,
		" https://example.com/path ":                 true,
		"127.0.0.1:8080/path":                        true,
		"localhost":                                  false,
		"http://localhost/path.with.dot":             false,
		"hello world. example":                       false,
		"example.com/a\nb":                           false,
		longText:                                     false,
		longText + ".com":                            true,
		"example.abcde":                              true,
		"example.abcdef":                             false,
		"https://example.social/@demo":               true,
		"http://example.online:8080":                 true,
		"https://www.example.photography":            true,
		"https://intranet.corporate/wiki":            true,
		"example.social":                             true,
		"example.technology/docs":                    true,
		"example.social:8080/a.markdown":             true,
		"example.markdown:8080/a.social":             false,
		"https://example." + strings.Repeat("a", 63): true,
		"https://example." + strings.Repeat("a", 64): false,
		"report.markdown":                            false,
		"config.template":                            false,
		"https://example.com?a=1":                    true,
		"https://example.com#top":                    true,
		"http://example.com:8080?a=1":                true,
		"example.com?a=1":                            true,
		"example.social#top":                         true,
		"report.markdown?a=1":                        false,
		"https://Example.com/a":                      true,
		"HTTPS://EXAMPLE.COM":                        true,
		"Example.com":                                false,
		"README.md":                                  false,
	} {
		if got := IsUrl(value); got != want {
			t.Errorf("IsUrl(%.100q) = %v, want %v", value, got, want)
		}
	}
}

func TestNormalizeUrl(t *testing.T) {
	for value, want := range map[string]string{
		"example.com?a=1":      "https://example.com?a=1",
		"http://example.com":   "http://example.com",
		" HTTPS://EXAMPLE.COM": "HTTPS://EXAMPLE.COM",
	} {
		if got := NormalizeUrl(value); got != want {
			t.Errorf("NormalizeUrl(%q) = %q, want %q", value, got, want)
		}
	}
}
