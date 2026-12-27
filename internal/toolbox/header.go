package toolbox

import (
	"strings"
	"unicode"
)

type head struct {
	name, desc, model, effort string
	onlyYou                   bool
	tools                     []string
}

// frontMatter returns the lines between the two --- marks at the top of a file, and the
// number of the first of them.
func frontMatter(text string) []string {
	lines := strings.Split(text, "\n")
	if strings.TrimRight(lines[0], " \t\r") != "---" {
		return nil
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t\r") == "---" {
			return lines[1:i]
		}
	}
	return nil
}

// header reads the few fields Garret keeps from a skill's or agent's front matter.
func header(text string) head {
	var h head
	lines := frontMatter(text)
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], " \t\r")
		if line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == '#' {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		// What is indented under the key, or listed under it, belongs to it.
		var under []string
		for i+1 < len(lines) {
			next := strings.TrimRight(lines[i+1], " \t\r")
			if next != "" && next[0] != ' ' && next[0] != '\t' && !strings.HasPrefix(next, "- ") {
				break
			}
			if next = strings.TrimSpace(next); next != "" {
				under = append(under, next)
			}
			i++
		}
		if key == "tools" {
			var list []string
			if value == "" {
				for _, u := range under {
					list = append(list, strings.TrimPrefix(u, "- "))
				}
			} else {
				list = strings.Split(strings.Trim(value, "[]"), ",")
			}
			for _, t := range list {
				if t = scalar(t, 100); t != "" && len(h.tools) < 100 {
					h.tools = append(h.tools, t)
				}
			}
			continue
		}
		// A block or folded value: the lines under it are the value.
		if value == "" || strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">") {
			value = strings.Join(under, " ")
		} else if len(under) > 0 {
			value += " " + strings.Join(under, " ")
		}
		switch key {
		case "name":
			h.name = scalar(value, 200)
		case "description":
			h.desc = scalar(value, 300)
		case "model":
			h.model = scalar(value, 100)
		case "effort":
			h.effort = scalar(value, 100)
		case "disable-model-invocation":
			h.onlyYou = strings.EqualFold(scalar(value, 10), "true")
		}
	}
	return h
}

// scalar unquotes a value, drops characters that cannot be seen and cuts it to n.
func scalar(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		quote := s[0]
		s = s[1 : len(s)-1]
		if quote == '"' {
			s = strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\n`, " ", `\t`, " ").Replace(s)
		} else {
			s = strings.ReplaceAll(s, "''", "'")
		}
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r), r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r >= 0xe0000 && r <= 0xe007f:
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(cut(s, n))
}
