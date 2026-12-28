package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"wox/common"
	"wox/internal/rpc"
	"wox/ui/settingsrpc"
	"wox/util"
)

// A small catalog preview must not force a later high-DPI request to upscale a thumbnail.
func TestResolveImagePreservesRemoteSVGAcrossSizes(t *testing.T) {
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48"><circle cx="24" cy="24" r="20" fill="var(--wox-theme-icon-color)"/></svg>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(svg))
	}))
	defer server.Close()

	services := NewCoreServices()
	for _, size := range []int{32, 108, 144} {
		for _, path := range []string{"/app.svg", "/asset"} {
			got, err := services.ResolveImage(t.Context(), "test", common.NewWoxImageUrl(server.URL+path), size)
			if err != nil {
				t.Fatal(err)
			}
			if got.ImageType != common.WoxImageTypeAbsolutePath || filepath.Ext(got.ImageData) != ".svg" {
				t.Fatalf("%s at %dpx resolved to %s, want a cached SVG file", path, size, got.ImageType)
			}
			if data, err := os.ReadFile(got.ImageData); err != nil || string(data) != svg {
				t.Fatalf("%s at %dpx lost original vector data: %v", path, size, err)
			}
		}
		if size == 32 {
			server.Close()
		}
	}
}

// Both thumbnail and enlarged previews must receive the same original file across Settings RPC.
func TestSettingsResolveImageReturnsOriginalRasterPath(t *testing.T) {
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	var original bytes.Buffer
	if err := png.Encode(&original, image.NewNRGBA(image.Rect(0, 0, 320, 180))); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(original.Bytes())
	}))
	defer server.Close()
	left, right := net.Pipe()
	parent, child := rpc.New(left), rpc.New(right)
	t.Cleanup(parent.Close)
	t.Cleanup(child.Close)
	settingsrpc.ServeCore(parent, NewCoreServices())
	client := settingsrpc.NewClient(child)
	go parent.Serve()
	go child.Serve()

	var path string
	for _, size := range []int{32, 128, 0} {
		got, err := client.ResolveImage(t.Context(), "primary", common.NewWoxImageUrl(server.URL+"/preview.png"), size)
		if err != nil {
			t.Fatal(err)
		}
		if got.ImageType != common.WoxImageTypeAbsolutePath || !filepath.IsAbs(got.ImageData) {
			t.Fatalf("size %d returned %q instead of a cache path", size, got.ImageType)
		}
		if path != "" && got.ImageData != path {
			t.Fatal("image size changed the cached source")
		}
		path = got.ImageData
		if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, original.Bytes()) {
			t.Fatalf("size %d lost original image: %v", size, err)
		}
		server.Close()
	}
}

func TestFetchWebsiteIconLoadsDirectImage(t *testing.T) {
	pngBytes := testServicePNGBytes(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	t.Cleanup(server.Close)

	icon, err := NewCoreServices().FetchWebsiteIcon(context.Background(), "test", server.URL+"/icon.png")
	if err != nil {
		t.Fatalf("FetchWebsiteIcon() error = %v", err)
	}
	if icon.ImageType != common.WoxImageTypeBase64 || icon.ImageData == "" {
		t.Fatalf("icon = %+v, want an embedded image", icon)
	}
}

func TestFetchWebsiteIconReturnsImageHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "missing", http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	_, err := NewCoreServices().FetchWebsiteIcon(context.Background(), "test", server.URL+"/icon.png")
	var status *util.HTTPStatusError
	if !errors.As(err, &status) || status.StatusCode != http.StatusNotFound {
		t.Fatalf("FetchWebsiteIcon() error = %v, want HTTP 404", err)
	}
}

func TestFetchWebsiteIconRejectsInvalidURL(t *testing.T) {
	_, err := NewCoreServices().FetchWebsiteIcon(context.Background(), "test", "javascript:alert(1)")
	if err == nil {
		t.Fatal("FetchWebsiteIcon() error = nil, want invalid URL")
	}
}

func testServicePNGBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}
