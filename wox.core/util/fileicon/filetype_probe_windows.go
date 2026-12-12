//go:build windows && wox_fileicon_perf

package fileicon

import (
	"context"
	"image"
)

// InstallShellTypeProbe wraps only native extraction, preserving the real worker,
// cache and PNG publication path. It is available exclusively in probe builds.
// Callers must run serially and finish all requests before restoring the worker.
func InstallShellTypeProbe(wrap func(func(context.Context, string, int) (image.Image, error)) func(context.Context, string, int) (image.Image, error)) func() {
	previous := fileTypeIconWorker
	worker := newShellFileTypeIconWorker(wrap(readShellFileTypeIcon))
	fileTypeIconWorker = worker
	return func() {
		fileTypeIconWorker = previous
		// A lazy-only query might never start the worker.
		worker.start.Do(func() { close(worker.done) })
		close(worker.requests)
		<-worker.done
	}
}
