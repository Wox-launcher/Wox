package shell

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/plugin/system/shell/interactive"
	"wox/util"

	"github.com/google/uuid"
)

const maxRetainedFinishedSessions = 20

var (
	shellMetadataRefreshInterval = 250 * time.Millisecond
	shellPendingBindingTimeout   = 2 * time.Second
	shellExitSyncRetryInterval   = 25 * time.Millisecond
)

// shellResultBinding tracks one query result row displaying a running shellCommandSession
// so elapsed-time ticks and exit updates synchronize every visible copy of that session
// (for example, a widget-focused saved command row and its corresponding history row).
type shellResultBinding struct {
	ctx        context.Context
	resultID   string
	data       shellContextData
	isGlobal   bool
	isSavedRow bool
	delivered  bool
	registered time.Time
}

// shellCommandSession tracks a Core-owned single-command Ghostty PTY session.
type shellCommandSession struct {
	id         string
	historyID  string
	savedKey   string
	command    string
	session    *interactive.Session
	startTime  time.Time
	finishedAt time.Time
	mu         sync.RWMutex
	status     string
	exitCode   int
	isRunning  bool

	bindings       []shellResultBinding
	updaterRunning bool
	stopCh         chan struct{}
	stopClosed     bool
}

func (c *shellCommandSession) snapshot() (isRunning bool, status string, exitCode int, startTime time.Time) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isRunning, c.status, c.exitCode, c.startTime
}

func (c *shellCommandSession) isStillRunning() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isRunning
}

func (c *shellCommandSession) addBindingLocked(binding shellResultBinding) {
	if binding.resultID == "" {
		return
	}
	for i := range c.bindings {
		if c.bindings[i].resultID == binding.resultID {
			binding.delivered = c.bindings[i].delivered || binding.delivered
			c.bindings[i] = binding
			return
		}
	}
	c.bindings = append(c.bindings, binding)
}

// snapshotAndBind atomically inspects session status and registers a query result row
// while still running, preventing an imminent exit from racing ahead of binding.
func (c *shellCommandSession) snapshotAndBind(binding shellResultBinding) (isRunning bool, status string, exitCode int, startTime time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isRunning {
		c.addBindingLocked(binding)
	}
	return c.isRunning, c.status, c.exitCode, c.startTime
}

// attachBinding registers a row before or during execution and reports whether the session is still running.
func (c *shellCommandSession) attachBinding(binding shellResultBinding) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.isRunning {
		c.addBindingLocked(binding)
	}
	return c.isRunning
}

// finish transitions the session to a terminal state, wakes any running metadata updater,
// and transfers all attached result bindings to the caller for final UI synchronization.
func (c *shellCommandSession) finish(status string, exitCode int, endedAt time.Time) []shellResultBinding {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.isRunning = false
	c.status = status
	c.exitCode = exitCode
	c.finishedAt = endedAt
	if c.stopCh != nil && !c.stopClosed {
		close(c.stopCh)
		c.stopClosed = true
	}
	bindings := append([]shellResultBinding(nil), c.bindings...)
	c.bindings = nil
	return bindings
}

// stopBindings stops the running metadata updater and discards bindings when a session is deleted.
func (c *shellCommandSession) stopBindings() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.isRunning = false
	if c.stopCh != nil && !c.stopClosed {
		close(c.stopCh)
		c.stopClosed = true
	}
	c.bindings = nil
}

// detachedQueryContext keeps explicit window/query scope for async UpdateResult calls without
// inheriting cancellation from the originating Query or Action request.
func detachedQueryContext(ctx context.Context, sessionID string, queryID string) context.Context {
	base := context.Background()
	if ctx != nil {
		base = context.WithoutCancel(ctx)
		if sessionID == "" {
			sessionID = util.GetContextSessionId(ctx)
		}
		if queryID == "" {
			queryID = util.GetContextQueryId(ctx)
		}
	}
	if sessionID != "" {
		base = util.WithSessionContext(base, sessionID)
	}
	if queryID != "" {
		base = util.WithQueryIdContext(base, queryID)
	}
	return base
}

// updateBoundResult pushes either a lightweight running subtitle tick or a full state update
// (clearing the running indicator, updating preview status, and toggling Stop/Execute actions).
func (s *ShellPlugin) updateBoundResult(cs *shellCommandSession, binding shellResultBinding, fullUpdate bool) bool {
	if s.api == nil || cs == nil || binding.resultID == "" {
		return false
	}

	ctx := binding.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	isRunning, status, _, started := cs.snapshot()
	if !isRunning {
		fullUpdate = true
	}

	var subTitle string
	if isRunning {
		subTitle = s.formatRunningElapsedSubtitle(ctx, time.Since(started))
	} else if binding.isSavedRow {
		lastRun := started.Format("2006-01-02 15:04:05")
		subTitle = fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_last_run"), lastRun)
	} else {
		subTitle = started.Format("2006-01-02 15:04:05")
	}

	if !fullUpdate {
		return s.api.UpdateResult(ctx, plugin.UpdatableResult{
			Id:       binding.resultID,
			SubTitle: &subTitle,
		})
	}

	title := s.buildSessionTitle(ctx, displayTitleForCommand(binding.data), status)
	preview := s.buildShellPreview(ctx, interactive.Options{
		Mode:        interactive.PreviewModeSession,
		SessionID:   cs.id,
		HistoryID:   cs.historyID,
		Command:     binding.data.Command,
		Interpreter: binding.data.Interpreter,
		Directory:   binding.data.WorkingDirectory,
		Status:      status,
	}, binding.data)
	tails := s.buildHistoryTails(ctx, status)
	if binding.isGlobal {
		tails = append(tails, s.buildGlobalCommandTails(ctx, binding.data.Interpreter, binding.data.WorkingDirectory, binding.data.Background)...)
	}

	updatable := plugin.UpdatableResult{
		Id:       binding.resultID,
		Title:    &title,
		SubTitle: &subTitle,
		Preview:  &preview,
		Tails:    &tails,
	}

	currentResult := s.api.GetUpdatableResult(ctx, binding.resultID)
	if currentResult != nil && currentResult.Actions != nil {
		actions := *currentResult.Actions
		for i := range actions {
			if actions[i].ContextData == nil {
				actions[i].ContextData = map[string]string{}
			} else {
				actions[i].ContextData = maps.Clone(actions[i].ContextData)
			}
			actions[i].ContextData[shellActionSessionIDKey] = cs.id
			actions[i].ContextData[shellActionHistoryIDKey] = cs.historyID
			if _, isSavedCommandAction := actions[i].ContextData[shellActionCommandIndexKey]; isSavedCommandAction {
				continue
			}
			actions[i].ContextData[shellActionCommandKey] = binding.data.Command
			actions[i].ContextData[shellActionInterpreterKey] = binding.data.Interpreter
			if strings.TrimSpace(binding.data.WorkingDirectory) != "" {
				actions[i].ContextData[shellActionWorkingDirKey] = binding.data.WorkingDirectory
			} else {
				delete(actions[i].ContextData, shellActionWorkingDirKey)
			}
			if strings.TrimSpace(binding.data.Title) != "" {
				actions[i].ContextData[shellActionTitleKey] = binding.data.Title
			} else {
				delete(actions[i].ContextData, shellActionTitleKey)
			}
		}
		s.refreshCommandActionForms(actions, binding.data)
		if len(actions) > 0 {
			if isRunning {
				actions[0].Name = i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_stop")
				actions[0].Icon = icons.Get(icons.ActionTerminate)
			} else if binding.isSavedRow {
				actions[0].Name = i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute")
				actions[0].Icon = icons.Get(icons.ActionExecute)
			} else {
				actions[0].Name = i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_reexecute")
				actions[0].Icon = icons.Get(icons.ActionUpdate)
			}
		}
		updatable.Actions = &actions
	}

	return s.api.UpdateResult(ctx, updatable)
}

// ensureSessionUpdater starts at most one elapsed-time updater goroutine per running session
// and exits automatically once no bound result rows remain visible.
func (s *ShellPlugin) ensureSessionUpdater(cs *shellCommandSession) {
	if s.api == nil || cs == nil {
		return
	}
	cs.mu.Lock()
	if !cs.isRunning || cs.updaterRunning || len(cs.bindings) == 0 {
		cs.mu.Unlock()
		return
	}
	cs.updaterRunning = true
	stopCh := cs.stopCh
	cs.mu.Unlock()

	util.Go(context.Background(), "shell command metadata updater", func() {
		defer func() {
			cs.mu.Lock()
			cs.updaterRunning = false
			needRestart := cs.isRunning && len(cs.bindings) > 0
			cs.mu.Unlock()
			if needRestart {
				s.ensureSessionUpdater(cs)
			}
		}()

		ticker := time.NewTicker(shellMetadataRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				if !s.refreshRunningSessionBindings(cs) {
					return
				}
			}
		}
	})
}

func (s *ShellPlugin) refreshRunningSessionBindings(cs *shellCommandSession) bool {
	cs.mu.RLock()
	if !cs.isRunning || len(cs.bindings) == 0 {
		cs.mu.RUnlock()
		return false
	}
	snapshot := append([]shellResultBinding(nil), cs.bindings...)
	cs.mu.RUnlock()

	now := time.Now()
	var deliveredIDs []string
	var droppedIDs []string
	for _, binding := range snapshot {
		if s.updateBoundResult(cs, binding, false) {
			if !binding.delivered {
				deliveredIDs = append(deliveredIDs, binding.resultID)
			}
		} else if binding.delivered || now.Sub(binding.registered) >= shellPendingBindingTimeout {
			droppedIDs = append(droppedIDs, binding.resultID)
		}
	}

	if len(deliveredIDs) > 0 || len(droppedIDs) > 0 {
		cs.mu.Lock()
		if !cs.isRunning {
			cs.mu.Unlock()
			return false
		}
		for _, id := range deliveredIDs {
			for i := range cs.bindings {
				if cs.bindings[i].resultID == id {
					cs.bindings[i].delivered = true
					break
				}
			}
		}
		if len(droppedIDs) > 0 {
			kept := cs.bindings[:0]
			for _, binding := range cs.bindings {
				drop := false
				for _, id := range droppedIDs {
					if binding.resultID == id {
						drop = true
						break
					}
				}
				if !drop {
					kept = append(kept, binding)
				}
			}
			cs.bindings = kept
		}
		hasMore := len(cs.bindings) > 0
		cs.mu.Unlock()
		return hasMore
	}

	cs.mu.RLock()
	hasMore := cs.isRunning && len(cs.bindings) > 0
	cs.mu.RUnlock()
	return hasMore
}

// syncBindingsOnExit pushes the final non-running state to every row bound to the session.
// Rows just created by Query() may not have reached the UI yet when a fast command exits,
// so undelivered bindings are retried briefly in the background without blocking Session.run.
func (s *ShellPlugin) syncBindingsOnExit(cs *shellCommandSession, bindings []shellResultBinding) {
	if s.api == nil || cs == nil || len(bindings) == 0 {
		return
	}

	now := time.Now()
	var pending []shellResultBinding
	for _, binding := range bindings {
		if s.updateBoundResult(cs, binding, true) {
			continue
		}
		if !binding.delivered && now.Sub(binding.registered) < shellPendingBindingTimeout {
			pending = append(pending, binding)
		}
	}
	if len(pending) == 0 {
		return
	}

	util.Go(context.Background(), "shell command exit ui sync", func() {
		ticker := time.NewTicker(shellExitSyncRetryInterval)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			remaining := pending[:0]
			for _, binding := range pending {
				if s.updateBoundResult(cs, binding, true) {
					continue
				}
				if now.Sub(binding.registered) < shellPendingBindingTimeout {
					remaining = append(remaining, binding)
				}
			}
			pending = remaining
			if len(pending) == 0 {
				return
			}
		}
	})
}

func (s *ShellPlugin) isHistorySessionRunning(history *ShellHistory) bool {
	if history == nil {
		return false
	}
	if history.Background {
		return true
	}
	if sid, ok := s.historySessions.Load(history.ID); ok {
		if cs, exists := s.commandSessions.Load(sid); exists {
			return cs.isStillRunning()
		}
	}
	if history.SessionID != "" {
		if cs, exists := s.commandSessions.Load(history.SessionID); exists {
			return cs.isStillRunning()
		}
	}
	return false
}

func (s *ShellPlugin) initSessionStores() {
	s.sessionStoreOnce.Do(func() {
		s.commandSessions = util.NewHashMap[string, *shellCommandSession]()
		s.historySessions = util.NewHashMap[string, string]()
		s.resultSessions = util.NewHashMap[string, string]()
		s.savedCmdSessions = util.NewHashMap[string, string]()
		s.interactiveID = uuid.NewString()
	})
}

func (s *ShellPlugin) currentInteractiveID() string {
	s.initSessionStores()
	s.interactiveMu.Lock()
	defer s.interactiveMu.Unlock()
	if s.interactiveID == "" {
		s.interactiveID = uuid.NewString()
	}
	return s.interactiveID
}

// interactiveShellInterpreter preserves configured shells and interactive REPLs, falling back to the platform default only when empty or unknown.
func interactiveShellInterpreter(interpreter string) string {
	interpreter = strings.TrimSpace(interpreter)
	switch {
	case util.IsWindows() && (interpreter == "powershell" || interpreter == "cmd" || interpreter == "bash" || interpreter == "python" || interpreter == "python3" || interpreter == "node"):
		return interpreter
	case !util.IsWindows() && (interpreter == "bash" || interpreter == "zsh" || interpreter == "sh" || interpreter == "python" || interpreter == "python3" || interpreter == "node"):
		return interpreter
	default:
		return getDefaultInterpreter()
	}
}

// OpenShellPreview resolves any WoxPreviewTypeShell request to either a Core-owned live session
// (ownedByViewer=false) or a lightweight read-only Ghostty replay session (ownedByViewer=true).
func (s *ShellPlugin) OpenShellPreview(ctx context.Context, options interactive.Options, size interactive.Size) (*interactive.Session, bool, error) {
	s.initSessionStores()
	switch options.Mode {
	case interactive.PreviewModeInteractive:
		session, err := s.getOrStartInteractiveSession(options, size)
		return session, false, err

	case interactive.PreviewModeSession:
		if options.SessionID != "" {
			if cs, ok := s.commandSessions.Load(options.SessionID); ok && cs.session != nil {
				return cs.session, false, nil
			}
		}
		if options.HistoryID != "" {
			return s.openHistoryPreview(ctx, options.HistoryID, options.Command, size)
		}
		session, err := interactive.NewStatic(options.Text, options.Status, size)
		return session, true, err

	case interactive.PreviewModeHistory:
		return s.openHistoryPreview(ctx, options.HistoryID, options.Command, size)

	default:
		session, err := interactive.NewStatic(options.Text, options.Status, size)
		return session, true, err
	}
}

func (s *ShellPlugin) openHistoryPreview(ctx context.Context, historyID string, fallbackCommand string, size interactive.Size) (*interactive.Session, bool, error) {
	if historyID != "" {
		if sid, ok := s.historySessions.Load(historyID); ok {
			if cs, ok := s.commandSessions.Load(sid); ok && cs.session != nil {
				return cs.session, false, nil
			}
		}
		if s.historyManager != nil {
			history, err := s.historyManager.GetByID(ctx, historyID)
			if err == nil && history != nil {
				if history.SessionID != "" {
					if cs, ok := s.commandSessions.Load(history.SessionID); ok && cs.session != nil {
						return cs.session, false, nil
					}
				}
				output := history.OutputSummary
				if output == "" && history.OutputPath != "" {
					if raw, readErr := os.ReadFile(history.OutputPath); readErr == nil && len(raw) > 0 {
						output = string(raw)
					}
				}
				if output == "" && history.Command != "" {
					output = "$ " + history.Command
				}
				session, createErr := interactive.NewStatic(output, history.Status, size)
				return session, true, createErr
			}
		}
	}
	text := ""
	if fallbackCommand != "" {
		text = "$ " + fallbackCommand
	}
	session, err := interactive.NewStatic(text, "idle", size)
	return session, true, err
}

// sameWorkingDirectory reports whether two working-directory paths refer to the same location.
func sameWorkingDirectory(a, b string) bool {
	a = filepath.Clean(strings.TrimSpace(a))
	b = filepath.Clean(strings.TrimSpace(b))
	if a == "." || b == "." {
		return false
	}
	if a == b {
		return true
	}
	if util.IsWindows() && strings.EqualFold(a, b) {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// getOrStartInteractiveSession keeps the interactive Shell alive across row switches and window hides.
// If it has not run a command yet and the requested directory or interpreter changed, it restarts at the new target.
func (s *ShellPlugin) getOrStartInteractiveSession(options interactive.Options, size interactive.Size) (*interactive.Session, error) {
	s.interactiveMu.Lock()
	defer s.interactiveMu.Unlock()

	interp := interactiveShellInterpreter(options.Interpreter)
	dir := strings.TrimSpace(options.Directory)
	if dir == "" {
		dir = userHomeDirectory()
	}

	if s.interactiveSession != nil && !s.interactiveSession.Exited() {
		unused := !s.interactiveSession.HasExecutedCommand()
		sameTarget := s.interactiveSession.Directory() == dir && s.interactiveSession.Interpreter() == interp
		if !unused || sameTarget {
			return s.interactiveSession, nil
		}
		s.interactiveSession.Close()
		s.interactiveSession = nil
	}

	if s.interactiveSession != nil {
		s.interactiveSession.Close()
		s.interactiveSession = nil
	}

	var hasInteracted atomic.Bool
	session, err := interactive.StartInteractive(context.Background(), interactive.Options{
		Interpreter: interp,
		Directory:   dir,
	}, size, interactive.InteractiveHooks{
		OnCommandStart: func(record interactive.CommandRecord) {
			hasInteracted.Store(true)
			if record.Directory != "" {
				s.rememberWorkingDirectory(context.Background(), record.Directory)
			}
		},
		OnDirectory: func(cwd string) {
			// Startup prompt probes echo the initial directory before any user command runs;
			// ignore only those initial echoes so commands that omit OnCommandStart (e.g.
			// HISTCONTROL=ignorespace leading-space cd) still record real directory changes.
			if !hasInteracted.Load() && sameWorkingDirectory(cwd, dir) {
				return
			}
			hasInteracted.Store(true)
			s.rememberWorkingDirectory(context.Background(), cwd)
		},
	})
	if err != nil {
		return nil, err
	}
	s.interactiveSession = session
	return session, nil
}

// ResetInteractiveShell closes any running interactive shell so the next open starts cleanly.
func (s *ShellPlugin) ResetInteractiveShell() {
	s.restartInteractiveShell("")
}

// restartInteractiveShell closes the current interactive shell and assigns a fresh instance ID.
func (s *ShellPlugin) restartInteractiveShell(directory string) {
	s.initSessionStores()
	s.interactiveMu.Lock()
	if s.interactiveSession != nil {
		s.interactiveSession.Close()
		s.interactiveSession = nil
	}
	s.interactiveID = uuid.NewString()
	s.interactiveMu.Unlock()
	if strings.TrimSpace(directory) != "" {
		s.rememberWorkingDirectory(context.Background(), directory)
	}
}

// evictOldCommandSessions closes finished sessions beyond the retention limit so C memory stays bounded.
func (s *ShellPlugin) evictOldCommandSessions() {
	var finished []*shellCommandSession
	s.commandSessions.Range(func(_ string, cs *shellCommandSession) bool {
		cs.mu.RLock()
		done := !cs.isRunning
		cs.mu.RUnlock()
		if done {
			finished = append(finished, cs)
		}
		return true
	})
	if len(finished) <= maxRetainedFinishedSessions {
		return
	}
	sort.Slice(finished, func(i, j int) bool {
		return finished[i].finishedAt.Before(finished[j].finishedAt)
	})
	for _, cs := range finished[:len(finished)-maxRetainedFinishedSessions] {
		s.commandSessions.Delete(cs.id)
		if cs.historyID != "" {
			if cur, ok := s.historySessions.Load(cs.historyID); ok && cur == cs.id {
				s.historySessions.Delete(cs.historyID)
			}
		}
		if cs.session != nil {
			cs.session.Close()
		}
	}
}
