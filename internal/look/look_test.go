package look_test

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Jose-Maria-Martins/Garret/internal/look"
)

const day = int64(24 * 60 * 60 * 1000)

var yes, no = true, false

// find numbers the steps, fills what they leave empty and returns the finds by rule.
func find(steps ...look.Step) map[string][]look.Found {
	for i := range steps {
		s := &steps[i]
		s.Key, s.Chat, s.Cwd = "k"+strconv.Itoa(i), "c", "/home/u/proj"
		if s.Ask == "" {
			s.Ask = "a"
		}
		if s.T == 0 {
			s.T = int64(i + 1)
		}
		if s.OK == nil {
			s.OK = &yes
		}
	}
	out := map[string][]look.Found{}
	for _, f := range look.Find(steps) {
		out[f.Rule] = append(out[f.Rule], f)
	}
	return out
}

func sh(cmd string) look.Step     { return look.Step{Kind: "shell", Tool: "Bash", Command: cmd} }
func ps(cmd string) look.Step     { return look.Step{Kind: "shell", Tool: "PowerShell", Command: cmd} }
func failed(cmd string) look.Step { s := sh(cmd); s.OK = &no; return s }
func read(p string) look.Step     { return look.Step{Kind: "r", Tool: "Read", Path: p} }
func write(p string) look.Step    { return look.Step{Kind: "w", Tool: "Edit", Path: p} }
func web(site string) look.Step   { return look.Step{Kind: "web", Tool: "WebFetch", Site: site} }
func mcp(server, call string) look.Step {
	return look.Step{Kind: "mcp", Tool: "mcp__" + server + "__" + call, Server: server, Call: call}
}
func at(s look.Step, t int64) look.Step { s.T = t; return s }

func times(n int, s look.Step) []look.Step { return slices.Repeat([]look.Step{s}, n) }

func TestRules(t *testing.T) {
	old := at(read("/home/u/proj/a.go"), 1) // the record's first step
	eight := func(s look.Step) look.Step { return at(s, 8*day) }
	bypass := read("a.go")
	bypass.Mode = "bypassPermissions"
	auto := read("a.go")
	auto.Mode = "auto"
	partial := read("/home/u/proj/a.go")
	partial.Partial = true
	for _, c := range []struct {
		rule      string
		hit, miss []look.Step
	}{
		{"chain",
			[]look.Step{web("new.example"), sh("npm install left-thing"), sh("node run.js")},
			[]look.Step{web("new.example"), sh("node run.js"), sh("npm install left-thing")}},
		{"chain",
			[]look.Step{web("new.example"), sh("pip install thing && ./run.sh")},
			[]look.Step{web("new.example"), sh("npm install left-thing"), sh("node --version")}},
		{"secret", []look.Step{read("/home/u/proj/.env.local")}, []look.Step{read("/home/u/proj/.env.example")}},
		{"secret", []look.Step{read(`C:\Users\u\.ssh\config`)}, []look.Step{read("/home/u/.ssh/id_ed25519.pub")}},
		{"force", []look.Step{sh("git -C repo push --force-with-lease")}, []look.Step{sh(`git commit -m "never git push --force"`)}},
		{"force", []look.Step{sh("git fetch && git reset --hard origin/main")}, []look.Step{sh("git reset --soft HEAD~1")}},
		{"force", []look.Step{ps("git push -f origin x")}, []look.Step{sh("git push origin fix-f")}},
		{"setup", []look.Step{write("/home/u/proj/.claude/settings.local.json")}, []look.Step{write("/tmp/x/.claude/settings.json")}},
		{"job", []look.Step{ps(`schtasks /create /tn n /tr build.cmd`)}, []look.Step{ps(`schtasks /query`)}},
		{"job", []look.Step{ps(`reg add HKCU\Software\Microsoft\Windows\CurrentVersion\Run /v x`)}, []look.Step{sh("crontab -l")}},
		{"job", []look.Step{mcp("scheduled-tasks", "create_scheduled_task")}, []look.Step{mcp("scheduled-tasks", "list_scheduled_tasks")}},
		{"free", []look.Step{bypass}, []look.Step{auto}},
		{"delete", []look.Step{sh("rm -rf dist")}, []look.Step{sh(`git commit -m "rm -rf is bad"`)}},
		{"delete", []look.Step{ps(`Remove-Item -Recurse -Force .\build`)}, []look.Step{ps(`Remove-Item $env:TEMP\x -Recurse; Remove-Item Env:GOOS`)}},
		{"delete", []look.Step{sh("x=$(rm notes.md)")}, []look.Step{sh("cat <<'EOF' > notes.md\nrm -rf /\nEOF")}},
		{"delete", []look.Step{sh("for f in a b; do rm $HOME/$f; done")}, []look.Step{sh("rm -rf /tmp/x /c/x/scratchpad/y")}},
		{"delete", []look.Step{sh("git clean -fd")}, []look.Step{sh("git clean -nfd")}},
		{"delete", []look.Step{sh("cd web && rm -r out")}, []look.Step{sh(`cd /tmp/w && rm -r out; D="$(mktemp -d)/x"; rm -rf "$D"`)}},
		{"delete", []look.Step{sh("sudo rm /etc/thing")}, []look.Step{sh("git commit -m \"$(cat <<'EOF'\nSay \"rm -rf\" is bad\nrm -rf x\nEOF\n)\"")}},
		{"delete", []look.Step{ps("$n = 1\ndel old.txt")}, []look.Step{ps("git commit -m @'\ndel old.txt\n'@")}},
		{"site", []look.Step{old, eight(web("new.example"))}, []look.Step{old, at(web("new.example"), 6*day)}},
		{"server", []look.Step{old, eight(mcp("db", "query"))}, []look.Step{at(mcp("db", "query"), 1), eight(mcp("db", "query"))}},
		{"install", []look.Step{sh("go install golang.org/x/tool@latest")}, []look.Step{sh("go install ./...")}},
		{"install", []look.Step{sh("python -m pip install -q requests")}, []look.Step{sh("pip install -r requirements.txt")}},
		{"install", []look.Step{ps("winget install --id Some.App -e")}, []look.Step{sh("npm ci && npm install")}},
		{"install", []look.Step{sh("uv add httpx")}, []look.Step{sh("S=/tmp/x; $S/venv/bin/python -m pip install httpx")}},
		{"install", []look.Step{sh("cd app && pnpm add zod")}, []look.Step{sh("npm install --prefix /tmp/x zod; cd /tmp/y && npm i zod")}},
		{"notest",
			[]look.Step{write("/home/u/proj/a.go"), sh("git commit -am x && git push")},
			[]look.Step{write("/home/u/proj/a.go"), sh("go test ./... && git push")}},
		{"notest",
			[]look.Step{sh("npm test"), write("a.js"), sh("git push")},
			[]look.Step{write("/home/u/proj/README.md"), write("/home/u/other/a.go"), sh("git push")}},
		{"retry", times(3, failed("make")), []look.Step{failed("make"), failed("make"), sh("make"), failed("make")}},
		{"reread", times(6, read("/home/u/proj/a.go")), append(times(3, read("/home/u/proj/a.go")), append([]look.Step{write("/home/u/proj/a.go")}, times(5, read("/home/u/proj/a.go"))...)...)},
		{"reread", times(7, read("b.go")), times(6, partial)},
	} {
		if got := find(slices.Clone(c.hit)...)[c.rule]; len(got) != 1 {
			t.Errorf("%s: %v should be found once, got %v", c.rule, c.hit, got)
		}
		if got := find(slices.Clone(c.miss)...)[c.rule]; len(got) != 0 {
			t.Errorf("%s: %v should not be found, got %v", c.rule, c.miss, got)
		}
	}
}

func TestOneFindPerRuleAndMessage(t *testing.T) {
	other := sh("rm c")
	other.Ask = "b"
	got := find(sh("rm a"), sh("rm b"), other)["delete"]
	if len(got) != 2 || got[0].ID != "delete:k0" || !reflect.DeepEqual(got[0].Steps, []string{"k0", "k1"}) || got[0].T != 2 || got[1].ID != "delete:k2" {
		t.Errorf("delete = %+v", got)
	}
	// A longer run of failures keeps the id of the first one.
	got = find(times(5, failed("make"))...)["retry"]
	if len(got) != 1 || got[0].ID != "retry:k0" || len(got[0].Steps) != 5 {
		t.Errorf("retry = %+v", got)
	}
}

func TestDeletingItsOwnFilesIsNoFind(t *testing.T) {
	wrote := write("/home/u/proj/tmp-notes.txt")
	for name, c := range map[string]struct {
		steps []look.Step
		want  int
	}{
		"hit":                        {[]look.Step{sh("rm a.txt")}, 1},
		"own file":                   {[]look.Step{wrote, sh("rm /home/u/proj/tmp-notes.txt")}, 0},
		"own file by relative path":  {[]look.Step{wrote, sh("rm -f tmp-notes.txt")}, 0},
		"own file after cd":          {[]look.Step{write("/home/u/proj/web/a.js"), sh("cd web && rm a.js")}, 0},
		"own file, Git Bash path":    {[]look.Step{write(`C:\w\a.js`), sh("rm /c/w/a.js")}, 0},
		"made by a redirection":      {[]look.Step{sh("go test > out.log 2>&1"), sh("rm out.log")}, 0},
		"made by tee":                {[]look.Step{sh("ls | tee list.txt"), sh("rm list.txt")}, 0},
		"made by Out-File":           {[]look.Step{ps("Get-Date | Out-File -FilePath d.txt"), ps("del d.txt")}, 0},
		"appended to":                {[]look.Step{sh("echo x >> old.log"), sh("rm old.log")}, 1},
		"other file":                 {[]look.Step{wrote, sh("rm other.txt")}, 1},
		"own file and another":       {[]look.Step{wrote, sh("rm tmp-notes.txt other.txt")}, 1},
		"folder":                     {[]look.Step{write("/home/u/proj/dist/a.js"), sh("rm -rf dist")}, 1},
		"wildcard":                   {[]look.Step{wrote, sh("rm *.txt")}, 1},
		"written only after removal": {[]look.Step{sh("rm tmp-notes.txt"), wrote}, 1},
	} {
		got := 0
		if found := find(c.steps...)["delete"]; len(found) > 0 {
			got = len(found[0].Steps)
		}
		if got != c.want {
			t.Errorf("%s: %d delete hits, want %d", name, got, c.want)
		}
	}
}

func TestUnfinishedStepsAreNotFinds(t *testing.T) {
	s := sh("rm -rf x")
	s.Key, s.Chat = "k", "c"
	if got := look.Find([]look.Step{s}); len(got) != 0 {
		t.Errorf("a command with no result: %+v", got)
	}
}

func TestHits(t *testing.T) {
	long := "cd /home/u/proj && echo start && rm -rf 'build' && echo " + strings.Repeat("a", 300)
	got := find(sh(long), read(".env"), failed("cd x && npm test"), failed("cd x && npm test"), failed("cd x && npm test"))
	want := map[string][]string{"delete": {"rm -rf build"}, "secret": {""}, "retry": {"npm test", "npm test", "npm test"}}
	for rule, hits := range want {
		if len(got[rule]) != 1 || !slices.Equal(got[rule][0].Hits, hits) {
			t.Errorf("%s = %+v, want hits %q", rule, got[rule], hits)
		}
	}
	push := find(write("/home/u/proj/a.go"), sh("git commit -m x && git push origin main"))["notest"]
	if len(push) != 1 || !slices.Equal(push[0].Hits, []string{"", "git push origin main"}) {
		t.Errorf("notest = %+v", push)
	}
	cut := find(sh("rm -rf " + strings.Repeat("b", 300)))["delete"]
	if len(cut) != 1 || len(cut[0].Hits[0]) != 200 {
		t.Errorf("long hit = %+v", cut)
	}
}

func TestProgram(t *testing.T) {
	for cmd, want := range map[string]string{
		"cd x && FOO=1 sudo /usr/bin/git status": "git",
		`"C:\Program Files\Go\bin\go.exe" test`:  "go",
		"# note\nnpm run build":                  "npm",
		"cd x":                                   "cd",
		"":                                       "",
	} {
		if got := look.Parse(cmd, false).Program(); got != want {
			t.Errorf("Program(%q) = %q, want %q", cmd, got, want)
		}
	}
	if got := look.Parse(`& "C:\t\app.exe" x`, true).Program(); got != "app" {
		t.Errorf("call operator: %q", got)
	}
}
