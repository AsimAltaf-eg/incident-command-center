"""
Enhanced incidents_test module.
"""
package incidents

import "testing"

func TestReplayAndResolution(t *testing.T) {
	hub := NewHub(100)
	incident, err := hub.Create("API latency", "sev2")
	if err != nil {
		t.Fatal(err)
	}
	first, _ := hub.Append(incident.ID, "update", "asim", "investigating")
	second, _ := hub.Append(incident.ID, "resolved", "asim", "cache recovered")
	replay, _, cancel, err := hub.Subscribe(incident.ID, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if len(replay) != 1 || replay[0].ID != second.ID {
		t.Fatalf("unexpected replay: %#v", replay)
	}
	if got := hub.List()[0].Status; got != "resolved" {
		t.Fatalf("expected resolved status, got %q", got)
	}
}

func TestRingRetention(t *testing.T) {
	hub := NewHub(10)
	incident, _ := hub.Create("capacity", "sev3")
	for i := 0; i < 20; i++ {
		_, _ = hub.Append(incident.ID, "update", "test", "event")
	}
	replay, _, cancel, _ := hub.Subscribe(incident.ID, 0)
	cancel()
	if len(replay) != 10 {
		t.Fatalf("expected 10 retained events, got %d", len(replay))
	}
}

