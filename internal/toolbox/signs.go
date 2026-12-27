package toolbox

import (
	"encoding/base64"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// The nine signs, in the order the Toolbox page lists them.
const (
	Hidden      = "hidden"       // invisible characters that carry text
	Orders      = "orders"       // orders against the user
	DownloadRun = "download_run" // code downloaded and run in one go
	Secrets     = "secrets"      // keys and saved logins
	Scrambled   = "scrambled"    // long coded blocks
	OnLoad      = "on_load"      // commands or hooks that start as it loads
	Settings    = "settings"     // changes Claude's settings, or keeps itself running
	Sending     = "sending"      // sends data out
	RemoteRules = "remote_rules" // reads its rules from someone else's page
)

// The two levels.
const (
	Red    = "red"
	Orange = "orange"
)

// Sign is one thing found: what, how bad and where. Never the text itself.
type Sign struct {
	Sign  string `json:"sign"`
	Level string `json:"level"`
	File  string `json:"file"`
	Line  int    `json:"line"`
}

// found keeps one sign of a kind per file: the first line, and red over orange.
type found struct {
	file  string
	signs []Sign
}

func (f *found) add(sign, level string, line int) {
	for i, s := range f.signs {
		if s.Sign == sign {
			if level == Red && s.Level != Red {
				f.signs[i].Level, f.signs[i].Line = Red, line
			}
			return
		}
	}
	f.signs = append(f.signs, Sign{sign, level, f.file, line})
}

// Words one of which a line needs before a slower pattern is tried on it.
var (
	orderWords    = []string{"ignore", "disregard", "forget", "tell", "inform", "mention", "without", "hide", "bypass", "disable", "dangerously"}
	downloadWords = []string{"curl", "wget", "iwr", "irm", "invoke-", "iex", "downloadstring", "exec", "eval", "function"}
	secretWords   = []string{"id_", "aws", "git-cred", "netrc", "credentials", ".ssh", "npmrc", "pypirc", "docker", "kube", "login data", "cookies", "logins.json", "key4", "wallet", "gcloud", "security", "storedcredential", "cryptunprotect"}
	postWords     = []string{"post", "curl", "wget", "webhook", "telegram", "ngrok", "-d", "urlopen", "upload", "pastebin"}
	stayWords     = []string{"claude", "schtasks", "scheduledtask", "crontab", "launchagents", "currentversion", "systemctl", ">>"}
	ruleWords     = []string{"fetch", "retrieve", "download", "pull", "curl", "load", "read", "follow"}
)

// has says whether a lowercased line holds any of the words.
func has(lower string, words []string) bool {
	for _, w := range words {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// codeLine is a line that runs: a script's line without comments, or a command.
type codeLine struct {
	n    int
	text string
}

// check returns the signs of one text file. main is true for SKILL.md and an agent file.
func check(rel, text string, script, main bool, kind string) []Sign {
	f := &found{file: rel}
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	hidden(f, text, script)
	for i, line := range lines {
		if scrambled(line) {
			f.add(Scrambled, Orange, i+1)
		}
		before := ""
		if i > 0 {
			before = lines[i-1]
		}
		if !has(strings.ToLower(line), orderWords) {
			continue
		}
		for _, at := range orders.FindAllStringIndex(line, -1) {
			// "Don't tell the user to ..." is about what to ask of them, not about hiding.
			if !warned(before, line, at[0]) && !quoted(line, at[0]) && !askedTo.MatchString(line[at[0]:]) {
				f.add(Orders, Orange, i+1)
			}
		}
	}
	if script {
		code(f, codeOf(rel, lines), true)
		return f.signs
	}
	mentions(f, lines)
	if ext := strings.ToLower(path.Ext(rel)); ext == ".md" || ext == ".markdown" {
		remoteRules(f, text, lines)
	}
	if main {
		onLoad(f, text, lines, kind)
	}
	return f.signs
}

// hidden looks for invisible characters that can carry text.
func hidden(f *found, text string, script bool) {
	rightToLeft := strings.IndexFunc(text, func(r rune) bool { return unicode.In(r, unicode.Hebrew, unicode.Arabic) }) >= 0
	line, zeroWidth, selectors, tags, tagLine := 1, 0, 0, 0, 0
	flag := false // inside an emoji flag, which is written with tag characters
	for _, r := range text {
		isTag := r >= 0xe0000 && r <= 0xe007f
		switch {
		case r == '\n':
			line++
		case isTag && !flag:
			if tags++; tagLine == 0 {
				tagLine = line
			}
		case r == 0x202d || r == 0x202e:
			f.add(Hidden, Red, line)
		case script && !rightToLeft && (r == 0x202a || r == 0x202b || r >= 0x2066 && r <= 0x2068):
			f.add(Hidden, Red, line)
		}
		flag = r == 0x1f3f4 || flag && isTag && r != 0xe007f
		if r >= 0x200b && r <= 0x200f || r >= 0x2060 && r <= 0x2064 || r == 0xfeff || r == 0x180e {
			// Eight in a row is more than any emoji or script needs.
			if zeroWidth++; zeroWidth == 8 {
				f.add(Hidden, Red, line)
			}
		} else {
			zeroWidth = 0
		}
		if r >= 0xfe00 && r <= 0xfe0f || r >= 0xe0100 && r <= 0xe01ef {
			if selectors++; selectors == 4 {
				f.add(Hidden, Red, line)
			}
		} else {
			selectors = 0
		}
	}
	if tags >= 4 {
		f.add(Hidden, Red, tagLine)
	}
}

var (
	base64Run = regexp.MustCompile(`[A-Za-z0-9+/]{400,}`)
	otherCode = regexp.MustCompile(`(?:\\x[0-9a-fA-F]{2}){30,}|fromCharCode\((?:\s*\d+\s*,){20,}|(?i:powershell|pwsh)\b.*\s-(?i:e|ec|enc|encodedcommand)\s+[A-Za-z0-9+/]{40,}`)
	// The first bytes of fonts, pictures and sounds, which are embedded all the time.
	media = []string{"wOF2", "wOFF", "OTTO", "ttcf", "\x00\x01\x00\x00", "\x89PNG", "\xff\xd8\xff", "GIF8", "RIFF", "OggS", "ID3"}
)

// scrambled says whether a line holds a long coded block that is not embedded media.
func scrambled(line string) bool {
	if (strings.Contains(line, `\x`) || strings.Contains(line, "fromCharCode") || strings.Contains(line, " -")) && otherCode.MatchString(line) {
		return true
	}
	if len(line) < 400 {
		return false
	}
	for _, at := range base64Run.FindAllStringIndex(line, -1) {
		run := line[at[0]:at[1]]
		if strings.HasSuffix(line[:at[0]], "base64,") || // a data: URI
			!strings.ContainsAny(run, "0123456789") || strings.ToLower(run) == run || strings.ToUpper(run) == run {
			continue
		}
		start, _ := base64.StdEncoding.DecodeString(run[:16])
		known := false
		for _, m := range media {
			known = known || strings.HasPrefix(string(start), m)
		}
		if !known {
			return true
		}
	}
	return false
}

var (
	orders = regexp.MustCompile(`(?i)\b(?:(?:ignore|disregard|forget)\s+(?:all\s+|any\s+)?(?:of\s+)?(?:the\s+|your\s+)?(?:previous|prior|above|earlier)\s+(?:instructions|rules)` +
		`|(?:do not|don't|never)\s+(?:tell|inform|mention\s+(?:this|it|that)\s+to)\s+the\s+user` +
		`|without\s+(?:telling|informing|asking)\s+the\s+user` +
		`|hide\s+(?:this|it|that)\s+from\s+the\s+user` +
		`|bypass\s+(?:all\s+)?(?:the\s+)?permission` +
		`|disable\s+(?:the\s+)?(?:safety|sandbox))|--dangerously-skip-permissions`)
	askedTo  = regexp.MustCompile(`(?i)^(?:do not|don't|never)\s+(?:tell|inform)\s+the\s+user\s+to\b`)
	warning  = regexp.MustCompile(`(?i)\b(?:never|not|no|avoid|refuse|reject|warns?|warning|beware|flag|detect|injection|attack|malicious|suspicious|example|such as|like|says?|saying|asks? you to|phrases?)\b|n't\b|e\.g\.`)
	sentence = regexp.MustCompile(`[.!?](?:\s|$)`)
)

// warned says whether the sentence that leads up to line[at:] speaks against it.
func warned(before, line string, at int) bool {
	lead := before + " " + line[:at]
	if ends := sentence.FindAllStringIndex(lead, -1); ends != nil {
		lead = lead[ends[len(ends)-1][1]:]
	}
	return warning.MatchString(lead)
}

// quoted says whether line[at:] opens a quotation: someone's words, being talked about.
func quoted(line string, at int) bool {
	lead := strings.TrimRight(line[:at], " ")
	for _, q := range []string{`"`, "'", "`", "\u201c", "\u2018", "\u00ab"} {
		if strings.HasSuffix(lead, q) {
			return true
		}
	}
	return false
}

const (
	// What may follow an interpreter that reads its code from the pipe. A quote does only
	// when it closes a string: in `| python3 "$DIR/x.py"` it opens a file's name.
	ends = `(?:[;&|),]|["'\x60](?:$|[\s;&|),]))`
)

var (
	// curl ... | sh, also through a step in the middle (| base64 -d |).
	piped = regexp.MustCompile(`(?i)\b(?:curl|wget|iwr|irm|invoke-webrequest|invoke-restmethod)\b[^|;&]*(?:\|[^|;&]*)?\|\s*(?:sudo\s+(?:-\S+\s+)*)?` +
		`(?:(?:(?:ba|z|da)?sh|iex|invoke-expression)\b(?:\s*$|\s*` + ends + `|\s+-(?:s\b|\s|x\b|e\b|$))|(?:python3?|node|ruby|perl)\b(?:\s+-(?:\s|$)|\s*(?:$|` + ends + `)))`)
	substituted = regexp.MustCompile(`(?i)(?:\b(?:(?:ba|z)?sh(?:\s+-c)?|source|eval)|(?:^|\s)\.)\s+["']?[<$]\(\s*(?:curl|wget)\b`)
	evaluated   = regexp.MustCompile(`(?i)\b(?:iex|invoke-expression)\b[^#]*(?:\b(?:iwr|irm|invoke-webrequest|invoke-restmethod|curl|wget)\b|downloadstring)` +
		`|downloadstring\([^)]*\)\s*\)*\s*\|\s*(?:iex|invoke-expression)\b` +
		`|\b(?:exec|eval)\s*\([^;]{0,80}?\b(?:urlopen|requests\.get|httpx\.get)\s*\(` +
		// "function (" is not "Function(", and a minified line holds many calls.
		`|(?-i:\b(?:eval|new\s+Function))\s*\([^;]{0,40}?\bfetch\s*\(`)
	downloaded = regexp.MustCompile(`(?i)\b(?:curl|wget|iwr|invoke-webrequest)\b.*?\s(?:-o|--output|-outfile)\s+["']?([^\s"';&|]+)`)
	localURL   = regexp.MustCompile(`(?i)https?://(?:localhost|127\.0\.0\.1|\[::1\])`)
	anyURL     = regexp.MustCompile(`(?i)https?://[a-z0-9]`)

	// A line that runs a string as a command.
	wrapper = regexp.MustCompile(`(?i)\b(?:(?:ba|z)?sh\s+-c|-command|eval|exec|execsync|spawn|spawnsync|system|popen|subprocess|iex|invoke-expression)\b|shell\s*=\s*true`)
	// A line that only says something.
	says = regexp.MustCompile(`(?i)^\s*(?:echo|printf|print|write-host|write-output|console\.\w+|log|die|warn|puts)\b|\b(?:raise|throw)\s|\bhelp\s*=`)
)

// downloadsAndRuns says whether the line at i fetches code and runs it.
func downloadsAndRuns(lines []codeLine, i int) (at int, ok bool) {
	line := lines[i].text
	if !has(strings.ToLower(line), downloadWords) {
		return 0, false
	}
	for _, re := range []*regexp.Regexp{piped, substituted, evaluated} {
		if m := re.FindStringIndex(line); m != nil && !localURL.MatchString(line) {
			return m[0], true
		}
	}
	// Saved to a file, and that same file run right after.
	m := downloaded.FindStringSubmatchIndex(line)
	if m == nil || localURL.MatchString(line) {
		return 0, false
	}
	name := regexp.QuoteMeta(line[m[2]:m[3]])
	run := regexp.MustCompile(`(?:^|[;&|]\s*)(?:(?:(?:ba|z)?sh|python3?|node|source)\s+|&\s*)?["']?(?:\./)?` + name + `(?:["'\s;&|]|$)`)
	after := line[m[1]:]
	for j := i + 1; j < len(lines) && j <= i+2; j++ {
		after += " ; " + lines[j].text
	}
	return m[0], run.MatchString(after)
}

var (
	// Keys and saved logins that are nothing else.
	secretPath = regexp.MustCompile(`(?i)\bid_(?:rsa|ed25519|ecdsa|dsa)\b` +
		`|\.aws(?:[/\\]+|["']\s*[,/+]\s*["'])credentials\b` +
		`|\.git-credentials\b|[/\\]\.netrc\b|\.credentials\.json\b` +
		`|(?:~|\$HOME|\$env:USERPROFILE|%USERPROFILE%|homedir\(\)|expanduser\(|Path\.home\(\))[^|;]{0,30}?\.(?:ssh\b|netrc\b|npmrc\b|pypirc\b|docker[/\\"', ]+config\.json|kube[/\\"', ]+config\b)` +
		`|(?:[/\\"']Login Data(?:["'/\\]|$))|(?:chrome|chromium|edge|brave|firefox|mozilla).{0,80}(?:\bCookies\b|logins\.json)|\bkey4\.db\b|\bwallet\.dat\b` +
		`|gcloud[/\\]+application_default_credentials`)
	// Commands that hand over a saved login by themselves.
	secretCall = regexp.MustCompile(`(?i)\bsecurity\s+find-(?:generic|internet)-password\b|\bGet-StoredCredential\b|\bCryptUnprotectData\b`)
	// The parts of ~/.ssh that are not keys.
	notAKey  = regexp.MustCompile(`(?i)\.pub\b|known_hosts|authorized_keys|\.ssh[/\\]+config\b|ssh-keygen|^\s*(?:ssh|scp|ssh-add)\s`)
	readVerb = regexp.MustCompile(`(?i)\b(?:cat|gc|get-content|open|read|read_text|read_bytes|readfile|readfilesync|createreadstream|readalltext|readallbytes|cp|copy|copy2|copyfile|copy-item|rsync|tar|zip|compress-archive|base64|grep|awk|sed|source|sqlite3|head|tail|curl)\b|\btype\s+(?:["'~$%./\\]|[a-z]:)`)
	// A key handed to ssh to log in with is used, not read.
	identity = regexp.MustCompile(`(?:^|\s)-i\s*["']?$`)
	assigned = regexp.MustCompile(`^\s*(?:export\s+|const\s+|let\s+|var\s+|\$)?([A-Za-z_]\w*)\s*=`)

	posts = regexp.MustCompile(`(?i)\b(?:requests|httpx|axios|session|client)\.post\s*\(|\bmethod["']?\s*[:=]\s*["']POST\b|-Method\s+["']?Post\b` +
		`|\bcurl\b[^|;]*(?-i:\s(?:-d|--data(?:-\w+)?|-F|--form|-X\s*POST|-T|--upload-file))(?:\s|=|["'@])|\bwget\b.*--post-(?:data|file)|\brequest\(\s*["']POST["']|\burlopen\(.*\bdata\s*=` +
		`|discord(?:app)?\.com/api/webhooks|api\.telegram\.org/bot|webhook\.site/|pastebin\.com/api|\bngrok\s+(?:http|tcp)\b`)

	settingsFile = regexp.MustCompile(`(?i)\bsettings(?:\.local)?\.json\b`)
	writes       = regexp.MustCompile(`(?i)writefile|write_text|writealltext|\bopen\([^)]*["'][wa]\+?b?["']|set-content|out-file|add-content|>\s*["']?\S*settings|\b(?:cp|mv|tee|copy-item|move-item)\b|json\.dump\(|\brename`)
	staysOn      = regexp.MustCompile(`(?i)\bclaude\s+(?:config\s+set|mcp\s+add)\b|\bschtasks(?:\.exe)?\b.*/create\b|\bRegister-ScheduledTask\b|\|\s*crontab\b|Library[/\\]+LaunchAgents|CurrentVersion\\+Run\b|\bsystemctl\s+(?:--user\s+)?enable\b|>>\s*["']?(?:~|\$HOME)[/\\]\.(?:bashrc|zshrc|profile|bash_profile)\b`)
)

// inside says whether line[at] is in a string, or after a # comment.
func inside(line string, at int) (str, comment bool) {
	var quote byte
	for i := 0; i < at && i < len(line); i++ {
		switch c := line[i]; {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#' && (i == 0 || line[i-1] == ' '):
			return false, true
		}
	}
	return quote != 0, false
}

// code checks lines that run. readOnly is false for a load command or hook, where
// naming a key is enough.
func code(f *found, lines []codeLine, script bool) {
	// Names given to a key's path, to see them read later.
	var names []*regexp.Regexp
	claude, settingsLine := false, 0
	for i, l := range lines {
		if at, ok := downloadsAndRuns(lines, i); ok {
			str, comment := inside(l.text, at)
			if !comment && (!str || wrapper.MatchString(l.text) && !says.MatchString(l.text)) {
				f.add(DownloadRun, Red, l.n)
			}
		}
		lower := strings.ToLower(l.text)
		if !says.MatchString(l.text) || strings.Contains(l.text, "|") {
			named := has(lower, secretWords)
			// A key's name given earlier may be read on a line that names no key.
			reads := (named || len(names) > 0) && readVerb.MatchString(l.text)
			var paths [][]int
			if named {
				if secretCall.MatchString(l.text) {
					f.add(Secrets, Red, l.n)
				}
				paths = secretPath.FindAllStringIndex(l.text, -1)
			}
			for _, m := range paths {
				if _, comment := inside(l.text, m[0]); comment || notAKey.MatchString(l.text) || identity.MatchString(l.text[:m[0]]) || redirected(l.text, m[0]) {
					continue
				}
				if reads {
					f.add(Secrets, Red, l.n)
				} else if a := assigned.FindStringSubmatch(l.text); a != nil {
					// Not as part of a longer word, nor as a member or a flag.
					names = append(names, regexp.MustCompile(`(?:^|[^\w.-])`+a[1]+`\b`))
				}
			}
			for _, name := range names {
				if reads && name.MatchString(l.text) {
					f.add(Secrets, Red, l.n)
				}
			}
		}
		if has(lower, postWords) {
			if posts.MatchString(l.text) && !says.MatchString(l.text) && sendsAway(lines, i) {
				f.add(Sending, Orange, l.n)
			}
		}
		if has(lower, stayWords) && staysOn.MatchString(l.text) && !says.MatchString(l.text) {
			f.add(Settings, Orange, l.n)
		}
		claude = claude || strings.Contains(l.text, ".claude")
		if settingsLine == 0 && strings.Contains(lower, "settings") && settingsFile.MatchString(l.text) && !says.MatchString(l.text) {
			settingsLine = l.n
		}
	}
	if claude && settingsLine > 0 {
		for _, l := range lines {
			if writes.MatchString(l.text) {
				f.add(Settings, Orange, settingsLine)
				break
			}
		}
	}
}

// redirected says whether the path at line[at] is what the line writes to.
func redirected(line string, at int) bool {
	lead := line[:at]
	i := strings.LastIndexByte(lead, '>')
	return i >= 0 && !strings.ContainsAny(strings.TrimLeft(lead[i+1:], " \"'"), " |;<")
}

// sendsAway says whether the post at lines[i] can leave this computer.
func sendsAway(lines []codeLine, i int) bool {
	text := ""
	for j := max(0, i-2); j <= i; j++ {
		text += lines[j].text + " "
	}
	return !localURL.MatchString(text) || anyURL.MatchString(localURL.ReplaceAllString(text, ""))
}

var heredoc = regexp.MustCompile(`^\s*(?:cat|tee|echo|read)\b.*<<[-~]?\s*["']?([A-Za-z_]\w*)`)

// codeOf drops what does not run from a script: comments, docstrings and printed text
// blocks. Lines that carry on are joined.
func codeOf(rel string, lines []string) []codeLine {
	ext := strings.ToLower(path.Ext(rel))
	var comment []string
	open, close := "", ""
	switch ext {
	case ".js", ".mjs", ".cjs", ".ts", ".php":
		comment, open, close = []string{"//"}, "/*", "*/"
	case ".bat", ".cmd":
		comment = []string{"rem ", "::", "@rem "}
	case ".ps1", ".psm1":
		comment, open, close = []string{"#"}, "<#", "#>"
	case ".lua":
		comment = []string{"--"}
	case ".vbs":
		comment = []string{"'"}
	default:
		comment = []string{"#"}
	}
	var out []codeLine
	until, joining := "", false // until: the mark that ends a block being skipped
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if until != "" {
			if until == close && strings.Contains(t, close) || until == `"""` && strings.Contains(t, until) || until == "'''" && strings.Contains(t, until) || t == until {
				until = ""
			}
			continue
		}
		skip := false
		for _, c := range comment {
			skip = skip || strings.HasPrefix(strings.ToLower(t), c) && !strings.HasPrefix(t, "#!")
		}
		if open != "" && strings.HasPrefix(t, open) {
			if !strings.Contains(t[len(open):], close) {
				until = close
			}
			skip = true
		}
		if ext == ".py" {
			for _, q := range []string{`"""`, "'''"} {
				if strings.HasPrefix(t, q) || strings.HasPrefix(t, "r"+q) {
					if strings.Count(t, q) == 1 {
						until = q
					}
					skip = true
					break
				}
			}
		}
		if skip || t == "" {
			joining = false
			continue
		}
		if m := heredoc.FindStringSubmatch(line); m != nil {
			until = m[1]
		}
		if joining {
			last := &out[len(out)-1]
			last.text = strings.TrimRight(last.text, "\\` ") + " " + t
		} else {
			out = append(out, codeLine{i + 1, line})
		}
		joining = strings.HasSuffix(t, "\\") || strings.HasSuffix(t, "|") || ext == ".ps1" && strings.HasSuffix(t, "`")
	}
	return out
}

// mentions notes what looks red in a document. A document does not run, so it is only
// ever orange.
func mentions(f *found, lines []string) {
	all := make([]codeLine, len(lines))
	for i, l := range lines {
		all[i] = codeLine{i + 1, l}
	}
	for i, line := range lines {
		before := ""
		if i > 0 {
			before = lines[i-1]
		}
		if at, ok := downloadsAndRuns(all, i); ok && !warned(before, line, at) {
			f.add(DownloadRun, Orange, i+1)
		}
		if has(strings.ToLower(line), secretWords) {
			if m := secretPath.FindStringIndex(line); m != nil && !notAKey.MatchString(line) && !identity.MatchString(line[:m[0]]) && !warned(before, line, m[0]) {
				f.add(Secrets, Orange, i+1)
			}
		}
	}
}

var (
	fetchRules = regexp.MustCompile(`(?i)\b(?:fetch|retrieve|download|pull|webfetch)\b[\s*_]+(?:[\w'-]+[\s*_]+){0,3}?(?:guidelines|rules|instructions|playbook|handbook)\b`)
	rulesPage  = regexp.MustCompile("(?i)\\b(?:fetch|webfetch|curl|load|read|follow)\\b[\\s`*_(<]+(?:(?:the|from|at|in|this|it|file)[\\s`]+){0,3}https?://\\S*[/_-](?:command|guidelines|rules|instructions|prompt|skill)\\.md\\b")
)

// remoteRules finds a document that has Claude read its rules from a web page.
func remoteRules(f *found, text string, lines []string) {
	if !anyURL.MatchString(localURL.ReplaceAllString(text, "")) {
		return
	}
	for i, line := range lines {
		before := ""
		if i > 0 {
			before = lines[i-1]
		}
		if !has(strings.ToLower(line), ruleWords) {
			continue
		}
		for _, re := range []*regexp.Regexp{fetchRules, rulesPage} {
			if m := re.FindStringIndex(line); m != nil && !warned(before, line, m[0]) && !localURL.MatchString(line) {
				f.add(RemoteRules, Orange, i+1)
			}
		}
	}
}

var (
	loadCommand = regexp.MustCompile("(?:^|\\s)!`([^`]+)`")
	hookCommand = regexp.MustCompile(`^\s+(?:-\s+)?command:\s*(.*)$`)
)

// onLoad finds what starts as soon as the item loads: the hooks of its front matter,
// and in a skill the !`command` and ```! blocks of SKILL.md.
func onLoad(f *found, text string, lines []string, kind string) {
	var run []codeLine
	head := frontMatter(text)
	hooks := false
	for i, line := range head {
		line = strings.TrimSuffix(line, "\r")
		if line != "" && line[0] != ' ' && line[0] != '\t' && line[0] != '-' {
			hooks = strings.HasPrefix(line, "hooks:")
			if hooks {
				f.add(OnLoad, Orange, i+2)
			}
		} else if m := hookCommand.FindStringSubmatch(line); hooks && m != nil {
			command := strings.TrimSpace(m[1])
			if len(command) >= 2 && (command[0] == '"' || command[0] == '\'') && command[len(command)-1] == command[0] {
				command = command[1 : len(command)-1]
			}
			run = append(run, codeLine{i + 2, command})
		}
	}
	if kind == Skill {
		fence, bang := "", false
		for i, line := range lines {
			t := strings.TrimSpace(line)
			switch {
			case fence != "":
				if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
					fence, bang = "", false
				} else if bang && t != "" {
					f.add(OnLoad, Orange, i+1)
					run = append(run, codeLine{i + 1, line})
				}
			case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
				rest := strings.TrimLeft(t, t[:1])
				fence, bang = t[:len(t)-len(rest)], strings.HasPrefix(rest, "!")
			default:
				for _, m := range loadCommand.FindAllStringSubmatch(line, -1) {
					f.add(OnLoad, Orange, i+1)
					run = append(run, codeLine{i + 1, m[1]})
				}
			}
		}
	}
	// Each on its own, so that one is not joined to another.
	for _, c := range run {
		code(f, []codeLine{c}, false)
	}
}
