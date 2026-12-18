package cloudsync

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

type blobVectorFile struct {
	FormatVersion int `json:"format_version"`
	ChunkSize     int `json:"chunk_size"`
	Vectors       []struct {
		Name           string        `json:"name"`
		MasterKeyHex   string        `json:"master_key_hex"`
		KeyVersion     int           `json:"key_version"`
		SyncGeneration int           `json:"sync_generation"`
		BlobID         string        `json:"blob_id"`
		DekHex         string        `json:"dek_hex"`
		NoncePrefixHex string        `json:"nonce_prefix_hex"`
		WrapNonceHex   string        `json:"wrap_nonce_hex"`
		Meta           BlobInnerMeta `json:"meta"`
		BodyB64        string        `json:"body_b64"`
		WrappedDek     string        `json:"wrapped_dek"`
		ContentTagHex  string        `json:"content_tag_hex"`
		WireB64        string        `json:"wire_b64"`
	} `json:"vectors"`
}

func TestBlobFormatV1CrossLanguageVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "blob_format_v1_vectors.json"))
	require.NoError(t, err)

	var file blobVectorFile
	require.NoError(t, json.Unmarshal(raw, &file))
	require.Equal(t, 1, file.FormatVersion)
	require.NotEmpty(t, file.Vectors)

	for _, vec := range file.Vectors {
		t.Run(vec.Name, func(t *testing.T) {
			masterKey, err := hex.DecodeString(vec.MasterKeyHex)
			require.NoError(t, err)
			dek, err := hex.DecodeString(vec.DekHex)
			require.NoError(t, err)
			noncePrefix, err := hex.DecodeString(vec.NoncePrefixHex)
			require.NoError(t, err)
			wrapNonce, err := hex.DecodeString(vec.WrapNonceHex)
			require.NoError(t, err)
			body, err := base64.StdEncoding.DecodeString(vec.BodyB64)
			require.NoError(t, err)
			expectedWire, err := base64.StdEncoding.DecodeString(vec.WireB64)
			require.NoError(t, err)

			// Verify Go decrypts TypeScript-generated wire bytes identically.
			meta, gotBody, err := DecryptBlobV1(masterKey, vec.KeyVersion, vec.SyncGeneration, vec.BlobID, vec.WrappedDek, expectedWire)
			require.NoError(t, err)
			require.Equal(t, vec.Meta, meta)
			require.Equal(t, body, gotBody)

			// Verify Go produces byte-for-byte identical ciphertext, wrapped_dek, and content_tag.
			reEncrypted, err := EncryptBlobV1(EncryptBlobV1Options{
				MasterKey:      masterKey,
				KeyVersion:     vec.KeyVersion,
				SyncGeneration: vec.SyncGeneration,
				BlobID:         vec.BlobID,
				Meta:           vec.Meta,
				BodyBytes:      body,
				ChunkSize:      uint32(file.ChunkSize),
				DEK:            dek,
				NoncePrefix:    noncePrefix,
				WrapNonce:      wrapNonce,
			})
			require.NoError(t, err)
			require.Equal(t, expectedWire, reEncrypted.WireBytes)
			require.Equal(t, vec.ContentTagHex, hex.EncodeToString(reEncrypted.ContentTag))

			// Verify tamper rejection
			tamperedHeader := append([]byte(nil), expectedWire...)
			tamperedHeader[25] ^= 0xff
			_, _, err = DecryptBlobV1(masterKey, vec.KeyVersion, vec.SyncGeneration, vec.BlobID, vec.WrappedDek, tamperedHeader)
			require.Error(t, err)

			tamperedBody := append([]byte(nil), expectedWire...)
			tamperedBody[len(tamperedBody)-1] ^= 0x01
			_, _, err = DecryptBlobV1(masterKey, vec.KeyVersion, vec.SyncGeneration, vec.BlobID, vec.WrappedDek, tamperedBody)
			require.Error(t, err)

			_, _, err = DecryptBlobV1(masterKey, vec.KeyVersion, vec.SyncGeneration+1, vec.BlobID, vec.WrappedDek, expectedWire)
			require.Error(t, err)

			_, _, err = DecryptBlobV1(masterKey, vec.KeyVersion, vec.SyncGeneration, vec.BlobID, vec.WrappedDek, expectedWire[:len(expectedWire)-2])
			require.Error(t, err)
		})
	}
}

func TestBlobCompressionAndZipBombGuard(t *testing.T) {
	repetitive := bytes.Repeat([]byte("hello wox cloud sync attachment "), 200)
	compressed, mode, err := CompressBlobBody(repetitive, "text/plain", "note.txt")
	require.NoError(t, err)
	require.Equal(t, BlobCompressionZstd, mode)
	require.Less(t, len(compressed)*10, len(repetitive)*9)

	restored, err := DecompressBlobBody(compressed, mode, int64(len(repetitive)+10))
	require.NoError(t, err)
	require.Equal(t, repetitive, restored)

	// Zip-bomb maxOutBytes guard
	_, err = DecompressBlobBody(compressed, mode, 100)
	require.Error(t, err)

	// Precompressed PNG header skips zstd
	pngHeader := append([]byte{0x89, 0x50, 0x4E, 0x47}, bytes.Repeat([]byte{0}, 500)...)
	out, mode, err := CompressBlobBody(pngHeader, "image/png", "shot.png")
	require.NoError(t, err)
	require.Equal(t, BlobCompressionNone, mode)
	require.Equal(t, pngHeader, out)

	// Zstd stream exceeding maxOutBytes even if small on wire
	enc, err := zstd.NewWriter(nil)
	require.NoError(t, err)
	defer enc.Close()
	huge := bytes.Repeat([]byte("A"), 128*1024)
	hugeZst := enc.EncodeAll(huge, nil)
	_, err = DecompressBlobBody(hugeZst, BlobCompressionZstd, 4096)
	require.Error(t, err)
}

func TestDecryptBlobV1RejectsInvalidWrapNonceLength(t *testing.T) {
	wire := make([]byte, BlobHeaderBytes)
	copy(wire[0:4], "WOXB")
	binary.BigEndian.PutUint16(wire[4:6], BlobFormatVersion)
	masterKey := make([]byte, 32)

	for _, nonceB64 := range []string{"", "AA==", base64.StdEncoding.EncodeToString(make([]byte, 16))} {
		wrapped := `{"nonce":"` + nonceB64 + `","ciphertext":"AA=="}`
		_, _, err := DecryptBlobV1(masterKey, 1, 1, "blob-1", wrapped, wire)
		require.Error(t, err)
		require.Contains(t, err.Error(), "invalid wrap nonce length")
	}
}
