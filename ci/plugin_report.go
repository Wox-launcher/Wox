package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// Deferred versions are valid checks. Artwork failures do not invalidate a version comparison.
type pluginCheckReport struct {
	total        int
	upgrades     int
	deferred     int
	failures     []string
	iconWarnings []string
}

func (r *pluginCheckReport) fail(name, id, format string, args ...any) {
	message := fmt.Sprintf("%s (%s): %s", name, id, fmt.Sprintf(format, args...))
	r.failures = append(r.failures, message)
}

// Keep failures visible in the job summary even when Actions limits the number of annotations.
func (r pluginCheckReport) publish(output io.Writer, summaryPath string) error {
	checked := r.total - len(r.failures)
	counts := fmt.Sprintf("%d/%d checked, %d failed, %d upgraded, %d deferred, %d without an upgrade, %d with icon warnings",
		checked, r.total, len(r.failures), r.upgrades, r.deferred, checked-r.upgrades-r.deferred, len(r.iconWarnings))
	fmt.Fprintln(output, "Plugin update checks:", counts)

	var summary strings.Builder
	fmt.Fprintf(&summary, "## Plugin update checks\n\n%s\n", counts)
	// Plugin names and remote errors must stay inside a single workflow command.
	escape := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	writeWarnings := func(title string, messages []string) {
		if len(messages) == 0 {
			return
		}
		fmt.Fprintf(&summary, "\n### %s\n\n", title)
		for _, message := range messages {
			fmt.Fprintf(output, "::warning file=store-plugin.json::%s: %s\n", title, escape.Replace(message))
			fmt.Fprintf(&summary, "    %s\n", strings.Join(strings.Fields(message), " "))
		}
	}
	writeWarnings("Failed plugin checks", r.failures)
	writeWarnings("Icon warnings", r.iconWarnings)

	if summaryPath == "" {
		return nil
	}
	file, err := os.OpenFile(summaryPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.WriteString(file, summary.String())
	return err
}
