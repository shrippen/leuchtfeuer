package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// routeCase: eine Adresse der Weboberfläche und was ein Aufruf mit falscher
// Methode ergibt (want 0: die Adresse nimmt jede Methode).
type routeCase struct {
	path    string
	method  string
	want    int
	pattern string // Muster am Mux, wenn es von der Adresse abweicht
	session bool   // nur mit Anmeldung im Browser, nie mit API-Schlüssel
}

var allRoutes = []routeCase{
	{"/api/status", "", 0, "", false},
	{"/api/settings", "", 0, "", false},
	{"/api/settings/volume", http.MethodGet, 405, "/api/settings/", false},
	{"/api/volume", http.MethodGet, 405, "", false},
	{"/api/mute", http.MethodGet, 405, "", false},
	{"/api/radio/play", http.MethodGet, 405, "", false},
	{"/api/radio/url", http.MethodGet, 405, "", false},
	{"/api/radio/stop", http.MethodGet, 405, "", false},
	{"/api/alarm/stop", http.MethodGet, 405, "", false},
	{"/api/alarm/snooze", http.MethodGet, 405, "", false},
	{"/api/timers", http.MethodGet, 405, "", false},
	{"/api/timers/cancel", http.MethodGet, 405, "", false},
	{"/api/action", http.MethodGet, 405, "", false},
	{"/api/bluetooth/pairing", http.MethodGet, 405, "", false},
	{"/api/services/restart", http.MethodGet, 405, "", false},
	{"/metrics", "", 0, "", false},
	{"/api/radio/search", "", 0, "", false},
	{"/api/sounds", "", 0, "", false},
	{"/api/sounds/upload", http.MethodGet, 405, "", false},
	{"/api/sounds/reset", http.MethodGet, 405, "", false},
	{"/api/sounds/play", http.MethodGet, 405, "", false},
	{"/api/sounds/file", "", 0, "", false},
	{"/api/measure/start", http.MethodGet, 405, "", false},
	{"/api/measure/stop", http.MethodGet, 405, "", false},
	{"/api/briefing/preview", "", 0, "", false},
	{"/api/briefing/start", http.MethodGet, 405, "", false},
	{"/api/briefing/stop", http.MethodGet, 405, "", false},
	{"/api/briefing/geocode", "", 0, "", false},
	{"/api/briefing/pollen-regions", "", 0, "", false},
	{"/api/audio/inputs", "", 0, "", false},
	{"/api/ha/options", "", 0, "", false},
	{"/api/discover", "", 0, "", false},
	{"/api/audio/level", "", 0, "", false},
	{"/api/ha/test", http.MethodGet, 400, "", false},
	{"/api/briefing/check-calendar", http.MethodGet, 400, "", false},
	{"/api/eq/preview", http.MethodGet, 405, "", false},
	{"/api/voice/listen", http.MethodGet, 405, "", false},
	{"/api/voice/allow", http.MethodGet, 405, "", false},
	{"/api/group", "", 0, "", false},
	{"/api/group/create", http.MethodGet, 405, "", true},
	{"/api/group/lead", http.MethodGet, 405, "", false},
	{"/api/group/join", http.MethodGet, 405, "", false},
	{"/api/group/leave", http.MethodGet, 405, "", false},
	{"/api/peers", "", 0, "", true},
	{"/api/peers/add", "", 0, "", true},
	{"/api/peers/delete", "", 0, "", true},
	{"/api/peers/copy", "", 0, "", true},
	{"/api/peers/update", "", 0, "", true},
	{"/api/peers/action", "", 0, "", true},
	{"/api/logs/stream", "", 0, "", false},
	{"/api/logs/names", "", 0, "", false},
	{"/api/tokens", "", 0, "", true},
	{"/api/tokens/delete", "", 0, "", true},
	{"/api/ssh-keys", "", 0, "", true},
	{"/api/ssh-keys/delete", "", 0, "", true},
	{"/api/logs", "", 0, "", false},
	{"/api/wifi/scan", "", 0, "", false},
	{"/api/wifi/roam", http.MethodGet, 405, "", false},
	{"/api/led/test", "", 0, "", false},
	{"/api/events", "", 0, "", false},
	{"/api/outputs", http.MethodDelete, 405, "", false},
	{"/api/outputs/bluetooth", http.MethodGet, 405, "", false},
	{"/api/outputs/test", http.MethodGet, 405, "", false},
	{"/api/services/group", http.MethodGet, 405, "", false},
	{"/api/announce", http.MethodGet, 405, "", false},
	{"/api/sleep", http.MethodGet, 405, "", false},
	{"/api/alarms/skip", http.MethodGet, 405, "", false},
	{"/api/alarms/enable", http.MethodGet, 405, "", false},
	{"/api/alarms/move", http.MethodGet, 405, "", false},
	{"/api/bluetooth/control", http.MethodGet, 405, "", false},
	{"/api/source/control", http.MethodGet, 405, "", false},
	{"/api/source/cover", "", 0, "", false},
	{"/api/sendspin/pairing", http.MethodGet, 405, "", false},
	{"/api/backup", "", 0, "", true},
	{"/api/diag", "", 0, "", true},
	{"/api/restore", "", 0, "", true},
	{"/api/update", "", 0, "", false},
	{"/api/update/install", http.MethodGet, 405, "", false},
	{"/api/update/upload", http.MethodGet, 405, "", false},
	{"/api/update/rollback", http.MethodGet, 405, "", false},
	{"/api/update/dismiss", http.MethodGet, 405, "", false},
	{"/api/update/trust-key", "", 0, "", true},
	{"/api/settings/device", http.MethodGet, 405, "/api/settings/", true},
	{"/api/settings/https", http.MethodGet, 405, "/api/settings/", true},
}

// TestRoutesTable hält jede Adresse samt Methode und Zugriffsschutz fest:
// am Mux registriert (genau diese Adresse, nicht der Dateiserver), ohne
// Anmeldung 401, Leseschlüssel darf nicht schreiben, Zugangsverwaltung nur
// mit Sitzung, falsche Methode abgewiesen.
func TestRoutesTable(t *testing.T) {
	ts := loadTokens(filepath.Join(t.TempDir(), "tokens.json"))
	full, _, _ := ts.Create("voll", "full")
	ro, _, _ := ts.Create("lesen", "read")
	w := &webServer{app: &app{}, login: newLoginState(hashPassword("geheim1")), tokens: ts}
	mux := w.newMux()
	srv := httptest.NewServer(w.routes())
	defer srv.Close()

	do := func(method, path, tok string) int {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader("{}"))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}

	for _, c := range allRoutes {
		want := c.path
		if c.pattern != "" {
			want = c.pattern
		}
		if _, got := mux.Handler(httptest.NewRequest(http.MethodGet, c.path, nil)); got != want {
			t.Errorf("%s: Muster %q statt %q", c.path, got, want)
		}
		if got := do(http.MethodGet, c.path, ""); got != 401 {
			t.Errorf("%s ohne Anmeldung: %d statt 401", c.path, got)
		}
		if got := do(http.MethodPost, c.path, ro); got != 403 {
			t.Errorf("POST %s mit Leseschlüssel: %d statt 403", c.path, got)
		}
		if c.session {
			if got := do(http.MethodGet, c.path, full); got != 403 {
				t.Errorf("%s mit API-Schlüssel: %d statt 403", c.path, got)
			}
			continue
		}
		if c.want == 0 {
			continue
		}
		if got := do(c.method, c.path, full); got != c.want {
			t.Errorf("%s %s: %d statt %d", c.method, c.path, got, c.want)
		}
	}
}
