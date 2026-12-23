package main

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"
)

// Sprach-Timer: Home Assistant schickt die Ereignisse, Leuchtfeuer führt den Timer.

// wyHA verbindet eine nachgebildete Gegenstelle; send kehrt erst zurück, wenn das Ereignis verarbeitet ist.
func wyHA(t *testing.T, ta *testApp) (send func(typ string, data map[string]any)) {
	t.Helper()
	v := newVoice(ta.app)
	ta.voice = v
	sat, ha := net.Pipe()
	t.Cleanup(func() { ha.Close() })
	go v.serve(&wyConn{c: sat, ok: true})
	r := bufio.NewReader(ha)
	return func(typ string, data map[string]any) {
		t.Helper()
		ha.SetDeadline(time.Now().Add(3 * time.Second))
		if err := writeWyoming(ha, typ, data, nil); err != nil {
			t.Fatal(err)
		}
		writeWyoming(ha, "ping", nil, nil)
		if ev, err := readWyoming(r); err != nil || ev.Type != "pong" {
			t.Fatalf("%s: %v %v", typ, ev.Type, err)
		}
	}
}

func (ta *testApp) timers() []Timer { return ta.st.Snapshot().Timers }

// ringsAt stellt die Uhr und meldet, wie oft bis dahin neu geklingelt wurde.
func (ta *testApp) ringsAt(s string) int {
	before := ta.pl.plays
	ta.at(s)
	ta.sch.tick()
	return ta.pl.plays - before
}

func startTea(send func(string, map[string]any)) {
	send("timer-started", map[string]any{"id": "01HA", "total_seconds": 600, "name": "Tee", "start_minutes": 10})
}

func TestVoiceTimerRingsOnce(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	send := wyHA(t, ta)
	startTea(send)
	startTea(send) // doppelt gemeldet
	if l := ta.timers(); len(l) != 1 || l[0].Name != "Tee" || l[0].Total != 600 {
		t.Fatalf("Timer: %+v", l)
	}
	// timer-finished kommt kurz vor der eigenen Uhr: der eigene Timer führt
	ta.at("2026-10-05 07:09:59")
	send("timer-finished", map[string]any{"id": "01HA"})
	if ta.pl.plays != 0 {
		t.Fatal("timer-finished klingelt neben dem laufenden Timer")
	}
	if n := ta.ringsAt("2026-10-05 07:10:00"); n != 1 || ta.pl.kind != "timer" || ta.pl.name != "Tee" {
		t.Fatalf("klingelt %d mal: %s %s", n, ta.pl.kind, ta.pl.name)
	}
	send("timer-finished", map[string]any{"id": "01HA"})
	if ta.pl.plays != 1 {
		t.Fatalf("doppelt geklingelt: %d", ta.pl.plays)
	}
}

func TestVoiceTimerUpdate(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	send := wyHA(t, ta)
	startTea(send)
	ta.at("2026-10-05 07:02:00")
	send("timer-updated", map[string]any{"id": "01HA", "is_active": false, "total_seconds": 480})
	if n := ta.ringsAt("2026-10-05 08:00:00"); n != 0 || len(ta.timers()) != 1 {
		t.Fatalf("angehaltener Timer: %d, %+v", n, ta.timers())
	}
	// Neustart: der angehaltene Timer bleibt samt Zuordnung
	ta.st = loadStore(ta.st.path)
	ta.sch = newScheduler(ta.app)
	ta.sch.dropExpired()
	if len(ta.timers()) != 1 {
		t.Fatal("angehaltener Timer nach Neustart weg")
	}
	// weiter, dabei eine Minute dazu
	send("timer-updated", map[string]any{"id": "01HA", "is_active": true, "total_seconds": 540})
	if n := ta.ringsAt("2026-10-05 08:08:59"); n != 0 {
		t.Fatal("zu früh")
	}
	if n := ta.ringsAt("2026-10-05 08:09:00"); n != 1 {
		t.Fatalf("Restzeit nicht übernommen: %d", n)
	}
}

// Ging das Fortsetzen unterwegs verloren, meldet nur noch timer-finished das Ende.
func TestVoiceTimerPausedFinished(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	send := wyHA(t, ta)
	startTea(send)
	send("timer-updated", map[string]any{"id": "01HA", "is_active": false, "total_seconds": 480})
	send("timer-finished", map[string]any{"id": "01HA"})
	send("timer-finished", map[string]any{"id": "01HA"})
	if ta.pl.plays != 1 || len(ta.timers()) != 0 {
		t.Fatalf("plays %d, %+v", ta.pl.plays, ta.timers())
	}
}

func TestVoiceTimerRemoved(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	send := wyHA(t, ta)
	startTea(send)
	send("timer-cancelled", map[string]any{"id": "01HA"})
	if len(ta.timers()) != 0 {
		t.Fatalf("abgebrochen, aber noch da: %+v", ta.timers())
	}
	// in Leuchtfeuer gelöscht: weder Änderung noch Ende holen ihn zurück
	startTea(send)
	if len(ta.timers()) != 1 {
		t.Fatal("Timer fehlt")
	}
	ta.sch.CancelTimer(ta.timers()[0].ID)
	send("timer-updated", map[string]any{"id": "01HA", "is_active": true, "total_seconds": 60})
	send("timer-finished", map[string]any{"id": "01HA"})
	if n := ta.ringsAt("2026-10-05 09:00:00"); n != 0 || ta.pl.plays != 0 || len(ta.timers()) != 0 {
		t.Fatalf("gelöschter Timer: %d %d %+v", n, ta.pl.plays, ta.timers())
	}
}

func TestVoiceTimerLimits(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	send := wyHA(t, ta)
	for _, secs := range []any{0, -5, maxTimerSecs + 1, "600", nil} {
		send("timer-started", map[string]any{"id": "01HA", "total_seconds": secs})
	}
	send("timer-started", map[string]any{"total_seconds": 60}) // ohne Id
	if len(ta.timers()) != 0 {
		t.Fatalf("ungültig angenommen: %+v", ta.timers())
	}
	startTea(send)
	want := ta.timers()[0]
	send("timer-updated", map[string]any{"id": "01HA", "is_active": true, "total_seconds": maxTimerSecs + 1})
	send("timer-updated", map[string]any{"id": "01HA", "total_seconds": 30}) // ohne is_active
	if got := ta.timers()[0]; !got.End.Equal(want.End) || got.Total != want.Total {
		t.Fatalf("ungültige Änderung übernommen: %+v", got)
	}
}

// Mehr als maxTimers nimmt der Lautsprecher auf keinem Weg an.
func TestTimerCount(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	for range maxTimers {
		if err := ta.sch.AddTimer("", 60); err != nil {
			t.Fatal(err)
		}
	}
	if err := ta.sch.AddTimer("", 60); err == nil {
		t.Fatal("ein Timer zu viel angenommen")
	}
}

// Der Port hat keine Anmeldung: Überlange Namen und Kennungen landen nicht in den Einstellungen.
func TestVoiceTimerSize(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	send := wyHA(t, ta)
	long := strings.Repeat("ä", 100_000)
	send("timer-started", map[string]any{"id": "01HA", "total_seconds": 60, "name": long})
	send("timer-started", map[string]any{"id": long, "total_seconds": 60})
	if l := ta.timers(); len(l) != 1 || len([]rune(l[0].Name)) != maxTimerText {
		t.Fatalf("%d Timer, Name %d Zeichen", len(l), len([]rune(l[0].Name)))
	}
}

func TestWyomingHeaderLimit(t *testing.T) {
	line := `{"type":"ping","data":{"text":"` + strings.Repeat("x", 1<<20) + `"}}` + "\n"
	if _, err := readWyoming(bufio.NewReader(strings.NewReader(line))); err == nil {
		t.Fatal("Kopfzeile von 1 MB angenommen")
	}
}
