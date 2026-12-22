package main

import (
	"encoding/json"
	"errors"
	"log"
	"sync"

	"leuchtfeuer/lfbus"
)

// Anbindung an leuchtfeuerd über den lokalen Bus (src/lfbus), auf jedem Zielgerät gleich:
//   - Lautstärke und Stumm führt leuchtfeuerd (auf dem Invoke mit Drehrad und LEDs).
//     Ereignis "volume" -> RECEIVER_STATUS an die Sender; Regler am Sender -> POST /volume.
//   - Zustand und Titel gehen als POST /source {name: "cast", ...} an leuchtfeuerd ("Läuft gerade", Home Assistant).
//   - Ereignis "cast-control": Pause/Weiter aus Weboberfläche, Home Assistant oder MQTT.
//   - Ereignis "claim": eine andere Quelle beginnt zu spielen, Cast hält an (Quellen-Regel "last").

type busLink struct {
	c *lfbus.Client

	connected func() bool                       // Bus verbunden
	post      func(path string, body any) error // POST an leuchtfeuerd
	mu        sync.Mutex
	vol       int
	mute      bool
	known     bool
	last      string
}

var errNoBus = errors.New("leuchtfeuerd nicht verbunden")

var bus = newBusLink(lfbus.New(lfbus.DefaultPath()))

func newBusLink(c *lfbus.Client) *busLink {
	return &busLink{c: c, connected: c.Connected,
		post: func(path string, body any) error { return c.Post(path, body, nil) }}
}

func (u *busLink) start() {
	u.c.On("volume", func(b json.RawMessage) {
		var v lfbus.Volume
		if json.Unmarshal(b, &v) != nil || !v.Known {
			return
		}
		u.mu.Lock()
		changed := !u.known || u.vol != v.Volume || u.mute != v.Muted
		u.vol, u.mute, u.known = v.Volume, v.Muted, true
		u.mu.Unlock()
		if changed {
			broadcastReceiver()
			srv.broadcast(transportID, nsMedia, mediaStatus(0))
		}
	})
	u.c.On("claim", func(b json.RawMessage) {
		var v lfbus.Claim
		if json.Unmarshal(b, &v) == nil && v.Source != "" && v.Source != "cast" {
			pl.pause()
		}
	})
	u.c.On("cast-control", func(b json.RawMessage) {
		var v lfbus.Action
		if json.Unmarshal(b, &v) == nil {
			pl.control(v.Action)
		}
	})
	go u.c.Run()
}

func (u *busLink) get() (int, bool, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.vol, u.mute, u.known && u.connected()
}

func (u *busLink) setVolume(target int) {
	if err := u.post("/volume", map[string]int{"volume": target}); err != nil {
		log.Printf("Lautstärke: %v", err)
	}
}

func (u *busLink) setMute(m bool) {
	if err := u.post("/volume", map[string]bool{"muted": m}); err != nil {
		log.Printf("Stumm: %v", err)
	}
}

// reportState meldet Zustand und Titel an leuchtfeuerd (nur bei Änderung).
func (u *busLink) reportState() {
	st := pl.report()
	key := st["state"].(string) + "|" + st["title"].(string) + "|" + st["artist"].(string)
	u.mu.Lock()
	same := key == u.last
	u.last = key
	u.mu.Unlock()
	if same {
		return
	}
	body := map[string]any{"name": "cast"}
	for k, v := range st {
		body[k] = v
	}
	if err := u.post("/source", body); err != nil {
		log.Printf("Zustand melden: %v", err)
	}
}
