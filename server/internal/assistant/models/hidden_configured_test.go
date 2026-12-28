package models

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/nwverse/persona/server/internal/assistantwire"
	"github.com/nwverse/persona/server/internal/proto"
	"github.com/nwverse/persona/server/internal/rpc"
)

func hiddenLauncherMachine(t *testing.T) (*Component, assistantwire.Device) {
	t.Helper()
	h := newHealthCleanupHost(t)
	h.standalone = true
	dev := assistantwire.Device{ID: "box", Online: true, Reachable: true}
	h.SetDevices(dev)
	if err := h.MemStore().PutSetting(t.Context(), LaunchersHiddenKey, []string{"work", "removed"}); err != nil {
		t.Fatal(err)
	}
	h.HandleCalls(func(_ context.Context, target, method string, _ any) (any, error) {
		if target == dev.ID && method == assistantwire.DeviceLaunchersList {
			return map[string]any{"launchers": []proto.Launcher{{Name: "work", Source: "zshrc"}, {Name: "other", Source: "zshrc"}}}, nil
		}
		return nil, assistantwire.ErrNoDevice
	})
	c := New(h)
	c.discoveredAllowAll = true
	return c, dev
}

func TestHiddenConfiguredAgentStart(t *testing.T) {
	c, dev := hiddenLauncherMachine(t)
	ctx := t.Context()
	if err := c.ExplicitAgentLauncherRefusal(ctx, dev.ID, "work"); err != nil {
		t.Errorf("installed hidden launcher refused: %v", err)
	}
	err := c.ExplicitAgentLauncherRefusal(ctx, dev.ID, "removed")
	refusal, ok := err.(*rpc.Error)
	if !ok || refusal.Code != proto.CodeLauncherMissing {
		t.Fatalf("missing launcher refusal = %v", err)
	}
	var payload struct {
		Available []string `json:"available_launchers"`
	}
	if err := json.Unmarshal(refusal.Data, &payload); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(payload.Available, []string{"other"}) {
		t.Fatalf("alternatives = %v", payload.Available)
	}
}

func TestHiddenConfiguredHealth(t *testing.T) {
	c, dev := hiddenLauncherMachine(t)
	ctx := t.Context()
	for _, name := range []string{"work", "removed"} {
		c.RecordHealth(ctx, dev.ID, name, HealthResult{Source: HealthSourceStart, Kind: ErrKindAuth, Err: "sign-in failed"})
	}
	_, eligible := c.CheckMachine(ctx, dev, HealthConfig{Interval: time.Hour}, false, "")
	if slices.Contains(eligible, "work") {
		t.Error("hidden launcher entered automatic repair")
	}
	if _, ok := c.LauncherHealth(ctx, dev.ID, "removed"); ok {
		t.Error("removed launcher retained")
	}
	if r, ok := c.LauncherHealth(ctx, dev.ID, "work"); !ok || r.Kind != ErrKindAuth {
		t.Fatal("lost the hidden launcher's start failure")
	}
}
