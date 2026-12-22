package main

import (
	"bufio"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testJPEG = "\xff\xd8\xff\xe0 Bild"
	testPNG  = "\x89PNG\r\n\x1a\n Bild"
)

// metaItem schreibt ein Element wie shairport-sync (metadata/pipe.c): die Base64-Daten ohne Zeilenumbruch.
func metaItem(typ, code, data string, length int) string {
	head := fmt.Sprintf("<item><type>%s</type><code>%s</code><length>%d</length>",
		hex.EncodeToString([]byte(typ)), hex.EncodeToString([]byte(code)), length)
	if data == "" {
		return head + "</item>\n"
	}
	return head + "\n<data encoding=\"base64\">\n" + base64.StdEncoding.EncodeToString([]byte(data)) + "</data></item>\n"
}

// endless liefert beliebig viel Base64 ohne Zeilenumbruch, ohne selbst Speicher zu belegen.
type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'A'
	}
	return len(p), nil
}

// Eine einzige sehr lange Datenzeile wird nicht gesammelt, weder mit passender noch mit falscher Längenangabe.
func TestAirplayPictureMemory(t *testing.T) {
	const size = 64 << 20
	for _, length := range []int{size / 4 * 3, 4} {
		head, _, _ := strings.Cut(metaItem("ssnc", "PICT", "x", length), "eA==")
		in := io.MultiReader(strings.NewReader(head), io.LimitReader(endless{}, size),
			strings.NewReader("</data></item>\n"+metaItem("ssnc", "PICT", testJPEG, len(testJPEG))))
		var got []string
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		parseAirplayMeta(bufio.NewReader(in), func(it airplayItem) { got = append(got, string(it.Data)) })
		runtime.ReadMemStats(&after)
		if used := after.TotalAlloc - before.TotalAlloc; used > 4*maxCover {
			t.Errorf("Länge %d: %d MB belegt", length, used>>20)
		}
		if len(got) == 0 || got[len(got)-1] != testJPEG {
			t.Errorf("Länge %d: das Element danach fehlt (%d Elemente)", length, len(got))
		}
	}
}

// Zu große Bilder werden nicht gesammelt, auch nicht bei falscher Längenangabe; danach geht es normal weiter.
func TestAirplayPictureLimit(t *testing.T) {
	big := testJPEG + strings.Repeat("x", maxCover)
	full := big[:maxCover]
	in := metaItem("ssnc", "PICT", big, len(big)) + metaItem("ssnc", "PICT", big, 4) + metaItem("ssnc", "PICT", full, len(full))
	var got []int
	parseAirplayMeta(bufio.NewReader(strings.NewReader(in)), func(it airplayItem) { got = append(got, len(it.Data)) })
	if len(got) != 2 || got[0] != 0 || got[1] != maxCover {
		t.Fatalf("Elemente: %v", got)
	}
}

func TestCoverKinds(t *testing.T) {
	for data, mime := range map[string]string{testJPEG: "image/jpeg", testPNG: "image/png", "<svg onload=x>": "", "GIF89a": "", "": "",
		testJPEG + strings.Repeat("x", maxCover): ""} {
		img, ok := newCover([]byte(data))
		if ok != (mime != "") || img.mime != mime {
			t.Errorf("%.12q: %v %q", data, ok, img.mime)
		}
	}
}

// Die Adresse liefert das Bild der Quelle; der Schlüssel im Status wechselt mit dem Bild und verschwindet am Ende.
func TestCoverRouteAndKey(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 10:00:00")
	mux := http.NewServeMux()
	(&webServer{app: ta.app}).playerRoutes(mux)
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/source/cover?source=airplay", nil))
		return rec
	}
	ta.src.Update("airplay", "playing", map[string]string{"title": "T"})
	if rec := get(); rec.Code != 404 {
		t.Fatal(rec.Code)
	}
	ta.src.SetCover("airplay", []byte(testJPEG))
	first := ta.src.List()[0].Cover
	if rec := get(); rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" || rec.Body.String() != testJPEG {
		t.Fatal(rec.Code, rec.Header())
	}
	ta.src.SetCover("airplay", []byte(testPNG))
	if second := ta.src.List()[0].Cover; first == "" || second == "" || first == second {
		t.Fatalf("Schlüssel: %q %q", first, second)
	}
	ta.src.Update("airplay", "idle", nil)
	ta.src.Update("airplay", "playing", map[string]string{})
	if c := ta.src.List()[0].Cover; c != "" {
		t.Fatalf("altes Bild nach dem Ende: %q", c)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Spotify: nur https von den Bild-Servern, keine Umleitung, nur Bilder.
func TestSpotifyCover(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 10:00:00")
	asked := make(chan string, 8)
	ta.src.coverRT = roundTrip(func(r *http.Request) (*http.Response, error) {
		asked <- r.URL.String()
		res := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(testJPEG))}
		if strings.HasSuffix(r.URL.Path, "/weg") {
			res.StatusCode = 302
			res.Header.Set("Location", "https://evil.example/x")
		}
		return res, nil
	})
	track := func(covers string) {
		ta.src.spotifyEvent(map[string]string{"PLAYER_EVENT": "track_changed", "NAME": "T", "COVERS": covers})
	}
	for _, bad := range []string{"", "http://i.scdn.co/image/a", "https://evil.example/a", "https://i.scdn.co.evil.example/a",
		"https://i.scdn.co@evil.example/a", "https://user@i.scdn.co/a", "file:///etc/passwd"} {
		if coverURLAllowed(bad) {
			t.Errorf("erlaubt: %q", bad)
		}
	}
	track("https://evil.example/a\nhttps://i.scdn.co/image/gut")
	ta.src.spotifyEvent(map[string]string{"PLAYER_EVENT": "playing"})
	if u := <-asked; u != "https://i.scdn.co/image/gut" {
		t.Fatal(u)
	}
	for i := 0; i < 200 && ta.src.List()[0].Cover == ""; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if ta.src.List()[0].Cover == "" {
		t.Fatal("kein Bild")
	}
	if _, err := ta.src.fetchCover("https://i.scdn.co/image/weg"); err == nil {
		t.Fatal("Umleitung befolgt")
	}
	<-asked
	track("https://evil.example/a")
	if c := ta.src.List()[0].Cover; c != "" || len(asked) != 0 {
		t.Fatalf("Bild vom vorigen Titel: %q, Abrufe %d", c, len(asked))
	}
}

// Bild und Tasten kommen aus eigenen Goroutinen, während Ereignisse den Zustand ändern (zeigt sich mit -race).
// Die Pause ordnet beide nur zeitlich, ohne sie zu synchronisieren: so meldet der Detektor jeden Zugriff ohne Schloss
// zuverlässig.
// Ein spät geladenes Bild gehört nicht zum nächsten Titel.
func TestLateCoverDropped(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.src.Update("spotify", "playing", nil)
	ta.src.mu.Lock()
	ta.src.entry("spotify").want = "https://i.scdn.co/image/neu"
	ta.src.mu.Unlock()
	ta.src.putCover("spotify", "https://i.scdn.co/image/alt", []byte("\xff\xd8\xffalt"))
	if _, ok := ta.src.Cover("spotify"); ok {
		t.Fatal("Bild des vorigen Titels gesetzt")
	}
	ta.src.putCover("spotify", "https://i.scdn.co/image/neu", []byte("\xff\xd8\xffneu"))
	if _, ok := ta.src.Cover("spotify"); !ok {
		t.Fatal("Bild des Titels fehlt")
	}
}

func TestCoverAndControlRace(t *testing.T) {
	for name, report := range map[string]func(*testApp){
		"spotify": func(ta *testApp) { ta.src.SetCover("spotify", []byte(testJPEG)) },
		"cast":    func(ta *testApp) { ta.src.SetControls("cast", []string{ctlPause}) },
	} {
		t.Run(name, func(t *testing.T) {
			ta := newTestApp(t, "2026-10-01 10:00:00")
			var wg sync.WaitGroup
			wg.Add(2)
			go func() { defer wg.Done(); report(ta) }()
			go func() {
				defer wg.Done()
				time.Sleep(50 * time.Millisecond)
				ta.src.Update(name, "playing", map[string]string{})
			}()
			wg.Wait()
		})
	}
}

// shairport-sync 5.x übergeht einen leeren Ordner für Titelbilder und nimmt dann /tmp: der eingestellte Ordner
// darf sich nicht anlegen lassen, damit keine Datei entsteht.
func TestAirplayNoCoverFiles(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "bin"), 0o755)
	os.WriteFile(filepath.Join(dir, "bin", "shairport-sync"), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(dir, "config"), nil, 0o600)
	cmd := exec.Command("sh", "../../device/leuchtfeuer/services/shairport.sh")
	cmd.Env = append(os.Environ(), "LEUCHTFEUER_DIR="+dir, "LEUCHTFEUER_RUN="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	conf, err := os.ReadFile(filepath.Join(dir, "shairport-sync.conf"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`cover_art_cache_directory = "(.*)";`).FindSubmatch(conf)
	if m == nil || len(m[1]) == 0 {
		t.Fatalf("leer oder nicht gesetzt: shairport-sync 5.x nimmt dann /tmp (%q)", m)
	}
	if err := os.MkdirAll(string(m[1]), 0o700); err == nil {
		t.Fatalf("Ordner %s lässt sich anlegen", m[1])
	}
}
