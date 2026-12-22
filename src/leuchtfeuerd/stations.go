package main

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"strconv"
	"strings"
)

// Verweise auf Webradio-Sender: Wecker (Source) und Briefing (Then) nennen die Kennung des Senders ("radio:s1a2b3c4d"),
// nicht seinen Platz in der Liste. So bleibt der Sender derselbe, wenn man umsortiert oder löscht.
//
// Bis 1.0.4 stand dort der Platz ("radio:1"). Er gilt als Eingabe weiter und wird beim Laden und Speichern zur Kennung.

const (
	stationRef  = "radio:"
	stationGone = stationRef + "gone" // Platz, den es beim Umstellen nicht gab
)

// Gründe, warum statt des gewählten Tons der Weckton klingelt (alarmState.Reason).
const (
	reasonStationGone   = "station_gone"   // der Sender steht nicht mehr in der Liste
	reasonStreamFailed  = "stream_failed"  // der Stream startet nicht oder bricht ab
	reasonBriefingEmpty = "briefing_empty" // das Briefing hatte nichts abzuspielen
)

var stationIDRe = regexp.MustCompile(`^s[0-9a-f]{8}$`)

// newStationID leitet die Kennung aus der Adresse ab: Beim Kopieren auf ein anderes Gerät passen die Verweise dort, und
// eine noch nicht gespeicherte Umstellung ergibt bei jedem Laden dasselbe. Steht eine Adresse doppelt in der Liste,
// zählt n weiter.
func newStationID(url string, used map[string]bool) string {
	for n := 0; ; n++ {
		h := fnv.New32a()
		fmt.Fprintf(h, "%s#%d", url, n)
		if id := fmt.Sprintf("s%08x", h.Sum32()); !used[id] {
			return id
		}
	}
}

// linkStations gibt jedem Sender eine eindeutige Kennung und macht aus Plätzen Kennungen.
func linkStations(s *Settings) {
	used := map[string]bool{}
	for i := range s.Radio {
		id := s.Radio[i].ID
		if !stationIDRe.MatchString(id) || used[id] {
			s.Radio[i].ID = ""
			continue
		}
		used[id] = true
	}

	for i := range s.Radio {
		if s.Radio[i].ID == "" {
			s.Radio[i].ID = newStationID(s.Radio[i].URL, used)
			used[s.Radio[i].ID] = true
		}
	}

	for i := range s.Alarms {
		s.Alarms[i].Source = linkStation(s.Radio, s.Alarms[i].Source)
	}
	s.Briefing.Then = linkStation(s.Radio, s.Briefing.Then)
}

// linkStation: "radio:1" -> "radio:<Kennung>"; alles andere bleibt.
func linkStation(list []Preset, src string) string {
	n, ok := strings.CutPrefix(src, stationRef)
	if !ok {
		return src
	}
	i, err := strconv.Atoi(n)
	if err != nil {
		return src
	}
	if i < 0 || i >= len(list) {
		return stationGone
	}
	return stationRef + list[i].ID
}

// station liefert den Platz des Senders, auf den src zeigt.
func (s *Settings) station(src string) (int, bool) {
	id, ok := strings.CutPrefix(src, stationRef)
	if !ok {
		return 0, false
	}
	for i := range s.Radio {
		if s.Radio[i].ID == id {
			return i, true
		}
	}
	return 0, false
}

// keepStationIDs: Ein Client ohne Kennungen schickt nur Name und Adresse. Er behält die Kennung des Senders mit derselben
// Adresse, sonst die mit demselben Namen.
func keepStationIDs(old, list []Preset) {
	used := map[string]bool{}
	for _, p := range list {
		used[p.ID] = true
	}

	take := func(same func(o, n Preset) bool) {
		for i := range list {
			if list[i].ID != "" {
				continue
			}
			for _, o := range old {
				if !used[o.ID] && same(o, list[i]) {
					list[i].ID, used[o.ID] = o.ID, true
					break
				}
			}
		}
	}
	take(func(o, n Preset) bool { return o.URL == n.URL })
	take(func(o, n Preset) bool { return o.Name == n.Name })
}
