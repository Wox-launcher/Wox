package audio

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

const (
	maxStreamRedirects    = 5
	maxPlaylistBytes      = 64 * 1024
	streamResolveTimeout  = 8 * time.Second
	streamUserAgentHeader = "Wox-Audio/1.0"
)

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	// Reject CGNAT (100.64.0.0/10) as non-public.
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true
	}
	return false
}

func validatePublicHTTPURL(ctx context.Context, rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("invalid stream url: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("invalid stream url: only http and https are supported")
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, fmt.Errorf("invalid stream url: missing host")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return nil, fmt.Errorf("blocked stream host: %s", host)
		}
		return parsed, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve stream host %s: %w", host, err)
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("no IP addresses resolved for stream host %s", host)
	}
	for _, addr := range addrs {
		if isBlockedIP(addr.IP) {
			return nil, fmt.Errorf("blocked stream host %s (%s)", host, addr.IP.String())
		}
	}
	return parsed, nil
}

func extractPlaylistStreamURL(body string, isPLS bool) string {
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if isPLS {
			lower := strings.ToLower(line)
			if strings.HasPrefix(lower, "file") {
				if eq := strings.IndexByte(line, '='); eq >= 0 {
					candidate := strings.TrimSpace(line[eq+1:])
					if strings.HasPrefix(strings.ToLower(candidate), "http://") || strings.HasPrefix(strings.ToLower(candidate), "https://") {
						return candidate
					}
				}
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
			return line
		}
	}
	return ""
}
