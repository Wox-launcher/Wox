//go:build linux

package window

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"wox/util"
)

const (
	hyprlandLayerNoAnimRule    = "wox-no-layer-anim"
	hyprlandWindowNoBorderRule = "wox-no-border"
	hyprlandWindowNoBarRule    = "wox-no-hyprbars"
)

// linuxHyprlandWindowPolicy uses layer-shell for utility placement and focus.
func linuxHyprlandWindowPolicy() linuxWindowPolicy {
	return linuxWindowPolicy{name: "hyprland", layerShell: true}
}

func isLinuxHyprlandWindowSession(desktop string) bool {
	return strings.Contains(desktop, "hyprland")
}

var hyprlandLayerRule struct {
	mu       sync.Mutex
	ready    bool
	watching bool
	logOnce  sync.Once
}

// ensureHyprlandLayerNoAnim stops Hyprland's layer geometry animation and host
// window chrome for Wox. Omarchy enables the layers animation, so each launcher
// height change eases for several hundred milliseconds. Its hyprbars plugin and
// compositor border also frame the undecorated toplevel Wox uses when GTK layer
// shell is unavailable. Theme switches run hyprctl reload, which drops these
// runtime rules, so the event socket installs them again.
func ensureHyprlandLayerNoAnim() {
	if !util.IsHyprlandSession() {
		return
	}
	startHyprlandLayerRuleWatch()
	if err := ensureHyprlandLayerNoAnimWith(hyprctlEval); err != nil {
		hyprlandLayerRule.logOnce.Do(func() {
			util.GetLogger().Warn(util.NewTraceContext(), fmt.Sprintf("failed to install Hyprland runtime rules: %s", err.Error()))
		})
	}
}

func ensureHyprlandLayerNoAnimWith(eval func(script string) error) error {
	hyprlandLayerRule.mu.Lock()
	defer hyprlandLayerRule.mu.Unlock()
	if hyprlandLayerRule.ready {
		return nil
	}
	if err := eval(hyprlandLayerNoAnimScript(util.LinuxDesktopAppID)); err != nil {
		return err
	}
	hyprlandLayerRule.ready = true
	return nil
}

// restoreHyprlandLayerNoAnim installs the rule again after Hyprland drops it.
func restoreHyprlandLayerNoAnim(eval func(script string) error) error {
	hyprlandLayerRule.mu.Lock()
	hyprlandLayerRule.ready = false
	hyprlandLayerRule.mu.Unlock()
	return ensureHyprlandLayerNoAnimWith(eval)
}

// startHyprlandLayerRuleWatch follows Hyprland's event socket for config reloads.
func startHyprlandLayerRuleWatch() {
	hyprlandLayerRule.mu.Lock()
	if hyprlandLayerRule.watching {
		hyprlandLayerRule.mu.Unlock()
		return
	}
	hyprlandLayerRule.watching = true
	hyprlandLayerRule.mu.Unlock()

	util.Go(util.NewTraceContext(), "watch hyprland layer animation", watchHyprlandConfigReloads)
}

// watchHyprlandConfigReloads reinstalls the layer rule after each Hyprland reload.
// Omarchy's theme switch runs `hyprctl reload`, and that reload removes rules
// created with hyprctl eval.
func watchHyprlandConfigReloads() {
	ctx := util.NewTraceContext()
	var logged bool
	for {
		err := readHyprlandConfigReloads(func(reason string) {
			if restoreErr := restoreHyprlandLayerNoAnim(hyprctlEval); restoreErr != nil {
				util.GetLogger().Warn(ctx, fmt.Sprintf("failed to restore Hyprland runtime rules: %s", restoreErr.Error()))
				return
			}
			if reason == "config reload" {
				util.GetLogger().Info(ctx, "restored Hyprland runtime rules after config reload")
			}
		})
		if err != nil && !logged {
			util.GetLogger().Warn(ctx, fmt.Sprintf("Hyprland event socket: %s", err.Error()))
			logged = true
		}
		if err == nil {
			logged = false
		}
		time.Sleep(time.Second)
	}
}

// readHyprlandConfigReloads keeps one event-socket connection. The rule is
// installed when the socket connects, because a reload may have dropped it
// while the socket was down, and again on each configreloaded event.
func readHyprlandConfigReloads(restore func(reason string)) error {
	socketPath, err := hyprlandEventSocketPath()
	if err != nil {
		return err
	}
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	restore("socket connected")

	reader := bufio.NewReader(conn)
	for {
		line, readErr := reader.ReadString('\n')
		if hyprlandConfigReloaded(line) {
			restore("config reload")
		}
		if readErr != nil {
			return readErr
		}
	}
}

// hyprlandEventSocketPath is Hyprland's runtime event socket for this session.
func hyprlandEventSocketPath() (string, error) {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	signature := os.Getenv("HYPRLAND_INSTANCE_SIGNATURE")
	if runtimeDir == "" || signature == "" {
		return "", fmt.Errorf("Hyprland event socket is not available")
	}
	return filepath.Join(runtimeDir, "hypr", signature, ".socket2.sock"), nil
}

// hyprlandConfigReloaded reports Hyprland's configreloaded event.
func hyprlandConfigReloaded(line string) bool {
	name, _, found := strings.Cut(strings.TrimSpace(line), ">>")
	return found && name == "configreloaded"
}

// hyprlandLayerNoAnimScript installs the layer animation rule and the window
// rules that keep host chrome off Wox. Lua globals prevent duplicate effects;
// a Hyprland reload drops the globals and rules together. Plugin rule fields
// are only used while that plugin is loaded, because Hyprland validates them
// when the rule is created.
func hyprlandLayerNoAnimScript(namespace string) string {
	return fmt.Sprintf(`local class = [[%s]]
if wox_layer_no_anim == nil then
  wox_layer_no_anim = hl.layer_rule({ name = %q, match = { namespace = [[%s]] }, no_anim = true })
end
if wox_no_border == nil then
  wox_no_border = hl.window_rule({ name = %q, match = { class = class }, border_size = 0, no_shadow = true })
end
if wox_no_hyprbars == nil and hl.plugin ~= nil and hl.plugin.hyprbars ~= nil then
  wox_no_hyprbars = hl.window_rule({ name = %q, match = { class = class }, ["hyprbars:no_bar"] = true })
end
return "ready"`, hyprlandClassPattern(util.LinuxDesktopAppID, util.LinuxDesktopWMClass), hyprlandLayerNoAnimRule, hyprlandNamespacePattern(namespace), hyprlandWindowNoBorderRule, hyprlandWindowNoBarRule)
}

// hyprlandNamespacePattern anchors a layer namespace for Hyprland's RE2 match.
func hyprlandNamespacePattern(namespace string) string {
	return "^" + hyprlandEscapePattern(namespace) + "$"
}

// hyprlandClassPattern anchors an alternation of Wayland app id and X11 WM class.
func hyprlandClassPattern(classes ...string) string {
	escaped := make([]string, 0, len(classes))
	for _, class := range classes {
		escaped = append(escaped, hyprlandEscapePattern(class))
	}
	return "^(" + strings.Join(escaped, "|") + ")$"
}

func hyprlandEscapePattern(value string) string {
	var pattern strings.Builder
	for _, r := range value {
		if strings.ContainsRune(`\.+*?()|[]{}^$`, r) {
			pattern.WriteByte('\\')
		}
		pattern.WriteRune(r)
	}
	return pattern.String()
}

func hyprctlEval(script string) error {
	output, err := exec.Command("hyprctl", "eval", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, bytes.TrimSpace(output))
	}
	return nil
}
