package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Titelbilder: nur im Speicher, höchstens maxCover groß, nur JPEG oder PNG (an der Kennung erkannt).
//   - AirPlay: aus der Metadaten-Pipe (airplay.go).
//   - Spotify: librespot nennt Adressen; geholt wird nur per https von den Bild-Servern von Spotify, ohne Umleitung.
//   - Cast (beliebige Adressen vom Sender), Bluetooth und Webradio: kein Bild.
// Die Seite holt es unter /api/source/cover; der Schlüssel im Status ändert sich mit dem Bild.

const (
	maxCover     = 2 << 20
	coverTimeout = 10 * time.Second
)

var coverHosts = map[string]bool{"i.scdn.co": true}

var coverMagic = map[string]string{"\xff\xd8\xff": "image/jpeg", "\x89PNG\r\n\x1a\n": "image/png"}

type coverImage struct {
	data      []byte
	mime, key string
}

func newCover(data []byte) (coverImage, bool) {
	if len(data) > maxCover {
		return coverImage{}, false
	}
	for magic, mime := range coverMagic {
		if bytes.HasPrefix(data, []byte(magic)) {
			sum := sha256.Sum256(data)
			return coverImage{data, mime, hex.EncodeToString(sum[:8])}, true
		}
	}
	return coverImage{}, false
}

// SetCover übernimmt das Bild einer Quelle; leer oder unbrauchbar entfernt es.
func (h *sourceHub) SetCover(name string, data []byte) { h.putCover(name, "", data) }

// putCover setzt das Bild; mit want nur, solange diese Adresse noch gefragt ist. Prüfen und Setzen unter einem
// Schloss, sonst bekäme der nächste Titel das alte Bild.
func (h *sourceHub) putCover(name, want string, data []byte) {
	img, _ := newCover(data)
	h.mu.Lock()
	s := h.entry(name)
	changed := (want == "" || s.want == want) && s.Cover != img.key
	if changed {
		s.art, s.Cover = img, img.key
	}
	state := s.State
	h.mu.Unlock()
	if changed {
		h.a.emit("source", map[string]any{"name": name, "state": state})
	}
}

// Cover liefert das Bild der Quelle ("" = Quelle im Vordergrund).
func (h *sourceHub) Cover(name string) (coverImage, bool) {
	s, err := h.target(name)
	if err != nil || s.Cover == "" {
		return coverImage{}, false
	}
	return s.art, true
}

// spotifyCover holt das Bild zum neuen Titel im Hintergrund; das alte gilt sofort nicht mehr.
func (h *sourceHub) spotifyCover(urls string) {
	want := ""
	for _, u := range strings.Split(urls, "\n") {
		if coverURLAllowed(u) {
			want = u
			break
		}
	}
	h.mu.Lock()
	h.entry("spotify").want = want
	h.mu.Unlock()
	h.SetCover("spotify", nil)
	if want == "" {
		return
	}
	go h.loadCover("spotify", want)
}

func coverURLAllowed(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && coverHosts[u.Host]
}

func (h *sourceHub) loadCover(name, addr string) {
	data, err := h.fetchCover(addr)
	if err != nil {
		logf("Titelbild %s: %v", name, err)
		return
	}
	h.putCover(name, addr, data) // inzwischen läuft vielleicht schon der nächste Titel
}

func (h *sourceHub) fetchCover(addr string) ([]byte, error) {
	c := &http.Client{Transport: h.coverRT, Timeout: coverTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(addr)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s", r.Status)
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxCover+1))
	if err == nil && len(data) > maxCover {
		err = fmt.Errorf("Bild größer als %d Bytes", maxCover)
	}
	return data, err
}
