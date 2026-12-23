package server

import (
	"regexp"
	"testing"
)

// The menu's links and the scripts are written by hand in index.html, so check them.
func TestDashboardLinksHaveViewsAndScriptsAreServed(t *testing.T) {
	s, _ := newTest(t)
	page := get(s, "/").Body.String()

	links := regexp.MustCompile(`href="#([^"]*)"`).FindAllStringSubmatch(page, -1)
	if len(links) == 0 {
		t.Fatal("index.html has no menu links")
	}
	for _, m := range links {
		if !regexp.MustCompile(`<section id="view-` + regexp.QuoteMeta(m[1]) + `"`).MatchString(page) {
			t.Errorf("href=#%s has no view-%s section", m[1], m[1])
		}
	}

	scripts := regexp.MustCompile(`<script src="([^"]+)"`).FindAllStringSubmatch(page, -1)
	if len(scripts) == 0 {
		t.Fatal("index.html names no script")
	}
	for _, m := range scripts {
		if rec := get(s, m[1]); rec.Code != 200 || rec.Body.Len() == 0 {
			t.Errorf("%s = %d", m[1], rec.Code)
		}
	}
}
