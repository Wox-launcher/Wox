package graphics

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"
	"math"
	"reflect"
	"sync/atomic"
	"time"

	xdraw "golang.org/x/image/draw"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	_ "image/jpeg"
	_ "image/png"
	_ "wox/util/ico"
)

const (
	// Browsers treat GIF delays under 20ms as 100ms to avoid flickering historical files.
	gifMinimumDelayCentiseconds = 2
	gifDefaultDelayCentiseconds = 10
	// Keep animated search-result grids within the launcher image-cache budget.
	gifMaxRetainedFrames = 32
	// Every retained frame is a full uncompressed RGBA raster, so a frame count alone scales with
	// the square of the requested size: at the 512px preview floor 32 frames cost ~33 MB, which
	// measured as the single largest consumer of the Go heap. Budget the retained bytes instead so
	// small icons still keep every frame while large canvases keep proportionally fewer.
	gifMaxRetainedFrameBytes = 8 << 20
)

// Image holds either immutable pixels or a scalable source with intrinsic dimensions.
type Image struct {
	Width        int
	Height       int
	id           uint64
	pixels       []byte
	format       imagePixelFormat
	supersampled bool
	transient    bool
	// animation is set only on the decoded head image. Individual frames stay
	// static so widget paint can swap them without re-entering GIF playback.
	animation *imageAnimation
	scalable  *scalableImage
}

// Keep one resolved size per source so a resizing window cannot grow an unbounded cache.
// The rasterizer must be safe to call concurrently and return an immutable raster.
type scalableImage struct {
	rasterize func(width, height int) *Image
	last      atomic.Pointer[Image]
}

// NewScalableImage defers drawing until physical bounds are known. Explicit pixel reads
// use the intrinsic size. Every resolved raster has its own renderer resource ID.
func NewScalableImage(width, height int, rasterize func(int, int) *Image) *Image {
	if width <= 0 || height <= 0 || rasterize == nil {
		return nil
	}
	return &Image{Width: width, Height: height, id: nextImageID.Add(1), scalable: &scalableImage{rasterize: rasterize}}
}

func (i *Image) IsScalable() bool { return i != nil && i.scalable != nil }

// RasterAt returns a bitmap for the requested pixel bounds, leaving ordinary rasters intact.
func (i *Image) RasterAt(width, height int) *Image {
	if !i.IsScalable() {
		return i
	}
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || width*height > 16*1024*1024 {
		return nil
	}
	if cached := i.scalable.last.Load(); cached != nil && cached.Width == width && cached.Height == height {
		return cached
	}
	raster := i.scalable.rasterize(width, height)
	if raster == nil || raster.IsScalable() || raster.Width != width || raster.Height != height {
		return nil
	}
	i.scalable.last.Store(raster)
	return raster
}

// imageAnimation holds composited GIF frames that share one cache entry.
type imageAnimation struct {
	frames []*Image
	delays []time.Duration
}

type imagePixelFormat uint8

const (
	imagePixelFormatRGBA imagePixelFormat = iota
	imagePixelFormatBGRAOpaque
)

var nextImageID atomic.Uint64

// DecodeImage decodes a supported raster image into the renderer's shared pixel format.
func DecodeImage(reader io.Reader) (*Image, error) {
	return DecodeImageMax(reader, 0)
}

// DecodeImageMax decodes a raster and downscales it when either edge exceeds maxDimension.
func DecodeImageMax(reader io.Reader, maxDimension int) (*Image, error) {
	buffered := asBufferedReader(reader)
	header, err := buffered.Peek(6)
	// image.Decode can hide an initial file read error behind ErrFormat.
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if isGIFSignature(header) {
		return decodeAnimatedGIF(buffered, maxDimension)
	}
	orientation, decodeReader := readJPEGEXIFOrientation(buffered)
	source, _, err := image.Decode(decodeReader)
	if err != nil {
		return nil, err
	}
	decoded := applyEXIFOrientation(constrainDecodedImage(source, maxDimension), orientation)
	if rgba, ok := decoded.(*image.RGBA); ok {
		// This packed buffer is local to decoding, so the renderer can retain it directly.
		if packed, packedErr := NewImageFromPackedRGBA(rgba); packedErr == nil {
			return packed, nil
		}
	}
	return NewImage(decoded)
}

func asBufferedReader(reader io.Reader) *bufio.Reader {
	if buffered, ok := reader.(*bufio.Reader); ok {
		return buffered
	}
	return bufio.NewReader(reader)
}

func isGIFSignature(header []byte) bool {
	return len(header) >= 6 && (string(header[:6]) == "GIF87a" || string(header[:6]) == "GIF89a")
}

// decodeAnimatedGIF composites every frame onto the GIF canvas so disposal methods stay correct.
func decodeAnimatedGIF(reader io.Reader, maxDimension int) (*Image, error) {
	decoded, err := gif.DecodeAll(reader)
	if err != nil {
		return nil, err
	}
	if len(decoded.Image) == 0 {
		return nil, fmt.Errorf("gif has no frames")
	}
	if len(decoded.Image) == 1 {
		return NewImage(constrainDecodedImage(decoded.Image[0], maxDimension))
	}

	canvasWidth, canvasHeight := decoded.Config.Width, decoded.Config.Height
	if canvasWidth <= 0 || canvasHeight <= 0 {
		bounds := decoded.Image[0].Bounds()
		canvasWidth, canvasHeight = bounds.Dx(), bounds.Dy()
	}
	canvas := image.NewRGBA(image.Rect(0, 0, canvasWidth, canvasHeight))
	retainedWidth, retainedHeight := constrainedImageSize(canvasWidth, canvasHeight, maxDimension)
	frameCount := gifRetainedFrameCount(len(decoded.Image), retainedWidth, retainedHeight)
	frames := make([]*Image, 0, frameCount)
	delays := make([]time.Duration, 0, frameCount)
	var previous *image.RGBA
	retainedIndex := 0
	for index := range decoded.Image {
		frame := decoded.Image[index]
		disposal := gifDisposalAt(decoded, index)
		if disposal == gif.DisposalPrevious {
			previous = cloneRGBA(canvas)
		}
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
		if retainedIndex < frameCount && index == retainedIndex*len(decoded.Image)/frameCount {
			converted, err := NewImage(constrainDecodedImage(cloneRGBA(canvas), maxDimension))
			if err != nil {
				return nil, err
			}
			frames = append(frames, converted)
			delays = append(delays, 0)
			retainedIndex++
		}
		delays[len(delays)-1] += gifFrameDelay(gifDelayAt(decoded, index))
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			if previous != nil {
				canvas = previous
				previous = nil
			}
		}
	}

	head := frames[0]
	// Keep the displayed first frame static so Image.layout can swap frames
	// without treating the painted source as another animated GIF.
	frames[0] = &Image{Width: head.Width, Height: head.Height, id: head.id, pixels: head.pixels, format: head.format}
	head.animation = &imageAnimation{frames: frames, delays: delays}
	return head, nil
}

func gifDisposalAt(decoded *gif.GIF, index int) byte {
	if decoded == nil || index < 0 || index >= len(decoded.Disposal) {
		return 0
	}
	return decoded.Disposal[index]
}

func gifDelayAt(decoded *gif.GIF, index int) int {
	if decoded == nil || index < 0 || index >= len(decoded.Delay) {
		return gifDefaultDelayCentiseconds
	}
	return decoded.Delay[index]
}

func gifFrameDelay(centiseconds int) time.Duration {
	if centiseconds < gifMinimumDelayCentiseconds {
		centiseconds = gifDefaultDelayCentiseconds
	}
	return time.Duration(centiseconds) * 10 * time.Millisecond
}

// gifRetainedFrameCount budgets retained frames by the byte cost of the size they are stored at.
// Dropping frames costs smoothness but not playback length, because retained frames are sampled
// across the animation and the skipped frames' delays merge into the frame that precedes them. A
// canvas whose single frame already exceeds the budget keeps one frame and plays back as a static
// image, so one animation can never retain more than the budget plus a frame.
func gifRetainedFrameCount(available, width, height int) int {
	count := min(available, gifMaxRetainedFrames)
	frameBytes := width * height * 4
	if frameBytes <= 0 {
		return count
	}
	return max(1, min(count, gifMaxRetainedFrameBytes/frameBytes))
}

func cloneRGBA(source *image.RGBA) *image.RGBA {
	if source == nil {
		return nil
	}
	clone := image.NewRGBA(source.Rect)
	copy(clone.Pix, source.Pix)
	return clone
}

// constrainDecodedImage keeps decoded rasters inside the caller's cache budget.
func constrainDecodedImage(source image.Image, maxDimension int) image.Image {
	if source == nil {
		return source
	}
	width, height := source.Bounds().Dx(), source.Bounds().Dy()
	nextWidth, nextHeight := constrainedImageSize(width, height, maxDimension)
	if nextWidth == width && nextHeight == height {
		return source
	}
	dst := image.NewRGBA(image.Rect(0, 0, nextWidth, nextHeight))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), source, source.Bounds(), xdraw.Src, nil)
	return dst
}

// constrainedImageSize reports the size constrainDecodedImage stores a raster at, so frame budgets
// can be computed from the retained size before any frame is decoded.
func constrainedImageSize(width, height, maxDimension int) (int, int) {
	if maxDimension <= 0 || width <= maxDimension && height <= maxDimension {
		return width, height
	}
	scale := float64(maxDimension) / float64(max(width, height))
	return max(1, int(math.Round(float64(width)*scale))), max(1, int(math.Round(float64(height)*scale)))
}

// NewImage copies a Go image into tightly packed, top-down premultiplied RGBA pixels.
func NewImage(source image.Image) (*Image, error) {
	// Failed decoders can leave a typed nil pointer inside a non-nil image interface.
	value := reflect.ValueOf(source)
	if !value.IsValid() || value.Kind() == reflect.Pointer && value.IsNil() {
		return nil, fmt.Errorf("image source is nil")
	}
	bounds := source.Bounds()
	if bounds.Empty() || bounds.Dx() > 16384 || bounds.Dy() > 16384 {
		return nil, fmt.Errorf("image dimensions are invalid: %dx%d", bounds.Dx(), bounds.Dy())
	}
	rgba := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(rgba, rgba.Bounds(), source, bounds.Min, draw.Src)
	return &Image{Width: rgba.Rect.Dx(), Height: rgba.Rect.Dy(), id: nextImageID.Add(1), pixels: rgba.Pix, format: imagePixelFormatRGBA}, nil
}

// NewAnimatedImage packs playback frames the same way GIF decoding does.
// One frame, or a single retained frame after the byte budget, stays static.
func NewAnimatedImage(frames []image.Image, delays []time.Duration) (*Image, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("image has no frames")
	}
	if len(frames) == 1 {
		return NewImage(frames[0])
	}
	width, height := frames[0].Bounds().Dx(), frames[0].Bounds().Dy()
	keep := gifRetainedFrameCount(len(frames), width, height)
	selected := make([]*Image, 0, keep)
	selectedDelays := make([]time.Duration, 0, keep)
	next := 0
	for index, frame := range frames {
		slot := index * keep / len(frames)
		if slot >= keep {
			slot = keep - 1
		}
		delay := time.Duration(0)
		if index < len(delays) {
			delay = delays[index]
		}
		if slot == next && len(selected) < keep {
			converted, err := NewImage(frame)
			if err != nil {
				return nil, err
			}
			selected = append(selected, converted)
			selectedDelays = append(selectedDelays, 0)
			next++
		}
		if len(selectedDelays) == 0 {
			continue
		}
		selectedDelays[len(selectedDelays)-1] += delay
	}
	if len(selected) < 2 {
		return selected[0], nil
	}
	head := selected[0]
	selected[0] = &Image{Width: head.Width, Height: head.Height, id: head.id, pixels: head.pixels, format: head.format}
	head.animation = &imageAnimation{frames: selected, delays: selectedDelays}
	return head, nil
}

// NewImageFromPackedRGBA retains an immutable, tightly packed RGBA buffer without copying it.
func NewImageFromPackedRGBA(source *image.RGBA) (*Image, error) {
	if source == nil {
		return nil, fmt.Errorf("image source is nil")
	}
	width, height := source.Rect.Dx(), source.Rect.Dy()
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || source.Stride != width*4 {
		return nil, fmt.Errorf("image dimensions or stride are invalid: %dx%d stride=%d", width, height, source.Stride)
	}
	pixelCount := width * height * 4
	if len(source.Pix) < pixelCount {
		return nil, fmt.Errorf("image pixel buffer is too small")
	}
	return &Image{Width: width, Height: height, id: nextImageID.Add(1), pixels: source.Pix[:pixelCount], format: imagePixelFormatRGBA}, nil
}

// NewSupersampledRGBA marks an antialiased raster prepared at higher density
// so software backends can use a cheaper reconstruction filter.
func NewSupersampledRGBA(source *image.RGBA) (*Image, error) {
	img, err := NewImageFromPackedRGBA(source)
	if err == nil {
		img.supersampled = true
	}
	return img, err
}

// NewSupersampledFrameRGBA keeps an immutable pose available to retained
// display lists while allowing renderers to recycle its native upload.
func NewSupersampledFrameRGBA(source *image.RGBA) (*Image, error) {
	img, err := NewSupersampledRGBA(source)
	if err == nil {
		img.transient = true
	}
	return img, err
}

func (i *Image) IsTransient() bool { return i != nil && i.transient }

func (i *Image) IsSupersampled() bool { return i != nil && i.supersampled }

// ID is the stable native cache key for this immutable pixel buffer.
func (i *Image) ID() uint64 {
	if i == nil {
		return 0
	}
	return i.id
}

// ForReuse lets a once-transient frame enter native caches when a producer
// holds the same pose. Earlier display lists keep their original hint.
func (i *Image) ForReuse() *Image {
	if !i.IsTransient() {
		return i
	}
	reused := *i
	reused.transient = false
	return &reused
}

// NativePixels exposes the immutable backing bytes to native encoders without allocating a second raster.
// Callers must retain the Image and any external capture backing it, and must not modify the slice.
func (i *Image) NativePixels() []byte {
	if i.IsScalable() {
		i = i.RasterAt(i.Width, i.Height)
	}
	if i == nil {
		return nil
	}
	return i.pixels
}

// NativeFormat identifies RGBA or opaque BGRX in the native renderer command contract.
func (i *Image) NativeFormat() uint8 {
	if i.IsScalable() {
		i = i.RasterAt(i.Width, i.Height)
	}
	if i == nil {
		return 0
	}
	return uint8(i.format)
}

// IsAnimated reports whether this image has more than one GIF playback frame.
func (i *Image) IsAnimated() bool {
	return i != nil && i.animation != nil && len(i.animation.frames) > 1
}

// FrameCount returns the number of composited playback frames.
func (i *Image) FrameCount() int {
	if i == nil {
		return 0
	}
	if !i.IsAnimated() {
		return 1
	}
	return len(i.animation.frames)
}

// Frame returns one static playback frame. Out-of-range indexes clamp to the nearest frame.
func (i *Image) Frame(index int) *Image {
	if i == nil {
		return nil
	}
	if !i.IsAnimated() {
		return i
	}
	if index < 0 {
		index = 0
	}
	if index >= len(i.animation.frames) {
		index = len(i.animation.frames) - 1
	}
	if frame := i.animation.frames[index]; frame != nil {
		return frame
	}
	return i
}

// FrameDelays returns per-frame display durations used by widget GIF playback.
func (i *Image) FrameDelays() []time.Duration {
	if !i.IsAnimated() {
		return nil
	}
	return i.animation.delays
}

// PixelBytes accounts for every decoded frame stored with this image.
func (i *Image) PixelBytes() int {
	if i == nil {
		return 0
	}
	if i.IsScalable() {
		return i.scalable.last.Load().PixelBytes()
	}
	bytes := i.Width * i.Height * 4
	if i.animation == nil {
		return bytes
	}
	for _, frame := range i.animation.frames {
		if frame == nil || frame.id == i.id {
			continue
		}
		bytes += frame.Width * frame.Height * 4
	}
	return bytes
}

// RGBAAt returns one pixel from the image's zero-based renderer coordinate space.
func (i *Image) RGBAAt(x, y int) color.RGBA {
	if i == nil || x < 0 || y < 0 || x >= i.Width || y >= i.Height {
		return color.RGBA{}
	}
	if i.IsScalable() {
		return i.RasterAt(i.Width, i.Height).RGBAAt(x, y)
	}
	offset := (y*i.Width + x) * 4
	if i.format == imagePixelFormatBGRAOpaque {
		return color.RGBA{R: i.pixels[offset+2], G: i.pixels[offset+1], B: i.pixels[offset], A: 255}
	}
	return color.RGBA{R: i.pixels[offset], G: i.pixels[offset+1], B: i.pixels[offset+2], A: i.pixels[offset+3]}
}

// Grayscale returns an independent image with the same coverage and playback timing.
func (i *Image) Grayscale() *Image {
	if i == nil {
		return nil
	}
	if i.IsScalable() {
		return NewScalableImage(i.Width, i.Height, func(w, h int) *Image {
			return i.RasterAt(w, h).Grayscale()
		})
	}
	if i.IsAnimated() {
		return i.mapFrames((*Image).Grayscale)
	}
	gray := &Image{Width: i.Width, Height: i.Height, id: nextImageID.Add(1), pixels: make([]byte, len(i.pixels))}
	for y := 0; y < i.Height; y++ {
		for x := 0; x < i.Width; x++ {
			c := i.RGBAAt(x, y)
			// Apply Go's GrayModel weights directly to premultiplied channels.
			v := byte((19595*uint32(c.R) + 38470*uint32(c.G) + 7471*uint32(c.B) + 32768) >> 16)
			p := gray.pixels[(y*i.Width+x)*4:][:4]
			p[0], p[1], p[2], p[3] = v, v, v, c.A
		}
	}
	return gray
}

// Keep the source delays and expose the transformed first frame as the poster.
func (i *Image) mapFrames(convert func(*Image) *Image) *Image {
	frames := make([]*Image, i.FrameCount())
	for n, frame := range i.animation.frames {
		frames[n] = convert(frame)
	}
	head := *frames[0]
	head.animation = &imageAnimation{frames: frames, delays: i.animation.delays}
	return &head
}

// MapRGB converts a raster's premultiplied channels to straight RGB for
// filtering, then restores the original alpha without darkening soft edges.
func (i *Image) MapRGB(transform func(r, g, b uint8, x, y int) (uint8, uint8, uint8)) *Image {
	if i == nil {
		return nil
	}
	if i.IsScalable() {
		return NewScalableImage(i.Width, i.Height, func(w, h int) *Image { return i.RasterAt(w, h).MapRGB(transform) })
	}
	if i.IsAnimated() {
		return i.mapFrames(func(frame *Image) *Image { return frame.MapRGB(transform) })
	}
	out := &Image{Width: i.Width, Height: i.Height, id: nextImageID.Add(1), pixels: make([]byte, 4*i.Width*i.Height)}
	for y := 0; y < i.Height; y++ {
		for x := 0; x < i.Width; x++ {
			c := i.RGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			a := int(c.A)
			un := func(v byte) byte { return byte(min(255, (int(v)*255+a/2)/a)) }
			premul := func(v byte) byte { return byte((int(v)*a + 127) / 255) }
			r, g, b := transform(un(c.R), un(c.G), un(c.B), x, y)
			p := out.pixels[(i.Width*y+x)*4:][:4]
			p[0], p[1], p[2], p[3] = premul(r), premul(g), premul(b), c.A
		}
	}
	return out
}
