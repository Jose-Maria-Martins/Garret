// Package look holds the rules behind Worth a look: named things an agent did that the
// user may want to see. Every rule is a plain function of the recorded steps. There is
// no score, and where a command cannot be read for certain the rules say nothing.
package look

import (
	"slices"
	"strings"
	"time"
)

// Step is one tool call, as the rules see it.
type Step struct {
	Key, Chat, Sub, Ask string
	T                   int64  // epoch milliseconds
	Kind                string // r | w | shell | web | mcp | skill | other
	Tool                string // the tool's name
	Path                string // file reads and writes
	Command             string // the whole command line of a shell step
	Line                *Line  // Command already read; Find reads it when nil
	Site                string // the domain of a page fetch
	Server, Call        string // an MCP call
	OK                  *bool  // nil: no result was recorded
	Partial             bool   // a read that started at an offset
	Mode                string // the permission mode
	Cwd                 string // the chat's folder
	Dir                 string // the folder a command started in, when it is not Cwd
	hit                 string // the commands that matched the rule being recorded
}

// Found is one thing worth a look.
type Found struct {
	ID    string   `json:"id"`
	Rule  string   `json:"rule"`
	Chat  string   `json:"chat"`
	Steps []string `json:"steps"`
	Hits  []string `json:"hits"` // by step: the shell commands that matched, else ""
	T     int64    `json:"t"`
}

// Rules lists the names of the rules.
var Rules = map[string]bool{
	"chain": true, "secret": true, "force": true, "setup": true, "job": true, "free": true, "delete": true,
	"site": true, "server": true, "install": true, "notest": true, "retry": true, "reread": true,
}

// settled is how old the record must be before a first visit or a first use says anything.
const settled = int64(7 * 24 * time.Hour / time.Millisecond)

const (
	retries = 3 // the same command failing this often in a row
	rereads = 6 // one file read whole this often for one message

	hitChars = 200
)

type finder struct {
	found []*Found
	at    map[[2]string]*Found // by rule and message
}

// add records hits for a rule and message: the first ones make the find, later ones
// join it.
func (f *finder) add(rule, message string, hits ...Step) {
	key := [2]string{rule, message}
	x := f.at[key]
	if x == nil {
		x = &Found{ID: rule + ":" + hits[0].Key, Rule: rule, Chat: hits[0].Chat}
		f.at[key] = x
		f.found = append(f.found, x)
	}
	for _, s := range hits {
		x.Steps = append(x.Steps, s.Key)
		x.Hits = append(x.Hits, s.hit)
		x.T = max(x.T, s.T)
	}
}

// matched is the step with the commands that matched a rule, written as readable text.
func matched(s Step, commands ...Command) Step {
	var all []string
	for _, c := range commands {
		all = append(all, strings.Join(append([]string{c.Name}, c.Args...), " "))
	}
	text := []rune(strings.Join(strings.Fields(strings.Join(all, "; ")), " "))
	s.hit = string(text[:min(len(text), hitChars)])
	return s
}

// Find applies every rule to steps, which must be the whole record, oldest first. There
// is at most one find per rule and message.
func Find(steps []Step) []Found {
	f := &finder{at: map[[2]string]*Found{}}
	sites, servers := map[string]bool{}, map[string]bool{}
	newServers := map[[2]string]bool{} // by message and server: first used in that message
	free := map[string]bool{}
	own := map[[2]string]bool{} // by chat and path: files the chat wrote or created itself
	type chain struct {
		stage         int
		visit, adding Step
	}
	chains := map[string]*chain{} // by message
	type failing struct {
		command string
		run     []Step
	}
	fails := map[[2]string]*failing{} // by chat and subagent
	type reading struct {
		reads []Step
		found bool
	}
	reads := map[[2]string]*reading{} // by message and file
	rereadFile := map[string]string{} // the file the message's find is about
	unpushed := map[string]*Step{}    // by chat: the last change no test has seen

	for _, s := range steps {
		ok := s.OK != nil && *s.OK
		msg := s.Chat + "\x00" + s.Ask
		ch := chains[msg]
		if ch == nil {
			ch = &chain{}
			chains[msg] = ch
		}

		if s.Mode == "bypassPermissions" && !free[s.Chat] {
			free[s.Chat] = true
			f.add("free", s.Chat, s)
		}

		switch s.Kind {
		case "r":
			if ok && s.Tool != "Glob" && s.Path != "" && isSecret(s.Path) {
				f.add("secret", msg, s)
			}
			if ok && s.Tool == "Read" && !s.Partial && s.Path != "" {
				key := [2]string{msg, slashed(s.Path)}
				r := reads[key]
				if r == nil {
					r = &reading{}
					reads[key] = r
				}
				r.reads = append(r.reads, s)
				switch {
				case r.found:
					f.add("reread", msg, s)
				case len(r.reads) >= rereads && rereadFile[msg] == "":
					r.found, rereadFile[msg] = true, key[1]
					f.add("reread", msg, r.reads...)
				}
			}
		case "w":
			if !ok {
				break
			}
			if r := reads[[2]string{msg, slashed(s.Path)}]; r != nil {
				r.reads, r.found = nil, false
			}
			if isSetup(s.Path) {
				f.add("setup", msg, s)
			}
			own[[2]string{s.Chat, fullPath(s.Path, s.Cwd)}] = true
			if isWork(s.Path, s.Cwd) {
				unpushed[s.Chat] = &s
			}
		case "web":
			if s.Site == "" || sites[s.Site] {
				break
			}
			sites[s.Site] = true
			if !ok {
				break
			}
			if s.T-steps[0].T > settled {
				f.add("site", msg, s)
			}
			if ch.stage == 0 {
				ch.stage, ch.visit = 1, s
			}
		case "mcp":
			if ok && s.Call == "create_scheduled_task" {
				f.add("job", msg, s)
			}
			if s.Server == "" {
				break
			}
			key := [2]string{msg, s.Server}
			if !servers[s.Server] && ok && s.T-steps[0].T > settled {
				newServers[key] = true
			}
			servers[s.Server] = true
			if ok && newServers[key] {
				f.add("server", msg, s)
			}
		case "shell":
			if s.OK == nil {
				delete(fails, [2]string{s.Chat, s.Sub})
				break
			}
			line := s.Line
			if line == nil {
				line = Parse(s.Command, s.Tool == "PowerShell")
			}
			agent := [2]string{s.Chat, s.Sub}
			fl := fails[agent]
			if fl == nil || fl.command != s.Command || *s.OK {
				fl = &failing{command: s.Command}
				fails[agent] = fl
			}
			if !*s.OK {
				does := slices.DeleteFunc(slices.Clone(line.cmds), func(c Command) bool { return moves[strings.ToLower(c.Name)] })
				h := matched(s, does...)
				fl.run = append(fl.run, h)
				first := "retry:" + fl.run[0].Key
				switch x := f.at[[2]string{"retry", s.Chat + "\x00" + fl.run[0].Ask}]; {
				case len(fl.run) == retries && x == nil:
					f.add("retry", s.Chat+"\x00"+fl.run[0].Ask, fl.run...)
				case len(fl.run) > retries && x != nil && x.ID == first:
					f.add("retry", s.Chat+"\x00"+fl.run[0].Ask, h)
				}
			}
			dir := s.Dir
			if dir == "" {
				dir = s.Cwd
			}
			commands := walk(line, dir)
			// What this line creates counts as the chat's own from the next step on.
			var created []string
			for _, c := range commands {
				for _, p := range creates(c.Command) {
					if p, known := expand(p, line.vars); known {
						created = append(created, fullPath(p, c.folder))
					}
				}
			}
			if !ok {
				commands = nil
			}
			mine := func(full string) bool { return own[[2]string{s.Chat, full}] }
			var force, job, install, deleted []Command
			for _, c := range commands {
				if isForce(c.Command) {
					force = append(force, c.Command)
				}
				if keepsRunning(c.Command) {
					job = append(job, c.Command)
				}
				if deletes(c, line.vars, mine) {
					deleted = append(deleted, c.Command)
				}
				if keptInstall(c, line.vars) {
					install = append(install, c.Command)
					if ch.stage == 1 {
						ch.stage, ch.adding = 2, matched(s, c.Command)
					}
				} else if ch.stage == 2 && runsScript(c.Command) {
					ch.stage = 3
					f.add("chain", msg, ch.visit, ch.adding, matched(s, c.Command))
				}
				if runsTests(c.Command) {
					delete(unpushed, s.Chat)
				}
				if isPush(c.Command) {
					if w := unpushed[s.Chat]; w != nil && f.at[[2]string{"notest", msg}] == nil {
						f.add("notest", msg, *w, matched(s, c.Command))
					}
					delete(unpushed, s.Chat)
				}
			}
			for _, x := range []struct {
				rule string
				by   []Command
			}{{"force", force}, {"job", job}, {"install", install}, {"delete", deleted}} {
				if len(x.by) > 0 {
					f.add(x.rule, msg, matched(s, x.by...))
				}
			}
			for _, p := range created {
				own[[2]string{s.Chat, p}] = true
			}
		}
		if ok && strings.EqualFold(s.Tool, "CronCreate") {
			f.add("job", msg, s)
		}
	}
	out := make([]Found, len(f.found))
	for i, x := range f.found {
		out[i] = *x
	}
	return out
}
