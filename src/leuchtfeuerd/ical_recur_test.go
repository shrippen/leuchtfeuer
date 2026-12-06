package main

import (
	"strconv"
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

// stepSkip: die frühere schrittweise Fassung von skipTo, Referenz für den Sprung.
func stepSkip(c *recur, p, from time.Time) time.Time {
	for i := 0; i < 200000; i++ {
		next := c.step(p)
		if !next.Before(from.AddDate(0, 0, -40)) {
			break
		}
		p = next
	}
	return p
}

func TestSkipToMatchesSteps(t *testing.T) {
	zones := []string{"UTC", "Europe/Berlin", "America/New_York", "Pacific/Auckland", "Asia/Kolkata"}
	starts := []string{"2000-01-01", "2003-03-30", "2010-10-31", "2019-02-28", "2024-12-31", "2026-03-29"}
	clocks := []struct{ h, m int }{{0, 0}, {1, 30}, {2, 30}, {3, 30}, {10, 0}, {23, 59}}
	froms := []string{"2026-01-01", "2026-03-29", "2026-03-30", "2026-10-25", "2026-11-01", "2027-06-15"}

	for _, zn := range zones {
		loc, err := time.LoadLocation(zn)
		if err != nil {
			t.Fatal(err)
		}
		for _, freq := range []string{"DAILY", "WEEKLY"} {
			for _, interval := range []int{1, 2, 3, 7, 13} {
				rule := map[string]string{"FREQ": freq, "INTERVAL": strconv.Itoa(interval)}
				for _, s := range starts {
					for _, cl := range clocks {
						d, _ := time.ParseInLocation("2006-01-02", s, loc)
						start := time.Date(d.Year(), d.Month(), d.Day(), cl.h, cl.m, 0, 0, loc)
						checkSkip(t, newRecur(icsEvent{start: start, rrule: rule}), froms, loc)
					}
				}
			}
		}
	}
}

// checkSkip: skipTo springt zum selben Punkt wie die Schrittfolge, für jedes from.
func checkSkip(t *testing.T, c *recur, froms []string, loc *time.Location) {
	for _, f := range froms {
		from, _ := time.ParseInLocation("2006-01-02", f, loc)
		want := stepSkip(c, c.first(), from)
		if got := c.skipTo(c.first(), from); !got.Equal(want) {
			t.Fatalf("%s %s/%d start %v from %s: %v, erwartet %v", loc, c.freq, c.interval, c.start, f, got, want)
		}
	}
}

// Viele alte Serien dürfen eventsOn nicht lahmlegen (fremder Kalender).
func TestEventsOnManyOldSeries(t *testing.T) {
	const series = 2000
	loc := time.UTC
	start := time.Date(1900, 1, 1, 10, 0, 0, 0, loc)
	evs := make([]icsEvent, series)
	for i := range evs {
		evs[i] = icsEvent{uid: strconv.Itoa(i), summary: "x", start: start, dur: time.Hour,
			rrule: map[string]string{"FREQ": "DAILY"}, exdates: map[int64]bool{}}
	}

	t0 := time.Now()
	got := eventsOn(evs, time.Date(2026, 3, 1, 0, 0, 0, 0, loc), loc)
	if len(got) != series {
		t.Fatalf("%d Termine, erwartet %d", len(got), series)
	}
	if d := time.Since(t0); d > 2*time.Second {
		t.Errorf("eventsOn brauchte %v", d)
	}
}

// Doppelte BYMONTH/BYDAY-Werte vervielfachen die Kandidaten nicht (fremder Kalender).
func TestYearlyDuplicateLists(t *testing.T) {
	loc := time.UTC
	rule := map[string]string{
		"FREQ":    "YEARLY",
		"BYMONTH": strings.Repeat("1,", 20000) + "1",
		"BYDAY":   strings.Repeat("MO,", 200) + "MO",
	}
	ev := icsEvent{uid: "a", summary: "x", start: time.Date(2026, 1, 5, 9, 0, 0, 0, loc), dur: time.Hour,
		rrule: rule, exdates: map[int64]bool{}}

	t0 := time.Now()
	got := eventsOn([]icsEvent{ev}, time.Date(2026, 1, 12, 0, 0, 0, 0, loc), loc)
	if len(got) != 1 {
		t.Errorf("%d Termine, erwartet 1", len(got))
	}
	if d := time.Since(t0); d > time.Second {
		t.Errorf("eventsOn brauchte %v", d)
	}
}

// Dasselbe Datum über zwei Regeln (1 und -31) zählt einmal.
func TestDuplicateDatesOnce(t *testing.T) {
	loc := time.UTC
	ev := icsEvent{uid: "a", summary: "x", start: time.Date(2026, 1, 1, 9, 0, 0, 0, loc), dur: time.Hour,
		rrule:   map[string]string{"FREQ": "MONTHLY", "BYMONTHDAY": "1,-31,1", "COUNT": "2"},
		exdates: map[int64]bool{}}

	got := ev.occurrences(time.Date(2026, 1, 1, 0, 0, 0, 0, loc), time.Date(2027, 1, 1, 0, 0, 0, 0, loc))
	if len(got) != 2 || got[1].Month() != time.February {
		t.Errorf("%v, erwartet 1. Januar und 1. Februar", got)
	}
}

func TestSkipToMatchesStepsMonthly(t *testing.T) {
	zones := []string{"UTC", "Europe/Berlin", "Pacific/Auckland"}
	starts := []string{"0001-01-01", "1900-02-28", "2000-01-31", "2019-12-31", "2026-03-15"}
	froms := []string{"2026-01-01", "2026-03-29", "2026-12-31", "2027-06-15", "2040-02-29"}

	for _, zn := range zones {
		loc, err := time.LoadLocation(zn)
		if err != nil {
			t.Fatal(err)
		}
		for _, freq := range []string{"MONTHLY", "YEARLY"} {
			for _, interval := range []int{1, 2, 5, 12, 13, 100} {
				rule := map[string]string{"FREQ": freq, "INTERVAL": strconv.Itoa(interval)}
				for _, s := range starts {
					d, _ := time.ParseInLocation("2006-01-02", s, loc)
					start := time.Date(d.Year(), d.Month(), d.Day(), 10, 0, 0, 0, loc)
					checkSkip(t, newRecur(icsEvent{start: start, rrule: rule}), froms, loc)
				}
			}
		}
	}
}

// Viele alte MONTHLY/YEARLY-Serien dürfen eventsOn nicht lahmlegen (fremder Kalender).
func TestEventsOnManyOldMonthly(t *testing.T) {
	const series = 2000
	loc := time.UTC
	start := time.Date(1, 1, 1, 10, 0, 0, 0, loc)
	evs := make([]icsEvent, series)
	for i := range evs {
		freq := "MONTHLY"
		if i%2 == 1 {
			freq = "YEARLY"
		}
		evs[i] = icsEvent{uid: strconv.Itoa(i), summary: "x", start: start, dur: time.Hour,
			rrule: map[string]string{"FREQ": freq}, exdates: map[int64]bool{}}
	}

	t0 := time.Now()
	got := eventsOn(evs, time.Date(2027, 1, 1, 0, 0, 0, 0, loc), loc)
	if len(got) != series {
		t.Fatalf("%d Termine, erwartet %d", len(got), series)
	}
	if d := time.Since(t0); d > 200*time.Millisecond {
		t.Errorf("eventsOn brauchte %v", d)
	}
}

// Tägliche Termine bleiben nach der Sommerzeitlücke (02:30 existiert am 29.3.2026 nicht) bei 02:30.
func TestDailyKeepsClockAfterDST(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	days := []time.Time{
		time.Date(2026, 3, 30, 0, 0, 0, 0, loc), time.Date(2026, 4, 20, 0, 0, 0, 0, loc),
		time.Date(2026, 5, 15, 0, 0, 0, 0, loc), time.Date(2026, 10, 24, 0, 0, 0, 0, loc),
		time.Date(2026, 10, 26, 0, 0, 0, 0, loc), time.Date(2028, 6, 1, 0, 0, 0, 0, loc),
		time.Date(2060, 6, 1, 0, 0, 0, 0, loc),
	}
	for _, freq := range []string{"DAILY", "WEEKLY"} {
		ev := icsEvent{uid: "a", summary: "x", start: time.Date(2026, 3, 1, 2, 30, 0, 0, loc), dur: time.Hour,
			rrule: map[string]string{"FREQ": freq}, exdates: map[int64]bool{}}
		for _, day := range days {
			for freq == "WEEKLY" && day.Weekday() != time.Sunday { // Start war ein Sonntag
				day = day.AddDate(0, 0, 1)
			}
			got := eventsOn([]icsEvent{ev}, day, loc)
			if len(got) != 1 {
				t.Errorf("%s %s: %d Termine, erwartet 1", freq, day.Format("2006-01-02"), len(got))
				continue
			}
			if h, m, _ := got[0].Start.Clock(); h != 2 || m != 30 {
				t.Errorf("%s %s: %s, erwartet 02:30", freq, day.Format("2006-01-02"), got[0].Start.Format("15:04"))
			}
		}
	}
}

// Gleiche BYDAY-Regeln in anderer Schreibweise ("MO", "0MO", "+0MO") zählen einmal; unbekannte Tage entfallen.
func TestByDaySpellings(t *testing.T) {
	cases := map[string]int{"MO,0MO,+0MO,00MO": 1, "1MO,01MO,+1MO": 1, "1MO,-1MO,MO": 3, "1XX,MO": 1}
	for in, want := range cases {
		c := newRecur(icsEvent{rrule: map[string]string{"FREQ": "MONTHLY", "BYDAY": in}})
		if len(c.byDay) != want {
			t.Errorf("BYDAY=%s: %v, erwartet %d Einträge", in, c.byDay, want)
		}
	}
}
