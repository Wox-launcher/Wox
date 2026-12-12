package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"

	"wox/internal/localipc"
	"wox/privacy"
	"wox/util"
)

// The private listener is acquired before cleanup or database initialization.
// The kernel queues second launches while the primary UI is still starting.
func prepareStartupSession(ctx context.Context, supervisedChild bool) (net.Listener, error) {
	dir, err := util.ResolveWoxDataDirectory()
	if err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 10; attempt++ {
		listener, listenErr := localipc.Listen(dir, "instance")
		if listenErr == nil {
			if supervisedChild {
				err = privacy.PrepareAtStartupForSupervisedChild()
			} else {
				err = privacy.PrepareAtStartup()
			}
			if err != nil {
				listener.Close()
				return nil, err
			}
			return listener, nil
		}
		// A supervised bootstrap hands ownership to its child before UI startup.
		if !supervisedChild {
			if conn, dialErr := localipc.Dial(dir, "instance"); dialErr == nil {
				conn.Close()
				return nil, nil
			}
		}
		if attempt == 9 {
			return nil, fmt.Errorf("claim primary instance: %w", listenErr)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	return nil, net.ErrClosed
}

// Forward an empty list to show the launcher, or an ordered list of startup URLs.
func forwardLaunch(links []string) error {
	dir, err := util.ResolveWoxDataDirectory()
	if err != nil {
		return err
	}
	conn, err := localipc.Dial(dir, "instance")
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if err = json.NewEncoder(conn).Encode(links); err != nil {
		return err
	}
	var ack [1]byte
	_, err = io.ReadFull(conn, ack[:])
	return err
}

func serveLaunches(listener net.Listener, dispatch func([]string)) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		var links []string
		if json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&links) == nil {
			dispatch(links)
			_, _ = conn.Write([]byte{1})
		}
		conn.Close()
	}
}
