package settingsrpc

import (
	"context"
	"testing"
	"time"
	"wox/plugin"
)

func (s *testCore) WatchPluginSettingPage(_ context.Context, session, id, key string, publish func(plugin.SettingPageFrame) bool) func() {
	if publish(plugin.SettingPageFrame{DocumentID: id, Data: key, Sequence: 1}) && !publish(plugin.SettingPageFrame{DocumentID: id, Data: key, Sequence: 2}) {
		s.saved <- [3]string{session, id, key}
	}
	return func() { s.stopped <- struct{}{} }
}

// The renderer's decision crosses the wire before publication completes.
func TestSettingPageRPC(t *testing.T) {
	for _, disconnect := range []bool{false, true} {
		core, client := testSession(t)
		stop := client.WatchPluginSettingPage(context.Background(), "session", "fixture", "catalog", func(f plugin.SettingPageFrame) bool {
			return f.Sequence == 1 && f.DocumentID == "fixture" && f.Data == "catalog"
		})
		select {
		case data := <-core.saved:
			if data != [3]string{"session", "fixture", "catalog"} {
				t.Fatal(data)
			}
		case <-time.After(time.Second):
			t.Fatal("missing ack")
		}
		if disconnect {
			client.peer.Close()
		} else {
			stop()
		}
		select {
		case <-core.stopped:
		case <-time.After(time.Second):
			t.Fatal("subscription leaked")
		}
	}
}
