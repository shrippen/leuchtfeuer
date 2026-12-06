package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// Die Liste in const.py (Home Assistant) muss der des Dienstes gleichen.
func TestSourceNamesInHA(t *testing.T) {
	b, err := os.ReadFile("../../custom_components/leuchtfeuer/const.py")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)SOURCES: Final = \[(.*?)\]`).FindSubmatch(b)
	if m == nil {
		t.Fatal("SOURCES in const.py nicht gefunden")
	}
	var got []string
	for _, x := range regexp.MustCompile(`"([a-z]+)"`).FindAllSubmatch(m[1], -1) {
		got = append(got, string(x[1]))
	}
	if !reflect.DeepEqual(got, allSourceNames) {
		t.Fatalf("const.py SOURCES: %v, erwartet %v", got, allSourceNames)
	}
}

// Jede Quelle braucht eine Beschriftung in core.js.
func TestSourceLabelsInWeb(t *testing.T) {
	b, err := os.ReadFile("web/core.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const SRC = \{(.*?)\};`).FindSubmatch(b)
	if m == nil {
		t.Fatal("SRC in core.js nicht gefunden")
	}
	labels := map[string]bool{}
	for _, x := range regexp.MustCompile(`(?:^|[,{ ])([a-z]+):`).FindAllSubmatch(m[1], -1) {
		labels[string(x[1])] = true
	}
	for _, n := range allSourceNames {
		if !labels[n] {
			t.Errorf("core.js SRC ohne Beschriftung für %q", n)
		}
	}
}

// Die Zustände von active_source in strings.json und den Übersetzungen nennen jede Quelle.
func TestSourceStatesInHA(t *testing.T) {
	dir := "../../custom_components/leuchtfeuer/"
	files, err := filepath.Glob(dir + "translations/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("keine Übersetzungen gefunden: %v", err)
	}
	files = append(files, dir+"strings.json")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Entity struct {
				Sensor struct {
					ActiveSource struct {
						State map[string]string `json:"state"`
					} `json:"active_source"`
				} `json:"sensor"`
			} `json:"entity"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, n := range allSourceNames {
			if doc.Entity.Sensor.ActiveSource.State[n] == "" {
				t.Errorf("%s: active_source ohne Zustand %q", f, n)
			}
		}
	}
}

// Briefing und Raumeinmessung erscheinen wie Empfänger in "was spielt gerade" und in den Messwerten.
func TestBriefingListedAndMetered(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 20:00:00")
	ta.src.Update("briefing", "playing", nil)

	found := false
	for _, s := range ta.src.List() {
		found = found || s.Name == "briefing"
	}
	if !found {
		t.Fatalf("briefing fehlt in List(): %+v", ta.src.List())
	}

	// Statusquellen wie in TestMetricsFormat, damit writeMetrics ohne Gerät läuft
	ta.sysFn = func() sysStatus { return sysStatus{} }
	ta.svcFn = func() []serviceInfo { return nil }
	ta.clkFn = func() clockStatus { return clockStatus{} }
	ta.wifiFn = func() wifiStatus { return wifiStatus{} }
	ta.btFn = func() btState { return btState{} }
	ta.mqttOK = func() bool { return false }
	ta.logs = newLogHub(nil)
	var out strings.Builder
	(&webServer{app: ta.app}).writeMetrics(&out)
	want := `leuchtfeuer_source_playing{source="briefing"} 1`
	if !strings.Contains(out.String(), want) {
		t.Fatalf("Messwert %q fehlt", want)
	}
}
