package rewind

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// ErrBadWeek is returned for a week that is not a valid ISO week.
var ErrBadWeek = errors.New("week must be an ISO week such as 2026-W48")

var weekPattern = regexp.MustCompile(`^(\d{4})-W(\d{2})$`)

// weekStart is Monday 00:00 local time of the ISO week y-w, or ErrBadWeek.
func weekStart(week string) (time.Time, error) {
	m := weekPattern.FindStringSubmatch(week)
	if m == nil {
		return time.Time{}, ErrBadWeek
	}
	y, _ := strconv.Atoi(m[1])
	w, _ := strconv.Atoi(m[2])
	jan4 := time.Date(y, time.January, 4, 0, 0, 0, 0, time.Local)
	back := (int(jan4.Weekday()) + 6) % 7 // days since Monday
	mon := jan4.AddDate(0, 0, -back+(w-1)*7)
	if gy, gw := mon.ISOWeek(); gy != y || gw != w {
		return time.Time{}, ErrBadWeek // week 00, 54, or 53 in a year that has 52
	}
	return mon, nil
}

// weekName is the ISO week of t, as "2026-W48".
func weekName(t time.Time) string {
	y, w := t.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

// mondayOf is Monday 00:00 local time of the week that contains t.
func mondayOf(t time.Time) time.Time {
	t = t.In(time.Local)
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}
