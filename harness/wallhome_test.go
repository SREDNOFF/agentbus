package harness

import (
	"slices"
	"testing"
)

// Only agy runs in the session's home in a wall, and links its login file
// there.
func TestOnlyAgyRunsInTheSessionsHome(t *testing.T) {
	for _, h := range All() {
		i := h.Info()
		if i.WallHome != (i.Name == "agy") {
			t.Errorf("%s: WallHome %v", i.Name, i.WallHome)
		}
		if want := map[string][]string{"agy": {".gemini/antigravity-cli/antigravity-oauth-token", ".gemini/antigravity-unified-session"}}[i.Name]; !slices.Equal(i.HomeLinks, want) {
			t.Errorf("%s links %v", i.Name, i.HomeLinks)
		}
	}
}

// Only agy keeps its macOS login in the Keychain alone (agy 1.5.29,
// 2026-12-11), so only its walled turns end when no item is found; Claude
// Code has a file fallback. A harness that says so names its items.
func TestOnlyAgyKeepsItsLoginInTheKeychainAlone(t *testing.T) {
	for _, h := range All() {
		i := h.Info()
		if i.KeychainOnly != (i.Name == "agy") {
			t.Errorf("%s: KeychainOnly %v", i.Name, i.KeychainOnly)
		}
		if i.KeychainOnly && len(i.Keychain) == 0 {
			t.Errorf("%s: KeychainOnly with no Keychain item named", i.Name)
		}
		// A file the tool needs before it looks in the Keychain reaches a
		// session's home only as a link to the person's (HomeLinks), so the
		// start check reads the person's state.
		for _, f := range i.KeychainNeeds {
			if !i.KeychainOnly || !slices.Contains(i.HomeLinks, f) {
				t.Errorf("%s: KeychainNeeds %s without KeychainOnly, or not in HomeLinks", i.Name, f)
			}
		}
	}
}
