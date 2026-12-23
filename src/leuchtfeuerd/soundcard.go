package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Soundkarten der Hardware: Liste aus /proc/asound und kurzer Testton über genau eine Karte. Gewählt und gespeichert
// wird die Karte als "card:<ID>" (output.go): die ALSA-ID (z. B. "Headphones") bleibt, die Nummer wechselt beim Neustart.

type soundCard struct {
	Num    int
	ID     string // ALSA-ID, z. B. "vc4hdmi0"
	Driver string // z. B. "USB-Audio"
	Name   string
	Dev    int // erstes Wiedergabegerät der Karte
}

var (
	cardRefRe = regexp.MustCompile(`^\w+$`) // ALSA-ID oder Nummer
	cardRe    = regexp.MustCompile(`^\s*(\d+)\s+\[(\w+)\s*\]:\s*(.*)$`)
	// /proc/asound/pcm, z. B. "01-00: USB Audio : USB Audio : playback 1 : capture 1"
	playbackRe = regexp.MustCompile(`^(\d+)-(\d+):.*:\s*playback \d+`)
)

// procMatches liest /proc/asound/<file> (cards oder pcm) und gibt die Gruppen der passenden Zeilen; ohne Datei nichts.
func procMatches(procDir, file string, re *regexp.Regexp) [][]string {
	b, err := os.ReadFile(filepath.Join(procDir, file))
	if err != nil {
		return nil
	}
	var out [][]string
	for _, l := range strings.Split(string(b), "\n") {
		if g := re.FindStringSubmatch(l); g != nil {
			out = append(out, g)
		}
	}
	return out
}

// playbackDevs: Kartennummer -> erstes Gerät, das wiedergeben kann.
func (m *outputMgr) playbackDevs() map[int]int {
	out := map[int]int{}
	for _, g := range procMatches(m.procDir, "pcm", playbackRe) {
		card, _ := strconv.Atoi(g[1])
		dev, _ := strconv.Atoi(g[2])
		if _, ok := out[card]; !ok {
			out[card] = dev
		}
	}
	return out
}

// soundCards liest die Soundkarten mit Wiedergabe (reine Mikrofone fehlen).
func (m *outputMgr) soundCards() []soundCard {
	devs := m.playbackDevs()
	var out []soundCard
	for _, g := range procMatches(m.procDir, "cards", cardRe) {
		num, _ := strconv.Atoi(g[1])
		dev, ok := devs[num]
		if !ok {
			continue
		}
		// Rest der Zeile: "<Treiber> - <Name>"
		driver, name, _ := strings.Cut(g[3], " - ")
		if name = strings.TrimSpace(name); name == "" {
			name = g[2]
		}
		out = append(out, soundCard{Num: num, ID: g[2], Driver: strings.TrimSpace(driver), Name: name, Dev: dev})
	}
	return out
}

// findCard sucht nach ID; eine reine Zahl ist die Nummer (ältere Einstellungen und API-Aufrufe "card:1").
func (m *outputMgr) findCard(ref string) (soundCard, bool) {
	num, err := strconv.Atoi(ref)
	for _, c := range m.soundCards() {
		if c.ID == ref || (err == nil && c.Num == num) {
			return c, true
		}
	}
	return soundCard{}, false
}

// Art der Karte, damit die Oberfläche sie erklären kann ("" = unbekannt).
const (
	cardHeadphones = "headphones"
	cardHDMI       = "hdmi"
	cardUSB        = "usb"
	cardHAT        = "hat"
)

func cardType(c soundCard) string {
	id := strings.ToLower(c.ID)
	switch {
	case c.ID == "Headphones":
		return cardHeadphones
	case strings.HasPrefix(id, "vc4hdmi"):
		return cardHDMI
	case c.Driver == "USB-Audio":
		return cardUSB
	// Aufsteckplatinen: HiFiBerry, IQaudIO und andere I2S-Karten
	case c.Driver == "RPi-simple" || strings.HasPrefix(id, "sndrpi") || strings.Contains(id, "hifiberry") || strings.Contains(id, "iqaudio"):
		return cardHAT
	}
	return ""
}

// ---- Testton ----

// Ergebnis eines Testtons; "" = gespielt.
const (
	toneBusy   = "busy"   // ein anderes Programm (PipeWire, PulseAudio) hält die Karte
	toneServer = "server" // belegt bei gesetztem ALSA_OUTPUT: die Karte gehört dem Sound-Server
	toneFailed = "failed" // Grund steht im Protokoll
)

const (
	testPCM     = "leuchtfeuer_test"
	testIPCKey  = 4732 // eigener Speicher für den dmix des Tests (4729 Ziel, 4731 gewählte Ausgabe)
	testAtten   = 4    // Amplitude geteilt: der Test läuft am Lautstärkeregler vorbei (-12 dB)
	testTimeout = 8 * time.Second
	alsaBase    = "/usr/share/alsa/alsa.conf"
)

// Test spielt einen kurzen Ton über die Karte "card:<ID>" und sagt, warum es nicht ging.
func (m *outputMgr) Test(id string) (string, error) {
	if !hw.soundCards {
		return "", errText("auf diesem Gerät nicht verfügbar", "not available on this device")
	}
	ref, isCard := strings.CutPrefix(id, "card:")
	c, ok := m.findCard(ref)
	if !isCard || !ok {
		return "", errText("Soundkarte nicht gefunden", "sound card not found")
	}
	m.testMu.Lock()
	defer m.testMu.Unlock()
	dev, env, err := m.testDevice(c)
	if err != nil {
		return "", err
	}
	out, err := m.play(dev, env, testTone())
	busy := strings.Contains(out, "Device or resource busy")
	switch {
	case err == nil:
		return "", nil
	case busy && m.a.cfg.Get("ALSA_OUTPUT", "") != "":
		return toneServer, nil
	case busy:
		return toneBusy, nil
	}
	log.Printf("Testton %s: %v: %s", c.ID, err, strings.TrimSpace(out))
	return toneFailed, nil
}

// testDevice: worüber der Test spielt. Die Karte der laufenden Ausgabe hält die Tonkette selbst, dort geht es durch
// sie; jede andere bekommt denselben dmix, den sie nach der Wahl hätte (hörbar im Test = hörbar danach).
func (m *outputMgr) testDevice(c soundCard) (string, []string, error) {
	if m.playsOn(c) {
		return "leuchtfeuer_sink", nil, nil
	}
	conf := filepath.Join(runDir, "leuchtfeuer-test.conf")
	if err := writeFileAtomic(conf, []byte(dmixPCM(testPCM, testIPCKey, c.ID, c.Dev)), permShared); err != nil {
		return "", nil, err
	}
	return testPCM, []string{"ALSA_CONFIG_PATH=" + envOr("ALSA_CONFIG_PATH", alsaBase) + ":" + conf}, nil
}

// playsOn: Spielt die Tonkette gerade auf dieser Karte? "Standard" ist ALSA_CARD, solange ALSA_OUTPUT leer ist.
func (m *outputMgr) playsOn(c soundCard) bool {
	ref, ok := strings.CutPrefix(m.a.st.Snapshot().Output.ID, "card:")
	if !ok {
		if m.a.st.Snapshot().Output.ID != "" || m.a.cfg.Get("ALSA_OUTPUT", "") != "" {
			return false
		}
		ref = hw.MixerCard
	}
	cur, ok := m.findCard(ref)
	return ok && cur.ID == c.ID
}

// testTone: der Gong als PCM (S16_LE, 48 kHz, Stereo), leiser.
func testTone() []byte {
	var b []byte
	for _, n := range toneChime {
		b = append(b, synth(n)...)
	}
	for i := 0; i+1 < len(b); i += 2 {
		s := int16(binary.LittleEndian.Uint16(b[i:])) / testAtten
		binary.LittleEndian.PutUint16(b[i:], uint16(s))
	}
	return b
}

// aplayPCM spielt rohes PCM bis zum Ende und liefert die Meldungen von aplay (englisch, LC_ALL=C).
func aplayPCM(dev string, env []string, pcm []byte) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "aplay", "-q", "-D", dev, "-f", "S16_LE", "-r", "48000", "-c", "2", "-t", "raw")
	cmd.Env = append(append(os.Environ(), "LC_ALL=C"), env...)
	cmd.Stdin = bytes.NewReader(pcm)
	var msg bytes.Buffer
	cmd.Stderr = &msg
	err := cmd.Run()
	return msg.String(), err
}
