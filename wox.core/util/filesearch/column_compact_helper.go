package filesearch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
	"wox/internal/selfexec"
	"wox/util"
	"wox/util/filesearch/column"
)

const (
	ColumnCompactHelperTask    selfexec.Task = "column-compact"
	columnCompactHelperTimeout               = 10 * time.Minute
)

var errColumnCompactHelperLogic = errors.New("column compaction helper failed")

type columnCompactRequest struct {
	Plan column.CompactionPlan `json:"plan"`
}

type columnCompactResponse struct {
	Header []byte `json:"header,omitempty"`
	Cursor string `json:"cursor,omitempty"`
	Error  string `json:"error,omitempty"`
}

// RunColumnCompactHelper isolates full-volume column compaction in a short-lived
// subprocess so temporary builder allocations never expand the main Wox Go heap.
func RunColumnCompactHelper(in io.Reader, out io.Writer) int {
	util.InitChildLogger(io.Discard, "info")
	// apphelpers.Dispatch runs before main.go sets GOGC, so match the main process cap here.
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
	return selfexec.ServeJSON(in, out, func(req columnCompactRequest) columnCompactResponse {
		result, err := column.CompactFilesWithResult(context.Background(), req.Plan, prepareColumnNames)
		resp := columnCompactResponse{Header: result.Header, Cursor: result.Cursor}
		if err != nil {
			resp.Error = err.Error()
		}
		return resp
	})
}

func compactColumnFilesViaHelper(ctx context.Context, plan column.CompactionPlan) (column.CompactionResult, error) {
	helperCtx, cancel := context.WithTimeout(ctx, columnCompactHelperTimeout)
	defer cancel()

	var resp columnCompactResponse
	if err := selfexec.CallJSON(helperCtx, ColumnCompactHelperTask, columnCompactRequest{Plan: plan}, &resp); err != nil {
		return column.CompactionResult{}, err
	}
	if resp.Error != "" {
		return column.CompactionResult{}, fmt.Errorf("%w: %s", errColumnCompactHelperLogic, resp.Error)
	}
	return column.CompactionResult{Header: resp.Header, Cursor: resp.Cursor}, nil
}

// compactStore runs compaction out-of-process and atomically adopts the result,
// falling back to in-process compaction when the current binary cannot dispatch helpers.
func compactStore(ctx context.Context, store *column.Store) error {
	plan, err := store.PrepareCompaction()
	if err != nil {
		return err
	}
	result, err := compactColumnFilesViaHelper(ctx, plan)
	if err != nil {
		_ = os.Remove(filepath.Join(plan.Dir, plan.NextGeneration+".columns"))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, errColumnCompactHelperLogic) {
			return err
		}
		util.GetLogger().Warn(ctx, fmt.Sprintf("filesearch out-of-process compaction failed, falling back to in-process: %v", err))
		return store.Compact(ctx)
	}
	return store.AdoptCompactionResult(plan, result)
}
