package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// peerSink: ein anderer Lautsprecher, der merkt, was bei ihm ankommt.
type peerSink struct {
	*httptest.Server
	mu   sync.Mutex
	got  []string
	hold chan struct{} // nicht nil: antwortet erst, wenn der Kanal schließt
}

func newPeerSink(t *testing.T, hold chan struct{}) *peerSink {
	s := &peerSink{hold: hold}
	s.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.got = append(s.got, r.Method+" "+r.URL.Path+" "+string(b))
		s.mu.Unlock()
		if s.hold != nil {
			<-s.hold
		}
		writeJSON(rw, map[string]bool{"ok": true})
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *peerSink) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.got)
}

const peerKey = tokenPrefix + "geheim-peer"

// announceApp: ein Lautsprecher mit diesen eingetragenen Peers.
func announceApp(t *testing.T, peers map[string]string) *testApp {
	ta := fullTestApp(t)
	ta.st.Update(func(s *Settings) {
		for name, u := range peers {
			s.Peers = append(s.Peers, Peer{Name: name, URL: u, Token: peerKey})
		}
	})
	return ta
}

// played wartet kurz, ob hier eine Durchsage anläuft.
func played(ta *testApp) bool {
	for range 60 {
		if ta.src.Active() == "announce" {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestAnnounceAll(t *testing.T) {
	one, two := newPeerSink(t, nil), newPeerSink(t, nil)
	a := announceApp(t, map[string]string{"Bad": one.URL, "Büro": two.URL})
	failed, err := a.ann.Send(announceReq{Tone: "chime", Volume: 40, Targets: []string{targetAll}})
	if err != nil || len(failed) != 0 {
		t.Fatalf("%v %+v", err, failed)
	}
	want := `POST /api/announce {"url":"","tone":"chime","volume":40,"name":""}` // ohne targets: keine Weitergabe
	for _, s := range []*peerSink{one, two} {
		if got := s.requests(); len(got) != 1 || got[0] != want {
			t.Fatalf("Peer bekam %q", got)
		}
	}
	if !played(a) {
		t.Fatal("hier nicht gespielt")
	}
}

func TestAnnounceSelected(t *testing.T) {
	one, two := newPeerSink(t, nil), newPeerSink(t, nil)
	a := announceApp(t, map[string]string{"Bad": one.URL, "Büro": two.URL})
	if _, err := a.ann.Send(announceReq{Tone: "beep", Targets: []string{one.URL}}); err != nil {
		t.Fatal(err)
	}
	if len(one.requests()) != 1 || len(two.requests()) != 0 || played(a) {
		t.Fatalf("Ziele: %q %q", one.requests(), two.requests())
	}
}

// Ein ausgeschalteter und ein hängender Lautsprecher halten den dritten nicht auf.
func TestAnnounceOffline(t *testing.T) {
	old := announceTimeout
	announceTimeout = 300 * time.Millisecond
	t.Cleanup(func() { announceTimeout = old })
	hold := make(chan struct{})
	up, off, stuck := newPeerSink(t, nil), newPeerSink(t, nil), newPeerSink(t, hold)
	t.Cleanup(func() { close(hold) }) // vor stuck.Close
	a := announceApp(t, map[string]string{"Bad": up.URL, "Aus": off.URL, "Hängt": stuck.URL})
	off.Close()
	w := &webServer{app: a.app, tokens: loadTokens(t.TempDir() + "/t.json"), login: newLoginState(hashPassword("geheim1"))}
	full, _, _ := w.tokens.Create("HA", "full")
	ro, _, _ := w.tokens.Create("nur lesen", "read")
	post := func(key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/announce", strings.NewReader(`{"tone":"bell","targets":["*"]}`))
		r.Header.Set("Authorization", "Bearer "+key)
		rec := httptest.NewRecorder()
		w.routes().ServeHTTP(rec, r)
		return rec
	}
	if rec := post(ro); rec.Code != 403 || len(up.requests()) != 0 {
		t.Fatalf("lesender Schlüssel: %d", rec.Code)
	}
	rec := post(full)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `"ok":true`) || len(up.requests()) != 1 {
		t.Fatalf("%d %s", rec.Code, body)
	}
	for _, name := range []string{"Aus", "Hängt"} {
		if !strings.Contains(body, `"name":"`+name+`"`) {
			t.Fatalf("%s fehlt in failed: %s", name, body)
		}
	}
	if strings.Contains(body, `"name":"Bad"`) || strings.Contains(body, peerKey) {
		t.Fatal(body)
	}
}

// Unbekannte Adresse: Fehler, bevor irgendwo etwas spielt.
func TestAnnounceUnknown(t *testing.T) {
	one := newPeerSink(t, nil)
	a := announceApp(t, map[string]string{"Bad": one.URL})
	for _, targets := range [][]string{{targetSelf, "http://fremd.lan"}, {targetAll, "http://fremd.lan"}} {
		if _, err := a.ann.Send(announceReq{Tone: "chime", Targets: targets}); err == nil {
			t.Fatalf("%v angenommen", targets)
		}
	}
	if len(one.requests()) != 0 || played(a) {
		t.Fatal("trotz Fehler gespielt")
	}
}

// Eigene Dateien (Klang anhören) bleiben auf dem Gerät.
func TestAnnounceFile(t *testing.T) {
	one := newPeerSink(t, nil)
	a := announceApp(t, map[string]string{"Bad": one.URL})
	if _, err := a.ann.Send(announceReq{file: "/dev/null", Targets: []string{targetAll}}); err != nil {
		t.Fatal(err)
	}
	if len(one.requests()) != 0 {
		t.Fatal("Datei weitergeleitet")
	}
}

// Unlesbares JSON spielt nicht einfach nur hier.
func TestAnnounceMQTTBadJSON(t *testing.T) {
	if r, err := mqttAnnounce(`{"tone":"bell","targets":"*"}`); err == nil {
		t.Fatalf("angenommen: %+v", r)
	}
}

// Jede Durchsage schließt ihre Verbindung zum anderen Lautsprecher wieder.
func TestPeerClosesConnection(t *testing.T) {
	var open atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { writeJSON(rw, map[string]bool{"ok": true}) }))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		switch s {
		case http.StateNew:
			open.Add(1)
		case http.StateClosed:
			open.Add(-1)
		}
	}
	srv.Start()
	defer srv.Close()
	a := announceApp(t, map[string]string{"Bad": srv.URL})
	for range 5 {
		if _, err := a.ann.Send(announceReq{Tone: "bell", Targets: []string{targetAll}}); err != nil {
			t.Fatal(err)
		}
	}
	for range 100 {
		if open.Load() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%d Verbindungen bleiben offen", open.Load())
}

func TestAnnounceMQTT(t *testing.T) {
	one := newPeerSink(t, nil)
	a := announceApp(t, map[string]string{"Bad": one.URL})
	m := &mqttBridge{app: a.app}
	m.command("announce", `{"tone":"bell","targets":["*"]}`)
	for range 100 {
		if len(one.requests()) == 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("MQTT-Durchsage nicht weitergeleitet")
}
