package cloudsync

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/crypto/hkdf"
)

const (
	BlobFormatVersion    uint16 = 1
	BlobChunkSize        uint32 = 512 * 1024
	BlobHeaderBytes             = 32
	BlobDefaultMaxRawLen int64  = 16 * 1024 * 1024
)

var blobFormatMagic = [4]byte{'W', 'O', 'X', 'B'}

// BlobCompression identifies the lossless compression applied before encryption.
type BlobCompression string

const (
	BlobCompressionNone BlobCompression = "none"
	BlobCompressionZstd BlobCompression = "zstd"
)

// BlobInnerMeta is stored encrypted inside the blob payload so compression and file metadata remain hidden from the server.
type BlobInnerMeta struct {
	Compression BlobCompression `json:"compression"`
	Mime        string          `json:"mime,omitempty"`
	Filename    string          `json:"filename,omitempty"`
}

// WrappedDekEnvelope matches the JSON envelope stored on wox-blob.
type WrappedDekEnvelope struct {
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

var precompressedExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true,
	".zip": true, ".gz": true, ".zst": true, ".7z": true, ".rar": true,
	".mp4": true, ".mov": true, ".mp3": true, ".m4a": true, ".ogg": true,
	".docx": true, ".xlsx": true, ".pptx": true, ".pdf": true,
}

func isAlreadyCompressed(raw []byte, mime string, filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	if precompressedExtensions[ext] {
		return true
	}
	lowerMime := strings.ToLower(strings.TrimSpace(mime))
	if strings.HasPrefix(lowerMime, "image/png") ||
		strings.HasPrefix(lowerMime, "image/jpeg") ||
		strings.HasPrefix(lowerMime, "image/webp") ||
		strings.HasPrefix(lowerMime, "image/gif") ||
		strings.HasPrefix(lowerMime, "video/") ||
		strings.HasPrefix(lowerMime, "audio/") ||
		lowerMime == "application/zip" ||
		lowerMime == "application/gzip" ||
		lowerMime == "application/zstd" ||
		lowerMime == "application/pdf" {
		return true
	}
	// Magic bytes check for PNG, JPEG, ZIP, GZIP, ZSTD
	if len(raw) >= 4 {
		if bytes.HasPrefix(raw, []byte{0x89, 0x50, 0x4E, 0x47}) ||
			bytes.HasPrefix(raw, []byte{0xFF, 0xD8, 0xFF}) ||
			bytes.HasPrefix(raw, []byte{0x50, 0x4B, 0x03, 0x04}) ||
			bytes.HasPrefix(raw, []byte{0x1F, 0x8B}) ||
			bytes.HasPrefix(raw, []byte{0x28, 0xB5, 0x2F, 0xFD}) {
			return true
		}
	}
	return false
}

// CompressBlobBody applies zstd only when the input is not already compressed and shrinks by at least 10%.
func CompressBlobBody(raw []byte, mime string, filename string) ([]byte, BlobCompression, error) {
	if len(raw) < 64 || isAlreadyCompressed(raw, mime, filename) {
		return raw, BlobCompressionNone, nil
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		return nil, "", err
	}
	defer enc.Close()

	compressed := enc.EncodeAll(raw, make([]byte, 0, len(raw)/2))
	// Only keep compressed stream when saving >= 10%.
	if len(compressed)*10 >= len(raw)*9 {
		return raw, BlobCompressionNone, nil
	}
	return compressed, BlobCompressionZstd, nil
}

// DecompressBlobBody reverses CompressBlobBody while enforcing maxOutBytes against zip bombs.
func DecompressBlobBody(data []byte, compression BlobCompression, maxOutBytes int64) ([]byte, error) {
	if maxOutBytes <= 0 {
		maxOutBytes = BlobDefaultMaxRawLen
	}
	if compression == "" || compression == BlobCompressionNone {
		if int64(len(data)) > maxOutBytes {
			return nil, fmt.Errorf("blob body exceeds max allowed size %d", maxOutBytes)
		}
		return data, nil
	}
	if compression != BlobCompressionZstd {
		return nil, fmt.Errorf("unsupported blob compression %q", compression)
	}

	dec, err := zstd.NewReader(bytes.NewReader(data), zstd.WithDecoderMaxMemory(uint64(maxOutBytes)))
	if err != nil {
		return nil, err
	}
	defer dec.Close()

	limited := io.LimitReader(dec, maxOutBytes+1)
	out, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(out)) > maxOutBytes {
		return nil, fmt.Errorf("decompressed blob exceeds max allowed size %d", maxOutBytes)
	}
	return out, nil
}

// ComputeBlobContentTag derives a per-account keyed HMAC-SHA256 over SHA-256(rawPlaintext).
func ComputeBlobContentTag(masterKey []byte, rawPlaintext []byte) ([]byte, error) {
	if len(masterKey) != 32 {
		return nil, fmt.Errorf("invalid master key length: %d", len(masterKey))
	}
	reader := hkdf.New(sha256.New, masterKey, nil, []byte("wox-blob-dedup-v1"))
	dedupKey := make([]byte, 32)
	if _, err := io.ReadFull(reader, dedupKey); err != nil {
		return nil, err
	}
	sha := sha256.Sum256(rawPlaintext)
	mac := hmac.New(sha256.New, dedupKey)
	mac.Write(sha[:])
	return mac.Sum(nil), nil
}

func buildBlobChunkAAD(syncGeneration int, blobID string, chunkIndex uint32, isFinal bool, header32B []byte) []byte {
	finalFlag := "0"
	if isFinal {
		finalFlag = "1"
	}
	prefix := fmt.Sprintf("wox-blob-chunk-v1|%d|%s|%d|%s|", syncGeneration, blobID, chunkIndex, finalFlag)
	aad := make([]byte, len(prefix)+len(header32B))
	copy(aad, prefix)
	copy(aad[len(prefix):], header32B)
	return aad
}

func buildWrappedDekAAD(syncGeneration int, blobID string, keyVersion int) []byte {
	return []byte(fmt.Sprintf("wox-blob-dek-v1|%d|%s|%d", syncGeneration, blobID, keyVersion))
}

// EncryptBlobV1Options configures deterministic or random encryption for blob_format = 1.
type EncryptBlobV1Options struct {
	MasterKey      []byte
	KeyVersion     int
	SyncGeneration int
	BlobID         string
	Meta           BlobInnerMeta
	BodyBytes      []byte
	ChunkSize      uint32
	// Optional deterministic overrides for cross-language vector verification.
	DEK         []byte
	NoncePrefix []byte
	WrapNonce   []byte
}

// EncryptBlobV1Result holds the encrypted wire payload and wrapped DEK envelope.
type EncryptBlobV1Result struct {
	WireBytes  []byte
	WrappedDek string
	ContentTag []byte
}

// EncryptBlobV1 encrypts meta + bodyBytes into a chunked AES-256-GCM wire stream and wraps the per-file DEK.
func EncryptBlobV1(opts EncryptBlobV1Options) (EncryptBlobV1Result, error) {
	if len(opts.MasterKey) != 32 {
		return EncryptBlobV1Result{}, fmt.Errorf("invalid master key length: %d", len(opts.MasterKey))
	}
	chunkSize := opts.ChunkSize
	if chunkSize == 0 {
		chunkSize = BlobChunkSize
	}

	dek := opts.DEK
	if len(dek) == 0 {
		dek = make([]byte, 32)
		if _, err := io.ReadFull(rand.Reader, dek); err != nil {
			return EncryptBlobV1Result{}, err
		}
	}
	if len(dek) != 32 {
		return EncryptBlobV1Result{}, fmt.Errorf("invalid dek length: %d", len(dek))
	}

	noncePrefix := opts.NoncePrefix
	if len(noncePrefix) == 0 {
		noncePrefix = make([]byte, 8)
		if _, err := io.ReadFull(rand.Reader, noncePrefix); err != nil {
			return EncryptBlobV1Result{}, err
		}
	}
	if len(noncePrefix) != 8 {
		return EncryptBlobV1Result{}, fmt.Errorf("invalid nonce prefix length: %d", len(noncePrefix))
	}

	wrapNonce := opts.WrapNonce
	if len(wrapNonce) == 0 {
		wrapNonce = make([]byte, 12)
		if _, err := io.ReadFull(rand.Reader, wrapNonce); err != nil {
			return EncryptBlobV1Result{}, err
		}
	}
	if len(wrapNonce) != 12 {
		return EncryptBlobV1Result{}, fmt.Errorf("invalid wrap nonce length: %d", len(wrapNonce))
	}

	var header [BlobHeaderBytes]byte
	copy(header[0:4], blobFormatMagic[:])
	binary.BigEndian.PutUint16(header[4:6], BlobFormatVersion)
	binary.BigEndian.PutUint32(header[6:10], chunkSize)
	copy(header[10:18], noncePrefix)

	metaBytes, err := json.Marshal(opts.Meta)
	if err != nil {
		return EncryptBlobV1Result{}, err
	}
	payload := make([]byte, 4+len(metaBytes)+len(opts.BodyBytes))
	binary.BigEndian.PutUint32(payload[0:4], uint32(len(metaBytes)))
	copy(payload[4:4+len(metaBytes)], metaBytes)
	copy(payload[4+len(metaBytes):], opts.BodyBytes)

	dekBlock, err := aes.NewCipher(dek)
	if err != nil {
		return EncryptBlobV1Result{}, err
	}
	dekGCM, err := cipher.NewGCM(dekBlock)
	if err != nil {
		return EncryptBlobV1Result{}, err
	}

	var out bytes.Buffer
	out.Write(header[:])

	var chunkIndex uint32
	offset := 0
	for {
		end := offset + int(chunkSize)
		if end > len(payload) {
			end = len(payload)
		}
		slice := payload[offset:end]
		isFinal := end == len(payload)

		var nonce [12]byte
		copy(nonce[0:8], noncePrefix)
		binary.BigEndian.PutUint32(nonce[8:12], chunkIndex)

		aad := buildBlobChunkAAD(opts.SyncGeneration, opts.BlobID, chunkIndex, isFinal, header[:])
		ct := dekGCM.Seal(nil, nonce[:], slice, aad)

		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(ct)))
		out.Write(lenBuf[:])
		out.Write(ct)

		offset = end
		chunkIndex++
		if offset >= len(payload) {
			break
		}
	}

	masterBlock, err := aes.NewCipher(opts.MasterKey)
	if err != nil {
		return EncryptBlobV1Result{}, err
	}
	masterGCM, err := cipher.NewGCM(masterBlock)
	if err != nil {
		return EncryptBlobV1Result{}, err
	}
	wrappedCt := masterGCM.Seal(nil, wrapNonce, dek, buildWrappedDekAAD(opts.SyncGeneration, opts.BlobID, opts.KeyVersion))
	wrappedJSON, err := json.Marshal(WrappedDekEnvelope{
		Nonce:      base64.StdEncoding.EncodeToString(wrapNonce),
		Ciphertext: base64.StdEncoding.EncodeToString(wrappedCt),
	})
	if err != nil {
		return EncryptBlobV1Result{}, err
	}

	contentTag, err := ComputeBlobContentTag(opts.MasterKey, opts.BodyBytes)
	if err != nil {
		return EncryptBlobV1Result{}, err
	}

	return EncryptBlobV1Result{
		WireBytes:  out.Bytes(),
		WrappedDek: string(wrappedJSON),
		ContentTag: contentTag,
	}, nil
}

// DecryptBlobV1 verifies and decrypts a blob_format = 1 wire stream.
func DecryptBlobV1(masterKey []byte, keyVersion int, syncGeneration int, blobID string, wrappedDekJSON string, wireBytes []byte) (BlobInnerMeta, []byte, error) {
	if len(masterKey) != 32 {
		return BlobInnerMeta{}, nil, fmt.Errorf("invalid master key length: %d", len(masterKey))
	}
	if len(wireBytes) < BlobHeaderBytes {
		return BlobInnerMeta{}, nil, errors.New("truncated blob header")
	}
	header := wireBytes[:BlobHeaderBytes]
	if !bytes.Equal(header[0:4], blobFormatMagic[:]) {
		return BlobInnerMeta{}, nil, errors.New("invalid blob magic")
	}
	version := binary.BigEndian.Uint16(header[4:6])
	if version != BlobFormatVersion {
		return BlobInnerMeta{}, nil, fmt.Errorf("unsupported blob version %d", version)
	}
	noncePrefix := header[10:18]

	var envelope WrappedDekEnvelope
	if err := json.Unmarshal([]byte(wrappedDekJSON), &envelope); err != nil {
		return BlobInnerMeta{}, nil, err
	}
	wrapNonce, err := base64.StdEncoding.DecodeString(envelope.Nonce)
	if err != nil {
		return BlobInnerMeta{}, nil, err
	}
	wrappedCt, err := base64.StdEncoding.DecodeString(envelope.Ciphertext)
	if err != nil {
		return BlobInnerMeta{}, nil, err
	}

	masterBlock, err := aes.NewCipher(masterKey)
	if err != nil {
		return BlobInnerMeta{}, nil, err
	}
	masterGCM, err := cipher.NewGCM(masterBlock)
	if err != nil {
		return BlobInnerMeta{}, nil, err
	}
	if len(wrapNonce) != masterGCM.NonceSize() {
		return BlobInnerMeta{}, nil, fmt.Errorf("invalid wrap nonce length: %d", len(wrapNonce))
	}
	dek, err := masterGCM.Open(nil, wrapNonce, wrappedCt, buildWrappedDekAAD(syncGeneration, blobID, keyVersion))
	if err != nil {
		return BlobInnerMeta{}, nil, fmt.Errorf("failed to unwrap blob dek: %w", err)
	}

	dekBlock, err := aes.NewCipher(dek)
	if err != nil {
		return BlobInnerMeta{}, nil, err
	}
	dekGCM, err := cipher.NewGCM(dekBlock)
	if err != nil {
		return BlobInnerMeta{}, nil, err
	}

	offset := BlobHeaderBytes
	if offset >= len(wireBytes) {
		return BlobInnerMeta{}, nil, errors.New("missing blob chunks")
	}

	var plain bytes.Buffer
	var chunkIndex uint32
	for offset < len(wireBytes) {
		if offset+4 > len(wireBytes) {
			return BlobInnerMeta{}, nil, errors.New("truncated blob chunk length")
		}
		ctLen := int(binary.BigEndian.Uint32(wireBytes[offset : offset+4]))
		offset += 4
		if ctLen < dekGCM.Overhead() || offset+ctLen > len(wireBytes) {
			return BlobInnerMeta{}, nil, errors.New("truncated blob chunk payload")
		}
		ct := wireBytes[offset : offset+ctLen]
		offset += ctLen
		isFinal := offset == len(wireBytes)

		var nonce [12]byte
		copy(nonce[0:8], noncePrefix)
		binary.BigEndian.PutUint32(nonce[8:12], chunkIndex)

		aad := buildBlobChunkAAD(syncGeneration, blobID, chunkIndex, isFinal, header)
		pt, err := dekGCM.Open(nil, nonce[:], ct, aad)
		if err != nil {
			return BlobInnerMeta{}, nil, fmt.Errorf("failed to decrypt chunk %d: %w", chunkIndex, err)
		}
		plain.Write(pt)
		chunkIndex++
	}

	full := plain.Bytes()
	if len(full) < 4 {
		return BlobInnerMeta{}, nil, errors.New("truncated inner meta length")
	}
	metaLen := int(binary.BigEndian.Uint32(full[0:4]))
	if 4+metaLen > len(full) {
		return BlobInnerMeta{}, nil, errors.New("truncated inner meta")
	}
	var meta BlobInnerMeta
	if err := json.Unmarshal(full[4:4+metaLen], &meta); err != nil {
		return BlobInnerMeta{}, nil, err
	}
	return meta, full[4+metaLen:], nil
}
