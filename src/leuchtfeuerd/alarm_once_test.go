package main

import (
	"reflect"
	"testing"
)

// onceApp: ein Wecker um 7:00, nur am Tag day.
func onceApp(t *testing.T, now, day string) *testApp {
	t.Helper()
	ta := dueApp(t, now, "07:00")
	ta.st.Update(func(s *Settings) { s.Alarms[0].OnDate, s.Alarms[0].Days = day, nil })
	ta.sch.tick()
	return ta
}

func onceEnabled(ta *testApp) bool { return ta.st.Snapshot().Alarms[0].Enabled }

// Einmaliger Wecker: klingelt nur an seinem Tag, ist danach aus und bleibt es, auch nach einem Neustart.
func TestOnceRingsOnce(t *testing.T) {
	ta := onceApp(t, "2026-10-01 20:00:00", "2026-10-03")
	if got := nextAt(ta); got != "2026-10-03T07:00:00+02:00" {
		t.Fatalf("nächster Wecker %s", got)
	}
	ta.tickAt(t, "2026-10-02T07:00:00+02:00")
	ta.rings(t, 0, "am Tag davor")

	ta.tickAt(t, "2026-10-03T07:00:00+02:00")
	ta.rings(t, 1, "am Tag")
	ta.sch.Snooze()
	if !onceEnabled(ta) {
		t.Error("schon beim Schlummern aus")
	}
	ta.sch.StopAlarm()
	if onceEnabled(ta) || nextAt(ta) != "0001-01-01T00:00:00Z" {
		t.Errorf("nach dem Stoppen noch an, nächster %s", nextAt(ta))
	}

	ta = ta.restart(t)
	ta.tickAt(t, "2026-10-04T07:00:00+02:00")
	ta.rings(t, 1, "am Tag danach")
}

// Verpasst (Gerät war aus): Der Wecker wird abgeschaltet, sobald er nicht mehr nachklingelt.
func TestOnceMissed(t *testing.T) {
	ta := onceApp(t, "2026-10-01 20:00:00", "2026-10-02")
	ta.at("2026-10-02 08:00:00")
	ta.sch.tick()
	ta.rings(t, 0, "eine Stunde zu spät")
	if onceEnabled(ta) {
		t.Error("noch an")
	}
}

// Über zwei Wochen voraus und an einem Feiertag: Das Datum ist ausdrücklich gewählt, es gilt.
func TestOnceFarAndHoliday(t *testing.T) {
	ta := onceApp(t, "2026-10-01 20:00:00", "2026-12-25")
	ta.st.Update(func(s *Settings) { s.Holidays, s.Alarms[0].SkipHolidays = "DE", true })
	if got := nextAt(ta); got != "2026-12-25T07:00:00+01:00" {
		t.Errorf("nächster Wecker %s", got)
	}
}

// Verschoben über den Tag hinaus klingelt er dann, erst danach ist er aus.
func TestOnceMoved(t *testing.T) {
	ta := onceApp(t, "2026-10-01 20:00:00", "2026-10-02")
	if err := ta.sch.MoveNext("a", 60); err != nil {
		t.Fatal(err)
	}
	ta.tickAt(t, "2026-10-02T07:40:00+02:00")
	if !onceEnabled(ta) {
		t.Fatal("vor der neuen Zeit aus")
	}
	ta.tickAt(t, "2026-10-02T08:00:00+02:00")
	ta.rings(t, 1, "neue Zeit")
	ta.sch.StopAlarm()
	if onceEnabled(ta) {
		t.Error("danach noch an")
	}
}

// Prüfung beim Speichern: Der Wochentag kommt mit, weil Fassungen ohne OnDate sonst täglich klingelten.
func TestOnceCheck(t *testing.T) {
	list := []Alarm{{Time: "07:00", OnDate: "2026-10-03"}, {Time: "07:00", OnDate: "morgen", Days: []int{1}}}
	if err := checkAlarms(&list); err == nil {
		t.Error("ungültiges Datum angenommen")
	}
	list = list[:1]
	if err := checkAlarms(&list); err != nil || !reflect.DeepEqual(list[0].Days, []int{6}) {
		t.Errorf("%v %v", err, list[0].Days)
	}
}

// Eine offene Weboberfläche erfährt, dass der Wecker nach dem Klingeln aus ist.
func TestOnceTellsWeb(t *testing.T) {
	ta := onceApp(t, "2026-10-01 20:00:00", "2026-10-02")
	ta.tickAt(t, "2026-10-02T07:00:00+02:00")
	told := 0
	ta.Listen(func(kind string, _ map[string]any) {
		if kind == "settings" {
			told++
		}
	})
	ta.sch.StopAlarm()
	if told != 1 {
		t.Errorf("%d Meldungen, erwartet 1", told)
	}
}

// Nach dem Start geht die Uhr weit vor, bis NTP sie stellt: Der Wecker bleibt an.
func TestOnceWrongClock(t *testing.T) {
	ta := dueApp(t, "2027-01-01 12:00:00", "07:00")
	ta.st.Update(func(s *Settings) { s.Alarms[0].OnDate, s.Alarms[0].Days = "2026-10-03", nil })
	ta.sch.tick()
	ta.at("2026-10-01 20:00:00")
	ta.sch.tick()
	if !onceEnabled(ta) {
		t.Error("abgeschaltet, obwohl der Tag noch kommt")
	}
}

// Einschalten nach dem Klingeln: Er klingelt am nächsten Tag um diese Zeit; ein kommendes Datum bleibt.
func TestEnableAlarm(t *testing.T) {
	for _, c := range []struct{ now, day, want string }{
		{"2026-10-02 08:00:00", "2026-10-02", "2026-10-03"},
		{"2026-10-02 06:00:00", "2026-09-20", "2026-10-02"},
		{"2026-10-02 06:00:00", "2026-10-09", "2026-10-09"},
	} {
		ta := dueApp(t, c.now, "07:00")
		ta.st.Update(func(s *Settings) { s.Alarms[0].OnDate, s.Alarms[0].Enabled = c.day, false })
		if err := ta.sch.EnableAlarm("a", true); err != nil {
			t.Fatal(err)
		}
		a := ta.st.Snapshot().Alarms[0]
		if !a.Enabled || a.OnDate != c.want || nextAt(ta) != c.want+"T07:00:00+02:00" {
			t.Errorf("%s, Datum %s: %s, nächster %s", c.now, c.day, a.OnDate, nextAt(ta))
		}
	}

	ta := dueApp(t, "2026-10-02 08:00:00", "07:00")
	if err := ta.sch.EnableAlarm("a", false); err != nil || onceEnabled(ta) {
		t.Errorf("ausschalten: %v", err)
	}
	if err := ta.sch.EnableAlarm("fehlt", true); err == nil {
		t.Error("unbekannter Wecker angenommen")
	}
}

// Der Status nennt die Zeit jedes aktiven Weckers, nicht nur des frühesten.
func TestAlarmTimes(t *testing.T) {
	ta := onceApp(t, "2026-10-01 20:00:00", "2026-10-03")
	ta.st.Update(func(s *Settings) {
		s.Alarms = append(s.Alarms, Alarm{ID: "b", Enabled: true, Time: "06:00"}, Alarm{ID: "c", Time: "05:00"})
	})
	want := ringTimes{s0(ta): "2026-10-03T07:00:00+02:00", "b": "2026-10-02T06:00:00+02:00"}
	if got := ta.sch.AlarmTimes(); !reflect.DeepEqual(got, want) {
		t.Errorf("%v statt %v", got, want)
	}
}

func s0(ta *testApp) string { return ta.st.Snapshot().Alarms[0].ID }
