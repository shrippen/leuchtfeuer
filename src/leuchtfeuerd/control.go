package main

import (
	"slices"
	"strings"
)

// Player-Tasten: Pause, Weiter, Zurück, Nächster. Jede Quelle meldet in /api/status, was sie gerade wirklich kann
// (controls), und nur das wird angenommen.
//
//	Bluetooth  btagent meldet die Tasten (nur mit AVRCP-Player), Befehl als Bus-Ereignis "bt-control"
//	Cast       castrecv meldet Pause bzw. Weiter, Befehl als Bus-Ereignis "cast-control"
//	Webradio   eigener Player: Pause = Stopp, Weiter = letzter Sender, Nächster/Zurück = gespeicherte Sender
//	übrige     (Spotify, AirPlay, UPnP, Tidal, Snapcast, Sendspin, Mitglied einer Gruppe): von hier nicht steuerbar

const (
	ctlPlay     = "play"
	ctlPause    = "pause"
	ctlNext     = "next"
	ctlPrevious = "previous"
)

var controlNames = []string{ctlPlay, ctlPause, ctlNext, ctlPrevious}

// Quellen, die ihre Tasten selbst über den Bus melden, mit dem Ereignis für den Befehl.
var controlEvents = map[string]string{"bluetooth": "bt-control", "cast": "cast-control"}

// SetControls übernimmt die gemeldeten Tasten eines Empfängers (nur bekannte Namen).
func (h *sourceHub) SetControls(name string, list []string) {
	if controlEvents[name] == "" {
		return
	}
	var ok []string
	for _, c := range controlNames {
		if slices.Contains(list, c) {
			ok = append(ok, c)
		}
	}
	h.mu.Lock()
	s := h.entry(name)
	changed := !slices.Equal(s.Controls, ok)
	s.Controls = ok
	state := s.State
	h.mu.Unlock()
	if changed {
		h.a.emit("source", map[string]any{"name": name, "state": state})
	}
}

// radioControls: beim Webradio hängen die Tasten am Zustand und an der Zahl gespeicherter Sender.
func radioControls(state string, stations int) []string {
	out := []string{ctlPause}
	if state == "paused" {
		out = []string{ctlPlay}
	}
	if stations > 1 {
		out = append(out, ctlNext, ctlPrevious)
	}
	return out
}

// target wählt die Quelle für eine Taste: die genannte, sonst die im Vordergrund, sonst die erste gelistete
// (dieselbe Regel wie im Media-Player der Home-Assistant-Integration).
func (h *sourceHub) target(name string) (sourceInfo, error) {
	list := h.List()
	if name == "" {
		name = h.Active()
	}
	if name == "" && len(list) > 0 {
		name = list[0].Name
	}
	for _, s := range list {
		if s.Name == name {
			return s, nil
		}
	}
	if name == "" {
		return sourceInfo{}, errText("Gerade läuft nichts, das sich steuern lässt", "Nothing is playing that can be controlled")
	}
	return sourceInfo{}, errText("Quelle %q spielt gerade nicht", "Source %q is not playing", name)
}

// Control führt eine Player-Taste aus (source "" = Quelle im Vordergrund).
func (a *app) Control(source, action string) error {
	s, err := a.src.target(source)
	if err != nil {
		return err
	}
	if len(s.Controls) == 0 {
		return errText("Quelle %q lässt sich von hier nicht steuern, bitte am abspielenden Gerät bedienen",
			"Source %q cannot be controlled from here, please use the playing device", s.Name)
	}
	if !slices.Contains(s.Controls, action) {
		return errText("Quelle %q kann gerade nur: %s", "Source %q can only do this now: %s", s.Name, strings.Join(s.Controls, ", "))
	}
	if ev := controlEvents[s.Name]; ev != "" {
		a.bus.Publish(ev, map[string]string{"action": action})
		return nil
	}
	return a.radioControl(action)
}

// phoneActions: die Befehle der älteren Bluetooth-Adresse; "stop" gibt es nur hier.
var phoneActions = []string{ctlPlay, ctlPause, "stop", ctlNext, ctlPrevious}

// phoneControl schickt einen Befehl an das verbundene Telefon, auch ohne gemeldete Tasten (anders als Control).
func (a *app) phoneControl(action string) error {
	if !slices.Contains(phoneActions, action) {
		return errText("play, pause, stop, next oder previous", "play, pause, stop, next or previous")
	}
	a.bus.Publish(controlEvents["bluetooth"], map[string]string{"action": action})
	return nil
}

// radioControl: Pause stoppt den Stream, die Quelle bleibt als "pausiert" stehen, damit "Weiter" erreichbar ist.
func (a *app) radioControl(action string) error {
	switch action {
	case ctlPause:
		name := a.lastStation().Name
		a.RadioStop()
		a.src.Update("radio", "paused", map[string]string{"title": name})
	case ctlPlay:
		last := a.lastStation()
		if last.URL == "" {
			return a.RadioPlay(a.RadioIndex())
		}
		return a.PlayStream(last.Name, last.URL, last.UUID)
	case ctlNext:
		return a.stepRadio(1)
	case ctlPrevious:
		return a.stepRadio(-1)
	}
	return nil
}

// stepRadio wechselt um delta gespeicherte Sender weiter (im Kreis).
func (a *app) stepRadio(delta int) error {
	n := len(a.st.Snapshot().Radio)
	if n == 0 {
		return nil
	}
	return a.RadioPlay(((a.RadioIndex()+delta)%n + n) % n)
}

// lastStation: was zuletzt als Webradio lief, auch ein nicht gespeicherter Stream.
func (a *app) lastStation() Preset {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastStream
}
