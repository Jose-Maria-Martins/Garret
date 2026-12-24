package claudecode

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/Jose-Maria-Martins/Garret/internal/adapter"
)

type payload struct {
	SessionID     string          `json:"session_id"`
	Cwd           string          `json:"cwd"`
	HookEventName string          `json:"hook_event_name"`
	ToolName      string          `json:"tool_name"`
	ToolInput     json.RawMessage `json:"tool_input"`
	ToolResponse  json.RawMessage `json:"tool_response"`
	DurationMS    *float64        `json:"duration_ms"`
	Prompt        string          `json:"prompt"`
	Source        string          `json:"source"`
	Reason        string          `json:"reason"`
	AgentType     string          `json:"agent_type"`
	AgentID       string          `json:"agent_id"`
	ToolUseID     string          `json:"tool_use_id"`
	PromptID      string          `json:"prompt_id"`
	Mode          string          `json:"permission_mode"`
	MCPServer     struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	} `json:"mcp_server"`
}

const promptTargetChars = 200

// reminder is a block the app puts into a prompt. appTags open the prompts that the app
// sends by itself.
var (
	reminder = regexp.MustCompile(`(?s)<system-reminder\b[^>]*>.*?</system-reminder\b[^>]*>`)
	appTags  = []string{"agent-message", "task-notification", "side-sessions-event", "cross-session-message", "scheduled-task"}
)

// promptEvent tells what the user typed ("prompt") from what the app sent
// ("app_message", with the tag as target).
func promptEvent(prompt string) (kind, target string) {
	left := strings.TrimSpace(reminder.ReplaceAllString(prompt, ""))
	if left == "" && reminder.MatchString(prompt) {
		return "app_message", "system-reminder"
	}
	for _, tag := range appTags {
		if strings.HasPrefix(left, "<"+tag) {
			return "app_message", tag
		}
	}
	return "prompt", firstChars(left, promptTargetChars)
}

// Normalize turns one hook payload into one event. Unknown fields are ignored and
// missing fields leave the matching value empty. TS and Agent are set by the caller.
func (a *Adapter) Normalize(raw []byte) ([]adapter.Event, error) {
	var p payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	ev := adapter.Event{SessionID: p.SessionID, Cwd: p.Cwd, Phase: "none", Kind: "other", ToolName: p.ToolName,
		ToolUseID: p.ToolUseID, PromptID: p.PromptID, Mode: p.Mode, AgentID: p.AgentID, AgentType: p.AgentType,
		MCPName: p.MCPServer.Name, MCPSource: p.MCPServer.Source}
	if p.DurationMS != nil {
		d := int64(*p.DurationMS)
		ev.DurationMS = &d
	}

	switch p.HookEventName {
	case "SessionStart":
		ev.Kind, ev.Target = "session_start", p.Source
	case "SessionEnd":
		ev.Kind, ev.Target = "session_end", p.Reason
	case "UserPromptSubmit":
		ev.Kind, ev.Target = promptEvent(p.Prompt)
		n := int64(len(p.Prompt))
		ev.BytesIn = &n
	case "SubagentStart", "SubagentStop":
		ev.Phase = "before"
		if p.HookEventName == "SubagentStop" {
			ev.Phase = "after"
		}
		// Claude Code's own background helpers send these with no agent type.
		if p.AgentType == "" {
			ev.Target = "background agent"
		} else {
			ev.Kind, ev.Target = "subagent", p.AgentType
		}
	case "PreToolUse", "PostToolUse", "PostToolUseFailure":
		tool(&ev, &p)
	default:
		ev.Target = p.ToolName
		if ev.Target == "" {
			ev.Target = p.HookEventName
		}
	}
	return []adapter.Event{ev}, nil
}

func tool(ev *adapter.Event, p *payload) {
	t := true
	f := false
	switch p.HookEventName {
	case "PreToolUse":
		ev.Phase = "before"
	case "PostToolUse":
		ev.Phase, ev.OK = "after", &t
	case "PostToolUseFailure":
		ev.Phase, ev.OK = "failed", &f
	}
	if len(p.ToolInput) > 0 {
		n := int64(len(p.ToolInput))
		ev.BytesIn = &n
	}
	if len(p.ToolResponse) > 0 {
		n := int64(len(p.ToolResponse))
		ev.BytesOut = &n
	}

	in := map[string]json.RawMessage{}
	_ = json.Unmarshal(p.ToolInput, &in)
	str := func(k string) string {
		var s string
		_ = json.Unmarshal(in[k], &s)
		return s
	}

	name := p.ToolName
	switch {
	case name == "WebFetch":
		ev.Kind = "web_fetch"
		raw := str("url")
		ev.Target = raw
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			ev.Target = u.Host + u.Path
			ev.Domain = strings.ToLower(u.Hostname())
		}
	case name == "WebSearch":
		ev.Kind, ev.Target = "web_search", str("query")
	case name == "Read":
		ev.Kind, ev.Target = "file_read", str("file_path")
		_, ev.Partial = in["offset"]
	case name == "Glob" || name == "Grep":
		ev.Kind, ev.Target = "file_read", str("pattern")
		if path := str("path"); path != "" {
			ev.Target += " in " + path
		}
	case name == "Write" || name == "Edit":
		ev.Kind, ev.Target = "file_write", str("file_path")
	case name == "NotebookEdit":
		ev.Kind, ev.Target = "file_write", str("notebook_path")
	case name == "Bash" || name == "PowerShell":
		ev.Kind, ev.Target = "shell", str("command")
		ev.Domain = hostInCommand(ev.Target)
	case name == "Skill":
		ev.Kind, ev.Target = "skill", str("skill")
	case name == "Agent":
		ev.Kind = "subagent"
		var res struct {
			AgentID string `json:"agentId"`
		}
		_ = json.Unmarshal(p.ToolResponse, &res) // a response that is not an object has no id
		ev.SpawnedID = res.AgentID
		st, d := str("subagent_type"), str("description")
		switch {
		case st != "" && d != "":
			ev.Target = st + ": " + d
		case st != "":
			ev.Target = st
		default:
			ev.Target = d
		}
	case strings.HasPrefix(name, "mcp__"):
		ev.Kind = "mcp_call"
		rest := strings.TrimPrefix(name, "mcp__")
		if server, tl, ok := strings.Cut(rest, "__"); ok {
			ev.Target = server + "/" + tl
		} else {
			ev.Target = rest
		}
	default:
		ev.Kind, ev.Target = "other", name
	}
}

// address matches a web URL (any case, anywhere in the text, even after a prefix
// such as git+) or an scp-style git address (git@host:).
var address = regexp.MustCompile(`(?i)\b(?:(?:https?|ftp|wss?)://[^\s"'<>]+|git@[a-z0-9.-]+:)`)

// hostInCommand returns the lowercased host of the first address written in a
// shell command, or "" if there is none.
func hostInCommand(cmd string) string {
	for _, m := range address.FindAllString(cmd, -1) {
		if strings.HasPrefix(strings.ToLower(m), "git@") {
			return strings.ToLower(strings.TrimSuffix(m[len("git@"):], ":"))
		}
		u, err := url.Parse(strings.TrimRight(m, `'";,)`))
		if err == nil && u.Hostname() != "" {
			return strings.ToLower(u.Hostname())
		}
	}
	return ""
}

func firstChars(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
