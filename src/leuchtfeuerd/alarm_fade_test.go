package main

import (
	"testing"
	"time"
)

// fading: klingelnder Wecker mit einer Sekunde Ausblenden, Lautstärke vorher 30.
func fading(t *testing.T, a Alarm) *testApp {
	t.Helper()
	ta := newTestApp(t, "2026-10-05 06:59:50")
	a.ID, a.Name, a.Time, a.Enabled, a.FadeOut = "a", "Ton", "07:00", true, 1
	ta.st.Update(func(s *Settings) { s.Alarms = []Alarm{a} })
	ta.at("2026-10-05 07:00:00")
	ta.sch.tick()
	return ta
}

// playing: was der Player spielt; das Ausblenden läuft nebenher.
func playing(ta *testApp) string {
	kind, _, _, _ := ta.pl.Info()
	return kind
}

func wantVolume(t *testing.T, ta *testApp, want int) {
	t.Helper()
	time.Sleep(1500 * time.Millisecond)
	if v, _, _ := ta.vol.Get(); v != want {
		t.Fatalf("Lautstärke %d statt %d", v, want)
	}
}

// Nach dem Ausblenden gilt wieder die Lautstärke von vorher, auch bei einem Wecker ohne eigene Lautstärke.
func TestFadeRestoresVolume(t *testing.T) {
	for _, vol := range []int{0, 40} {
		ta := fading(t, Alarm{Volume: vol})
		ta.sch.StopAlarm()
		wantVolume(t, ta, 30)
		if playing(ta) != "" || ta.sch.State().Active {
			t.Fatal("klingelt weiter")
		}
	}
}

// Ein zweites „Stopp“ beendet den Wecker sofort.
func TestSecondStopEndsFade(t *testing.T) {
	for _, vol := range []int{0, 40} {
		ta := fading(t, Alarm{Volume: vol})
		ta.sch.StopAlarm()
		time.Sleep(300 * time.Millisecond)
		ta.sch.StopAlarm()
		if playing(ta) != "" || ta.sch.State().Active {
			t.Fatal("klingelt weiter")
		}
		wantVolume(t, ta, 30)
	}
}

// Schlummern während des Ausblendens: Der Wecker bleibt geschlummert.
func TestSnoozeDuringFade(t *testing.T) {
	ta := fading(t, Alarm{Volume: 40, RampSecs: 60})
	ta.sch.StopAlarm()
	time.Sleep(300 * time.Millisecond)
	ta.sch.Snooze()
	time.Sleep(200 * time.Millisecond)
	if st := ta.sch.State(); !st.Active || st.State != "snoozed" {
		t.Fatalf("Schlummern verloren: %+v", st)
	}
	ta.at("2026-10-05 07:10:00") // klingelt erneut
	ta.sch.tick()
	if playing(ta) != "alarm" {
		t.Fatal("klingelt nach dem Schlummern nicht")
	}
}

// Das Ende nach der Höchstdauer blendet einmal aus, nicht mit jeder Prüfung neu.
func TestMaxMinsFadesOnce(t *testing.T) {
	ta := fading(t, Alarm{MaxMins: 1})
	ta.at("2026-10-05 07:01:01")
	ta.sch.tick()
	ta.sch.tick()
	if playing(ta) != "alarm" {
		t.Fatal("zweite Prüfung bricht das Ausblenden ab")
	}
	wantVolume(t, ta, 30)
	if ta.sch.State().Active {
		t.Fatal("Wecker endet nicht")
	}
}

// Wird der Wecker gerade lauter, hört das mit dem Ausblenden auf.
func TestFadeStopsRamp(t *testing.T) {
	ta := fading(t, Alarm{Volume: 40, RampSecs: 10})
	time.Sleep(600 * time.Millisecond)
	ta.sch.StopAlarm()
	wantVolume(t, ta, 30)
	wantVolume(t, ta, 30)
}

// Löst ein Wecker einen anderen beim Ausblenden ab, zählt die Lautstärke von vor beiden.
func TestFadeReplacedByAlarm(t *testing.T) {
	for _, c := range []struct{ first, second, rings int }{{0, 0, 30}, {0, 50, 50}, {40, 0, 30}, {40, 50, 50}} {
		ta := fading(t, Alarm{Volume: c.first})
		ta.sch.StopAlarm()
		time.Sleep(700 * time.Millisecond)
		ta.sch.ring(Alarm{ID: "b", Name: "Zweiter", Volume: c.second}, ta.now, false)
		wantVolume(t, ta, c.rings)
		ta.sch.StopAlarm()
		wantVolume(t, ta, 30)
	}
}

// Schlummern gibt die Lautstärke zurück; nach dem zweiten Klingeln gilt wieder die von vorher.
func TestSnoozeRestoresVolume(t *testing.T) {
	ta := fading(t, Alarm{Volume: 60})
	ta.sch.Snooze()
	wantVolume(t, ta, 30)
	ta.at("2026-10-05 07:10:00")
	ta.sch.tick()
	wantVolume(t, ta, 60)
	ta.sch.StopAlarm()
	wantVolume(t, ta, 30)
}

// Nach dem Schlummern von Hand verstellt: „Stopp“ lässt die Lautstärke so.
func TestStopKeepsVolumeAfterSnooze(t *testing.T) {
	ta := fading(t, Alarm{Volume: 60})
	ta.sch.Snooze()
	wantVolume(t, ta, 30)
	ta.vol.SetVolume(45)
	ta.sch.StopAlarm()
	wantVolume(t, ta, 45)
}
