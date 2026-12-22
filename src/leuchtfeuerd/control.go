package main

import (
	"fmt"
	"slices"
	"strings"
)

// Player-Tasten: Pause, Weiter, Zurück, Nächster. Jede Quelle meldet in /api/status, was sie gerade wirklich kann
// (controls), und nur das wird angenommen.
//
//	Bluetooth  btagent meldet die Tasten (nur mit AVRCP-Player), Befehl als Bus-Ereignis "bt-control"
//	Cast       castrecv meldet Pause bzw. Weiter, Befehl als Bus-Ereignis "cast-control"
//	Webradio   eigener Player: Pause = Stopp, Weiter = letzter Sender, Nächster/Zurück = gespeicherte Sender
//	übrige     (Spotify, AirPlay, UPnP, Tidal, Snapcast, Sendspin): von hier nicht steuerbar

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
	h.mu.Unlock()
	if changed {
		h.a.emit("source", map[string]any{"name": name, "state": s.State})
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
		return sourceInfo{}, fmt.Errorf("Gerade läuft nichts, das sich steuern lässt")
	}
	return sourceInfo{}, fmt.Errorf("Quelle %q spielt gerade nicht", name)
}

// Control führt eine Player-Taste aus (source "" = Quelle im Vordergrund).
func (a *app) Control(source, action string) error {
	s, err := a.src.target(source)
	if err != nil {
		return err
	}
	if len(s.Controls) == 0 {
		return fmt.Errorf("Quelle %q lässt sich von hier nicht steuern, bitte am abspielenden Gerät bedienen", s.Name)
	}
	if !slices.Contains(s.Controls, action) {
		return fmt.Errorf("Quelle %q kann gerade nur: %s", s.Name, strings.Join(s.Controls, ", "))
	}
	if ev := controlEvents[s.Name]; ev != "" {
		a.bus.Publish(ev, map[string]string{"action": action})
		return nil
	}
	return a.radioControl(action)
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

// ---- MQTT ----

// Beschriftung und Symbol der Player-Tasten in Home Assistant.
var controlButtons = map[string][2]string{
	ctlPlay:     {"Weiter", "mdi:play"},
	ctlPause:    {"Pause", "mdi:pause"},
	ctlNext:     {"Nächster", "mdi:skip-next"},
	ctlPrevious: {"Zurück", "mdi:skip-previous"},
}

// discoverControls legt die Tasten an; verfügbar sind sie nur, wenn die Quelle im Vordergrund sie kann.
func (m *mqttBridge) discoverControls(put func(comp, obj string, cfg map[string]any)) {
	for _, c := range controlNames {
		put("button", "source_"+c, map[string]any{
			"name": controlButtons[c][0], "icon": controlButtons[c][1],
			"command_topic": m.base + "/control/set", "payload_press": c,
			"availability_mode": "all",
			"availability": []map[string]string{
				{"topic": m.base + "/status"}, {"topic": m.base + "/control/" + c + "/available"},
			},
		})
	}
}

func (m *mqttBridge) publishControls() {
	s, _ := m.app.src.target("")
	for _, c := range controlNames {
		state := "offline"
		if slices.Contains(s.Controls, c) {
			state = "online"
		}
		m.publish("control/"+c+"/available", state, true)
	}
}

// controlCommand: Thema <base>/control/set mit play, pause, next oder previous.
func (m *mqttBridge) controlCommand(name, payload string) {
	if name != "control" {
		return
	}
	if err := m.app.Control("", payload); err != nil {
		logf("MQTT-Player-Taste %s: %v", payload, err)
	}
}
