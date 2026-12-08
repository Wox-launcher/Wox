//go:build !darwin

package ocr

import "context"

func recognizeMacOSVisionDirect(_ context.Context, _ Request) (Result, error) {
	return Result{}, ErrUnsupported
}
