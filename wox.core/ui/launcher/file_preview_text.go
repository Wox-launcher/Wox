package launcher

import (
	"bytes"
	"encoding/binary"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

type textPreviewEncoding string

const (
	textEncodingUTF8     textPreviewEncoding = "UTF-8"
	textEncodingUTF16LE  textPreviewEncoding = "UTF-16 LE"
	textEncodingUTF16BE  textPreviewEncoding = "UTF-16 BE"
	textEncodingGB18030  textPreviewEncoding = "GB18030"
	textEncodingBig5     textPreviewEncoding = "Big5"
	textEncodingShiftJIS textPreviewEncoding = "Shift-JIS"
	textEncodingEUCKR    textPreviewEncoding = "EUC-KR"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// decodeFilePreviewText decodes UTF-8, UTF-16 BOM, or strict multi-byte CJK
// text prefixes while rejecting binary payloads that should fall back.
func decodeFilePreviewText(data []byte, truncated bool) (string, textPreviewEncoding, bool) {
	return decodeFilePreviewTextWithOrder(data, truncated, defaultLegacyTextEncodings())
}

// decodeFilePreviewTextWithOrder keeps encoding preference deterministic in tests.
func decodeFilePreviewTextWithOrder(data []byte, truncated bool, legacyOrder []textPreviewEncoding) (string, textPreviewEncoding, bool) {
	if text, enc, handled := decodeUTF16BOMText(data, truncated); handled {
		if enc == "" {
			return "", "", false
		}
		return text, enc, true
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", "", false
	}
	utf8Data := data
	if truncated {
		utf8Data = trimIncompleteUTF8Tail(utf8Data)
	}
	if utf8.Valid(utf8Data) {
		utf8Data = bytes.TrimPrefix(utf8Data, utf8BOM)
		return string(utf8Data), textEncodingUTF8, true
	}
	for _, candidate := range legacyOrder {
		if text, ok := decodeStrictLegacyText(data, truncated, candidate); ok {
			return text, candidate, true
		}
	}
	return "", "", false
}

// decodeArchiveEntryName decodes non-UTF-8 archive filenames using the same
// strict legacy CJK priority order, leaving valid UTF-8 and undecodable names intact.
func decodeArchiveEntryName(raw string) string {
	return decodeArchiveEntryNameWithOrder(raw, defaultLegacyTextEncodings())
}

func decodeArchiveEntryNameWithOrder(raw string, legacyOrder []textPreviewEncoding) string {
	if raw == "" || utf8.ValidString(raw) {
		return raw
	}
	rawBytes := []byte(raw)
	if bytes.IndexByte(rawBytes, 0) >= 0 {
		return raw
	}
	for _, candidate := range legacyOrder {
		if decoded, ok := decodeStrictLegacyText(rawBytes, false, candidate); ok {
			return decoded
		}
	}
	return raw
}

// decodeUTF16BOMText handles UTF-16 LE/BE files with BOM and rejects UTF-32 LE
// or malformed payloads so they fall back to native/open-only details.
func decodeUTF16BOMText(data []byte, truncated bool) (string, textPreviewEncoding, bool) {
	if len(data) < 2 {
		return "", "", false
	}
	var (
		endian unicode.Endianness
		label  textPreviewEncoding
	)
	switch {
	case data[0] == 0xFF && data[1] == 0xFE:
		if len(data) >= 4 && data[2] == 0x00 && data[3] == 0x00 {
			return "", "", true
		}
		endian = unicode.LittleEndian
		label = textEncodingUTF16LE
	case data[0] == 0xFE && data[1] == 0xFF:
		endian = unicode.BigEndian
		label = textEncodingUTF16BE
	default:
		return "", "", false
	}

	payload := data
	if truncated {
		if len(payload)%2 != 0 {
			payload = payload[:len(payload)-1]
		}
		// Drop a trailing unpaired high surrogate split by the prefix byte cap.
		if len(payload) >= 4 {
			last := decodeUTF16Unit(payload[len(payload)-2:], endian)
			if last >= 0xD800 && last <= 0xDBFF {
				payload = payload[:len(payload)-2]
			}
		}
	}
	decoded, _, err := transform.Bytes(unicode.UTF16(endian, unicode.ExpectBOM).NewDecoder(), payload)
	if err != nil {
		return "", "", true
	}
	text := string(decoded)
	if !isCleanDecodedText(text) {
		return "", "", true
	}
	return text, label, true
}

func decodeUTF16Unit(pair []byte, endian unicode.Endianness) uint16 {
	if endian == unicode.BigEndian {
		return binary.BigEndian.Uint16(pair)
	}
	return binary.LittleEndian.Uint16(pair)
}

func trimIncompleteUTF8Tail(data []byte) []byte {
	if len(data) == 0 {
		return data
	}
	// Drop only an incomplete final rune; malformed bytes elsewhere still fail validation.
	start := len(data) - 1
	for start > 0 && !utf8.RuneStart(data[start]) {
		start--
	}
	if !utf8.FullRune(data[start:]) {
		return data[:start]
	}
	return data
}

// decodeStrictLegacyText decodes a multi-byte CJK encoding and rejects outputs
// containing replacement runes or disallowed control characters.
func decodeStrictLegacyText(data []byte, truncated bool, kind textPreviewEncoding) (string, bool) {
	enc := legacyTextEncodingByKind(kind)
	if enc == nil || len(data) == 0 {
		return "", false
	}
	maxTrim := 0
	if truncated {
		// Up to 3 trailing bytes can belong to a 4-byte GB18030 sequence split at the prefix cap.
		maxTrim = min(3, len(data)-1)
	}
	for trim := 0; trim <= maxTrim; trim++ {
		slice := data[:len(data)-trim]
		decoded, _, err := transform.Bytes(enc.NewDecoder(), slice)
		if err != nil {
			continue
		}
		text := string(decoded)
		if isCleanDecodedText(text) {
			return text, true
		}
	}
	return "", false
}

func legacyTextEncodingByKind(kind textPreviewEncoding) encoding.Encoding {
	switch kind {
	case textEncodingGB18030:
		return simplifiedchinese.GB18030
	case textEncodingBig5:
		return traditionalchinese.Big5
	case textEncodingShiftJIS:
		return japanese.ShiftJIS
	case textEncodingEUCKR:
		return korean.EUCKR
	default:
		return nil
	}
}

// isCleanDecodedText rejects replacement runes, NULs, and control characters
// that distinguish binary files from real decoded text.
func isCleanDecodedText(text string) bool {
	if !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if r == utf8.RuneError || r == 0 || r == 0x7F {
			return false
		}
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' && r != '\f' {
			return false
		}
		if r >= 0x80 && r <= 0x9F {
			return false
		}
	}
	return true
}

// legacyEncodingOrderForTag puts the matching regional encoding first while
// keeping all four CJK multi-byte fallbacks available.
func legacyEncodingOrderForTag(first textPreviewEncoding) []textPreviewEncoding {
	base := []textPreviewEncoding{
		textEncodingGB18030,
		textEncodingBig5,
		textEncodingShiftJIS,
		textEncodingEUCKR,
	}
	if first == "" || first == base[0] {
		return base
	}
	ordered := make([]textPreviewEncoding, 0, len(base))
	ordered = append(ordered, first)
	for _, item := range base {
		if item != first {
			ordered = append(ordered, item)
		}
	}
	return ordered
}
