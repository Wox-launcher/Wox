package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"wox/cloudsync"
	"wox/database"
	"wox/network"
	"wox/util"
	"wox/util/diagnostic"

	"gorm.io/gorm"
)

const (
	defaultBaseURL       = "https://sync.woxlauncher.com"
	billingSchemaVersion = "2"
	accountStateID       = 1
	keyringService       = "wox.account"
	accessTokenKey       = "access_token"
	refreshTokenKey      = "refresh_token"
	accessExpiresKey     = "access_expires_at"
	refreshExpiresKey    = "refresh_expires_at"

	tokenRefreshLeadTime   = 2 * time.Minute
	tokenRefreshIdleDelay  = 5 * time.Minute
	tokenRefreshRetryDelay = time.Minute
)

type Service struct {
	baseURL          string
	appVersion       string
	langProvider     func() string
	baseURLMu        sync.RWMutex
	keyring          cloudsync.KeyringStore
	mu               sync.Mutex
	verifyMu         sync.Mutex
	verifiedAccess   [sha256.Size]byte
	refreshLoopOnce  sync.Once
	refreshWake      chan struct{}
	onStateChangedMu sync.RWMutex
	onStateChanged   []func(context.Context)
}

// AddOnStateChanged registers a callback invoked when account login, logout, or entitlement state changes.
func (s *Service) AddOnStateChanged(fn func(context.Context)) {
	if s == nil || fn == nil {
		return
	}
	s.onStateChangedMu.Lock()
	s.onStateChanged = append(s.onStateChanged, fn)
	s.onStateChangedMu.Unlock()
}

func (s *Service) notifyStateChanged(ctx context.Context) {
	if s == nil {
		return
	}
	s.onStateChangedMu.RLock()
	callbacks := make([]func(context.Context), len(s.onStateChanged))
	copy(callbacks, s.onStateChanged)
	s.onStateChangedMu.RUnlock()
	for _, fn := range callbacks {
		fn(ctx)
	}
}

type Status struct {
	LoggedIn        bool         `json:"logged_in"`
	Email           string       `json:"email"`
	SyncEligible    bool         `json:"sync_eligible"`
	Plan            string       `json:"plan"`
	SyncLimits      StatusLimits `json:"sync_limits"`
	DeviceCount     int          `json:"device_count"`
	SyncEnabled     bool         `json:"sync_enabled"`
	SessionExpired  bool         `json:"session_expired"`
	AutoSyncAllowed bool         `json:"auto_sync_allowed"`
	// Entitlement is nil when talking to an older server that does not report it.
	Entitlement *Entitlement `json:"entitlement,omitempty"`
}

func (s Status) HasActiveSession() bool {
	return s.LoggedIn && !s.SessionExpired
}

type User struct {
	Email           string       `json:"email"`
	SyncEligible    bool         `json:"sync_eligible"`
	Plan            string       `json:"plan"`
	SyncLimits      Limits       `json:"sync_limits"`
	DeviceCount     int          `json:"device_count"`
	AutoSyncAllowed bool         `json:"auto_sync_allowed"`
	Entitlement     *Entitlement `json:"entitlement,omitempty"`
}

// EntitlementStatusKind is the server-resolved sync entitlement state. Values are part of the server wire contract.
type EntitlementStatusKind string

const (
	EntitlementStatusTrial              EntitlementStatusKind = "trial"
	EntitlementStatusActiveSubscription EntitlementStatusKind = "active_subscription"
	EntitlementStatusActivePass         EntitlementStatusKind = "active_pass"
	EntitlementStatusLegacyFree         EntitlementStatusKind = "legacy_free"
	EntitlementStatusExpired            EntitlementStatusKind = "expired"
	EntitlementStatusNone               EntitlementStatusKind = "none"
)

// Entitlement describes why and until when cloud sync is available, with server-localized copy for display.
type Entitlement struct {
	Status          EntitlementStatusKind `json:"status"`
	Source          string                `json:"source"`
	ExpiresAt       *int64                `json:"expires_at"`
	TrialEligible   bool                  `json:"trial_eligible"`
	TrialDays       int                   `json:"trial_days"`
	LegacyTier      *string               `json:"legacy_tier"`
	CanManagePortal bool                  `json:"can_manage_portal"`
	StatusLabel     string                `json:"status_label"`
	StatusDetail    string                `json:"status_detail"`
	DevicesTip      string                `json:"devices_tip"`
}

// BillingCheckoutMode is how the hosted checkout charges an offer.
type BillingCheckoutMode string

const (
	BillingCheckoutModePayment      BillingCheckoutMode = "payment"
	BillingCheckoutModeSubscription BillingCheckoutMode = "subscription"
)

// BillingPlanPolicy carries server-driven copy and trial rules for the Cloud Sync page.
type BillingPlanPolicy struct {
	FreeSyncEnabled   bool   `json:"free_sync_enabled"`
	TrialDays         int    `json:"trial_days"`
	TrialRequiresCard bool   `json:"trial_requires_card"`
	Headline          string `json:"headline"`
	Subheadline       string `json:"subheadline"`
	TrialBanner       string `json:"trial_banner"`
}

// BillingOffer is one purchasable card rendered by the Cloud Sync page.
type BillingOffer struct {
	ID                string              `json:"id"`
	CheckoutMode      BillingCheckoutMode `json:"checkout_mode"`
	Title             string              `json:"title"`
	Badge             string              `json:"badge"`
	PriceFormatted    string              `json:"price_formatted"`
	PeriodLabel       string              `json:"period_label"`
	BillingCycleLabel string              `json:"billing_cycle_label"`
	PaymentMethods    []string            `json:"payment_methods"`
	Features          []string            `json:"features"`
	CTALabel          string              `json:"cta_label"`
	Recommended       bool                `json:"recommended"`
	DurationDays      int                 `json:"duration_days"`
	UnitAmount        *int                `json:"unit_amount"`
	Currency          string              `json:"currency"`
}

// RedeemCodeResult reports what a redeem code granted.
type RedeemCodeResult struct {
	DaysGranted int   `json:"days_granted"`
	ExpiresAt   int64 `json:"expires_at"`
}

type Limits struct {
	DeviceLimit *int `json:"device_limit"`
}

type StatusLimits struct {
	DeviceLimit *int `json:"device_limit"`
}

type AuthResponse struct {
	User             User   `json:"user"`
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	AccessExpiresAt  int64  `json:"access_expires_at"`
	RefreshExpiresAt int64  `json:"refresh_expires_at"`
}

type ActionResult struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Email     string `json:"email,omitempty"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
}

type BillingSession struct {
	URL string `json:"url"`
}

type BillingPlan struct {
	Free BillingPlanTier `json:"free"`
	Pro  BillingPlanTier `json:"pro"`
	// SchemaVersion >= 2 means Policy and Offers are server-driven; older servers only send Free and Pro.
	SchemaVersion int                `json:"schema_version"`
	Policy        *BillingPlanPolicy `json:"policy,omitempty"`
	Offers        []BillingOffer     `json:"offers,omitempty"`
}

type BillingPlanTier struct {
	Price BillingPlanPrice  `json:"price"`
	Trial *BillingPlanTrial `json:"trial,omitempty"`
}

type BillingPlanPrice struct {
	Currency   string `json:"currency"`
	UnitAmount *int   `json:"unit_amount"`
	Interval   string `json:"interval"`
	Formatted  string `json:"formatted"`
}

type BillingPlanTrial struct {
	Days          int    `json:"days"`
	Interval      string `json:"interval"`
	IntervalCount int    `json:"interval_count"`
	Formatted     string `json:"formatted"`
}

type emailVerificationRequired struct {
	Email     string `json:"email"`
	ExpiresAt int64  `json:"expires_at"`
}

type responseEnvelope struct {
	Status  int             `json:"status"`
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

var (
	serviceMu              sync.RWMutex
	service                *Service
	errAccountUnauthorized = errors.New("unauthorized")
)

func NewService(baseURL ...string) *Service {
	resolvedBaseURL := defaultBaseURL
	if len(baseURL) > 0 && strings.TrimSpace(baseURL[0]) != "" {
		resolvedBaseURL = normalizeBaseURL(baseURL[0])
	}

	return &Service{
		baseURL: resolvedBaseURL,
		keyring: cloudsync.NewOSKeyringStore(
			keyringService,
		),
		refreshWake: make(chan struct{}, 1),
	}
}

func (s *Service) SetBaseURL(baseURL string) {
	if s == nil {
		return
	}
	s.baseURLMu.Lock()
	defer s.baseURLMu.Unlock()
	s.baseURL = normalizeBaseURL(baseURL)
}

func (s *Service) BaseURL() string {
	if s == nil {
		return defaultBaseURL
	}
	s.baseURLMu.RLock()
	defer s.baseURLMu.RUnlock()
	return s.baseURL
}

func (s *Service) SetAppVersion(version string) {
	if s == nil {
		return
	}
	s.baseURLMu.Lock()
	defer s.baseURLMu.Unlock()
	s.appVersion = strings.TrimSpace(version)
}

func (s *Service) AppVersion() string {
	if s == nil {
		return ""
	}
	s.baseURLMu.RLock()
	defer s.baseURLMu.RUnlock()
	return s.appVersion
}

// SetLangProvider configures a callback that returns the active UI locale for Accept-Language headers.
func (s *Service) SetLangProvider(provider func() string) {
	if s == nil {
		return
	}
	s.baseURLMu.Lock()
	defer s.baseURLMu.Unlock()
	s.langProvider = provider
}

// Lang returns the normalized active UI locale (e.g. "zh-CN") or empty when unset.
func (s *Service) Lang() string {
	if s == nil {
		return ""
	}
	s.baseURLMu.RLock()
	provider := s.langProvider
	s.baseURLMu.RUnlock()
	if provider == nil {
		return ""
	}
	return strings.ReplaceAll(strings.TrimSpace(provider()), "_", "-")
}

func normalizeBaseURL(baseURL string) string {
	validated, err := cloudsync.ValidateBaseURL(baseURL, util.IsDev() || util.IsTestMode() || testing.Testing())
	if err != nil {
		return defaultBaseURL
	}
	return validated
}

func SetService(s *Service) {
	serviceMu.Lock()
	defer serviceMu.Unlock()
	service = s
}

func GetService() *Service {
	serviceMu.RLock()
	defer serviceMu.RUnlock()
	return service
}

// SyncIdentity scopes local keys to the service and canonical email exposed by the account API.
func (s *Service) SyncIdentity(ctx context.Context) string {
	state, err := loadAccountState(ctx)
	if err != nil || !state.LoggedIn || state.SessionExpired || strings.TrimSpace(state.Email) == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(s.BaseURL()+"\x00"+strings.ToLower(strings.TrimSpace(state.Email)))))
}

func (s *Service) Status(ctx context.Context) Status {
	state := s.loadState(ctx)
	return Status{
		LoggedIn:        state.LoggedIn,
		Email:           state.Email,
		SyncEligible:    state.SyncEligible,
		Plan:            normalizeSyncPlan(state.SyncPlan),
		SyncLimits:      statusLimitsFromState(state),
		DeviceCount:     state.DeviceCount,
		SyncEnabled:     state.SyncEnabled,
		SessionExpired:  state.SessionExpired,
		AutoSyncAllowed: state.AutoSyncAllowed,
		Entitlement:     entitlementFromState(state),
	}
}

func (s *Service) Register(ctx context.Context, email string, password string, lang string) (ActionResult, error) {
	envelope, err := s.postEnvelope(ctx, "/v1/account/register", map[string]string{"email": email, "password": password, "lang": lang}, "")
	if err != nil {
		return ActionResult{}, err
	}
	result, err := s.actionResultFromEnvelope(ctx, envelope)
	if err != nil || envelope.Code != "ok" {
		return result, err
	}
	return result, s.savePendingEmail(ctx, email)
}

func (s *Service) VerifyEmail(ctx context.Context, email string, code string, lang string) (ActionResult, error) {
	var resp AuthResponse
	envelope, err := s.postEnvelope(ctx, "/v1/account/verify-email", map[string]string{"email": email, "code": code, "lang": lang}, "")
	if err != nil {
		return ActionResult{}, err
	}
	if envelope.Code != "ok" {
		return s.actionResultFromEnvelope(ctx, envelope)
	}
	if err := decodeEnvelopeData(envelope, &resp); err != nil {
		return ActionResult{}, err
	}
	return s.finishLogin(ctx, resp, envelope)
}

func (s *Service) Login(ctx context.Context, email string, password string, lang string) (ActionResult, error) {
	envelope, err := s.postEnvelope(ctx, "/v1/account/login", map[string]string{"email": email, "password": password, "lang": lang}, "")
	if err != nil {
		return ActionResult{}, err
	}
	if envelope.Code == "need_verify_email" {
		return s.actionResultFromEnvelope(ctx, envelope)
	}
	var resp AuthResponse
	if err := decodeEnvelopeData(envelope, &resp); err != nil {
		return ActionResult{}, err
	}
	return s.finishLogin(ctx, resp, envelope)
}

// finishLogin serializes both authentication paths with refresh and fails closed on incomplete cleanup.
func (s *Service) finishLogin(ctx context.Context, resp AuthResponse, envelope responseEnvelope) (ActionResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous, err := loadAccountState(ctx)
	if err != nil {
		return ActionResult{}, err
	}
	if strings.TrimSpace(resp.User.Email) == "" {
		return ActionResult{}, fmt.Errorf("missing account identity")
	}
	switched := previous.Email != "" && !strings.EqualFold(strings.TrimSpace(previous.Email), strings.TrimSpace(resp.User.Email))
	if switched {
		cs := cloudsync.GetService()
		if cs == nil {
			return ActionResult{}, fmt.Errorf("cloud sync unavailable during account switch")
		}
		if err := cs.ResetLocalState(ctx); err != nil {
			return ActionResult{}, err
		}
	}
	enabled := previous.LoggedIn && !switched && previous.SyncEnabled
	if err := s.saveTokens(ctx, resp); err != nil {
		return ActionResult{}, errors.Join(err, s.clearTokens(ctx))
	}
	if err := s.saveState(ctx, resp.User, enabled, false); err != nil {
		return ActionResult{}, errors.Join(err, s.clearTokens(ctx))
	}
	s.notifyTokenRefreshLoop()
	return ActionResult{Code: envelope.Code, Message: envelope.Message}, nil
}

func (s *Service) ResendVerification(ctx context.Context, email string, lang string) error {
	return s.post(ctx, "/v1/account/resend-verification", map[string]string{"email": email, "lang": lang}, nil, "")
}

func (s *Service) RequestPasswordReset(ctx context.Context, email string, lang string) error {
	return s.post(ctx, "/v1/account/password-reset/request", map[string]string{"email": email, "lang": lang}, nil, "")
}

func (s *Service) ConfirmPasswordReset(ctx context.Context, token string, password string, lang string) error {
	return s.post(ctx, "/v1/account/password-reset/confirm", map[string]string{"token": token, "password": password, "lang": lang}, nil, "")
}

func (s *Service) ChangePassword(ctx context.Context, currentPassword string, newPassword string, lang string) error {
	return s.postAuthenticated(ctx, "/v1/account/change-password", map[string]string{"current_password": currentPassword, "new_password": newPassword, "lang": lang}, nil)
}

// updateActiveUser prevents late billing and profile responses from restoring an old session.
func (s *Service) updateActiveUser(ctx context.Context, user User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := loadAccountState(ctx)
	if err != nil {
		return err
	}
	if !state.LoggedIn || state.SessionExpired || !strings.EqualFold(strings.TrimSpace(state.Email), strings.TrimSpace(user.Email)) {
		return fmt.Errorf("account session changed")
	}
	return s.saveState(ctx, user, state.SyncEnabled, false)
}

// RefreshAccount also verifies the keyring token when settings opens before sync starts.
func (s *Service) RefreshAccount(ctx context.Context) error {
	var user User
	_, err := s.verifiedToken(ctx, &user)
	if errors.Is(err, errAccountUnauthorized) || errors.Is(err, cloudsync.ErrKeyNotFound) {
		_, err = s.RefreshAccessToken(ctx)
		return err
	}
	if err != nil {
		return err
	}
	return s.updateActiveUser(ctx, user)
}

// CreateCheckoutSession starts hosted checkout for offerID. An empty offerID lets the server pick its default offer.
func (s *Service) CreateCheckoutSession(ctx context.Context, offerID string) (BillingSession, error) {
	body := map[string]any{}
	if strings.TrimSpace(offerID) != "" {
		body["offer_id"] = offerID
	}
	var resp BillingSession
	if err := s.postAuthenticated(ctx, "/v1/billing/checkout", body, &resp); err != nil {
		return BillingSession{}, err
	}
	return resp, nil
}

// StartTrial activates the server-side card-free trial. The device id lets the server limit one trial per device.
func (s *Service) StartTrial(ctx context.Context, deviceID string, lang string) error {
	var resp struct {
		User User `json:"user"`
	}
	body := map[string]any{"device_id": deviceID, "lang": lang}
	if err := s.postAuthenticatedWithHeaders(ctx, "/v1/billing/trial/start", body, &resp, map[string]string{"X-Wox-Device-Id": deviceID}); err != nil {
		return err
	}
	return s.updateActiveUser(ctx, resp.User)
}

// RedeemCode exchanges a redeem code for extra Pro time and stores the refreshed entitlement.
func (s *Service) RedeemCode(ctx context.Context, code string, lang string) (RedeemCodeResult, error) {
	var resp struct {
		User        User  `json:"user"`
		DaysGranted int   `json:"days_granted"`
		ExpiresAt   int64 `json:"expires_at"`
	}
	if err := s.postAuthenticated(ctx, "/v1/billing/redeem", map[string]any{"code": strings.TrimSpace(code), "lang": lang}, &resp); err != nil {
		return RedeemCodeResult{}, err
	}
	if err := s.updateActiveUser(ctx, resp.User); err != nil {
		return RedeemCodeResult{}, err
	}
	return RedeemCodeResult{DaysGranted: resp.DaysGranted, ExpiresAt: resp.ExpiresAt}, nil
}

func (s *Service) CreatePortalSession(ctx context.Context) (BillingSession, error) {
	var resp BillingSession
	if err := s.postAuthenticated(ctx, "/v1/billing/portal", map[string]any{}, &resp); err != nil {
		return BillingSession{}, err
	}
	return resp, nil
}

// GetBillingPlan loads server-driven offers. lang lets the server localize copy; empty keeps the server default.
func (s *Service) GetBillingPlan(ctx context.Context, lang string) (BillingPlan, error) {
	var resp BillingPlan
	path := "/v1/billing/plan"
	if strings.TrimSpace(lang) != "" {
		path += "?lang=" + url.QueryEscape(lang)
	}
	if err := s.get(ctx, path, &resp, ""); err != nil {
		return BillingPlan{}, err
	}
	return resp, nil
}

func (s *Service) Logout(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cs := cloudsync.GetService(); cs != nil {
		if err := cs.ResetLocalState(ctx); err != nil {
			return err
		}
	}
	if token, err := s.verifiedToken(ctx, nil); err == nil {
		_ = s.post(ctx, "/v1/account/logout", map[string]any{}, nil, token)
	}
	if err := s.clearTokens(ctx); err != nil {
		return err
	}
	state := s.loadState(ctx)
	state.LoggedIn = false
	// Keep the last account email so the login dialog can prefill it after a normal sign-out.
	clearEntitlementState(&state)
	state.SyncEnabled = false
	state.SessionExpired = false
	if err := saveAccountState(ctx, state); err != nil {
		return err
	}
	s.notifyStateChanged(ctx)
	return nil
}

// ResetLocalSession clears account state when the configured account server changes.
func (s *Service) ResetLocalSession(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.clearTokens(ctx); err != nil {
		return err
	}
	state := s.loadState(ctx)
	state.LoggedIn = false
	state.Email = ""
	clearEntitlementState(&state)
	state.SyncEnabled = false
	state.SessionExpired = false
	if err := saveAccountState(ctx, state); err != nil {
		return err
	}
	s.notifyStateChanged(ctx)
	return nil
}

func (s *Service) SetSyncEnabled(ctx context.Context, enabled bool) error {
	state := s.loadState(ctx)
	state.SyncEnabled = enabled
	if err := saveAccountState(ctx, state); err != nil {
		return err
	}
	s.notifyStateChanged(ctx)
	return nil
}

func (s *Service) MarkSessionExpired(ctx context.Context) {
	state := s.loadState(ctx)
	state.SessionExpired = true
	_ = saveAccountState(ctx, state)
}

func (s *Service) StartTokenRefresh(ctx context.Context) {
	if s == nil {
		return
	}
	s.refreshLoopOnce.Do(func() {
		util.Go(ctx, "account token refresh loop", func() {
			s.runTokenRefreshLoop(ctx)
		})
	})
}

func (s *Service) notifyTokenRefreshLoop() {
	if s == nil || s.refreshWake == nil {
		return
	}
	select {
	case s.refreshWake <- struct{}{}:
	default:
	}
}

func (s *Service) runTokenRefreshLoop(ctx context.Context) {
	for {
		delay := s.nextTokenRefreshDelay(ctx)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.refreshWake:
			timer.Stop()
			continue
		case <-timer.C:
		}

		if network.IsOffline() {
			continue
		}
		state := s.loadState(ctx)
		if !state.LoggedIn || state.SessionExpired {
			continue
		}
		if _, err := s.RefreshAccessToken(ctx); err != nil && !network.IsOffline() {
			util.GetLogger().Warn(ctx, "failed to refresh account token: "+diagnostic.ErrorKind(err))
			s.waitTokenRefreshRetry(ctx)
		}
	}
}

func (s *Service) nextTokenRefreshDelay(ctx context.Context) time.Duration {
	if network.IsOffline() {
		return tokenRefreshIdleDelay
	}
	state := s.loadState(ctx)
	if !state.LoggedIn || state.SessionExpired {
		return tokenRefreshIdleDelay
	}

	expiresAt, err := s.tokenExpiresAt(ctx, accessExpiresKey)
	if err != nil || expiresAt.IsZero() {
		return tokenRefreshIdleDelay
	}
	refreshAt := expiresAt.Add(-tokenRefreshLeadTime)
	delay := time.Until(refreshAt)
	if delay < 0 {
		return 0
	}
	return delay
}

func (s *Service) waitTokenRefreshRetry(ctx context.Context) {
	timer := time.NewTimer(tokenRefreshRetryDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-s.refreshWake:
	case <-timer.C:
	}
}

func (s *Service) tokenExpiresAt(ctx context.Context, key string) (time.Time, error) {
	raw, err := s.keyring.Get(ctx, key)
	if err != nil {
		return time.Time{}, err
	}
	timestamp, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	if timestamp > 10000000000 {
		return time.UnixMilli(timestamp), nil
	}
	return time.Unix(timestamp, 0), nil
}

// AccessToken checks the token owner before releasing a credential to any cloud client.
func (s *Service) AccessToken(ctx context.Context) (string, error) {
	token, err := s.verifiedToken(ctx, nil)
	if errors.Is(err, errAccountUnauthorized) || errors.Is(err, cloudsync.ErrKeyNotFound) {
		return s.RefreshAccessToken(ctx)
	}
	return token, err
}

// verifiedToken serializes first use without taking the login lock, since logout waits for sync to stop.
// The keyring survives profile restores. Only reuse a successful lookup for the exact server, email and token.
func (s *Service) verifiedToken(ctx context.Context, profile *User) (string, error) {
	if s == nil {
		return "", fmt.Errorf("account service not configured")
	}
	s.verifyMu.Lock()
	defer s.verifyMu.Unlock()
	state, err := activeAccount(ctx)
	if err != nil {
		return "", err
	}
	token, err := s.keyring.Get(ctx, accessTokenKey)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(token) == "" {
		return "", cloudsync.ErrKeyNotFound
	}
	server := s.BaseURL()
	fingerprint := sha256.Sum256([]byte(server + "\x00" + state.Email + "\x00" + token))
	if profile == nil && fingerprint == s.verifiedAccess {
		return token, nil
	}
	var resp struct {
		User User `json:"user"`
	}
	if err := s.get(ctx, "/v1/account/me", &resp, token); err != nil {
		return "", err
	}
	current, err := activeAccount(ctx)
	if err != nil {
		return "", err
	}
	if current.Email != state.Email || server != s.BaseURL() {
		return "", fmt.Errorf("account session changed")
	}
	if err := checkTokenOwner(ctx, state, resp.User); err != nil {
		return "", err
	}
	s.verifiedAccess = fingerprint
	if profile != nil {
		*profile = resp.User
	}
	return token, nil
}

// activeAccount requires a local login. A pending registration email cannot claim a stored session.
func activeAccount(ctx context.Context) (database.AccountState, error) {
	state, err := loadAccountState(ctx)
	if err == nil && (!state.LoggedIn || state.SessionExpired || strings.TrimSpace(state.Email) == "") {
		err = fmt.Errorf("no active account session")
	}
	return state, err
}

// checkTokenOwner expires only the affected profile and leaves the other account's keyring intact.
func checkTokenOwner(ctx context.Context, state database.AccountState, user User) error {
	if strings.TrimSpace(user.Email) == "" {
		return fmt.Errorf("missing account identity")
	}
	if strings.EqualFold(strings.TrimSpace(state.Email), strings.TrimSpace(user.Email)) {
		return nil
	}
	util.GetLogger().Warn(ctx, "cloud account credential owner mismatch, sign in again")
	if err := database.GetDB().Model(&database.AccountState{}).Where("id = ? AND email = ? AND logged_in = ?", accountStateID, state.Email, true).Update("session_expired", true).Error; err != nil {
		return err
	}
	return fmt.Errorf("account credential owner mismatch")
}

func (s *Service) RefreshAccessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	previous, err := activeAccount(ctx)
	if err != nil {
		return "", err
	}
	refreshToken, err := s.keyring.Get(ctx, refreshTokenKey)
	if err != nil {
		if errors.Is(err, cloudsync.ErrKeyNotFound) {
			s.MarkSessionExpired(ctx)
		}
		return "", fmt.Errorf("failed to read account refresh token: %w", err)
	}

	var resp AuthResponse
	if err := s.post(ctx, "/v1/account/refresh", map[string]string{"refresh_token": refreshToken}, &resp, ""); err != nil {
		if errors.Is(err, errAccountUnauthorized) {
			s.MarkSessionExpired(ctx)
		}
		return "", err
	}
	current, err := activeAccount(ctx)
	if err != nil {
		return "", err
	}
	if current.Email != previous.Email {
		return "", fmt.Errorf("account session changed")
	}
	if err := checkTokenOwner(ctx, current, resp.User); err != nil {
		return "", err
	}
	if strings.TrimSpace(resp.AccessToken) == "" {
		return "", fmt.Errorf("missing account access token")
	}
	if err := s.saveRefreshedTokens(ctx, resp, refreshToken); err != nil {
		return "", fmt.Errorf("failed to save refreshed account tokens: %w", err)
	}
	if err := s.saveState(ctx, resp.User, current.SyncEnabled, false); err != nil {
		return "", err
	}
	return resp.AccessToken, nil
}

func (s *Service) saveTokens(ctx context.Context, resp AuthResponse) error {
	if err := s.keyring.Set(ctx, accessTokenKey, resp.AccessToken); err != nil {
		return err
	}
	if err := s.keyring.Set(ctx, refreshTokenKey, resp.RefreshToken); err != nil {
		return err
	}
	if err := s.keyring.Set(ctx, accessExpiresKey, fmt.Sprintf("%d", resp.AccessExpiresAt)); err != nil {
		return err
	}
	return s.keyring.Set(ctx, refreshExpiresKey, fmt.Sprintf("%d", resp.RefreshExpiresAt))
}

// saveRefreshedTokens avoids rewriting stable refresh tokens while still accepting older servers that rotate them.
func (s *Service) saveRefreshedTokens(ctx context.Context, resp AuthResponse, currentRefreshToken string) error {
	if err := s.keyring.Set(ctx, accessTokenKey, resp.AccessToken); err != nil {
		return err
	}
	if resp.RefreshToken != "" && resp.RefreshToken != currentRefreshToken {
		if err := s.keyring.Set(ctx, refreshTokenKey, resp.RefreshToken); err != nil {
			return err
		}
		if err := s.keyring.Set(ctx, refreshExpiresKey, fmt.Sprintf("%d", resp.RefreshExpiresAt)); err != nil {
			return err
		}
	}
	return s.keyring.Set(ctx, accessExpiresKey, fmt.Sprintf("%d", resp.AccessExpiresAt))
}

func (s *Service) clearTokens(ctx context.Context) error {
	return clearCredentials(ctx, s.keyring)
}

// ClearKeyringCredentials removes persisted account tokens from the default OS keyring.
func ClearKeyringCredentials(ctx context.Context) error {
	return clearCredentials(ctx, cloudsync.NewOSKeyringStore(keyringService))
}

// clearCredentials attempts every entry even when one of the deletions fails.
func clearCredentials(ctx context.Context, store cloudsync.KeyringStore) error {
	var errs []error
	for _, key := range []string{accessTokenKey, refreshTokenKey, accessExpiresKey, refreshExpiresKey} {
		if err := store.Delete(ctx, key); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) saveState(ctx context.Context, user User, syncEnabled bool, sessionExpired bool) error {
	entitlementJSON := ""
	if user.Entitlement != nil {
		if encoded, err := json.Marshal(user.Entitlement); err == nil {
			entitlementJSON = string(encoded)
		}
	}
	// Older servers do not send auto_sync_allowed; derive it from the plan so they keep working.
	autoSyncAllowed := user.AutoSyncAllowed
	if user.Entitlement == nil {
		autoSyncAllowed = normalizeSyncPlan(user.Plan) == "pro"
	}
	if err := saveAccountState(ctx, database.AccountState{
		ID:              accountStateID,
		LoggedIn:        true,
		Email:           user.Email,
		SyncEligible:    user.SyncEligible,
		SyncPlan:        normalizeSyncPlan(user.Plan),
		SyncDeviceLimit: limitValue(user.SyncLimits.DeviceLimit),
		DeviceCount:     user.DeviceCount,
		SyncEnabled:     syncEnabled,
		SessionExpired:  sessionExpired,
		AutoSyncAllowed: autoSyncAllowed,
		EntitlementJSON: entitlementJSON,
	}); err != nil {
		return err
	}
	s.notifyStateChanged(ctx)
	return nil
}

// clearEntitlementState drops cached plan data when the account is signed out or switched.
func clearEntitlementState(state *database.AccountState) {
	state.SyncEligible = false
	state.SyncPlan = ""
	state.SyncDeviceLimit = 0
	state.DeviceCount = 0
	state.AutoSyncAllowed = false
	state.EntitlementJSON = ""
}

// entitlementFromState restores the cached entitlement, returning nil when none was stored.
func entitlementFromState(state database.AccountState) *Entitlement {
	if strings.TrimSpace(state.EntitlementJSON) == "" {
		return nil
	}
	var entitlement Entitlement
	if err := json.Unmarshal([]byte(state.EntitlementJSON), &entitlement); err != nil {
		return nil
	}
	return &entitlement
}

func (s *Service) loadState(ctx context.Context) database.AccountState {
	state, err := loadAccountState(ctx)
	if err != nil {
		util.GetLogger().Warn(ctx, "failed to load account state: "+diagnostic.ErrorKind(err))
		return database.AccountState{ID: accountStateID}
	}
	return state
}

func (s *Service) post(ctx context.Context, path string, body any, target any, accessToken string) error {
	return s.postWithHeaders(ctx, path, body, target, accessToken, nil)
}

func (s *Service) postWithHeaders(ctx context.Context, path string, body any, target any, accessToken string, headers map[string]string) error {
	envelope, err := s.postEnvelopeWithHeaders(ctx, path, body, accessToken, headers)
	if err != nil {
		return err
	}
	if target == nil {
		return nil
	}
	return decodeEnvelopeData(envelope, target)
}

func (s *Service) postAuthenticated(ctx context.Context, path string, body any, target any) error {
	return s.postAuthenticatedWithHeaders(ctx, path, body, target, nil)
}

// postAuthenticatedWithHeaders is postAuthenticated plus extra request headers (for example the device id).
func (s *Service) postAuthenticatedWithHeaders(ctx context.Context, path string, body any, target any, headers map[string]string) error {
	token, err := s.AccessToken(ctx)
	if err != nil {
		return err
	}
	err = s.postWithHeaders(ctx, path, body, target, token, headers)
	if !errors.Is(err, errAccountUnauthorized) {
		return err
	}
	token, refreshErr := s.RefreshAccessToken(ctx)
	if refreshErr != nil {
		return refreshErr
	}
	return s.postWithHeaders(ctx, path, body, target, token, headers)
}

func (s *Service) get(ctx context.Context, path string, target any, accessToken string) error {
	if network.IsOffline() {
		return network.ErrOffline
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL()+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	envelope, err := s.doEnvelopeRequest(ctx, req)
	if err != nil {
		return err
	}
	return decodeEnvelopeData(envelope, target)
}

func (s *Service) postEnvelope(ctx context.Context, path string, body any, accessToken string) (responseEnvelope, error) {
	return s.postEnvelopeWithHeaders(ctx, path, body, accessToken, nil)
}

func (s *Service) postEnvelopeWithHeaders(ctx context.Context, path string, body any, accessToken string, headers map[string]string) (responseEnvelope, error) {
	if network.IsOffline() {
		return responseEnvelope{}, network.ErrOffline
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return responseEnvelope{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL()+path, bytes.NewReader(payload))
	if err != nil {
		return responseEnvelope{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	return s.doEnvelopeRequest(ctx, req)
}

func (s *Service) doEnvelopeRequest(ctx context.Context, req *http.Request) (responseEnvelope, error) {
	req.Header.Set("X-Wox-Billing-Schema", billingSchemaVersion)
	if version := s.AppVersion(); version != "" {
		req.Header.Set("X-Wox-App-Version", version)
	}
	if req.Header.Get("Accept-Language") == "" {
		if lang := s.Lang(); lang != "" {
			req.Header.Set("Accept-Language", lang)
		}
	}
	baseClient := util.GetHTTPClient(ctx)
	client := *baseClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if client.Timeout == 0 {
		client.Timeout = 30 * time.Second
	}
	resp, err := client.Do(req)
	if err != nil {
		return responseEnvelope{}, err
	}
	defer resp.Body.Close()

	const maxAccountResponseBytes = 1 << 20
	responsePayload, err := io.ReadAll(io.LimitReader(resp.Body, maxAccountResponseBytes+1))
	if err != nil {
		return responseEnvelope{}, err
	}
	if len(responsePayload) > maxAccountResponseBytes {
		return responseEnvelope{}, fmt.Errorf("account response exceeded %d bytes", maxAccountResponseBytes)
	}

	var envelope responseEnvelope
	envelopeErr := json.Unmarshal(responsePayload, &envelope)
	if resp.StatusCode >= 400 {
		if envelopeErr == nil && envelope.Code != "" {
			if envelope.Code == "unauthorized" {
				return responseEnvelope{}, errAccountUnauthorized
			}
			if envelope.Message != "" {
				return responseEnvelope{}, errors.New(envelope.Message)
			}
			return responseEnvelope{}, errors.New(envelope.Code)
		}
		if resp.StatusCode == http.StatusUnauthorized {
			return responseEnvelope{}, errAccountUnauthorized
		}
		return responseEnvelope{}, fmt.Errorf("account request failed (%d)", resp.StatusCode)
	}
	if envelopeErr == nil && envelope.Code != "" {
		return envelope, nil
	}
	return responseEnvelope{Status: resp.StatusCode, Code: "ok", Message: "OK", Data: responsePayload}, nil
}

func decodeEnvelopeData(envelope responseEnvelope, target any) error {
	if target == nil || len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return nil
	}
	return json.Unmarshal(envelope.Data, target)
}

func (s *Service) actionResultFromEnvelope(ctx context.Context, envelope responseEnvelope) (ActionResult, error) {
	result := ActionResult{Code: envelope.Code, Message: envelope.Message}
	if envelope.Code != "need_verify_email" {
		return result, nil
	}
	var data emailVerificationRequired
	if err := decodeEnvelopeData(envelope, &data); err != nil {
		return ActionResult{}, err
	}
	result.Email = data.Email
	result.ExpiresAt = data.ExpiresAt
	return result, s.savePendingEmail(ctx, data.Email)
}

func (s *Service) savePendingEmail(ctx context.Context, email string) error {
	state := s.loadState(ctx)
	if state.LoggedIn {
		return nil
	}
	state.LoggedIn = false
	state.Email = email
	clearEntitlementState(&state)
	state.SyncEnabled = false
	state.SessionExpired = false
	if err := saveAccountState(ctx, state); err != nil {
		return err
	}
	s.notifyStateChanged(ctx)
	return nil
}

func normalizeSyncPlan(plan string) string {
	if strings.TrimSpace(plan) == "pro" {
		return "pro"
	}
	return "free"
}

func limitValue(limit *int) int {
	if limit == nil || *limit < 0 {
		return 0
	}
	return *limit
}

func statusLimitsFromState(state database.AccountState) StatusLimits {
	return StatusLimits{
		DeviceLimit: stateLimitPointer(state.SyncDeviceLimit),
	}
}

func stateLimitPointer(value int) *int {
	if value <= 0 {
		return nil
	}
	return &value
}

func loadAccountState(ctx context.Context) (database.AccountState, error) {
	db := database.GetDB()
	if db == nil {
		return database.AccountState{}, fmt.Errorf("database not initialized")
	}
	var state database.AccountState
	err := db.First(&state, accountStateID).Error
	if err == nil {
		return state, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return database.AccountState{}, err
	}
	state = database.AccountState{ID: accountStateID}
	if err := db.Create(&state).Error; err != nil {
		return database.AccountState{}, err
	}
	return state, nil
}

func saveAccountState(ctx context.Context, state database.AccountState) error {
	db := database.GetDB()
	if db == nil {
		return fmt.Errorf("database not initialized")
	}
	state.ID = accountStateID
	state.UpdatedAt = util.GetSystemTimestamp()
	return db.Save(&state).Error
}

func TokenFingerprint(token string) string {
	sum := sha256.Sum256([]byte(token))
	return fmt.Sprintf("%x", sum[:8])
}
