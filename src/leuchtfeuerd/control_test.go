package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// busEvents abonniert den lokalen Bus wie btagent und castrecv.
func busEvents(ta *testApp) chan busEvent {
	c := make(chan busEvent, 16)
	ta.bus.subs[99] = c
	return c
}

func controlsOf(ta *testApp, name string) []string {
	for _, s := range ta.src.List() {
		if s.Name == name {
			return s.Controls
		}
	}
	return nil
}

// Nur gemeldete Tasten gehen an den Empfänger; Quellen ohne Steuerung melden eine leere Liste.
func TestControlOnlyReported(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 10:00:00")
	events := busEvents(ta)
	ta.src.Update("spotify", "playing", map[string]string{"title": "S"})
	ta.src.SetControls("spotify", []string{"pause"}) // Spotify kann von hier nichts, auch wenn jemand es meldet
	if c := controlsOf(ta, "spotify"); c == nil || len(c) != 0 {
		t.Fatalf("spotify: %v", c)
	}
	if err := ta.Control("", ctlPause); err == nil || !strings.Contains(err.Error(), "nicht steuern") {
		t.Fatalf("spotify pause: %v", err)
	}

	ta.src.SetControls("cast", []string{"pause", "selbstzerstörung"})
	ta.src.Update("cast", "playing", map[string]string{})
	for len(events) > 0 {
		<-events
	}
	if c := controlsOf(ta, "cast"); !slices.Equal(c, []string{"pause"}) {
		t.Fatalf("cast: %v", c)
	}
	if err := ta.Control("cast", ctlNext); err == nil || len(events) != 0 {
		t.Fatalf("cast next: %v, Ereignisse %d", err, len(events))
	}
	if err := ta.Control("cast", ctlPause); err != nil {
		t.Fatal(err)
	}
	if e := <-events; e.Name != "cast-control" || e.Data.(map[string]string)["action"] != "pause" {
		t.Fatalf("%+v", e)
	}
	if err := ta.Control("bluetooth", ctlPlay); err == nil {
		t.Fatal("Quelle, die nicht spielt, angenommen")
	}
}

// Ohne Angabe gilt die Quelle im Vordergrund, sonst die erste pausierte.
func TestControlTarget(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 10:00:00")
	if err := ta.Control("", ctlPlay); err == nil {
		t.Fatal("ohne Quelle angenommen")
	}
	events := busEvents(ta)
	ta.src.SetControls("bluetooth", []string{"play", "next", "previous"})
	ta.src.Update("bluetooth", "paused", map[string]string{})
	if err := ta.Control("", ctlPlay); err != nil {
		t.Fatal(err)
	}
	if e := <-events; e.Name != "bt-control" || e.Data.(map[string]string)["action"] != "play" {
		t.Fatalf("%+v", e)
	}
}

// Webradio: Pause stoppt, "Weiter" spielt den letzten Sender, Nächster/Zurück gehen durch die gespeicherten.
func TestControlRadio(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 10:00:00")
	radio := ta.st.Snapshot().Radio
	play := func(idx int) {
		ta.RadioPlay(idx)
		ta.src.Update("radio", "playing", map[string]string{}) // das meldet sonst der echte Player
	}
	play(0)
	if c := controlsOf(ta, "radio"); !slices.Equal(c, []string{"pause", "next", "previous"}) {
		t.Fatalf("spielt: %v", c)
	}
	if err := ta.Control("", ctlPrevious); err != nil || ta.pl.url != radio[len(radio)-1].URL {
		t.Fatalf("previous: %v %s", err, ta.pl.url)
	}
	if err := ta.Control("radio", ctlNext); err != nil || ta.pl.url != radio[0].URL {
		t.Fatalf("next: %v %s", err, ta.pl.url)
	}

	ta.PlayStream("Probe", "http://example.test/a", "")
	if err := ta.Control("radio", ctlPause); err != nil {
		t.Fatal(err)
	}
	if k, _, _, _ := ta.pl.Info(); k != "" {
		t.Fatalf("läuft noch: %s", k)
	}
	l := ta.src.List()
	if len(l) != 1 || l[0].State != "paused" || l[0].Title != "Probe" || !slices.Equal(l[0].Controls, []string{"play", "next", "previous"}) {
		t.Fatalf("pausiert: %+v", l)
	}
	if err := ta.Control("", ctlPlay); err != nil || ta.pl.url != "http://example.test/a" {
		t.Fatalf("play: %v %s", err, ta.pl.url)
	}

	ta.src.Update("radio", "playing", map[string]string{})
	ta.Control("radio", ctlPause)
	ta.RadioStop() // Stopp bzw. Schlummertimer beenden auch die Pause
	if l := ta.src.List(); len(l) != 0 {
		t.Fatalf("Pause überlebt Stopp: %+v", l)
	}
}

func TestControlSingleStation(t *testing.T) {
	if c := radioControls("playing", 1); !slices.Equal(c, []string{"pause"}) {
		t.Fatal(c)
	}
}

// Bus: btagent meldet die Tasten mit dem Zustand; Adresse und MQTT nehmen nur diese an.
func TestControlViaBusAPIAndMQTT(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 10:00:00")
	rec := httptest.NewRecorder()
	ta.bus.handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/source",
		strings.NewReader(`{"name":"bluetooth","state":"playing","controls":["pause","next","previous"]}`)))
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	events := busEvents(ta)
	mux := http.NewServeMux()
	(&webServer{app: ta.app}).playerRoutes(mux)
	post := func(body string) int {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/source/control", strings.NewReader(body)))
		return rec.Code
	}
	if got := post(`{"action":"next"}`); got != 200 || len(events) != 1 {
		t.Fatalf("next: %d, %d Ereignisse", got, len(events))
	}
	if got := post(`{"action":"stop"}`); got != 400 || len(events) != 1 {
		t.Fatalf("stop: %d", got)
	}
	m := &mqttBridge{app: ta.app, base: "leuchtfeuer/x"}
	m.command("control", "previous")
	m.command("control", "play") // spielt schon: abgewiesen
	if len(events) != 2 {
		t.Fatalf("MQTT: %d Ereignisse", len(events))
	}
}

// MQTT-Tasten hängen an ihrer eigenen Verfügbarkeit.
func TestControlDiscovery(t *testing.T) {
	m := &mqttBridge{base: "leuchtfeuer/x"}
	got := map[string]map[string]any{}
	m.discoverControls(func(_, obj string, cfg map[string]any) { got[obj] = cfg })
	p := got["source_pause"]
	if len(got) != 4 || p["payload_press"] != "pause" || p["command_topic"] != "leuchtfeuer/x/control/set" || p["availability"] == nil {
		t.Fatalf("%v", got)
	}
}

// Ältere Bluetooth-Adresse: nimmt ihre fünf Befehle ohne Blick auf die gemeldeten Tasten und weist alles andere ab.
func TestBluetoothControlAddress(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 10:00:00")
	events := busEvents(ta)
	post := func(action string) *httptest.ResponseRecorder {
		body := strings.NewReader(`{"action":"` + action + `"}`)
		return ta.apiPost((*webServer).bluetoothRoutes, "/api/bluetooth/control", body)
	}

	for _, action := range []string{"play", "pause", "stop", "next", "previous"} {
		r := post(action)
		if r.Code != 200 || strings.TrimSpace(r.Body.String()) != `{"ok":true}` || len(events) != 1 {
			t.Fatalf("%s: %d %s, %d Ereignisse", action, r.Code, r.Body.String(), len(events))
		}
		if e := <-events; e.Name != "bt-control" || e.Data.(map[string]string)["action"] != action {
			t.Fatalf("%s: %+v", action, e)
		}
	}
	for _, action := range []string{"", "toggle"} {
		r := post(action)
		if r.Code != 400 || !strings.Contains(r.Body.String(), "play, pause, stop, next") || len(events) != 0 {
			t.Fatalf("%q: %d %s", action, r.Code, r.Body.String())
		}
	}
}
