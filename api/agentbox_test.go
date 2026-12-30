package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/staysup/agentbus/agents/agentstest"
	"github.com/staysup/agentbus/packages/packagestest"
	"github.com/staysup/agentbus/queue"
)

// Every agent runs without the box, and every reply says so, whatever word the
// request names. A word is taken with a warning that it is not used;
// leaving it out, or null, says nothing.
func TestEveryAgentIsMadeWithNoBox(t *testing.T) {
	t.Parallel()
	const byHand = `"harness":"claude","access":"subscription","mode":"direct"`
	e := newJobsEnv(t)
	withAgents(t, e)
	for i, c := range []struct {
		name, body string
		warns      bool
	}{
		{"not said", ``, false},
		{"null", `,"box":null`, false},
		{"none", `,"box":"none"`, true},
		{"empty, which was the box", `,"box":""`, true},
		{"asker", `,"box":"asker"`, true},
	} {
		check := func(how string, ag SavedAgent) {
			t.Helper()
			said := strings.Join(ag.Warnings, "; ")
			if want := map[bool]string{true: boxNotUsed}[c.warns]; ag.Box != "none" || said != want {
				t.Errorf("%s, %s: box %q, warnings %q; want none, %q", how, c.name, ag.Box, said, want)
			}
			if stored, err := e.api.cfg.Agents.Get(ag.ID); err != nil || stored.Box != "none" {
				t.Errorf("%s, %s: stored box %q, %v", how, c.name, stored.Box, err)
			}
		}
		made := saveAgent(t, e, "POST", "/api/v0/agents", packagestest.Agent(fmt.Sprintf(`{"name":"A%d",%s%s}`, i, byHand, c.body)))
		check("made", made)
		check("edited", saveAgent(t, e, "PUT", "/api/v0/agents/"+string(made.ID), fmt.Sprintf(`{"name":"A%d","harness":"claude","access":"subscription"%s}`, i, c.body)))
	}
	// A package's agent names no box of its own: the request beside it may.
	servePackage(t, e, "1", roleNeeds)
	for body, warns := range map[string]string{``: "", `,"box":"none"`: boxNotUsed} {
		ag := saveAgent(t, e, "POST", "/api/v0/agents", fmt.Sprintf(`{"from":{"package":"test_role"},"name":"Role %d"%s}`, len(body), body))
		if said := strings.Join(ag.Warnings, "; "); ag.Box != "none" || strings.Contains(said, "box: AgentBus takes") != (warns != "") || !strings.Contains(said, warns) {
			t.Errorf("a package with %q: box %q, warnings %q; want none, %q", body, ag.Box, ag.Warnings, warns)
		}
	}
}

// Another word is refused, as before.
func TestABoxNobodyKnowsIsRefused(t *testing.T) {
	t.Parallel()
	e := newJobsEnv(t)
	withAgents(t, e)
	code, raw := with(t, e, token, "POST", "/api/v0/agents", packagestest.Agent(`{"name":"B","harness":"claude","access":"subscription","mode":"direct","box":"wall"}`))
	var no struct{ Error string }
	if json.Unmarshal([]byte(raw), &no) != nil || code != http.StatusBadRequest || !strings.HasPrefix(no.Error, `box must be none, asker or ""`) {
		t.Fatalf("%d %s", code, raw)
	}
}

// An agent stored with a box, or with the asker's, keeps its id, its key and its home. Its
// replies say it has none, its turns run in none, and no edit rewrites the stored word.
func TestAnAgentStoredWithABoxRunsWithNone(t *testing.T) {
	t.Parallel()
	for _, word := range []string{"", "asker"} {
		e := newJobsEnv(t)
		withAgents(t, e)
		was := saveAgent(t, e, "POST", "/api/v0/agents", packagestest.Agent(`{"name":"Old","harness":"claude","access":"subscription","mode":"direct","home":"agent"}`))
		_, e.api.cfg.Agents = agentstest.SavedBoxed(t, e.q, e.api.cfg.Agents, was.ID, word)
		_, raw := with(t, e, token, "GET", "/api/v0/agents/"+string(was.ID), "")
		var got SavedAgent
		if json.Unmarshal([]byte(raw), &got) != nil || got.ID != was.ID || got.KeyID != was.KeyID || got.Home != "agent" || got.Box != "none" {
			t.Errorf("stored %q: read as %s", word, raw)
		}
		turn := startTurnOf(t, e, e.newSession(t, t.TempDir(), false), was.ID)
		jobs, err := e.q.JobsByTurns(queue.DefaultTeam, []string{turn})
		if err != nil {
			t.Fatal(err)
		}
		if sp := jobs[turn].Spec; sp.AgentBox != "none" || sp.AgentID != was.ID || sp.AgentHome != queue.HomeAgent {
			t.Errorf("stored %q: its turn: %+v", word, sp)
		}
		saveAgent(t, e, "PUT", "/api/v0/agents/"+string(was.ID), `{"name":"Newer","harness":"claude","access":"subscription","home":"agent"}`)
		if after, err := e.api.cfg.Agents.Get(was.ID); err != nil || after.Name != "Newer" || after.Box != word {
			t.Errorf("stored %q: after an edit %+v, %v", word, after, err)
		}
	}
}
