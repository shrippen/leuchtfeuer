package main

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

// Durchsagen: Home Assistant (TTS, Türklingel), die Weboberfläche oder eine Taste spielen eine Adresse oder einen
// Signalton über das eigene PCM "leuchtfeuer_announce" (an Quellen-Reglern, Klang und Visualizer vorbei). Währenddessen
// senkt leuchtfeuerd alle Quellen um Settings.Sources.DuckDB ab; danach geht die Musik normal weiter.
// Durchsagen laufen nacheinander, höchstens 5 Minuten.
//
// Mit Targets geht eine Durchsage auch an andere eingetragene Lautsprecher (peers.go), ohne Gleichlauf:
//
//	{"tone":"chime","targets":["*"]}  ──► hier spielen
//	                                  └─► je Peer POST /api/announce {"tone":"chime"}  (ohne targets: keine Schleifen)

const (
	targetAll  = "*"    // dieser und alle eingetragenen Lautsprecher
	targetSelf = "self" // nur dieser
)

// announceTimeout: so lange darf ein anderer Lautsprecher zum Annehmen brauchen.
var announceTimeout = 4 * time.Second

// announceFail: ein Lautsprecher, den die Durchsage nicht erreicht hat.
type announceFail struct {
	URL   string `json:"url"`
	Name  string `json:"name"`
	Error string `json:"error"`
}

type announceReq struct {
	file   string // eigene WAV-Datei (nur intern: Klang anhören)
	URL    string `json:"url"`
	Tone   string `json:"tone"`   // Ton aus announceTones (statt URL)
	Volume int    `json:"volume"` // % des Reglerbereichs für diese Durchsage, 0 = wie das Gerät
	Name   string `json:"name"`

	// Targets: leer = nur hier; "*" = alle; sonst Peer-Adressen und "self"
	Targets []string `json:"targets,omitempty"`
}

// announcePlayer: der eigene Player der Durchsagen; er spielt auch hochgeladene Dateien.
type announcePlayer interface {
	playerCtl
	PlayFile(kind, name, path string, repeat bool)
}

type announcer struct {
	a  *app
	pl announcePlayer
	mu sync.Mutex // eine Durchsage nach der anderen
}

func newAnnouncer(a *app, sink string) *announcer {
	return &announcer{a: a, pl: newPlayer(map[string]string{"": sink})}
}

// announceTones: die Töne einer Durchsage, in der Reihenfolge der Anzeige. Die Oberfläche bekommt die Namen über
// GET /api/settings, ein Test hält Home Assistant gleich.
var announceTones = []struct {
	name  string
	notes []note
}{{"chime", toneChime}, {"bell", toneBell}, {"beep", toneBeep}}

func toneNames() []string {
	var out []string
	for _, t := range announceTones {
		out = append(out, t.name)
	}
	return out
}

// toneNotes liefert nil für einen unbekannten Ton.
func toneNotes(name string) []note {
	for _, t := range announceTones {
		if t.name == name {
			return t.notes
		}
	}
	return nil
}

func (an *announcer) check(r announceReq) error {
	if r.URL == "" {
		if toneNotes(r.Tone) == nil {
			names := strings.Join(toneNames(), ", ")
			return errText("Adresse (http/https) oder Ton (%s) nötig", "address (http/https) or tone (%s) needed", names)
		}
		return nil
	}
	if !isHTTPURL(r.URL) {
		return errText("Adresse muss mit http:// oder https:// beginnen", "address must start with http:// or https://")
	}
	return nil
}

// Play startet eine Durchsage im Hintergrund.
func (an *announcer) Play(r announceReq) error {
	if r.file != "" {
		go an.run(r)
		return nil
	}
	if err := an.check(r); err != nil {
		return err
	}
	go an.run(r)
	return nil
}

// Send spielt eine Durchsage an ihren Zielen und nennt die Lautsprecher, die sie nicht angenommen haben.
// Ein Fehler heißt: nichts wurde gespielt.
func (an *announcer) Send(r announceReq) ([]announceFail, error) {
	if len(r.Targets) == 0 || r.file != "" { // eigene Dateien verlassen das Gerät nie
		return []announceFail{}, an.Play(r)
	}
	if err := an.check(r); err != nil {
		return nil, err
	}
	self, peers, err := an.targets(r.Targets)
	if err != nil {
		return nil, err
	}
	r.Targets = nil
	if self {
		if err := an.Play(r); err != nil {
			return nil, err
		}
	}
	return an.forward(r, peers), nil
}

// targets löst die Zielliste auf; eine unbekannte Adresse ist ein Fehler.
func (an *announcer) targets(list []string) (self bool, peers []Peer, err error) {
	known := an.a.st.Snapshot().Peers
	for _, t := range list {
		isKnown := slices.ContainsFunc(known, func(p Peer) bool { return p.URL == t })
		if t != targetAll && t != targetSelf && !isKnown {
			return false, nil, errText("Gerät %s ist nicht eingetragen", "device %s is not registered", t)
		}
	}
	all := slices.Contains(list, targetAll)
	for _, p := range known {
		if all || slices.Contains(list, p.URL) {
			peers = append(peers, p)
		}
	}
	return all || slices.Contains(list, targetSelf), peers, nil
}

// forward schickt die Durchsage gleichzeitig an alle Peers; ein stummer hält die anderen nicht auf.
func (an *announcer) forward(r announceReq, peers []Peer) []announceFail {
	errs := make([]error, len(peers))
	var wg sync.WaitGroup
	for i, p := range peers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), announceTimeout)
			defer cancel()
			errs[i] = an.a.peers.callCtx(ctx, p, "POST", "/api/announce", r, nil)
		}()
	}
	wg.Wait()
	failed := []announceFail{} // nie null ausliefern
	for i, err := range errs {
		if err == nil {
			continue
		}
		logf("Durchsage an %s: %v", peers[i].Name, err)
		failed = append(failed, announceFail{peers[i].URL, peers[i].Name, err.Error()})
	}
	return failed
}

func (an *announcer) run(r announceReq) {
	an.mu.Lock()
	defer an.mu.Unlock()
	a := an.a
	name := r.Name
	if name == "" {
		name = map[bool]string{true: r.URL, false: r.Tone}[r.URL != ""]
	}
	logf("Durchsage: %s", name)
	duck := a.st.Snapshot().Sources.DuckDB
	if a.mix != nil {
		a.mix.Duck(duckAnnounce, duck)
		a.mix.SetAnnounceLevel(r.Volume)
		time.Sleep(150 * time.Millisecond) // Absenkung wirkt, bevor die Durchsage beginnt
	}
	a.src.Update("announce", "playing", map[string]string{"title": name})
	if r.file != "" {
		an.pl.PlayFile("announce", name, r.file, false)
	} else if r.URL != "" {
		an.pl.PlayURL("announce", name, r.URL)
	} else {
		an.pl.PlayTone("announce", name, toneNotes(r.Tone), false)
	}
	deadline := time.Now().Add(5 * time.Minute)
	time.Sleep(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		if k, _, _, _ := an.pl.Info(); k == "" {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	an.pl.Stop()
	a.src.Update("announce", "idle", nil)
	if a.mix != nil {
		a.mix.SetAnnounceLevel(0)
		a.mix.Duck(duckAnnounce, 0)
	}
}
