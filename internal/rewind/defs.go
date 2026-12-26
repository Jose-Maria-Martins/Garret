package rewind

import (
	"net"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
)

// Genre names. Housekeeping is app plumbing: ccd_ MCP servers and tools such as TodoWrite.
const (
	genreShell     = "Shell"
	genreReading   = "Reading"
	genreWriting   = "Writing"
	genreWeb       = "Web"
	genreMCP       = "MCP"
	genreSubagents = "Subagents"
	genreHouse     = "Housekeeping"
)

// isMove says whether a row is a move: a finished tool call (a failed one too). Before
// rows and typed SubagentStart and SubagentStop rows (no tool name) are not.
func isMove(r store.Row) bool {
	return r.ToolName != "" && (r.Phase == "after" || r.Phase == "failed")
}

// mcpServer is the server name of an mcp_call row, whose target is "server/tool".
func mcpServer(target string) string {
	s, _, _ := strings.Cut(target, "/")
	return s
}

// genreOf is the genre of a move.
func genreOf(r store.Row) string {
	switch r.Kind {
	case "shell":
		return genreShell
	case "file_read":
		return genreReading
	case "file_write":
		return genreWriting
	case "web_fetch", "web_search":
		return genreWeb
	case "mcp_call":
		if strings.HasPrefix(mcpServer(r.Target), "ccd_") {
			return genreHouse
		}
		return genreMCP
	case "subagent":
		return genreSubagents
	}
	return genreHouse
}

// ---- languages ----

var languages = map[string]string{
	".go": "Go", ".js": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript", ".jsx": "JavaScript",
	".ts": "TypeScript", ".tsx": "TypeScript", ".py": "Python", ".md": "Markdown", ".json": "JSON",
	".css": "CSS", ".html": "HTML", ".astro": "Astro", ".svg": "SVG", ".rs": "Rust", ".sql": "SQL",
	".sh": "Shell", ".ps1": "PowerShell", ".yaml": "YAML", ".yml": "YAML", ".toml": "TOML",
	".java": "Java", ".c": "C", ".h": "C", ".cpp": "C++", ".cs": "C#", ".rb": "Ruby", ".php": "PHP",
	".swift": "Swift", ".kt": "Kotlin", ".txt": "Text",
}

// languageOf maps a file path to a language name, or "" when the extension is unknown.
func languageOf(file string) string {
	return languages[strings.ToLower(path.Ext(baseName(file)))]
}

// baseName is the last element of a path with / or \ separators.
func baseName(p string) string {
	p = strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

var workspace = regexp.MustCompile(`[/\\]scratch-workspaces[/\\](?:.*[/\\])?scratch-[^/\\]+`)

// isWorkspace says whether a folder was made by the Claude app for one chat started
// without a folder. Its name says nothing, so that project is named after the chat.
func isWorkspace(folder string) bool { return workspace.MatchString(folder) }

// folderKey is the same for two spellings of one folder.
func folderKey(folder string) string {
	return strings.ToLower(strings.TrimRight(strings.ReplaceAll(folder, `\`, "/"), "/"))
}

// ---- sites ----

var publicDomains = []string{
	"github.com", "githubusercontent.com", "gitlab.com", "stackoverflow.com", "stackexchange.com",
	"developer.mozilla.org", "npmjs.com", "pypi.org", "pkg.go.dev", "go.dev", "python.org",
	"wikipedia.org", "youtube.com", "x.com", "twitter.com", "reddit.com", "news.ycombinator.com",
	"anthropic.com", "claude.com", "claude.ai", "openai.com", "google.com", "cloudflare.com",
	"vercel.com", "microsoft.com", "apple.com", "medium.com", "dev.to", "techcrunch.com",
	"theverge.com", "opengameart.org", "w3.org",
}

// personalHosts give every user a subdomain, so a subdomain says who they are.
var personalHosts = []string{"itch.io", "github.io", "workers.dev", "pages.dev", "vercel.app", "netlify.app", "substack.com"}

func underDomain(d, parent string) bool { return d == parent || strings.HasSuffix(d, "."+parent) }

// isPublic says whether a domain, or a parent of it, is on the bundled allowlist.
func isPublic(domain string) bool {
	d := strings.ToLower(domain)
	for _, p := range personalHosts {
		if underDomain(d, p) {
			return false
		}
	}
	for _, p := range publicDomains {
		if underDomain(d, p) {
			return true
		}
	}
	return false
}

// isLocalHost says whether a domain is loopback, private, link-local or localhost.
func isLocalHost(domain string) bool {
	d := strings.ToLower(strings.Trim(domain, "[]"))
	if d == "localhost" || strings.HasSuffix(d, ".localhost") {
		return true
	}
	if ip := net.ParseIP(d); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
	}
	return false
}

// ---- shell commands ----

var assign = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// plumbing are words that are not real commands.
var plumbing = map[string]bool{
	"cd": true, "pushd": true, "popd": true, "set-location": true, "export": true, "set": true,
	"echo": true, "true": true, "sleep": true, "start-sleep": true, "remove-item": true,
	"test-path": true, "write-output": true, "write-host": true, "if": true, "then": true,
	"fi": true, "for": true, "do": true, "done": true, "else": true, "(": true, "{": true,
	"}": true, "$?": true,
}

// leading are words that come before the command without being it.
var leading = map[string]bool{"&": true, "sudo": true, "then": true, "else": true, "do": true, "if": true, "elif": true, "while": true, "until": true}

// splitCommand splits a shell command on &&, ||, ; and | outside quotes. A command with a
// here-document is cut after the line that opens it, so the document is not read as
// commands. Newlines split too.
func splitCommand(cmd string) []string {
	if i := strings.Index(cmd, "<<"); i >= 0 {
		if j := strings.Index(cmd[i:], "\n"); j >= 0 {
			cmd = cmd[:i+j]
		}
	}
	var out []string
	var cur strings.Builder
	var quote rune
	flush := func() {
		out = append(out, cur.String())
		cur.Reset()
	}
	rs := []rune(cmd)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
			cur.WriteRune(c)
		case c == '"' || c == '\'':
			quote = c
			cur.WriteRune(c)
		case c == ';' || c == '|' || c == '\n':
			flush()
		case c == '&' && i+1 < len(rs) && rs[i+1] == '&':
			flush()
			i++
		default:
			cur.WriteRune(c)
		}
	}
	flush()
	return out
}

// words splits one segment on spaces outside quotes, keeping the quotes in the words.
func words(seg string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	for _, c := range seg {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
			cur.WriteRune(c)
		case c == '"' || c == '\'':
			quote = c
			cur.WriteRune(c)
		case c == ' ' || c == '\t' || c == '\r':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// commandWords returns the program of each segment of a shell command, lowercased,
// without its folder or .exe, and without the plumbing words.
func commandWords(cmd string) []string {
	var out []string
	for _, seg := range splitCommand(cmd) {
		ws := words(strings.TrimSpace(seg))
		for len(ws) > 0 && (leading[ws[0]] || assign.MatchString(ws[0])) {
			ws = ws[1:]
		}
		if len(ws) == 0 {
			continue
		}
		w := ws[0]
		if strings.HasPrefix(w, "$") || strings.HasPrefix(w, "#") { // $env:X = ..., $?, comments
			continue
		}
		w = strings.TrimRight(strings.TrimLeft(w, "({!"), ")}")
		w = strings.ReplaceAll(w, `"`, "")
		w = strings.ReplaceAll(w, `'`, "")
		w = strings.ToLower(baseName(w))
		w = strings.TrimSuffix(w, ".exe")
		if w == "" || plumbing[w] {
			continue
		}
		if c := w[0]; !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.') {
			continue
		}
		out = append(out, w)
	}
	return out
}

// ---- small helpers ----

type counter map[string]int

type entry struct {
	name string
	n    int
}

// top returns the n largest entries (all when n is 0), most first, ties by name.
func (c counter) top(n int) []entry {
	out := make([]entry, 0, len(c))
	for k, v := range c {
		out = append(out, entry{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].n != out[j].n {
			return out[i].n > out[j].n
		}
		return out[i].name < out[j].name
	})
	if n > 0 && len(out) > n {
		out = out[:n]
	}
	return out
}
