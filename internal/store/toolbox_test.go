package store_test

import (
	"testing"
	"time"

	"github.com/Jose-Maria-Martins/Garret/internal/store"
	"github.com/Jose-Maria-Martins/Garret/internal/toolbox"
)

func TestAnOlderDatabaseGetsTheToolboxTable(t *testing.T) {
	dir := t.TempDir()
	db := oldDatabase(t, dir)
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	st.Close()
	// As the last Garret left it: every column, no toolbox table.
	for _, q := range []string{`DROP TABLE toolbox`, `UPDATE events SET target='kept'`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if st, err = store.Open(dir); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if got := one(t, db, `SELECT group_concat(DISTINCT target) FROM events`); got != "kept" {
		t.Errorf("events were derived again: %q", got)
	}
	if got := one(t, db, counts); got != "3 2 1" {
		t.Errorf("counts = %s", got)
	}
	if items, err := st.Toolbox(); err != nil || items == nil || len(items) != 0 {
		t.Errorf("toolbox = %v %v", items, err)
	}
}

func TestToolboxRows(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := func(s int) time.Time { return time.Unix(int64(s), 0) }
	key := toolbox.Key{Kind: toolbox.Skill, Scope: toolbox.Project, Project: `C:\Work\Demo`, Path: "a"}
	item := toolbox.Item{Key: key, Name: "a", Newest: 500, Fingerprint: "f1", Stamp: "s1", Signs: []toolbox.Sign{}}
	row := func() toolbox.Entry {
		t.Helper()
		all, err := st.Toolbox()
		if err != nil || len(all) != 1 {
			t.Fatalf("rows = %+v %v", all, err)
		}
		return all[0]
	}
	check := func(what string, err error, changed, checked int64, removed bool) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if r := row(); r.First != 1000 || r.Changed != changed || r.Checked != checked || r.Removed != removed {
			t.Errorf("%s: %+v", what, r)
		}
	}
	check("new", st.SaveToolbox(item, at(1)), 500, 1000, false)
	if r := row(); r.Tools != nil || r.Signs == nil || r.Project != `C:\Work\Demo` {
		t.Errorf("row = %+v", r)
	}
	if stamp, err := st.ToolboxStamp(key); err != nil || stamp != "s1" {
		t.Errorf("stamp = %q %v", stamp, err)
	}
	check("same content", st.SaveToolbox(item, at(2)), 500, 2000, false)
	item.Fingerprint, item.Tools = "f2", []string{}
	check("other content", st.SaveToolbox(item, at(3)), 3000, 3000, false)
	if r := row(); r.Tools == nil {
		t.Error("an empty tools list came back as none")
	}
	if projects, err := st.ToolboxProjects(); err != nil || len(projects) != 1 {
		t.Errorf("projects = %v %v", projects, err)
	}
	// The same folder written another way is the same project.
	group := toolbox.Group{Kind: toolbox.Skill, Scope: toolbox.Project, Project: "c:/work/demo/", Refs: []toolbox.Ref{{Key: key}}}
	check("still there", st.RemoveToolbox(group, at(4)), 3000, 3000, false)
	group.Refs = nil
	check("removed", st.RemoveToolbox(group, at(5)), 3000, 5000, true)
	if stamp, _ := st.ToolboxStamp(key); stamp != "" {
		t.Errorf("a removed item kept its stamp %q", stamp)
	}
	check("back", st.SaveToolbox(item, at(6)), 3000, 6000, false)
	check("touched", st.TouchToolbox(key, at(7)), 3000, 7000, false)
}
