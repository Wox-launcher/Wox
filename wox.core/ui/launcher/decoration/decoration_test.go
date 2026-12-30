package decoration_test

import (
	"bytes"
	"testing"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/calendar"
	"wox/ui/launcher/decoration/internal/scenetest"
	ui "wox/ui/runtime"
)

// Rendering the same point in the timeline must give identical pixels after an idle trim.
func TestDecorationRebuildsImagesAfterIdle(t *testing.T) {
	for _, definition := range calendar.All() {
		t.Run(definition.ID, func(t *testing.T) {
			effect := definition.New()
			frame := decoration.Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 500, Height: definition.Height}, Scale: 2},
				Now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC), Elapsed: 11 * time.Minute, Density: 1, CornerRadius: 14, LauncherHeight: 200}
			draw := func() []byte {
				var list ui.DisplayList
				scenetest.Render(effect, &list, frame)
				scenetest.RenderForeground(effect, &list, frame)
				if list.ImageDrawCount() == 0 {
					t.Fatal("expected decorated frame")
				}
				renderer, err := ui.NewSoftwareRenderer(500, int(definition.Height))
				if err != nil {
					t.Fatal(err)
				}
				if err := renderer.Render(&list); err != nil {
					t.Fatal(err)
				}
				return renderer.RGBA().Pix
			}
			before := draw()
			effect.ReleaseImages()
			effect.ReleaseImages()
			if !bytes.Equal(before, draw()) {
				t.Fatal("redrawing after image release changed pixels")
			}
		})
	}
}

func TestDecorationReducedMotionStopsAnimation(t *testing.T) {
	for _, definition := range calendar.All() {
		t.Run(definition.ID, func(t *testing.T) {
			effect := definition.New()
			frame := decoration.Frame{
				FrameInfo:      ui.FrameInfo{Size: ui.Size{Width: 500, Height: definition.Height}, Scale: 2},
				Now:            time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
				Elapsed:        2 * time.Second,
				Density:        1,
				CornerRadius:   14,
				LauncherHeight: 200,
				ReducedMotion:  true,
			}
			var list ui.DisplayList
			result := scenetest.Render(effect, &list, frame)
			scenetest.RenderForeground(effect, &list, frame)
			if result.Animate {
				t.Fatalf("%s requested animation under ReducedMotion", definition.ID)
			}
			if list.ImageDrawCount() == 0 {
				t.Fatalf("%s rendered empty frame under ReducedMotion", definition.ID)
			}
		})
	}
}

func TestDecorationPrepareMatchesSynchronousRender(t *testing.T) {
	for _, definition := range calendar.All() {
		t.Run(definition.ID, func(t *testing.T) {
			req := decoration.PrepareRequest{Width: 500, Scale: 2, Density: 1, CornerRadius: 14, DarkTheme: true}
			frame := decoration.Frame{
				FrameInfo:      ui.FrameInfo{Size: ui.Size{Width: 500, Height: definition.Height}, Scale: 2},
				Now:            time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC),
				Elapsed:        3 * time.Second,
				Density:        1,
				CornerRadius:   14,
				LauncherHeight: 200,
				DarkTheme:      true,
			}

			render := func(e decoration.Scene) []byte {
				var list ui.DisplayList
				scenetest.Render(e, &list, frame)
				scenetest.RenderForeground(e, &list, frame)
				r, err := ui.NewSoftwareRenderer(500, int(definition.Height))
				if err != nil {
					t.Fatal(err)
				}
				if err := r.Render(&list); err != nil {
					t.Fatal(err)
				}
				return r.RGBA().Pix
			}

			syncEffect := definition.New()
			want := render(syncEffect)

			asyncEffect := definition.New()
			if !asyncEffect.NeedsPrepare(req) {
				t.Fatalf("%s expected NeedsPrepare to be true before warm-up", definition.ID)
			}
			done := make(chan func(), 1)
			go func() { done <- asyncEffect.Prepare(req) }()
			commit := <-done
			commit()
			if asyncEffect.NeedsPrepare(req) {
				t.Fatalf("%s expected NeedsPrepare to be false after Prepare commit", definition.ID)
			}
			if got := render(asyncEffect); !bytes.Equal(got, want) {
				t.Fatalf("%s background Prepare pixels differed from synchronous Draw", definition.ID)
			}
		})
	}
}
