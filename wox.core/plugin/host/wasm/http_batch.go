package wasm

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"wox/plugin"
)

const batchChunkBytes = 32 << 10

// Leave small batches on the regular ABI path.
func batchBodyBytes(batch plugin.HttpFetchBatchResult) int {
	size := 0
	for _, item := range batch.Results {
		size += len(item.Body) + len(item.BodyBase64)
	}
	return size
}

// json.Encoder builds a complete value before calling Write. Keep the largest
// text value bounded and assemble the ABI payload only once, outside its pool.
func encodeHTTPBatch(batch plugin.HttpFetchBatchResult, size int) []byte {
	if size > maxABIPayloadBytes {
		return oversizedResponse()
	}
	// Count common escapes so quote-heavy JSON doesn't double the buffer
	// near the end of a batch. Base64 needs no escape allowance.
	for _, item := range batch.Results {
		size += 256 + len(item.FinalURL) + len(item.CachedFilePath) + len(item.ErrMsg)
		for key, value := range item.Headers {
			size += len(key) + len(value) + 6
		}
		for _, escape := range []string{`"`, `\`, "\n", "\r", "\t"} {
			size += strings.Count(item.Body, escape)
		}
	}
	var out, scratch bytes.Buffer
	out.Grow(min(size, maxABIPayloadBytes))
	enc := json.NewEncoder(&scratch)
	enc.SetEscapeHTML(false)
	field := func(name string, value any) {
		out.WriteString(name)
		scratch.Reset()
		// The batch contains only JSON primitives and string maps.
		_ = enc.Encode(value)
		out.Write(bytes.TrimSuffix(scratch.Bytes(), []byte{'\n'}))
	}
	body := func(name, text string) bool {
		out.WriteString(name)
		out.WriteByte('"')
		for len(text) > 0 {
			n := min(len(text), batchChunkBytes)
			// Step back at most one rune. Invalid sequences still go through
			// encoding/json, including long runs of stray continuation bytes.
			if n < len(text) && !utf8.RuneStart(text[n]) {
				for i := n - 1; i > n-utf8.UTFMax; i-- {
					if utf8.RuneStart(text[i]) {
						n = i
						break
					}
				}
			}
			scratch.Reset()
			_ = enc.Encode(text[:n])
			// Join the contents of each quoted JSON string, without the newline.
			chunk := scratch.Bytes()[1 : scratch.Len()-2]
			if len(chunk) > maxABIPayloadBytes-out.Len() {
				return false
			}
			out.Write(chunk)
			text = text[n:]
		}
		out.WriteByte('"')
		return true
	}

	field(`{"result":{"Success":`, batch.Success)
	field(`,"ErrMsg":`, batch.ErrMsg)
	out.WriteString(`,"Results":[`)
	for i, item := range batch.Results {
		if i > 0 {
			out.WriteByte(',')
		}
		field(`{"Success":`, item.Success)
		field(`,"StatusCode":`, item.StatusCode)
		field(`,"Headers":`, item.Headers)
		if !body(`,"Body":`, item.Body) || !body(`,"BodyBase64":`, item.BodyBase64) {
			return oversizedResponse()
		}
		field(`,"CachedFilePath":`, item.CachedFilePath)
		field(`,"FinalURL":`, item.FinalURL)
		field(`,"BlockedHost":`, item.BlockedHost)
		field(`,"ErrCode":`, item.ErrCode)
		field(`,"ErrMsg":`, item.ErrMsg)
		out.WriteByte('}')
	}
	out.WriteString(`]}}`)
	if out.Len() > maxABIPayloadBytes {
		return oversizedResponse()
	}
	return out.Bytes()
}
