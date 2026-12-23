package main

import (
	"testing"
	"time"
)

// asleep: Um 7:00 läuft der Schlummertimer ab und blendet eine Sekunde lang aus.
func asleep(t *testing.T, a Alarm) *testApp {
	t.Helper()
	ta := newTestApp(t, "2026-10-05 06:59:00")
	a.ID, a.Name, a.Time, a.Enabled = "a", "Ton", "07:00", true
	ta.st.Update(func(s *Settings) { s.Alarms = []Alarm{a} })
	ta.brief = newBriefing(ta.app)
	ta.sch.sleepFade = 1
	return ta
}

// Der Schlummertimer beendet auch ein laufendes Briefing.
func TestSleepStopsBriefing(t *testing.T) {
	ta := asleep(t, Alarm{})
	ta.brief.stop, ta.brief.run = make(chan struct{}), true
	ta.pl.PlayURL("briefing", "Briefing", "http://x")
	ta.src.Update("briefing", "playing", nil)
	ta.sch.sleepNow()
	if ta.brief.Running() || playing(ta) != "" {
		t.Fatal("Briefing läuft weiter")
	}
	wantVolume(t, ta, 30)
}

// Ein klingelnder Wecker wird vom Schlummertimer weder leiser noch stumm, auch nicht mit einem Weck-Briefing.
func TestSleepKeepsRingingAlarm(t *testing.T) {
	for _, kind := range []string{"alarm", "briefing"} {
		ta := asleep(t, Alarm{})
		ta.at("2026-10-05 07:00:00")
		ta.sch.tick()
		if kind == "briefing" {
			ta.brief.stop, ta.brief.run, ta.brief.alarm = make(chan struct{}), true, true
			ta.pl.PlayURL("briefing", "Briefing", "http://x")
		}
		ta.src.Update(kind, "playing", nil)
		ta.vol.mu.Lock()
		ta.vol.sets = nil
		ta.vol.mu.Unlock()
		ta.sch.sleepNow()
		if playing(ta) != kind || ta.mix.Muted(kind) {
			t.Fatalf("%s: angehalten oder stumm", kind)
		}
		for _, v := range ta.vol.sets {
			if v < 30 {
				t.Fatalf("%s: wird leiser (%v)", kind, ta.vol.sets)
			}
		}
	}
}

// Klingelt der Wecker, während der Schlummertimer ausblendet, klingelt er in voller Lautstärke.
func TestAlarmEndsSleepFade(t *testing.T) {
	for _, c := range []struct{ own, rings int }{{0, 30}, {50, 50}} {
		ta := asleep(t, Alarm{Volume: c.own})
		ta.pl.PlayURL("radio", "A", "http://a")
		ta.src.Update("radio", "playing", nil)
		done := make(chan struct{})
		go func() { ta.sch.sleepNow(); close(done) }()
		time.Sleep(600 * time.Millisecond)
		ta.sch.ring(ta.st.Snapshot().Alarms[0], ta.now, false)
		<-done
		wantVolume(t, ta, c.rings)
		if playing(ta) != "alarm" {
			t.Fatal("Wecker klingelt nicht")
		}
		ta.sch.StopAlarm()
		wantVolume(t, ta, 30)
	}
}

// Schlummertimer und Wecker in derselben Sekunde: Der Wecker klingelt trotzdem in voller Lautstärke.
func TestAlarmAndSleepTogether(t *testing.T) {
	ta := asleep(t, Alarm{})
	ta.sch.SetSleep(1)
	ta.at("2026-10-05 07:00:00")
	ta.sch.tick()
	time.Sleep(time.Second)
	wantVolume(t, ta, 30)
	if playing(ta) != "alarm" || ta.sch.SleepRemaining() != 0 {
		t.Fatal("Wecker still oder Schlummertimer noch an")
	}
	ta.sch.StopAlarm()
	wantVolume(t, ta, 30)
}

// Hat ein Radio den Ton des klingelnden Weckers ersetzt, blendet der Schlummertimer das Radio aus.
func TestSleepFadesRadioOverAlarm(t *testing.T) {
	ta := asleep(t, Alarm{})
	ta.at("2026-10-05 07:00:00")
	ta.sch.tick()
	ta.pl.PlayURL("radio", "A", "http://a")
	ta.sch.tick()
	ta.vol.sets = nil
	ta.sch.sleepNow()
	if len(ta.vol.sets) < 2 || playing(ta) != "" {
		t.Fatalf("Radio nicht ausgeblendet: %v", ta.vol.sets)
	}
	wantVolume(t, ta, 30)
}

// Ein klingelnder Timer klingelt in voller Lautstärke weiter, wenn der Schlummertimer abläuft.
func TestSleepKeepsTimerLoud(t *testing.T) {
	ta := asleep(t, Alarm{})
	ta.sch.ringTimer("Nudeln")
	ta.vol.sets = nil
	ta.sch.sleepNow()
	if len(ta.vol.sets) > 0 || playing(ta) != "timer" {
		t.Fatalf("Timer ausgeblendet: %v, spielt %q", ta.vol.sets, playing(ta))
	}
}

// Klingelt der Timer mitten im Ausblenden, gilt gleich wieder die Lautstärke von vorher.
func TestTimerEndsSleepFade(t *testing.T) {
	ta := asleep(t, Alarm{})
	ta.sch.sleepFade = 2
	done := make(chan struct{})
	go func() { ta.sch.sleepNow(); close(done) }()
	time.Sleep(700 * time.Millisecond)
	ta.sch.ringTimer("Nudeln")
	wantVolume(t, ta, 30)
	<-done
	wantVolume(t, ta, 30)
	if playing(ta) != "timer" {
		t.Fatalf("spielt %q", playing(ta))
	}
}
