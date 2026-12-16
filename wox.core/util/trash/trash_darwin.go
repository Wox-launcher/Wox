//go:build darwin

package trash

import (
	"fmt"
	"os/exec"
	"strings"
)

const macMoveToTrashScript = `use framework "Foundation"
use scripting additions

on run argv
	if (count of argv) is 0 then error "missing path"
	set targetPath to item 1 of argv
	set fileManager to current application's NSFileManager's defaultManager()
	set targetURL to current application's NSURL's fileURLWithPath:targetPath
	set {moved, trashError} to fileManager's trashItemAtURL:targetURL resultingItemURL:(missing value) |error|:(reference)
	if not moved then
		if trashError is not missing value then
			set errCode to trashError's code() as integer
			set errDesc to trashError's localizedDescription() as text
			if errCode is 3328 then
				error ("WOX_TRASH_UNSUPPORTED:" & errDesc)
			end if
			error errDesc
		end if
		error "unknown error"
	end if
end run`

// MoveToTrash moves path into the macOS user Trash using NSFileManager without Finder Automation prompts.
func MoveToTrash(path string) error {
	if path == "" {
		return fmt.Errorf("trash path is empty")
	}

	cmd := exec.Command("osascript", "-e", macMoveToTrashScript, path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		if strings.Contains(msg, "WOX_TRASH_UNSUPPORTED:") {
			return fmt.Errorf("%w: %s", ErrTrashUnsupported, msg)
		}
		return fmt.Errorf("trash failed: %w (%s)", err, msg)
	}

	return nil
}
