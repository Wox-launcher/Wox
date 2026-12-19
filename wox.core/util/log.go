package util

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"wox/util/diagnostic"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var logInstance *Log
var logOnce sync.Once

const (
	logRetentionDays        = 5
	logFileBaseName         = "wox.log"
	closeMaintenanceTimeout = 2 * time.Second
)

type Log struct {
	logger      *zap.Logger
	writer      io.Writer
	level       zap.AtomicLevel
	fileWriter  *Lumberjack
	logFolder   string
	clearLogMux sync.Mutex

	lifecycleMux      sync.Mutex
	maintenanceCancel context.CancelFunc
	maintenanceDone   chan struct{}
}

func GetLogger() *Log {
	logOnce.Do(func() {
		logFolder := GetLocation().GetLogDirectory()
		logInstance = CreateLogger(logFolder)
		// Only the process-wide logger may own the standard library log output;
		// doing this inside CreateLogger let every extra logger hijack it.
		log.SetFlags(0) // remove default timestamp
		log.SetOutput(logInstance.writer)
		setCrashOutput(logInstance)
		logInstance.startMaintenanceRoutine()
	})
	return logInstance
}

func setCrashOutput(logInstance *Log) {
	logFile := path.Join(GetLocation().GetLogDirectory(), "crash.log")
	// Open file in append mode instead of create
	crashFile, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		logInstance.Error(context.Background(), fmt.Sprintf("failed to open crash log file: %s", diagnostic.ErrorKind(err)))
		return
	}
	defer crashFile.Close()

	// Verify write permission
	if err := crashFile.Chmod(0600); err != nil {
		logInstance.Error(context.Background(), fmt.Sprintf("failed to set crash log file permission: %s", diagnostic.ErrorKind(err)))
		return
	}

	setCrashOutputErr := debug.SetCrashOutput(crashFile, debug.CrashOptions{})
	if setCrashOutputErr != nil {
		logInstance.Error(context.Background(), fmt.Sprintf("failed to set crash output: %s", diagnostic.ErrorKind(setCrashOutputErr)))
		return
	}
}

func CreateLogger(logFolder string) *Log {
	if _, err := os.Stat(logFolder); os.IsNotExist(err) {
		os.MkdirAll(logFolder, 0700)
	}

	logImpl := &Log{
		logFolder: logFolder,
	}
	defaultLogLevel := zap.InfoLevel
	if IsDev() {
		defaultLogLevel = zap.DebugLevel
	}

	logImpl.logger, logImpl.writer, logImpl.fileWriter, logImpl.level = createLogger(logFolder, defaultLogLevel)
	return logImpl
}

func (l *Log) GetWriter() io.Writer {
	return l.writer
}

// ExternalOutputWriter routes arbitrary child process output through the current debug level.
func (l *Log) ExternalOutputWriter() io.Writer { return externalOutputWriter{l} }

type externalOutputWriter struct{ log *Log }

func (w externalOutputWriter) Write(p []byte) (int, error) {
	if len(p) > 0 && w.log.level.Enabled(zap.DebugLevel) {
		w.log.Debug(context.Background(), "[child output] "+strings.TrimRight(string(p), "\r\n"))
	}
	return len(p), nil
}

// CloseFile releases the current log file. A later log entry can reopen it.
func (l *Log) CloseFile() error {
	l.lifecycleMux.Lock()
	cancel := l.maintenanceCancel
	done := l.maintenanceDone
	l.lifecycleMux.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(closeMaintenanceTimeout):
		}
	}
	return l.fileWriter.Close()
}

func (l *Log) CurrentLogPath() string {
	if l.fileWriter == nil {
		return path.Join(l.logFolder, logFileBaseName)
	}
	return l.fileWriter.CurrentFilename()
}

func formatMsg(context context.Context, msg string, level string) string {
	var builder strings.Builder
	builder.Grow(256)
	builder.WriteString(FormatTimestampWithMs(GetSystemTimestamp()))
	builder.WriteString(" G")
	builder.WriteString(LeftPad(strconv.FormatInt(GetGID(), 10), 7, '0'))
	builder.WriteString(" ")
	if traceId := GetContextTraceId(context); traceId != "" {
		builder.WriteString(traceId)
		builder.WriteString(" ")
	}
	builder.WriteString(fmt.Sprintf("[%s] ", level))
	if componentName := GetContextComponentName(context); componentName != "" {
		builder.WriteString(fmt.Sprintf("[%s] ", componentName))
	}
	builder.WriteString(msg)
	return builder.String()
}

func (l *Log) Debug(context context.Context, msg string) {
	l.logger.Debug(formatMsg(context, msg, "DBG"))
}

func (l *Log) Warn(context context.Context, msg string) {
	l.logger.Warn(formatMsg(context, msg, "WRN"))
}

func (l *Log) Info(context context.Context, msg string) {
	l.logger.Info(formatMsg(context, msg, "INF"))
}

func (l *Log) Error(context context.Context, msg string) {
	l.logger.Error(formatMsg(context, msg, "ERR"))
}

func (l *Log) SetLevel(level string) string {
	normalizedLevel := NormalizeLogLevel(level)
	l.level.SetLevel(parseZapLevel(normalizedLevel))
	return normalizedLevel
}

// ClearHistory preserves additional active files owned by independent log writers.
func (l *Log) ClearHistory(preservedLogNames ...string) error {
	l.clearLogMux.Lock()
	defer l.clearLogMux.Unlock()

	if err := l.fileWriter.Rotate(); err != nil {
		return err
	}

	logFileName := filepath.Base(l.fileWriter.CurrentFilename())
	entries, err := os.ReadDir(l.logFolder)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if name == logFileName || name == "crash.log" {
			continue
		}
		if slices.Contains(preservedLogNames, name) {
			// Truncate preserved active logs in place so running writers keep their file descriptor.
			_ = os.Truncate(path.Join(l.logFolder, name), 0)
			continue
		}

		removeErr := os.Remove(path.Join(l.logFolder, name))
		if removeErr != nil && !os.IsNotExist(removeErr) {
			return removeErr
		}
	}

	clearHostLogs(filepath.Join(l.logFolder, "hosts"))

	crashLogPath := path.Join(l.logFolder, "crash.log")
	crashFile, err := os.OpenFile(crashLogPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	return crashFile.Close()
}

// clearHostLogs truncates active host logs in place and removes rotated host logs.
func clearHostLogs(hostsDir string) {
	entries, err := os.ReadDir(hostsDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		target := filepath.Join(hostsDir, name)
		if name == "node.log" || name == "python.log" {
			_ = os.Truncate(target, 0)
		} else {
			_ = os.Remove(target)
		}
	}
}

func (l *Log) startMaintenanceRoutine() {
	ctx, cancel := context.WithCancel(NewTraceContext())
	done := make(chan struct{})

	l.lifecycleMux.Lock()
	l.maintenanceCancel = cancel
	l.maintenanceDone = done
	l.lifecycleMux.Unlock()

	Go(ctx, "log maintenance", func() {
		defer close(done)
		l.runMaintenance(ctx)

		for {
			timer := time.NewTimer(durationUntilNextLocalMidnight(currentTime()))
			select {
			case <-timer.C:
				l.runMaintenance(NewTraceContext())
			case <-ctx.Done():
				timer.Stop()
				return
			}
		}
	})
}

func (l *Log) runMaintenance(ctx context.Context) {
	if l.fileWriter == nil {
		return
	}

	l.clearLogMux.Lock()
	defer l.clearLogMux.Unlock()

	if err := l.fileWriter.EnsureDailyRollover(); err != nil {
		l.Error(ctx, fmt.Sprintf("failed to roll over daily log: %s", diagnostic.ErrorKind(err)))
	}

	l.cleanupExpiredLogs(ctx)
}

func (l *Log) cleanupExpiredLogs(ctx context.Context) {
	if l.fileWriter == nil {
		return
	}

	if err := l.fileWriter.millRunOnce(); err != nil {
		l.Error(ctx, fmt.Sprintf("failed to cleanup rotated logs: %s", diagnostic.ErrorKind(err)))
	}

	removedCount, err := l.cleanupStandaloneLogFiles()
	if err != nil {
		l.Error(ctx, fmt.Sprintf("failed to cleanup standalone logs: %s", diagnostic.ErrorKind(err)))
		return
	}
	if removedCount > 0 {
		l.Info(ctx, fmt.Sprintf("cleaned up %d expired standalone log files", removedCount))
	}
}

func (l *Log) cleanupStandaloneLogFiles() (int, error) {
	if l.fileWriter == nil || logRetentionDays <= 0 {
		return 0, nil
	}

	cutoff := startOfDay(currentTime()).AddDate(0, 0, -logRetentionDays)
	entries, err := os.ReadDir(l.logFolder)
	if err != nil {
		return 0, err
	}

	removedCount := 0
	currentLogFileName := path.Base(l.fileWriter.CurrentFilename())
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if name == currentLogFileName {
			continue
		}

		info, infoErr := entry.Info()
		if infoErr != nil {
			return removedCount, infoErr
		}
		if !isExpiredLogFile(name, info.ModTime(), cutoff) {
			continue
		}

		filePath := path.Join(l.logFolder, name)
		if name == "crash.log" || name == "supervisor.log" {
			// Keep active append-only log inodes intact because other writers may hold open handles.
			truncateErr := os.Truncate(filePath, 0)
			if truncateErr != nil && !os.IsNotExist(truncateErr) {
				return removedCount, truncateErr
			}
		} else {
			removeErr := os.Remove(filePath)
			if removeErr != nil && !os.IsNotExist(removeErr) {
				return removedCount, removeErr
			}
		}
		removedCount++
	}

	removedCount += cleanupExpiredHostLogs(filepath.Join(l.logFolder, "hosts"), cutoff)

	return removedCount, nil
}

func cleanupExpiredHostLogs(hostsDir string, cutoff time.Time) int {
	entries, err := os.ReadDir(hostsDir)
	if err != nil {
		return 0
	}
	cleaned := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		name := entry.Name()
		target := filepath.Join(hostsDir, name)
		if name == "node.log" || name == "python.log" {
			if os.Truncate(target, 0) == nil {
				cleaned++
			}
		} else if os.Remove(target) == nil {
			cleaned++
		}
	}
	return cleaned
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func durationUntilNextLocalMidnight(t time.Time) time.Duration {
	nextMidnight := startOfDay(t).AddDate(0, 0, 1)
	return nextMidnight.Sub(t)
}

// isExpiredLogFile keeps retention decisions in one place for daily log files
// and legacy standalone logs that do not carry a date in their filename.
func isExpiredLogFile(name string, modTime time.Time, cutoff time.Time) bool {
	if logDate, ok := dateFromDailyLogName(name); ok {
		return logDate.Before(cutoff)
	}

	switch name {
	case logFileBaseName, "crash.log", "update.log", "supervisor.log":
		return modTime.Before(cutoff)
	default:
		return false
	}
}

// dateFromDailyLogName extracts the YYYYMMDD suffix from daily backup logs.
func dateFromDailyLogName(name string) (time.Time, bool) {
	normalizedName := strings.TrimSuffix(name, compressSuffix)
	ext := path.Ext(logFileBaseName)
	prefix := strings.TrimSuffix(logFileBaseName, ext) + "."
	if !strings.HasPrefix(normalizedName, prefix) || !strings.HasSuffix(normalizedName, ext) {
		return time.Time{}, false
	}

	datePart := strings.TrimSuffix(strings.TrimPrefix(normalizedName, prefix), ext)
	if len(datePart) < len(dailyTimeFormat) {
		return time.Time{}, false
	}
	if suffix := datePart[len(dailyTimeFormat):]; suffix != "" && !strings.HasPrefix(suffix, ".") {
		return time.Time{}, false
	}
	datePart = datePart[:len(dailyTimeFormat)]
	if _, err := strconv.Atoi(datePart); err != nil {
		return time.Time{}, false
	}

	parsedDate, err := time.ParseInLocation(dailyTimeFormat, datePart, currentTime().Location())
	if err != nil {
		return time.Time{}, false
	}
	return parsedDate, true
}

func NormalizeLogLevel(level string) string {
	normalizedLevel := strings.ToUpper(strings.TrimSpace(level))
	if normalizedLevel == "DEBUG" {
		return "DEBUG"
	}
	return "INFO"
}

func parseZapLevel(level string) zapcore.Level {
	if NormalizeLogLevel(level) == "DEBUG" {
		return zap.DebugLevel
	}
	return zap.InfoLevel
}

// ChildLogOutput gives a worker the parent's level and a serialized sink for its formatted lines.
// Only the parent should open, rotate, or maintain the active file.
func (l *Log) ChildLogOutput() (io.Writer, string) {
	if l.fileWriter != nil {
		return l.fileWriter, l.level.Level().String()
	}
	return l.writer, l.level.Level().String()
}

// InitChildLogger directs a short-lived process's diagnostics to its parent without opening a log file.
func InitChildLogger(output io.Writer, level string) {
	logOnce.Do(func() {
		atomicLevel := zap.NewAtomicLevelAt(parseZapLevel(level))
		logInstance = &Log{logger: newOutputLogger(output, atomicLevel), writer: output, level: atomicLevel}
		log.SetOutput(output)
	})
}

func newOutputLogger(output io.Writer, level zap.AtomicLevel) *zap.Logger {
	cfg := zap.NewDevelopmentEncoderConfig()
	cfg.EncodeTime = nil
	cfg.EncodeLevel = nil
	return zap.New(zapcore.NewCore(zapcore.NewConsoleEncoder(cfg), zapcore.AddSync(output), level))
}

func createLogger(logFolder string, initialLevel zapcore.Level) (*zap.Logger, io.Writer, *Lumberjack, zap.AtomicLevel) {
	fileWriter := &Lumberjack{
		Filename:  path.Join(logFolder, logFileBaseName),
		LocalTime: true,
		Daily:     true,
	}
	atomicLevel := zap.NewAtomicLevelAt(initialLevel)
	zapLogger := newOutputLogger(fileWriter, atomicLevel)

	reader, writer := io.Pipe()
	Go(NewTraceContext(), "log reader", func() {
		defer reader.Close()
		defer writer.Close()
		buf := make([]byte, 2048)
		for {
			n, err := reader.Read(buf)
			if err != nil {
				break
			}
			msg := string(buf[:n])
			//remove newline in msg
			msg = strings.TrimRight(msg, "\n")
			zapLogger.Info(formatMsg(NewTraceContext(), fmt.Sprintf("[SYS LOG] %s", msg), "INF"))
		}
	})

	return zapLogger, writer, fileWriter, atomicLevel
}
