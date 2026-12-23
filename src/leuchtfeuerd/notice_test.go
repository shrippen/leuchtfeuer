package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"1.0.10", "v1.0.9", true},
		{"1.1", "v1.0.9", true},
		{"1.0.4", "v1.0.4", false},
		{"1.0.0", "v1", false},
		{"1.0.3", "v1.0.4", false},
		{"1.0.5-rc1", "v1.0.4", true},
		{"1.0.5", "v1.0.4-3-gabc", false},
		{"1.0.5", "v1.0.4-dirty", false},
		{"1.0.5", "dev", false},
		{"1.0.5", "77e4cdb", false},
		{"", "v1.0.4", false},
	} {
		if got := newerVersion(c.latest, c.current); got != c.want {
			t.Errorf("newerVersion(%q, %q) = %v", c.latest, c.current, got)
		}
	}
}

// testNotice: Hinweis gegen einen lokalen Server, der body liefert und die Abrufe zählt.
type testNotice struct {
	*updateNotice
	body  string
	calls int
	now   time.Time
	off   bool
}

func newTestNotice(t *testing.T, body string) *testNotice {
	tn := &testNotice{body: body, now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		tn.calls++
		if r.URL.RawQuery != "" || len(r.Cookies()) > 0 {
			t.Errorf("Abfrage mit Parametern oder Cookie: %s", r.URL)
		}
		rw.Write([]byte(tn.body))
	}))
	t.Cleanup(srv.Close)
	tn.updateNotice = &updateNotice{
		path: filepath.Join(t.TempDir(), noticeFile), source: srv.URL, current: "v1.0.9", client: srv.Client(),
		clock: func() time.Time { return tn.now }, off: func() bool { return tn.off },
	}
	return tn
}

func versionsBody(version, url string) string {
	return `{"format":1,"projects":{"leuchtfeuer":{"version":"` + version + `","url":"` + url + `"}}}`
}

func TestNoticeOncePerDayAndDismiss(t *testing.T) {
	n := newTestNotice(t, versionsBody("1.0.10", "https://example.com/v1.0.10"))
	n.check()
	n.check()
	if v, u := n.Hint(); v != "1.0.10" || u != "https://example.com/v1.0.10" || n.calls != 1 {
		t.Fatalf("%q %q, %d Abrufe", v, u, n.calls)
	}
	if err := n.Dismiss(); err != nil {
		t.Fatal(err)
	}
	if v, _ := n.Hint(); v != "" {
		t.Fatal("ausgeblendeter Hinweis bleibt: " + v)
	}
	n.body = versionsBody("1.1.0", "https://example.com/v1.1.0")
	n.now = n.now.Add(noticeInterval)
	n.check()
	if v, _ := n.Hint(); v != "1.1.0" || n.calls != 2 {
		t.Fatalf("neue Version: %q, %d Abrufe", v, n.calls)
	}
}

func TestNoticeIgnoresBadAnswers(t *testing.T) {
	for name, body := range map[string]string{
		"Format 2":     `{"format":2,"projects":{"leuchtfeuer":{"version":"2.0","url":"https://example.com"}}}`,
		"http-Link":    versionsBody("2.0", "http://example.com"),
		"javascript":   versionsBody("2.0", "javascript:alert(1)"),
		"kein JSON":    "<html>",
		"ohne Projekt": `{"format":1,"projects":{}}`,
	} {
		n := newTestNotice(t, body)
		n.check()
		n.check()
		if v, _ := n.Hint(); v != "" || n.calls != 1 {
			t.Errorf("%s: %q, %d Abrufe", name, v, n.calls)
		}
	}
}

func TestNoticeOff(t *testing.T) {
	n := newTestNotice(t, versionsBody("2.0", "https://example.com"))
	n.off = true
	n.check()
	if n.calls != 0 {
		t.Fatal("trotz Abschaltung abgerufen")
	}
	n.off = false
	n.check()
	n.off = true
	if v, _ := n.Hint(); v != "" {
		t.Fatal("trotz Abschaltung gezeigt")
	}
}

func TestNoticeSwitches(t *testing.T) {
	ta := newTestApp(t, "2026-12-01 12:00:00")
	off := newAppNotice(ta.app).off
	if off() {
		t.Fatal("Vorgabe ist an")
	}
	t.Setenv("LEUCHTFEUER_UPDATE_CHECK", "0")
	if !off() {
		t.Fatal("Umgebungsvariable wirkt nicht")
	}
	os.Unsetenv("LEUCHTFEUER_UPDATE_CHECK")
	ta.cfg.Set(map[string]string{"LEUCHTFEUER_UPDATE_CHECK": "0"})
	if !off() {
		t.Fatal("config wirkt nicht")
	}
	ta.cfg.Delete("LEUCHTFEUER_UPDATE_CHECK")
	ta.st.Update(func(s *Settings) { s.Update.NoCheck = true })
	if !off() {
		t.Fatal("Einstellung wirkt nicht")
	}
}
