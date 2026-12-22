package svg

import (
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/srwiley/rasterx"
)

const iconifyTwoToneLamp = `<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48" viewBox="0 0 48 48"><defs><mask id="SVG1erRqbAS"><g fill="none" stroke="#fff" stroke-width="4"><path fill="#555555" d="M8 24.596C8 25.37 8.629 26 9.404 26h29.192C39.37 26 40 25.371 40 24.596V20c0-8.837-7.163-16-16-16S8 11.163 8 20z"/><path stroke-linecap="round" stroke-linejoin="round" d="M24 42V26m-9 6v-6m18 16H15"/></g></mask></defs><path fill="currentColor" d="M0 0h48v48H0z" mask="url(#SVG1erRqbAS)"/></svg>`

func TestRenderAppliesLuminanceMask(t *testing.T) {
	rgba, err := RenderWithCurrentColor(iconifyTwoToneLamp, 48, 48, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	if err != nil {
		t.Fatalf("render masked SVG: %v", err)
	}

	corner := rgba.RGBAAt(0, 0)
	if corner.A != 0 {
		t.Fatalf("corner alpha = %d, want 0 so the mask punched out the currentColor rectangle", corner.A)
	}

	body := rgba.RGBAAt(24, 16)
	if body.A == 0 {
		t.Fatal("lamp body is transparent, want the two-tone mask fill")
	}
	if body.R < 40 || body.G < 40 || body.B < 40 {
		t.Fatalf("lamp body color = %+v, want a visible currentColor sample", body)
	}
}

func TestRenderCurrentColorOverridesDefaultBlack(t *testing.T) {
	const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="currentColor"/></svg>`
	rgba, err := RenderWithCurrentColor(source, 10, 10, color.NRGBA{R: 16, G: 80, B: 240, A: 255})
	if err != nil {
		t.Fatalf("render currentColor SVG: %v", err)
	}
	pixel := rgba.RGBAAt(5, 5)
	if pixel.R != 16 || pixel.G != 80 || pixel.B != 240 || pixel.A != 255 {
		t.Fatalf("currentColor pixel = %+v, want {16 80 240 255}", pixel)
	}
}

func TestRenderAnimationSurvivesFreezeAndRotates(t *testing.T) {
	const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect x="0" y="4" width="4" height="2" fill="#000"><animateTransform attributeName="transform" type="rotate" from="0 5 5" to="180 5 5" dur="1s" repeatCount="indefinite" fill="freeze"/></rect></svg>`
	frames, delays, err := RenderFrames(source, 10, 10, nil)
	if err != nil {
		t.Fatalf("render animated SVG: %v", err)
	}
	if len(frames) < 2 || len(delays) != len(frames) {
		t.Fatalf("frames = %d delays = %d", len(frames), len(delays))
	}
	if frames[0].RGBAAt(1, 5).A < 200 {
		t.Fatalf("start pose alpha = %d, want the unrotated rect", frames[0].RGBAAt(1, 5).A)
	}
	if frames[0].RGBAAt(8, 5).A > 40 {
		t.Fatalf("start pose unexpectedly covers the far side: alpha %d", frames[0].RGBAAt(8, 5).A)
	}
	last := frames[len(frames)-1]
	left, right := 0, 0
	for x := 0; x < 5; x++ {
		left += int(last.RGBAAt(x, 5).A)
	}
	for x := 5; x < 10; x++ {
		right += int(last.RGBAAt(x, 5).A)
	}
	if right <= left {
		t.Fatalf("later pose stayed on the left (left=%d right=%d)", left, right)
	}
}

func TestRenderOpacityAnimationFadesIn(t *testing.T) {
	const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#000"><animate attributeName="opacity" from="0" to="1" dur="1s" repeatCount="indefinite" fill="freeze"/></rect></svg>`
	frames, _, err := RenderFrames(source, 10, 10, nil)
	if err != nil {
		t.Fatalf("render opacity animation: %v", err)
	}
	if frames[0].RGBAAt(5, 5).A > 20 {
		t.Fatalf("start alpha = %d, want a transparent pose", frames[0].RGBAAt(5, 5).A)
	}
	end := frames[len(frames)-1].RGBAAt(5, 5).A
	if end < 200 {
		t.Fatalf("end alpha = %d, want a nearly opaque pose", end)
	}
}

func TestRenderKeepsExplicitColors(t *testing.T) {
	const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="#2f88ff"/></svg>`
	rgba, err := RenderWithCurrentColor(source, 10, 10, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	if err != nil {
		t.Fatalf("render explicit-color SVG: %v", err)
	}
	pixel := rgba.RGBAAt(5, 5)
	if pixel.R != 0x2f || pixel.G != 0x88 || pixel.B != 0xff {
		t.Fatalf("explicit color pixel = %+v, want #2f88ff", pixel)
	}
}

// codeOSSIcon is the Illustrator export shipped as com.visualstudio.code.oss.svg.
// Its colors live only in <style> class rules, and the first path covers the whole canvas.
const codeOSSIcon = `<svg id="Layer_1" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024"><style>.st0{fill:#f6f6f6;fill-opacity:0}.st1{fill:#fff}.st2{fill:#167abf}</style><path class="st0" d="M1024 1024H0V0h1024v1024z"/><path class="st1" d="M1024 85.333v853.333H0V85.333h1024z"/><path class="st2" d="M0 85.333h298.667v853.333H0V85.333zm1024 0v853.333H384V85.333h640zm-554.667 160h341.333v-64H469.333v64zm341.334 533.334H469.333v64h341.333l.001-64zm128-149.334H597.333v64h341.333l.001-64zm0-149.333H597.333v64h341.333l.001-64zm0-149.333H597.333v64h341.333l.001-64z"/></svg>`

func TestRenderStyleSheetClassColors(t *testing.T) {
	rgba, err := Render(codeOSSIcon, 64, 64)
	if err != nil {
		t.Fatalf("render class-styled SVG: %v", err)
	}
	if got := rgba.RGBAAt(0, 0); got.A != 0 {
		t.Fatalf("canvas pixel = %+v, want the full-size path to stay transparent", got)
	}
	if got := rgba.RGBAAt(21, 20); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("editor background = %+v, want white", got)
	}
	if got := rgba.RGBAAt(9, 32); got != (color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255}) {
		t.Fatalf("logo pixel = %+v, want #167abf", got)
	}
}

func TestRenderStyleSheetCascade(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   color.RGBA
	}{
		{
			name:   "class beats presentation attribute",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>.box{fill:#167abf}</style><rect class="box" fill="#ff0000" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "inline style beats class",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>.box{fill:#ff0000}</style><rect class="box" style="fill:#167abf" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "style element after the shape",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect class="box" width="10" height="10"/><style>.box{fill:#167abf}</style></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "grouped selectors",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>.a, .b { fill: #167abf }</style><rect class="b" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "element selector",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>rect { fill: #167abf }</style><rect width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "id selector",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>#mark{fill:#167abf}</style><rect id="mark" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "compound class requires every class",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>.a.b{fill:#ff0000}</style><rect class="a" fill="#167abf" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "descendant selector is ignored",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>.missing .box { fill: #ff0000 }</style><rect class="box" fill="#167abf" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "media rule is ignored",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>@media screen { .box { fill: #ff0000 } }</style><rect class="box" fill="#167abf" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "invalid declaration is ignored",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>.box{fill:inherit}</style><rect class="box" fill="#167abf" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "cdata style",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style><![CDATA[.box{fill:#167abf}]]></style><rect class="box" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "comment wrapped style",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style><!-- .box{fill:#167abf} --></style><rect class="box" width="10" height="10"/></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
		{
			name:   "parent class is inherited",
			source: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><style>.group{fill:#167abf}</style><g class="group"><rect width="10" height="10"/></g></svg>`,
			want:   color.RGBA{R: 0x16, G: 0x7a, B: 0xbf, A: 255},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rgba, err := Render(test.source, 10, 10)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if got := rgba.RGBAAt(5, 5); got != test.want {
				t.Fatalf("pixel = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestParseColorRejectsUnclosedRGB(t *testing.T) {
	for _, raw := range []string{"rgb(", "rgba(", "rgb(1,2,34", "rgba(1,2,3,0.5"} {
		if _, err := parseColor(raw); err == nil {
			t.Fatalf("parseColor(%q) succeeded, want error", raw)
		}
	}
	if _, err := Render(`<svg viewBox="0 0 10 10"><rect width="10" height="10" fill="rgb("/></svg>`, 10, 10); err == nil {
		t.Fatal("Render with unclosed rgb( succeeded, want error")
	}
}

// A length in an absolute unit is converted to the px the renderer works in. The unit
// used to be dropped, so width="1in" was read as one unit instead of 96.
func TestParseLengthConvertsAbsoluteUnits(t *testing.T) {
	for _, tt := range []struct {
		raw  string
		want float64
	}{
		{raw: "96", want: 96},
		{raw: "96px", want: 96},
		{raw: "1in", want: 96},
		{raw: "2.54cm", want: 96},
		{raw: "25.4mm", want: 96},
		{raw: "72pt", want: 96},
		{raw: "6pc", want: 96},
	} {
		got, err := parseLength(tt.raw)
		if err != nil {
			t.Fatalf("parseLength(%q): %v", tt.raw, err)
		}
		if math.Abs(got-tt.want) > 0.01 {
			t.Fatalf("parseLength(%q) = %v, want %v", tt.raw, got, tt.want)
		}
	}
}

// prismLauncherGrassIcon is the Inkscape SVG reported in Wox issue #4890.
// Its painted gradients keep their <stop> elements in separate gradients linked via xlink:href,
// including a forward reference (linearGradient56984 -> linearGradient56992).
const prismLauncherGrassIcon = `<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<svg width="24" height="24" version="1.1" viewBox="0 0 24 24" id="svg168" xml:space="preserve" xmlns:xlink="http://www.w3.org/1999/xlink" xmlns="http://www.w3.org/2000/svg">
  <defs id="defs172">
    <linearGradient id="linearGradient53203">
      <stop style="stop-color:#77563b;stop-opacity:1;" offset="0" id="stop53199" />
      <stop style="stop-color:#86674f;stop-opacity:1;" offset="1" id="stop53201" />
    </linearGradient>
    <linearGradient id="linearGradient29505">
      <stop style="stop-color:#99cd61;stop-opacity:1;" offset="0" id="stop29501" />
      <stop style="stop-color:#bccd61;stop-opacity:1;" offset="1" id="stop29503" />
    </linearGradient>
    <linearGradient xlink:href="#linearGradient53203" id="linearGradient56913" gradientUnits="userSpaceOnUse" x1="785" y1="26" x2="785" y2="6" gradientTransform="translate(-352)" />
    <linearGradient xlink:href="#linearGradient56992" id="linearGradient56984" x1="433" y1="11" x2="433" y2="20" gradientUnits="userSpaceOnUse" />
    <linearGradient id="linearGradient56992">
      <stop style="stop-color:#4d3f33;stop-opacity:0.5;" offset="0" id="stop56986" />
      <stop style="stop-color:#4d3f33;stop-opacity:0;" offset="1" id="stop56990" />
    </linearGradient>
    <linearGradient xlink:href="#linearGradient29505" id="linearGradient29507" x1="428" y1="14" x2="428" y2="4" gradientUnits="userSpaceOnUse" gradientTransform="translate(2,2)" />
  </defs>
  <g id="i_grass" transform="translate(-420,-4)">
    <path id="rect15088-9-1-7" style="fill:url(#linearGradient56913);stroke-linecap:square;stroke-linejoin:bevel;paint-order:stroke markers fill;stop-color:#000000" d="m 425,8 h 14 l 3,1 v 14 c 0,1.662 -1.338,3 -3,3 h -14 c -1.662,0 -3,-1.338 -3,-3 V 9 Z" />
    <rect style="fill:#ffffff;fill-opacity:0;stroke:none;stroke-width:0.264583;paint-order:stroke markers fill;stop-color:#000000" id="rect128412-7-4-8" width="24" height="24" x="420" y="4" />
    <path id="rect48773-2" style="opacity:0.268946;fill:#a88356;fill-opacity:1;stroke-linecap:square;stroke-linejoin:bevel;paint-order:stroke markers fill;stop-color:#000000" d="M 424.13672,8 C 424.05936,8.00781 424,8.07286 424,8.15234 V 9.84766 C 424,9.93244 424.06756,10 424.15234,10 h 1.69532 C 425.93244,10 426,9.93244 426,9.84766 V 8.15234 C 426,8.06756 425.93244,8 425.84766,8 h -1.69532 c -0.005,0 -0.0105,-5.2e-4 -0.0156,0 z m 10,2 C 434.05936,10.00781 434,10.07286 434,10.15234 v 1.69532 C 434,11.93244 434.06756,12 434.15234,12 h 1.69532 C 435.93244,12 436,11.93244 436,11.84766 V 10.15234 C 436,10.06756 435.93244,10 435.84766,10 h -1.69532 c -0.005,0 -0.0105,-5.2e-4 -0.0156,0 z m -8,4 C 426.05936,14.00781 426,14.07286 426,14.15234 v 1.69532 C 426,15.93244 426.06756,16 426.15234,16 h 1.69532 C 427.93244,16 428,15.93244 428,15.84766 V 14.15234 C 428,14.06756 427.93244,14 427.84766,14 h -1.69532 c -0.005,0 -0.0105,-5.2e-4 -0.0156,0 z m 13,2 C 439.05936,16.00781 439,16.07286 439,16.15234 v 1.69532 C 439,17.93244 439.06756,18 439.15234,18 h 1.69532 C 440.93244,18 441,17.93244 441,17.84766 V 16.15234 C 441,16.06756 440.93244,16 440.84766,16 h -1.69532 c -0.005,0 -0.0105,-5.2e-4 -0.0156,0 z m -7,2 C 432.05936,18.00781 432,18.07286 432,18.15234 v 1.69532 C 432,19.93244 432.06756,20 432.15234,20 h 1.69532 C 433.93244,20 434,19.93244 434,19.84766 V 18.15234 C 434,18.06756 433.93244,18 433.84766,18 h -1.69532 c -0.005,0 -0.0105,-5.2e-4 -0.0156,0 z m -9,2 C 423.05936,20.00781 423,20.07286 423,20.15234 v 1.69532 C 423,21.93244 423.06756,22 423.15234,22 h 1.69532 C 424.93244,22 425,21.93244 425,21.84766 V 20.15234 C 425,20.06756 424.93244,20 424.84766,20 h -1.69532 c -0.005,0 -0.0105,-5.2e-4 -0.0156,0 z m 15,2 C 438.05936,22.00781 438,22.07286 438,22.15234 v 1.69532 C 438,23.93244 438.06756,24 438.15234,24 h 1.69532 C 439.93244,24 440,23.93244 440,23.84766 V 22.15234 C 440,22.06756 439.93244,22 439.84766,22 h -1.69532 c -0.005,0 -0.0105,-5.2e-4 -0.0156,0 z m -9,2 C 429.05936,24.00781 429,24.07286 429,24.15234 v 1.69532 C 429,25.93244 429.06756,26 429.15234,26 h 1.69532 C 430.93244,26 431,25.93244 431,25.84766 V 24.15234 C 431,24.06756 430.93244,24 430.84766,24 h -1.69532 c -0.005,0 -0.0105,-5.2e-4 -0.0156,0 z" />
    <path id="rect56976" style="fill:url(#linearGradient56984);stroke-linecap:square;stroke-linejoin:bevel;paint-order:stroke markers fill;stop-color:#000000" d="m 425,8 h 7 7 l 3,1 v 14 l -3,3 h -14 l -3,-3 V 9 Z" />
    <path id="rect24023" style="fill:url(#linearGradient29507);fill-opacity:1;stroke:none;paint-order:stroke markers fill;stop-color:#000000" d="m 425,6 c -1.662,0 -3,1.3380037 -3,3 v 3 2 h 2 v -2 h 2 v 2 h 4 v 2 h 2 v -2 -2 -2 h 2 v 2 2 h 2 v -2 h 2 v 2 2 h 2 v -2 h 2 V 9 c 0,-1.6619983 -1.338,-3 -3,-3 h -7 z" />
  </g>
</svg>`

func TestRenderGradientHrefInheritanceIssue4890(t *testing.T) {
	rgba, err := Render(prismLauncherGrassIcon, 48, 48)
	if err != nil {
		t.Fatalf("render issue #4890 SVG: %v", err)
	}
	if corner := rgba.RGBAAt(0, 0); corner.A != 0 {
		t.Fatalf("corner pixel = %+v, want transparent", corner)
	}
	grass := rgba.RGBAAt(24, 10)
	if grass.A != 255 || !(grass.G > grass.R && grass.G > grass.B) {
		t.Fatalf("grass pixel = %+v, want opaque green", grass)
	}
	dirt := rgba.RGBAAt(24, 36)
	if dirt.A != 255 || !(dirt.R > dirt.G && dirt.G > dirt.B && dirt.R > 80) {
		t.Fatalf("dirt pixel = %+v, want opaque brown", dirt)
	}
}

func TestRenderGradientHrefBehaviors(t *testing.T) {
	t.Run("forward and chained href", func(t *testing.T) {
		const source = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 10 10">
			<defs>
				<linearGradient id="g1" xlink:href="#g2"/>
				<linearGradient id="g2" href="#g3"/>
				<linearGradient id="g3">
					<stop offset="0" stop-color="#22aa44"/>
					<stop offset="1" stop-color="#22aa44"/>
				</linearGradient>
			</defs>
			<rect width="10" height="10" fill="url(#g1)"/>
		</svg>`
		rgba, err := Render(source, 10, 10)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if got := rgba.RGBAAt(5, 5); got != (color.RGBA{R: 0x22, G: 0xaa, B: 0x44, A: 255}) {
			t.Fatalf("pixel = %+v, want #22aa44", got)
		}
	})

	t.Run("href beats xlink:href and own stops override inherited stops", func(t *testing.T) {
		const source = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="0 0 10 10">
			<defs>
				<linearGradient id="wrong"><stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#ff0000"/></linearGradient>
				<linearGradient id="right"><stop offset="0" stop-color="#0088ff"/><stop offset="1" stop-color="#0088ff"/></linearGradient>
				<linearGradient id="use" xlink:href="#wrong" href="#right"/>
				<linearGradient id="override" href="#wrong"><stop offset="0" stop-color="#00aa55"/><stop offset="1" stop-color="#00aa55"/></linearGradient>
			</defs>
			<rect x="0" y="0" width="5" height="10" fill="url(#use)"/>
			<rect x="5" y="0" width="5" height="10" fill="url(#override)"/>
		</svg>`
		rgba, err := Render(source, 10, 10)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		if got := rgba.RGBAAt(2, 5); got != (color.RGBA{R: 0x00, G: 0x88, B: 0xff, A: 255}) {
			t.Fatalf("href precedence pixel = %+v, want #0088ff", got)
		}
		if got := rgba.RGBAAt(7, 5); got != (color.RGBA{R: 0x00, G: 0xaa, B: 0x55, A: 255}) {
			t.Fatalf("override stops pixel = %+v, want #00aa55", got)
		}
	})

	t.Run("attribute inheritance, explicit default override, and cross-type isolation", func(t *testing.T) {
		const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">
			<defs>
				<linearGradient id="base" gradientUnits="userSpaceOnUse" spreadMethod="reflect" x1="2" y1="3" x2="8" y2="9" gradientTransform="translate(1,2)">
					<stop offset="0" stop-color="#ff0000"/>
					<stop offset="1" stop-color="#0000ff"/>
				</linearGradient>
				<linearGradient id="child" href="#base" gradientUnits="objectBoundingBox" spreadMethod="pad" x1="0"/>
				<radialGradient id="rbase" cx="0.25" cy="0.75" r="0.4">
					<stop offset="0" stop-color="#ff0000"/>
					<stop offset="1" stop-color="#0000ff"/>
				</radialGradient>
				<radialGradient id="rchild" href="#rbase"/>
				<radialGradient id="rfromlinear" href="#base"/>
			</defs>
		</svg>`
		icon, err := Parse(strings.NewReader(source))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		child := icon.gradients["child"]
		if child.Units != rasterx.ObjectBoundingBox || child.Spread != rasterx.PadSpread {
			t.Fatalf("child units/spread = %v/%v, want objectBoundingBox/pad", child.Units, child.Spread)
		}
		if child.Points[0] != 0 || child.Points[1] != 3 || child.Points[2] != 8 || child.Points[3] != 9 {
			t.Fatalf("child points = %v, want [0 3 8 9 0]", child.Points)
		}
		if child.Matrix.E != 1 || child.Matrix.F != 2 {
			t.Fatalf("child matrix = %+v, want translate(1,2)", child.Matrix)
		}
		rchild := icon.gradients["rchild"]
		if rchild.Points != ([5]float64{0.25, 0.75, 0.25, 0.75, 0.4}) {
			t.Fatalf("rchild points = %v, want fx/fy defaulting to inherited cx/cy", rchild.Points)
		}
		rfromlinear := icon.gradients["rfromlinear"]
		if len(rfromlinear.Stops) != 2 || rfromlinear.Units != rasterx.UserSpaceOnUse {
			t.Fatalf("rfromlinear stops/units = %d/%v, want 2/userSpaceOnUse", len(rfromlinear.Stops), rfromlinear.Units)
		}
		if rfromlinear.Points != ([5]float64{0.5, 0.5, 0.5, 0.5, 0.5}) {
			t.Fatalf("rfromlinear points = %v, want radial defaults (not linear coordinates)", rfromlinear.Points)
		}
	})

	t.Run("cyclic references terminate safely", func(t *testing.T) {
		const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">
			<defs>
				<linearGradient id="a" href="#b"/>
				<linearGradient id="b" href="#a"/>
				<linearGradient id="self" href="#self"/>
			</defs>
			<rect width="5" height="10" fill="url(#a)"/>
			<rect x="5" width="5" height="10" fill="url(#self)"/>
		</svg>`
		if _, err := Render(source, 10, 10); err != nil {
			t.Fatalf("render cyclic gradients: %v", err)
		}
	})
}
