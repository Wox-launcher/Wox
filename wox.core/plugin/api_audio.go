package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"wox/network"
	"wox/util"
	"wox/util/audio"

	"github.com/google/uuid"
)

const (
	maxPluginEffectBytes     = 10 << 20 // 10 MiB
	maxPluginAmbientSessions = 16
)

// AudioKind selects concurrent short effects, exclusive media playback, or concurrent ambient audio.
type AudioKind string

const (
	AudioKindEffect  AudioKind = "effect"
	AudioKindMedia   AudioKind = "media"
	AudioKindAmbient AudioKind = "ambient"
)

// AudioControlAction names a playback control command issued by the owning plugin.
type AudioControlAction string

const (
	AudioControlPause          AudioControlAction = "pause"
	AudioControlResume         AudioControlAction = "resume"
	AudioControlToggle         AudioControlAction = "toggle"
	AudioControlStop           AudioControlAction = "stop"
	AudioControlSetVolume      AudioControlAction = "set_volume"
	AudioControlUpdateMetadata AudioControlAction = "update_metadata"
)

// AudioEventType identifies asynchronous events delivered to PlayAudioOption.OnEvent.
type AudioEventType string

const (
	AudioEventConnecting AudioEventType = "connecting"
	AudioEventPlaying    AudioEventType = "playing"
	AudioEventPaused     AudioEventType = "paused"
	AudioEventStopped    AudioEventType = "stopped"
	AudioEventEnded      AudioEventType = "ended"
	AudioEventError      AudioEventType = "error"
	AudioEventSpectrum   AudioEventType = "spectrum"
	AudioEventControl    AudioEventType = "control"
)

// AudioControlCommand represents external transport commands forwarded from Wox UI / mediaplayer.
type AudioControlCommand string

const (
	AudioControlCommandNext     AudioControlCommand = "next"
	AudioControlCommandPrevious AudioControlCommand = "previous"
)

// AudioMetadata describes the currently playing media for Wox UI and the mediaplayer plugin.
type AudioMetadata struct {
	Title       string `json:"Title,omitempty"`
	Artist      string `json:"Artist,omitempty"`
	Album       string `json:"Album,omitempty"`
	ArtworkURL  string `json:"ArtworkURL,omitempty"`
	ArtworkPath string `json:"ArtworkPath,omitempty"`
	CanNext     bool   `json:"CanNext,omitempty"`
	CanPrevious bool   `json:"CanPrevious,omitempty"`
}

// PlayAudioOption configures effect or streaming/local media playback.
type PlayAudioOption struct {
	Kind          AudioKind                         `json:"Kind,omitempty"`
	Path          string                            `json:"Path,omitempty"`
	DataPath      string                            `json:"DataPath,omitempty"`
	URL           string                            `json:"URL,omitempty"`
	Volume        *int                              `json:"Volume,omitempty"`
	Loop          bool                              `json:"Loop,omitempty"`
	SpectrumBands int                               `json:"SpectrumBands,omitempty"`
	Metadata      *AudioMetadata                    `json:"Metadata,omitempty"`
	OnEvent       func(context.Context, AudioEvent) `json:"-"`
}

// PlayAudioResult reports whether audio playback started and its session identifier.
type PlayAudioResult struct {
	Success   bool   `json:"Success"`
	SessionID string `json:"SessionID,omitempty"`
	ErrMsg    string `json:"ErrMsg,omitempty"`
}

// ControlAudioOption controls an active audio session owned by this plugin.
type ControlAudioOption struct {
	SessionID string             `json:"SessionID"`
	Action    AudioControlAction `json:"Action"`
	Volume    *int               `json:"Volume,omitempty"`
	Metadata  *AudioMetadata     `json:"Metadata,omitempty"`
}

// ControlAudioResult reports whether the control action succeeded.
type ControlAudioResult struct {
	Success bool   `json:"Success"`
	ErrMsg  string `json:"ErrMsg,omitempty"`
}

// GetAudioStateOption queries the current state of an audio session (or the active media session).
type GetAudioStateOption struct {
	SessionID string `json:"SessionID,omitempty"`
}

// AudioSessionState snapshots a media session's playback state and metadata.
type AudioSessionState struct {
	SessionID       string        `json:"SessionID"`
	PluginID        string        `json:"PluginID"`
	State           audio.State   `json:"State"`
	Volume          int           `json:"Volume"`
	PositionSeconds float64       `json:"PositionSeconds"`
	DurationSeconds float64       `json:"DurationSeconds"`
	Metadata        AudioMetadata `json:"Metadata"`
}

// GetAudioStateResult returns the queried audio session state.
type GetAudioStateResult struct {
	Success bool              `json:"Success"`
	Active  bool              `json:"Active"`
	State   AudioSessionState `json:"State,omitempty"`
	ErrMsg  string            `json:"ErrMsg,omitempty"`
}

// AudioEvent carries playback state, spectrum frames, or external media control commands.
type AudioEvent struct {
	SessionID string              `json:"SessionID"`
	Type      AudioEventType      `json:"Type"`
	Error     string              `json:"Error,omitempty"`
	Spectrum  []float64           `json:"Spectrum,omitempty"`
	Control   AudioControlCommand `json:"Control,omitempty"`
}

// ActiveMediaAudio exposes the active Wox-managed media session to the mediaplayer system plugin.
type ActiveMediaAudio struct {
	Artwork         []byte
	SessionID       string
	PluginID        string
	PluginName      string
	State           audio.State
	Volume          int
	PositionSeconds float64
	DurationSeconds float64
	Metadata        AudioMetadata
}

var allowedAudioExtensions = map[string]bool{
	".wav":  true,
	".mp3":  true,
	".aiff": true,
	".m4a":  true,
	".ogg":  true,
	".flac": true,
	".aac":  true,
	".opus": true,
}

func resolvePluginAudioPath(pluginDirectory, rawPath string, checkSize bool) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	trimmed = strings.TrimPrefix(trimmed, "relative:")
	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return "", fmt.Errorf("audio path is required")
	}
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return "", fmt.Errorf("audio path must be relative to the plugin directory")
	}
	if strings.TrimSpace(pluginDirectory) == "" {
		return "", fmt.Errorf("plugin directory is unavailable")
	}

	ext := strings.ToLower(filepath.Ext(trimmed))
	if !allowedAudioExtensions[ext] {
		return "", fmt.Errorf("unsupported audio file extension %q", ext)
	}

	absDir, err := filepath.Abs(pluginDirectory)
	if err != nil {
		return "", err
	}
	realDir, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		return "", err
	}

	candidate := filepath.Clean(filepath.Join(absDir, trimmed))
	rel, err := filepath.Rel(absDir, candidate)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("audio path escapes plugin directory")
	}

	realTarget, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", err
	}
	realRel, err := filepath.Rel(realDir, realTarget)
	if err != nil || realRel == "." || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("audio path symlink escapes plugin directory")
	}

	info, err := os.Stat(realTarget)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("audio path is not a regular file")
	}
	if checkSize && info.Size() > maxPluginEffectBytes {
		return "", fmt.Errorf("audio file exceeds %d bytes", maxPluginEffectBytes)
	}
	return realTarget, nil
}

type managedAudioSession struct {
	id         string
	kind       AudioKind
	pluginID   string
	pluginName string
	instance   *Instance
	onEvent    func(context.Context, AudioEvent)

	mu            sync.Mutex
	state         audio.State
	volume        int
	artwork       []byte
	metadata      AudioMetadata
	handle        audio.MediaHandle
	closeStream   func()
	releaseActive func()
	closed        bool
}

func (s *managedAudioSession) setActiveKeepAlive(active bool) {
	if active {
		if s.releaseActive == nil && s.instance != nil {
			s.releaseActive = s.instance.TrackProcessActivityWithReason(ProcessPinPlayingAudio)
		}
		return
	}
	if s.releaseActive != nil {
		rel := s.releaseActive
		s.releaseActive = nil
		rel()
	}
}

func isAudioWidgetStateEvent(evType AudioEventType) bool {
	switch evType {
	case AudioEventPlaying, AudioEventPaused, AudioEventStopped, AudioEventEnded, AudioEventError:
		return true
	default:
		return false
	}
}

func (s *managedAudioSession) emit(ctx context.Context, ev AudioEvent) {
	refreshWidgets := isAudioWidgetStateEvent(ev.Type) && s.pluginID != ""
	if s.onEvent == nil && !refreshWidgets {
		return
	}
	ev.SessionID = s.id
	util.Go(ctx, "plugin audio event", func() {
		if s.onEvent != nil {
			s.onEvent(ctx, ev)
		}
		if refreshWidgets {
			if m := getLoadedPluginManager(); m != nil && m.Widgets != nil {
				m.Widgets.RefreshPluginVisible(s.pluginID)
			}
		}
	})
}

type coreAudioManager struct {
	sessions *util.HashMap[string, *managedAudioSession]

	mediaMu     sync.Mutex
	activeMedia *managedAudioSession
}

var audioManager = &coreAudioManager{
	sessions: util.NewHashMap[string, *managedAudioSession](),
}

func clampVolume(v *int) int {
	if v == nil {
		return 100
	}
	if *v < 0 {
		return 0
	}
	if *v > 100 {
		return 100
	}
	return *v
}

func (a *APIImpl) resolveAudioSource(ctx context.Context, option PlayAudioOption, isEffect bool) (string, error) {
	hasPath := strings.TrimSpace(option.Path) != ""
	hasData := strings.TrimSpace(option.DataPath) != ""
	hasURL := strings.TrimSpace(option.URL) != ""

	count := 0
	if hasPath {
		count++
	}
	if hasData {
		count++
	}
	if hasURL {
		count++
	}
	if count != 1 {
		return "", fmt.Errorf("exactly one of Path, DataPath, or URL is required")
	}

	if hasPath {
		return resolvePluginAudioPath(a.pluginInstance.PluginDirectory, option.Path, isEffect)
	}
	if hasData {
		_, fullPath, _, err := a.resolvePluginDataFile(option.DataPath)
		if err != nil {
			return "", err
		}
		ext := strings.ToLower(filepath.Ext(fullPath))
		if !allowedAudioExtensions[ext] {
			return "", fmt.Errorf("unsupported audio file extension %q", ext)
		}
		info, err := os.Stat(fullPath)
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("audio path is not a regular file")
		}
		return fullPath, nil
	}
	if isEffect {
		return "", fmt.Errorf("URL sources require Kind \"media\"")
	}
	return strings.TrimSpace(option.URL), nil
}

// PlayAudio plays a short sound effect or starts a managed media/stream audio session.
func (a *APIImpl) PlayAudio(ctx context.Context, option PlayAudioOption) PlayAudioResult {
	if a.pluginInstance == nil {
		return PlayAudioResult{ErrMsg: "plugin instance is not initialized"}
	}
	if !a.pluginInstance.HasCapability(PluginCapabilityAudio) {
		return PlayAudioResult{ErrMsg: "permission denied: audio capability not declared"}
	}

	kind := option.Kind
	if kind == "" {
		if strings.TrimSpace(option.URL) != "" {
			kind = AudioKindMedia
		} else {
			kind = AudioKindEffect
		}
	}
	if kind != AudioKindEffect && kind != AudioKindMedia && kind != AudioKindAmbient {
		return PlayAudioResult{ErrMsg: fmt.Sprintf("unsupported audio kind %q", kind)}
	}

	if kind == AudioKindAmbient {
		activeAmbientCount := 0
		audioManager.sessions.Range(func(_ string, existing *managedAudioSession) bool {
			if existing.pluginID == a.pluginInstance.Metadata.Id && existing.kind == AudioKindAmbient {
				activeAmbientCount++
			}
			return true
		})
		if activeAmbientCount >= maxPluginAmbientSessions {
			return PlayAudioResult{ErrMsg: fmt.Sprintf("ambient audio limit reached (max %d concurrent sessions)", maxPluginAmbientSessions)}
		}
	}

	source, err := a.resolveAudioSource(ctx, option, kind == AudioKindEffect)
	if err != nil {
		return PlayAudioResult{ErrMsg: err.Error()}
	}

	volInt := clampVolume(option.Volume)
	volFloat := float64(volInt) / 100.0

	if kind == AudioKindEffect {
		if err := audio.DefaultBackend().PlayEffect(ctx, source, volFloat); err != nil {
			return PlayAudioResult{ErrMsg: err.Error()}
		}
		return PlayAudioResult{Success: true}
	}

	var meta AudioMetadata
	var artwork []byte
	if kind == AudioKindMedia && option.Metadata != nil {
		meta = *option.Metadata
		artwork, err = a.loadAudioArtwork(ctx, meta)
		if err != nil {
			if strings.TrimSpace(meta.ArtworkPath) != "" {
				return PlayAudioResult{ErrMsg: err.Error()}
			}
			// Remote favicon/artwork URLs may point to unapproved third-party hosts; degrade to no artwork instead of blocking playback.
			util.GetLogger().Warn(ctx, fmt.Sprintf("plugin audio artwork url degraded: %v", err))
			artwork = nil
		}
	}
	var closeStream func()
	if strings.TrimSpace(option.URL) != "" {
		source, closeStream, err = audio.OpenStream(ctx, source, util.GetHTTPClient(ctx).Transport, func(raw string) error {
			if network.IsOffline() {
				return network.ErrOffline
			}
			return a.pluginInstance.CanAccessNetworkURL(raw)
		})
		if err != nil {
			return PlayAudioResult{ErrMsg: err.Error()}
		}
	}
	sessionID := uuid.NewString()
	sess := &managedAudioSession{
		id:          sessionID,
		kind:        kind,
		pluginID:    a.pluginInstance.Metadata.Id,
		pluginName:  a.pluginInstance.GetName(ctx),
		instance:    a.pluginInstance,
		onEvent:     option.OnEvent,
		state:       audio.StateConnecting,
		volume:      volInt,
		metadata:    meta,
		artwork:     artwork,
		closeStream: closeStream,
	}
	sess.mu.Lock()
	sess.setActiveKeepAlive(true)
	sess.mu.Unlock()

	audioManager.sessions.Store(sessionID, sess)
	if kind == AudioKindMedia {
		audioManager.mediaMu.Lock()
		previous := audioManager.activeMedia
		audioManager.activeMedia = sess
		audioManager.mediaMu.Unlock()
		if previous != nil {
			audioManager.stopSession(ctx, previous)
		}
	}

	crossfadeSec := 0.0
	if kind == AudioKindAmbient && option.Loop && strings.TrimSpace(option.URL) == "" {
		crossfadeSec = 1.5
	}
	eventCtx := context.WithoutCancel(ctx)
	handle, startErr := audio.DefaultBackend().StartMedia(eventCtx, audio.MediaStartOptions{
		Source:           source,
		Volume:           volFloat,
		Loop:             option.Loop,
		CrossfadeSeconds: crossfadeSec,
		SpectrumBands:    option.SpectrumBands,
	}, audio.BackendCallbacks{
		OnState: func(st audio.State, errMsg string) {
			audioManager.handleBackendState(eventCtx, sess, st, errMsg)
		},
		OnSpectrum: func(levels []float64) {
			sess.mu.Lock()
			closed := sess.closed
			sess.mu.Unlock()
			if closed {
				return
			}
			sess.emit(eventCtx, AudioEvent{
				Type:     AudioEventSpectrum,
				Spectrum: levels,
			})
		},
	})
	if startErr != nil {
		audioManager.finalizeSession(sess)
		return PlayAudioResult{ErrMsg: startErr.Error()}
	}

	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		_ = handle.Stop()
		return PlayAudioResult{ErrMsg: "audio session was stopped during startup"}
	}
	sess.handle = handle
	sess.mu.Unlock()

	sess.emit(eventCtx, AudioEvent{Type: AudioEventConnecting})
	return PlayAudioResult{Success: true, SessionID: sessionID}
}

// ControlAudio pauses, resumes, toggles, stops, adjusts volume, or updates metadata for an active session.
func (a *APIImpl) ControlAudio(ctx context.Context, option ControlAudioOption) ControlAudioResult {
	if a.pluginInstance == nil {
		return ControlAudioResult{ErrMsg: "plugin instance is not initialized"}
	}
	if !a.pluginInstance.HasCapability(PluginCapabilityAudio) {
		return ControlAudioResult{ErrMsg: "permission denied: audio capability not declared"}
	}
	sess, ok := audioManager.sessions.Load(option.SessionID)
	if !ok || sess.pluginID != a.pluginInstance.Metadata.Id {
		return ControlAudioResult{ErrMsg: "audio session not found"}
	}
	if option.Action == AudioControlUpdateMetadata && option.Metadata != nil {
		meta := *option.Metadata
		artwork, err := a.loadAudioArtwork(ctx, meta)
		if err != nil {
			return ControlAudioResult{ErrMsg: err.Error()}
		}
		sess.mu.Lock()
		defer sess.mu.Unlock()
		if sess.closed {
			return ControlAudioResult{ErrMsg: "audio session is closed"}
		}
		sess.metadata, sess.artwork = meta, artwork
		return ControlAudioResult{Success: true}
	}
	if err := audioManager.controlSession(ctx, sess, option); err != nil {
		return ControlAudioResult{ErrMsg: err.Error()}
	}
	return ControlAudioResult{Success: true}
}

// GetAudioState returns the current state of an audio session owned by this plugin.
func (a *APIImpl) GetAudioState(_ context.Context, option GetAudioStateOption) GetAudioStateResult {
	if a.pluginInstance == nil {
		return GetAudioStateResult{ErrMsg: "plugin instance is not initialized"}
	}
	if !a.pluginInstance.HasCapability(PluginCapabilityAudio) {
		return GetAudioStateResult{ErrMsg: "permission denied: audio capability not declared"}
	}
	var sess *managedAudioSession
	if strings.TrimSpace(option.SessionID) != "" {
		loaded, ok := audioManager.sessions.Load(option.SessionID)
		if !ok || loaded.pluginID != a.pluginInstance.Metadata.Id {
			return GetAudioStateResult{Success: true, Active: false}
		}
		sess = loaded
	} else {
		audioManager.mediaMu.Lock()
		active := audioManager.activeMedia
		audioManager.mediaMu.Unlock()
		if active == nil || active.pluginID != a.pluginInstance.Metadata.Id {
			return GetAudioStateResult{Success: true, Active: false}
		}
		sess = active
	}
	state, _ := sess.snapshot()
	return GetAudioStateResult{
		Success: true,
		Active:  true,
		State:   state,
	}
}

func (s *managedAudioSession) snapshot() (AudioSessionState, []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var pos, dur float64
	if s.handle != nil {
		pos = s.handle.PositionSeconds()
		dur = s.handle.DurationSeconds()
	}
	return AudioSessionState{
		SessionID:       s.id,
		PluginID:        s.pluginID,
		State:           s.state,
		Volume:          s.volume,
		PositionSeconds: pos,
		DurationSeconds: dur,
		Metadata:        s.metadata,
	}, s.artwork
}

func (m *coreAudioManager) handleBackendState(ctx context.Context, sess *managedAudioSession, st audio.State, errMsg string) {
	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		return
	}
	sess.state = st
	switch st {
	case audio.StateConnecting, audio.StatePlaying:
		sess.setActiveKeepAlive(true)
	case audio.StatePaused:
		sess.setActiveKeepAlive(false)
	case audio.StateEnded, audio.StateError, audio.StateStopped:
		sess.mu.Unlock()
		if st == audio.StateError {
			util.GetLogger().Warn(ctx, fmt.Sprintf("plugin audio session error: plugin=%s session=%s err=%s", sess.pluginID, sess.id, errMsg))
		} else if st == audio.StateEnded {
			util.GetLogger().Info(ctx, fmt.Sprintf("plugin audio session ended: plugin=%s session=%s", sess.pluginID, sess.id))
		}
		m.finalizeSession(sess)
		evType := AudioEventType(st)
		sess.emit(ctx, AudioEvent{Type: evType, Error: errMsg})
		return
	}
	sess.mu.Unlock()

	sess.emit(ctx, AudioEvent{Type: AudioEventType(st), Error: errMsg})
}

func (m *coreAudioManager) controlSession(ctx context.Context, sess *managedAudioSession, option ControlAudioOption) error {
	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		return fmt.Errorf("audio session is closed")
	}
	handle := sess.handle
	curState := sess.state
	switch option.Action {
	case AudioControlStop:
		sess.mu.Unlock()
		m.stopSession(ctx, sess)
		return nil
	case AudioControlPause:
		sess.state = audio.StatePaused
		sess.setActiveKeepAlive(false)
		sess.mu.Unlock()
		if handle != nil {
			if err := handle.Pause(); err != nil {
				return err
			}
		}
		sess.emit(ctx, AudioEvent{Type: AudioEventPaused})
		return nil
	case AudioControlResume:
		sess.state = audio.StatePlaying
		sess.setActiveKeepAlive(true)
		sess.mu.Unlock()
		if handle != nil {
			if err := handle.Resume(); err != nil {
				return err
			}
		}
		sess.emit(ctx, AudioEvent{Type: AudioEventPlaying})
		return nil
	case AudioControlToggle:
		targetPause := curState == audio.StatePlaying || curState == audio.StateConnecting
		if targetPause {
			sess.state = audio.StatePaused
			sess.setActiveKeepAlive(false)
		} else {
			sess.state = audio.StatePlaying
			sess.setActiveKeepAlive(true)
		}
		sess.mu.Unlock()
		if handle != nil {
			if targetPause {
				if err := handle.Pause(); err != nil {
					return err
				}
			} else {
				if err := handle.Resume(); err != nil {
					return err
				}
			}
		}
		if targetPause {
			sess.emit(ctx, AudioEvent{Type: AudioEventPaused})
		} else {
			sess.emit(ctx, AudioEvent{Type: AudioEventPlaying})
		}
		return nil
	case AudioControlSetVolume:
		vol := clampVolume(option.Volume)
		sess.volume = vol
		sess.mu.Unlock()
		if handle != nil {
			return handle.SetVolume(float64(vol) / 100.0)
		}
		return nil
	case AudioControlUpdateMetadata:
		sess.mu.Unlock()
		return nil
	default:
		sess.mu.Unlock()
		return fmt.Errorf("unsupported audio control action %q", option.Action)
	}
}

func (m *coreAudioManager) finalizeSession(sess *managedAudioSession) {
	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		return
	}
	sess.closed = true
	handle := sess.handle
	sess.handle = nil
	sess.setActiveKeepAlive(false)
	sess.mu.Unlock()

	if sess.closeStream != nil {
		sess.closeStream()
	}
	m.sessions.Delete(sess.id)
	m.mediaMu.Lock()
	if m.activeMedia == sess {
		m.activeMedia = nil
	}
	m.mediaMu.Unlock()

	if handle != nil {
		_ = handle.Stop()
	}
}

func (m *coreAudioManager) stopSession(ctx context.Context, sess *managedAudioSession) {
	sess.mu.Lock()
	wasClosed := sess.closed
	if !wasClosed {
		sess.state = audio.StateStopped
	}
	sess.mu.Unlock()
	m.finalizeSession(sess)
	if !wasClosed {
		sess.emit(ctx, AudioEvent{Type: AudioEventStopped})
	}
}

func stopPluginAudio(pluginID string) {
	if pluginID == "" {
		return
	}
	var toStop []*managedAudioSession
	audioManager.sessions.Range(func(_ string, sess *managedAudioSession) bool {
		if sess.pluginID == pluginID {
			toStop = append(toStop, sess)
		}
		return true
	})
	ctx := util.NewTraceContext()
	for _, sess := range toStop {
		audioManager.stopSession(ctx, sess)
	}
}

// stopPluginNetworkAudio terminates only URL-backed audio streams owned by pluginID,
// leaving local file and ambient audio sessions running during offline mode.
func stopPluginNetworkAudio(pluginID string) {
	if pluginID == "" {
		return
	}
	var toStop []*managedAudioSession
	audioManager.sessions.Range(func(_ string, sess *managedAudioSession) bool {
		if sess.pluginID != pluginID {
			return true
		}
		sess.mu.Lock()
		isStream := sess.closeStream != nil
		sess.mu.Unlock()
		if isStream {
			toStop = append(toStop, sess)
		}
		return true
	})
	ctx := util.NewTraceContext()
	for _, sess := range toStop {
		audioManager.stopSession(ctx, sess)
	}
}

// GetActiveMediaAudio returns a snapshot of the currently active Wox-managed media session, if any.
func GetActiveMediaAudio(_ context.Context) *ActiveMediaAudio {
	audioManager.mediaMu.Lock()
	sess := audioManager.activeMedia
	audioManager.mediaMu.Unlock()
	if sess == nil {
		return nil
	}
	snap, artwork := sess.snapshot()
	if snap.State == audio.StateStopped || snap.State == audio.StateEnded || snap.State == audio.StateError {
		return nil
	}
	return &ActiveMediaAudio{
		SessionID:       snap.SessionID,
		PluginID:        snap.PluginID,
		PluginName:      sess.pluginName,
		State:           snap.State,
		Volume:          snap.Volume,
		PositionSeconds: snap.PositionSeconds,
		DurationSeconds: snap.DurationSeconds,
		Metadata:        snap.Metadata,
		Artwork:         artwork,
	}
}

// ControlActiveMediaAudio routes mediaplayer commands ("play", "pause", "toggle", "next", "previous")
// to the currently active Wox-managed media session.
func ControlActiveMediaAudio(ctx context.Context, command string) (bool, error) {
	audioManager.mediaMu.Lock()
	sess := audioManager.activeMedia
	audioManager.mediaMu.Unlock()
	if sess == nil {
		return false, nil
	}
	switch strings.ToLower(strings.TrimSpace(command)) {
	case "play", "resume":
		return true, audioManager.controlSession(ctx, sess, ControlAudioOption{SessionID: sess.id, Action: AudioControlResume})
	case "pause":
		return true, audioManager.controlSession(ctx, sess, ControlAudioOption{SessionID: sess.id, Action: AudioControlPause})
	case "toggle":
		return true, audioManager.controlSession(ctx, sess, ControlAudioOption{SessionID: sess.id, Action: AudioControlToggle})
	case "next":
		sess.emit(ctx, AudioEvent{Type: AudioEventControl, Control: AudioControlCommandNext})
		return true, nil
	case "previous":
		sess.emit(ctx, AudioEvent{Type: AudioEventControl, Control: AudioControlCommandPrevious})
		return true, nil
	default:
		return false, nil
	}
}
