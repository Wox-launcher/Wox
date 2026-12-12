package host

import (
	"context"
	"os"
)

// interpreterPathCache serializes detection across cold starts and standby refills.
type interpreterPathCache struct {
	gate                     chan struct{}
	custom, searchPath, path string
	file                     os.FileInfo
}

func (c *interpreterPathCache) resolve(ctx context.Context, custom string, detect func(context.Context) (string, error)) (string, error) {
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	search := os.Getenv("PATH")
	if c.file != nil && custom == c.custom && search == c.searchPath {
		if info, err := os.Stat(c.path); err == nil && os.SameFile(c.file, info) && info.ModTime() == c.file.ModTime() {
			return c.path, nil
		}
	}
	path, err := detect(ctx)
	if err != nil {
		return "", err
	}
	c.custom, c.searchPath, c.path = custom, search, path
	c.file, _ = os.Stat(path)
	return path, nil
}
