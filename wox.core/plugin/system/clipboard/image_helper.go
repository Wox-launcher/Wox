package system

import (
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"wox/util/diagnostic"

	"github.com/disintegration/imaging"

	"wox/common"
	"wox/internal/selfexec"
	"wox/util"
	"wox/util/clipboard"
)

const (
	HistoryImageHelperTask             selfexec.Task = "clipboard-history-image"
	clipboardHistoryImageHelperTimeout               = 30 * time.Second
)

type historyImagePaths struct{ Image, Preview, Icon, DIB string }

func newHistoryImagePaths(dir, id string) historyImagePaths {
	prefix := filepath.Join(dir, "clipboard_"+id)
	return historyImagePaths{prefix + ".png", prefix + "_preview.png", prefix + "_icon_plain.png", prefix + ".dib"}
}

// Every path belongs to the new record ID, so partial writes can be discarded before insertion.
func (p historyImagePaths) remove() {
	for _, path := range []string{p.Image, p.Preview, p.Icon, p.DIB} {
		_ = os.Remove(path)
	}
}

type historyImageRequest struct {
	Input        string
	Paths        historyImagePaths
	PreviousHash string
}
type historyImageResult struct {
	Hash          string
	Width, Height int
	FileSize      int64
	Error         string
	CacheWarning  string
}

// prepareHistoryImage captures one immutable input before starting an expensive decode.
func prepareHistoryImage(ctx context.Context, item *clipboard.ImageData, path string, paths historyImagePaths, previousHash string) (historyImageResult, bool, error) {
	var bounds image.Rectangle
	var file *os.File
	switch {
	case path != "":
		f, err := os.Open(path)
		if err != nil {
			return historyImageResult{}, false, err
		}
		file = f
		defer file.Close()
		config, _, err := image.DecodeConfig(file)
		if err != nil {
			return historyImageResult{}, false, err
		}
		if _, err = file.Seek(0, io.SeekStart); err != nil {
			return historyImageResult{}, false, err
		}
		bounds = image.Rect(0, 0, config.Width, config.Height)
	case item.Snapshot != nil:
		bounds = item.Snapshot.Bounds()
	default:
		bounds = item.Image.Bounds()
	}
	large := int64(bounds.Dx())*int64(bounds.Dy()) >= clipboardLargeImageReleasePixels
	if !large {
		img := item.Image
		var err error
		if file != nil {
			img, _, err = image.Decode(file)
		} else if item.Snapshot != nil {
			img, err = item.Snapshot.Decode(0)
		}
		if err != nil {
			return historyImageResult{}, large, err
		}
		result, err := writeHistoryImage(img, paths, previousHash)
		return result, large, err
	}
	dir, err := os.MkdirTemp("", "wox-history-image-")
	if err != nil {
		return historyImageResult{}, true, err
	}
	defer os.RemoveAll(dir)
	var input string
	if item.Snapshot == nil {
		input = filepath.Join(dir, "source.image")
		staged, err := os.OpenFile(input, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return historyImageResult{}, true, err
		}
		if file != nil {
			_, err = io.Copy(staged, file)
		} else {
			err = png.Encode(staged, item.Image)
		}
		if err = errors.Join(err, staged.Close()); err != nil {
			return historyImageResult{}, true, err
		}
	} else {
		input, err = item.Snapshot.Stage(dir)
		if err != nil {
			return historyImageResult{}, true, err
		}
	}
	var result historyImageResult
	helperCtx, cancel := context.WithTimeout(ctx, clipboardHistoryImageHelperTimeout)
	defer cancel()
	err = selfexec.CallJSON(helperCtx, HistoryImageHelperTask, historyImageRequest{input, paths, previousHash}, &result)
	if err == nil && result.Error != "" {
		err = errors.New(result.Error)
	}
	return result, true, err
}

// RunHistoryImageHelper only prepares files. The launcher owns deduplication, indexing and OCR scheduling.
func RunHistoryImageHelper(in io.Reader, out io.Writer) int {
	return selfexec.ServeJSON(in, out, func(r historyImageRequest) historyImageResult {
		img, encodedPNG, err := clipboard.DecodeImageFileWithPNG(r.Input)
		if err != nil {
			return historyImageResult{Error: err.Error()}
		}
		result, err := writeHistoryImageWithPNG(img, encodedPNG, r.Paths, r.PreviousHash)
		if err != nil {
			result.Error = err.Error()
		}
		return result
	})
}

// writeHistoryImage uses the same pixel fingerprint and on-disk formats for both image sizes.
func writeHistoryImage(img image.Image, paths historyImagePaths, previousHash string) (historyImageResult, error) {
	return writeHistoryImageWithPNG(img, nil, paths, previousHash)
}

func writeHistoryImageWithPNG(img image.Image, encodedPNG []byte, paths historyImagePaths, previousHash string) (historyImageResult, error) {
	size := img.Bounds().Size()
	result := historyImageResult{Hash: clipboard.ImageHash(img), Width: size.X, Height: size.Y}
	if result.Hash == previousHash && previousHash != "" {
		return result, nil
	}
	if len(encodedPNG) > 0 {
		if err := os.WriteFile(paths.Image, encodedPNG, 0644); err != nil {
			return result, err
		}
	} else if err := imaging.Save(img, paths.Image); err != nil {
		return result, err
	}
	info, err := os.Stat(paths.Image)
	if err != nil {
		return result, err
	}
	result.FileSize = info.Size()
	preview := imaging.Resize(img, 400, 0, imaging.Lanczos)
	source := img
	if size.X >= 400 {
		source = preview
	}
	// These caches are reproducible. A failed cache write must not discard the clipboard record.
	var warnings []string
	if err := imaging.Save(preview, paths.Preview); err != nil {
		warnings = append(warnings, "preview: "+diagnostic.ErrorKind(err))
		_ = os.Remove(paths.Preview)
	}
	if err := imaging.Save(common.NewImageThumbnail(source), paths.Icon); err != nil {
		warnings = append(warnings, "icon: "+diagnostic.ErrorKind(err))
		_ = os.Remove(paths.Icon)
	}
	if util.IsWindows() {
		if err := writeDIBCache(paths.DIB, img); err != nil {
			warnings = append(warnings, "DIB: "+diagnostic.ErrorKind(err))
		}
	}
	if len(warnings) > 0 {
		result.CacheWarning = "could not prepare clipboard image cache: " + strings.Join(warnings, ", ")
	}
	return result, nil
}
