package filesearch

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"wox/util/filesearch/column"
)

// A scoped walk starts at the indexed directory, not the globally best names.
// This keeps rare in-scope paths eligible even among thousands of identical names.
func searchExpressionView(ctx context.Context, view column.View, expr *searchExpression, limit int) ([]SearchResult, error) {
	base := view.Base
	root := base.Record(0)
	root.Name = filepath.Base(base.Root)
	path := base.Root
	frame := childFrame(view, root, 0)
	includeRoot := expr.scope == ""
	if expr.scope != "" {
		switch {
		case pathWithinScope(path, expr.scope):
			var err error
			frame, path, err = locateScope(ctx, view, expr.scope)
			if err != nil {
				return nil, err
			}
		case pathWithinScope(expr.scope, path):
			// A root nested below the requested scope contributes its own row.
			includeRoot = !expr.direct || sameScopeName(filepath.Dir(path), expr.scope)
			if expr.direct {
				frame = columnPathFrame{}
			}
		default:
			return nil, ErrScopeNotIndexed
		}
	}
	results := &columnResultHeap{limit: limit}
	if includeRoot && root.Flags&column.Structural == 0 {
		if score, ok := expr.score(root, filepath.Dir(path)); ok {
			addColumnPathResult(results, root, score, path)
		}
	}
	// Borrow stable paths from the mapped generation. A moved directory
	// needs the live parent path instead, since its stored prefix is stale.
	type directoryFrame struct {
		columnPathFrame
		path string
	}
	stack := []directoryFrame{{frame, path}}
	for visited := 0; len(stack) > 0; visited++ {
		if visited%256 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		top := &stack[len(stack)-1]
		path := top.path
		record, row, ok := top.next(view)
		if !ok {
			stack = stack[:len(stack)-1]
			continue
		}
		isDir := record.Flags&column.Directory != 0
		if record.Flags&column.Structural != 0 && view.PruneStructuralDirectories {
			continue
		}
		if record.Flags&column.Structural == 0 {
			if score, matched := expr.score(record, path); matched && results.competitive(score, isDir, record.Name) {
				addColumnPathResult(results, record, score, filepath.Join(path, record.Name))
			}
		}
		if isDir && !expr.direct {
			var childPath string
			if view.DirectoryUnchanged(row) {
				childPath = base.DirectoryPath(base.RowDirectory[row])
			} else {
				childPath = filepath.Join(path, record.Name)
			}
			stack = append(stack, directoryFrame{childFrame(view, record, row), childPath})
		}
	}
	return sortAndLimitResults(results.items, limit), ctx.Err()
}

// locateScope follows only live edges on the path from this shard's root.
func locateScope(ctx context.Context, view column.View, scope string) (columnPathFrame, string, error) {
	path := view.Base.Root
	frame := childFrame(view, view.Base.Record(0), 0)
	relative, err := filepath.Rel(path, scope)
	if err != nil {
		return frame, "", ErrScopeNotIndexed
	}
	if relative == "." {
		return frame, path, nil
	}
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		for {
			if err := ctx.Err(); err != nil {
				return frame, "", err
			}
			child, row, ok := frame.next(view)
			if !ok {
				return frame, "", ErrScopeNotIndexed
			}
			if child.Flags&column.Directory == 0 || view.PruneStructuralDirectories && child.Flags&column.Structural != 0 {
				continue
			}
			if sameScopeName(child.Name, component) {
				path = filepath.Join(path, child.Name)
				frame = childFrame(view, child, row)
				break
			}
		}
	}
	return frame, path, nil
}

// Delta-only directories have no child postings in the base snapshot.
func childFrame(view column.View, record column.Record, row uint32) columnPathFrame {
	frame := columnPathFrame{changes: view.Query.Children[record.ID]}
	if row != column.NoRow {
		frame.children = view.Base.Children(row)
	}
	return frame
}

// Each record contributes at most once, using the highest matching OR score.
func (e *searchExpression) score(record column.Record, parent string) (int64, bool) {
	var best int64
	found := false
	for i := range e.branches {
		b := &e.branches[i]
		if !b.accept(record, parent) {
			continue
		}
		score := int64(0)
		if b.text.plan != nil {
			if !columnExtensionEligible(b.text, record) {
				continue
			}
			var ok bool
			if b.text.plan.pathLike {
				ok, score = scoreDocAgainstQuery(b.text, docRecord{Path: filepath.Join(parent, record.Name), IsDir: record.Flags&column.Directory != 0})
			} else {
				ok, score = scoreColumnName(b.text, record.Name, false, -1<<50, nil)
			}
			if !ok {
				continue
			}
		}
		if !found || score > best {
			best = score
			found = true
		}
	}
	return best, found
}

// accept is shared with content search so metadata and exclusions have the
// same meaning before either search applies its result limit.
func (b *searchBranch) accept(r column.Record, parent string) bool {
	dir := r.Flags&column.Directory != 0
	if dir && (b.files || len(b.extensions)+len(b.sizes)+len(b.dates) > 0) || !dir && b.folders {
		return false
	}
	if len(b.extensions) > 0 {
		matched := false
		for _, ext := range b.extensions {
			i := len(r.Name) - len(ext) - 1
			if i >= 0 && r.Name[i] == '.' && strings.EqualFold(r.Name[i+1:], ext) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	for _, interval := range b.sizes {
		if r.Flags&column.SizeKnown == 0 || r.Size < interval.low || r.Size > interval.high {
			return false
		}
	}
	for _, interval := range b.dates {
		if r.Flags&column.ModifiedKnown == 0 || r.Modified < interval.low || r.Modified > interval.high {
			return false
		}
	}
	for _, name := range b.excludedDirs {
		if dir && strings.EqualFold(r.Name, name) {
			return false
		}
		for p := parent; ; {
			if strings.EqualFold(filepath.Base(p), name) {
				return false
			}
			next := filepath.Dir(p)
			if next == p {
				break
			}
			p = next
		}
	}
	for _, pred := range b.predicates {
		if pred.pattern.MatchString(r.Name) == pred.exclude {
			return false
		}
	}
	return true
}

// Preserve spaces in path components. Normalizing a search term can otherwise
// admit a sibling directory whose name differs only by leading whitespace.
func sameScopeName(left, right string) bool {
	return left == right || runtime.GOOS == "windows" && strings.EqualFold(left, right)
}
