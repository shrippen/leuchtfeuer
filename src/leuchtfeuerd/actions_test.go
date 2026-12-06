package main

import (
	"testing"
	"time"
)

// subBus meldet sich am lokalen Bus an und liefert die Ereignisse.
func subBus(ta *testApp) chan busEvent {
	c := make(chan busEvent, 8)
	ta.bus.mu.Lock()
	ta.bus.subs[1] = c
	ta.bus.mu.Unlock()
	return c
}

func wantPairing(t *testing.T, c chan busEvent, action string) {
	t.Helper()
	select {
	case ev := <-c:
		d, _ := ev.Data.(map[string]string)
		if ev.Name != "bt-pairing" || d["action"] != action {
			t.Fatalf("Ereignis %v, erwartet bt-pairing %s", ev, action)
		}
	default:
		t.Fatalf("kein bt-pairing %s gesendet", action)
	}
}

func ringAlarm(t *testing.T, ta *testApp, id, hhmm string) {
	t.Helper()
	addAlarm(ta, Alarm{ID: id, Time: hhmm, Enabled: true, Source: "tone"})
	ta.at("2026-10-01 " + hhmm + ":00")
	ta.sch.tick()
	if ta.sch.State().State != "ringing" {
		t.Fatal("Wecker klingelt nicht")
	}
}

// waitChime wartet, bis die Durchsage läuft (sie startet in eigener Goroutine).
func waitChime(t *testing.T, ta *testApp) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if ta.src.Active() == "announce" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("Gong läuft nicht")
}

func TestDoUnknownAction(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	if err := ta.Do("gibtsnicht"); err == nil {
		t.Fatal("unbekannte Aktion ohne Fehler")
	}
	if err := ta.Do("none"); err != nil {
		t.Fatal(err)
	}
}

func TestDoAlarmStop(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	ringAlarm(t, ta, "a", "07:30")
	if err := ta.Do("alarm_stop"); err != nil {
		t.Fatal(err)
	}
	if ta.sch.State().State != "idle" {
		t.Fatal("nicht gestoppt")
	}
}

func TestDoAlarmSnooze(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	ringAlarm(t, ta, "a", "07:30")
	if err := ta.Do("alarm_snooze"); err != nil {
		t.Fatal(err)
	}
	if ta.sch.State().State == "ringing" {
		t.Fatal("nicht geschlummert")
	}
}

func TestDoTimerDismiss(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	ta.pl.PlayURL("timer", "t", "")
	if err := ta.Do("timer_dismiss"); err != nil {
		t.Fatal(err)
	}
	if k, _, _, _ := ta.pl.Info(); k == "timer" {
		t.Fatal("Timer klingelt noch")
	}
}

func TestDoChime(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	if err := ta.Do("chime"); err != nil {
		t.Fatal(err)
	}
	waitChime(t, ta)
}

func TestDoBTPairingToggles(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	c := subBus(ta)
	if err := ta.Do("bt_pairing"); err != nil {
		t.Fatal(err)
	}
	wantPairing(t, c, "toggle")
}

func TestMQTTCommands(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	m := &mqttBridge{app: ta.app}

	ringAlarm(t, ta, "a", "07:30")
	m.command("alarm_snooze", "PRESS")
	if ta.sch.State().State == "ringing" {
		t.Fatal("alarm_snooze ohne Wirkung")
	}

	ringAlarm(t, ta, "b", "07:31")
	m.command("alarm_stop", "PRESS")
	if ta.sch.State().State != "idle" {
		t.Fatal("alarm_stop ohne Wirkung")
	}

	ta.pl.PlayURL("timer", "t", "")
	m.command("timer_dismiss", "PRESS")
	if k, _, _, _ := ta.pl.Info(); k == "timer" {
		t.Fatal("timer_dismiss ohne Wirkung")
	}
}

func TestMQTTChime(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	m := &mqttBridge{app: ta.app}
	m.command("chime", "PRESS")
	waitChime(t, ta)
}

func TestMQTTPairing(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	c := subBus(ta)
	m := &mqttBridge{app: ta.app}
	m.command("pairing", "ON")
	wantPairing(t, c, "open")
	m.command("pairing", "OFF")
	wantPairing(t, c, "close")
}
