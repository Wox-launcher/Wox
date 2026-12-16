//go:build !darwin && !linux

package main

import "os"

func installShutdownSignalHandler(func(os.Signal)) {}
