package plugin

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"wox/util"
	"wox/util/processmemory"
	"wox/util/sqlitememory"

	// Registers the "sqlite3" driver used for plugin-scoped databases.
	_ "github.com/mattn/go-sqlite3"
)

// Plugin-scoped databases are cache storage: they live under <plugin-cache-dir>/db/, stay on this
// machine only (never Cloud Sync'd) and may be deleted by cache cleanup, privacy clear or uninstall.
// Callers must only keep rebuildable data here; configuration and preferences belong in the Settings API.

const (
	defaultDBName         = "default"
	defaultDBQueryMaxRows = 1000
	hardDBQueryMaxRows    = 10000
	maxDBBatchStatements  = 5000
)

// DBStatement is one parameterized SQL statement, or one statement executed across RowsArgs.
type DBStatement struct {
	SQL      string  `json:"SQL"`
	Args     []any   `json:"Args,omitempty"`
	RowsArgs [][]any `json:"RowsArgs,omitempty"`
}

// DBExecOption runs one statement, or Batch inside a single transaction when Batch is set.
type DBExecOption struct {
	Database string        `json:"Database,omitempty"`
	SQL      string        `json:"SQL,omitempty"`
	Args     []any         `json:"Args,omitempty"`
	Batch    []DBStatement `json:"Batch,omitempty"`
}

// DBExecResult reports the effect of the last executed statement.
type DBExecResult struct {
	Success      bool   `json:"Success"`
	RowsAffected int64  `json:"RowsAffected,omitempty"`
	LastInsertId int64  `json:"LastInsertId,omitempty"`
	ErrMsg       string `json:"ErrMsg,omitempty"`
}

// DBQueryOption runs one read statement and returns at most MaxRows rows.
type DBQueryOption struct {
	Database string `json:"Database,omitempty"`
	SQL      string `json:"SQL"`
	Args     []any  `json:"Args,omitempty"`
	MaxRows  int    `json:"MaxRows,omitempty"`
}

// DBQueryResult returns rows as JSON-compatible values (integers, floats, strings, nil).
type DBQueryResult struct {
	Success   bool     `json:"Success"`
	Columns   []string `json:"Columns,omitempty"`
	Rows      [][]any  `json:"Rows"`
	Truncated bool     `json:"Truncated,omitempty"`
	ErrMsg    string   `json:"ErrMsg,omitempty"`
}

// DBDeleteOption removes a plugin database and its sidecar files.
type DBDeleteOption struct {
	Database string `json:"Database,omitempty"`
}

// DBDeleteResult reports whether the database was removed.
type DBDeleteResult struct {
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// DBRenameOption atomically replaces database To with database From.
type DBRenameOption struct {
	From string `json:"From"`
	To   string `json:"To"`
}

// DBRenameResult reports whether the swap succeeded.
type DBRenameResult struct {
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// pluginDBPool keeps one handle per plugin database, keyed by pluginID + NUL + database name.
var pluginDBPool = util.NewHashMap[string, *sql.DB]()

func pluginDBKey(pluginID, name string) string { return pluginID + "\x00" + name }

func normalizeDBName(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return defaultDBName, nil
	}
	if err := validateCacheKey(name); err != nil {
		return "", fmt.Errorf("invalid database name: %w", err)
	}
	return name, nil
}

func (a *APIImpl) pluginDBPath(name string) (string, error) {
	if a.pluginInstance == nil {
		return "", fmt.Errorf("plugin instance is not initialized")
	}
	cacheDir, err := util.GetLocation().EnsurePluginCacheDirectory(a.pluginInstance.Metadata.Id)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cacheDir, "db")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, name+".sqlite"), nil
}

// openPluginDB returns the shared handle for this plugin's database, creating the file on demand.
func (a *APIImpl) openPluginDB(name string) (*sql.DB, error) {
	key := pluginDBKey(a.pluginInstance.Metadata.Id, name)
	if db, ok := pluginDBPool.Load(key); ok {
		return db, nil
	}
	path, err := a.pluginDBPath(name)
	if err != nil {
		return nil, err
	}
	// Cap per-DB SQLite page cache (4 MiB) and spill temp sorts to disk so large bulk indexing
	// does not bloat or fragment C malloc heaps.
	db, err := sql.Open("sqlite3", path+"?_busy_timeout=5000&_journal_mode=WAL&_synchronous=NORMAL&_cache_size=-4000&_temp_store=FILE")
	if err != nil {
		return nil, err
	}
	// One connection avoids writer contention; plugin calls are already serialized.
	db.SetMaxOpenConns(1)
	if actual, loaded := pluginDBPool.LoadOrStore(key, db); loaded {
		_ = db.Close()
		return actual, nil
	}
	sqlitememory.Register(db, "plugin:"+a.pluginInstance.Metadata.Id+":"+name)
	return db, nil
}

func closePluginDB(pluginID, name string) {
	if db, ok := pluginDBPool.LoadAndDelete(pluginDBKey(pluginID, name)); ok {
		sqlitememory.Unregister(db)
		_ = db.Close()
	}
}

// ClosePluginDBs closes every database handle owned by a plugin when it unloads.
func ClosePluginDBs(pluginID string) {
	prefix := pluginID + "\x00"
	closed := false
	for _, key := range pluginDBPool.Keys() {
		if strings.HasPrefix(key, prefix) {
			if db, ok := pluginDBPool.LoadAndDelete(key); ok {
				sqlitememory.Unregister(db)
				_ = db.Close()
				closed = true
			}
		}
	}
	if closed {
		_ = processmemory.ReleaseIdleNativeHeap()
	}
}

// CountPluginDBs reports how many SQLite database handles this plugin currently has open.
func CountPluginDBs(pluginID string) int {
	if pluginID == "" {
		return 0
	}
	prefix := pluginID + "\x00"
	count := 0
	for _, key := range pluginDBPool.Keys() {
		if strings.HasPrefix(key, prefix) {
			count++
		}
	}
	return count
}

func isSQLIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b >= 0x80
}

// validateDBStatement keeps a plugin inside its own database file by scanning SQL identifiers
// outside quoted literals and comments without heap allocations.
func validateDBStatement(statement string) error {
	if strings.TrimSpace(statement) == "" {
		return fmt.Errorf("SQL is required")
	}
	hasVacuum, hasInto := false, false
	n := len(statement)
	for i := 0; i < n; {
		b := statement[i]
		switch {
		case b == '\'' || b == '"' || b == '`' || b == '[':
			closer := b
			if b == '[' {
				closer = ']'
			}
			for i++; i < n && statement[i] != closer; i++ {
			}
			if i < n {
				i++
			}
		case b == '-' && i+1 < n && statement[i+1] == '-':
			for i += 2; i < n && statement[i] != '\n'; i++ {
			}
		case b == '/' && i+1 < n && statement[i+1] == '*':
			i += 2
			for ; i+1 < n && !(statement[i] == '*' && statement[i+1] == '/'); i++ {
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
		case isSQLIdentByte(b):
			start := i
			for i++; i < n && isSQLIdentByte(statement[i]); i++ {
			}
			tok := statement[start:i]
			switch {
			case strings.EqualFold(tok, "attach"):
				return fmt.Errorf("permission denied: ATTACH is not allowed")
			case strings.EqualFold(tok, "detach"):
				return fmt.Errorf("permission denied: DETACH is not allowed")
			case strings.EqualFold(tok, "load_extension"):
				return fmt.Errorf("permission denied: LOAD_EXTENSION is not allowed")
			case strings.EqualFold(tok, "vacuum"):
				hasVacuum = true
			case strings.EqualFold(tok, "into"):
				hasInto = true
			}
		default:
			i++
		}
	}
	if hasVacuum && hasInto {
		return fmt.Errorf("permission denied: VACUUM INTO is not allowed")
	}
	return nil
}

// normalizeDBArgsInPlace turns whole-number floats from JSON into integers in place so LIMIT and
// INTEGER columns work without per-statement slice allocations.
func normalizeDBArgsInPlace(args []any) {
	for i, arg := range args {
		if f, ok := arg.(float64); ok && f == math.Trunc(f) && f >= math.MinInt64 && f <= math.MaxInt64 {
			args[i] = int64(f)
		}
	}
}

// DBExec runs a write statement, or a batch of statements in one transaction.
func (a *APIImpl) DBExec(ctx context.Context, option DBExecOption) DBExecResult {
	name, err := normalizeDBName(option.Database)
	if err != nil {
		return DBExecResult{ErrMsg: err.Error()}
	}
	statements := option.Batch
	if len(statements) == 0 {
		statements = []DBStatement{{SQL: option.SQL, Args: option.Args}}
	}
	totalExecs := 0
	for _, statement := range statements {
		if len(statement.Args) > 0 && len(statement.RowsArgs) > 0 {
			return DBExecResult{ErrMsg: "statement cannot set both Args and RowsArgs"}
		}
		if err := validateDBStatement(statement.SQL); err != nil {
			return DBExecResult{ErrMsg: err.Error()}
		}
		if len(statement.RowsArgs) > 0 {
			totalExecs += len(statement.RowsArgs)
		} else {
			totalExecs++
		}
	}
	if totalExecs > maxDBBatchStatements {
		return DBExecResult{ErrMsg: fmt.Sprintf("batch exceeds %d statements", maxDBBatchStatements)}
	}
	db, err := a.openPluginDB(name)
	if err != nil {
		return DBExecResult{ErrMsg: err.Error()}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return DBExecResult{ErrMsg: err.Error()}
	}
	var last sql.Result
	for _, statement := range statements {
		if len(statement.RowsArgs) > 0 {
			stmt, prepErr := tx.PrepareContext(ctx, statement.SQL)
			if prepErr != nil {
				_ = tx.Rollback()
				return DBExecResult{ErrMsg: prepErr.Error()}
			}
			for _, rowArgs := range statement.RowsArgs {
				normalizeDBArgsInPlace(rowArgs)
				last, err = stmt.ExecContext(ctx, rowArgs...)
				if err != nil {
					_ = stmt.Close()
					_ = tx.Rollback()
					return DBExecResult{ErrMsg: err.Error()}
				}
			}
			_ = stmt.Close()
			continue
		}
		normalizeDBArgsInPlace(statement.Args)
		last, err = tx.ExecContext(ctx, statement.SQL, statement.Args...)
		if err != nil {
			_ = tx.Rollback()
			return DBExecResult{ErrMsg: err.Error()}
		}
	}
	if err := tx.Commit(); err != nil {
		return DBExecResult{ErrMsg: err.Error()}
	}
	a.pluginInstance.RecordSQLiteWrite(uint64(totalExecs))
	result := DBExecResult{Success: true}
	if last != nil {
		result.RowsAffected, _ = last.RowsAffected()
		result.LastInsertId, _ = last.LastInsertId()
	}
	return result
}

// DBQuery runs a read statement and returns a bounded number of rows.
func (a *APIImpl) DBQuery(ctx context.Context, option DBQueryOption) DBQueryResult {
	name, err := normalizeDBName(option.Database)
	if err != nil {
		return DBQueryResult{ErrMsg: err.Error()}
	}
	if err := validateDBStatement(option.SQL); err != nil {
		return DBQueryResult{ErrMsg: err.Error()}
	}
	maxRows := option.MaxRows
	if maxRows <= 0 {
		maxRows = defaultDBQueryMaxRows
	}
	maxRows = min(maxRows, hardDBQueryMaxRows)
	db, err := a.openPluginDB(name)
	if err != nil {
		return DBQueryResult{ErrMsg: err.Error()}
	}
	normalizeDBArgsInPlace(option.Args)
	rows, err := db.QueryContext(ctx, option.SQL, option.Args...)
	if err != nil {
		return DBQueryResult{ErrMsg: err.Error()}
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return DBQueryResult{ErrMsg: err.Error()}
	}
	result := DBQueryResult{Success: true, Columns: columns, Rows: [][]any{}}
	for rows.Next() {
		if len(result.Rows) >= maxRows {
			result.Truncated = true
			break
		}
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return DBQueryResult{ErrMsg: err.Error()}
		}
		for i, value := range values {
			if raw, ok := value.([]byte); ok {
				values[i] = string(raw)
			}
		}
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return DBQueryResult{ErrMsg: err.Error()}
	}
	return result
}

func removeDBFiles(path string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// DBDelete closes and removes one plugin database.
func (a *APIImpl) DBDelete(_ context.Context, option DBDeleteOption) DBDeleteResult {
	name, err := normalizeDBName(option.Database)
	if err != nil {
		return DBDeleteResult{ErrMsg: err.Error()}
	}
	path, err := a.pluginDBPath(name)
	if err != nil {
		return DBDeleteResult{ErrMsg: err.Error()}
	}
	closePluginDB(a.pluginInstance.Metadata.Id, name)
	if err := removeDBFiles(path); err != nil {
		return DBDeleteResult{ErrMsg: err.Error()}
	}
	return DBDeleteResult{Success: true}
}

// DBRename atomically replaces database To with database From, so a rebuilt index goes live in one step.
func (a *APIImpl) DBRename(_ context.Context, option DBRenameOption) DBRenameResult {
	from, err := normalizeDBName(option.From)
	if err != nil {
		return DBRenameResult{ErrMsg: err.Error()}
	}
	to, err := normalizeDBName(option.To)
	if err != nil {
		return DBRenameResult{ErrMsg: err.Error()}
	}
	if from == to {
		return DBRenameResult{ErrMsg: "From and To must differ"}
	}
	fromPath, err := a.pluginDBPath(from)
	if err != nil {
		return DBRenameResult{ErrMsg: err.Error()}
	}
	toPath, err := a.pluginDBPath(to)
	if err != nil {
		return DBRenameResult{ErrMsg: err.Error()}
	}
	pluginID := a.pluginInstance.Metadata.Id
	// Closing checkpoints the WAL, so the main file is complete before it is moved.
	closePluginDB(pluginID, from)
	closePluginDB(pluginID, to)
	if _, statErr := os.Stat(fromPath); statErr != nil {
		return DBRenameResult{ErrMsg: statErr.Error()}
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(toPath + suffix)
		_ = os.Remove(fromPath + suffix)
	}
	if err := os.Rename(fromPath, toPath); err != nil {
		return DBRenameResult{ErrMsg: err.Error()}
	}
	_ = processmemory.ReleaseIdleNativeHeap()
	return DBRenameResult{Success: true}
}
