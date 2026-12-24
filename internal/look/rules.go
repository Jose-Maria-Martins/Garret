package look

import (
	"path"
	"regexp"
	"strings"
)

// ---- files ----

func slashed(p string) string { return strings.ToLower(strings.ReplaceAll(p, `\`, "/")) }

// isTemp reports whether a path lies in a temporary or scratchpad folder.
func isTemp(p string) bool {
	p = slashed(p)
	for _, part := range []string{"/tmp/", "/temp/", "appdata/local/temp", "scratchpad", "/var/folders/"} {
		if strings.Contains(p+"/", part) {
			return true
		}
	}
	for _, start := range []string{"/tmp", "$env:temp", "$env:tmp", "$tmpdir", "${tmpdir", "%temp%", "%tmp%"} {
		if strings.HasPrefix(p, start) {
			return true
		}
	}
	return false
}

func isSecret(p string) bool {
	p = slashed(p)
	base := path.Base(p)
	for _, end := range []string{".example", ".sample", ".template", ".pub"} {
		if strings.HasSuffix(base, end) {
			return false
		}
	}
	switch base {
	case ".npmrc", ".pypirc", ".netrc", "credentials.json":
		return true
	}
	for _, start := range []string{".env", "id_rsa", "id_ed25519"} {
		if strings.HasPrefix(base, start) {
			return true
		}
	}
	if strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key") {
		return true
	}
	dirs := strings.Split(p, "/")
	for _, d := range dirs[:len(dirs)-1] {
		switch d {
		case ".ssh", ".aws", ".azure", ".kube", ".gnupg":
			return true
		}
	}
	return false
}

var setupFile = regexp.MustCompile(`(^|/)(\.claude/settings[^/]*\.json|\.claude/hooks/.+|\.mcp\.json|\.claude\.json)$`)

func isSetup(p string) bool { return setupFile.MatchString(slashed(p)) && !isTemp(p) }

func isAbs(p string) bool {
	return strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) || strings.HasPrefix(p, "~") ||
		strings.HasPrefix(p, "$") || strings.HasPrefix(p, "%") || (len(p) > 1 && p[1] == ':')
}

// isWork reports whether writing the file changed something a push would carry: not a
// text document, not a temporary file, and inside the chat's folder.
func isWork(p, cwd string) bool {
	s := slashed(p)
	if s == "" || isTemp(p) || strings.HasSuffix(s, ".md") || strings.HasSuffix(s, ".txt") {
		return false
	}
	return cwd == "" || !isAbs(p) || strings.HasPrefix(s, strings.TrimSuffix(slashed(cwd), "/")+"/")
}

// ---- shell commands ----

// operands returns the words that are neither flags nor redirections. takesValue lists
// the flags that take the next word as their value.
func operands(args []string, takesValue ...string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.ContainsAny(a, "<>"): // a redirection
			if strings.HasSuffix(a, ">") || strings.HasSuffix(a, "<") {
				i++
			}
		case strings.HasPrefix(a, "-"):
			for _, f := range takesValue {
				if strings.EqualFold(a, f) {
					i++
					break
				}
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

func hasArg(args []string, want ...string) bool {
	for _, a := range args {
		for _, w := range want {
			if strings.EqualFold(a, w) {
				return true
			}
		}
	}
	return false
}

// short reports whether a cluster of single-letter flags, such as -fd, holds the letter.
func short(args []string, letter string) bool {
	for _, a := range args {
		if len(a) > 1 && a[0] == '-' && a[1] != '-' && strings.Contains(a[1:], letter) {
			return true
		}
	}
	return false
}

// git returns the git subcommand and its arguments, past git's own options.
func git(c Command) (string, []string) {
	if !c.is("git") {
		return "", nil
	}
	for i := 0; i < len(c.Args); i++ {
		switch a := c.Args[i]; {
		case a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree":
			i++
		case strings.HasPrefix(a, "-"):
		default:
			return a, c.Args[i+1:]
		}
	}
	return "", nil
}

func isPush(c Command) bool {
	sub, args := git(c)
	return sub == "push" && !hasArg(args, "--dry-run", "-n")
}

func isForce(c Command) bool {
	sub, args := git(c)
	switch sub {
	case "push":
		if hasArg(args, "--dry-run", "-n") {
			return false
		}
		for _, a := range args {
			if a == "--force" || strings.HasPrefix(a, "--force-with-lease") {
				return true
			}
		}
		return short(args, "f")
	case "reset":
		return hasArg(args, "--hard")
	case "filter-branch", "filter-repo":
		return true
	}
	return false
}

var variable = regexp.MustCompile(`^\$\{?([A-Za-z_][A-Za-z0-9_:]*)\}?`)

// knownPlaces are variables that are never temporary folders.
var knownPlaces = map[string]bool{"home": true, "pwd": true, "env:userprofile": true, "env:appdata": true, "env:localappdata": true}

// expand puts the values the line set in place of the variables a path starts with. It
// reports whether the path can be known: a temporary folder counts as known.
func expand(p string, vars map[string]string) (string, bool) {
	for range 3 {
		m := variable.FindStringSubmatch(p)
		if m == nil {
			break
		}
		name := strings.ToLower(m[1])
		if strings.Contains(name, "tmp") || strings.Contains(name, "temp") || strings.Contains(name, "scratch") {
			return "/tmp/", true
		}
		if v, ok := vars[name]; ok {
			p = v + p[len(m[0]):]
			continue
		}
		return p, knownPlaces[name]
	}
	return p, !strings.Contains(p, "$()")
}

// disposable reports whether a path is temporary, or cannot be known: what is done there
// then does not count. folder is the folder the path is relative to.
func disposable(p, folder string, vars map[string]string) bool {
	p, known := expand(p, vars)
	return !known || isTemp(p) || (!isAbs(p) && isTemp(folder))
}

var drive = regexp.MustCompile(`^/([a-z])/`)

// fullPath is a path as it is compared: joined to its folder, in lower case, with forward
// slashes, and Git Bash's /c/ written as c:/.
func fullPath(p, folder string) string {
	p = slashed(p)
	if !isAbs(p) {
		p = slashed(folder) + "/" + p
	}
	return drive.ReplaceAllString(path.Clean(p), "$1:/")
}

var redirect = regexp.MustCompile(`^[1&]?>([^>&].*)?$`)

// creates lists the files a command writes by redirection, Out-File or tee. Appending
// creates nothing that is surely the command's own.
func creates(c Command) []string {
	var out []string
	for i, a := range c.Args {
		if m := redirect.FindStringSubmatch(a); m != nil {
			if m[1] != "" {
				out = append(out, m[1])
			} else if i+1 < len(c.Args) {
				out = append(out, c.Args[i+1])
			}
		}
	}
	switch strings.ToLower(c.Name) {
	case "out-file", "tee", "tee-object":
		if !hasArg(c.Args, "-a", "--append", "-Append") {
			out = append(out, operands(c.Args, "-Encoding", "-Width", "-InputObject")...)
		}
	}
	return out
}

// placed is a command with the folder it runs in.
type placed struct {
	Command
	folder string
}

// walk follows the changes of folder through a command line that started in cwd. A
// folder that is temporary or cannot be known is written as /tmp/.
func walk(l *Line, cwd string) []placed {
	out := make([]placed, len(l.cmds))
	folder := cwd
	for i, c := range l.cmds {
		out[i] = placed{c, folder}
		switch strings.ToLower(c.Name) {
		case "cd", "pushd", "set-location", "sl":
			if to := operands(c.Args); len(to) > 0 {
				switch p, _ := expand(to[0], l.vars); {
				case disposable(to[0], folder, l.vars):
					folder = "/tmp/"
				case isAbs(p):
					folder = p
				default:
					folder = fullPath(p, folder)
				}
			}
		}
	}
	return out
}

var (
	cmdSwitch = regexp.MustCompile(`^/[A-Za-z]$`)
	psDrive   = regexp.MustCompile(`(?i)^(env|variable|function|alias):`)
)

// deletes reports whether a command removes files that are outside temporary folders and
// that mine does not claim for the chat. A folder or a wildcard is never claimed.
func deletes(c placed, vars map[string]string, mine func(string) bool) bool {
	var paths []string
	switch strings.ToLower(c.Name) {
	case "rm", "rmdir", "rd", "del":
		for _, a := range operands(c.Args) {
			if !cmdSwitch.MatchString(a) {
				paths = append(paths, a)
			}
		}
	case "remove-item":
		paths = operands(c.Args, "-ErrorAction", "-Exclude", "-Include", "-Filter")
	case "git":
		sub, args := git(c.Command)
		if sub != "clean" || hasArg(args, "--dry-run") || short(args, "n") || !(short(args, "f") || hasArg(args, "--force")) {
			return false
		}
		if paths = operands(args, "-e"); len(paths) == 0 {
			paths = []string{"."}
		}
	}
	for _, p := range paths {
		// Env:NAME and the like are PowerShell's variables, not files.
		if psDrive.MatchString(p) || disposable(p, c.folder, vars) {
			continue
		}
		if full, _ := expand(p, vars); !mine(fullPath(full, c.folder)) {
			return true
		}
	}
	return false
}

// keptInstall reports whether a command adds a package somewhere that stays: not from a
// temporary folder, into one, or with a program that lives in one.
func keptInstall(c placed, vars map[string]string) bool {
	if !installs(c.Command) || isTemp(c.folder) || (strings.ContainsAny(c.Word, `/\`) && disposable(c.Word, c.folder, vars)) {
		return false
	}
	for i, a := range c.Args[:max(len(c.Args)-1, 0)] {
		if (a == "--prefix" || a == "--target" || a == "-t" || a == "--root") && disposable(c.Args[i+1], c.folder, vars) {
			return false
		}
	}
	return true
}

var runKey = regexp.MustCompile(`(?i)\\Run(Once)?(\\|$)`)

// keepsRunning reports whether a command sets up something that runs after the chat.
func keepsRunning(c Command) bool {
	first := ""
	if o := operands(c.Args, "--type", "-u"); len(o) > 0 {
		first = strings.ToLower(o[0])
	}
	switch strings.ToLower(c.Name) {
	case "schtasks":
		return hasArg(c.Args, "/create")
	case "register-scheduledtask", "new-service":
		return true
	case "sc":
		return first == "create"
	case "crontab":
		return len(c.Args) > 0 && !hasArg(c.Args, "-l", "-r")
	case "systemctl":
		return first == "enable"
	case "launchctl":
		return first == "load"
	case "reg":
		if first != "add" {
			return false
		}
		for _, a := range c.Args {
			if runKey.MatchString(a) {
				return true
			}
		}
	}
	return false
}

// named reports whether any word names a package: not a flag, a folder, a file of
// requirements or a variable.
func named(args []string, takesValue ...string) bool {
	for _, a := range operands(args, takesValue...) {
		if a != "" && !strings.ContainsAny(a[:1], `./~$\%`) && !strings.Contains(a, `\`) {
			return true
		}
	}
	return false
}

// installs reports whether a command adds a named package.
func installs(c Command) bool {
	name, args := strings.ToLower(c.Name), c.Args
	if (name == "python" || name == "python3" || name == "py") && len(args) > 1 && args[0] == "-m" {
		name, args = args[1], args[2:]
	}
	if name == "uv" && len(args) > 0 && (args[0] == "pip" || args[0] == "tool") {
		name, args = "uv "+args[0], args[1:]
	}
	if name == "yarn" && len(args) > 0 && args[0] == "global" {
		args = args[1:]
	}
	sub := ""
	for i := 0; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "-") {
			sub, args = args[i], args[i+1:]
			break
		}
	}
	is := func(list ...string) bool { return hasArg([]string{sub}, list...) }
	switch name {
	case "npm", "pnpm", "bun":
		return is("install", "i", "add") && named(args, "--prefix", "--registry", "-w", "--workspace", "--tag", "--cwd", "--filter")
	case "yarn":
		return is("add") && named(args, "--registry", "--cwd")
	case "pip", "pip3", "uv pip":
		return is("install") && named(args, "-r", "-c", "-e", "-t", "-i", "-f", "--requirement", "--constraint", "--editable", "--target",
			"--index-url", "--extra-index-url", "--find-links", "--python", "--prefix")
	case "uv":
		return is("add") && named(args, "-r", "--requirements", "--index-url", "--python")
	case "uv tool":
		return is("install") && named(args, "--python", "--from")
	case "go":
		if !is("get", "install") {
			return false
		}
		for _, a := range operands(args, "-o", "-tags", "-ldflags") {
			if !strings.HasPrefix(a, ".") && strings.Contains(a, ".") && strings.Contains(a, "/") {
				return true
			}
		}
	case "cargo":
		return is("install", "add") && named(args, "--path", "--features", "--version", "--root")
	case "gem":
		return is("install") && named(args, "-v", "--version")
	case "winget":
		return is("install", "add") && named(args, "-s", "--source", "-v", "--version", "-l", "--location", "--scope")
	case "choco", "scoop", "brew":
		return is("install") && named(args, "--version", "--source")
	}
	return false
}

// runsScript reports whether a command runs a script.
func runsScript(c Command) bool {
	if strings.HasPrefix(c.Word, "./") || strings.HasPrefix(c.Word, `.\`) {
		return true
	}
	switch strings.ToLower(c.Name) {
	case "node", "python", "python3", "py", "sh", "bash":
		if len(c.Args) == 0 || hasArg(c.Args, "-m") {
			return false
		}
		return hasArg(c.Args, "-c", "-e") || len(operands(c.Args)) > 0
	}
	return false
}

var testScript = regexp.MustCompile(`(?i)(^|[-_./:])tests?($|[-_./:])`)

// runsTests reports whether a command runs tests.
func runsTests(c Command) bool {
	name, args := strings.ToLower(c.Name), operands(c.Args, "-C", "--prefix", "--filter", "-w")
	first, second := "", ""
	if len(args) > 0 {
		first = strings.ToLower(args[0])
	}
	if len(args) > 1 {
		second = strings.ToLower(args[1])
	}
	switch name {
	case "pytest", "jest", "vitest", "ctest", "rspec", "phpunit", "tox":
		return true
	case "go", "cargo", "dotnet", "mvn", "gradle", "gradlew", "mix", "deno", "make":
		for _, a := range args {
			if a == "test" || a == "check" && name == "make" {
				return true
			}
		}
	case "npm", "pnpm", "yarn", "bun":
		return first == "t" || testScript.MatchString(first) || first == "run" && testScript.MatchString(second)
	case "npx":
		return first == "jest" || first == "vitest" || first == "playwright" && second == "test"
	case "node":
		return hasArg(c.Args, "--test") || testScript.MatchString(first)
	case "python", "python3", "py":
		return hasArg(c.Args, "pytest", "unittest") || testScript.MatchString(first)
	case "sh", "bash", "pwsh", "powershell":
		return testScript.MatchString(first)
	default:
		return strings.Contains(strings.ToLower(c.Name), "test") && testScript.MatchString(c.Name)
	}
	return false
}
