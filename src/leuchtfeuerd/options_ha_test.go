package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// haTestServer: Home Assistant mit /api/config und /api/template (Token "tok").
func haTestServer(t *testing.T, templateStatus int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("/api/config", auth(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"version":"2026.1.2"}`)
	}))
	mux.HandleFunc("/api/template", auth(func(w http.ResponseWriter, r *http.Request) {
		if templateStatus != http.StatusOK {
			w.WriteHeader(templateStatus)
			io.WriteString(w, `{"message":"nope"}`)
			return
		}
		io.WriteString(w, "3\n")
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestHATest(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.brief = newBriefing(ta.app)
	srv := haTestServer(t, http.StatusOK)

	// gespeicherte Werte, Adresse mit Schrägstrich am Ende
	ta.st.Update(func(s *Settings) { s.HA = HASettings{URL: srv.URL + "/", Token: "tok"} })
	got := ta.haTest("", "")
	if !got.OK || got.Version != "2026.1.2" || !got.Admin || got.TTS != 3 || got.Message != "" {
		t.Errorf("gespeichert: %+v", got)
	}

	// Eingaben ersetzen die gespeicherten Werte (mit Leerzeichen drumherum)
	ta.st.Update(func(s *Settings) { s.HA = HASettings{} })
	got = ta.haTest(" "+srv.URL+" ", " tok ")
	if !got.OK || got.TTS != 3 {
		t.Errorf("Eingabe: %+v", got)
	}

	// falsches Token
	got = ta.haTest(srv.URL, "falsch")
	if got.OK || got.Message != "Home Assistant /api/config: 401 Unauthorized" {
		t.Errorf("Token: %+v", got)
	}

	// fehlende Angaben
	got = ta.haTest("", "")
	if got.OK || got.Message != "Adresse und Token nötig / address and token needed" {
		t.Errorf("leer: %+v", got)
	}

	// nicht erreichbar
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	got = ta.haTest(deadURL, "tok")
	if got.OK || got.Message == "" {
		t.Errorf("nicht erreichbar: %+v", got)
	}
}

func TestHATestNoAdmin(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.brief = newBriefing(ta.app)
	srv := haTestServer(t, http.StatusForbidden)

	got := ta.haTest(srv.URL, "tok")
	if !got.OK || got.Admin || got.Version != "2026.1.2" {
		t.Errorf("ohne Administrator: %+v", got)
	}
	if !strings.HasPrefix(got.Message, "Home Assistant /api/template: 403") || !strings.HasSuffix(got.Message, "nope") {
		t.Errorf("Hinweis: %q", got.Message)
	}
}

func TestCheckCalendar(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.brief = newBriefing(ta.app)

	// Zeitzone fest auf UTC: sonst zählt checkCalendar in Europe/Berlin (Vorgabe), und zwischen 22/23 und 24 Uhr UTC
	// wäre dort schon morgen
	ta.st.Update(func(s *Settings) { s.Timezone = "UTC" })

	// vier Termine heute, einer morgen
	day := time.Now().UTC()
	ics := "BEGIN:VCALENDAR\nVERSION:2.0\n"
	for i, d := range []time.Time{day, day, day, day, day.AddDate(0, 0, 1)} {
		ics += fmt.Sprintf("BEGIN:VEVENT\nUID:e%d\nDTSTART:%s\nDTEND:%s\nSUMMARY:T%d\nEND:VEVENT\n",
			i, d.Format("20060102")+"T120000Z", d.Format("20060102")+"T130000Z", i)
	}
	ics += "END:VCALENDAR\n"

	mux := http.NewServeMux()
	mux.HandleFunc("/cal.ics", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, ics) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	got, err := ta.checkCalendar(" "+srv.URL+"/cal.ics ", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 5 || got.Day != 4 || len(got.Next) != 3 {
		t.Errorf("heute: %+v", got)
	}
	got, err = ta.checkCalendar(srv.URL+"/cal.ics", 1)
	if err != nil || got.Total != 5 || got.Day != 1 || len(got.Next) != 1 || got.Next[0] != "T4" {
		t.Errorf("morgen: %+v %v", got, err)
	}

}

func TestCheckCalendarErrors(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.brief = newBriefing(ta.app)
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)

	// webcal:// wird zu https://; der Testserver spricht kein TLS, also Fehler beim Abruf, nicht bei der Adresse
	if _, err := ta.checkCalendar("webcal://"+strings.TrimPrefix(srv.URL, "http://")+"/cal.ics", 0); err == nil {
		t.Error("webcal gegen http-Server: Fehler erwartet")
	}

	// keine Adresse
	if _, err := ta.checkCalendar("ftp://x/cal.ics", 0); err == nil || err.Error() != "keine http(s)-Adresse / not an http(s) address" {
		t.Errorf("keine Adresse: %v", err)
	}

	// Abruf schlägt fehl (404)
	_, err := ta.checkCalendar(srv.URL+"/fehlt.ics", 0)
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404: %v", err)
	}
}
