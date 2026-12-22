package main

import (
	"regexp"
	"strings"
)

// Spotify-Störungen aus dem Protokoll von librespot 0.8 (logs.go liefert die Zeilen). Spotify verweigert manchen
// Konten den Schlüssel zum Entschlüsseln (https://github.com/librespot-org/librespot/issues/1649). librespot lädt
// dann ohne Schlüssel weiter, der Decoder scheitert und der Lautsprecher bleibt stumm:
//   Loading <Lied> with Spotify URI <spotify:track:…>
//   Unable to load key, continuing without decryption: Service unavailable { audio key error }
// "<Lied> (201000 ms) loaded" schreibt librespot erst, wenn der Decoder die Daten angenommen hat: Dieser Titel
// spielt wirklich. Behalten wird nur die Art der Störung, keine Kontodaten.

const (
	spotifyLogName = "librespot"

	spotifyAccount = "account" // Schlüssel verweigert: Spotify lässt dieses Konto hier nicht zu
	spotifyService = "service" // 503 beim Anmelden: Spotify-Dienst gestört

	spotifyRefusedMax = 3 // so viele Titel nacheinander, erst dann gilt das Konto als abgelehnt

	spotifySignedIn   = "Authenticated as "
	spotifyKeyRefused = "continuing without decryption: Service unavailable { audio key error }"
	spotifyInitFailed = "could not initialize spirc: Service unavailable"
	spotify503        = "503 Service Unavailable"
)

var (
	spotifyLoadingRe = regexp.MustCompile(`Loading <.*> with Spotify URI <([^<>]+)>`)
	spotifyLoadedRe  = regexp.MustCompile(`<.*> \(\d+ ms\) loaded$`)
)

// spotifyTracker wertet die Zeilen der Reihe nach aus.
type spotifyTracker struct {
	track   string          // zuletzt geladener Titel
	refused map[string]bool // verweigerte Titel seit dem letzten, der spielte
	problem string          // "" | account | service
}

func (s *spotifyTracker) line(text string) {
	if m := spotifyLoadingRe.FindStringSubmatch(text); m != nil {
		s.track = m[1]
		return
	}
	if spotifyLoadedRe.MatchString(text) {
		s.refused, s.problem = nil, ""
		return
	}
	if strings.Contains(text, spotifyKeyRefused) {
		s.refuse()
		return
	}
	// Die Anmeldung geht wieder: Störung vorbei, auch wenn noch niemand etwas abspielt.
	if s.problem == spotifyService && strings.Contains(text, spotifySignedIn) {
		s.problem = ""
		return
	}
	// Eine Ablehnung des Kontos bleibt bestehen, auch wenn später die Anmeldung stockt.
	if s.problem != spotifyAccount && strings.Contains(text, spotifyInitFailed) && strings.Contains(text, spotify503) {
		s.problem = spotifyService
	}
}

// refuse zählt Titel, nicht Zeilen: Aus dem Cache versucht librespot denselben Titel ein zweites Mal.
func (s *spotifyTracker) refuse() {
	if s.refused == nil {
		s.refused = map[string]bool{}
	}
	if len(s.refused) < spotifyRefusedMax {
		s.refused[s.track] = true
	}
	if len(s.refused) >= spotifyRefusedMax {
		s.problem = spotifyAccount
	}
}

// Spotify nennt die erkannte Störung für /api/status ("" = keine).
func (h *logHub) Spotify() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.spotify.problem
}
