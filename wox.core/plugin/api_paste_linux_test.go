package plugin

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"wox/common"
	"wox/util/clipboard"
)

func TestClipboardImageContentReachesKDEWriter(t *testing.T) {
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	original := image.NewRGBA(image.Rect(0, 0, 4, 3))
	want := color.RGBA{R: 255, G: 32, A: 255}
	original.SetRGBA(1, 1, want)
	var source bytes.Buffer
	if err := png.Encode(&source, original); err != nil {
		t.Fatal(err)
	}
	img := common.NewWoxImageBase64("data:image/png;base64," + base64.StdEncoding.EncodeToString(source.Bytes()))
	var published image.Image
	clipboard.SetNativeImageFileWriter(func(_ context.Context, path string) error {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		published, err = png.Decode(file)
		return err
	})
	t.Cleanup(func() { clipboard.SetNativeImageFileWriter(nil) })
	if err := writeClipboardContent(t.Context(), CopyParams{Type: CopyTypeImage, WoxImage: &img}); err != nil {
		t.Fatal(err)
	}
	if published == nil || published.Bounds() != original.Bounds() || color.RGBAModel.Convert(published.At(1, 1)) != want {
		t.Fatal("clipboard writer did not receive the expected image")
	}
}
