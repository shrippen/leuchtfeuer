package main

import (
	"sync"
	"time"
)

// Ruhezeit: zu festen Zeiten (über Mitternacht erlaubt) ist der Lautsprecher leiser und der Leuchtring dunkler.
//
//	Zeitplan ──tick, jede Sekunde──► quietHours.on ──► Lautstärke: EnforceMax (sources.go)
//	                                              ├──► Durchsagen: quietAnnounce
//	                                              └──► Leuchtring: quietDim (viz.go)
//
// Ein klingelnder Wecker behält seine Lautstärke und der Lichtwecker seine Helligkeit. Nach der Ruhezeit bleibt die
// Lautstärke, wie sie ist: Von selbst lauter wird es nie.

type QuietSettings struct {
	Enabled  bool   `json:"enabled"`
	From     string `json:"from"`     // "22:00"
	To       string `json:"to"`       // "07:00"
	Max      int    `json:"max"`      // höchste Lautstärke in %, 0 = keine Grenze
	Announce int    `json:"announce"` // Durchsagen höchstens so laut (%), 0 = keine Grenze
	Ring     int    `json:"ring"`     // Helligkeit des Leuchtrings in % der eingestellten, 0 = aus
}

const (
	clockFormat   = "15:04"
	ringUndimmed  = 100
	defaultQuiet  = 30 // Lautstärke in der Ruhezeit
	defaultQuietR = 20 // Leuchtring in der Ruhezeit
)

func defaultQuietHours() QuietSettings {
	return QuietSettings{From: "22:00", To: "07:00", Max: defaultQuiet, Announce: defaultQuiet, Ring: defaultQuietR}
}

// check bringt die Zeiten in die Form "07:00" und hält Zahlen in Grenzen.
func (q *QuietSettings) check() error {
	for _, hm := range []*string{&q.From, &q.To} {
		t, err := time.Parse(clockFormat, *hm)
		if err != nil {
			return errText("ungültige Uhrzeit %q", "invalid time %q", *hm)
		}
		*hm = t.Format(clockFormat)
	}
	if q.From == q.To {
		return errText("Beginn und Ende der Ruhezeit sind gleich", "quiet hours start and end at the same time")
	}
	q.Max, q.Announce, q.Ring = clamp(q.Max, 0, 100), clamp(q.Announce, 0, 100), clamp(q.Ring, 0, ringUndimmed)
	return nil
}

// covers: liegt die Uhrzeit von now in der Ruhezeit? Das Ende gehört nicht mehr dazu.
func (q QuietSettings) covers(now time.Time) bool {
	hm := now.Format(clockFormat)
	if q.From < q.To {
		return q.From <= hm && hm < q.To
	}
	return q.From <= hm || hm < q.To // über Mitternacht
}

// clockSetYear: Ein früheres Jahr heißt, die Uhr ist nach dem Start noch nicht gestellt.
const clockSetYear = 2026

// quietHours: die gerade geltende Ruhezeit. Der Leuchtring fragt 25-mal je Sekunde, deshalb rechnet nur tick.
type quietHours struct {
	mu  sync.Mutex
	on  bool
	set QuietSettings
	// Zu Beginn von before auf lowered gesenkt; gilt auch nach dem Ende, bis jemand die Lautstärke ändert.
	before, lowered int
}

// tick meldet, ob die Ruhezeit gerade beginnt.
func (h *quietHours) tick(q QuietSettings, now time.Time) bool {
	on := q.Enabled && now.Year() >= clockSetYear && q.covers(now)
	h.mu.Lock()
	changed := on != h.on
	h.on, h.set = on, q
	h.mu.Unlock()
	if changed {
		logf("Ruhezeit: %s", map[bool]string{true: "beginnt", false: "endet"}[on])
	}
	return changed && on
}

func (h *quietHours) lower(before, lowered int) {
	h.mu.Lock()
	h.before, h.lowered = before, lowered
	h.mu.Unlock()
}

// undo liefert zur Lautstärke des Geräts die von vor der Ruhezeit, solange sie noch die gesenkte ist.
func (h *quietHours) undo(vol int) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.before > h.lowered && vol == h.lowered {
		return h.before
	}
	return vol
}

// now liefert die Einstellungen, solange Ruhezeit ist.
func (h *quietHours) now() (QuietSettings, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.set, h.on
}

// checkQuiet hält die Ruhezeit ein: auch nach einem Wecker, der lauter war.
func (a *app) checkQuiet(q QuietSettings, now time.Time) {
	begins := a.quiet.tick(q, now)
	if _, on := a.quiet.now(); !on {
		return
	}
	before, _, _ := a.vol.Get()
	a.src.EnforceMax()
	if begins {
		lowered, _, _ := a.vol.Get()
		a.quiet.lower(before, lowered)
	}
}

// quietMax: Lautstärkegrenze der Ruhezeit, 0 = keine.
func (a *app) quietMax() int {
	q, on := a.quiet.now()
	if !on || a.sch.ringsAlarm() {
		return 0
	}
	return q.Max
}

// quietAnnounce begrenzt die Lautstärke einer Durchsage (% des Reglerbereichs, 0 = wie das Gerät).
func (a *app) quietAnnounce(pct int) int {
	q, on := a.quiet.now()
	if !on || q.Announce == 0 {
		return pct
	}
	level := pct
	if pct == 0 {
		vol, muted, _ := a.vol.Get()
		if muted { // stumm bleibt stumm
			return 0
		}
		level = vol
	}
	if level <= q.Announce {
		return pct
	}
	return q.Announce
}

// quietDim macht ein Bild des Leuchtrings in der Ruhezeit dunkler.
func (a *app) quietDim(fr *ringFrame) {
	q, on := a.quiet.now()
	if !on || q.Ring >= ringUndimmed {
		return
	}
	for i := range fr {
		for k := range fr[i] {
			fr[i][k] = byte(int(fr[i][k]) * q.Ring / ringUndimmed)
		}
	}
}
