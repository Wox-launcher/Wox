package audio

import (
	"os"
	"runtime"
	"testing"
	"wox/util/audio/testdata/runloop"
)

func init() { runtime.LockOSThread() }

// AVPlayer publishes readiness and seek completions on the main queue.
// The production window loop normally drains it on the process' first thread.
func TestMain(m *testing.M) {
	done := make(chan int, 1)
	go func() { done <- m.Run() }()
	for {
		select {
		case status := <-done:
			os.Exit(status)
		default:
			runloop.Pump()
		}
	}
}
