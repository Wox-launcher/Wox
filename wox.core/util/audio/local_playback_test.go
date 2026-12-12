package audio

import (
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// FFmpeg is only an optional test fixture generator. The decoder under test
// must be the installed platform backend, including on machines without WebView.
func TestLocalPlaybackPrerollAndSeek(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no test fixture generator")
	}
	for _, video := range []bool{false, true} {
		ext := ".wav"
		if video {
			ext = ".mp4"
		}
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "测试 #1"+ext)
			args := []string{"-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-t", "3"}
			if video {
				args = []string{"-loglevel", "error", "-f", "lavfi", "-i", "color=red:size=160x90:rate=24:d=1", "-f", "lavfi", "-i", "color=blue:size=160x90:rate=24:d=2", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0", "-c:v", "libx264", "-pix_fmt", "yuv420p"}
			}
			if out, err := exec.CommandContext(t.Context(), ffmpeg, append(args, path)...).CombinedOutput(); err != nil {
				t.Skipf("fixture encoder: %v %s", err, out)
			}
			failures := make(chan string, 1)
			handle, err := DefaultBackend().StartMedia(t.Context(), MediaStartOptions{Source: path, Video: video, StartPaused: true, Volume: 0}, BackendCallbacks{OnState: func(state State, msg string) {
				if state == StateError {
					select {
					case failures <- msg:
					default:
					}
				}
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer handle.Stop()
			player := handle.(LocalPlayback)
			wait := func(what string, ok func() bool) {
				t.Helper()
				until := time.Now().Add(6 * time.Second)
				for !ok() {
					select {
					case msg := <-failures:
						t.Fatal(msg)
					default:
					}
					if time.Now().After(until) {
						t.Fatalf("timeout waiting for %s: position %f duration %f", what, player.PositionSeconds(), player.DurationSeconds())
					}
					time.Sleep(20 * time.Millisecond)
				}
			}
			wait("metadata", func() bool { return player.DurationSeconds() > 2.9 })
			if video {
				wait("first frame", func() bool {
					f := player.VideoFrame()
					return f != nil && f.Rect.Dx() == 160 && f.Rect.Dy() == 90 && f.RGBAAt(50, 50).R > 190
				})
			}
			time.Sleep(100 * time.Millisecond)
			if player.PositionSeconds() > 0.08 {
				t.Fatal("preview auto-played")
			}
			if err := player.Seek(1.5); err != nil {
				t.Fatal(err)
			}
			wait("paused seek", func() bool { return math.Abs(player.PositionSeconds()-1.5) < 0.1 })
			if video {
				wait("seeked frame", func() bool {
					f := player.VideoFrame()
					return f != nil && f.RGBAAt(50, 50).B > 190
				})
			}
			if err := player.Resume(); err != nil {
				t.Fatal(err)
			}
			wait("playback", func() bool { return player.PositionSeconds() > 1.65 })
			if err := player.Pause(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
