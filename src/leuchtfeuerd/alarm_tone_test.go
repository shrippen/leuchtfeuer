package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ringing: ein Wecker mit Signalton, der gerade klingelt.
func ringing(t *testing.T) *testApp {
	t.Helper()
	ta := newTestApp(t, "2026-10-05 06:59:50")
	fakeProc(t, ta.out, cardsFixture, pcmFixture)
	ta.st.Update(func(s *Settings) {
		s.Alarms = []Alarm{{ID: "a", Name: "Ton", Time: "07:00", Enabled: true}}
	})
	ta.at("2026-10-05 07:00:00")
	ta.sch.tick()
	if ta.pl.kind != "alarm" {
		t.Fatal("Wecker klingelt nicht")
	}
	return ta
}

// Wechselt die Ausgabe, während der Wecker mit dem Signalton klingelt, klingelt er weiter.
func TestAlarmToneSurvivesOutputChange(t *testing.T) {
	ta := ringing(t)
	if err := ta.out.Set("card:vc4hdmi"); err != nil {
		t.Fatal(err)
	}
	ta.at("2026-10-05 07:00:01")
	ta.sch.tick()
	if ta.pl.kind != "alarm" {
		t.Fatalf("Wecker verstummt: %+v", ta.pl)
	}
}

// Bricht der Ton ab (Bluetooth-Box weg), beginnt er neu; Schlummern und Stoppen bleiben still.
func TestAlarmToneRestarts(t *testing.T) {
	ta := ringing(t)
	ta.pl.Stop()
	ta.sch.tick()
	if ta.pl.kind != "alarm" {
		t.Fatalf("Wecker verstummt: %+v", ta.pl)
	}
	ta.sch.Snooze()
	ta.sch.tick()
	if ta.pl.kind != "" {
		t.Fatalf("Ton im Schlummern: %+v", ta.pl)
	}
	ta.sch.StopAlarm()
	ta.sch.tick()
	if ta.pl.kind != "" {
		t.Fatalf("Ton nach dem Stoppen: %+v", ta.pl)
	}
}

// Andere Wiedergabe wird nicht verdrängt.
func TestAlarmToneLeavesOthersAlone(t *testing.T) {
	ta := ringing(t)
	ta.pl.PlayURL("radio", "Sender", "http://x")
	ta.sch.tick()
	if ta.pl.kind != "radio" {
		t.Fatalf("Radio verdrängt: %+v", ta.pl)
	}
}

func TestTimerSurvivesOutputChange(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	fakeProc(t, ta.out, cardsFixture, pcmFixture)
	ta.sch.fireTimer(Timer{ID: "t", Name: "Tee"})
	if err := ta.out.Set("card:vc4hdmi"); err != nil {
		t.Fatal(err)
	}
	ta.sch.tick()
	if ta.pl.kind != "timer" || ta.pl.name != "Tee" {
		t.Fatalf("Timer verstummt: %+v", ta.pl)
	}
}

// „Stopp“ in der Wiedergabe beendet den klingelnden Wecker, sonst finge der Ton gleich wieder an.
func TestStopEndsRingingAlarm(t *testing.T) {
	ta := ringing(t)
	postStop(t, ta)
	ta.sch.tick()
	if ta.pl.kind != "" || ta.sch.State().Active {
		t.Fatalf("klingelt weiter: %+v", ta.pl)
	}
}

func postStop(t *testing.T, ta *testApp) {
	t.Helper()
	rec := httptest.NewRecorder()
	(&webServer{app: ta.app}).newMux().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/radio/stop", strings.NewReader("{}")))
	if rec.Code != http.StatusOK {
		t.Fatalf("Antwort %d: %s", rec.Code, rec.Body)
	}
}

// Hat jemand während des Klingelns ein Radio gestartet, bleibt es nach dessen Ende still.
func TestAlarmToneStaysReplaced(t *testing.T) {
	ta := ringing(t)
	ta.pl.PlayURL("radio", "Sender", "http://x")
	ta.sch.tick()
	postStop(t, ta)
	ta.sch.tick()
	if ta.pl.kind != "" {
		t.Fatalf("Weckton kommt zurück: %+v", ta.pl)
	}
}

// Ein Wecker mit Sender verdrängt ein von Hand gestartetes Radio nicht.
func TestAlarmStreamLeavesOthersAlone(t *testing.T) {
	ta := ringing(t)
	ta.sch.run.sound = soundStream
	ta.pl.PlayURL("radio", "Sender", "http://x")
	ta.sch.tick()
	if ta.pl.kind != "radio" {
		t.Fatalf("Radio verdrängt: %+v", ta.pl)
	}
}

// „Stopp“ beendet den Wecker auch, wenn der Ton gerade abgebrochen ist oder das Briefing spielt.
func TestStopEndsAlarmWithoutTone(t *testing.T) {
	for _, kind := range []string{"", "briefing"} {
		ta := ringing(t)
		ta.pl.Stop()
		ta.pl.kind = kind
		postStop(t, ta)
		if kind == "briefing" {
			ta.pl.Stop() // hier läuft kein echtes Briefing, das seinen Ton selbst beendet
		}
		ta.sch.tick()
		if ta.pl.kind != "" || ta.sch.State().Active {
			t.Fatalf("%q: klingelt weiter: %+v", kind, ta.pl)
		}
	}
}

// racePlayer stoppt den Wecker genau dann, wenn der Ton neu beginnt.
type racePlayer struct {
	*fakePlayer
	stop func()
}

func (p *racePlayer) PlayTone(kind, name string, seq []note, repeat bool) {
	if stop := p.stop; stop != nil {
		p.stop = nil
		stop()
	}
	p.fakePlayer.PlayTone(kind, name, seq, repeat)
}

func TestAlarmStoppedWhileToneStarts(t *testing.T) {
	ta := ringing(t)
	ta.pl.Stop()
	ta.app.pl = &racePlayer{fakePlayer: ta.pl, stop: func() { ta.sch.StopAlarm() }}
	ta.sch.tick()
	if ta.pl.kind != "" {
		t.Fatalf("Ton ohne Wecker: %+v", ta.pl)
	}
}

// Der Timer klingelt eine Minute, auch wenn die Ausgabe erst später bereit ist; Beenden wirkt auch dazwischen.
func TestTimerToneRestarts(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ring := func() {
		ta.sch.fireTimer(Timer{ID: "t"}) // ohne Namen
		ta.pl.Stop()
	}
	ring()
	ta.sch.tick()
	if ta.pl.kind != "timer" {
		t.Fatalf("Timer verstummt: %+v", ta.pl)
	}
	ta.at("2026-10-05 07:01:01")
	ta.sch.tick()
	if ta.pl.kind != "" {
		t.Fatalf("Timer klingelt nach einer Minute weiter: %+v", ta.pl)
	}
	for name, stop := range map[string]func(){
		"beenden": func() { ta.sch.DismissTimer() }, "abbrechen": func() { ta.sch.CancelTimer("*") }, "Stopp": func() { postStop(t, ta) },
	} {
		ring()
		stop()
		ta.sch.tick()
		if ta.pl.kind != "" {
			t.Fatalf("%s: Timer klingelt weiter: %+v", name, ta.pl)
		}
	}
}

// Ein Briefing hat Pausen, in denen der Player leer ist; der Wecker wartet, bis es zu Ende ist.
func TestAlarmWaitsForBriefing(t *testing.T) {
	for _, stream := range []bool{false, true} {
		ta := ringing(t)
		ta.brief = newBriefing(ta.app)
		ta.sch.run.sound = soundTone
		if stream {
			ta.sch.run.sound = soundStream
		}
		ta.brief.run = true
		ta.pl.Stop()
		ta.sch.tick()
		if ta.pl.kind != "" {
			t.Fatalf("Weckton im Briefing: %+v", ta.pl)
		}
		ta.brief.run = false
		ta.sch.tick()
		if ta.pl.kind != "alarm" {
			t.Fatalf("Wecker verstummt: %+v", ta.pl)
		}
	}
}

// Unterbricht ein Timer das Weck-Briefing, klingelt danach der Weckton.
func TestTimerCutsAlarmBriefing(t *testing.T) {
	ta := ringing(t)
	ta.brief = newBriefing(ta.app)
	ta.sch.run.sound = soundNone
	time.AfterFunc(50*time.Millisecond, func() { ta.pl.PlayTone("timer", "Tee", toneTimer, true) }) // im Gong
	ta.brief.play([]briefSegment{{Type: "text", url: "http://x"}}, true)
	ta.pl.Stop()
	ta.sch.tick()
	if ta.pl.kind != "alarm" {
		t.Fatalf("Wecker verstummt: %+v", ta.pl)
	}
}

// Ersetzt ein von Hand gestartetes Briefing das Weck-Briefing, klingelt danach der Weckton.
func TestBriefingReplacesAlarmBriefing(t *testing.T) {
	ta := ringing(t)
	ta.brief = newBriefing(ta.app)
	ta.sch.run.sound = soundNone
	ta.brief.stop, ta.brief.run, ta.brief.alarm = make(chan struct{}), true, true // das Weck-Briefing
	time.AfterFunc(50*time.Millisecond, ta.pl.Stop)                               // Gong zu Ende
	ta.brief.play([]briefSegment{}, false)
	ta.sch.tick()
	if ta.pl.kind != "alarm" {
		t.Fatalf("Wecker verstummt: %+v", ta.pl)
	}
}

// Hat ein Radio den Weckton ersetzt, holen ihn auch zwei Briefings von Hand nicht zurück.
func TestBriefingsKeepAlarmReplaced(t *testing.T) {
	ta := ringing(t)
	ta.brief = newBriefing(ta.app)
	ta.sch.run.sound = soundNone
	ta.brief.stop, ta.brief.run = make(chan struct{}), true // das erste von Hand
	time.AfterFunc(50*time.Millisecond, ta.pl.Stop)
	ta.brief.play([]briefSegment{}, false)
	ta.sch.tick()
	if ta.pl.kind != "" {
		t.Fatalf("Weckton ist zurück: %+v", ta.pl)
	}
}
