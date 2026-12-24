package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	set.Briefing.Items = append(set.Briefing.Items,
		BriefItem{Type: "calendar", On: true, URL: "https://kalender.example/ical/Mein Kalender/geheim-6.ics"},
		BriefItem{Type: "calendar", URL: "ohne-schema.example/ical/geheim-7/basic.ics"})
	set.Radio = []Preset{
		{Name: "Eigener", URL: "http://ich:geheim-4@radio.example:8000/live"},
		{Name: "Schrägstrich im Passwort", URL: "http://ich:geheim-8/x@radio.example/live"},
	}

	dir := t.TempDir()
	oldL, oldH := logDir, hookLog
	logDir, hookLog = dir, filepath.Join(dir, "hook.log")
	t.Cleanup(func() { logDir, hookLog = oldL, oldH })
	line := `Kalender: Get "webcal://kalender.example/geheim-5.ics": timeout` + "\n" +
		"Webradio http://radio.example/a b?key=geheim-9: aufgegeben\n" +
		`media: unbekannt {"items":[{"contentId":"https:\/\/musik.example\/a.mp3?token=geheim-10"}],"type":"QUEUE"}` + "\n" +
		`Kalender: parse "http://ich:geheim-11/x@k.example": invalid port ":geheim-11" after host` + "\n"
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
	log := files["log/leuchtfeuerd.log"]
	for _, want := range []string{`"webcal://kalender.example/…": timeout`, `"https://musik.example/…"}],"type":"QUEUE"}`} {
		if !strings.Contains(log, want) {
			t.Errorf("%s fehlt im Protokoll:\n%s", want, log)
		}
	}
}

func TestShortenURLs(t *testing.T) {
	for in, want := range map[string]string{
		`"HTTPS://a.example/x?k=1"`:                                                 `"https://a.example/…"`,
		`a 'http://b.example/x y' c`:                                                `a 'http://b.example/…' c`,
		`http://ich:geheim@a.example:8000 und weiter`:                               `(entfernt)`,
		`"http://ich:12/x@a.example"} http://b.example`:                             `"(entfernt)`, // 12 ist das Passwort, kein Port
		`Rechner 10.0.0.2:8123, 12:30 Uhr, a@b.example`:                             `Rechner 10.0.0.2:8123, 12:30 Uhr, a@b.example`,
		`parse "https://ich:12\"geheim@k.example/a.ics": net/url: invalid userinfo`: `parse "(entfernt)`,
		`parse "https://k.example/a\"b/geheim%zz.ics": invalid URL escape "%zz"`:    `parse "(entfernt)`,
		`{"contentId":"https://a.example/x\"geheim"} danach`:                        `{"contentId":"https://a.example/…"} danach`,
		`msg="{\"url\":\"http://a.example/x\\\"geheim\",\"t\":1}"`:                  `msg="{\"url\":\"http://a.example/…\",\"t\":1}"`,
		`parse "https://ich: :geheim": invalid port ": :geheim" after host`:         `parse "(entfernt)`,
		`url:http://a.example?voice=Anna Neural&key=geheim`:                         `url:http://a.example/…`,
		`Webradio http://a.example#x y=geheim: aufgegeben`:                          `Webradio http://a.example/…`,
		`'http://a.example/it's?key=geheim' x`:                                      `'http://a.example/…' x`,
		`url:http://a.example&key=geheim`:                                           `url:(entfernt)`,
		`http://10.0.0.2:8123 nicht erreichbar`:                                     `(entfernt)`,
		`http://ich:ge heim@a.example`:                                              `(entfernt)`,
		"http://a.example/x\nzweite Zeile":                                          "http://a.example/…\nzweite Zeile",
		`"http://a.example/1", "http://b.example/2"`:                                `"http://a.example/…", "http://b.example/…"`,
	} {
		if got := string(shortenURLs([]byte(in))); got != want {
			t.Errorf("%s: %s statt %s", in, got, want)
		}
	}
}

// Geheimnisse der config auch dort, wo jemand sie von Hand eingerückt, auskommentiert oder exportiert hat
func TestDiagHidesConfigSecrets(t *testing.T) {
	for _, line := range []string{`ACME_DNS_TOKEN="geheim"`, `# ACME_DNS_TOKEN="geheim"`, "\tACME_DNS_TOKEN=geheim", `export MQTT_PASS=geheim`, `ACME_DNS_USER="geheim"`, `# ACME_NETCUP_CUSTOMER="1"  ACME_NETCUP_PASSWORD="geheim"   nur netcup`, `A="1"; MQTT_PASS2=geheim`} {
		if out := string(hideSecrets([]byte(line + "\nDEVICE_NAME=\"A\"\n"))); strings.Contains(out, "geheim") || !strings.Contains(out, `DEVICE_NAME="A"`) {
			t.Errorf("%s: %s", line, out)
		}
	}
}

// Ein Zeilenumbruch in der Adresse trennt sie im Protokoll: gar nicht erst annehmen; in den Einstellungen gilt sie als eine
func TestAddressWithLineBreak(t *testing.T) {
	for _, u := range []string{"http://a.example/x\n?key=geheim", "https://a.example/\r?key=geheim"} {
		if isHTTPURL(u) {
			t.Errorf("%q angenommen", u)
		}
		if out := string(diagJSON(map[string]string{"source": "url:" + u})); strings.Contains(out, "geheim") {
			t.Errorf("%q: %s", u, out)
		}
	}
}

// Ein Gerät im Netz kann lange Zeilen ins Protokoll bringen; das Paket muss trotzdem fertig werden.
func TestShortenURLsFast(t *testing.T) {
	line := []byte(`"http://a/` + strings.Repeat(`\`, maxLogTail))
	start := time.Now()
	shortenURLs(line)
	if d := time.Since(start); d > time.Second {
		t.Fatalf("%v für %d KiB", d, len(line)>>10)
	}
}

// Ein früher gespeicherter Sender kann noch einen Zeilenumbruch in der Adresse haben: im Protokoll bleibt sie in einer Zeile.
func TestRadioLogsOneLine(t *testing.T) {
	var out bytes.Buffer
	old := log.Writer()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(old) })

	p := newPlayer(map[string]string{"": "null"})
	p.backoff = func(int) time.Duration { return time.Millisecond }
	p.gst = func(url, sink string) *exec.Cmd { return exec.Command("sh", "-c", "exit 1") }
	p.PlayURL("radio", "Alt", "http://a.example/x\n?key=geheim")
	waitFor(t, "Player gibt auf", func() bool { k, _, _, _ := p.Info(); return k == "" })
	log.SetOutput(old)

	if s := string(shortenURLs(out.Bytes())); strings.Contains(s, "geheim") || !strings.Contains(s, `"http://a.example/…": aufgegeben`) {
		t.Fatalf("Protokoll: %s", s)
	}
}

func TestCalendarAddressOneLine(t *testing.T) {
	it := BriefItem{Type: "calendar", On: true, URL: "webcal://a.example/x\n?key=1"}
	if it.check(1) == nil {
		t.Error("Kalenderadresse mit Zeilenumbruch angenommen")
	}
	if it.URL = "webcal://a.example/x.ics"; it.check(1) != nil {
		t.Error("webcal:// abgelehnt")
	}
}
