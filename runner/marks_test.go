package runner

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/staysup/agentbus/event"
	"github.com/staysup/agentbus/jobs"
)

func (w *outboxWorld) append(t *testing.T, evs ...event.Event) {
	t.Helper()
	for _, e := range evs {
		e.Time, e.Session, e.Turn = w.now, "s1", "t_1"
		if _, _, err := w.st.Append(e); err != nil {
			t.Fatal(err)
		}
	}
}

// The record a runner before 0.7.9 left in its outbox, of a turn on a key: its
// gateway kept each call, and control's relay recorded each too. The runner that
// starts after the upgrade sends none of the calls again, a file tool's included,
// so control has one event for each.
func TestOutboxOfAnOlderRunnerDoublesNoFileCall(t *testing.T) {
	w := newOutboxWorld(t)
	old := w.runner(t, http.NotFoundHandler(), nil)
	at := ownAttempt(old)
	at.a.OwnLogin = false
	old.registerAttempt(at)
	old.openOutbox(at)
	w.append(t, event.Event{ID: "start", Kind: event.TurnStarted},
		event.Event{ID: "write", Kind: event.ToolRequested, Exchange: "x-1", ToolID: "c1", ToolName: "Write", ToolInput: json.RawMessage(`{"file_path":"/x"}`)},
		event.Event{ID: "bash", Kind: event.ToolRequested, Exchange: "x-1", ToolID: "c2", ToolName: "Bash"},
		event.Event{ID: "end", Kind: event.RunEnded})
	control := &fakeControl{events: map[string]bool{}}
	w.runner(t, control, nil).drainOutbox(context.Background())
	if got := slices.Sorted(maps.Keys(control.events)); !slices.Equal(got, []string{"end", "start"}) {
		t.Errorf("control was sent %q, want the turn's own two events: its relay recorded the calls", got)
	}
	if n := w.entries(t); n != 0 {
		t.Errorf("%d attempts still in the outbox", n)
	}
}

// Control takes the kind from a runner, and a runner sends it of a relayed call.
func TestTheMarkGoesToControl(t *testing.T) {
	if !relayOnly[event.ToolOutside] || !jobs.RunnerKinds[event.ToolOutside] {
		t.Error("tool.outside does not reach control's record")
	}
}
