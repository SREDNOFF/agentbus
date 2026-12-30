//go:build integration

package run

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/staysup/agentbus/store"
	"github.com/staysup/agentbus/wall"
)

// needRealWall skips where srt cannot build a wall (inside another wall,
// as an agent's own Copy turn), and off macOS, where the wall records no
// refusal; AGENTBUS_WALL_REQUIRED=1 fails instead.
func needRealWall(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("the wall records refused writes on macOS only")
	}
	if p := wall.Probe(context.Background(), exec.LookPath, os.Environ()); p.Problem != "" {
		if os.Getenv("AGENTBUS_WALL_REQUIRED") != "" {
			t.Fatalf("srt cannot build a wall here: %s", p.Problem)
		}
		t.Skipf("srt cannot build a wall here: %s", p.Problem)
	}
}

// realSrtFamily is a real srt wall as the runner builds one, with what the
// runner adds that the other real-srt tests do not need: the machine's PATH
// (Config.WallPath). The test calls needRealWall first.
func realSrtFamily(t *testing.T, script string) (*Engine, *store.Store) {
	t.Helper()
	build, env := realSrt(t)
	return wallEngineEnv(t, script, build, env, func(c *Config) {
		c.WallPath = wall.MachinePath()
	})
}

// readIn is a file the turn left in folder, trimmed.
func readIn(folder, name string) string {
	b, _ := os.ReadFile(filepath.Join(folder, name))
	return strings.TrimSpace(string(b))
}

// The turn's temp variables, in a real wall (research 2026-12-11, families
// 5 and 6): a zsh here-document works (zsh writes it to $TMPPREFIX, not
// $TMPDIR: "can't create temp file for here document" before), and macOS
// tar of a file with an extended attribute exits 0 with no "extended
// attribute" line and leaves no file beside the temp folder (it joins
// $TMPDIR and tar.md.XXXXXX with no slash, so the turn's TMPDIR ends in
// one).
func TestRealSrtTempVariables(t *testing.T) {
	needRealWall(t)
	t.Setenv("HOME", realDir(t))
	script := `zsh -c 'cat <<END > heredoc
from a here-document
END' 2> heredoc-err; ` +
		`echo x > f; xattr -w com.agentbus.test yes f; tar -cf "$TMPDIR/a.tar" f 2> tar-err; echo $? > tar-code; echo done > done`
	e, st := realSrtFamily(t, script)
	folder, temp := realDir(t), realDir(t)
	turn, err := e.Start(Request{Harness: "opencode", Folder: folder, Boxed: true, Prompt: "hi"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	<-turn.Done()
	if readIn(folder, "done") != "done" {
		t.Fatalf("the turn did not run to its end in the wall\n%s", turnRecord(t, st, turn.ID))
	}
	if got := readIn(folder, "heredoc"); got != "from a here-document" {
		t.Errorf("the here-document printed %q (%s)", got, readIn(folder, "heredoc-err"))
	}
	if code, errs := readIn(folder, "tar-code"), readIn(folder, "tar-err"); code != "0" || strings.Contains(errs, "extended attribute") {
		t.Errorf("tar exited %s: %s", code, errs)
	}
	beside, _ := filepath.Glob(filepath.Join(temp, turn.Session+"tar.md.*"))
	if len(beside) > 0 {
		t.Errorf("tar left files beside the turn's temp folder: %v", beside)
	}
}

// Go's telemetry, in a real wall (family 4): go vet makes no refused write
// under Application Support/go and counts in the session's own cache
// (TEST_TELEMETRY_DIR). With the person's mode "off" it counts nothing,
// as outside the wall: the mode file is linked in.
func TestRealSrtGoTelemetry(t *testing.T) {
	needRealWall(t)
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go on PATH")
	}
	for _, mode := range []string{"", "off"} {
		t.Run("mode "+map[string]string{"": "unset", "off": "off"}[mode], func(t *testing.T) {
			home := realDir(t)
			t.Setenv("HOME", home)
			if mode != "" {
				dir := filepath.Join(home, goTelemetryHome(runtime.GOOS))
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "mode"), []byte(mode), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			script := `printf 'module m\n\ngo 1.21\n' > go.mod; printf 'package m\n\nfunc F() {}\n' > m.go; ` +
				`GOTOOLCHAIN=local '` + goBin + `' vet ./... > vet-out 2>&1; echo $? > vet-code; echo done > done`
			e, st := realSrtFamily(t, script)
			folder, cache := realDir(t), filepath.Join(realDir(t), "cache")
			turn, err := e.Start(Request{Harness: "opencode", Folder: folder, Boxed: true, Cache: cache, Prompt: "hi"})
			if err != nil {
				t.Fatalf("Start: %v", err)
			}
			<-turn.Done()
			if readIn(folder, "done") != "done" {
				t.Fatalf("the turn did not run to its end in the wall\n%s", turnRecord(t, st, turn.ID))
			}
			if code := readIn(folder, "vet-code"); code != "0" {
				t.Errorf("go vet exited %s: %s", code, readIn(folder, "vet-out"))
			}
			counts, _ := filepath.Glob(filepath.Join(cache, "go-telemetry", "local", "*.count"))
			if mode == "" && len(counts) == 0 {
				t.Errorf("no count file in the session's cache %s", filepath.Join(cache, "go-telemetry", "local"))
			}
			if mode == "off" && len(counts) > 0 {
				t.Errorf("telemetry off, yet go counted in the session's cache: %v", counts)
			}
		})
	}
}

// The developer tools ahead of /usr/bin, in a real wall (family 3): with
// HOME changed, git --version runs the real git, not the xcrun shim, so it
// prints no "couldn't create cache file" and the wall refuses no xcrun_db
// in the system's temp folder.
func TestRealSrtDeveloperToolsOnPath(t *testing.T) {
	needRealWall(t)
	if len(wall.MachinePath()) == 0 {
		t.Skip("xcode-select names no developer tools folder")
	}
	// The runner finds srt, and srt finds Node, on the runner's own PATH at
	// each start, so their folders stay on the narrow PATH, after the
	// system folders.
	path := "/usr/bin:/bin:/usr/sbin:/sbin"
	for _, tool := range []string{"srt", "node"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		path += ":" + filepath.Dir(p)
	}
	t.Setenv("HOME", realDir(t))
	t.Setenv("PATH", path)
	e, st := realSrtFamily(t, `command -v git > which-git; git --version > git-out 2> git-err; echo done > done`)
	folder := realDir(t)
	turn, err := e.Start(Request{Harness: "opencode", Folder: folder, Boxed: true, Prompt: "hi"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	<-turn.Done()
	if readIn(folder, "done") != "done" {
		t.Fatalf("the turn did not run to its end in the wall\n%s", turnRecord(t, st, turn.ID))
	}
	if which := readIn(folder, "which-git"); which != filepath.Join(wall.MachinePath()[0], "git") {
		t.Errorf("git is %s, want the developer tools' %s", which, filepath.Join(wall.MachinePath()[0], "git"))
	}
	if errs := readIn(folder, "git-err"); strings.Contains(errs, "cache file") || !strings.HasPrefix(readIn(folder, "git-out"), "git version") {
		t.Errorf("git --version: %q, stderr %q", readIn(folder, "git-out"), errs)
	}
}

// The xcrun shim run by its /usr/bin path, in a real wall: a shell profile
// that puts /usr/bin back ahead of the developer tools runs it, and with
// HOME changed it misses its cache. It keeps that cache in the session's
// own (xcrun_db), so the wall refuses no xcrun_db in the system's temp
// folder, while a write of the turn's own there is still refused and
// recorded (the record's largest noise, 1,266 of 1,659, 2026-12-21).
func TestRealSrtXcrunCacheInTheSessionCache(t *testing.T) {
	needRealWall(t)
	if _, err := os.Stat("/usr/bin/xcrun"); err != nil {
		t.Skip("no xcrun on this machine")
	}
	t.Setenv("HOME", realDir(t))
	script := `/usr/bin/git --version > git-out 2> git-err; ` +
		`touch "$(getconf DARWIN_USER_TEMP_DIR)agentbus-wall-probe" 2> /dev/null; echo done > done`
	e, st := realSrtFamily(t, script)
	folder, cache := realDir(t), filepath.Join(realDir(t), "cache")
	turn, err := e.Start(Request{Harness: "opencode", Folder: folder, Boxed: true, Cache: cache, Prompt: "hi"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	<-turn.Done()
	if readIn(folder, "done") != "done" {
		t.Fatalf("the turn did not run to its end in the wall\n%s", turnRecord(t, st, turn.ID))
	}
	if !strings.HasPrefix(readIn(folder, "git-out"), "git version") {
		t.Errorf("git --version: %q, stderr %q", readIn(folder, "git-out"), readIn(folder, "git-err"))
	}
	if _, err := os.Stat(filepath.Join(cache, "xcrun_db")); err != nil {
		t.Errorf("no xcrun cache in the session's cache, so xcrun_db did not reach the walled git: %v", err)
	}
}
