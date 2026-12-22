package main

import (
	"strings"
	"testing"
)

// Zeilen wie von librespot 0.8.0 (env_logger, Stufe info).
const (
	lsKeyRefused = "[2026-12-22T10:00:00Z WARN  librespot_playback::player] Unable to load key, continuing without decryption: Service unavailable { audio key error }"
	lsKeyTimeout = "[2026-12-22T10:00:00Z WARN  librespot_playback::player] Unable to load key, continuing without decryption: The operation was aborted { audio key error }"
	lsBadCache   = "[2026-12-22T10:00:00Z WARN  librespot_playback::player] Unable to read cached audio file: end of stream. Trying to download it."
	lsLoaded     = "[2026-12-22T10:00:00Z INFO  librespot_playback::player] <Lied> (201000 ms) loaded"
	lsSignedIn   = "[2026-12-22T10:00:00Z INFO  librespot_core::session] Authenticated as 'demo' !"
	ls503        = "[2026-12-22T10:00:00Z ERROR librespot] could not initialize spirc: Service unavailable { Response status code: 503 Service Unavailable }"
)

func lsLoading(id string) string {
	return "[2026-12-22T10:00:00Z INFO  librespot_playback::player] Loading <Lied> with Spotify URI <spotify:track:" + id + ">"
}

// lsRefused: ein Titel, dessen Schlüssel verweigert wird.
func lsRefused(id string) []string { return []string{lsLoading(id), lsKeyRefused} }

func TestSpotifyProblem(t *testing.T) {
	join := func(parts ...[]string) (out []string) {
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	three := join(lsRefused("a"), lsRefused("b"), lsRefused("c"))
	for _, tc := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"ein Titel", lsRefused("a"), ""},
		{"zwei Titel", join(lsRefused("a"), lsRefused("b")), ""},
		{"drei Titel", three, "account"},
		{"derselbe Titel dreimal", join(lsRefused("a"), lsRefused("a"), lsRefused("a")), ""},
		{"Cache: zweiter Versuch zählt nicht", join(lsRefused("a"), []string{lsBadCache, lsKeyRefused}, lsRefused("b")), ""},
		{"dazwischen gespielt", join(lsRefused("a"), lsRefused("b"), []string{lsLoading("x"), lsLoaded}, lsRefused("c")), ""},
		{"spielt wieder", join(three, []string{lsLoading("x"), lsLoaded}), ""},
		{"Zeitüberschreitung ist keine Ablehnung", []string{lsLoading("a"), lsKeyTimeout, lsLoading("b"), lsKeyTimeout, lsLoading("c"), lsKeyTimeout}, ""},
		{"503 beim Anmelden", []string{ls503}, "service"},
		{"503, dann gelingt die Anmeldung", []string{ls503, lsSignedIn}, ""},
		{"Anmeldung hebt die Ablehnung nicht auf", join(three, []string{lsSignedIn}), "account"},
		{"503, dann spielt es", []string{ls503, lsLoading("x"), lsLoaded}, ""},
		{"Konto bleibt trotz 503", join(three, []string{ls503}), "account"},
	} {
		h := newLogHub(nil)
		for _, l := range tc.lines {
			h.publish(logLine{Service: spotifyLogName, Text: l})
		}
		if got := h.Spotify(); got != tc.want {
			t.Errorf("%s: %q, erwartet %q", tc.name, got, tc.want)
		}
	}
}

// Nur das Protokoll von librespot zählt, und /api/status nennt nur die Art.
func TestSpotifyStatus(t *testing.T) {
	ta := fullTestApp(t)
	w := &webServer{app: ta.app}
	ta.logs = newLogHub(nil)
	ta.logs.publish(logLine{Service: "shairport", Text: ls503})
	if got := w.status().Spotify; got != "" {
		t.Fatalf("fremdes Protokoll: %q", got)
	}
	ta.logs.publish(logLine{Service: spotifyLogName, Text: ls503})
	s := w.status()
	if s.Spotify != "service" || strings.Contains(s.Spotify, "503") {
		t.Fatalf("spotify = %q", s.Spotify)
	}
}
