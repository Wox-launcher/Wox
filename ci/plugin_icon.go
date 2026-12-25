package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Keep the store independent of a plugin's branch layout and of mutable Gist attachments.
const catalogIconRoot = "https://raw.githubusercontent.com/Wox-launcher/Wox/master/store/plugin-icons/"
const maxCatalogSVG = 128 << 10

var catalogIconID = regexp.MustCompile("(?i)^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$")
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

// A store-owned URL opts an entry into mirroring. Preserve manually curated
// external URLs. The digest invalidates UI caches even for equal-version fixes.
func (p storePluginManifest) catalogIcon(svg string) string {
	if svg == "" || !catalogIconID.MatchString(p.Id) {
		return ""
	}
	base := catalogIconRoot + strings.ToLower(p.Id) + ".svg"
	if current, _, _ := strings.Cut(p.IconUrl, "?"); current != "" && current != base {
		return ""
	}
	if !staticCatalogSVG(svg) {
		return ""
	}
	return fmt.Sprintf("%s?v=%.8x", base, sha256.Sum256([]byte(svg)))
}

// Only write after version, ID and pinned release validation have all passed.
func saveCatalogIcon(dir, id, svg string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, strings.ToLower(id)+".svg"), []byte(svg+"\n"), 0644)
}
