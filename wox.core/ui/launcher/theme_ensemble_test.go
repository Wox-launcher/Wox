package launcher

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
	"wox/common"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

const orbitScene = `{"SchemaVersion":3,"ThemeId":"orbit","ThemeName":"Orbit","MinWoxVersion":"2.5.5","Base":{"BackgroundColor":"#101820","TextColor":"#ffffff","AccentColor":"#7effee"},
 "Surfaces":{"App":{"WoxView":{"OuterDecoration":{"Insets":{"Left":16,"Top":16,"Right":16,"Bottom":16},"View":{"version":1,"root":{"type":"stack","children":[{"type":"view","props":{"style":{"width":1,"height":1}}}]}}}}}},
 "Motion":{"Clips":{"orbit":{"Region":"App","Layer":"OuterDecoration","DurationMs":1000,"Path":{"Kind":"Contour","Size":12},"View":{"version":1,"root":{"type":"view","props":{"style":{"width":12,"height":12,"backgroundColor":"#ff0000"}}}}}},
 "Rules":[{"On":"Show","Run":{"Repeat":"WhileVisible","Do":{"Choose":[{"Weight":2,"Do":{"Play":"orbit"}},{"Weight":1,"Do":{"DelayMs":1000}}]}}}]}}`

// Accessory-only motion must advance between launcher frames. Check a
// full rotation, a random idle interval, and cancellation for reduced motion.
func TestExteriorMotionChoice(t *testing.T) {
	th := parseThemeMotionExample(t, []byte(orbitScene))
	for _, change := range [][2]string{{`"Weight":2`, `"Weight":0`}, {`"Region":"App"`, `"Region":"Toolbar"`}, {`"DelayMs":1000`, `"DelayMs":0`}, {`"Layer":"OuterDecoration"`, `"Layer":"invalid"`}} {
		if _, err := common.ParseThemeDocument([]byte(strings.Replace(orbitScene, change[0], change[1], 1)), themeMotionMinVersion); err == nil {
			t.Fatal(change)
		}
	}
	m := newThemeMotion(fromCoreTheme(th).Surfaces, true, false, func(ui.Rect) {})
	defer m.stop()
	m.random = rand.New(rand.NewPCG(8, 9))
	m.accessory.invalidate = func(ui.Rect) {}
	start := time.Now().Add(time.Hour)
	m.advanceSequence(start, "", false, false, false)
	m.update(start, "", "", "", m.controls, false)
	if m.sequence.outer == nil || len(m.sequence.active) != 0 || len(m.sequence.wake) != 0 {
		t.Fatal("exterior clip attached to owner")
	}
	clip := m.sequence.outer.drawings["orbit"]
	if clip == nil || clip.head != nil {
		t.Fatal("owner prepared an exterior drawing before its first paint")
	}
	active, idle := 0, 0
	for i := 0; i < 32; i++ {
		m.sampleTime = start.Add(time.Duration(i) * time.Second)
		paint := func() ui.Rect { return m.recordOuter(ui.Rect{Width: 180, Height: 120}, 1, 1.5).InkBounds() }
		first := paint()
		if first != paint() {
			t.Fatal("choice changed on repaint")
		}
		m.sampleTime = m.sampleTime.Add(250 * time.Millisecond)
		second := paint()
		if first.Width == 0 {
			idle++
			if second.Width != 0 {
				t.Fatal("choice changed mid-iteration")
			}
		} else {
			active++
			if first == second || first.Y > 16 || second.X < 120 {
				t.Fatalf("contour failed %+v %+v", first, second)
			}
		}
	}
	if clip.head == nil || active == 0 || idle == 0 || m.accessory.timer == nil || m.main.timer != nil {
		t.Fatal("unexpected choice or timer", active, idle)
	}
	reduced := newThemeMotion(fromCoreTheme(th).Surfaces, true, true, nil)
	defer reduced.stop()
	if reduced.sequence != nil {
		t.Fatal("reduced motion started a sequence")
	}
}

// A clip override must name a clip on the unique persistent sprite.
func TestClipBinding(t *testing.T) {
	const layer = `{"App":{"WoxView":{"Background":{"View":{"version":1,"root":{"type":"sprite","key":"icon","props":{"source":{"imageType":"asset","imageData":"sprite.png"},"columns":2,"rows":1,"clips":[{"name":"open","fps":2,"frames":[0,1]}]}}},"Triggers":{"Animations":[{"Target":"icon","On":"Show","Clip":"open","Timeline":{"duration":1000,"keyframes":[{"at":0},{"at":1000}]}}]}}}}}`
	for _, clip := range []string{"open", "missing"} {
		var defs common.ThemeSurfaces
		if err := json.Unmarshal([]byte(strings.Replace(layer, `"Clip":"open"`, `"Clip":"`+clip+`"`, 1)), &defs); err != nil {
			t.Fatal(err)
		}
		if err := defs.Validate(); (clip == "open") != (err == nil) {
			t.Fatal(clip, err)
		}
		if clip != "open" {
			continue
		}
		def := defs["App"].WoxView.Background
		steady, err := woxview.ParseDecoration(def.View)
		if err != nil {
			t.Fatal(err)
		}
		layer := motionLayer{steady: steady}
		layer.startAnimation(&def.Triggers.Animations[0])
		start := time.Now().Add(time.Hour)
		for _, ms := range []int{0, 500, 1000} {
			clock := motionClock{invalidate: func(ui.Rect) {}}
			layer.sampleAnimations(start.Add(time.Duration(ms)*time.Millisecond), &clock, ui.Rect{})
			pose, found := layer.poses["icon"]
			due := clock.due
			clock.stop()
			if ms == 1000 {
				if found || !due.IsZero() {
					t.Fatal("expired override kept the window awake")
				}
			} else if !pose.OverrideSprite || pose.SpriteFrame != ms/500 || due.Sub(start) != time.Duration(ms+500)*time.Millisecond {
				t.Fatal("unexpected sprite frame or wake", pose, due.Sub(start))
			}
		}
	}
}
