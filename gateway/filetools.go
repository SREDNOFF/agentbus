package gateway

// The mark on a file tool's call that names a path outside the turn's folders
// (event.Event Outside). The paths are read here, out of the call's input, by
// the harness's registry entry (harness.FileTools). Whether one is outside is the
// runner's to say, by the folders' real paths (run's outside.go): this package
// touches no file. Nothing is refused, and the agent is told nothing.

import (
	"encoding/json"
	"strings"

	"github.com/staysup/agentbus/harness"
)

// FileCalls are a run turn's file tools, and what says of the paths one call
// names whether any is outside the turn's folders. known false: the paths are a
// side call's, whose program may work in another folder, so a relative path is
// not read. A zero one marks nothing.
type FileCalls struct {
	Tools   harness.FileTools
	Outside func(paths []string, known bool) bool
}

// SetFiles sets what gives a run's turn's FileCalls. Call it before serving.
func (g *Gateway) SetFiles(f func(session, turn string) FileCalls) { g.files = f }

// outside says a call of the tool name with input names a path outside the
// turn's folders. False too for a call that cannot be read.
func (f FileCalls) outside(name string, input json.RawMessage, side bool) bool {
	if f.Outside == nil {
		return false
	}
	for _, t := range f.Tools.Tools {
		if t.Tool == name {
			paths := pathsOf(t, input)
			return len(paths) > 0 && f.Outside(paths, !side)
		}
	}
	return false
}

// pathsOf are the paths a call of t names in input, those that can be read.
func pathsOf(t harness.FileTool, input json.RawMessage) []string {
	raw := input
	if t.Field != "" {
		var obj map[string]json.RawMessage
		if json.Unmarshal(input, &obj) != nil {
			return nil
		}
		raw = obj[t.Field]
	}
	var text string
	if json.Unmarshal(raw, &text) != nil || text == "" {
		return nil
	}
	switch t.Holds {
	case harness.OnePath:
		return []string{text}
	case harness.PatchPaths:
		return patchPaths(text)
	case harness.ScriptPaths:
		return scriptPaths(text)
	}
	return nil
}

// patchHeaders start the lines of a patch that name a file (codex-cli 0.164.0
// and opencode 2.1.1, 2026-12-30). A line of a file's text starts with +, - or a
// space, so none of it reads as one.
var patchHeaders = []string{"*** Add File: ", "*** Update File: ", "*** Delete File: ", "*** Move to: "}

// patchPaths are the paths the headers of a patch name.
func patchPaths(patch string) []string {
	var out []string
	for line := range strings.Lines(patch) {
		for _, h := range patchHeaders {
			if p, ok := strings.CutPrefix(line, h); ok {
				if p = strings.TrimSpace(p); p != "" {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

// scriptPaths are the paths of the patches a codex exec script hands to
// tools.apply_patch, read from the script's string literals: a whole patch in
// one, or its lines in several, joined. A script that calls no apply_patch names
// none: text shaped like a patch may be anything there. A path built as the
// script runs (a template's ${…}, or a + after it) is left out.
func scriptPaths(script string) []string {
	var out []string
	applies := false
	var prev byte
	prevWord := ""
	for i := 0; i < len(script); {
		c := script[i]
		switch {
		case isJSSpace(c), strings.HasPrefix(script[i:], "//"), strings.HasPrefix(script[i:], "/*"):
			i = skipJS(script, i)
		case c == '/' && regexAllowed(prev, prevWord):
			i = regexEnd(script, i)
			prev, prevWord = 'r', ""
		case c == '"' || c == '\'' || c == '`':
			text, end, ok := jsString(script, i)
			i, prev, prevWord = end, c, ""
			if !ok {
				continue
			}
			applies = applies || text == "apply_patch" && nextIs(script, i, ']')
			if nextIs(script, i, '+') {
				// What follows may finish the literal's last line.
				text = text[:strings.LastIndexByte(text, '\n')+1]
			}
			for _, p := range patchPaths(text) {
				if c != '`' || !strings.Contains(p, "${") {
					out = append(out, p)
				}
			}
		case isIdent(c):
			k := i
			for k < len(script) && isIdent(script[k]) {
				k++
			}
			applies = applies || prev == '.' && script[i:k] == "apply_patch"
			prev, prevWord, i = c, script[i:k], k
		default:
			prev, prevWord = c, ""
			i++
		}
	}
	if !applies {
		return nil
	}
	return out
}
