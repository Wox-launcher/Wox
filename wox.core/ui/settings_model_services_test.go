package ui

import (
	"context"
	"testing"
	"time"

	"wox/ui/contract"
	"wox/util"
	"wox/util/ocr"
)

func TestOperateManagedModelDetachesDownloadContextFromRequestCancellation(t *testing.T) {
	origModel := downloadOCRModel
	origEngine := downloadOCREngine
	t.Cleanup(func() {
		downloadOCRModel = origModel
		downloadOCREngine = origEngine
	})

	cases := []struct {
		name      string
		operation contract.ManagedModelOperation
		modelID   string
		hook      *func(context.Context) error
	}{
		{
			name:      "download OCR model",
			operation: contract.ManagedModelOperationDownload,
			modelID:   ocr.ModelPaddlePPOCRv6Small,
			hook:      &downloadOCRModel,
		},
		{
			name:      "download OCR engine",
			operation: contract.ManagedModelOperationDownloadEngine,
			hook:      &downloadOCREngine,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := make(chan context.Context, 1)
			proceed := make(chan struct{})
			*tc.hook = func(ctx context.Context) error {
				<-proceed
				called <- ctx
				return nil
			}

			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			if err := (&CoreServices{}).OperateManagedModel(ctx, "settings", contract.ManagedModelOCR, tc.operation, tc.modelID); err != nil {
				cancel()
				t.Fatalf("OperateManagedModel returned unexpected error: %v", err)
			}
			// Mirror the UI/RPC caller canceling the request context right after OperateManagedModel returns.
			cancel()
			close(proceed)

			select {
			case gotCtx := <-called:
				if err := gotCtx.Err(); err != nil {
					t.Fatalf("background download context was canceled: %v", err)
				}
				if _, hasDeadline := gotCtx.Deadline(); hasDeadline {
					t.Fatal("background download context should not inherit the short RPC deadline")
				}
				if util.GetContextTraceId(gotCtx) == "" {
					t.Fatal("background download context lost trace id")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timed out waiting for background download goroutine")
			}
		})
	}
}
