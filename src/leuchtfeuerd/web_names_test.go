package main

import (
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Die Weboberfläche kennt nur die neutralen Felder device.link und device.linkOK, keine Namen eines Geräts.
func TestWebNamesNoVendor(t *testing.T) {
	vendor := regexp.MustCompile(`audio-ui|[sS]\.wamp\b`)
	err := filepath.WalkDir("web", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "kante" {
				return fs.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if m := vendor.Find(b); m != nil {
			t.Errorf("%s: %q", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Der Messwert mit dem alten Namen bleibt bis 2.0 und gleicht dem neutralen.
func TestLinkMetric(t *testing.T) {
	ta := linkApp(t)
	w := &webServer{app: ta.app}

	for ok, want := range map[bool]string{true: "1", false: "0"} {
		hw.linkOK = func(*app) bool { return ok }
		rec := httptest.NewRecorder()
		w.metrics(rec, httptest.NewRequest("GET", "/metrics", nil))
		for _, name := range []string{"leuchtfeuer_link_connected", "leuchtfeuer_wamp_connected"} {
			if !strings.Contains(rec.Body.String(), "\n"+name+" "+want+"\n") {
				t.Errorf("%s %s fehlt", name, want)
			}
		}
	}
}

// linkApp: Status ohne Gerät; die Verbindung stellt der Test in hw.linkOK ein.
func linkApp(t *testing.T) *testApp {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.sysFn = func() sysStatus { return sysStatus{} }
	ta.clkFn = func() clockStatus { return clockStatus{} }
	ta.wifiFn = func() wifiStatus { return wifiStatus{} }
	ta.btFn = func() btState { return btState{} }
	ta.mqttOK = func() bool { return false }
	ta.svcFn = func() []serviceInfo { return nil }
	old := hw
	t.Cleanup(func() { hw = old })
	return ta
}

// "wamp" bleibt für ältere Clients und gleicht device.linkOK.
func TestStatusLinkFields(t *testing.T) {
	ta := linkApp(t)
	w := &webServer{app: ta.app}

	for _, ok := range []bool{true, false} {
		hw.linkOK = func(*app) bool { return ok }
		if s := w.status(); s.Device.LinkOK != ok || s.WampOK != ok {
			t.Errorf("Verbindung %v: linkOK=%v wamp=%v", ok, s.Device.LinkOK, s.WampOK)
		}
	}
}
