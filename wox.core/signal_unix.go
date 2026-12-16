//go:build darwin || linux

package main

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// installShutdownSignalHandler routes termination signals to graceful shutdown
// while keeping the handler installed so repeated signals cannot kill cleanup.
func installShutdownSignalHandler(onSignal func(os.Signal)) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	var once sync.Once
	go func() {
		for sig := range signals {
			once.Do(func() {
				go onSignal(sig)
			})
		}
	}()
}
