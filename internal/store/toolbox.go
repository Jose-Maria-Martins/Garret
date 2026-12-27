package store

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/toolbox"
)

// Dir is the data folder the database is in.
func (s *Store) Dir() string { return filepath.Dir(s.path) }

// place is how a project folder is told apart: the same folder can be written two ways.
func place(project string) string {
	if project == "" {
		return ""
	}
	return strings.ToLower(filepath.ToSlash(filepath.Clean(project)))
}

const toolboxKey = ` kind=? AND scope=? AND place=? AND path=?`

func keyArgs(k toolbox.Key) []any { return []any{k.Kind, k.Scope, place(k.Project), k.Path} }

// ToolboxStamp returns the stamp of the last look at an item, or "".
func (s *Store) ToolboxStamp(k toolbox.Key) (string, error) {
	var stamp string
	err := s.db.QueryRow(`SELECT stamp FROM toolbox WHERE`+toolboxKey, keyArgs(k)...).Scan(&stamp)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return stamp, err
}

// TouchToolbox records that an item was looked at and had not changed.
func (s *Store) TouchToolbox(k toolbox.Key, at time.Time) error {
	_, err := s.db.Exec(`UPDATE toolbox SET checked=?, removed=0, project=? WHERE`+toolboxKey,
		append([]any{at.UnixMilli(), k.Project}, keyArgs(k)...)...)
	return err
}

// SaveToolbox stores what a look found. The first sighting's date of change is its
// newest file's; after that it is when a look finds another fingerprint.
func (s *Store) SaveToolbox(it toolbox.Item, at time.Time) error {
	var tools any
	if it.Tools != nil {
		b, err := json.Marshal(it.Tools)
		if err != nil {
			return err
		}
		tools = string(b)
	}
	signs, err := json.Marshal(it.Signs)
	if err != nil {
		return err
	}
	now := at.UnixMilli()
	_, err = s.db.Exec(`INSERT INTO toolbox(kind, scope, place, path, project, name, descr, only_you, model, effort, tools, files, scripts, newest, fingerprint, stamp, partly, removed, signs, first, changed, checked)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,?,?,?,?)
ON CONFLICT(kind, scope, place, path) DO UPDATE SET project=excluded.project, name=excluded.name, descr=excluded.descr, only_you=excluded.only_you,
model=excluded.model, effort=excluded.effort, tools=excluded.tools, files=excluded.files, scripts=excluded.scripts, newest=excluded.newest,
changed=CASE WHEN toolbox.fingerprint=excluded.fingerprint THEN toolbox.changed ELSE excluded.checked END,
fingerprint=excluded.fingerprint, stamp=excluded.stamp, partly=excluded.partly, removed=0, signs=excluded.signs, checked=excluded.checked`,
		it.Kind, it.Scope, place(it.Project), it.Path, it.Project, it.Name, it.Desc, it.OnlyYou, it.Model, it.Effort, tools,
		it.Files, it.Scripts, it.Newest, it.Fingerprint, it.Stamp, it.Partly, string(signs), now, it.Newest, now)
	return err
}

// RemoveToolbox marks removed the items recorded for a listed folder that it no longer
// holds. They stay.
func (s *Store) RemoveToolbox(g toolbox.Group, at time.Time) error {
	here := map[string]bool{}
	for _, r := range g.Refs {
		here[r.Path] = true
	}
	rows, err := s.db.Query(`SELECT path FROM toolbox WHERE kind=? AND scope=? AND place=? AND removed=0`, g.Kind, g.Scope, place(g.Project))
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return err
		}
		if !here[p] {
			gone = append(gone, p)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range gone {
		if _, err := s.db.Exec(`UPDATE toolbox SET removed=1, stamp='', checked=? WHERE`+toolboxKey,
			append([]any{at.UnixMilli()}, keyArgs(toolbox.Key{Kind: g.Kind, Scope: g.Scope, Project: g.Project, Path: p})...)...); err != nil {
			return err
		}
	}
	return nil
}

// ToolboxProjects returns the project folders that have recorded items still there.
func (s *Store) ToolboxProjects() ([]string, error) {
	rows, err := s.db.Query(`SELECT MAX(project) FROM toolbox WHERE place<>'' AND removed=0 GROUP BY place ORDER BY place`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Toolbox returns every recorded item.
func (s *Store) Toolbox() ([]toolbox.Entry, error) {
	rows, err := s.db.Query(`SELECT kind, name, scope, project, descr, only_you, model, effort, tools, files, scripts, first, changed, checked, partly, removed, fingerprint, signs
FROM toolbox ORDER BY kind, scope, place, name, path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []toolbox.Entry{}
	for rows.Next() {
		var e toolbox.Entry
		var tools sql.NullString
		var signs string
		if err := rows.Scan(&e.K, &e.Name, &e.Scope, &e.Project, &e.Desc, &e.OnlyYou, &e.Model, &e.Effort, &tools, &e.Files, &e.Scripts,
			&e.First, &e.Changed, &e.Checked, &e.Partly, &e.Removed, &e.Fingerprint, &signs); err != nil {
			return nil, err
		}
		if tools.Valid {
			if err := json.Unmarshal([]byte(tools.String), &e.Tools); err != nil {
				return nil, err
			}
		}
		if err := json.Unmarshal([]byte(signs), &e.Signs); err != nil {
			return nil, err
		}
		if e.Signs == nil {
			e.Signs = []toolbox.Sign{}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
