package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
)

const githubAPI = "https://api.github.com"

var (
	gistScript      = regexp.MustCompile(`^(https://gist\.githubusercontent\.com/[a-zA-Z0-9-]+/([a-f0-9]+)/raw/)(?:([a-f0-9]{40})/)?([^/?#]+)$`)
	releaseAssetURL = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+)/releases/(?:latest/download|download/([^/?#]+))/([^/?#]+)$`)
	rawScriptURL    = regexp.MustCompile(`^https://raw\.githubusercontent\.com/([a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+)/(main|master|[0-9a-f]{40})/([^?#]+)$`)
	commitSHA       = regexp.MustCompile(`^[a-f0-9]{40}$`)
)

type pluginRelease struct {
	TagName     string
	DownloadURL string
	PublishedAt time.Time
	GistIconURL string
}

// getPluginRelease resolves a GitHub release asset to its fixed URL and publication time.
func getPluginRelease(downloadURL string) (*pluginRelease, error) {
	return fetchPluginRelease(downloadURL, githubAPI, &http.Client{Timeout: time.Minute}, publicGistHead)
}

// The Actions installation token works for repository endpoints but gets
// HTTP 403 from the public Gist API. Keep Gist requests anonymous.
func getPluginGitHubAPI(client *http.Client, endpoint string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "Wox-plugin-store")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" && strings.HasPrefix(request.URL.Path, "/repos/") {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return client.Do(request)
}

// The release command writes updater.json before the build is published.
func latestStableWox(client *http.Client) (*semver.Version, error) {
	release, err := latestGitHubRelease(client, githubAPI, "Wox-launcher/Wox")
	if err != nil {
		return nil, fmt.Errorf("resolve stable Wox release: %w", err)
	}
	version, err := semver.NewVersion(release.TagName)
	if err != nil || version.Prerelease() != "" {
		return nil, fmt.Errorf("invalid stable Wox release tag %q", release.TagName)
	}
	return version, nil
}

type githubRelease struct {
	TagName     string    `json:"tag_name"`
	PublishedAt time.Time `json:"published_at"`
	Draft       bool
	Prerelease  bool
	Assets      []struct{ Name string }
}

// Resolve the current public release independently of the tag in the catalog.
func latestGitHubRelease(client *http.Client, apiBase, repo string) (githubRelease, error) {
	var release githubRelease
	err := readPluginGitHubJSON(client, apiBase+"/repos/"+repo+"/releases/latest", &release)
	if err != nil {
		return release, err
	}
	if release.Draft || release.Prerelease || release.PublishedAt.IsZero() || release.TagName == "" {
		return release, fmt.Errorf("no published stable release for %s", repo)
	}
	return release, nil
}

// Limit API metadata reads independently of plugin package downloads.
func readPluginGitHubJSON(client *http.Client, endpoint string, result any) error {
	response, err := getPluginGitHubAPI(client, endpoint)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub API: HTTP %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(result)
}

// A pinned URL doubles as the source identifier for the next scheduled check.
func isPinnedPluginURL(raw string) bool {
	if m := releaseAssetURL.FindStringSubmatch(raw); m != nil {
		return m[2] != ""
	}
	if m := gistScript.FindStringSubmatch(raw); m != nil {
		return m[3] != ""
	}
	if m := rawScriptURL.FindStringSubmatch(raw); m != nil {
		return commitSHA.MatchString(m[2])
	}
	return false
}

// Allow a revision change for a legacy plugin only within the same repository
// or Gist and with the same artifact filename.
func samePluginSource(old, next string) bool {
	if !isPinnedPluginURL(next) {
		return false
	}
	for _, pattern := range []*regexp.Regexp{releaseAssetURL, gistScript, rawScriptURL} {
		a, b := pattern.FindStringSubmatch(old), pattern.FindStringSubmatch(next)
		if a != nil && b != nil {
			return strings.EqualFold(a[1], b[1]) && a[len(a)-1] == b[len(b)-1]
		}
	}
	return false
}

// Public Gists are Git repositories. Reading just HEAD avoids both the
// unsupported Actions installation token and the shared anonymous REST quota.
func publicGistHead(id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-c", "credential.helper=", "ls-remote", "--exit-code", "https://gist.github.com/"+id+".git", "HEAD")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("read Gist %s HEAD: %w", id, err)
	}
	sha, ref, ok := strings.Cut(strings.TrimSpace(string(output)), "\t")
	if !ok || ref != "HEAD" {
		return "", fmt.Errorf("unexpected Git response for Gist %s", id)
	}
	return sha, nil
}

// Resolve an immutable script revision or a tagged release asset before reading metadata.
func fetchPluginRelease(downloadURL, apiBase string, client *http.Client, gistHead func(string) (string, error)) (*pluginRelease, error) {
	if m := gistScript.FindStringSubmatch(downloadURL); m != nil {
		sha, err := gistHead(m[2])
		if err != nil {
			return nil, err
		}
		if !commitSHA.MatchString(sha) {
			return nil, fmt.Errorf("invalid Gist commit for %s", m[2])
		}
		// A Gist commit pins the entire tree. Preserve the escaped filename.
		base := m[1] + sha + "/"
		return &pluginRelease{DownloadURL: base + m[4], GistIconURL: base + "app.svg"}, nil
	}
	if m := rawScriptURL.FindStringSubmatch(downloadURL); m != nil {
		// Raw repository scripts follow the default branch. A moving branch
		// must never appear in the URL used for installation.
		var commit struct{ SHA string }
		if err := readPluginGitHubJSON(client, apiBase+"/repos/"+m[1]+"/commits/HEAD", &commit); err != nil {
			return nil, err
		}
		if !commitSHA.MatchString(commit.SHA) {
			return nil, fmt.Errorf("invalid commit for %s", m[1])
		}
		return &pluginRelease{DownloadURL: "https://raw.githubusercontent.com/" + m[1] + "/" + commit.SHA + "/" + m[3]}, nil
	}
	m := releaseAssetURL.FindStringSubmatch(downloadURL)
	if m == nil {
		return nil, fmt.Errorf("unsupported plugin source %q", downloadURL)
	}
	assetName, err := url.PathUnescape(m[3])
	if err != nil {
		return nil, err
	}
	release, err := latestGitHubRelease(client, apiBase, m[1])
	if err != nil {
		return nil, err
	}
	// A few legacy packages include the release tag in their filename.
	// Only substitute a matching tag suffix, never pick an arbitrary sibling asset.
	names := []string{assetName}
	ext := path.Ext(assetName)
	if oldTag, err := url.PathUnescape(m[2]); err == nil && oldTag != "" {
		if prefix, ok := strings.CutSuffix(assetName, "-"+oldTag+ext); ok {
			names = append(names, prefix+"-"+release.TagName+ext)
		}
	}
	for _, name := range names {
		for _, asset := range release.Assets {
			if strings.EqualFold(asset.Name, name) {
				return &pluginRelease{
					TagName:     release.TagName,
					DownloadURL: "https://github.com/" + m[1] + "/releases/download/" + url.PathEscape(release.TagName) + "/" + url.PathEscape(asset.Name),
					PublishedAt: release.PublishedAt,
				}, nil
			}
		}
	}
	return nil, fmt.Errorf("release does not contain asset %q", assetName)
}
