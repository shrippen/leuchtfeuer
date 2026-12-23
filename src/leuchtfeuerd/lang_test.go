package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// bothLangs: zweisprachig mit je einem Teil; prefix steht in beiden.
func bothLangs(s, prefix string) bool {
	p := strings.Split(s, langSep)
	return len(p) == 2 && strings.HasPrefix(p[0], prefix) && strings.HasPrefix(p[1], prefix) && p[0] != p[1]
}

// Das Protokoll des WLAN-Wächters steht in beiden Sprachen da, jede mit Uhrzeit.
func TestWifiLogBilingual(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // kein wpa_cli, kein ping
	w := newWifiWatch(nil)
	w.RoamTo("aa:bb:cc:dd:ee:ff")
	for range 3 {
		w.check(WifiSettings{DryRun: true})
	}

	log := w.Status().Log
	if len(log) != 2 {
		t.Fatalf("Einträge: %q", log)
	}
	for _, l := range log {
		if len(l) < 9 || !bothLangs(l, l[:9]) {
			t.Errorf("nicht zweisprachig: %q", l)
		}
	}
}

// Kein Dienstname ist nur deutsch.
func TestServiceTitlesBilingual(t *testing.T) {
	german := regexp.MustCompile(`Weboberfläche|Systembus|Wiedergabe|Bluetooth-Agent|Bluetooth-Audio`)
	var files []string
	for _, pat := range []string{"device/leuchtfeuer/services", "targets/*/services", "targets/*/modules/*/services"} {
		f, _ := filepath.Glob("../../" + pat + "/*.sh")
		files = append(files, f...)
	}
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, l := range strings.Split(string(b), "\n") {
			title, ok := strings.CutPrefix(l, "# title: ")
			if !ok || !german.MatchString(title) {
				continue
			}
			if p := strings.Split(title, langSep); len(p) != 2 || german.MatchString(p[1]) {
				t.Errorf("%s: %q", f, title)
			}
		}
	}
}

// Scheitert der Neustart, nennt die Meldung den Dienst.
func TestRestartErrorNamesService(t *testing.T) {
	oldSvc, oldRun := servicesDir, runDir
	servicesDir, runDir = t.TempDir(), t.TempDir()
	defer func() { servicesDir, runDir = oldSvc, oldRun }()
	os.WriteFile(filepath.Join(servicesDir, "x.sh"), []byte("#!/bin/sh\n# title: Wiedergabe / Playback\n"), 0o755)

	err := restartService("x")
	if err == nil {
		t.Fatal("kein Fehler")
	}
	de, en := splitErr(err)
	if !strings.HasPrefix(de, "Wiedergabe") || !strings.HasPrefix(en, "Playback") {
		t.Errorf("de=%q en=%q", de, en)
	}
}

// Sicherung und Diagnose heißen nach der Sprache der Oberfläche; ohne Angabe wie bisher.
func TestBackupNameByLang(t *testing.T) {
	ta := linkApp(t)
	w := &webServer{app: ta.app}
	mux := http.NewServeMux()
	w.backupRoutes(mux)

	for url, want := range map[string]string{
		"/api/backup?lang=en": "leuchtfeuer-backup-",
		"/api/backup?lang=de": "leuchtfeuer-sicherung-",
		"/api/backup":         "leuchtfeuer-sicherung-",
		"/api/diag?lang=en":   "leuchtfeuer-diagnostics-",
		"/api/diag":           "leuchtfeuer-diagnose-",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="`+want) {
			t.Errorf("%s: %s", url, cd)
		}
	}
}

// Die Meldungen während eines Updates sind zweisprachig.
func TestUpdateMsgBilingual(t *testing.T) {
	defer setUpdateMsg(false, "")
	a := &app{}
	if err := a.installPackage(filepath.Join(t.TempDir(), "fehlt"), "x", "x"); err == nil {
		t.Fatal("kein Fehler")
	}
	if !bothLangs(upd.msg, "") {
		t.Errorf("Meldung: %q", upd.msg)
	}
}

// Die Anmeldeseite wählt die Sprache ohne Sitzung: lang.js ist frei abrufbar.
func TestLangScriptPublic(t *testing.T) {
	w := &webServer{login: newLoginState(hashPassword("geheim!"))}
	srv := httptest.NewServer(w.auth(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})))
	defer srv.Close()

	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(srv.URL + "/lang.js")
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("lang.js: %v %v", r.StatusCode, err)
	}
}
