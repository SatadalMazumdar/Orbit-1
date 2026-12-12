// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Lines captured from Claude Code 2.1.326 on Windows (`-p --input-format stream-json --output-format stream-json
// --verbose --include-partial-messages`), long fields shortened.
var captured = []string{
	`{"type":"system","subtype":"init","cwd":"C:\\Users\\Public\\orbit-cc-test","session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","tools":["Glob","Grep","Read","WebFetch","WebSearch"],"mcp_servers":[],"model":"claude-haiku-5-5","permissionMode":"dontAsk","claude_code_version":"2.1.326"}`,
	`{"type":"system","subtype":"status","status":"requesting","session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","uuid":"3acc756c-23e3-42dd-8ae0-f90757526038"}`,
	`{"type":"stream_event","event":{"type":"message_start","message":{"model":"claude-haiku-5-5","id":"msg_011ChnADVpxrotYJwsULmV3D","type":"message","role":"assistant","content":[]}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_01Y3fTkbaUoXoYVDahL84SKf","name":"Bash","input":{},"caller":{"type":"direct"}}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"command\": \"dir"}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"assistant","message":{"model":"claude-haiku-5-5","id":"msg_011ChnADVpxrotYJwsULmV3D","type":"message","role":"assistant","content":[{"type":"tool_use","id":"toolu_01Y3fTkbaUoXoYVDahL84SKf","name":"Bash","input":{"command":"dir /b"}}]},"parent_tool_use_id":null,"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7"}`,
	`{"type":"system","subtype":"permission_denied","tool_name":"Bash","tool_use_id":"toolu_01Y3fTkbaUoXoYVDahL84SKf","decision_reason_type":"mode","message":"Permission to use Bash has been denied because Claude Code is running in don't ask mode."}`,
	`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"Permission to use Bash has been denied.","is_error":true,"tool_use_id":"toolu_01Y3fTkbaUoXoYVDahL84SKf"}]},"parent_tool_use_id":null,"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7"}`,
	`{"type":"stream_event","event":{"type":"message_start","message":{"model":"claude-haiku-5-5","id":"msg_011ChnADbDQU5vSLwZtD255k","type":"message","role":"assistant","content":[]}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"The user wants"}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"system","subtype":"thinking_tokens","estimated_tokens":50,"estimated_tokens_delta":50,"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7"}`,
	`{"type":"stream_event","event":{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"There is 1 .txt file"}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":" in the current folder."}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"a subagent's words"}},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":"toolu_01XNcGxxsQJnqaFLJ3dxVEQh"}`,
	`{"type":"stream_event","event":{"type":"content_block_stop","index":1},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"stream_event","event":{"type":"message_stop"},"session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","parent_tool_use_id":null}`,
	`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour"}}`,
	`{"duration_api_ms":4923,"stop_reason":"end_turn","session_id":"67781986-32f5-4720-bd7d-58e8f015b0f7","total_cost_usd":0.00240154,"permission_denials":[{"tool_name":"Bash","tool_use_id":"toolu_01Y3fTkbaUoXoYVDahL84SKf","tool_input":{"command":"dir /b"}}],"is_error":false,"num_turns":3,"subtype":"success","result":"There is 1 .txt file in the current folder.","type":"result","duration_ms":5023}`,
}

func TestParse(t *testing.T) {
	var got []string
	var res ResultInfo
	for _, c := range captured {
		l, err := Parse([]byte(c))
		if err != nil {
			t.Fatalf("%v: %s", err, c)
		}
		switch l.Kind {
		case Init:
			got = append(got, "init "+l.SessionID)
		case Message:
			got = append(got, "message")
		case Text:
			got = append(got, "text "+l.Text)
		case Tool:
			got = append(got, "tool "+l.Tool)
		case Result:
			got = append(got, "result")
			res = l.Result
		}
	}
	want := []string{"init 67781986-32f5-4720-bd7d-58e8f015b0f7", "message", "tool Bash", "message", "text There is 1 .txt file",
		"text  in the current folder.", "result"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if res.Text != "There is 1 .txt file in the current folder." || res.IsError || res.Subtype != "success" || res.Duration != 5023 {
		t.Fatalf("result %+v", res)
	}
	if _, err := Parse([]byte("not json")); err == nil {
		t.Fatal("not json parsed")
	}
	if l, err := Parse([]byte(`{"type":"result","subtype":"error_during_execution","is_error":true,"result":"Not logged in"}`)); err != nil ||
		!l.Result.IsError || l.Result.Text != "Not logged in" {
		t.Fatalf("error result: %+v %v", l, err)
	}
	if !ValidSession("67781986-32f5-4720-bd7d-58e8f015b0f7") || ValidSession("67781986-32f5-4720-bd7d-58e8f015b0f7 & calc") ||
		ValidSession("") {
		t.Fatal("ValidSession")
	}
}

func TestArgs(t *testing.T) {
	o := Options{Exe: `C:\Users\A\AppData\Roaming\npm\node_modules\@anthropic-ai\claude-code\bin\claude.exe`, Dir: `C:\Users\A`,
		Prompt: absPrompt}
	a, err := Args(o)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(a, " ")
	for _, want := range []string{"-p", "--input-format stream-json", "--output-format stream-json", "--permission-mode dontAsk",
		"--permission-prompts none", "--tools " + Tools, "--allowedTools Read(//c/Users/A/**),WebSearch,WebFetch ", "--strict-mcp-config", "--append-system-prompt-file " + absPrompt} {
		if !strings.Contains(line, want) {
			t.Errorf("no %q in %s", want, line)
		}
	}
	for _, bad := range []string{"bypass", "acceptEdits", "dangerously", "Bash", "Edit", "Write", "--model"} {
		if strings.Contains(line, bad) {
			t.Errorf("%q in %s", bad, line)
		}
	}
	// a conversation with other people's words in it (a meeting) reads files only: no web to send them out through
	o.NoWeb = true
	if a, _ := Args(o); !strings.Contains(strings.Join(a, " "), "--tools "+ReadTools+" --allowedTools Read(//c/Users/A/**) ") ||
		strings.Contains(strings.Join(a, " "), "Web") {
		t.Errorf("NoWeb: %q", a)
	}
	o.NoWeb = false
	o.Model = "haiku"
	if a, _ := Args(o); !slices.Contains(a, "haiku") {
		t.Error("no model")
	}
	for _, m := range []string{"sonnet[1m]", "claude-sonnet-4-5", "claude-3.5-haiku"} {
		if !ValidModel(m) {
			t.Errorf("%q refused", m)
		}
	}
	for _, m := range []string{"haiku & calc", "--dangerously-skip-permissions", "a b", `"x"`, "%COMSPEC%", strings.Repeat("a", 70)} {
		if ValidModel(m) {
			t.Errorf("%q taken as a model", m)
		}
		o.Model = m
		if _, err := Args(o); err == nil {
			t.Errorf("%q passed", m)
		}
	}
	o.Model, o.Exe = "", `C:\Users\A\AppData\Roaming\npm\claude.cmd`
	o.Prompt = absPrompt + "%PATH%"
	if _, err := Args(o); err == nil {
		t.Error("a % went to cmd.exe")
	}
	o.Prompt = "prompt.txt"
	if _, err := Args(o); err == nil {
		t.Error("a relative prompt file")
	}
	// more folders it may read: each one --add-dir, full paths only, nothing cmd.exe reads
	vault := filepath.Join(filepath.Dir(absPrompt), "Orbit Vault")
	o.Prompt, o.AddDirs = absPrompt, []string{vault}
	if a, err := Args(o); err != nil || !slices.Contains(a, vault) || a[slices.Index(a, vault)-1] != "--add-dir" {
		t.Errorf("add dir: %q %v", a, err)
	}
	for _, d := range []string{"Orbit Vault", vault + "%TEMP%"} {
		o.AddDirs = []string{d}
		if _, err := Args(o); err == nil {
			t.Errorf("%q passed", d)
		}
	}
}

// absPrompt is an absolute path on this OS (filepath.IsAbs is the OS's).
var absPrompt = map[bool]string{true: `C:\Users\A\AppData\Roaming\Orbit\claude\prompt.txt`, false: "/home/a/.orbit/claude/prompt.txt"}[runtime.GOOS == "windows"]

func TestUserLine(t *testing.T) {
	q := "what's \"this\"\nand & that | %PATH% ^"
	b := UserLine(q)
	if b[len(b)-1] != '\n' || strings.Count(string(b), "\n") != 1 {
		t.Fatalf("not one line: %q", b)
	}
	var v struct {
		Type    string
		Message struct{ Role, Content string }
	}
	if err := json.Unmarshal(b, &v); err != nil || v.Type != "user" || v.Message.Role != "user" || v.Message.Content != q {
		t.Fatalf("%+v %v", v, err)
	}
}

// A meeting's session: its MCP file and its servers' tools, each allowed by name, never all of them.
func TestArgsMCP(t *testing.T) {
	cfg := filepath.Join(filepath.Dir(absPrompt), "meeting", "mcp.json")
	o := Options{Exe: `C:\claude.exe`, Dir: `C:\Users\A`, Prompt: absPrompt, NoWeb: true, Model: "opus", MCPConfig: cfg,
		MCPServers: []string{MeetingServer, "github"}}
	a, err := Args(o)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(a, " ")
	for _, want := range []string{"--tools " + ReadTools + " ", "--allowedTools Read(//c/Users/A/**),mcp__orbit-meeting,mcp__github ",
		"--strict-mcp-config", "--mcp-config " + cfg, "--model opus", "--permission-mode dontAsk"} {
		if !strings.Contains(line, want) {
			t.Errorf("no %q in %s", want, line)
		}
	}
	for _, bad := range [][]string{{"mcp__*"}, {"a b"}, {""}, {"x,Bash"}, {"github__*"}} {
		o.MCPServers = bad
		if _, err := Args(o); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
	o.MCPServers, o.MCPConfig = []string{"github"}, ""
	if _, err := Args(o); err == nil {
		t.Error("servers without their file")
	}
	o.MCPConfig = "mcp.json"
	if _, err := Args(o); err == nil {
		t.Error("a relative MCP file")
	}
}

// Interrupting a turn: the control request, and Claude Code's answer to it (captured from 2.1.337).
func TestInterrupt(t *testing.T) {
	var v struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
		Request   struct {
			Subtype string `json:"subtype"`
		} `json:"request"`
	}
	b := InterruptLine("orbit-3")
	if err := json.Unmarshal(b, &v); err != nil || b[len(b)-1] != '\n' || v.Type != "control_request" || v.RequestID != "orbit-3" ||
		v.Request.Subtype != "interrupt" {
		t.Fatalf("%s: %+v %v", b, v, err)
	}
	l, err := Parse([]byte(`{"type":"control_response","response":{"subtype":"success","request_id":"orbit-3","response":{"still_queued":[]}}}`))
	if err != nil || l.Kind != Control || l.Request != "orbit-3" {
		t.Fatalf("%+v %v", l, err)
	}
	l, err = Parse([]byte(`{"type":"result","subtype":"error_during_execution","duration_ms":0,"is_error":true,"stop_reason":null,"session_id":"9871c43c-9780-4cdc-b55c-b57631e26577"}`))
	if err != nil || l.Kind != Result || !l.Result.IsError || l.Result.Subtype != "error_during_execution" {
		t.Fatalf("%+v %v", l, err)
	}
	if ToolStatus("mcp__orbit-meeting__transcript") != "Looking at the meeting…" || ToolStatus("mcp__github__search") != "Working…" {
		t.Fatal("ToolStatus")
	}
}
