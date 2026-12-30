//go:build integration

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/staysup/agentbus/packages/packagestest"
)

// toolCallsX are the tool.requested events of a session in control's record.
type toolCallX struct {
	Kind    string `json:"kind"`
	Tool    string `json:"tool_name"`
	Outside bool   `json:"outside"`
}

func (x *xproc) toolCallsX(session string) (calls []toolCallX, raw string) {
	x.t.Helper()
	code, b := x.get("/api/v0/sessions/" + session + "/events")
	var page struct {
		Events []json.RawMessage `json:"events"`
	}
	if code != 200 || json.Unmarshal(b, &page) != nil {
		x.t.Fatalf("GET events: %d %s", code, b)
	}
	for _, e := range page.Events {
		var c toolCallX
		if json.Unmarshal(e, &c) == nil && c.Kind == "tool.requested" {
			calls = append(calls, c)
			raw += string(e) + "\n"
		}
	}
	return calls, raw
}

func anthropicCalls(calls ...[2]string) string {
	var blocks []string
	for _, c := range calls {
		blocks = append(blocks, `{"type":"tool_use","id":"toolu_`+c[0]+`","name":"`+c[0]+`","input":`+c[1]+`}`)
	}
	return `{"id":"msg_1","type":"message","role":"assistant","model":"claude-x","content":[` + strings.Join(blocks, ",") +
		`],"stop_reason":"tool_use","usage":{"input_tokens":5,"output_tokens":1}}`
}

// A turn on a separate runner whose file tool writes outside its folder ends
// done, the file is there, and the call's tool.requested on control says outside.
// The call that writes inside says nothing, and each call is recorded once: on
// the tool's own login, where the runner records the turn's calls, and on a key,
// where control's relay does (gateway.ToolsHeader).
func TestXProcFileToolOutsideTheFolder(t *testing.T) {
	t.Parallel()
	patch := func(path string) string {
		return "*** Begin Patch\n*** Add File: " + path + "\n+by the agent\n*** End Patch"
	}
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	claude := func(out, in string) string {
		return anthropicCalls([2]string{"Write", js(map[string]string{"file_path": out, "content": "by the agent"})},
			[2]string{"Edit", js(map[string]string{"file_path": in, "old_string": "a", "new_string": "b"})})
	}
	for _, c := range []struct {
		name, harness, access, typ string
		first, second              string // the calls' tools
		body                       string // the fake agent's request
		reply                      func(out, in string) string
	}{
		{"claude on its login", "claude", "subscription", "application/json", "Write", "Edit", "ABTEST_FAKE_CALL=1", claude},
		{"claude on a key", "claude", "openrouter", "application/json", "Write", "Edit", "ABTEST_FAKE_CALL=1", claude},
		{"codex on its login", "codex", "subscription", "text/event-stream", "exec", "apply_patch",
			`ABTEST_FAKE_CODEX_BODY={"model":"gpt-x","stream":true,"store":false,"prompt_cache_key":"th-1","tools":[{"type":"custom","name":"exec"}],"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"@PROMPT@"}]}]}`,
			func(out, in string) string {
				return `data: {"type":"response.completed","response":{"model":"gpt-x","status":"completed","output":[` +
					`{"type":"custom_tool_call","id":"i1","call_id":"c1","name":"exec","input":` + js("text(await tools.apply_patch("+js(patch(out))+"))") + `},` +
					`{"type":"custom_tool_call","id":"i2","call_id":"c2","name":"apply_patch","input":` + js(patch(in)) + `}],` +
					`"usage":{"input_tokens":5,"output_tokens":1}}}` + "\n\n"
			}},
		{"opencode on a key", "opencode", "openrouter", "text/event-stream", "write", "patch", "ABTEST_FAKE_OPENCODE_BODY=" + freshOpencodeBody("@PROMPT@"),
			func(out, in string) string {
				return `data: {"id":"g","object":"chat.completion.chunk","model":"z-ai/glm-5.3-flash","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[` +
					`{"index":0,"id":"k1","type":"function","function":{"name":"write","arguments":` + js(js(map[string]string{"path": out, "content": "x"})) + `}},` +
					`{"index":1,"id":"k2","type":"function","function":{"name":"patch","arguments":` + js(js(map[string]string{"patchText": patch(in)})) + `}}]},"finish_reason":null}]}` + "\n\n" +
					`data: {"id":"g","object":"chat.completion.chunk","model":"z-ai/glm-5.3-flash","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}` + "\n\ndata: [DONE]\n\n"
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			folder, out := t.TempDir(), filepath.Join(t.TempDir(), "notes.md")
			vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", c.typ)
				io.WriteString(w, c.reply(out, filepath.Join(folder, "in.txt")))
			}))
			t.Cleanup(vendor.Close)
			x := startServerEnv(t, []string{"AGENTBUS_TEST_UPSTREAM=" + vendor.URL, "AGENTBUS_TEST_CHATGPT_UPSTREAM=" + vendor.URL, "AGENTBUS_TEST_OPENROUTER_UPSTREAM=" + vendor.URL}, c.harness)
			agent := map[string]any{"home": "person", "mode": "direct", "box": "none", "name": "Writer", "harness": c.harness, "access": c.access}
			if c.access == "openrouter" {
				agent["model"], agent["key_env"] = "z-ai/glm-5.3-flash", "AB_TEST_OR_KEY"
				x.setModelKey("openrouter", testORKey)
			}
			x.setAgentEnv(c.body, "ABTEST_FAKE_WRITE="+out+"=by the agent;in.txt=by the agent")
			x.addRunner("far", folder)
			fs := x.folders()
			code, raw := x.post("/api/v0/agents", packagestest.Fields(agent))
			var ag struct{ ID string }
			if code/100 != 2 || json.Unmarshal(raw, &ag) != nil {
				t.Fatalf("the agent: %d %s", code, raw)
			}
			code, st := x.startTurnX(map[string]any{"agent": ag.ID, "folder_ref": fs[0].Ref, "machine": fs[0].Machine, "prompt": "write it"})
			if code/100 != 2 || st.Turn == "" {
				t.Fatalf("start: %d %+v", code, st)
			}
			waitFor(t, "the turn to end", func() bool { return hasKind(x.recordKinds(st.Session), "run.ended") })
			_, end := x.get("/api/v0/turns/" + st.Turn)
			var v struct {
				Turn struct {
					ExitCode *int `json:"exit_code"`
				}
			}
			if json.Unmarshal(end, &v) != nil || v.Turn.ExitCode == nil || *v.Turn.ExitCode != 0 {
				t.Errorf("the turn did not end well: %s", end)
			}
			if b, err := os.ReadFile(out); err != nil || string(b) != "by the agent" {
				t.Errorf("the file outside: %q %v", b, err)
			}
			calls, events := x.toolCallsX(st.Session)
			t.Logf("%s", events)
			if len(calls) != 2 || calls[0].Tool != c.first || !calls[0].Outside || calls[1].Tool != c.second || calls[1].Outside {
				t.Errorf("tool.requested on control: %+v, want %s outside, then %s with no mark, each once", calls, c.first, c.second)
			}
			if strings.Contains(events, `"outside":false`) {
				t.Error("a call inside carries the field")
			}
		})
	}
}

// The same for Antigravity on a Gemini API key, with control and the runner as
// two services: control's vendor for that key can be named only there.
func TestAgyFileToolOutsideTheFolder(t *testing.T) {
	t.Parallel()
	ns := startNoSecrets(t)
	out := filepath.Join(t.TempDir(), "notes.md")
	ns.keyed["agy"].mu.Lock()
	ns.keyed["agy"].stream = []byte(`data: {"candidates":[{"content":{"role":"model","parts":[` +
		`{"functionCall":{"id":"g1","name":"write_file","args":{"Path":"` + out + `","Content":"x"}}},` +
		`{"functionCall":{"id":"g2","name":"run_command","args":{"CommandLine":"echo x > ` + out + `2"}}}]},"finishReason":"STOP"}],` +
		`"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":1,"totalTokenCount":4},"modelVersion":"gemini-3.8-flash","responseId":"r1"}` + "\r\n\r\n")
	ns.keyed["agy"].mu.Unlock()
	if code, _ := putSecret(t, ns.server, ns.tok, "model/gemini", "AIzaFakeSettingsKey000011112222333344"); code != 200 {
		t.Fatalf("set the key: %d", code)
	}
	code, ag := sendAPI(t, ns.server, ns.tok, "POST", "/api/v0/agents", packagestest.Fields(map[string]any{"home": "person", "mode": "direct", "box": "none", "name": "agy on its key", "harness": "agy", "access": "api"}))
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, ag)
	}
	ownEnv(t).Setenv("ABTEST_FAKE_CALL", "")
	ownEnv(t).Setenv("ABTEST_FAKE_WRITE", out+"=by the agent")
	ownEnv(t).Setenv("ABTEST_FAKE_STDOUT", `{"conversation_id":"fake-conv-k","status":"SUCCESS","response":"pong"}`+"\n")
	ownEnv(t).Setenv("ABTEST_FAKE_AGY_BODY", `{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"tools":[{"functionDeclarations":[{"name":"write_file"}]}]}`)
	j := queueTurn(t, ns.server, ns.tok, map[string]any{"agent": ag["id"], "folder_ref": ns.ref, "machine": ns.connector, "prompt": "hello"})
	jj := waitJob(t, ns.server, ns.tok, j.ID)
	if jj.State != "finished" {
		t.Fatalf("the turn: %s %s %s", jj.State, jj.Reason, jj.Result)
	}
	if b, err := os.ReadFile(out); err != nil || string(b) != "by the agent" {
		t.Errorf("the file outside: %q %v", b, err)
	}
	code, raw := getAPI(t, ns.server, ns.tok, "/api/v0/sessions/"+jj.Session+"/events")
	var page struct {
		Events []json.RawMessage `json:"events"`
	}
	if code != 200 || json.Unmarshal([]byte(raw), &page) != nil {
		t.Fatalf("GET events: %d %s", code, raw)
	}
	marked := map[string][]bool{}
	for _, e := range page.Events {
		var c toolCallX
		if json.Unmarshal(e, &c) == nil && c.Kind == "tool.requested" {
			marked[c.Tool] = append(marked[c.Tool], c.Outside)
			t.Logf("%s", e)
		}
	}
	if w, r := marked["write_file"], marked["run_command"]; len(w) != 1 || !w[0] || len(r) != 1 || r[0] {
		t.Errorf("tool.requested on control: %v, want write_file outside and run_command with no mark, each once", marked)
	}
}
