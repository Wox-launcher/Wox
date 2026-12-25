package ui

import (
	"context"
	"sync"

	"wox/util"
)

// windowState publishes one consistent view of launcher sessions and independent
// windows to plugins, global hotkeys and hidden-memory cleanup.
type windowState struct {
	mu               sync.RWMutex
	primarySessionID string
	primaryVisible   bool
	secondary        *util.HashMap[string, bool]
	settingsOpen     bool
	onboardingOpen   bool
	recording        bool
}

func (s *windowState) registerPrimary(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.primarySessionID = sessionID
	s.primaryVisible = false
}

// setLauncherVisible changes only the originating session. A launcher focus
// transition must not dismiss Settings or interrupt its active recorder.
func (s *windowState) setLauncherVisible(sessionID string, visible bool) (primary bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sessionID != "" && sessionID != s.primarySessionID {
		if s.secondary == nil {
			s.secondary = util.NewHashMap[string, bool]()
		}
		s.secondary.Store(sessionID, visible)
		return false
	}
	s.primaryVisible = visible
	if !s.settingsOpen && !s.onboardingOpen {
		s.recording = false
	}
	return true
}

// forgetSecondary removes the session when its native launcher is destroyed.
func (s *windowState) forgetSecondary(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.secondary != nil {
		s.secondary.Delete(sessionID)
	}
}

// Settings and onboarding replace each other. A late close from the previous
// window must not clear the recorder belonging to its replacement.
func (s *windowState) setSettingsOpen(open bool) (stopRecorder bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stopRecorder = s.settingsOpen && !open && s.recording
	s.settingsOpen = open
	if open {
		s.onboardingOpen = false
	} else if !s.onboardingOpen {
		s.recording = false
	}
	return stopRecorder
}

// setOnboardingOpen tracks the guide even while the launcher is hidden.
func (s *windowState) setOnboardingOpen(open bool) (stopRecorder bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stopRecorder = s.onboardingOpen && !open && s.recording
	s.onboardingOpen = open
	if open {
		s.settingsOpen = false
	} else if !s.settingsOpen {
		s.recording = false
	}
	return stopRecorder
}

func (s *windowState) setRecording(recording bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recording = recording
}

func (s *windowState) appVisibleLocked() bool {
	return s.primaryVisible || s.settingsOpen || s.onboardingOpen
}

func (s *windowState) recordingActive() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recording && s.appVisibleLocked()
}

func (s *windowState) IsInSettingView() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settingsOpen
}

func (s *windowState) IsPrimarySession(sessionID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sessionID == "" || sessionID == s.primarySessionID
}

// IsVisible distinguishes a known launcher's visibility from app visibility.
// A secondary panel alone does not make the main app visible to plugins.
func (s *windowState) IsVisible(ctx context.Context) bool {
	sessionID := util.GetContextSessionId(ctx)
	if util.IsHeadlessSession(sessionID) {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if sessionID != "" {
		if sessionID == s.primarySessionID {
			return s.primaryVisible
		}
		if s.secondary != nil {
			if visible, ok := s.secondary.Load(sessionID); ok {
				return visible
			}
		}
	}
	return s.appVisibleLocked()
}

// HasAnyVisibleSession includes secondary launchers for process-wide cleanup.
func (s *windowState) HasAnyVisibleSession() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.appVisibleLocked() {
		return true
	}
	visible := false
	if s.secondary != nil {
		s.secondary.Range(func(_ string, shown bool) bool {
			visible = shown
			return !shown
		})
	}
	return visible
}
