package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Die eingebauten Töne, wie die API sie zeigt: Namen, Reihenfolge, Noten und welche eine Durchsage erlauben.
func TestBuiltinTones(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 20:00:00")
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })

	list, err := json.Marshal(listTones())
	want := `[{"id":"alarm","replaced":false,"seconds":0},{"id":"timer","replaced":false,"seconds":0},` +
		`{"id":"chime","replaced":false,"seconds":0},{"id":"bell","replaced":false,"seconds":0},` +
		`{"id":"beep","replaced":false,"seconds":0}]`
	if err != nil || string(list) != want {
		t.Errorf("Töne: %s %v", list, err)
	}

	got := (&webServer{app: ta.app}).settings()["announceTones"]
	if !reflect.DeepEqual(got, []string{"chime", "bell", "beep"}) {
		t.Errorf("announceTones: %v", got)
	}
}

// Noten je Ton, als WAV-Datei und für die Durchsage.
func TestBuiltinToneNotes(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 20:00:00")
	for _, c := range []struct {
		name     string
		seq      []note
		notes    []note
		announce bool
	}{
		{"alarm", toneAlarm, []note{{880, 180}, {0, 90}, {880, 180}, {0, 90}, {1175, 260}, {0, 900}}, false},
		{"timer", toneTimer, []note{{988, 140}, {0, 80}, {988, 140}, {0, 80}, {988, 140}, {0, 1000}}, false},
		{"chime", toneChime, []note{{784, 160}, {0, 40}, {1047, 300}, {0, 200}}, true},
		{"bell", toneBell, []note{{659, 450}, {0, 60}, {523, 700}, {0, 300}}, true},
		{"beep", toneBeep, []note{{1000, 150}, {0, 100}, {1000, 150}, {0, 200}}, true},
	} {
		if id := toneID(c.seq); id != c.name {
			t.Errorf("%s: Name der Folge %q", c.name, id)
		}

		var raw []byte
		for _, n := range c.notes {
			raw = append(raw, synth(n)...)
		}
		file, b, err := (&soundStore{}).soundSource("tone:"+c.name, true)
		head := pcmData{pcmFormat: pcmFormat{Rate: 48000, Channels: 2, Bits: 16}}.wavHeader(len(raw))
		if err != nil || file != c.name+".wav" || !reflect.DeepEqual(b, append(head, raw...)) {
			t.Errorf("%s: Noten weichen ab (%s %v)", c.name, file, err)
		}

		if err := ta.ann.check(announceReq{Tone: c.name}); (err == nil) != c.announce {
			t.Errorf("%s: Durchsage: %v", c.name, err)
		}
		var want []note
		if c.announce {
			want = c.notes
		}
		if n := toneNotes(c.name); !reflect.DeepEqual(n, want) {
			t.Errorf("%s: toneNotes %v", c.name, n)
		}
	}
}

func TestUnknownTone(t *testing.T) {
	if _, _, err := (&soundStore{}).soundSource("tone:hupe", true); err == nil || validTone("hupe") || toneNotes("hupe") != nil {
		t.Error("unbekannter Ton angenommen")
	}
}
