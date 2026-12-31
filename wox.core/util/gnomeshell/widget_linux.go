package gnomeshell

import (
	"context"

	"github.com/godbus/dbus/v5"
	"wox/util"
)

// Keep subscriptions across peer reconnects after Shell unloads extensions on lock.
var widgetMoves = util.NewHashMap[string, func(int32, int32)]()

// PlaceWidget works both before map and when snapping an existing widget.
func PlaceWidget(appID string, x, y int32) error {
	return call(context.Background(), "PlaceWidget", timeout, appID, x, y).Err
}

// WatchWidgetMoves reports completed compositor moves in logical desktop coordinates.
func WatchWidgetMoves(appID string, moved func(int32, int32)) func() {
	widgetMoves.Store(appID, moved)
	return func() { widgetMoves.Delete(appID) }
}

// EnsureWidgetConnection restores the signal channel before a native drag.
func EnsureWidgetConnection() error {
	_, err := connection(context.Background())
	return err
}

// The peer closes its signal channels on disconnect. Never block the D-Bus reader on UI work.
func listenForWidgetMoves(conn *dbus.Conn) {
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	go func() {
		for event := range signals {
			if event.Path != object || event.Name != iface+".WidgetMoved" {
				continue
			}
			var id string
			var x, y int32
			if dbus.Store(event.Body, &id, &x, &y) != nil {
				continue
			}
			if moved, ok := widgetMoves.Load(id); ok {
				moved(x, y)
			}
		}
	}()
}
