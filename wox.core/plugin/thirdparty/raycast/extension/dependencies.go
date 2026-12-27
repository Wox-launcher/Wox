package extension

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var publicPackage = regexp.MustCompile(`^(?:@[A-Za-z0-9_-]+/)?[A-Za-z0-9_-][A-Za-z0-9_.-]*$`)
var utilityImport = regexp.MustCompile(`\brequire\s*\(\s*["']@raycast/utils["']\s*\)`)

// missingDependencies is an advisory preview, never an installation gate. A conditional
// require may be unreachable, and only Node can perform complete exports resolution.
func (d *Descriptor) missingDependencies() []string {
	dependencies := slices.Clone(d.Manifest.External)
	if !slices.Contains(dependencies, "@raycast/utils") {
		// Limit preview work even when a manifest references many large bundles.
		remaining := int64(4 << 20)
		for _, command := range d.Commands {
			if remaining <= 0 {
				break
			}
			file, err := os.Open(filepath.Join(d.Metadata.Directory, command.Name+".js"))
			if err != nil {
				continue
			}
			sample, _ := io.ReadAll(io.LimitReader(file, min(remaining, 512<<10)))
			file.Close()
			remaining -= int64(len(sample))
			if bytes.Contains(sample, []byte("@raycast/utils")) && utilityImport.Match(sample) {
				dependencies = append(dependencies, "@raycast/utils")
				break
			}
		}
	}
	var missing []string
	for _, name := range dependencies {
		if !publicPackage.MatchString(name) || name == "react" || name == "@raycast/api" || slices.Contains(missing, name) {
			continue
		}
		if info, err := os.Stat(filepath.Join(d.Metadata.Directory, "node_modules", filepath.FromSlash(name))); err != nil || !info.IsDir() {
			missing = append(missing, strings.TrimSpace(name))
		}
	}
	return missing
}
