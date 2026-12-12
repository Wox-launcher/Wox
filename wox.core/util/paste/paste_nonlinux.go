//go:build !linux

package paste

import (
	"context"
	"wox/util/keyboard"
)

func simulatePasteAfterFocus(_ context.Context, _ int, focus func() error) error {
	return keyboard.SimulatePasteAfterFocus(focus)
}
