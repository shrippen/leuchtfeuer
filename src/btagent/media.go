package main

import (
	"log"
	"reflect"
	"sort"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

// Wiedergabe am Handy über AVRCP (BlueZ org.bluez.MediaPlayer1): Titel, Interpret, Album und Zustand gehen als
// POST /source {name: "bluetooth", state, title, artist, album} über den lokalen Bus an leuchtfeuerd (Anzeige "Läuft gerade",
// Home Assistant, Quellen-Regel), dazu controls: die Player-Tasten, die gerade wirken (nur mit AVRCP-Player). Befehle kommen als Ereignis "bt-control" ("pause" | "play" | "stop" | "next" | "previous").

type mediaState struct {
	mu     sync.Mutex
	player dbus.ObjectPath
	last   map[string]any

	// Nähte für Tests; nil heißt BlueZ.
	readObjects func() (mediaObjects, error)
	callControl func(dbus.ObjectPath, string) error
}

var media = &mediaState{}

type mediaObjects map[dbus.ObjectPath]map[string]map[string]dbus.Variant

const (
	ifaceTransport = "org.bluez.MediaTransport1"
	ifacePlayer    = "org.bluez.MediaPlayer1"
	ifaceControl   = "org.bluez.MediaControl1"
	a2dpSinkUUID   = "0000110b-0000-1000-8000-00805f9b34fb"
	// Transport "active": Strom erfasst und abgeholt. "pending" (Handy startet, noch nicht abgeholt) und "idle" zählen nicht.
	transportActive = "active"
)

func bluezMediaObjects() (mediaObjects, error) {
	var objs mediaObjects
	err := bus.Object(bluez, "/").Call("org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&objs)
	return objs, err
}

// snapshot liest BlueZ einmal und wählt Player und Zustand.
func (m *mediaState) snapshot() (dbus.ObjectPath, map[string]any, error) {
	read := m.readObjects
	if read == nil {
		read = bluezMediaObjects
	}
	objs, err := read()
	if err != nil {
		return "", nil, err
	}
	m.mu.Lock()
	previous := m.player
	m.mu.Unlock()
	player, state := selectMedia(objs, previous)
	return player, state, nil
}

// scanMedia sammelt Geräte mit aktivem eingehendem A2DP-Transport und die Player je Gerät (Pfade sortiert).
func scanMedia(objs mediaObjects) (map[dbus.ObjectPath]bool, map[dbus.ObjectPath]dbus.ObjectPath, []dbus.ObjectPath) {
	active := map[dbus.ObjectPath]bool{}
	players := map[dbus.ObjectPath]dbus.ObjectPath{}
	var paths []dbus.ObjectPath

	for p, ifs := range objs {
		if tr, ok := ifs[ifaceTransport]; ok {
			uuid, _ := tr["UUID"].Value().(string)
			state, _ := tr["State"].Value().(string)
			device, _ := tr["Device"].Value().(dbus.ObjectPath)
			if device != "" && strings.EqualFold(uuid, a2dpSinkUUID) && state == transportActive {
				active[device] = true
			}
		}
		mp, ok := ifs[ifacePlayer]
		if !ok {
			continue
		}
		device, _ := mp["Device"].Value().(dbus.ObjectPath)
		if device == "" {
			continue
		}
		players[p] = device
		paths = append(paths, p)
	}
	sort.Slice(paths, func(i, j int) bool { return paths[i] < paths[j] })
	return active, players, paths
}

// pickDevice: ein Gerät mit Ton hier, das bisherige bevorzugt; sonst das bisherige, sonst das erste.
func pickDevice(active map[dbus.ObjectPath]bool, players map[dbus.ObjectPath]dbus.ObjectPath, paths []dbus.ObjectPath, previous dbus.ObjectPath) dbus.ObjectPath {
	prevDevice := players[previous]
	if active[prevDevice] {
		return prevDevice
	}
	var best dbus.ObjectPath
	for d := range active {
		if best == "" || d < best {
			best = d
		}
	}
	if best != "" {
		return best
	}
	if prevDevice != "" {
		return prevDevice
	}
	if len(paths) > 0 {
		return players[paths[0]]
	}
	return ""
}

// pickPlayer: Player des Geräts; der bisherige bleibt, sonst der von BlueZ adressierte, sonst der erste.
func pickPlayer(objs mediaObjects, players map[dbus.ObjectPath]dbus.ObjectPath, paths []dbus.ObjectPath, previous, device dbus.ObjectPath) dbus.ObjectPath {
	if device == "" {
		return ""
	}
	addressed, _ := objs[device][ifaceControl]["Player"].Value().(dbus.ObjectPath)
	if addressed != "" && players[addressed] == device {
		return addressed
	}
	if players[previous] == device {
		return previous
	}
	for _, p := range paths {
		if players[p] == device {
			return p
		}
	}
	return ""
}

// selectMedia wählt Player und Zustand. AVRCP beschreibt den Player des Handys, auch wenn dessen Ton über AirPlay geht;
// "playing" gilt nur bei aktivem eingehendem A2DP-Transport desselben Geräts (Device), sonst "paused".
func selectMedia(objs mediaObjects, previous dbus.ObjectPath) (dbus.ObjectPath, map[string]any) {
	active, players, paths := scanMedia(objs)
	device := pickDevice(active, players, paths, previous)
	player := pickPlayer(objs, players, paths, previous, device)

	state := map[string]any{"state": "idle", "title": "", "artist": "", "album": ""}
	if player == "" {
		// Ton ohne AVRCP-Player: Anspruch bleibt, Titel fehlen.
		if active[device] {
			state["state"] = "playing"
		}
		return player, state
	}

	mp := objs[player][ifacePlayer]
	switch st, _ := mp["Status"].Value().(string); st {
	case "playing", "forward-seek", "reverse-seek", "buffering":
		state["state"] = "paused"
		if active[device] {
			state["state"] = "playing"
		}
	case "paused":
		state["state"] = "paused"
	}
	state["controls"] = playerControls(mp, state["state"].(string))
	if tr, ok := mp["Track"].Value().(map[string]dbus.Variant); ok {
		for k, key := range map[string]string{"Title": "title", "Artist": "artist", "Album": "album"} {
			if v, _ := tr[k].Value().(string); v != "" {
				state[key] = v
			}
		}
	}
	return player, state
}

// playerControls: Tasten für den Zustand. Spielt das Handy laut AVRCP, aber nicht hierher (Status playing, hier
// "paused"), gibt es keine: die Befehle träfen die Wiedergabe an einem anderen Gerät.
func playerControls(mp map[string]dbus.Variant, state string) []string {
	status, _ := mp["Status"].Value().(string)
	switch {
	case state == "playing":
		return []string{"pause", "next", "previous"}
	case state == "paused" && status == "paused":
		return []string{"play", "next", "previous"}
	}
	return []string{}
}

// poll liest den Player des verbundenen Handys und meldet Änderungen.
func (m *mediaState) poll() {
	player, state, err := m.snapshot()
	if err != nil {
		return
	}
	m.mu.Lock()
	m.player = player
	changed := !sameState(m.last, state)
	if changed {
		m.last = state
	}
	m.mu.Unlock()
	if changed {
		body := map[string]any{"name": "bluetooth"}
		for k, v := range state {
			body[k] = v
		}
		if err := lf.Post("/source", body, nil); err != nil {
			log.Printf("Zustand melden: %v", err)
		}
	}
}

func sameState(a, b map[string]any) bool { return reflect.DeepEqual(a, b) }

// control schickt einen AVRCP-Befehl an das Handy.
func (m *mediaState) control(action string) {
	method := map[string]string{"pause": "Pause", "play": "Play", "stop": "Stop", "next": "Next", "previous": "Previous"}[action]
	if method == "" {
		return
	}
	// Der Anspruch kann zwischen zwei Polls kommen, nachdem das Handy den Ausgang gewechselt hat:
	// Zustand neu lesen, sonst pausiert ein veralteter Status eine neue AirPlay-Sitzung.
	p, state, err := m.snapshot()
	if err != nil || p == "" {
		return
	}
	if action == "pause" && state["state"] != "playing" {
		return
	}
	call := m.callControl
	if call == nil {
		call = func(p dbus.ObjectPath, method string) error {
			return bus.Object(bluez, p).Call("org.bluez.MediaPlayer1."+method, 0).Err
		}
	}
	if err := call(p, method); err != nil {
		log.Printf("AVRCP %s: %v", method, err)
		return
	}
	log.Printf("AVRCP %s an %s", method, p)
}
