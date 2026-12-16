package trash

import "errors"

// ErrTrashUnsupported indicates that the system Trash / Recycle Bin is unavailable or
// unsupported for the target filesystem, allowing callers to fall back if desired.
var ErrTrashUnsupported = errors.New("system trash is not supported")
