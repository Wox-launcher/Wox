package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows/registry"
)

// Use a private test key, never the user's Run or StartupApproved keys.
func TestWindowsAutostart(t *testing.T) {
	path := `Software\WoxAutostartTest-` + uuid.NewString()
	root, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, name := range []string{"run", "approval"} {
			if err := registry.DeleteKey(root, name); err != nil && !errors.Is(err, registry.ErrNotExist) {
				t.Error(err)
			}
		}
		require.NoError(t, root.Close())
		require.NoError(t, registry.DeleteKey(registry.CURRENT_USER, path))
	})
	exe := filepath.Join(t.TempDir(), "Wox Test", "Wox.exe")
	require.NoError(t, os.MkdirAll(filepath.Dir(exe), 0700))
	require.NoError(t, os.WriteFile(exe, nil, 0700))
	inspectEntry := func() (registration, error) {
		return inspectWindows(root, "run", "approval", exe)
	}
	read := func() (Status, error) {
		entry, err := inspectEntry()
		return entry.status, err
	}
	entry, err := inspectEntry()
	require.NoError(t, err)
	require.Equal(t, NotFound, entry.status)
	_, err = registry.OpenKey(root, "run", registry.QUERY_VALUE)
	require.ErrorIs(t, err, registry.ErrNotExist)
	require.NoError(t, entry.update(true, read, nil))
	cmd, err := readRun(root, "run")
	require.NoError(t, err)
	require.Equal(t, `"`+exe+`"`, cmd)
	run, err := registry.OpenKey(root, "run", registry.SET_VALUE)
	require.NoError(t, err)
	defer run.Close()
	approval, _, err := registry.CreateKey(root, "approval", registry.ALL_ACCESS)
	require.NoError(t, err)
	defer approval.Close()
	old := filepath.Join(t.TempDir(), "wox.exe")
	require.NoError(t, os.WriteFile(old, nil, 0700))
	for _, tc := range []struct {
		name, command string
		state         byte
		want          Status
	}{
		{"approved", cmd, 2, Enabled},
		{"legacy unquoted", exe, 2, Stale},
		{"other installation", old, 6, Invalid},
		{"missing binary", filepath.Join(t.TempDir(), "Wox.exe"), 2, Stale},
		{"disabled in task manager", exe, 3, RequiresApproval},
		{"disabled before move", old, 7, RequiresApproval},
		{"externally deleted", "", 2, NotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, run.SetStringValue(valueName, tc.command))
			data := make([]byte, 12)
			data[0] = tc.state
			require.NoError(t, approval.SetBinaryValue(valueName, data))
			entry, err := inspectEntry()
			require.NoError(t, err)
			require.Equal(t, tc.want, entry.status)
			expected := tc.command
			switch entry.status {
			case RequiresApproval:
				require.ErrorIs(t, entry.update(true, read, nil), ErrRequiresApproval)
			case Stale:
				failure := errors.New("database unavailable")
				require.ErrorIs(t, entry.update(true, read, func() error { return failure }), failure)
				require.NoError(t, entry.update(true, read, nil))
				expected = cmd
			case Enabled:
				require.NoError(t, entry.update(false, read, nil))
				expected = ""
			}
			after, err := readRun(root, "run")
			require.NoError(t, err)
			require.Equal(t, expected, after)
			original, _, err := approval.GetBinaryValue(valueName)
			require.NoError(t, err)
			require.Equal(t, data, original)
		})
	}
	require.NoError(t, run.SetStringValue(valueName, exe))
	entry, err = inspectEntry()
	require.NoError(t, err)
	require.NoError(t, approval.SetBinaryValue(valueName, []byte{3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}))
	require.ErrorIs(t, entry.update(true, read, nil), ErrRequiresApproval)
	for _, data := range [][]byte{{2}, {9, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}} {
		require.NoError(t, approval.SetBinaryValue(valueName, data))
		_, err := inspectEntry()
		require.Error(t, err)
	}
	require.NoError(t, approval.SetStringValue(valueName, "unreadable"))
	_, err = inspectEntry()
	require.Error(t, err)
	require.NoError(t, approval.DeleteValue(valueName))
	for _, command := range []string{cmd + " --custom", filepath.Join(t.TempDir(), "Other.exe"), exe + " " + old} {
		require.NoError(t, run.SetStringValue(valueName, command))
		_, err := inspectEntry()
		require.Error(t, err)
	}
}
