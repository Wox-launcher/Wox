package shell

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"wox/plugin"
)

var shellContextVariables = []plugin.QueryVariable{
	plugin.QueryVariableSelectedFile, plugin.QueryVariableSelectedText, plugin.QueryVariableClipboardText,
	plugin.QueryVariableActiveBrowserUrl, plugin.QueryVariableFileExplorerPath,
}

var shellPreActivationVariables = []plugin.QueryVariable{
	plugin.QueryVariableClipboardText, plugin.QueryVariableActiveBrowserUrl, plugin.QueryVariableFileExplorerPath,
}

// RequestedQueryVariables lets the launcher skip source application reads for unused variables.
func (s *ShellPlugin) RequestedQueryVariables() []plugin.QueryVariable {
	variables, _ := s.requestedVariables.Load().([]plugin.QueryVariable)
	return variables
}

// refreshRequestedVariables computes capture requirements when saved commands change rather than on every keystroke.
func (s *ShellPlugin) refreshRequestedVariables(ctx context.Context) {
	// Setting notifications can overlap. Publish a snapshot of the latest stored presets in read order.
	s.variableRefreshMu.Lock()
	defer s.variableRefreshMu.Unlock()
	commands := s.loadCommands(ctx)
	var requested []plugin.QueryVariable
	for _, token := range shellPreActivationVariables {
		for _, cmd := range commands {
			if !cmd.Disabled && (strings.Contains(cmd.Command, token) || token == plugin.QueryVariableFileExplorerPath && strings.Contains(cmd.WorkingDirectory, token)) {
				requested = append(requested, token)
				break
			}
		}
	}
	s.requestedVariables.Store(requested)
}

// shellCommandTemplate keeps original source and captured arguments available for interpreter changes.
type shellCommandTemplate struct {
	command   shellCommand
	input     string
	variables map[string]string
	files     []string
}

// resolve expands the original template once. User input retains the historical raw script semantics.
// Environment values travel through interpreter variables so quoting in a template cannot turn their contents into source.
func (t shellCommandTemplate) resolve(interpreter string) (command, directory, missing string) {
	directory = strings.TrimSpace(t.command.WorkingDirectory)
	if strings.Contains(directory, plugin.QueryVariableFileExplorerPath) {
		path := t.variables[plugin.QueryVariableFileExplorerPath]
		if path == "" {
			return "", "", plugin.QueryVariableFileExplorerPath
		}
		directory = strings.ReplaceAll(directory, plugin.QueryVariableFileExplorerPath, path)
	}
	replacements := []string{"{query}", t.input, plugin.QueryVariableQuery, t.input}
	var bindings strings.Builder
	for _, token := range shellContextVariables {
		if !strings.Contains(t.command.Command, token) {
			continue
		}
		values := t.files
		if token != plugin.QueryVariableSelectedFile {
			value, ok := t.variables[token]
			if !ok || value == "" && (token == plugin.QueryVariableFileExplorerPath || token == plugin.QueryVariableActiveBrowserUrl) {
				return "", "", token
			}
			values = []string{value}
		}
		if len(values) == 0 {
			return "", "", token
		}
		var refs []string
		for i, value := range values {
			name := "__wox_" + strings.TrimSuffix(strings.TrimPrefix(token, "{wox:"), "}") + "_" + strconv.Itoa(i)
			switch interpreter {
			case "cmd":
				// Delayed expansion happens after cmd has parsed operators and redirections.
				fmt.Fprintf(&bindings, "$p.EnvironmentVariables['%s'] = %s\n", name, powerShellLiteral(quotedWindowsArgument(value)))
				refs = append(refs, "!"+name+"!")
			case "powershell":
				fmt.Fprintf(&bindings, "$%s = %s\n", name, powerShellLiteral(value))
				refs = append(refs, "$"+name)
			case "node", "python", "python3":
				// Hex also keeps captured quotes and newlines out of surrounding language literals.
				encoded := hex.EncodeToString([]byte(value))
				if interpreter == "node" {
					refs = append(refs, "Buffer.from('"+encoded+"','hex').toString('utf8')")
				} else {
					refs = append(refs, "bytes.fromhex('"+encoded+"').decode('utf-8')")
				}
			default:
				fmt.Fprintf(&bindings, "%s=%s\n", name, posixShellQuote(value))
				refs = append(refs, `"${`+name+`}"`)
			}
		}
		replacement := strings.Join(refs, " ")
		if token == plugin.QueryVariableSelectedFile && (interpreter == "node" || interpreter == "python" || interpreter == "python3") {
			replacement = "[" + strings.Join(refs, ", ") + "]"
		}
		replacements = append(replacements, token, replacement)
	}
	command = strings.NewReplacer(replacements...).Replace(t.command.Command)
	if interpreter == "cmd" && bindings.Len() > 0 {
		// Keep captured values outside cmd source, including for elevated and external terminal runs.
		script := "$p = New-Object System.Diagnostics.ProcessStartInfo\n$p.FileName = $env:ComSpec\n$p.UseShellExecute = $false\n" +
			bindings.String() + "$p.Arguments = " + powerShellLiteral(`/D /V:ON /S /C "`+command+`"`) +
			"\n$c = [Diagnostics.Process]::Start($p)\n$c.WaitForExit()\nexit $c.ExitCode"
		return `%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe -NoProfile -EncodedCommand ` + encodePowerShellCommand(script), directory, ""
	}
	return bindings.String() + command, directory, ""
}

// PowerShell treats curly apostrophes as quote delimiters as well.
func powerShellLiteral(value string) string {
	if strings.ContainsAny(value, "‘’‚‛") {
		return "[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" + base64.StdEncoding.EncodeToString([]byte(value)) + "'))"
	}
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

// quotedWindowsArgument always quotes the argument and follows the Windows argv backslash rules.
func quotedWindowsArgument(value string) string {
	quoted := quoteWindowsArg(value)
	if strings.HasPrefix(quoted, `"`) {
		return quoted
	}
	trailingSlashes := len(value) - len(strings.TrimRight(value, `\`))
	return `"` + value + strings.Repeat(`\`, trailingSlashes) + `"`
}
