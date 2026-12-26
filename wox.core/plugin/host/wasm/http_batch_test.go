package wasm

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"wox/plugin"
)

// The optimized wire format must track every field of the public result types.
func standardResponse(resp hostAPIResponse) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(resp); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})
}

func TestHTTPBatchEncoding(t *testing.T) {
	tricky := "<a>\n\t\b\f\r\"\\&\x00\x01\x1f中文🙂\u2028\u2029\xff\xc2"
	for _, body := range []string{
		"", tricky, strings.Repeat("a", batchChunkBytes-1), strings.Repeat("a", batchChunkBytes),
		strings.Repeat(tricky, batchChunkBytes/4),
		strings.Repeat("a", batchChunkBytes-1) + "🙂字",
		strings.Repeat("a", batchChunkBytes-2) + "字",
		strings.Repeat("a", batchChunkBytes-3) + "🙂",
		strings.Repeat("a", batchChunkBytes-4) + "🙂\x80\x80",
		strings.Repeat("\x80", batchChunkBytes+1),
	} {
		resp := hostAPIResponse{Result: plugin.HttpFetchBatchResult{
			Success: true,
			ErrMsg:  tricky,
			Results: []plugin.HttpFetchResult{
				{Success: true, StatusCode: 200, Headers: map[string]string{"z": tricky, "A": "1"}, Body: body, FinalURL: tricky},
				{StatusCode: 403, Headers: map[string]string{}, ErrCode: plugin.HttpFetchErrorPermissionDenied, ErrMsg: tricky, BlockedHost: tricky},
				{CachedFilePath: tricky},
			},
		}}
		if !bytes.Equal(encodeHostAPIResponse(resp), standardResponse(resp)) {
			t.Fatalf("different wire bytes with %d body bytes", len(body))
		}
	}
	for _, results := range [][]plugin.HttpFetchResult{
		nil, {}, {{BodyBase64: strings.Repeat("YWJj", batchChunkBytes)}},
		{{Body: strings.Repeat("a", batchChunkBytes/2)}, {Body: strings.Repeat("b", batchChunkBytes/2)}},
	} {
		resp := hostAPIResponse{Result: plugin.HttpFetchBatchResult{Results: results}}
		if !bytes.Equal(encodeHostAPIResponse(resp), standardResponse(resp)) {
			t.Fatal("different wire bytes for empty, binary or split batch")
		}
	}
}

func TestHTTPBatchEscapedLimit(t *testing.T) {
	resp := hostAPIResponse{Result: plugin.HttpFetchBatchResult{
		Results: []plugin.HttpFetchResult{{Body: strings.Repeat("\x00", maxABIPayloadBytes/6+1)}},
	}}
	if !bytes.Equal(encodeHostAPIResponse(resp), oversizedResponse()) {
		t.Fatal("escaped payload exceeding the ABI limit was not rejected")
	}
}

// Run with -benchtime=1x in fresh processes to include encoder pool growth.
func BenchmarkHTTPBatchEncoding(b *testing.B) {
	line := "<rss><title>Wox & Wox</title><link href=\"https://example.org/articles/1243\">text</link><p>some longer text</p></rss>\n"
	items := make([]plugin.HttpFetchResult, 6)
	for i := range items {
		items[i] = plugin.HttpFetchResult{
			Success: true, StatusCode: 200, Headers: map[string]string{"Content-Type": "text/xml"},
			Body: strings.Repeat(line, 1950),
		}
	}
	resp := hostAPIResponse{Result: plugin.HttpFetchBatchResult{Success: true, Results: items}}
	for _, tc := range []struct {
		name   string
		encode func(hostAPIResponse) []byte
	}{{"Standard", standardResponse}, {"Host", encodeHostAPIResponse}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				tc.encode(resp)
			}
		})
	}
}
