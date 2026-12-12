package woxui

import "wox/ui/runtime/internal/window"

// RunTask services native UI calls until the worker completes, including periods without any windows.
func RunTask(task func() error) error { return window.RunTask(task) }
