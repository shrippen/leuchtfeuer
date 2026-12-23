package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	haTones       = regexp.MustCompile(`(?s)TONES: Final = \[(.*?)\]`)
	haVoiceStates = regexp.MustCompile(`(?s)VOICE_STATES: Final = \[(.*?)\]`)
	haToneOptions = regexp.MustCompile(`options:\n((?:\s+- \w+\n)+)\s+translation_key: tone\n`)
	webVoiceTable = regexp.MustCompile(`const VSTATE = \{(.*?)\};`)
	webToneTable  = regexp.MustCompile(`const TONE_LABELS = \{(.*?)\};`)
	webTableKey   = regexp.MustCompile(`(\w+): \[`)
)

// Der Fehlertext steht so in der API; er wird aus der Tonliste gebildet.
func TestAnnounceToneError(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 20:00:00")
	err := ta.ann.check(announceReq{Tone: "x"})

	want := "Adresse (http/https) oder Ton (chime, bell, beep) nötig / address (http/https) or tone (chime, bell, beep) needed"
	if err == nil || err.Error() != want {
		t.Fatalf("%v, erwartet %q", err, want)
	}
}

// Die Oberfläche baut ihre Knöpfe aus diesem Feld.
func TestSettingsListTones(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 20:00:00")
	got := (&webServer{app: ta.app}).settings()["announceTones"]

	if !reflect.DeepEqual(got, toneNames()) {
		t.Fatalf("announceTones: %v, erwartet %v", got, toneNames())
	}
}

// block liefert den Inhalt der ersten Klammer von re in einer Datei.
func block(t *testing.T, re *regexp.Regexp, file, text string) string {
	t.Helper()
	m := re.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("%s: %s nicht gefunden", file, re)
	}
	return m[1]
}

// sameNames vergleicht zwei Namenslisten ohne Rücksicht auf die Reihenfolge.
func sameNames(t *testing.T, file string, got, want []string) {
	t.Helper()
	got, want = append([]string{}, got...), append([]string{}, want...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%s: %v, Dienst: %v", file, got, want)
	}
}

// haTexts: strings.json und die Übersetzungen der Home-Assistant-Erweiterung.
func haTexts(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(haDir, "translations", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("keine Übersetzungen gefunden: %v", err)
	}
	out := []string{"strings.json"}
	for _, f := range files {
		out = append(out, filepath.Join("translations", filepath.Base(f)))
	}
	return out
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Fehlt ein Ton in Home Assistant, lehnt es ihn ab oder zeigt ihn ohne Namen.
func TestToneNamesMatchHA(t *testing.T) {
	want := toneNames()

	sameNames(t, "const.py", submatches(haQuoted, block(t, haTones, "const.py", readHA(t, "const.py"))), want)
	sameNames(t, "services.yaml", submatches(haListItem, block(t, haToneOptions, "services.yaml", readHA(t, "services.yaml"))), want)

	for _, f := range haTexts(t) {
		var doc struct {
			Selector struct {
				Tone struct {
					Options map[string]string `json:"options"`
				} `json:"tone"`
			} `json:"selector"`
		}
		if err := json.Unmarshal([]byte(readHA(t, f)), &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		sameNames(t, f, keys(doc.Selector.Tone.Options), want)
	}
}

// Home Assistant verwirft jeden Zustand, den seine Liste nicht kennt.
func TestVoiceStatesMatchHA(t *testing.T) {
	sameNames(t, "const.py", submatches(haQuoted, block(t, haVoiceStates, "const.py", readHA(t, "const.py"))), voiceStates)

	for _, f := range haTexts(t) {
		var doc struct {
			Entity struct {
				Sensor struct {
					VoiceState struct {
						State map[string]string `json:"state"`
					} `json:"voice_state"`
				} `json:"sensor"`
			} `json:"entity"`
		}
		if err := json.Unmarshal([]byte(readHA(t, f)), &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		sameNames(t, f, keys(doc.Entity.Sensor.VoiceState.State), voiceStates)
	}
}

// allTones: die Namen aller eingebauten Töne.
func allTones() []string {
	var out []string
	for _, t := range builtinTones {
		out = append(out, t.name)
	}
	return out
}

// Beschriftungen der Oberfläche: je Ton und je Zustand genau eine.
func TestToneAndVoiceLabelsInWeb(t *testing.T) {
	for _, c := range []struct {
		file string
		re   *regexp.Regexp
		want []string
	}{
		{"web/core.js", webToneTable, allTones()},
		{"web/core.js", webVoiceTable, voiceStates},
	} {
		b, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		sameNames(t, c.file, submatches(webTableKey, block(t, c.re, c.file, string(b))), c.want)
	}
}
