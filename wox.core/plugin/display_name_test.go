package plugin

import (
	"context"
	"testing"
)

func TestResolvePluginDisplayNameEmptyID(t *testing.T) {
	if got := ResolvePluginDisplayName(context.Background(), "  "); got != "" {
		t.Fatalf("empty id = %q, want empty", got)
	}
}

func TestResolvePluginDisplayNameUnknownID(t *testing.T) {
	id := "aaaaaaaa-0000-4000-8aaa-000000000001"
	if got := ResolvePluginDisplayName(context.Background(), id); got != id {
		t.Fatalf("unknown id = %q, want %q", got, id)
	}
}

func TestResolvePluginDisplayNameUsesInstalledInstance(t *testing.T) {
	id := "cloud-sync-progress-name-test"
	manager := GetPluginManager()
	if !manager.lifecycle.appendPluginInstance(&Instance{
		Metadata: Metadata{Id: id, Name: "Gloss"},
	}) {
		t.Fatal("failed to register test plugin instance")
	}
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(instance *Instance) bool {
			return instance != nil && instance.Metadata.Id == id
		})
	})

	if got := ResolvePluginDisplayName(context.Background(), id); got != "Gloss" {
		t.Fatalf("installed name = %q, want Gloss", got)
	}
}
