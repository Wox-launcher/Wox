package main

import (
	"archive/zip"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const maxCatalogSVG = 128 << 10

var githubPackage = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+)/releases/`)
var gistScript = regexp.MustCompile(`^(https://gist\.githubusercontent\.com/[a-zA-Z0-9-]+/([a-f0-9]+)/raw/)(?:[a-f0-9]{40}/)?[^/?#]+$`)
var gistIconPath = regexp.MustCompile(`^[a-f0-9]{40}/app\.svg$`)
var localPaint = regexp.MustCompile("^url[(]#[A-Za-z_][A-Za-z0-9_.-]*[)]$")

// artifactSVG resolves only self-contained artwork inside the downloaded artifact.
func artifactSVG(value json.RawMessage, archive *zip.Reader) string {
	var icon string
	if json.Unmarshal(value, &icon) != nil {
		return ""
	}
	if raw, ok := strings.CutPrefix(icon, "svg:"); ok && len(raw) <= maxCatalogSVG {
		return strings.TrimSpace(raw)
	}
	name, ok := strings.CutPrefix(icon, "relative:")
	if !ok || archive == nil || !fs.ValidPath(name) || strings.Contains(name, "\\") || !strings.HasSuffix(strings.ToLower(name), ".svg") {
		return ""
	}
	file, err := archive.Open(name)
	if err != nil {
		return ""
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxCatalogSVG+1))
	if err != nil || len(data) > maxCatalogSVG {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// Only publish static vector shapes. Reject active content, external resources,
// CSS, foreign namespaces and processing instructions, even in unused definitions.
func staticCatalogSVG(raw string) bool {
	dec := xml.NewDecoder(strings.NewReader(raw))
	depth := 0
	seen := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return seen && depth == 0
		}
		if err != nil {
			return false
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if v.Name.Space != "http://www.w3.org/2000/svg" || depth >= 32 {
				return false
			}
			if depth == 0 {
				if seen || v.Name.Local != "svg" {
					return false
				}
				seen = true
			} else {
				switch v.Name.Local {
				case "g", "path", "rect", "circle", "ellipse", "polygon", "polyline", "line", "defs", "linearGradient", "radialGradient", "stop", "clipPath":
				default:
					return false
				}
			}
			depth++
			for _, a := range v.Attr {
				if a.Name.Space != "" {
					return false
				}
				switch a.Name.Local {
				case "xmlns", "viewBox", "width", "height", "rx", "ry", "r", "x", "y", "x1", "y1", "x2", "y2",
					"cx", "cy", "fx", "fy", "id", "offset", "transform", "gradientUnits", "gradientTransform", "points", "d",
					"opacity", "fill-rule", "fill-opacity", "stroke-width", "stroke-opacity", "stroke-linecap", "stroke-linejoin",
					"stroke-miterlimit", "stroke-dasharray", "stroke-dashoffset", "clip-rule", "stop-opacity":
				case "fill", "stroke", "stop-color", "clip-path":
					if !localPaint.MatchString(a.Value) && strings.ContainsAny(a.Value, "()\\/") {
						return false
					}
				default:
					return false
				}
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if len(strings.TrimSpace(string(v))) != 0 {
				return false
			}
		case xml.ProcInst:
			if v.Target != "xml" || seen {
				return false
			}
		case xml.Comment:
		default:
			return false
		}
	}
}

// Only plugin-owned, tag-pinned links opt in. Leave curated URLs and emoji alone.
func (p storePluginManifest) taggedIconBase() string {
	match := githubPackage.FindStringSubmatch(p.DownloadUrl)
	if match == nil || p.IconEmoji != "" {
		return ""
	}
	base := "https://raw.githubusercontent.com/" + match[1] + "/refs/tags/"
	if p.IconUrl != "" && !strings.HasPrefix(p.IconUrl, base) {
		return ""
	}
	return base
}

// catalogIcon verifies that the public file matches the artwork users install.
// A missing file or a stale CDN response leaves the previous link in place.
func (p storePluginManifest) catalogIcon(client *http.Client, metadata storePluginManifest, base string, release *pluginRelease) (string, error) {
	if p.IconEmoji != "" || metadata.iconSVG == "" || !staticCatalogSVG(metadata.iconSVG) {
		return "", nil
	}
	var candidate string
	if base != "" && release != nil {
		var icon string
		if json.Unmarshal(metadata.Icon, &icon) != nil {
			return "", nil
		}
		name, ok := strings.CutPrefix(icon, "relative:")
		if !ok || !fs.ValidPath(name) || !fs.ValidPath(release.TagName) || strings.ContainsAny(name+release.TagName, "\\") {
			return "", nil
		}
		candidate = base + (&url.URL{Path: release.TagName + "/" + name}).EscapedPath()
	} else if match := gistScript.FindStringSubmatch(p.DownloadUrl); match != nil {
		current, sameGist := strings.CutPrefix(p.IconUrl, match[1])
		if p.IconUrl != "" && (!sameGist || !gistIconPath.MatchString(current)) {
			return "", nil
		}
		raw, err := gistIconURL(client, match[2])
		if err != nil {
			return "", err
		}
		path, ok := strings.CutPrefix(raw, match[1])
		if !ok || !gistIconPath.MatchString(path) {
			return "", fmt.Errorf("missing or unrelated Gist app.svg")
		}
		candidate = raw
	} else {
		return "", nil
	}
	if candidate == p.IconUrl {
		return "", nil
	}
	response, err := client.Get(candidate)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("icon: HTTP %d", response.StatusCode)
	}
	// Browsers reject SVGs served as plain text even if the bytes match.
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != "image/svg+xml" {
		return "", fmt.Errorf("unexpected icon content type %q", response.Header.Get("Content-Type"))
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxCatalogSVG+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxCatalogSVG || strings.TrimSpace(string(data)) != metadata.iconSVG {
		return "", fmt.Errorf("public icon does not match the plugin")
	}
	return candidate, nil
}

// GitHub supplies a separate immutable raw URL for each Gist file.
func gistIconURL(client *http.Client, id string) (string, error) {
	response, err := getPluginGitHubAPI(client, "https://api.github.com/gists/"+id)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Gist: HTTP %d", response.StatusCode)
	}
	var gist struct {
		Files map[string]struct {
			RawURL string `json:"raw_url"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&gist); err != nil {
		return "", err
	}
	return gist.Files["app.svg"].RawURL, nil
}
