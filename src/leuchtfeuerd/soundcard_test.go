package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const piCards = ` 0 [Headphones     ]: bcm2835_headpho - bcm2835 Headphones
                      bcm2835 Headphones
 1 [vc4hdmi0       ]: vc4-hdmi - vc4-hdmi-0
                      vc4-hdmi-0
 2 [Device         ]: USB-Audio - USB Audio Device
                      C-Media Electronics Inc.
 3 [sndrpihifiberry]: RPi-simple - snd_rpi_hifiberry_dac
                      snd_rpi_hifiberry_dac
 4 [Microphone     ]: USB-Audio - USB Microphone
                      USB Microphone
`

// Karte 2 spielt erst auf Gerät 1; Karte 4 nimmt nur auf.
const piPCM = `00-00: bcm2835 Headphones : bcm2835 Headphones : playback 8
01-00: MAI PCM i2s-hifi-0 : MAI PCM i2s-hifi-0 : playback 1
02-00: USB Audio : USB Audio : capture 1
02-01: USB Audio : USB Audio : playback 1 : capture 1
03-00: HifiBerry DAC HiFi pcm5102a-hifi-0 : HifiBerry DAC HiFi pcm5102a-hifi-0 : playback 1
04-00: USB Audio : USB Audio : capture 1
`

// newCardApp: Zielgerät generic mit den Karten eines Pi.
func newCardApp(t *testing.T) *testApp {
	t.Helper()
	old, oldRun := hw, runDir
	hw, runDir = targets["generic"], t.TempDir()
	t.Cleanup(func() { hw, runDir = old, oldRun })
	ta := newTestApp(t, "2026-10-05 07:00:00")
	fakeProc(t, ta.out, piCards, piPCM)
	return ta
}

func TestSoundCardList(t *testing.T) {
	ta := newCardApp(t)
	var got []string
	for _, o := range ta.out.List().Outputs[1:] {
		got = append(got, o.ID+"="+o.Type)
	}
	want := "card:Headphones=headphones card:vc4hdmi0=hdmi card:Device=usb card:sndrpihifiberry=hat"
	if strings.Join(got, " ") != want {
		t.Fatalf("Karten: %v", got)
	}
	// ohne Soundkarten-Hilfe (Invoke) keine Erklärungen
	hw = targets["invoke"]
	if o := ta.out.List().Outputs[1]; o.Type != "" {
		t.Fatalf("Invoke: %+v", o)
	}
}

func TestSoundCardStoredByID(t *testing.T) {
	ta := newCardApp(t)
	conf := filepath.Join(t.TempDir(), "output.conf")
	ta.out.confFile = func() string { return conf }
	// die Nummer (ältere API-Aufrufe) wird als ID gespeichert, das Gerät der Karte steht in output.conf
	if err := ta.out.Set("card:2"); err != nil {
		t.Fatal(err)
	}
	if id := ta.st.Snapshot().Output.ID; id != "card:Device" {
		t.Fatalf("gespeichert: %q", id)
	}
	if b, _ := os.ReadFile(conf); !strings.Contains(string(b), `"hw:Device,1"`) {
		t.Fatalf("output.conf: %s", b)
	}
	if err := ta.out.Set("card:Microphone"); err == nil {
		t.Fatal("Mikrofon als Ausgabe angenommen")
	}
	// abgezogen: bleibt gewählt und sichtbar
	fakeProc(t, ta.out, "", "")
	if s := ta.out.Status(); s.ID != "card:Device" || s.OK || s.Name != "USB Audio Device" {
		t.Fatalf("Status: %+v", s)
	}
}

func TestSoundCardMigration(t *testing.T) {
	ta := newCardApp(t)
	conf := filepath.Join(t.TempDir(), "output.conf")
	ta.out.confFile = func() string { return conf }
	ta.st.Update(func(s *Settings) { s.Output.ID = "card:3" })
	ta.out.ensureConf()
	if id := ta.st.Snapshot().Output.ID; id != "card:sndrpihifiberry" {
		t.Fatalf("nicht auf die ID umgestellt: %q", id)
	}
	// Unsinn aus einer fremden Sicherung landet nicht in der ALSA-Konfiguration
	ta.st.Update(func(s *Settings) { s.Output.ID = "card:x\" }\nevil" })
	ta.out.ensureConf()
	if b, _ := os.ReadFile(conf); strings.Contains(string(b), "evil") {
		t.Fatalf("output.conf: %s", b)
	}
}

func TestSoundCardTone(t *testing.T) {
	ta := newCardApp(t)
	var dev, conf, stderr string
	var fail error
	ta.out.play = func(d string, env []string, pcm []byte) (string, error) {
		dev, conf = d, ""
		if len(env) == 1 {
			b, _ := os.ReadFile(env[0][strings.LastIndex(env[0], ":")+1:])
			conf = string(b)
		}
		if len(pcm) == 0 {
			t.Error("kein Ton")
		}
		return stderr, fail
	}
	// Standard ist ALSA_CARD 0: die Karte hält die Tonkette, der Test geht durch sie
	if p, err := ta.out.Test("card:Headphones"); err != nil || p != "" || dev != "leuchtfeuer_sink" {
		t.Fatalf("laufende Karte: %q %v über %s", p, err, dev)
	}
	if p, err := ta.out.Test("card:Device"); err != nil || p != "" || dev != testPCM || !strings.Contains(conf, `"hw:Device,1"`) {
		t.Fatalf("andere Karte: %q %v über %s: %s", p, err, dev, conf)
	}
	// ein Sound-Server hält die Karte bei ALSA_OUTPUT: nicht durch die Tonkette testen
	ta.cfg.Set(map[string]string{"ALSA_OUTPUT": "pipewire"})
	stderr, fail = "aplay: main:831: audio open error: Device or resource busy", errors.New("exit 1")
	if p, err := ta.out.Test("card:Headphones"); err != nil || p != toneServer || dev != testPCM {
		t.Fatalf("belegt: %q %v über %s", p, err, dev)
	}
	stderr = "aplay: main:831: audio open error: No such file or directory"
	if p, _ := ta.out.Test("card:Device"); p != toneFailed {
		t.Fatalf("Fehler: %q", p)
	}
}

func TestSoundCardToneRejects(t *testing.T) {
	ta := newCardApp(t)
	ta.out.play = func(string, []string, []byte) (string, error) { t.Error("gespielt"); return "", nil }
	for _, bad := range []string{"", "default", "Headphones", "card:Microphone", "card:nix", "card:Headphones;reboot"} {
		if _, err := ta.out.Test(bad); err == nil {
			t.Errorf("%q angenommen", bad)
		}
	}
	hw = targets["invoke"]
	if _, err := ta.out.Test("card:Headphones"); err == nil {
		t.Error("Invoke hat keinen Testton")
	}
}

// Fehlt die gewählte Karte beim Start, bleibt ihre Definition samt Gerät stehen.
func TestSoundCardMissingAtStart(t *testing.T) {
	ta := newCardApp(t)
	conf := filepath.Join(t.TempDir(), "output.conf")
	ta.out.confFile = func() string { return conf }
	if err := ta.out.Set("card:Device"); err != nil {
		t.Fatal(err)
	}
	fakeProc(t, ta.out, "", "")
	ta.out.ensureConf()
	if b, _ := os.ReadFile(conf); !strings.Contains(string(b), `"hw:Device,1"`) {
		t.Fatalf("output.conf: %s", b)
	}
	// ohne passende Definition (z. B. vom Hook leer angelegt) wird sie geschrieben
	os.WriteFile(conf, nil, 0o644)
	ta.out.ensureConf()
	if b, _ := os.ReadFile(conf); !strings.Contains(string(b), `"hw:Device,0"`) {
		t.Fatalf("leere output.conf: %s", b)
	}
}

// Eine Adresse aus einer fremden Sicherung landet nicht in der ALSA-Konfiguration.
func TestOutputConfBadAddress(t *testing.T) {
	ta := newCardApp(t)
	conf := filepath.Join(t.TempDir(), "output.conf")
	ta.out.confFile = func() string { return conf }
	ta.st.Update(func(s *Settings) { s.Output.ID = "bt:x\" }\nevil" })
	ta.out.ensureConf()
	if b, _ := os.ReadFile(conf); strings.Contains(strings.ToLower(string(b)), "evil") {
		t.Fatalf("output.conf: %s", b)
	}
}

// Mit ALSA_OUTPUT gehört eine belegte Karte dem Sound-Server: anderer Rat als ohne.
func TestSoundCardToneServer(t *testing.T) {
	ta := newCardApp(t)
	ta.out.play = func(string, []string, []byte) (string, error) {
		return "audio open error: Device or resource busy", errors.New("exit 1")
	}
	if p, err := ta.out.Test("card:Headphones"); err != nil || p != toneBusy {
		t.Fatalf("ohne ALSA_OUTPUT: %q %v", p, err)
	}
	ta.cfg.Set(map[string]string{"ALSA_OUTPUT": "pipewire"})
	if p, err := ta.out.Test("card:Headphones"); err != nil || p != "server" {
		t.Fatalf("Problem: %q %v", p, err)
	}
}

// Fehlt eine der Systemdateien: keine Ausgaben; die Mikrofone nehmen ohne cards den Namen aus pcm.
func TestSoundFilesMissing(t *testing.T) {
	for _, missing := range []string{"cards", "pcm"} {
		ta := newCardApp(t)
		os.Remove(filepath.Join(ta.out.procDir, missing))
		if c := ta.out.soundCards(); len(c) != 0 {
			t.Errorf("ohne %s: Ausgaben %+v", missing, c)
		}
		in := audioInputs(ta.out.procDir)
		if missing == "pcm" && len(in) != 1 {
			t.Errorf("ohne pcm: Mikrofone %+v", in)
		}
		if missing == "cards" && (len(in) != 4 || in[1].ID != "plughw:2,0" || in[1].Name != "USB Audio") {
			t.Errorf("ohne cards: Mikrofone %+v", in)
		}
	}
}
