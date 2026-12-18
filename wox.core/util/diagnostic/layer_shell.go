package diagnostic

import "sync/atomic"

// LayerShellLoadFailed is set only when GTK actually tries to load the library.
// The loader caches its result until restart, and Doctor reads it off the UI thread.
var LayerShellLoadFailed atomic.Bool
