package plugin

import (
	"context"
	"fmt"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"wox/common"
	"wox/common/icons"
	"wox/database"
	"wox/setting"
	"wox/util"
)

// NetworkPermissionRequestOption asks the user to approve one or more exact network hosts at runtime.
type NetworkPermissionRequestOption struct {
	Hosts  []string
	Reason string
}

// NetworkPermissionRequestResult reports which requested hosts are now allowed and which remain denied.
type NetworkPermissionRequestResult struct {
	Success      bool
	GrantedHosts []string
	DeniedHosts  []string
	ErrMsg       string
}

// ListNetworkPermissionsOption configures listing the plugin's declared and user-granted hosts.
type ListNetworkPermissionsOption struct{}

// ListNetworkPermissionsResult returns both manifest-declared and user-approved custom hosts.
type ListNetworkPermissionsResult struct {
	Success       bool
	ManifestHosts []string
	GrantedHosts  []string
	ErrMsg        string
}

// RevokeNetworkPermissionOption specifies user-approved custom hosts to revoke.
type RevokeNetworkPermissionOption struct {
	Hosts []string
}

// RevokeNetworkPermissionResult reports the remaining user-approved custom hosts after revocation.
type RevokeNetworkPermissionResult struct {
	Success      bool
	GrantedHosts []string
	ErrMsg       string
}

// NetworkPermissionReviewRequest carries the plugin identity and host list to the Core review dialog.
type NetworkPermissionReviewRequest struct {
	PluginID string
	Name     string
	Reason   string
	Icon     common.WoxImage
	Hosts    []string
}

// NetworkPermissionReviewPresenter prompts the user for runtime host approval and returns one choice per host.
type NetworkPermissionReviewPresenter func(context.Context, NetworkPermissionReviewRequest) ([]bool, error)

var networkReview struct {
	sync.RWMutex
	present NetworkPermissionReviewPresenter
	serial  sync.Mutex
}

// SetNetworkPermissionReviewPresenter registers the UI presenter used for runtime network host approvals.
func SetNetworkPermissionReviewPresenter(p NetworkPermissionReviewPresenter) {
	networkReview.Lock()
	defer networkReview.Unlock()
	networkReview.present = p
}

func (i *Instance) resolveNetworkGrantsStore() *setting.WoxSettingStore {
	if i.networkGrantsStore != nil {
		return i.networkGrantsStore
	}
	if db := database.GetDB(); db != nil {
		return setting.NewWoxSettingStore(db)
	}
	return nil
}

func normalizeAndSortHosts(hosts []string) []string {
	seen := make(map[string]struct{}, len(hosts))
	normalized := make([]string, 0, len(hosts))
	for _, raw := range hosts {
		host, err := NormalizeNetworkGrantHost(raw)
		if err != nil {
			continue
		}
		if _, exists := seen[host]; exists {
			continue
		}
		seen[host] = struct{}{}
		normalized = append(normalized, host)
	}
	sort.Strings(normalized)
	return normalized
}

// GrantedNetworkHosts returns the sorted list of user-approved custom hosts persisted in Core's local ledger.
func (i *Instance) GrantedNetworkHosts() []string {
	if i == nil {
		return nil
	}
	i.networkGrantsMu.Lock()
	defer i.networkGrantsMu.Unlock()
	if !i.networkGrantsLoaded {
		if store := i.resolveNetworkGrantsStore(); store != nil {
			key := setting.PluginNetworkPermissionPrefix + strings.ToLower(i.Metadata.Id)
			val := setting.NewLocalWoxSettingValue(store, key, []string{})
			i.networkGrants = normalizeAndSortHosts(val.Get())
		}
		i.networkGrantsLoaded = true
	}
	return slices.Clone(i.networkGrants)
}

func (i *Instance) saveNetworkGrantsLocked(hosts []string) error {
	normalized := normalizeAndSortHosts(hosts)
	if store := i.resolveNetworkGrantsStore(); store != nil {
		key := setting.PluginNetworkPermissionPrefix + strings.ToLower(i.Metadata.Id)
		val := setting.NewLocalWoxSettingValue(store, key, []string{})
		if err := val.Set(normalized); err != nil {
			return err
		}
	}
	i.networkGrants = normalized
	i.networkGrantsLoaded = true
	return nil
}

// GrantNetworkHosts persists additional approved custom hosts into the plugin's Core-owned ledger.
func (i *Instance) GrantNetworkHosts(_ context.Context, hosts []string) ([]string, error) {
	if i == nil {
		return nil, fmt.Errorf("plugin instance is nil")
	}
	normalized := make([]string, 0, len(hosts))
	for _, raw := range hosts {
		host, err := NormalizeNetworkGrantHost(raw)
		if err != nil {
			return nil, err
		}
		normalized = append(normalized, host)
	}
	i.networkGrantsMu.Lock()
	defer i.networkGrantsMu.Unlock()
	if !i.networkGrantsLoaded {
		if store := i.resolveNetworkGrantsStore(); store != nil {
			key := setting.PluginNetworkPermissionPrefix + strings.ToLower(i.Metadata.Id)
			val := setting.NewLocalWoxSettingValue(store, key, []string{})
			i.networkGrants = normalizeAndSortHosts(val.Get())
		}
		i.networkGrantsLoaded = true
	}
	merged := append(slices.Clone(i.networkGrants), normalized...)
	if err := i.saveNetworkGrantsLocked(merged); err != nil {
		return nil, err
	}
	return slices.Clone(i.networkGrants), nil
}

// RevokeNetworkHosts removes the specified custom hosts from the plugin's Core-owned ledger.
func (i *Instance) RevokeNetworkHosts(_ context.Context, hosts []string) ([]string, error) {
	if i == nil {
		return nil, fmt.Errorf("plugin instance is nil")
	}
	removeSet := make(map[string]struct{}, len(hosts))
	for _, raw := range hosts {
		if host, err := NormalizeNetworkGrantHost(raw); err == nil {
			removeSet[host] = struct{}{}
		}
	}
	i.networkGrantsMu.Lock()
	defer i.networkGrantsMu.Unlock()
	if !i.networkGrantsLoaded {
		if store := i.resolveNetworkGrantsStore(); store != nil {
			key := setting.PluginNetworkPermissionPrefix + strings.ToLower(i.Metadata.Id)
			val := setting.NewLocalWoxSettingValue(store, key, []string{})
			i.networkGrants = normalizeAndSortHosts(val.Get())
		}
		i.networkGrantsLoaded = true
	}
	remaining := make([]string, 0, len(i.networkGrants))
	for _, h := range i.networkGrants {
		if _, remove := removeSet[h]; !remove {
			remaining = append(remaining, h)
		}
	}
	if err := i.saveNetworkGrantsLocked(remaining); err != nil {
		return nil, err
	}
	return slices.Clone(i.networkGrants), nil
}

// GetGrantedNetworkHosts returns the user-approved custom hosts for the given plugin ID.
func (m *Manager) GetGrantedNetworkHosts(pluginID string) []string {
	i := m.GetPluginInstanceById(pluginID)
	if i == nil {
		return nil
	}
	return i.GrantedNetworkHosts()
}

// GrantNetworkHosts approves additional custom hosts for the given plugin ID.
func (m *Manager) GrantNetworkHosts(ctx context.Context, pluginID string, hosts []string) ([]string, error) {
	i := m.GetPluginInstanceById(pluginID)
	if i == nil {
		return nil, fmt.Errorf("plugin %q not found", pluginID)
	}
	updated, err := i.GrantNetworkHosts(ctx, hosts)
	if err == nil {
		reloadSettingPlugins(ctx)
	}
	return updated, err
}

// RevokeNetworkHosts removes previously approved custom hosts for the given plugin ID.
func (m *Manager) RevokeNetworkHosts(ctx context.Context, pluginID string, hosts []string) ([]string, error) {
	i := m.GetPluginInstanceById(pluginID)
	if i == nil {
		return nil, fmt.Errorf("plugin %q not found", pluginID)
	}
	updated, err := i.RevokeNetworkHosts(ctx, hosts)
	if err == nil {
		reloadSettingPlugins(ctx)
	}
	return updated, err
}

func hostMatchesAllowlist(normalizedHost string, allowlist []string) bool {
	patternHost := normalizedHost
	port := 0
	if idx := strings.LastIndex(normalizedHost, ":"); idx >= 0 {
		if parsedPort, err := strconv.Atoi(normalizedHost[idx+1:]); err == nil {
			patternHost = normalizedHost[:idx]
			port = parsedPort
		}
	}
	if ip := net.ParseIP(patternHost); ip != nil {
		patternHost = ip.String()
	}
	for _, raw := range allowlist {
		p, err := parseNetworkPattern(raw)
		if err != nil {
			continue
		}
		if port != 0 {
			if p.matches(patternHost, port) {
				return true
			}
			continue
		}
		// Without an explicit port in the grant request, match exact/wildcard host entries with port 0 or standard HTTP(S) ports.
		if p.port == 0 && p.matches(patternHost, 0) {
			return true
		}
	}
	return false
}

// RequestNetworkPermission asks the user to approve custom network hosts during an interactive plugin flow.
func (a *APIImpl) RequestNetworkPermission(ctx context.Context, option NetworkPermissionRequestOption) NetworkPermissionRequestResult {
	if util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
		return NetworkPermissionRequestResult{ErrMsg: util.ErrRequiresInteraction.Error()}
	}
	i := a.pluginInstance
	if i == nil {
		return NetworkPermissionRequestResult{ErrMsg: "plugin instance is not initialized"}
	}

	seen := make(map[string]struct{}, len(option.Hosts))
	normalized := make([]string, 0, len(option.Hosts))
	for _, raw := range option.Hosts {
		host, err := NormalizeNetworkGrantHost(raw)
		if err != nil {
			return NetworkPermissionRequestResult{ErrMsg: fmt.Sprintf("invalid host %q: %v", raw, err)}
		}
		if _, ok := seen[host]; ok {
			continue
		}
		seen[host] = struct{}{}
		normalized = append(normalized, host)
	}
	if len(normalized) == 0 {
		return NetworkPermissionRequestResult{Success: true}
	}

	if !i.IsSandboxed() && (i.Metadata.Permissions == nil || len(i.Metadata.Permissions.Network) == 0) {
		return NetworkPermissionRequestResult{Success: true, GrantedHosts: normalized}
	}
	if i.IsSandboxed() && (i.Metadata.Permissions == nil || !i.Metadata.Permissions.AllowCustomNetwork) {
		return NetworkPermissionRequestResult{DeniedHosts: normalized, ErrMsg: "permission denied: plugin does not declare Permissions.AllowCustomNetwork"}
	}

	var manifestHosts []string
	if i.Metadata.Permissions != nil {
		manifestHosts = i.Metadata.Permissions.Network
	}
	existingGrants := i.GrantedNetworkHosts()

	var alreadyAllowed []string
	var pending []string
	for _, host := range normalized {
		if hostMatchesAllowlist(host, manifestHosts) || hostMatchesAllowlist(host, existingGrants) {
			alreadyAllowed = append(alreadyAllowed, host)
		} else {
			pending = append(pending, host)
		}
	}
	if len(pending) == 0 {
		return NetworkPermissionRequestResult{Success: true, GrantedHosts: alreadyAllowed}
	}

	interactive, _ := ctx.Value(permissionInteractionKey{}).(bool)
	if isBackgroundSchedule(ctx) || (i.IsSandboxed() && !interactive) {
		return NetworkPermissionRequestResult{
			GrantedHosts: alreadyAllowed,
			DeniedHosts:  pending,
			ErrMsg:       "network permission requests require user interaction",
		}
	}

	networkReview.RLock()
	present := networkReview.present
	networkReview.RUnlock()
	if present == nil {
		return NetworkPermissionRequestResult{
			GrantedHosts: alreadyAllowed,
			DeniedHosts:  pending,
			ErrMsg:       "network permission presenter is not available",
		}
	}

	icon := common.ParseWoxImageOrDefault(i.Metadata.Icon, icons.Get(icons.SettingsPlugins))
	req := NetworkPermissionReviewRequest{
		PluginID: i.Metadata.Id,
		Name:     i.GetName(ctx),
		Reason:   i.TranslateMetadataText(ctx, common.I18nString(option.Reason)),
		Icon:     i.ConvertIcon(ctx, icon),
		Hosts:    pending,
	}

	networkReview.serial.Lock()
	choices, err := present(ctx, req)
	networkReview.serial.Unlock()
	if err != nil {
		return NetworkPermissionRequestResult{
			GrantedHosts: alreadyAllowed,
			DeniedHosts:  pending,
			ErrMsg:       err.Error(),
		}
	}
	if len(choices) != len(pending) {
		return NetworkPermissionRequestResult{
			Success:      true,
			GrantedHosts: alreadyAllowed,
			DeniedHosts:  pending,
		}
	}

	var newlyGranted []string
	var denied []string
	for idx, host := range pending {
		if choices[idx] {
			newlyGranted = append(newlyGranted, host)
		} else {
			denied = append(denied, host)
		}
	}
	if len(newlyGranted) > 0 {
		if _, err := i.GrantNetworkHosts(ctx, newlyGranted); err != nil {
			return NetworkPermissionRequestResult{
				GrantedHosts: alreadyAllowed,
				DeniedHosts:  pending,
				ErrMsg:       err.Error(),
			}
		}
		reloadSettingPlugins(ctx)
	}
	granted := append(slices.Clone(alreadyAllowed), newlyGranted...)
	return NetworkPermissionRequestResult{
		Success:      true,
		GrantedHosts: granted,
		DeniedHosts:  denied,
	}
}

// ListNetworkPermissions returns both manifest-declared and user-approved custom hosts for this plugin.
func (a *APIImpl) ListNetworkPermissions(_ context.Context, _ ListNetworkPermissionsOption) ListNetworkPermissionsResult {
	i := a.pluginInstance
	if i == nil {
		return ListNetworkPermissionsResult{ErrMsg: "plugin instance is not initialized"}
	}
	var manifestHosts []string
	if i.Metadata.Permissions != nil {
		manifestHosts = slices.Clone(i.Metadata.Permissions.Network)
	}
	return ListNetworkPermissionsResult{
		Success:       true,
		ManifestHosts: manifestHosts,
		GrantedHosts:  i.GrantedNetworkHosts(),
	}
}

// RevokeNetworkPermission removes user-approved custom hosts from this plugin's permission ledger.
func (a *APIImpl) RevokeNetworkPermission(ctx context.Context, option RevokeNetworkPermissionOption) RevokeNetworkPermissionResult {
	i := a.pluginInstance
	if i == nil {
		return RevokeNetworkPermissionResult{ErrMsg: "plugin instance is not initialized"}
	}
	remaining, err := i.RevokeNetworkHosts(ctx, option.Hosts)
	if err != nil {
		return RevokeNetworkPermissionResult{ErrMsg: err.Error()}
	}
	reloadSettingPlugins(ctx)
	return RevokeNetworkPermissionResult{
		Success:      true,
		GrantedHosts: remaining,
	}
}
