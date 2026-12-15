package cloudsync

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"wox/database"

	"golang.org/x/crypto/argon2"
)

const (
	defaultKeyringService = "wox.cloudsync"
	keyringKeyDEK         = "dek"
)

// RecordFormat is fixed for the entire lifetime of a DEK. Zero is the original wire protocol.
type RecordFormat byte

const (
	RecordLegacy        RecordFormat = 0
	RecordAuthenticated RecordFormat = 2
)

type CloudSyncKeyStatus struct {
	SupportsAuthenticatedRecords bool `json:"supports_authenticated_records,omitempty"`
	Available                    bool `json:"available"`
	Version                      int  `json:"version"`
}

type KeyManager struct {
	accountID      func(context.Context) string
	mu             sync.Mutex
	keyring        KeyringStore
	keyClient      CloudSyncKeyClient
	deviceProvider CloudSyncDeviceProvider
	kdfDefaults    CloudSyncKDF
	onKeyReset     func(ctx context.Context, newGeneration int)
}

type KeyManagerConfig struct {
	AccountID      func(context.Context) string
	Keyring        KeyringStore
	KeyClient      CloudSyncKeyClient
	DeviceProvider CloudSyncDeviceProvider
	KDFDefaults    CloudSyncKDF
	OnKeyReset     func(ctx context.Context, newGeneration int)
}

func NewKeyManager(config KeyManagerConfig) *KeyManager {
	kdf := config.KDFDefaults
	if kdf.Alg == "" {
		kdf = CloudSyncKDF{
			Alg:         "argon2id",
			Version:     19,
			Iter:        3,
			MemKiB:      65536,
			Parallelism: 2,
			HashLen:     32,
		}
	}

	keyring := config.Keyring
	if keyring == nil {
		keyring = NewOSKeyringStore(defaultKeyringService)
	}

	return &KeyManager{
		accountID:      config.AccountID,
		keyring:        keyring,
		keyClient:      config.KeyClient,
		deviceProvider: config.DeviceProvider,
		kdfDefaults:    kdf,
		onKeyReset:     config.OnKeyReset,
	}
}

func (m *KeyManager) GetLatestKey(ctx context.Context) ([]byte, int, error) {
	material, err := m.loadMaterial(ctx)
	if err != nil {
		return nil, 0, err
	}
	dek, err := base64.StdEncoding.DecodeString(material.DEK)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to decode dek: %w", err)
	}
	return dek, material.Version, nil
}

func (m *KeyManager) GetKey(ctx context.Context, version int) ([]byte, error) {
	dek, currentVersion, err := m.GetLatestKey(ctx)
	if err != nil {
		return nil, err
	}
	if version != currentVersion {
		return nil, fmt.Errorf("cloud sync key version %d not found", version)
	}
	return dek, nil
}

func (m *KeyManager) GetStatus(ctx context.Context) CloudSyncKeyStatus {
	material, err := m.loadMaterial(ctx)
	if err != nil {
		return CloudSyncKeyStatus{Available: false}
	}
	return CloudSyncKeyStatus{Available: true, Version: material.Version}
}

// ClearLocalKey removes the cached data encryption key for the signed-out account.
func (m *KeyManager) ClearLocalKey(ctx context.Context) error {
	if m == nil || m.keyring == nil {
		return nil
	}
	if !m.mu.TryLock() {
		return fmt.Errorf("cloud sync key operation in progress")
	}
	defer m.mu.Unlock()
	return m.keyring.Delete(ctx, keyringKeyDEK)
}

// ClearDefaultKeyringKey removes the default DEK entry from the OS keyring.
func ClearDefaultKeyringKey(ctx context.Context) error {
	return NewOSKeyringStore(defaultKeyringService).Delete(ctx, keyringKeyDEK)
}

// RemoteStatus checks whether the signed-in account already has a sync key on the server.
func (m *KeyManager) RemoteStatus(ctx context.Context) (CloudSyncKeyStatus, error) {
	if m.keyClient == nil {
		return CloudSyncKeyStatus{}, fmt.Errorf("cloud sync key client not configured")
	}
	return m.keyClient.Status(ctx)
}

// InitWithRecoveryCode preserves the original format for callers without a capability handshake.
func (m *KeyManager) InitWithRecoveryCode(ctx context.Context, recoveryCode string, deviceName string) (*CloudSyncKeyInitResponse, error) {
	return m.InitWithRecordFormat(ctx, recoveryCode, deviceName, RecordLegacy)
}

// InitWithRecordFormat applies only to a new key, never to an existing cloud dataset.
func (m *KeyManager) InitWithRecordFormat(ctx context.Context, recoveryCode string, deviceName string, format RecordFormat) (*CloudSyncKeyInitResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.keyClient == nil {
		return nil, fmt.Errorf("cloud sync key client not configured")
	}

	deviceID, err := m.resolveDeviceID(ctx)
	if err != nil {
		return nil, err
	}

	if deviceName == "" {
		deviceName = resolveDeviceName()
	}

	dek := make([]byte, 32)
	defer clear(dek)
	if _, err := rand.Read(dek); err != nil {
		return nil, fmt.Errorf("failed to generate dek: %w", err)
	}

	kdf := m.kdfDefaults
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("failed to generate salt: %w", err)
	}
	kdf.Salt = base64.StdEncoding.EncodeToString(salt)

	kek, err := deriveKEK(recoveryCode, kdf)
	if err != nil {
		return nil, err
	}
	defer clear(kek)

	// Authenticate the format inside the wrapped key. A record cannot select a weaker verifier.
	if format != RecordLegacy && format != RecordAuthenticated {
		return nil, fmt.Errorf("unsupported cloud record format")
	}
	wrapped := dek
	if format == RecordAuthenticated {
		wrapped = append([]byte{byte(format)}, dek...)
		defer clear(wrapped)
	}
	encryptedDEK, err := encryptWithKey(kek, wrapped)
	if err != nil {
		return nil, err
	}

	resp, err := m.keyClient.InitKey(ctx, CloudSyncKeyInitRequest{
		DeviceID:     deviceID,
		DeviceName:   deviceName,
		RecordFormat: format,
		KDF:          kdf,
		EncryptedDEK: encryptedDEK,
		KeyVersion:   1,
	})
	if err != nil {
		return nil, err
	}

	if normalizeRecordFormat(resp.RecordFormat) != normalizeRecordFormat(format) {
		return nil, fmt.Errorf("server did not confirm the requested sync format")
	}
	version := resp.KeyVersion
	if version == 0 {
		version = 1
	}
	if err := m.saveMaterial(ctx, keyMaterial{Format: format, Version: version, DEK: base64.StdEncoding.EncodeToString(dek)}); err != nil {
		return nil, err
	}

	m.markBootstrapped(ctx)
	return resp, nil
}

func (m *KeyManager) FetchWithRecoveryCode(ctx context.Context, recoveryCode string) (*CloudSyncKeyFetchResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.keyClient == nil {
		return nil, fmt.Errorf("cloud sync key client not configured")
	}

	deviceID, err := m.resolveDeviceID(ctx)
	if err != nil {
		return nil, err
	}

	resp, err := m.keyClient.FetchKey(ctx, CloudSyncKeyFetchRequest{DeviceID: deviceID})
	if err != nil {
		return nil, err
	}

	kek, err := deriveKEK(recoveryCode, resp.KDF)
	if err != nil {
		return nil, err
	}
	defer clear(kek)

	dek, err := decryptWithKey(kek, resp.EncryptedDEK)
	if err != nil {
		return nil, err
	}
	defer clear(dek)
	format := RecordLegacy
	if len(dek) == 33 && RecordFormat(dek[0]) == RecordAuthenticated {
		format = RecordAuthenticated
		dek = dek[1:]
	}
	if normalizeRecordFormat(resp.RecordFormat) != format {
		return nil, fmt.Errorf("sync key format does not match the wrapped key")
	}
	if len(dek) != 32 {
		return nil, fmt.Errorf("invalid decrypted dek length: %d", len(dek))
	}

	if err := m.saveMaterial(ctx, keyMaterial{Format: format, Version: resp.KeyVersion, DEK: base64.StdEncoding.EncodeToString(dek)}); err != nil {
		return nil, err
	}

	m.markBootstrapped(ctx)
	return resp, nil
}

func (m *KeyManager) PrepareReset(ctx context.Context) (*CloudSyncKeyResetPrepareResponse, error) {
	if m.keyClient == nil {
		return nil, fmt.Errorf("cloud sync key client not configured")
	}
	return m.keyClient.PrepareKeyReset(ctx)
}

func (m *KeyManager) Reset(ctx context.Context, resetToken string) (*CloudSyncKeyResetResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.keyClient == nil {
		return nil, fmt.Errorf("cloud sync key client not configured")
	}
	resp, err := m.keyClient.ResetKey(ctx, CloudSyncKeyResetRequest{
		ResetToken: resetToken,
		Confirm:    true,
	})
	if err != nil {
		return nil, err
	}

	if err := m.keyring.Delete(ctx, keyringKeyDEK); err != nil {
		return nil, err
	}
	if m.onKeyReset != nil {
		m.onKeyReset(ctx, resp.SyncGeneration)
	}
	return resp, ResetCloudSyncState(ctx)
}

func (m *KeyManager) resolveDeviceID(ctx context.Context) (string, error) {
	if m.deviceProvider == nil {
		return "", fmt.Errorf("cloud sync device provider not configured")
	}
	return m.deviceProvider.DeviceID(ctx)
}

func (m *KeyManager) loadMaterial(ctx context.Context) (keyMaterial, error) {
	if m.keyring == nil {
		return keyMaterial{}, fmt.Errorf("keyring not configured")
	}
	raw, err := m.keyring.Get(ctx, keyringKeyDEK)
	if err != nil {
		return keyMaterial{}, err
	}
	var material keyMaterial
	if err := json.Unmarshal([]byte(raw), &material); err != nil {
		return keyMaterial{}, fmt.Errorf("failed to decode key material: %w", err)
	}
	if material.Owner != "" && (m.accountID == nil || material.Owner != m.accountID(ctx)) {
		return keyMaterial{}, fmt.Errorf("cloud sync key belongs to a different account")
	}
	return material, nil
}

func (m *KeyManager) saveMaterial(ctx context.Context, material keyMaterial) error {
	if m.keyring == nil {
		return fmt.Errorf("keyring not configured")
	}
	if m.accountID != nil {
		material.Owner = m.accountID(ctx)
		if material.Owner == "" {
			return fmt.Errorf("cloud sync account is unavailable")
		}
	}
	payload, err := json.Marshal(material)
	if err != nil {
		return fmt.Errorf("failed to encode key material: %w", err)
	}
	if previous, err := m.loadMaterial(ctx); err == nil && (previous.Version != material.Version || previous.DEK != material.DEK) {
		if err := resetSyncProgress(ctx, false); err != nil {
			return err
		}
	}
	return m.keyring.Set(ctx, keyringKeyDEK, string(payload))
}

func (m *KeyManager) markBootstrapped(ctx context.Context) {
	_, _ = UpdateCloudSyncState(ctx, func(state *database.CloudSyncState) {
		state.Bootstrapped = true
	})
}

// normalizeRecordFormat maps legacy wire/persisted value 1 onto RecordLegacy.
func normalizeRecordFormat(format RecordFormat) RecordFormat {
	if format == 1 {
		return RecordLegacy
	}
	return format
}

// RecordFormat returns the protocol pinned in the local keyring, including legacy entries.
func (m *KeyManager) RecordFormat(ctx context.Context) (RecordFormat, error) {
	material, err := m.loadMaterial(ctx)
	if err != nil {
		return RecordLegacy, err
	}
	format := normalizeRecordFormat(material.Format)
	if format != RecordLegacy && format != RecordAuthenticated {
		return RecordLegacy, fmt.Errorf("unsupported cloud record format")
	}
	return format, nil
}

type keyMaterial struct {
	Owner   string       `json:"owner,omitempty"`
	Format  RecordFormat `json:"format,omitempty"`
	Version int          `json:"version"`
	DEK     string       `json:"dek"`
}

func validateCloudSyncKDF(kdf CloudSyncKDF) ([]byte, error) {
	if strings.ToLower(kdf.Alg) != "argon2id" {
		return nil, fmt.Errorf("unsupported kdf: %s", kdf.Alg)
	}
	if kdf.Version != 0 && kdf.Version != argon2.Version {
		return nil, fmt.Errorf("unsupported kdf version: %d", kdf.Version)
	}
	salt, err := base64.StdEncoding.DecodeString(kdf.Salt)
	if err != nil {
		return nil, fmt.Errorf("invalid kdf salt: %w", err)
	}
	if len(salt) < 16 || len(salt) > 64 {
		return nil, fmt.Errorf("invalid kdf salt length: %d", len(salt))
	}
	if kdf.Iter < 1 || kdf.Iter > 10 {
		return nil, fmt.Errorf("invalid kdf iterations: %d", kdf.Iter)
	}
	if kdf.MemKiB < 16384 || kdf.MemKiB > 524288 {
		return nil, fmt.Errorf("invalid kdf memory: %d KiB", kdf.MemKiB)
	}
	if kdf.Parallelism < 1 || kdf.Parallelism > 16 {
		return nil, fmt.Errorf("invalid kdf parallelism: %d", kdf.Parallelism)
	}
	if kdf.HashLen != 32 {
		return nil, fmt.Errorf("invalid kdf hash length: %d", kdf.HashLen)
	}
	return salt, nil
}

func deriveKEK(recoveryCode string, kdf CloudSyncKDF) ([]byte, error) {
	salt, err := validateCloudSyncKDF(kdf)
	if err != nil {
		return nil, err
	}
	code := NormalizeRecoveryCode(recoveryCode)
	if code == "" {
		return nil, fmt.Errorf("recovery code is empty")
	}
	key := argon2.IDKey([]byte(code), salt, uint32(kdf.Iter), uint32(kdf.MemKiB), uint8(kdf.Parallelism), uint32(kdf.HashLen))
	return key, nil
}

func encryptWithKey(key []byte, plaintext []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)
	payload := append(nonce, ciphertext...)
	return base64.StdEncoding.EncodeToString(payload), nil
}

func decryptWithKey(key []byte, payload string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to decode encrypted dek: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, fmt.Errorf("encrypted dek payload too short")
	}
	nonce := raw[:gcm.NonceSize()]
	ciphertext := raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt dek: %w", err)
	}
	return plaintext, nil
}

func resolveDeviceName() string {
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "wox-device"
}
