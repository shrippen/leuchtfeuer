package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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

// "wamp" bleibt für ältere Clients und gleicht device.linkOK.
func TestStatusLinkFields(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.sysFn = func() sysStatus { return sysStatus{} }
	ta.clkFn = func() clockStatus { return clockStatus{} }
	ta.wifiFn = func() wifiStatus { return wifiStatus{} }
	ta.btFn = func() btState { return btState{} }
	ta.mqttOK = func() bool { return false }
	ta.svcFn = func() []serviceInfo { return nil }
	w := &webServer{app: ta.app}
	old := hw
	t.Cleanup(func() { hw = old })

	for _, ok := range []bool{true, false} {
		hw.linkOK = func(*app) bool { return ok }
		if s := w.status(); s.Device.LinkOK != ok || s.WampOK != ok {
			t.Errorf("Verbindung %v: linkOK=%v wamp=%v", ok, s.Device.LinkOK, s.WampOK)
		}
	}
}
