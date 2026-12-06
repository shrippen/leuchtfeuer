package main

import (
	"strings"
	"testing"
	"time"
)

func TestICSRecurrence(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	day := func(s string) time.Time {
		d, err := time.ParseInLocation("2006-01-02", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	cases := []struct{ name, start, rule, from, to, want string }{
		{"until date", "2026-03-01", "FREQ=DAILY;UNTIL=20260303", "2026-03-01", "2026-03-10", "2026-03-01 2026-03-02 2026-03-03"},
		{"until utc", "2026-03-01", "FREQ=DAILY;UNTIL=20260303T100000Z", "2026-03-01", "2026-03-10", "2026-03-01 2026-03-02 2026-03-03"},
		{"until early", "2026-03-01", "FREQ=DAILY;UNTIL=20260303T080000Z", "2026-03-01", "2026-03-10", "2026-03-01 2026-03-02"},
		{"count daily", "2026-03-01", "FREQ=DAILY;COUNT=3", "2026-03-01", "2026-03-10", "2026-03-01 2026-03-02 2026-03-03"},
		{"count before window", "2026-03-01", "FREQ=DAILY;COUNT=3", "2026-03-02", "2026-03-10", "2026-03-02 2026-03-03"},
		{"weekly plain", "2026-03-02", "FREQ=WEEKLY", "2026-03-01", "2026-04-01", "2026-03-02 2026-03-09 2026-03-16 2026-03-23 2026-03-30"},
		{"weekly interval", "2026-03-02", "FREQ=WEEKLY;INTERVAL=2", "2026-03-01", "2026-04-01", "2026-03-02 2026-03-16 2026-03-30"},
		{"monthly monthday", "2026-01-01", "FREQ=MONTHLY;BYMONTHDAY=1,-1", "2026-02-01", "2026-03-01", "2026-02-01 2026-02-28"},
		{"monthly day 31", "2026-01-31", "FREQ=MONTHLY", "2026-01-01", "2026-05-01", "2026-01-31 2026-03-31"},
		{"monthly interval", "2026-01-15", "FREQ=MONTHLY;INTERVAL=2", "2026-01-01", "2026-08-01", "2026-01-15 2026-03-15 2026-05-15 2026-07-15"},
		{"monthly nth", "2026-01-13", "FREQ=MONTHLY;BYDAY=2TU", "2026-02-01", "2026-04-01", "2026-02-10 2026-03-10"},
		{"monthly every", "2026-02-02", "FREQ=MONTHLY;BYDAY=MO", "2026-02-01", "2026-03-01", "2026-02-02 2026-02-09 2026-02-16 2026-02-23"},
		{"yearly bymonth", "2026-03-15", "FREQ=YEARLY;BYMONTH=3,9;BYMONTHDAY=15", "2026-01-01", "2028-01-01", "2026-03-15 2026-09-15 2027-03-15 2027-09-15"},
		{"yearly interval", "2026-03-15", "FREQ=YEARLY;INTERVAL=2", "2026-01-01", "2031-01-01", "2026-03-15 2028-03-15 2030-03-15"},
		{"yearly leap day", "2024-02-29", "FREQ=YEARLY", "2024-01-01", "2030-01-01", "2024-02-29 2028-02-29"},
		{"weekly empty byday", "2026-03-02", "FREQ=WEEKLY;BYDAY=MO,", "2026-03-01", "2026-03-16", "2026-03-02 2026-03-09"},
		{"weekly short byday", "2026-03-02", "FREQ=WEEKLY;BYDAY=M,WE", "2026-03-01", "2026-03-12", "2026-03-04 2026-03-11"},
		{"monthly empty byday", "2026-01-13", "FREQ=MONTHLY;BYDAY=2TU,", "2026-02-01", "2026-04-01", "2026-02-10 2026-03-10"},
		{"monthly short byday", "2026-01-13", "FREQ=MONTHLY;BYDAY=T,2TU", "2026-02-01", "2026-04-01", "2026-02-10 2026-03-10"},
		{"monthly huge count", "2026-01-13", "FREQ=MONTHLY;BYDAY=-9223372036854775808TU,2TU", "2026-02-01", "2026-04-01", "2026-02-10 2026-03-10"},
		{"monthly count 54", "2026-01-13", "FREQ=MONTHLY;BYDAY=54TU,2TU", "2026-02-01", "2026-04-01", "2026-02-10 2026-03-10"},
		{"unknown freq", "2026-03-01", "FREQ=HOURLY", "2026-03-01", "2026-03-10", ""},
	}
	for _, c := range cases {
		rule := map[string]string{}
		for _, kv := range strings.Split(c.rule, ";") {
			k, v, _ := strings.Cut(kv, "=")
			rule[k] = v
		}
		e := icsEvent{start: day(c.start).Add(10 * time.Hour), dur: time.Hour, rrule: rule, exdates: map[int64]bool{}}
		var got []string
		for _, o := range e.occurrences(day(c.from), day(c.to)) {
			got = append(got, o.Format("2006-01-02"))
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s: %q, erwartet %q", c.name, g, c.want)
		}
	}
}
