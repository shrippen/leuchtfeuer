package main

import (
	"strconv"
	"strings"
	"time"
)

// Meldungen der Empfänger Spotify und AirPlay, übersetzt für sourceHub.

// spotifyEvent verarbeitet ein librespot-Ereignis (Umgebung von --onevent).
func (h *sourceHub) spotifyEvent(env map[string]string) {
	switch env["PLAYER_EVENT"] {
	case "session_connected":
		h.mu.Lock()
		h.spotifyConn = h.a.clock()
		h.mu.Unlock()
	case "session_disconnected", "stopped":
		h.Update("spotify", "idle", nil)
	case "playing":
		h.Update("spotify", "playing", map[string]string{})
	case "paused":
		h.Update("spotify", "paused", map[string]string{})
	case "track_changed":
		h.mu.Lock()
		st := "idle"
		if s := h.s["spotify"]; s != nil {
			st = s.State
		}
		h.mu.Unlock()
		var artists []string
		for _, x := range strings.Split(env["ARTISTS"], "\n") {
			if x = strings.TrimSpace(x); x != "" {
				artists = append(artists, x)
			}
		}
		h.Update("spotify", st, map[string]string{"title": env["NAME"], "artist": strings.Join(artists, ", "), "album": env["ALBUM"]})
		h.spotifyCover(env["COVERS"])
	case "volume_changed":
		v, err := strconv.Atoi(env["VOLUME"])
		h.mu.Lock()
		fresh := h.spotifyConn.IsZero() || h.a.clock().Sub(h.spotifyConn) < 3*time.Second
		h.mu.Unlock()
		if err == nil && !fresh { // die gespeicherte Lautstärke beim Verbinden übernimmt das Gerät nicht
			h.a.vol.SetVolume((v*100 + 32767) / 65535)
		}
	}
}

// airplayEvent verarbeitet shairport-sync-Ereignisse: "playing", "idle", "volume <dB>[,...]".
func (h *sourceHub) airplayEvent(args []string) {
	if len(args) == 0 {
		return
	}
	switch args[0] {
	case "playing":
		h.Update("airplay", "playing", map[string]string{})
	case "idle":
		h.Update("airplay", "idle", nil)
	case "volume":
		if len(args) < 2 {
			return
		}
		db, err := strconv.ParseFloat(strings.Split(args[1], ",")[0], 64)
		if err != nil {
			return
		}
		h.a.vol.SetVolume(airplayPercent(db))
	}
}

// airplayPercent: AirPlay-Lautstärke (-30 ... 0 dB, -144 = stumm) in % (linear in dB wie der Regler am iPhone).
func airplayPercent(db float64) int {
	if db <= -30 {
		return 0
	}
	if db >= 0 {
		return 100
	}
	return int((db+30)/30*100 + 0.5)
}
