package run

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/staysup/agentbus/harness"
	"github.com/staysup/agentbus/settings"
	"github.com/staysup/agentbus/store"
)

// homeEngine is a runner with homes for the sessions that need one:
// personal is agentbus up's, and a compute runner's (personal false) makes a
// home for every turn on a key.
func homeEngine(t *testing.T, personal bool) (e *Engine, home, homes string) {
	t.Helper()
	home, data, copies := realTemp(t), realTemp(t), realTemp(t)
	t.Setenv("HOME", home)
	// A CLI's state is looked up here before HOME (CLAUDE_CONFIG_DIR, CODEX_HOME): the
	// person's own folders must never change a test (#408).
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	homes = filepath.Join(copies, ".homes")
	path := filepath.Join(t.TempDir(), settings.PolicyFile)
	writePerm(t, path, "")
	st, err := store.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e, err = New(Config{TurnTempRoot: testTurnTempRoot(t), TurnTempOwner: "test", Store: st, BaseURL: "http://127.0.0.1:1", ToolsFiles: t.TempDir(), Settings: settings.NewFiles(filepath.Dir(path)),
		Personal: personal, Homes: homes, HomesMade: filepath.Join(data, "homes-made"),
		Wire: func(string, string, Access) (Launch, error) {
			return Launch{Path: "/bin/sh", Env: os.Environ()}, nil
		},
		Logf: func(string, ...any) {}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.StopAll)
	return e, home, homes
}

func realTemp(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func h(t *testing.T, name string) harness.Harness {
	t.Helper()
	x, ok := harness.Get(name)
	if !ok {
		t.Fatalf("no harness %s", name)
	}
	return x
}

// linkHome never follows a link a turn left in the session's home out of
// it: a .gemini that points at a project gets no link put into the project.
// A link already right is kept; a file a turn put at the name goes.
func TestLinkHomeStaysInTheHome(t *testing.T) {
	realHome, sessionHome, project := realTemp(t), realTemp(t), realTemp(t)
	rel := ".gemini/antigravity-cli/antigravity-oauth-token"
	login := filepath.Join(realHome, rel)
	if err := os.MkdirAll(filepath.Dir(login), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(login, []byte("token"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(project, filepath.Join(sessionHome, ".gemini")); err != nil {
		t.Fatal(err)
	}
	if err := linkHome(sessionHome, realHome, []string{rel}); err == nil {
		t.Error("a link out of the session's home was followed")
	}
	if entries, _ := os.ReadDir(project); len(entries) != 0 {
		t.Fatalf("the project got %v", entries)
	}
	os.Remove(filepath.Join(sessionHome, ".gemini"))
	// A file a turn put where the link goes.
	if err := os.MkdirAll(filepath.Join(sessionHome, filepath.Dir(rel)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessionHome, rel), []byte("planted"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := linkHome(sessionHome, realHome, []string{rel}); err != nil {
			t.Fatal(err)
		}
		if to, err := os.Readlink(filepath.Join(sessionHome, rel)); err != nil || to != login {
			t.Fatalf("the link: %q %v", to, err)
		}
	}
	// A login the person does not have is not linked.
	if err := linkHome(sessionHome, realHome, []string{".nothing/here"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(sessionHome, ".nothing")); err == nil {
		t.Error("a link to a missing login was made")
	}
}
