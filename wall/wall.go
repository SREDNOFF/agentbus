// Package wall is what is left of the wall AgentBus put around a turn's
// processes up to 0.7.8, built with sandbox-runtime (srt): the tools bundle's
// lock (tools.lock), the versions it pins, and its sum (Sum), which
// tools/pack-tools.sh and tools/toolsum use. No turn runs in a wall since
// 0.7.9, and agentbus imports nothing of it.
//
// It imports nothing of the module.
package wall

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	// Package and Version are the srt the tools bundle holds, as
	// packaging/srt pins it.
	Package = "@anthropic-ai/sandbox-runtime"
	Version = "0.0.83"
	// Node is the oldest Node.js srt runs on (its package's engines field).
	Node = "22.12.0"
)

// tools.lock is compiled in. It names the bundle's number, the version of
// each tool it holds, what it is made from, and per platform the SHA-256 of
// the bundle unpacked (Sum). tools/pack-tools.sh builds the bundles from the
// same file.
//
//go:embed tools.lock
var lockText string

// Lock is tools.lock read.
type Lock struct {
	// Bundle is the bundle's own number, not AgentBus's version.
	Bundle int
	// Node and Srt are the versions the bundle holds.
	Node, Srt string
	// Rg, Bwrap and Socat are the Linux bundles' tools. Builder is the image
	// tools/pack-tools.sh builds bwrap and socat in.
	Rg, Bwrap, Socat, Builder string
	// Sums are the bundle's Sum per platform, by "<os>_<arch>".
	Sums map[string]string
}

// lock is the compiled-in lock, checked as the package starts.
var lock = mustLock(lockText)

var (
	platformShape = regexp.MustCompile(`^(darwin|linux)_(amd64|arm64)$`)
	sumShape      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// toolShape is a tool's version as its project writes it (socat's has
	// four numbers).
	toolShape    = regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]{0,31}$`)
	imageShape   = regexp.MustCompile(`^[a-z0-9][a-z0-9./_-]*@sha256:[0-9a-f]{64}$`)
	versionShape = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]{1,32})?$`)
)

// ParseLock reads a lock file. Its lines are "bundle N", "node V", "srt V",
// "rg V", "bwrap V", "socat V", "builder IMAGE@sha256:HEX",
// "source FILE SHA256" (what tools/pack-tools.sh builds from; agentbus reads
// none) and "<os>_<arch> SHA256". Blank lines and lines from # are left out.
func ParseLock(text string) (Lock, error) {
	l := Lock{Sums: map[string]string{}}
	for i, line := range strings.Split(text, "\n") {
		if c := strings.IndexByte(line, '#'); c >= 0 {
			line = line[:c]
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		bad := fmt.Errorf("tools.lock line %d: %q", i+1, line)
		switch {
		case f[0] == "bundle" && len(f) == 2:
			n, err := strconv.Atoi(f[1])
			if err != nil || n < 1 {
				return Lock{}, bad
			}
			l.Bundle = n
		case f[0] == "node" && len(f) == 2 && versionShape.MatchString(f[1]):
			l.Node = f[1]
		case f[0] == "srt" && len(f) == 2 && versionShape.MatchString(f[1]):
			l.Srt = f[1]
		case f[0] == "rg" && len(f) == 2 && toolShape.MatchString(f[1]):
			l.Rg = f[1]
		case f[0] == "bwrap" && len(f) == 2 && toolShape.MatchString(f[1]):
			l.Bwrap = f[1]
		case f[0] == "socat" && len(f) == 2 && toolShape.MatchString(f[1]):
			l.Socat = f[1]
		case f[0] == "builder" && len(f) == 2 && imageShape.MatchString(f[1]):
			l.Builder = f[1]
		case f[0] == "source" && len(f) == 3 && sumShape.MatchString(f[2]):
		case platformShape.MatchString(f[0]) && len(f) == 2 && sumShape.MatchString(f[1]):
			l.Sums[f[0]] = f[1]
		default:
			return Lock{}, bad
		}
	}
	if l.Bundle == 0 || l.Node == "" || l.Srt == "" {
		return Lock{}, errors.New("tools.lock: bundle, node and srt are each needed")
	}
	return l, nil
}

func mustLock(text string) Lock {
	l, err := ParseLock(text)
	if err != nil {
		panic(err)
	}
	// packaging/srt pins one srt; the bundle must hold that one.
	if l.Srt != Version {
		panic("tools.lock: srt " + l.Srt + ", but packaging/srt pins " + Version)
	}
	return l
}

// Sum is the SHA-256, in hex, of a tools bundle unpacked at root: one line
// per file, in WalkDir's order (by name), "f PATH SHA256", with "x" in place
// of "f" when any execute bit is set; PATH is from root with forward
// slashes. Folders add no line: an archiver may leave an empty one out, and
// one holds nothing that runs. Only folders and files are allowed: a link or
// any other kind is an error, so a bundle points at nothing outside itself. tools/pack-tools.sh computes the lock's sums with
// it (go run ./tools/toolsum).
func Sum(root string) (string, error) {
	fi, err := os.Lstat(root)
	if err != nil || !fi.IsDir() {
		return "", errors.New("wall: the tools folder is not a folder")
	}
	h := sha256.New()
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch t := d.Type(); {
		case t.IsDir():
		case t.IsRegular():
			fi, err := d.Info()
			if err != nil {
				return err
			}
			kind := "f"
			if fi.Mode().Perm()&0o111 != 0 {
				kind = "x"
			}
			s, err := fileSum(p)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%s %s %s\n", kind, rel, s)
		default:
			return errors.New("wall: the tools folder holds a link or a special file")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fileSum(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
