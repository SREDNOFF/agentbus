package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// install.sh still installs the tools bundle a release up to 0.7.8 carries
// in its tarball, and never installs srt by npm.
func TestInstallKeepsTheOldBundle(t *testing.T) {
	t.Parallel()
	sh, err := os.ReadFile(filepath.Join(root(t), "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sh), "\ninstall_tools \"$dir\"\n") || strings.Contains(string(sh), "npm ") {
		t.Fatal("install.sh does not install the tools bundle, or runs npm")
	}
}
