package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func nextAt(ta *testApp) string {
	at, _ := ta.sch.NextAlarm()
	return at.Format(time.RFC3339)
}

// Verschoben: klingelt einmal zur neuen Zeit, danach wie gewohnt; mit und ohne Neustart dazwischen.
func TestMovedAlarmRingsOnce(t *testing.T) {
	same := func(_ *testing.T, ta *testApp) *testApp { return ta }
	again := func(t *testing.T, ta *testApp) *testApp { return ta.restart(t) }
	for name, step := range map[string]func(*testing.T, *testApp) *testApp{"durchgehend": same, "Neustarts": again} {
		t.Run(name, func(t *testing.T) {
			ta := dueApp(t, "2026-10-01 20:00:00", "07:00")
			ta.sch.tick()
			if err := ta.sch.MoveNext("a", 60); err != nil {
				t.Fatal(err)
			}
			ta = step(t, ta)
			if got := nextAt(ta); got != "2026-10-02T08:00:00+02:00" {
				t.Fatalf("nächster Wecker %s", got)
			}

			ta.tickAt(t, "2026-10-02T07:00:00+02:00")
			ta.rings(t, 0, "übliche Zeit")
			ta = step(t, ta)
			ta.tickAt(t, "2026-10-02T08:00:00+02:00")
			ta.rings(t, 1, "neue Zeit")
			ta.sch.StopAlarm()

			ta = step(t, ta)
			ta.tickAt(t, "2026-10-02T08:01:00+02:00")
			ta.tickAt(t, "2026-10-02T09:00:00+02:00")
			ta.rings(t, 1, "danach")
			if got := nextAt(ta); got != "2026-10-03T07:00:00+02:00" {
				t.Errorf("danach %s", got)
			}

			ta = step(t, ta)
			ta.tickAt(t, "2026-10-03T07:00:00+02:00")
			ta.rings(t, 2, "am Tag danach")
			if m := ta.st.Snapshot().Alarms[0].Move; m != nil {
				t.Errorf("nicht vergessen: %+v", m)
			}
		})
	}
}

// Früher: Die übliche Zeit am selben Tag bleibt still.
func TestMovedEarlier(t *testing.T) {
	ta := dueApp(t, "2026-10-01 20:00:00", "07:00")
	ta.sch.tick()
	if err := ta.sch.MoveNext("a", -90); err != nil {
		t.Fatal(err)
	}
	ta.tickAt(t, "2026-10-02T05:30:00+02:00")
	ta.sch.StopAlarm()
	ta.tickAt(t, "2026-10-02T06:10:00+02:00")
	ta.tickAt(t, "2026-10-02T07:00:00+02:00")
	ta.rings(t, 1, "am selben Tag")
}

// Über Mitternacht, in beide Richtungen.
func TestMovedOverMidnight(t *testing.T) {
	ta := dueApp(t, "2026-10-01 20:00:00", "23:30")
	ta.sch.tick()
	ta.sch.MoveNext("a", 60)
	ta.tickAt(t, "2026-10-01T23:30:00+02:00")
	ta.rings(t, 0, "übliche Zeit")
	ta.tickAt(t, "2026-10-02T00:10:00+02:00")
	if got := nextAt(ta); got != "2026-10-02T00:30:00+02:00" {
		t.Errorf("nach Mitternacht %s", got)
	}
	ta.tickAt(t, "2026-10-02T00:30:00+02:00")
	ta.rings(t, 1, "neue Zeit")
	ta.sch.StopAlarm()
	ta.tickAt(t, "2026-10-02T23:30:00+02:00")
	ta.rings(t, 2, "am Tag danach")

	ta = dueApp(t, "2026-10-01 20:00:00", "00:30")
	ta.sch.tick()
	ta.sch.MoveNext("a", -60)
	ta.tickAt(t, "2026-10-01T23:30:00+02:00")
	ta.sch.StopAlarm()
	ta.tickAt(t, "2026-10-02T00:30:00+02:00")
	ta.rings(t, 1, "vorgezogen")
}

func TestMoveAgainUndoAndSkip(t *testing.T) {
	ta := dueApp(t, "2026-10-01 20:00:00", "07:00")
	ta.sch.MoveNext("a", 60)
	ta.sch.MoveNext("a", 30)
	if got := nextAt(ta); got != "2026-10-02T08:30:00+02:00" {
		t.Fatalf("zweimal verschoben: %s", got)
	}

	// Aussetzen gilt für den verschobenen Termin
	if day, err := ta.sch.SkipNext("a", true); err != nil || day != "2026-10-02" {
		t.Fatalf("aussetzen: %q %v", day, err)
	}
	if got := nextAt(ta); got != "2026-10-03T07:00:00+02:00" {
		t.Fatalf("ausgesetzt: %s", got)
	}
	ta.sch.SkipNext("a", false)

	ta.sch.MoveNext("a", 0)
	if got := nextAt(ta); got != "2026-10-02T07:00:00+02:00" {
		t.Fatalf("zurückgenommen: %s", got)
	}

	// neue Uhrzeit im Wochenplan: das Verschieben entfällt
	ta.sch.MoveNext("a", 60)
	ta.st.Update(func(s *Settings) { s.Alarms[0].Time = "06:00" })
	if got := nextAt(ta); got != "2026-10-02T06:00:00+02:00" {
		t.Fatalf("Uhrzeit geändert: %s", got)
	}
	ta.sch.tick()
	if ta.st.Snapshot().Alarms[0].Move != nil {
		t.Fatal("überholtes Verschieben bleibt gespeichert")
	}
}

// In der Nacht der Umstellung: eine Stunde später ist eine Stunde später, auch in der doppelten Stunde.
func TestMoveOnClockChange(t *testing.T) {
	for _, c := range []struct{ start, at, want string }{
		{"2026-10-24 20:00:00", "02:30", "2026-10-25T02:30:00+01:00"},
		{"2027-03-27 20:00:00", "01:30", "2027-03-28T03:30:00+02:00"},
		{"2027-03-27 20:00:00", "02:30", "2027-03-28T04:00:00+02:00"},
	} {
		ta := dueApp(t, c.start, c.at)
		ta.sch.tick()
		if err := ta.sch.MoveNext("a", 60); err != nil {
			t.Fatal(err)
		}
		if got := nextAt(ta); got != c.want {
			t.Errorf("%s %s: %s, erwartet %s", c.start, c.at, got, c.want)
		}
		ta.tickAt(t, c.want)
		ta.rings(t, 1, c.want)
	}
}

func TestMoveAPI(t *testing.T) {
	ta := dueApp(t, "2026-10-01 20:00:00", "07:00")
	mux := (&webServer{app: ta.app}).newMux()
	post := func(body string) (int, string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/alarms/move", strings.NewReader(body)))
		return rec.Code, rec.Body.String()
	}
	if code, body := post(`{"id":"a","minutes":60}`); code != 200 || nextAt(ta) != "2026-10-02T08:00:00+02:00" {
		t.Fatalf("%d %s, nächster %s", code, body, nextAt(ta))
	}
	for body, want := range map[string]string{
		`{"id":"x","minutes":60}`:   "kein nächster Termin",
		`{"id":"a","minutes":-721}`: "schon vorbei",
		`{"id":"a","minutes":700}`:  "höchstens 12 Stunden",
	} {
		if code, got := post(body); code != 400 || !strings.Contains(got, want) {
			t.Errorf("%s: %d %s", body, code, got)
		}
	}

	// beim Speichern der Wecker bleibt das Verschieben; Unsinn fällt weg, damit kein Termin ausfällt
	saved := toJSON(t, ta.st.Snapshot().Alarms)
	put(t, ta, "alarms", saved)
	if nextAt(ta) != "2026-10-02T08:00:00+02:00" {
		t.Errorf("nach dem Speichern %s", nextAt(ta))
	}
	put(t, ta, "alarms", strings.Replace(saved, `"to":"2026`, `"to":"2036`, 1))
	if nextAt(ta) != "2026-10-02T07:00:00+02:00" {
		t.Errorf("ungültiges Ziel: %s", nextAt(ta))
	}
}
