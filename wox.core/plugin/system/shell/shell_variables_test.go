package shell

import (
	"context"
	"encoding/json"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"wox/plugin"
)

func TestShellCommandTemplatePreservesQuerySemantics(t *testing.T) {
	template := shellCommandTemplate{
		command:   shellCommand{Command: "echo {query} {wox:query}", WorkingDirectory: "{wox:file_explorer_path}"},
		input:     "{wox:selected_file} -n",
		variables: map[string]string{plugin.QueryVariableFileExplorerPath: "/my files"},
	}
	command, dir, missing := template.resolve("bash")
	if command != "echo {wox:selected_file} -n {wox:selected_file} -n" || dir != "/my files" || missing != "" {
		t.Fatalf("unexpected expansion: %q, %q, %q", command, dir, missing)
	}
	template.variables = nil
	if _, _, missing := template.resolve("bash"); missing != plugin.QueryVariableFileExplorerPath {
		t.Fatalf("missing directory = %q", missing)
	}
	template.command = shellCommand{Command: "echo {wox:selected_file}"}
	if _, _, missing := template.resolve("bash"); missing != plugin.QueryVariableSelectedFile {
		t.Fatalf("missing selection = %q", missing)
	}
}

// Exercise the generated script with the actual interpreter, including literal shell syntax in file names.
func TestShellCommandTemplateExecution(t *testing.T) {
	files := []string{"one file", "two ' & $file", "三 {wox:query}!"}
	for _, tc := range []struct{ interpreter, script string }{
		{"sh", `printf '%s\n' {wox:selected_file}`},
		{"python3", `print(*{wox:selected_file}, sep="\n")`},
		{"node", `console.log({wox:selected_file}.join("\n"))`},
		{"powershell", `Write-Output {wox:selected_file}`},
		{"cmd", `python -c "import sys; print(*sys.argv[1:], sep=chr(10))" {wox:selected_file}`},
	} {
		t.Run(tc.interpreter, func(t *testing.T) {
			if tc.interpreter == "cmd" && runtime.GOOS != "windows" {
				t.Skip("requires Windows cmd.exe")
			}
			if _, err := exec.LookPath(tc.interpreter); err != nil {
				t.Skipf("interpreter unavailable: %v", err)
			}
			if tc.interpreter == "cmd" {
				if _, err := exec.LookPath("python"); err != nil {
					t.Skip("requires Python as the argv observer")
				}
			}
			template := shellCommandTemplate{command: shellCommand{Command: tc.script}, files: files}
			script, _, missing := template.resolve(tc.interpreter)
			if missing != "" {
				t.Fatal(missing)
			}
			cmd := (&ShellPlugin{}).buildCommand(context.Background(), tc.interpreter, script, "")
			out, err := cmd.CombinedOutput()
			if got := strings.ReplaceAll(string(out), "\r\n", "\n"); err != nil || got != strings.Join(files, "\n")+"\n" {
				t.Fatalf("output = %q, err = %v", got, err)
			}
		})
	}
}

func TestShellCaptureRequirementsFollowEnabledPresets(t *testing.T) {
	commands := []shellCommand{
		{Disabled: true, Command: "{wox:clipboard_text}"},
		{Command: "{wox:selected_file} {wox:selected_file} {wox:query}", WorkingDirectory: "{wox:file_explorer_path}"},
	}
	raw, _ := json.Marshal(commands)
	api := &shellQueryTestAPI{settings: map[string]string{shellCommandsSettingKey: string(raw)}}
	s := ShellPlugin{api: api}
	s.refreshRequestedVariables(context.Background())
	if got := s.RequestedQueryVariables(); !slices.Equal(got, []string{plugin.QueryVariableSelectedFile, plugin.QueryVariableFileExplorerPath}) {
		t.Fatalf("capture requirements = %v", got)
	}
	api.settings[shellCommandsSettingKey] = "[]"
	s.refreshRequestedVariables(context.Background())
	if len(s.RequestedQueryVariables()) != 0 {
		t.Fatal("removed presets still request selection")
	}
}

// Validate the Windows launch payload even when the host cannot execute cmd.exe.
func TestShellCommandTemplateWindowsBindings(t *testing.T) {
	template := shellCommandTemplate{
		command:   shellCommand{Command: "tool {wox:selected_file}", WorkingDirectory: "{wox:file_explorer_path}"},
		files:     []string{`D:\a & b\100%!.mp4`, `D:\trailing\`},
		variables: map[string]string{plugin.QueryVariableFileExplorerPath: `D:\a & b`},
	}
	command, directory, missing := template.resolve("cmd")
	_, encoded, ok := strings.Cut(command, " -EncodedCommand ")
	if !ok || directory != `D:\a & b` || missing != "" {
		t.Fatalf("unexpected cmd invocation: %s, %s, %s", command, directory, missing)
	}
	wrapper := decodePowerShellEncodedCommand(t, encoded)
	for _, fragment := range []string{
		`$p.EnvironmentVariables['__wox_selected_file_0'] = '"D:\a & b\100%!.mp4"'`,
		`$p.EnvironmentVariables['__wox_selected_file_1'] = '"D:\trailing\\"'`,
		`/D /V:ON /S /C "tool !__wox_selected_file_0! !__wox_selected_file_1!"`,
	} {
		if !strings.Contains(wrapper, fragment) {
			t.Fatalf("Windows launch missing %q: %s", fragment, wrapper)
		}
	}
}
