package main

import (
	"testing"
	"time"
)

// "Alles stoppen" beendet auch den Ton des Briefings, nicht nur seine Abfolge (sonst spielt eine Podcast-Folge zu Ende).
func TestStopAllEndsBriefingSound(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	ta.brief = newBriefing(ta.app)
	ta.pl.PlayURL("briefing", "Briefing", "https://example.org/podcast.mp3")
	if err := ta.Do("stop_all"); err != nil {
		t.Fatal(err)
	}
	if k, _, _, _ := ta.pl.Info(); k != "" {
		t.Fatalf("spielt noch: %q", k)
	}
}

// Stopp, während das Briefing noch lädt und der Player schon frei ist: Danach darf nichts mehr beginnen.
func TestBriefingStopWhileLoading(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	b := newBriefing(ta.app)
	stop := make(chan struct{})
	close(stop)
	if b.waitIdle(stop, time.Second) {
		t.Fatal("nach dem Stopp freigegeben")
	}
}

// Das Briefing hält nur seinen eigenen Ton an.
func TestBriefingStopKeepsRadio(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	ta.brief = newBriefing(ta.app)
	ta.pl.PlayURL("radio", "Sender", "https://example.org/radio.mp3")
	ta.brief.Stop()
	if k, _, _, _ := ta.pl.Info(); k != "radio" {
		t.Fatalf("Webradio angehalten: %q", k)
	}
}

// Timer und Schlummertimer haben über jeden Weg dieselben Grenzen.
func TestTimerLimits(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	m := &mqttBridge{app: ta.app}
	m.command("timer_minutes", "100000")
	if n := len(ta.st.Snapshot().Timers); n != 0 {
		t.Fatalf("Timer über 24 h angenommen: %d", n)
	}
	m.command("timer_minutes", "10")
	if ts := ta.st.Snapshot().Timers; len(ts) != 1 || ts[0].Total != 600 {
		t.Fatalf("Timer: %+v", ts)
	}
}

func TestSleepLimit(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	ta.sch.SetSleep(100000)
	if s := ta.sch.SleepRemaining(); s != maxSleepMins*60 {
		t.Fatalf("Schlummertimer %d s, erwartet %d", s, maxSleepMins*60)
	}
	ta.sch.SetSleep(-5)
	if s := ta.sch.SleepRemaining(); s != 0 {
		t.Fatalf("Schlummertimer bei -5: %d s", s)
	}
}
