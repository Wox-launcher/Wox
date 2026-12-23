package plugin

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"wox/setting/definition"
)

// PluginCapability names a sensitive Core capability that sandboxed plugins must declare.
type PluginCapability string

const (
	PluginCapabilityClipboardWrite  PluginCapability = "clipboard_write"
	PluginCapabilityScreenshot      PluginCapability = "screenshot"
	PluginCapabilityAI              PluginCapability = "ai"
	PluginCapabilityQueryEnv        PluginCapability = "query_env"
	PluginCapabilityOSPermission    PluginCapability = "os_permission"
	PluginCapabilityWindow          PluginCapability = "window"
	PluginCapabilityPluginTools     PluginCapability = "plugin_tools"
	PluginCapabilityOpenURL         PluginCapability = "open_url"
	PluginCapabilityAlarm           PluginCapability = "alarm"
	PluginCapabilityAudio           PluginCapability = "audio"
	PluginCapabilityFilesystemRead  PluginCapability = "filesystem_read"
	PluginCapabilityFilesystemWrite PluginCapability = "filesystem_write"
	PluginCapabilityOpenFolder      PluginCapability = "open_folder"
)

// MetadataPermissions is the hard permission declaration in plugin.json.
// Unknown capability names are kept so manifests written for newer Wox versions still load;
// they simply grant nothing on this version.
type MetadataPermissions struct {
	// Network lists allowed hosts: "api.example.com", "*.example.com" or either with ":port".
	Network []string `json:",omitempty"`
	// AllowCustomNetwork lets the plugin request user approval for additional hosts at runtime.
	AllowCustomNetwork bool `json:",omitempty"`
	// AllowCustomFilesystem lets the plugin request user approval for additional host files or directories at runtime.
	AllowCustomFilesystem bool `json:",omitempty"`
	// URLSchemes lists allowed custom URL schemes for OpenURL (e.g. "obsidian", "notion").
	URLSchemes []string `json:",omitempty"`
	// WriteExtensions lists normalized file extensions (e.g. ".md", ".canvas") that a plugin with filesystem_write may write or move.
	WriteExtensions []string           `json:",omitempty"`
	Capabilities    []PluginCapability `json:",omitempty"`
}

var blockedCustomURLSchemes = map[string]struct{}{
	"file":         {},
	"file-ms":      {},
	"javascript":   {},
	"jscript":      {},
	"livescript":   {},
	"vbscript":     {},
	"data":         {},
	"blob":         {},
	"about":        {},
	"view-source":  {},
	"cmd":          {},
	"shell":        {},
	"powershell":   {},
	"ms-msdt":      {},
	"ms-officecmd": {},
	"search-ms":    {},
	"search":       {},
	"ms-cxh":       {},
	"smb":          {},
	"afp":          {},
	"nfs":          {},
}

// blockedWriteExtensions are executable, script, shortcut, autostart, and macro-enabled extensions
// that Core unconditionally forbids sandboxed plugins from writing or renaming to, even if listed in plugin.json.
var blockedWriteExtensions = map[string]struct{}{
	// Executables & native binaries
	".exe": {}, ".dll": {}, ".so": {}, ".dylib": {}, ".bin": {}, ".app": {}, ".msi": {}, ".msp": {},
	".pkg": {}, ".dmg": {}, ".deb": {}, ".rpm": {}, ".appimage": {}, ".apk": {}, ".ipa": {},
	".sys": {}, ".drv": {}, ".ocx": {}, ".cpl": {}, ".gadget": {}, ".wasm": {}, ".jar": {}, ".war": {},
	".ear": {}, ".dex": {}, ".elf": {}, ".o": {}, ".a": {},
	// Scripts & runtimes
	".sh": {}, ".bash": {}, ".zsh": {}, ".fish": {}, ".csh": {}, ".ksh": {}, ".command": {}, ".tool": {},
	".bat": {}, ".cmd": {}, ".ps1": {}, ".psm1": {}, ".psd1": {}, ".vbs": {}, ".vbe": {},
	".js": {}, ".jse": {}, ".mjs": {}, ".cjs": {}, ".wsf": {}, ".wsh": {}, ".hta": {}, ".scr": {},
	".pif": {}, ".com": {}, ".applescript": {}, ".scpt": {}, ".scptd": {}, ".workflow": {}, ".action": {},
	".py": {}, ".pyw": {}, ".rb": {}, ".pl": {}, ".pm": {}, ".php": {}, ".lua": {}, ".tcl": {}, ".awk": {},
	// Shortcuts, autostart & OS config triggers
	".lnk": {}, ".url": {}, ".webloc": {}, ".desktop": {}, ".plist": {}, ".reg": {}, ".inf": {}, ".msc": {},
	".service": {}, ".timer": {}, ".socket": {}, ".mount": {}, ".mobileconfig": {}, ".terminal": {},
	".inetloc": {}, ".fileloc": {}, ".scf": {}, ".settingcontent-ms": {}, ".library-ms": {},
	".searchconnector-ms": {}, ".appref-ms": {},
	// Macro-enabled Office files
	".docm": {}, ".xlsm": {}, ".pptm": {}, ".dotm": {}, ".xltm": {}, ".potm": {}, ".xlam": {}, ".ppam": {},
}

func normalizeWriteExtension(raw string) (string, error) {
	ext := strings.ToLower(strings.TrimSpace(raw))
	if len(ext) < 2 || len(ext) > 16 {
		return "", fmt.Errorf("extension must be 2 to 16 characters")
	}
	if ext[0] != '.' {
		return "", fmt.Errorf("extension must start with '.'")
	}
	for i := 1; i < len(ext); i++ {
		c := ext[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		isSpecial := c == '_' || c == '-'
		if !isLower && !isDigit && !isSpecial {
			return "", fmt.Errorf("extension contains invalid character %q", c)
		}
	}
	if _, blocked := blockedWriteExtensions[ext]; blocked {
		return "", fmt.Errorf("extension %q is blocked by security policy", ext)
	}
	return ext, nil
}

func normalizeWriteExtensions(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	normalized := make([]string, 0, len(raw))
	for _, entry := range raw {
		ext, err := normalizeWriteExtension(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid Permissions.WriteExtensions entry %q: %w", entry, err)
		}
		if _, ok := seen[ext]; ok {
			continue
		}
		seen[ext] = struct{}{}
		normalized = append(normalized, ext)
	}
	sort.Strings(normalized)
	return normalized, nil
}

// normalizeCustomURLScheme validates an RFC 3986 URL scheme for Permissions.URLSchemes and OpenURL,
// rejecting built-in web/mailto schemes and dangerous local-execution or script schemes.
func normalizeCustomURLScheme(raw string) (string, error) {
	scheme := strings.ToLower(strings.TrimSpace(raw))
	if len(scheme) < 2 || len(scheme) > 64 {
		return "", fmt.Errorf("scheme must be 2 to 64 characters")
	}
	for i := 0; i < len(scheme); i++ {
		c := scheme[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		isSpecial := c == '+' || c == '.' || c == '-'
		if i == 0 && !isLower {
			return "", fmt.Errorf("scheme must start with an ASCII letter")
		}
		if !isLower && !isDigit && !isSpecial {
			return "", fmt.Errorf("scheme contains invalid character %q", c)
		}
	}
	if scheme == "http" || scheme == "https" || scheme == "mailto" {
		return "", fmt.Errorf("scheme %q is already covered by open_url", scheme)
	}
	if _, blocked := blockedCustomURLSchemes[scheme]; blocked {
		return "", fmt.Errorf("scheme %q is not allowed", scheme)
	}
	return scheme, nil
}

// ValidatePermissions rejects malformed or overly broad network patterns before a plugin loads.
func (m *Metadata) ValidatePermissions() error {
	if m.Permissions == nil {
		return nil
	}
	for _, pattern := range m.Permissions.Network {
		if _, err := parseNetworkPattern(pattern); err != nil {
			return fmt.Errorf("invalid Permissions.Network entry %q: %w", pattern, err)
		}
	}
	for _, scheme := range m.Permissions.URLSchemes {
		if _, err := normalizeCustomURLScheme(scheme); err != nil {
			return fmt.Errorf("invalid Permissions.URLSchemes entry %q: %w", scheme, err)
		}
	}
	hasFilesystemRead := false
	hasFilesystemWrite := false
	for _, capability := range m.Permissions.Capabilities {
		trimmed := strings.TrimSpace(string(capability))
		if trimmed == "" {
			return fmt.Errorf("empty Permissions.Capabilities entry")
		}
		if strings.EqualFold(trimmed, string(PluginCapabilityFilesystemRead)) {
			hasFilesystemRead = true
		}
		if strings.EqualFold(trimmed, string(PluginCapabilityFilesystemWrite)) {
			hasFilesystemWrite = true
		}
	}
	if len(m.Permissions.WriteExtensions) > 0 {
		if !hasFilesystemWrite {
			return fmt.Errorf("Permissions.WriteExtensions requires %s capability", PluginCapabilityFilesystemWrite)
		}
		if _, err := normalizeWriteExtensions(m.Permissions.WriteExtensions); err != nil {
			return err
		}
	}
	if hasFilesystemWrite {
		if !hasFilesystemRead {
			return fmt.Errorf("%s capability requires %s capability", PluginCapabilityFilesystemWrite, PluginCapabilityFilesystemRead)
		}
		if !m.Permissions.AllowCustomFilesystem {
			return fmt.Errorf("%s capability requires Permissions.AllowCustomFilesystem: true", PluginCapabilityFilesystemWrite)
		}
		if len(m.Permissions.WriteExtensions) == 0 {
			return fmt.Errorf("%s capability requires a non-empty Permissions.WriteExtensions list", PluginCapabilityFilesystemWrite)
		}
	}
	return nil
}

type networkPattern struct {
	host     string
	wildcard bool
	port     int // zero means any port
}

// parseNetworkPattern accepts exact hosts and "*.domain.tld" subdomain wildcards, never a bare "*".
func parseNetworkPattern(raw string) (networkPattern, error) {
	pattern := strings.ToLower(strings.TrimSpace(raw))
	if pattern == "" {
		return networkPattern{}, fmt.Errorf("pattern is empty")
	}
	if strings.ContainsAny(pattern, "/\\ \t@?#") || strings.Contains(pattern, "://") {
		return networkPattern{}, fmt.Errorf("pattern must be a host name without scheme, path or credentials")
	}
	result := networkPattern{}
	host := pattern
	if index := strings.LastIndex(pattern, ":"); index >= 0 {
		port, err := strconv.Atoi(pattern[index+1:])
		if err != nil || port < 1 || port > 65535 {
			return networkPattern{}, fmt.Errorf("invalid port")
		}
		result.port = port
		host = pattern[:index]
	}
	if strings.HasPrefix(host, "*.") {
		result.wildcard = true
		host = strings.TrimPrefix(host, "*.")
		// A wildcard needs at least a registrable-looking suffix such as example.com.
		if strings.Count(host, ".") < 1 {
			return networkPattern{}, fmt.Errorf("wildcard is too broad")
		}
	}
	if host == "" || strings.Contains(host, "*") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return networkPattern{}, fmt.Errorf("invalid host")
	}
	result.host = host
	return result, nil
}

func (p networkPattern) matches(host string, port int) bool {
	if p.port != 0 && p.port != port {
		return false
	}
	if p.wildcard {
		return strings.HasSuffix(host, "."+p.host)
	}
	return host == p.host
}

// NormalizeNetworkGrantHost validates and canonicalizes an exact host or host:port for runtime grants.
// Wildcard patterns are rejected so runtime grants always apply to an explicit host.
func NormalizeNetworkGrantHost(raw string) (string, error) {
	pattern, err := parseNetworkPattern(raw)
	if err != nil {
		return "", err
	}
	if pattern.wildcard {
		return "", fmt.Errorf("wildcard host %q is not allowed in runtime network grants", raw)
	}
	host := pattern.host
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	if pattern.port != 0 {
		return fmt.Sprintf("%s:%d", host, pattern.port), nil
	}
	return host, nil
}

// IsSandboxed reports whether the plugin runs in the permission-restricted WASM runtime.
func (i *Instance) IsSandboxed() bool {
	if i == nil {
		return false
	}
	return ConvertToRuntime(i.Metadata.Runtime) == PLUGIN_RUNTIME_WASM
}

// CanAccessNetworkURL is the single Core gate for plugin network access, also used for every redirect hop.
func (i *Instance) CanAccessNetworkURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return fmt.Errorf("invalid url: only absolute http and https urls are supported")
	}
	// Built-in plugins are Wox code and keep unrestricted access.
	if i.IsSystemPlugin {
		return nil
	}
	port := 80
	if parsed.Scheme == "https" {
		port = 443
	}
	if explicit := parsed.Port(); explicit != "" {
		if value, convErr := strconv.Atoi(explicit); convErr == nil {
			port = value
		}
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	if i.Metadata.Permissions != nil {
		for _, raw := range i.Metadata.Permissions.Network {
			if pattern, parseErr := parseNetworkPattern(raw); parseErr == nil && pattern.matches(host, port) {
				return nil
			}
		}
		if i.Metadata.Permissions.AllowCustomNetwork {
			for _, raw := range i.GrantedNetworkHosts() {
				if pattern, parseErr := parseNetworkPattern(raw); parseErr == nil && pattern.matches(host, port) {
					return nil
				}
			}
		}
	}
	// Existing Node.js and Python plugins predate Permissions and keep their open network access.
	if !i.IsSandboxed() && (i.Metadata.Permissions == nil || len(i.Metadata.Permissions.Network) == 0) {
		return nil
	}
	return fmt.Errorf("permission denied: %s is not in Permissions.Network", host)
}

// HasCapability gates sensitive APIs. Only sandboxed plugins are restricted, which keeps
// every existing Go, Node.js and Python plugin working unchanged.
func (i *Instance) HasCapability(capability PluginCapability) bool {
	if i == nil || !i.IsSandboxed() || i.IsSystemPlugin {
		return true
	}
	if i.Metadata.Permissions != nil {
		for _, declared := range i.Metadata.Permissions.Capabilities {
			if strings.EqualFold(string(declared), string(capability)) {
				return true
			}
		}
	}
	switch capability {
	case PluginCapabilityAI:
		return i.Metadata.IsSupportFeature(MetadataFeatureAI)
	case PluginCapabilityQueryEnv:
		return i.Metadata.IsSupportFeature(MetadataFeatureQueryEnv)
	}
	return false
}

// NormalizedWriteExtensions returns the sorted, deduplicated lowercase extensions declared for filesystem_write.
func (i *Instance) NormalizedWriteExtensions() []string {
	if i == nil || i.Metadata.Permissions == nil || len(i.Metadata.Permissions.WriteExtensions) == 0 {
		return nil
	}
	normalized, err := normalizeWriteExtensions(i.Metadata.Permissions.WriteExtensions)
	if err == nil {
		return normalized
	}
	seen := make(map[string]struct{}, len(i.Metadata.Permissions.WriteExtensions))
	fallback := make([]string, 0, len(i.Metadata.Permissions.WriteExtensions))
	for _, raw := range i.Metadata.Permissions.WriteExtensions {
		ext := strings.ToLower(strings.TrimSpace(raw))
		if ext == "" {
			continue
		}
		if _, ok := seen[ext]; ok {
			continue
		}
		seen[ext] = struct{}{}
		fallback = append(fallback, ext)
	}
	sort.Strings(fallback)
	return fallback
}

// AllowsWriteExtension reports whether a filename's extension is permitted for sandboxed writes.
func (i *Instance) AllowsWriteExtension(filename string) error {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		return fmt.Errorf("file extension is required for write operations")
	}
	if _, blocked := blockedWriteExtensions[ext]; blocked {
		return fmt.Errorf("extension %q is blocked by security policy", ext)
	}
	if i == nil || !i.IsSandboxed() || i.IsSystemPlugin {
		return nil
	}
	for _, allowed := range i.NormalizedWriteExtensions() {
		if allowed == ext {
			return nil
		}
	}
	return fmt.Errorf("extension %q is not in Permissions.WriteExtensions", ext)
}

// CanOpenCustomURLScheme reports whether the plugin is allowed to launch URLs with the given custom scheme.
func (i *Instance) CanOpenCustomURLScheme(scheme string) bool {
	normalized, err := normalizeCustomURLScheme(scheme)
	if err != nil {
		return false
	}
	if i == nil || !i.IsSandboxed() || i.IsSystemPlugin {
		return true
	}
	if i.Metadata.Permissions == nil {
		return false
	}
	for _, declared := range i.Metadata.Permissions.URLSchemes {
		if d, normErr := normalizeCustomURLScheme(declared); normErr == nil && d == normalized {
			return true
		}
	}
	return false
}

type backgroundScheduleContextKey struct{}

// WithBackgroundSchedule marks a context as originating from a background scheduled run,
// where interactive permission prompts must not be shown to the user.
func WithBackgroundSchedule(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, backgroundScheduleContextKey{}, true)
}

func isBackgroundSchedule(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	scheduled, _ := ctx.Value(backgroundScheduleContextKey{}).(bool)
	return scheduled
}

type permissionInteractionKey struct{}

// WithPermissionInteraction identifies a user-initiated callback for the duration of its guest invocation.
// A fresh value also prevents recovery Init and unrelated asynchronous events from inheriting a gesture.
func WithPermissionInteraction(ctx context.Context, interactive bool) context.Context {
	return context.WithValue(ctx, permissionInteractionKey{}, interactive)
}

// PluginSettingInteraction reports whether a settings callback originates in the Core settings UI.
func PluginSettingInteraction(ctx context.Context) bool { return isTrustedSettingWrite(ctx) }

// GuestCallbackContext consumes Core's setting-write authority before entering plugin code.
func GuestCallbackContext(ctx context.Context, interactive bool) context.Context {
	return WithPermissionInteraction(context.WithValue(ctx, trustedSettingWriteContextKey{}, false), interactive)
}

type interactiveUserTaskContextKey struct{}

// WithInteractiveUserTask records whether the current plugin call originates from an interactive
// user task (including query execution, actions, hotkeys, and widget actions) separately from
// permission prompt eligibility.
func WithInteractiveUserTask(ctx context.Context, interactive bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, interactiveUserTaskContextKey{}, interactive)
}

func interactiveUserTaskState(ctx context.Context) (interactive bool, set bool) {
	if ctx == nil {
		return false, false
	}
	interactive, set = ctx.Value(interactiveUserTaskContextKey{}).(bool)
	return interactive, set
}

type trustedSettingWriteContextKey struct{}

// WithTrustedSettingWrite marks a context as originating from Wox's own Settings UI so
// user-controlled dirPath settings can be persisted for sandboxed plugins.
func WithTrustedSettingWrite(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, trustedSettingWriteContextKey{}, true)
}

func isTrustedSettingWrite(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	trusted, _ := ctx.Value(trustedSettingWriteContextKey{}).(bool)
	return trusted
}

// IsDirPathSettingKey reports whether key (or its platform-suffixed variant) targets a dirPath setting
// or a table setting containing any dirPath column.
func (m *Metadata) IsDirPathSettingKey(key string) bool {
	return m.isDirPathSettingKey(key)
}

// isDirPathSettingKey reports whether key (or its platform-suffixed variant) targets a dirPath setting
// or a table setting containing any dirPath column.
func (m *Metadata) isDirPathSettingKey(key string) bool {
	if m == nil {
		return false
	}
	baseKey := key
	if idx := strings.IndexByte(key, '@'); idx >= 0 {
		baseKey = key[:idx]
	}
	for _, def := range m.SettingDefinitions {
		if def.Value == nil {
			continue
		}
		defKey := def.Value.GetKey()
		if defKey != key && defKey != baseKey {
			continue
		}
		switch def.Type {
		case definition.PluginSettingDefinitionTypeDirPath:
			return true
		case definition.PluginSettingDefinitionTypeTable:
			table, ok := def.Value.(*definition.PluginSettingValueTable)
			if !ok {
				continue
			}
			for _, col := range table.Columns {
				if col.Type == definition.PluginSettingValueTableColumnTypeDirPath {
					return true
				}
			}
		}
	}
	return false
}
