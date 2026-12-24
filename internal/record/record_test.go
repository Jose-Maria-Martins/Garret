package record_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
	_ "github.com/Jose-Maria-Martins/Garret/internal/adapter/claudecode"
	_ "github.com/Jose-Maria-Martins/Garret/internal/inventory"
	"github.com/Jose-Maria-Martins/Garret/internal/record"
	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/telemetry"
	"github.com/Jose-Maria-Martins/Garret/internal/watch"
)

var now = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func open(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// add stores one payload as received ago before now, and derives it.
func add(t *testing.T, st *store.Store, ago time.Duration, agent string, payload map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(payload)
	at := now.Add(-ago)
	id, err := st.InsertRaw(agent, at, raw)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := adapter.Derive(agent, at, raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertEvents(id, evs); err != nil {
		t.Fatal(err)
	}
}

type m = map[string]any

// hook is a claude-code payload of a chat.
func hook(t *testing.T, st *store.Store, ago time.Duration, chat, event string, more m) {
	t.Helper()
	p := m{"hook_event_name": event, "session_id": chat, "cwd": "/home/u/proj/.claude/worktrees/w1"}
	for k, v := range more {
		p[k] = v
	}
	add(t, st, ago, "claude-code", p)
}

func tool(name, id, prompt string, input m, more ...m) m {
	p := m{"tool_name": name, "tool_use_id": id, "prompt_id": prompt, "tool_input": input, "permission_mode": "auto"}
	for _, x := range more {
		for k, v := range x {
			p[k] = v
		}
	}
	return p
}

func request(t *testing.T, st *store.Store, ago time.Duration, chat, agent, prompt, source, model string, cost float64) {
	t.Helper()
	ts := now.Add(-ago)
	rec := telemetry.Record{TS: ts, Name: telemetry.APIName, SessionID: chat, Service: "claude-code-desktop", Attrs: m{},
		API: &telemetry.APIRequest{Model: model, CostUSD: cost, QuerySource: source, AgentID: agent, PromptID: prompt, RequestID: ts.String() + agent}}
	if err := st.InsertTelemetry(ts, []telemetry.Record{rec}); err != nil {
		t.Fatal(err)
	}
}

func build(t *testing.T, st *store.Store) *record.App {
	t.Helper()
	a, err := record.Build(st, now, 90)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestEmptyRecordGivesEmptyLists(t *testing.T) {
	b, err := json.Marshal(build(t, open(t)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "null") {
		t.Errorf("a list is null: %s", b)
	}
}

func TestStepsAsksSubsAndChats(t *testing.T) {
	st := open(t)
	const h = time.Hour
	hook(t, st, 3*h, "c", "SessionStart", m{"session_title": "A title"})
	// A call before any message: it gets a stand-in.
	hook(t, st, 3*h-time.Minute, "c", "PostToolUse", tool("Read", "t0", "", m{"file_path": "/home/u/proj/a.go"}))
	hook(t, st, 2*h, "c", "UserPromptSubmit", m{"prompt_id": "p1", "prompt": "do it"})
	// A pair; a call with no end; a failed one whose prompt id is unknown.
	long := "cd x && npm run " + strings.Repeat("a", 400)
	hook(t, st, 110*time.Minute, "c", "PreToolUse", tool("Bash", "t1", "p1", m{"command": long}))
	hook(t, st, 109*time.Minute, "c", "PreToolUse", tool("Grep", "t2", "p1", m{"pattern": "a in b", "path": "/home/u/proj"}))
	hook(t, st, 108*time.Minute, "c", "PostToolUse", tool("Bash", "t1", "p1", m{"command": long}, m{"duration_ms": 7}))
	hook(t, st, 107*time.Minute, "c", "PostToolUseFailure", tool("mcp__db__query", "t3", "gone", m{}))
	// A foreground subagent and a background one.
	hook(t, st, 100*time.Minute, "c", "PreToolUse", tool("Agent", "t4", "p1", m{"subagent_type": "Explore", "description": "Look around"}))
	hook(t, st, 100*time.Minute-time.Second, "c", "SubagentStart", m{"agent_id": "a1", "agent_type": "Explore"})
	hook(t, st, 99*time.Minute, "c", "PostToolUse", tool("Read", "t5", "p1", m{"file_path": "/x"}, m{"agent_id": "a1", "agent_type": "Explore"}))
	hook(t, st, 98*time.Minute, "c", "SubagentStop", m{"agent_id": "a1", "agent_type": "Explore"})
	hook(t, st, 98*time.Minute, "c", "PostToolUse", tool("Agent", "t4", "p1", m{"subagent_type": "Explore", "description": "Look around"}, m{"tool_response": m{"agentId": "a1"}}))
	hook(t, st, 97*time.Minute, "c", "SubagentStart", m{"agent_id": "a2", "agent_type": "general"})
	hook(t, st, 97*time.Minute, "c", "PostToolUse", tool("Agent", "t6", "p1", m{"subagent_type": "general", "description": "Work"}, m{"tool_response": m{"agentId": "a2"}}))
	hook(t, st, 96*time.Minute, "c", "SubagentStop", m{}) // a background helper
	hook(t, st, 5*time.Minute, "c", "PostToolUse", tool("Skill", "t7", "p1", m{"skill": "a:b"}, m{"agent_id": "a2"}))
	request(t, st, 99*time.Minute, "c", "a1", "p1", "agent:custom", "claude-haiku-5-5", 0.5)
	request(t, st, 90*time.Minute, "c", "", "p1", "sdk", "claude-opus-5-5", 2)
	// An ended chat, and one that did nothing.
	hook(t, st, 2*h, "done", "PostToolUse", tool("Read", "u1", "", m{"file_path": "/x"}))
	hook(t, st, time.Minute, "done", "SessionEnd", nil)
	hook(t, st, time.Minute, "idle", "SessionStart", nil)

	a := build(t, st)
	if len(a.Chats) != 2 {
		t.Fatalf("chats = %d, want 2", len(a.Chats))
	}
	c := a.Chats[0]
	if c.ID != "c" || c.Cwd != "/home/u/proj" || c.Title != "A title" || c.Model != "claude-opus-5-5" || c.Surface != "code-tab" ||
		c.Mode != "auto" || !c.Running || c.Ended || c.Helpers != 1 {
		t.Errorf("chat = %+v", c)
	}
	if d := a.Chats[1]; !d.Ended || d.Running {
		t.Errorf("ended chat = %+v", d)
	}

	steps := map[string]*record.Step{}
	for _, s := range a.Steps {
		steps[s.Key] = s
	}
	if len(a.Steps) != 7 || len(steps) != 7 { // t0 t1 t2 t3 t5 t7 u1: an Agent call is no step
		t.Fatalf("steps = %d %v", len(a.Steps), steps)
	}
	s := steps["t1"]
	if s.OK == nil || !*s.OK || s.MS == nil || *s.MS != 7 || s.T != now.Add(-110*time.Minute).UnixMilli() || s.Prog != "npm" || len(s.Text) != 300 || s.Ask != "p1" {
		t.Errorf("paired step = %+v", s)
	}
	if g := steps["t2"]; g.OK != nil || g.K != "r" || g.Text != "a in b" || g.Path != "/home/u/proj" {
		t.Errorf("unfinished grep = %+v", g)
	}
	if f := steps["t3"]; f.OK == nil || *f.OK || f.Tool != "db" || f.Call != "query" || f.Ask != "p1" {
		t.Errorf("failed mcp call = %+v", f)
	}
	if k := steps["t7"]; k.K != "skill" || k.Tool != "a:b" || k.Sub != "a2" {
		t.Errorf("skill = %+v", k)
	}
	asks := map[string]*record.Ask{}
	for _, q := range a.Asks {
		asks[q.ID] = q
	}
	if q := asks[steps["t0"].Ask]; q == nil || q.Text != "" || q.T != steps["t0"].T {
		t.Errorf("stand-in = %+v", q)
	}
	for _, s := range a.Steps {
		if asks[s.Ask] == nil || asks[s.Ask].Chat != s.Chat {
			t.Errorf("step %s names no ask of its chat: %q", s.Key, s.Ask)
		}
	}

	if len(a.Subs) != 2 {
		t.Fatalf("subs = %d", len(a.Subs))
	}
	one, two := a.Subs[0], a.Subs[1]
	if one.ID != "a1" || one.Type != "Explore" || one.Task != "Look around" || one.Model != "claude-haiku-5-5" || one.End != now.Add(-98*time.Minute).UnixMilli() || one.Running {
		t.Errorf("subagent = %+v", one)
	}
	if two.ID != "a2" || two.End != 0 || !two.Running {
		t.Errorf("background subagent = %+v", two)
	}
	if len(a.Reqs) != 2 || a.Reqs[0].Sub != "a1" || a.Reqs[1].Sub != "" || a.Reqs[0].Ask != "p1" {
		t.Errorf("reqs = %+v", a.Reqs)
	}
	tools := map[string]string{}
	for _, x := range a.Tools {
		tools[x.K+" "+x.Name] = x.From
	}
	if !reflect.DeepEqual(tools, map[string]string{"mcp db": "Claude app", "skill a:b": "Plugin"}) {
		t.Errorf("tools = %v", tools)
	}
}

// A run whose end was never recorded must not count as running for as long as its chat does.
func TestQuietSubagentIsNotRunning(t *testing.T) {
	st := open(t)
	for id, ago := range map[string]time.Duration{"old": 5 * time.Hour, "new": time.Minute} {
		hook(t, st, ago, "c", "SubagentStart", m{"agent_id": id, "agent_type": "Explore"})
	}
	hook(t, st, 2*time.Hour, "c", "PreToolUse", tool("Read", "t1", "p", m{"file_path": "/a"}, m{"agent_id": "old"}))
	a := build(t, st)
	if len(a.Subs) != 2 || a.Subs[0].ID != "old" || a.Subs[0].Running || !a.Subs[1].Running {
		t.Fatalf("subs = %+v %+v", a.Subs[0], a.Subs[1])
	}
}

func TestAsksSayWhoSentThem(t *testing.T) {
	st := open(t)
	for i, prompt := range []string{"do it", "<agent-message>a", "<task-notification>b", "<side-sessions-event>c",
		"<cross-session-message>d", "<scheduled-task>e", "<system-reminder>f</system-reminder>"} {
		ago := time.Duration(10-i) * time.Minute
		id := fmt.Sprintf("p%d", i)
		hook(t, st, ago, "c", "UserPromptSubmit", m{"prompt_id": id, "prompt": prompt, "session_title": "T" + id})
	}
	hook(t, st, time.Minute, "c", "PostToolUse", tool("Read", "t1", "p6", m{"file_path": "/x"}))
	a := build(t, st)
	var got []string
	for _, q := range a.Asks {
		got = append(got, q.By+":"+q.Text)
	}
	want := []string{"you:do it", "agent:", "task:", "session:", "session:", "schedule:", "app:"}
	if !slices.Equal(got, want) {
		t.Errorf("asks = %q", got)
	}
	if len(a.Steps) != 1 || a.Steps[0].Ask != "p6" || a.Chats[0].Title != "Tp6" {
		t.Errorf("step = %+v, chat = %+v", a.Steps, a.Chats[0])
	}
}

func TestMessagesTypedDuringATurnAreAsksOfTheirOwn(t *testing.T) {
	st := open(t)
	say := func(ago time.Duration, id, prompt string) {
		hook(t, st, ago, "c", "UserPromptSubmit", m{"prompt_id": id, "prompt": prompt})
	}
	read := func(ago time.Duration, key, id string) {
		hook(t, st, ago, "c", "PostToolUse", tool("Read", key, id, m{"file_path": "/x"}))
	}
	read(10*time.Minute, "early", "p1") // before every message with its id
	say(9*time.Minute, "p1", "first")
	read(8*time.Minute, "t1", "p1")
	say(7*time.Minute, "p1", "second")
	say(6*time.Minute, "p1", "<task-notification>x")
	read(5*time.Minute, "t2", "p1")
	say(4*time.Minute, "p2", "<agent-message>y")
	say(3*time.Minute, "p2", "third")
	read(2*time.Minute, "t3", "p2")
	request(t, st, time.Minute, "c", "", "p1", "sdk", "claude-opus-5-5", 1)

	a := build(t, st)
	var got []string
	text := map[string]string{}
	for _, q := range a.Asks {
		got = append(got, q.By+":"+q.Text)
		text[q.ID] = q.Text
	}
	if want := []string{"you:first", "you:second", "you:third"}; !slices.Equal(got, want) {
		t.Errorf("asks = %q, want %q", got, want)
	}
	if a.Asks[0].ID != "p1" || a.Asks[1].ID == "p1" || a.Asks[2].ID != "p2" {
		t.Errorf("ids = %q %q %q", a.Asks[0].ID, a.Asks[1].ID, a.Asks[2].ID)
	}
	under := map[string]string{}
	for _, s := range a.Steps {
		under[s.Key] = text[s.Ask]
	}
	if want := map[string]string{"early": "first", "t1": "first", "t2": "second", "t3": "third"}; !reflect.DeepEqual(under, want) {
		t.Errorf("steps = %v, want %v", under, want)
	}
	if len(a.Reqs) != 1 || text[a.Reqs[0].Ask] != "second" {
		t.Errorf("reqs = %+v", a.Reqs)
	}
}

func TestChangedSkipsSedFilesAndTakesTheNewName(t *testing.T) {
	st := open(t)
	change := func(old, path string) {
		add(t, st, time.Hour, watch.Agent, m{"session_id": "c", "root": "/p", "path": path, "old_path": old})
	}
	change("", "/p/sedA1b2C3")
	change("/p/a.txt", "/p/b.txt")
	change("", "/p/b.txt")
	change("", "/p/sedation.go")
	var got []string
	for _, c := range build(t, st).Changed {
		got = append(got, fmt.Sprintf("%s %d", c.Path, c.N))
	}
	slices.Sort(got)
	if want := []string{"/p/b.txt 2", "/p/sedation.go 1"}; !slices.Equal(got, want) {
		t.Errorf("changed = %q, want %q", got, want)
	}
}

func TestToolsAndChanged(t *testing.T) {
	st := open(t)
	uuid := "0123abcd-0000-0000-0000-000000000000"
	add(t, st, 2*time.Hour, "inventory", m{"session_id": "c", "cwd": "/p", "mcp": []m{{"name": "my db", "scope": "user"}}, "skills": []m{{"name": "mine", "scope": "project"}}})
	hook(t, st, time.Hour, "c", "PostToolUse", tool("mcp__"+uuid+"__go", "t1", "", m{}))
	add(t, st, time.Minute, "fs", m{"session_id": "c", "root": "/p", "path": "/p/gen.txt", "ops": []string{"write"}})
	hook(t, st, time.Minute, "c", "PostToolUse", tool("Write", "t2", "", m{"file_path": "/p/own.go"}))
	add(t, st, time.Minute, "fs", m{"session_id": "c", "root": "/p", "path": "/p/own.go", "ops": []string{"write"}})

	// The Claude app's own files are not listed, whatever the case and the slashes.
	for _, path := range []string{`C:\Users\u\AppData\Local\Claude-Data\x\a.json`, "c:/users/u/appdata/local/claude-data/b.json"} {
		add(t, st, time.Minute, "fs", m{"session_id": "c", "root": "/p", "path": path, "ops": []string{"write"}})
	}

	a := build(t, st)
	got := map[string]record.Tool{}
	for _, x := range a.Tools {
		got[x.Name] = *x
	}
	if x := got["my_db"]; x.From != "You" || !x.Installed {
		t.Errorf("user server = %+v", x)
	}
	if x := got["mine"]; x.From != "Project" || x.Project != "/p" || !x.Installed {
		t.Errorf("project skill = %+v", x)
	}
	if x := got[uuid]; x.Label != "Connector 0123abcd" || x.From != "Claude app" || x.Installed {
		t.Errorf("connector = %+v", x)
	}
	if len(a.Changed) != 1 || a.Changed[0].Path != "/p/gen.txt" || a.Changed[0].N != 1 {
		t.Errorf("changed = %+v", a.Changed)
	}
}

func TestFindIDsDoNotChangeAfterARebuild(t *testing.T) {
	st := open(t)
	hook(t, st, time.Hour, "c", "PostToolUse", tool("Bash", "t1", "", m{"command": "rm -rf out"}))
	hook(t, st, time.Minute, "c", "PostToolUse", tool("Bash", "t2", "", m{"command": "git push -f"}))
	before := build(t, st).Found
	if len(before) != 2 || before[0].ID != "force:t2" || before[1].ID != "delete:t1" {
		t.Fatalf("found = %+v", before)
	}
	if _, _, err := st.Rebuild(); err != nil {
		t.Fatal(err)
	}
	if after := build(t, st).Found; !reflect.DeepEqual(before, after) {
		t.Errorf("after a rebuild = %+v", after)
	}
}
