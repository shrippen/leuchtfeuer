package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// Wyoming kennt keine Anmeldung: Nur die eingetragene Adresse bekommt den Ton des Mikrofons.

// satellite startet einen Sprachassistenten auf einem freien Port.
func satellite(t *testing.T, ta *testApp) (*voiceSat, string) {
	t.Helper()
	ta.st.Update(func(s *Settings) { s.Voice = VoiceSettings{Enabled: true, Mic: "plughw:9,0", Mode: "wake", DuckDB: 20} })
	v := newVoice(ta.app)
	ta.voice = v
	v.arecord = func(string) *exec.Cmd { return exec.Command("sh", "-c", micStub) }
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	v.ln, v.state = ln, voiceIdle
	go v.accept(ln)
	go v.Run()
	t.Cleanup(v.shutdown)
	return v, ln.Addr().String()
}

// ask schickt ein Ereignis und liefert die erste Antwort ("" = Verbindung beendet oder Schweigen).
func ask(t *testing.T, addr, typ string) string {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	writeWyoming(c, typ, map[string]any{"id": "x", "name": "Tee", "total_seconds": 60}, nil)
	c.SetReadDeadline(time.Now().Add(time.Second))
	ev, err := readWyoming(bufio.NewReader(c))
	if err != nil {
		return ""
	}
	return ev.Type
}

func TestVoiceRefusesStrangers(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	v, addr := satellite(t, ta)

	if got := ask(t, addr, "describe"); got != "info" {
		t.Fatalf("describe: %q, Home Assistant fände den Lautsprecher nicht", got)
	}
	if got := ask(t, addr, "run-satellite"); got != "" {
		t.Fatalf("Fremder bekommt %q und damit das Mikrofon", got)
	}
	ask(t, addr, "timer-started")
	if n := len(ta.timers()); n != 0 {
		t.Fatalf("Fremder stellt %d Timer", n)
	}
	if st := v.Status(); st.Connected || st.Streaming || !slices.Equal(st.Waiting, []string{"127.0.0.1"}) {
		t.Fatalf("Zustand: %+v", st)
	}

	if v.Allow("10.0.0.9") == nil {
		t.Fatal("Freigabe für eine Adresse, die niemand angefragt hat")
	}
	if err := v.Allow("127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if got := ask(t, addr, "run-satellite"); got != "run-pipeline" {
		t.Fatalf("nach der Freigabe: %q", got)
	}
	if st := v.Status(); !st.Connected || len(st.Waiting) != 0 {
		t.Fatalf("nach der Freigabe: %+v", st)
	}

	// Freigabe zurückgenommen: die laufende Verbindung endet
	ta.st.Update(func(s *Settings) { s.Voice.Peer = "10.0.0.9" })
	v.recheck()
	for i := 0; v.Status().Connected; i++ {
		if i > 100 {
			t.Fatal("bleibt verbunden")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPeerAllowed(t *testing.T) {
	cases := []struct {
		name, peer, url, ip string
		want                bool
	}{
		{"nichts eingetragen", "", "", "192.168.1.10", false},
		{"eingetragene Adresse", "192.168.1.10", "", "192.168.1.10", true},
		{"IPv4 in IPv6", "192.168.1.10", "", "::ffff:192.168.1.10", true},
		{"andere Adresse", "192.168.1.10", "", "192.168.1.11", false},
		{"aus der Adresse von Home Assistant", "", "http://192.168.1.10:8123", "192.168.1.10", true},
		{"Name", "localhost", "", "127.0.0.1", true},
		{"Name gibt es nicht", "gibt-es-nicht.invalid", "", "192.168.1.10", false},
	}
	for _, c := range cases {
		set := Settings{Voice: VoiceSettings{Peer: c.peer}, HA: HASettings{URL: c.url}}
		if got := peerAllowed(net.ParseIP(c.ip), set); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// Eine Änderung der Adresse gilt auch für Verbindungen, die schon offen sind, egal in welchem Bereich sie steht.
func TestVoiceRevokesOpenConnections(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	v, addr := satellite(t, ta)
	ta.st.Update(func(s *Settings) { s.HA.URL = "http://127.0.0.1:8123" })

	// darf, ist aber nicht der verbundene Satellit
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	writeWyoming(c, "pause-satellite", nil, nil)
	writeWyoming(c, "ping", nil, nil)
	if ev, err := readWyoming(r); err != nil || ev.Type != "pong" {
		t.Fatalf("%v %v", ev, err)
	}
	if got := ask(t, addr, "run-satellite"); got != "run-pipeline" {
		t.Fatalf("Home Assistant: %q", got)
	}

	ta.st.Update(func(s *Settings) { s.HA.URL = "http://10.0.0.9:8123" })
	ta.emit("settings", nil)
	for i := 0; v.Status().Connected; i++ {
		if i > 100 {
			t.Fatal("alter Rechner bleibt verbunden")
		}
		time.Sleep(10 * time.Millisecond)
	}
	writeWyoming(c, "run-satellite", nil, nil)
	c.SetReadDeadline(time.Now().Add(time.Second))
	if ev, err := readWyoming(r); err == nil {
		t.Fatalf("zweite Verbindung bekommt %q", ev.Type)
	}
}

// Ein zweites fremdes Gerät verdrängt die Rückfrage nicht.
func TestVoiceWaitingKeepsAll(t *testing.T) {
	v := newVoice(newTestApp(t, "2026-10-05 07:00:00").app)
	for _, ip := range []string{"10.0.0.1", "10.0.0.2", "10.0.0.1", "10.0.0.2"} {
		v.ask(ip)
	}
	if got := v.Status().Waiting; !slices.Equal(got, []string{"10.0.0.1", "10.0.0.2"}) {
		t.Fatalf("wartet: %v", got)
	}
	for i := range 20 {
		v.ask(fmt.Sprintf("10.0.1.%d", i))
	}
	if got := v.Status().Waiting; len(got) != maxWaiting || got[maxWaiting-1] != "10.0.1.19" {
		t.Fatalf("wartet: %v", got)
	}
}

// Eine Änderung, die mit den Adressen nichts zu tun hat, prüft nicht neu: Antwortet das DNS gerade nicht, wäre Home Assistant
// sonst nach jedem Speichern getrennt.
func TestVoiceSurvivesDNSFailure(t *testing.T) {
	var dnsDown atomic.Bool
	old := lookupHost
	t.Cleanup(func() { lookupHost = old })
	lookupHost = func(context.Context, string) ([]net.IPAddr, error) {
		if dnsDown.Load() {
			return nil, errors.New("kein DNS")
		}
		return []net.IPAddr{{IP: net.IPv4(127, 0, 0, 1)}}, nil
	}
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.st.Update(func(s *Settings) { s.HA.URL = "http://ha.example.org:8123" })
	v, addr := satellite(t, ta)
	v.ask("127.0.0.1") // kurz zuvor abgewiesen, etwa ohne DNS nach dem Start
	if got := ask(t, addr, "run-satellite"); got != "run-pipeline" {
		t.Fatalf("Home Assistant: %q", got)
	}
	if got := v.Status().Waiting; len(got) != 0 {
		t.Errorf("Rückfrage bleibt trotz Verbindung: %v", got)
	}

	dnsDown.Store(true)
	ta.voice.Apply() // wie beim Speichern der Karte Sprachassistent, hier ohne neue Adresse
	ta.st.Update(func(s *Settings) { s.Voice.Area = "bad" })
	ta.emit("settings", nil)
	time.Sleep(200 * time.Millisecond)
	if !v.Status().Connected {
		t.Error("getrennt, obwohl sich keine Adresse geändert hat")
	}
}
