package look

import (
	"regexp"
	"strings"
)

// Command is one simple command of a shell line, in command position.
type Command struct {
	Name string   // the program as written, without folder or .exe
	Word string   // the word that named it, with its folder
	Args []string // the words after it, without their quotes
}

// is reports whether the command runs the program, whatever its case.
func (c Command) is(name string) bool { return strings.EqualFold(c.Name, name) }

// line is one simple command before its program is found.
type line struct {
	words  []string
	quoted bool // the first word was written in quotes
	called bool // PowerShell's call operator stood before it
}

// lexer splits a Bash or PowerShell command line. Quoted text stays one word, the bodies
// of here-documents and here-strings are dropped, and what is inside $( ) is read as
// commands of its own unless it sits inside quotes.
type lexer struct {
	src   []rune
	i     int
	ps    bool
	lines []line
	heres []string // here-document delimiters still waiting for their body
}

func (l *lexer) peek(k int) rune {
	if l.i+k < len(l.src) {
		return l.src[l.i+k]
	}
	return 0
}

func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == 0 }

// run reads commands until the closing rune (0: the end of the text).
func (l *lexer) run(closing rune) {
	var cur line
	var word strings.Builder
	inWord := false
	depth := 0
	endWord := func() {
		if inWord {
			cur.words = append(cur.words, word.String())
			word.Reset()
			inWord = false
		}
	}
	end := func() {
		endWord()
		if len(cur.words) > 0 {
			l.lines = append(l.lines, cur)
		}
		cur = line{}
	}
	add := func(s string) {
		inWord = true
		word.WriteString(s)
	}
	escape := '\\'
	if l.ps {
		escape = '`'
	}
	for l.i < len(l.src) {
		c := l.src[l.i]
		l.i++
		switch {
		case c == closing && depth == 0:
			end()
			return
		case c == escape:
			switch n := l.peek(0); n {
			case '\n', '\r': // a line continuation
				endWord()
				l.i++
				if n == '\r' && l.peek(0) == '\n' {
					l.i++
				}
			case 0:
			default:
				add(string(n))
				l.i++
			}
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
		case c == '\n':
			end()
			l.skipHeres()
		case c == '#' && !inWord:
			for l.i < len(l.src) && l.src[l.i] != '\n' {
				l.i++
			}
		case c == '\'' || c == '"':
			if len(cur.words) == 0 && !inWord {
				cur.quoted = true
			}
			add(l.quotedText(c))
		case l.ps && c == '@' && (l.peek(0) == '\'' || l.peek(0) == '"') && (l.peek(1) == '\n' || l.peek(1) == '\r'):
			l.hereString(l.peek(0))
			add("@")
		case !l.ps && c == '<' && l.peek(0) == '<' && l.peek(1) != '<':
			endWord()
			l.i++
			l.hereDelimiter()
		case c == '$' && l.peek(0) == '(':
			l.i++
			l.run(')')
			add("$()")
		case c == '$' && l.peek(0) == '{':
			for add("$"); l.i < len(l.src); {
				r := l.src[l.i]
				l.i++
				add(string(r))
				if r == '}' {
					break
				}
			}
		case !l.ps && c == '`':
			l.run('`')
			add("$()")
		case c == ';' || c == '|':
			end()
		case c == '&':
			switch {
			case l.peek(0) == '&':
				l.i++
				end()
			case l.peek(0) == '>' || strings.HasSuffix(word.String(), ">"):
				add("&")
			case l.ps && !inWord && len(cur.words) == 0:
				cur.called = true
			default:
				end()
			}
		case c == '(':
			depth++
			end()
		case c == ')':
			depth--
			end()
		case (c == '{' || c == '}') && !inWord && isSpace(l.peek(0)):
			end()
		default:
			add(string(c))
		}
	}
	end()
}

// quotedText reads to the closing quote. Commands inside $( ) within double quotes are
// read so that their quotes and here-documents do not end the text early, then dropped.
func (l *lexer) quotedText(q rune) string {
	var b strings.Builder
	for l.i < len(l.src) {
		c := l.src[l.i]
		l.i++
		switch {
		case c == q:
			if l.ps && l.peek(0) == q { // a doubled quote stands for one
				b.WriteRune(q)
				l.i++
				continue
			}
			return b.String()
		case q == '"' && ((!l.ps && c == '\\') || (l.ps && c == '`')) && l.i < len(l.src):
			if n := l.src[l.i]; l.ps || n == '"' || n == '\\' || n == '$' || n == '`' {
				b.WriteRune(n)
				l.i++
				continue
			}
			b.WriteRune(c)
		case q == '"' && c == '$' && l.peek(0) == '(':
			l.i++
			n := len(l.lines)
			l.run(')')
			l.lines = l.lines[:n]
			b.WriteString("$()") // the text cannot be known
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// hereDelimiter reads the word after <<.
func (l *lexer) hereDelimiter() {
	if l.peek(0) == '-' {
		l.i++
	}
	for l.peek(0) == ' ' || l.peek(0) == '\t' {
		l.i++
	}
	var b strings.Builder
	for l.i < len(l.src) && !isSpace(l.src[l.i]) && !strings.ContainsRune(";|&<>()", l.src[l.i]) {
		if r := l.src[l.i]; r != '\'' && r != '"' && r != '\\' {
			b.WriteRune(r)
		}
		l.i++
	}
	if b.Len() > 0 {
		l.heres = append(l.heres, b.String())
	}
}

func (l *lexer) readLine() string {
	start := l.i
	for l.i < len(l.src) && l.src[l.i] != '\n' {
		l.i++
	}
	s := string(l.src[start:l.i])
	if l.i < len(l.src) {
		l.i++
	}
	return strings.TrimSpace(s)
}

func (l *lexer) skipHeres() {
	for _, d := range l.heres {
		for l.i < len(l.src) && l.readLine() != d {
		}
	}
	l.heres = nil
}

// hereString drops a PowerShell @' ... '@ or @" ... "@ block.
func (l *lexer) hereString(q rune) {
	l.readLine()
	for l.i < len(l.src) {
		if l.peek(0) == q && l.peek(1) == '@' {
			l.i += 2
			return
		}
		l.readLine()
	}
}

var (
	assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\+?=`)
	program    = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_.+-]*$`)
	number     = regexp.MustCompile(`^[0-9]+[smhd]?$`)
)

// wrappers come before a command without being it.
var wrappers = map[string]bool{
	"sudo": true, "env": true, "time": true, "nohup": true, "exec": true, "command": true, "nice": true,
	"xargs": true, "timeout": true, "then": true, "do": true, "else": true, "elif": true, "if": true,
	"while": true, "until": true, "!": true,
}

// keywords open or close a block: what follows them in the same command is no program.
var keywords = map[string]bool{
	"for": true, "foreach": true, "case": true, "switch": true, "select": true, "function": true,
	"fi": true, "done": true, "esac": true, "return": true, "try": true, "catch": true, "finally": true,
}

func baseName(p string) string {
	p = strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/")
	return p[strings.LastIndex(p, "/")+1:]
}

func isAssignment(s string) bool { return strings.Contains(s, "=") && assignment.MatchString(s) }

func commandOf(ln line) (Command, bool) {
	w := ln.words
	wrapped := false
	for len(w) > 0 {
		x := w[0]
		switch {
		case isAssignment(x), strings.HasPrefix(x, "$") && strings.Contains(x, "="):
			w = w[1:]
		case strings.HasPrefix(x, "$") && len(w) > 1 && (w[1] == "=" || w[1] == "+="):
			w = w[2:]
		case wrappers[x]:
			wrapped, w = true, w[1:]
		case wrapped && (strings.HasPrefix(x, "-") || number.MatchString(x)):
			w = w[1:]
		default:
			// In PowerShell a quoted string is a value, not a program, unless it is called.
			path := strings.ContainsAny(x, `/\`)
			if ln.quoted && len(w) == len(ln.words) && !ln.called && !path {
				return Command{}, false
			}
			name := baseName(x)
			if strings.HasSuffix(strings.ToLower(name), ".exe") {
				name = name[:len(name)-4]
			}
			if keywords[strings.ToLower(name)] || !program.MatchString(name) || name == "." {
				return Command{}, false
			}
			return Command{Name: name, Word: x, Args: w[1:]}, true
		}
	}
	return Command{}, false
}

// Line is a lexed command line: its commands in order, and the variables it sets.
type Line struct {
	cmds []Command
	vars map[string]string
}

// Parse reads a Bash or PowerShell command line.
func Parse(cmd string, powershell bool) *Line {
	l := &lexer{src: []rune(cmd), ps: powershell}
	l.run(0)
	out := &Line{vars: map[string]string{}}
	for _, ln := range l.lines {
		w := ln.words
		if len(w) >= 3 && strings.HasPrefix(w[0], "$") && w[1] == "=" {
			out.vars[strings.ToLower(w[0][1:])] = w[2]
		}
		for _, x := range w {
			if !isAssignment(x) {
				break
			}
			name, val, _ := strings.Cut(x, "=")
			out.vars[strings.ToLower(name)] = val
		}
		if c, ok := commandOf(ln); ok {
			out.cmds = append(out.cmds, c)
		}
	}
	return out
}

// moves are commands that only prepare the one that matters.
var moves = map[string]bool{"cd": true, "pushd": true, "popd": true, "set-location": true, "sl": true, "export": true, "set": true}

// Program is the program a command line runs, without folder or .exe, skipping the
// commands that only change folder or set variables.
func (l *Line) Program() string {
	for _, c := range l.cmds {
		if !moves[strings.ToLower(c.Name)] {
			return c.Name
		}
	}
	if len(l.cmds) > 0 {
		return l.cmds[0].Name
	}
	return ""
}
