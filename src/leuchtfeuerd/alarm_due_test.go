package main

import (
	"testing"
	"time"
)

// Wann ein Wecker klingelt: Zeitumstellung, Neustart, gestellte Uhr. Die Uhr ist eingespeist.

// tickAt stellt die Uhr auf einen Zeitpunkt mit Zeitverschiebung (RFC 3339) und lässt den Zeitplaner einmal laufen.
func (ta *testApp) tickAt(t *testing.T, s string) {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	ta.now = at
	ta.sch.tick()
}

// restart: Dienst neu gestartet; nur die gespeicherten Einstellungen bleiben (und die Zählung des Tests).
func (ta *testApp) restart(t *testing.T) *testApp {
	t.Helper()
	n := newTestApp(t, ta.now.Format("2006-01-02 15:04:05"))
	n.st = loadStore(ta.st.path)
	n.pl.plays = ta.pl.plays
	return n
}

func (ta *testApp) rings(t *testing.T, want int, when string) {
	t.Helper()
	if ta.pl.plays != want {
		t.Fatalf("%s: %d-mal geklingelt, erwartet %d", when, ta.pl.plays, want)
	}
}

func dueApp(t *testing.T, start, at string) *testApp {
	t.Helper()
	ta := newTestApp(t, start)
	addAlarm(ta, Alarm{ID: "a", Name: "Früh", Time: at, Enabled: true, Source: "tone"})
	return ta
}

// 28.03.2027: Um 02:00 springt die Uhr auf 03:00. Der Wecker um 02:30 klingelt um 03:00, so früh es geht.
func TestAlarmInMissingHour(t *testing.T) {
	ta := dueApp(t, "2027-03-28 01:59:58", "02:30")
	ta.sch.tick()
	if next, _ := ta.sch.NextAlarm(); next.Format(time.RFC3339) != "2027-03-28T03:00:00+02:00" {
		t.Errorf("nächster Wecker %v", next)
	}
	ta.rings(t, 0, "01:59:58")
	ta.tickAt(t, "2027-03-28T03:00:00+02:00")
	ta.rings(t, 1, "03:00")
	ta.sch.StopAlarm()

	ta.tickAt(t, "2027-03-28T03:00:01+02:00")
	ta.tickAt(t, "2027-03-28T03:30:00+02:00")
	ta.rings(t, 1, "03:30")
	if next, _ := ta.sch.NextAlarm(); next.Format(time.RFC3339) != "2027-03-29T02:30:00+02:00" {
		t.Errorf("am Tag danach %v", next)
	}
	ta.tickAt(t, "2027-03-29T02:30:00+02:00")
	ta.rings(t, 2, "am Tag danach")
}

// Wecker am Rand der Lücke behalten ihre Zeit.
func TestAlarmAtGapEdges(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	day := time.Date(2027, 3, 28, 12, 0, 0, 0, loc)
	for hm, want := range map[string]string{
		"01:59": "2027-03-28T01:59:00+01:00",
		"02:00": "2027-03-28T03:00:00+02:00",
		"02:59": "2027-03-28T03:00:00+02:00",
		"03:00": "2027-03-28T03:00:00+02:00",
		"7:05":  "2027-03-28T07:05:00+02:00",
	} {
		if at, ok := clockOn(day, hm); !ok || at.Format(time.RFC3339) != want {
			t.Errorf("%s: %v, erwartet %s", hm, at, want)
		}
	}
}

// Andere Zonen: Lücke um Mitternacht (Santiago), Sprung um 30 Minuten (Lord Howe).
func TestAlarmGapOtherZones(t *testing.T) {
	for _, c := range []struct{ zone, day, hm, want string }{
		{"America/Santiago", "2026-09-06", "00:15", "2026-09-06T01:00:00-03:00"},
		{"Australia/Lord_Howe", "2026-10-04", "02:10", "2026-10-04T02:30:00+11:00"},
		{"Australia/Lord_Howe", "2026-04-05", "01:45", "2026-04-05T01:45:00+11:00"},
	} {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		day, _ := time.ParseInLocation("2006-01-02 15", c.day+" 12", loc)
		if at, _ := clockOn(day, c.hm); at.Format(time.RFC3339) != c.want {
			t.Errorf("%s %s: %v, erwartet %s", c.zone, c.hm, at.Format(time.RFC3339), c.want)
		}
	}
}

// 25.10.2026: 02:30 gibt es zweimal. Der Wecker klingelt beim ersten Mal, auch nach einem Neustart dazwischen nicht wieder.
func TestAlarmInDoubleHour(t *testing.T) {
	for name, between := range map[string]func(*testApp) *testApp{
		"durchgehend": func(ta *testApp) *testApp { return ta },
		"Neustart":    func(ta *testApp) *testApp { return ta.restart(t) },
	} {
		t.Run(name, func(t *testing.T) {
			ta := dueApp(t, "2026-10-25 01:00:00", "02:30")
			ta.sch.tick()
			if next, _ := ta.sch.NextAlarm(); next.Format(time.RFC3339) != "2026-10-25T02:30:00+02:00" {
				t.Errorf("nächster Wecker %v", next)
			}
			ta.tickAt(t, "2026-10-25T02:30:00+02:00")
			ta.rings(t, 1, "erstes 02:30")
			ta.sch.StopAlarm()

			ta = between(ta)
			ta.tickAt(t, "2026-10-25T02:29:59+01:00")
			ta.tickAt(t, "2026-10-25T02:30:00+01:00")
			ta.rings(t, 1, "zweites 02:30")
			if next, _ := ta.sch.NextAlarm(); next.Format(time.RFC3339) != "2026-10-26T02:30:00+01:00" {
				t.Errorf("danach %v", next)
			}
		})
	}
}

// Lief der Dienst zur Weckzeit nicht, klingelt der Wecker nach dem Start.
func TestAlarmAfterRestart(t *testing.T) {
	ta := dueApp(t, "2026-10-01 06:00:00", "07:00")
	ta.sch.tick()
	ta = ta.restart(t)
	ta.tickAt(t, "2026-10-01T07:01:10+02:00")
	ta.rings(t, 1, "Neustart über die Weckzeit")

	// während des Klingelns neu gestartet: klingelt weiter
	ta = ta.restart(t)
	ta.tickAt(t, "2026-10-01T07:03:00+02:00")
	ta.rings(t, 2, "Neustart beim Klingeln")

	// gestoppt: nach einem Neustart bleibt er still
	ta.sch.StopAlarm()
	ta = ta.restart(t)
	ta.tickAt(t, "2026-10-01T07:04:00+02:00")
	ta.rings(t, 2, "Neustart nach dem Stoppen")

	// lange nach der Weckzeit klingelt nichts mehr
	ta = ta.restart(t)
	ta.tickAt(t, "2026-10-02T08:00:00+02:00")
	ta.rings(t, 2, "eine Stunde zu spät")
}

// Ohne gespeicherten Stand (Update von einer älteren Version) nichts nachholen: Der Wecker kann schon geklingelt haben.
func TestAlarmFirstStartNoCatchUp(t *testing.T) {
	ta := dueApp(t, "2026-10-01 07:10:00", "07:00")
	ta.sch.tick()
	ta.rings(t, 0, "erster Start")
}

// Die Uhr wird gestellt (NTP nach dem Start, von Hand).
func TestAlarmClockSet(t *testing.T) {
	t.Run("vor über die Weckzeit", func(t *testing.T) {
		ta := dueApp(t, "2020-01-01 00:00:00", "07:00")
		ta.sch.tick()
		ta.tickAt(t, "2026-10-01T07:05:00+02:00")
		ta.rings(t, 1, "nach dem Stellen")
	})

	t.Run("etwas zurück", func(t *testing.T) {
		ta := dueApp(t, "2026-10-01 06:59:59", "07:00")
		ta.sch.tick()
		ta.tickAt(t, "2026-10-01T07:00:00+02:00")
		ta.sch.StopAlarm()
		ta.tickAt(t, "2026-10-01T06:58:00+02:00")
		ta.tickAt(t, "2026-10-01T07:00:00+02:00")
		ta.rings(t, 1, "zweites 07:00")
	})

	t.Run("ging einen Tag vor", func(t *testing.T) {
		ta := dueApp(t, "2026-10-02 06:59:59", "07:00")
		ta.sch.tick()
		ta.tickAt(t, "2026-10-02T07:00:00+02:00")
		ta.sch.StopAlarm()
		ta.tickAt(t, "2026-10-01T12:00:00+02:00")
		ta.tickAt(t, "2026-10-02T06:59:59+02:00")
		ta.tickAt(t, "2026-10-02T07:00:00+02:00")
		ta.rings(t, 2, "am richtigen Tag")
	})
}

// Ein Wecker, dessen Zeit eben vorbei ist, gilt ab morgen.
func TestAlarmSetForPastTime(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:05:00")
	ta.sch.tick()
	addAlarm(ta, Alarm{ID: "a", Time: "07:00", Enabled: true})
	ta.tickAt(t, "2026-10-01T07:05:01+02:00")
	ta.rings(t, 0, "gleich nach dem Anlegen")
}

// Neustart ohne Uhr: Bis NTP sie stellt, liegt das letzte Klingeln in der Zukunft. Gestoppt bleibt gestoppt.
func TestAlarmStoppedBootWithOldClock(t *testing.T) {
	ta := dueApp(t, "2026-10-01 06:59:59", "07:00")
	ta.sch.tick()
	ta.tickAt(t, "2026-10-01T07:00:00+02:00")
	ta.sch.StopAlarm()

	ta.now = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	ta = ta.restart(t)
	ta.sch.tick()
	ta.tickAt(t, "2026-10-01T07:12:00+02:00")
	ta.rings(t, 1, "nach NTP")
	ta.tickAt(t, "2026-10-02T07:00:00+02:00")
	ta.rings(t, 2, "am Tag danach")
}

// Ging die Uhr beim letzten Klingeln einen Tag vor und startet dann richtig neu, klingelt der richtige Tag.
func TestAlarmClockAheadThenRestart(t *testing.T) {
	ta := dueApp(t, "2026-10-02 06:59:59", "07:00")
	ta.sch.tick()
	ta.tickAt(t, "2026-10-02T07:00:00+02:00")
	ta.sch.StopAlarm()

	ta.now = ta.now.Add(-19 * time.Hour)
	ta = ta.restart(t)
	ta.sch.tick()
	ta.tickAt(t, "2026-10-01T13:00:00+02:00")
	ta.tickAt(t, "2026-10-02T06:59:59+02:00")
	ta.tickAt(t, "2026-10-02T07:00:00+02:00")
	ta.rings(t, 2, "am richtigen Tag")
}

// Die Uhr geht beim Start 60 Minuten vor, der Wecker klingelt verfrüht und wird erst nach dem Stellen gestoppt.
func TestAlarmStoppedAfterClockSetBack(t *testing.T) {
	ta := dueApp(t, "2026-09-30 06:59:59", "07:00")
	ta.sch.tick()
	ta.tickAt(t, "2026-09-30T07:00:00+02:00")
	ta.sch.StopAlarm()

	ta.now = noon(ta.now, 1).Add(-4*time.Hour - 55*time.Minute) // 07:05, richtig wäre 06:05
	ta = ta.restart(t)
	ta.sch.tick()
	ta.rings(t, 2, "verfrüht")
	ta.tickAt(t, "2026-10-01T06:05:05+02:00")
	ta.sch.StopAlarm()

	ta.tickAt(t, "2026-10-01T06:05:06+02:00")
	ta.tickAt(t, "2026-10-01T06:59:59+02:00")
	ta.tickAt(t, "2026-10-01T07:00:00+02:00")
	ta.rings(t, 3, "07:00 richtige Zeit")
}
