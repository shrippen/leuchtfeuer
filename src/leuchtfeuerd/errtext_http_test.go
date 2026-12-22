package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// checkBilingual: genau ein " / " mit zwei nichtleeren, verschiedenen Teilen (Deutsch / Englisch).
func checkBilingual(t *testing.T, msg string) (de, en string) {
	t.Helper()
	p := strings.Split(msg, " / ")
	if len(p) != 2 || p[0] == "" || p[1] == "" || p[0] == p[1] {
		t.Fatalf("nicht zweisprachig: %q", msg)
	}
	return p[0], p[1]
}

// apiError ruft eine Adresse auf und liefert das Feld "error" der Antwort.
func apiError(t *testing.T, base, method, path, body string) string {
	t.Helper()
	req, _ := http.NewRequest(method, base+path, strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var j struct {
		Error string `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&j)
	return j.Error
}

func TestAPIErrorsBilingual(t *testing.T) {
	ta := newTestApp(t, "2026-01-05 08:00:00")
	ta.peers = newPeerHub(ta.app)
	w := &webServer{app: ta.app, tokens: loadTokens(filepath.Join(t.TempDir(), "tokens.json"))}
	srv := httptest.NewServer(w.newMux())
	defer srv.Close()

	for _, c := range []struct{ method, path, body, de string }{
		{"POST", "/api/timers", `{"seconds":0}`, "Dauer 1 s bis 24 h"},
		{"POST", "/api/announce", `{}`, "Adresse (http/https) oder Ton (chime, bell, beep) nötig"},
		{"POST", "/api/briefing/start", ``, "Briefing nicht verfügbar"},
		{"POST", "/api/radio/play", `{"index":99}`, "Sender 99 gibt es nicht"},
		{"POST", "/api/alarms/skip", `{"id":"x","skip":true}`, ""},
		{"POST", "/api/voice/listen", ``, "Sprachassistent nicht verfügbar"},
		{"PUT", "/api/outputs", `{"id":"x"}`, "unbekannte Ausgabe"},
		{"POST", "/api/outputs/bluetooth", `{"action":"x"}`, ""},
		{"POST", "/api/ssh-keys", `{"key":""}`, "leer"},
		{"POST", "/api/tokens", `{"name":"a","scope":"x"}`, "Umfang read oder full"},
		{"POST", "/api/peers/add", `{"url":"ftp://x"}`, "Adresse wie http://invoke-kueche.lan oder https://192.168.1.23"},
		{"POST", "/api/volume", `{}`, "volume oder delta nötig"},
		{"POST", "/api/action", `{"action":"nix"}`, `unbekannte Aktion "nix"`},
		{"PUT", "/api/settings/viz", `{"mode":"x","color":"y"}`, `unbekannte Anzeige "x"`},
	} {
		t.Run(c.path, func(t *testing.T) {
			de, _ := checkBilingual(t, apiError(t, srv.URL, c.method, c.path, c.body))
			if c.de != "" && de != c.de {
				t.Fatalf("deutsch %q, erwartet %q", de, c.de)
			}
		})
	}
}

// Die Meldung eines anderen Lautsprechers trägt in beiden Sprachen seinen Namen.
func TestPeerErrorBilingual(t *testing.T) {
	peer := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusBadRequest)
		writeJSON(rw, map[string]string{"error": "Dauer 1 s bis 24 h / duration 1 s to 24 h"})
	}))
	defer peer.Close()

	ta := newTestApp(t, "2026-01-05 08:00:00")
	ta.st.S.Peers = []Peer{{Name: "Küche", URL: peer.URL}}
	ta.peers = newPeerHub(ta.app)
	w := &webServer{app: ta.app}
	srv := httptest.NewServer(w.newMux())
	defer srv.Close()

	got := apiError(t, srv.URL, "POST", "/api/peers/action", `{"url":"`+peer.URL+`","action":"volume_up"}`)
	if want := "Küche: Dauer 1 s bis 24 h / Küche: duration 1 s to 24 h"; got != want {
		t.Fatalf("%q, erwartet %q", got, want)
	}
}
