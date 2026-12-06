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
}

var allRoutes = []routeCase{
	{"/api/status", "", 0, ""},
	{"/api/settings", "", 0, ""},
	{"/api/settings/volume", http.MethodGet, 405, "/api/settings/"},
	{"/api/volume", http.MethodGet, 405, ""},
	{"/api/mute", http.MethodGet, 405, ""},
	{"/api/radio/play", http.MethodGet, 405, ""},
	{"/api/radio/url", http.MethodGet, 405, ""},
	{"/api/radio/stop", http.MethodGet, 405, ""},
	{"/api/alarm/stop", http.MethodGet, 405, ""},
	{"/api/alarm/snooze", http.MethodGet, 405, ""},
	{"/api/timers", http.MethodGet, 405, ""},
	{"/api/timers/cancel", http.MethodGet, 405, ""},
	{"/api/action", http.MethodGet, 405, ""},
	{"/api/bluetooth/pairing", http.MethodGet, 405, ""},
	{"/api/services/restart", http.MethodGet, 405, ""},
	{"/metrics", "", 0, ""},
	{"/api/radio/search", "", 0, ""},
	{"/api/sounds", "", 0, ""},
	{"/api/sounds/upload", http.MethodGet, 405, ""},
	{"/api/sounds/reset", http.MethodGet, 405, ""},
	{"/api/sounds/play", http.MethodGet, 405, ""},
	{"/api/sounds/file", "", 0, ""},
	{"/api/measure/start", http.MethodGet, 405, ""},
	{"/api/measure/stop", http.MethodGet, 405, ""},
	{"/api/briefing/preview", "", 0, ""},
	{"/api/briefing/start", http.MethodGet, 405, ""},
	{"/api/briefing/stop", http.MethodGet, 405, ""},
	{"/api/briefing/geocode", "", 0, ""},
	{"/api/briefing/pollen-regions", "", 0, ""},
	{"/api/audio/inputs", "", 0, ""},
	{"/api/ha/options", "", 0, ""},
	{"/api/discover", "", 0, ""},
	{"/api/audio/level", "", 0, ""},
	{"/api/ha/test", http.MethodGet, 400, ""},
	{"/api/briefing/check-calendar", http.MethodGet, 400, ""},
	{"/api/eq/preview", http.MethodGet, 405, ""},
	{"/api/voice/listen", http.MethodGet, 405, ""},
	{"/api/peers", "", 0, ""},
	{"/api/peers/add", "", 0, ""},
	{"/api/peers/delete", "", 0, ""},
	{"/api/peers/copy", "", 0, ""},
	{"/api/peers/update", "", 0, ""},
	{"/api/peers/action", "", 0, ""},
	{"/api/logs/stream", "", 0, ""},
	{"/api/logs/names", "", 0, ""},
	{"/api/tokens", "", 0, ""},
	{"/api/tokens/delete", "", 0, ""},
	{"/api/ssh-keys", "", 0, ""},
	{"/api/ssh-keys/delete", "", 0, ""},
	{"/api/logs", "", 0, ""},
	{"/api/wifi/scan", "", 0, ""},
	{"/api/wifi/roam", http.MethodGet, 405, ""},
	{"/api/led/test", "", 0, ""},
	{"/api/events", "", 0, ""},
	{"/api/outputs", http.MethodDelete, 405, ""},
	{"/api/outputs/bluetooth", http.MethodGet, 405, ""},
	{"/api/services/group", http.MethodGet, 405, ""},
	{"/api/announce", http.MethodGet, 405, ""},
	{"/api/sleep", http.MethodGet, 405, ""},
	{"/api/alarms/skip", http.MethodGet, 405, ""},
	{"/api/bluetooth/control", http.MethodGet, 405, ""},
	{"/api/backup", "", 0, ""},
	{"/api/diag", "", 0, ""},
	{"/api/restore", "", 0, ""},
	{"/api/update", "", 0, ""},
	{"/api/update/install", http.MethodGet, 405, ""},
	{"/api/update/upload", http.MethodGet, 405, ""},
	{"/api/update/rollback", http.MethodGet, 405, ""},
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
		if sessionOnly(c.path) {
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
