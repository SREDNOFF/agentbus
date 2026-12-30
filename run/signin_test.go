package run

import (
	"strings"
	"testing"

	"github.com/staysup/agentbus/event"
	"github.com/staysup/agentbus/harness"
)

// #935: a person reads these sentences, so none names an API address. Each
// says where the login line is in the cockpit, and is never cut.
func TestAMissingLoginNamesNoAPIAddress(t *testing.T) {
	for _, h := range harness.All() {
		i := h.Info()
		for _, machine := range []string{"build-box", strings.Repeat("m", 255)} {
			for _, got := range []string{NotSignedInHome(i, machine), SignedOutHome(i, machine)} {
				if strings.Contains(got, "/api/") || strings.Contains(got, "GET ") {
					t.Errorf("%s: %q names an API address", i.Name, got)
				}
				if !strings.Contains(got, "the agent's page in the cockpit, under Sign-ins") {
					t.Errorf("%s: %q does not say where the login line is", i.Name, got)
				}
				if len(got) > event.ErrorLineMax {
					t.Errorf("%s: %d bytes, past an error's %d: %q", i.Name, len(got), event.ErrorLineMax, got)
				}
			}
		}
	}
}
