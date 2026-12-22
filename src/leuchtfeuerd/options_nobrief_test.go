package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Die Einrichtungshilfe braucht kein Briefing: Verbindungstest, Auswahllisten und Kalenderprüfung laufen mit a.brief == nil.
func TestSetupWithoutBriefing(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	srv := haTestServer(t, http.StatusOK)

	if got := ta.haTest(srv.URL, "tok"); !got.OK || got.TTS != 3 {
		t.Errorf("Verbindungstest: %+v", got)
	}

	// der Testserver antwortet auf jede Vorlage mit einer Zahl, also keine Liste
	ta.st.Update(func(s *Settings) { s.HA = HASettings{URL: srv.URL, Token: "tok"} })
	if _, err := ta.haOptions(); err == nil || err.Error() != "Home Assistant: unerwartete Antwort / Home Assistant: unexpected response" {
		t.Errorf("Auswahllisten: %v", err)
	}

	cal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR\n")
	}))
	t.Cleanup(cal.Close)
	if got, err := ta.checkCalendar(cal.URL+"/cal.ics", 0); err != nil || got.Total != 0 {
		t.Errorf("Kalender: %+v %v", got, err)
	}
}
