package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitPassword(t *testing.T) {
	old := hashPassword("vorhanden-123")
	cases := []struct {
		name      string
		cfg       map[string]string
		pw        string // gilt danach; "": keines, die Anmeldung bleibt zu
		keepsHash bool
	}{
		{"hash present", map[string]string{"WEB_PASSWORD_HASH": old}, "vorhanden-123", true},
		{"hash and plain", map[string]string{"WEB_PASSWORD_HASH": old, "WEB_PASSWORD": "klartext-123"}, "vorhanden-123", true},
		{"plain converted", map[string]string{"WEB_PASSWORD": "klartext-123"}, "klartext-123", false},
		{"plain too short", map[string]string{"WEB_PASSWORD": "kurz"}, "", false},
		{"none", nil, "", false},
	}
	for _, c := range cases {
		cfg := &shellConfig{path: filepath.Join(t.TempDir(), "config")}
		cfg.Set(c.cfg)

		hash := initPassword(cfg)

		if verifyPassword(c.pw, hash) != (c.pw != "") || cfg.Get("WEB_PASSWORD_HASH", "") != hash || cfg.Get("WEB_PASSWORD", "") != "" {
			t.Errorf("%s: hash=%q config: hash=%q plain=%q", c.name, hash, cfg.Get("WEB_PASSWORD_HASH", ""), cfg.Get("WEB_PASSWORD", ""))
		}
		if c.keepsHash && hash != old {
			t.Errorf("%s: Hash ersetzt", c.name)
		}
	}
}

// Ohne Passwort kommt niemand herein, auch nicht mit leerer Eingabe, und die Anmeldung sagt warum.
func TestLoginWithoutPassword(t *testing.T) {
	oldHW, oldDir := hw, dataDir
	defer func() { hw, dataDir = oldHW, oldDir }()
	dataDir = "/srv/lf"
	for id, want := range map[string]string{"generic": "sudo sh /srv/lf/setup.sh --dir /srv/lf --password", "invoke": "scripts/set-web-password.sh"} {
		selectTarget(id)
		checkLocked(t, want)
	}
}

func checkLocked(t *testing.T, want string) {
	t.Helper()
	l := newLoginState("")
	for _, body := range []string{`{"password":""}`, `{}`, `{"password":"geheim1"}`} {
		rw := httptest.NewRecorder()
		l.login(rw, httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(body)))
		if rw.Code != http.StatusForbidden || !strings.Contains(rw.Body.String(), want) || len(rw.Result().Cookies()) != 0 {
			t.Errorf("%s: %d %s", body, rw.Code, rw.Body)
		}
	}
	if len(l.fails) != 0 { // sonst hieße es bald „zu viele Versuche“ statt, wie man ein Passwort setzt
		t.Error("ohne Passwort zählen Versuche für die Sperre")
	}
}

// Bis 1.0.4 stand das erzeugte Passwort im Protokoll; es darf das Gerät von dort nicht verlassen.
func TestLogHidesOldPassword(t *testing.T) {
	const line = "Weboberfläche: kein Passwort gesetzt, einmalig erzeugt: 0123456789abcdef (ändern: scripts/set-web-password.sh)\n"
	old := logDir
	logDir = t.TempDir()
	defer func() { logDir = old }()
	path := filepath.Join(logDir, "leuchtfeuerd.log")

	// auch wenn der gelesene Teil mitten im Passwort beginnt
	for _, fill := range []int{0, maxLogTail - len("89abcdef (ändern: scripts/set-web-password.sh)\n")} {
		if err := os.WriteFile(path, []byte(line+strings.Repeat("x", fill)), 0o600); err != nil {
			t.Fatal(err)
		}
		b, err := readLog(path)
		if err != nil || bytes.Contains(b, []byte("89abcdef")) {
			t.Errorf("Füllung %d: %v, Passwort lesbar", fill, err)
		}
	}

	h := newLogHub(nil)
	h.publish(logLine{Service: "leuchtfeuerd", Text: line})
	if got := h.Recent("", 1)[0].Text; strings.Contains(got, "0123456789abcdef") {
		t.Errorf("Live-Ansicht: %s", got)
	}
}
