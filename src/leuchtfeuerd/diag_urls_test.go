package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// diagFiles packt das Diagnosepaket aus: Name → Inhalt.
func diagFiles(t *testing.T, w *webServer) map[string]string {
	t.Helper()
	var buf bytes.Buffer
	if err := w.writeDiag(&buf); err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		files[h.Name] = string(b)
	}
}

// Das Paket wird an Fehlerberichte gehängt. Wer die Adresse eines Kalenders kennt, liest ihn: Von jeder Adresse bleibt
// nur der Rechner, in den Einstellungen wie in den Protokollen.
func TestDiagShortensAddresses(t *testing.T) {
	ta := fullTestApp(t)
	const secret = "geheim"
	set := &ta.st.S
	set.Briefing.Items = []BriefItem{{Type: "calendar", On: true, URL: "https://kalender.example/ical/geheim-1/basic.ics?a=1&key=geheim-2"}}
	set.Briefing.TTSURL = "https://tts.example/say?key=geheim-3&text={text}"
	set.Radio = []Preset{{Name: "Eigener", URL: "http://ich:geheim-4@radio.example:8000/live"}}

	dir := t.TempDir()
	oldL, oldH := logDir, hookLog
	logDir, hookLog = dir, filepath.Join(dir, "hook.log")
	t.Cleanup(func() { logDir, hookLog = oldL, oldH })
	line := `Kalender: Get "webcal://kalender.example/geheim-5.ics": timeout` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "leuchtfeuerd.log"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	files := diagFiles(t, &webServer{app: ta.app})
	for name, text := range files {
		if i := strings.Index(text, secret); i >= 0 {
			t.Errorf("%s verrät %q", name, text[max(0, i-40):min(len(text), i+12)])
		}
	}
	for _, name := range []string{"status.json", "leuchtfeuerd.json"} {
		if !json.Valid([]byte(files[name])) {
			t.Errorf("%s ist kein gültiges JSON mehr", name)
		}
	}
	for _, host := range []string{"https://kalender.example/", "https://tts.example/", "http://radio.example:8000/"} {
		if !strings.Contains(files["leuchtfeuerd.json"], host) {
			t.Errorf("%s fehlt: Der Rechner soll erkennbar bleiben", host)
		}
	}
	if log := files["log/leuchtfeuerd.log"]; !strings.Contains(log, `"webcal://kalender.example/…": timeout`) {
		t.Errorf("Protokollzeile: %s", log)
	}
}

func TestShortenURLs(t *testing.T) {
	for in, want := range map[string]string{
		`"HTTPS://a.example/x?k=1"`:                     `"HTTPS://a.example/…"`,
		`"http://ich:ge\u0026heim@a.example/x\\\" y"`:   `"http://a.example/…\" y"`, // & in JSON, dann \ und \"
		`http://ich:ge@heim@a.example:8000`:             `http://a.example:8000/…`,
		`Rechner 10.0.0.2:8123, 12:30 Uhr, a@b.example`: `Rechner 10.0.0.2:8123, 12:30 Uhr, a@b.example`,
	} {
		if got := string(shortenURLs([]byte(in))); got != want {
			t.Errorf("%s: %s statt %s", in, got, want)
		}
	}
}
