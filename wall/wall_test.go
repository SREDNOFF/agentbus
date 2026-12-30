package wall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tools.lock reads, names a sum for each platform and the srt of Version,
// and a lock with a line it does not know is refused. A git is such a line:
// no bundle holds one since bundle 3.
func TestToolsLock(t *testing.T) {
	l, err := ParseLock(lockText)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"darwin_arm64", "darwin_amd64", "linux_arm64", "linux_amd64"} {
		if !sumShape.MatchString(l.Sums[p]) {
			t.Errorf("tools.lock has no sum for %s", p)
		}
	}
	if l.Srt != Version || l.Bundle < 1 || l.Rg == "" || l.Bwrap == "" || l.Socat == "" || l.Builder == "" {
		t.Errorf("tools.lock: %+v", l)
	}
	// Bundle 2 is 0.7.6's, which holds a git. A build that looked in its
	// folder would refuse it, or have an install replace it.
	if l.Bundle < 3 {
		t.Errorf("tools.lock: bundle %d, whose folder an older AgentBus uses", l.Bundle)
	}
	for _, bad := range []string{
		"bundle 1\nnode 22.0.0\nsrt 0.0.83\nwindows_amd64 " + strings.Repeat("a", 64),
		"bundle 1\nnode 22.0.0\nsrt 0.0.83\ndarwin_arm64 abc",
		"bundle 1\nnode 22.0.0\nsrt 0.0.83\nnpm 10.0.0",
		"node 22.0.0\nsrt 0.0.83",
		"bundle 1\nnode 22.0.0\nsrt 0.0.83\ngit 2.56.1",
		"bundle 1\nnode 22.0.0\nsrt 0.0.83\nbuilder alpine:3.22",
	} {
		if _, err := ParseLock(bad); err == nil {
			t.Errorf("ParseLock(%q) passed", bad)
		}
	}
}

// A bundle's Sum changes with a file changed, a file added or an execute bit
// taken away, and a link in it is an error.
func TestSumSeesEveryChange(t *testing.T) {
	bundle := func(t *testing.T) string {
		root := t.TempDir()
		for f, mode := range map[string]os.FileMode{"node/bin/node": 0o755, "srt/index.js": 0o644} {
			p := filepath.Join(root, f)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(f), mode); err != nil {
				t.Fatal(err)
			}
		}
		return root
	}
	want, err := Sum(bundle(t))
	if err != nil || !sumShape.MatchString(want) {
		t.Fatalf("Sum: %q %v", want, err)
	}
	if again, err := Sum(bundle(t)); err != nil || again != want {
		t.Fatalf("the same bundle elsewhere: %q %v, want %q", again, err, want)
	}
	for name, spoil := range map[string]func(root string) error{
		"a file changed": func(root string) error {
			return os.WriteFile(filepath.Join(root, "node/bin/node"), []byte("another"), 0o755)
		},
		"a file added":              func(root string) error { return os.WriteFile(filepath.Join(root, "srt/extra.js"), nil, 0o644) },
		"an execute bit taken away": func(root string) error { return os.Chmod(filepath.Join(root, "node/bin/node"), 0o644) },
		"a link":                    func(root string) error { return os.Symlink("/bin/sh", filepath.Join(root, "node/bin/sh")) },
	} {
		root := bundle(t)
		if err := spoil(root); err != nil {
			t.Fatal(err)
		}
		if got, err := Sum(root); err == nil && got == want {
			t.Errorf("%s: the sum is the same", name)
		}
	}
}
