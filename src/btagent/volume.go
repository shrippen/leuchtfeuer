package main

import (
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"leuchtfeuer/lfbus"
)

// Lautstärke: Die Lautstärke des Geräts und die Handy-Lautstärke (AVRCP-Absolutvolumen, bei bluez-alsa die
// Eigenschaft Volume des PCM, 0..127 je Kanal) bilden eine gemeinsame Lautstärke. Maßgeblich ist leuchtfeuerd
// (0..100 %; auf dem Invoke führt sie die Hersteller-Software, Drehrad und LEDs inklusive): Änderungen kommen als
// Ereignis "volume" über den lokalen Bus, Änderungen am Handy gehen als POST /volume zurück.
// bluealsa läuft mit --a2dp-volume und dämpft nicht selbst. Das Gerät ist Master: verbindet sich ein
// Handy, bekommt es den Wert des Geräts.

var errNotConnected = errors.New("leuchtfeuerd nicht verbunden")

// bluealsa (v3.1): Transport des Empfangs-PCM, Signale des Managers.
const (
	a2dpSink     = "A2DP-sink"
	sigPCMAdded  = "org.bluealsa.Manager1.PCMAdded"
	sigPCMRemove = "org.bluealsa.Manager1.PCMRemoved"
)

func musicToPhone(n int) int { return (n*127 + 50) / 100 }
func phoneToMusic(p int) int { return (p*100 + 63) / 127 }

type volState struct {
	mu        sync.Mutex
	cur       int // Lautstärke der Gruppe "music" in % (-1 = unbekannt)
	lastPhone int // zuletzt bekannter Wert am Handy (0..127, -1 = unbekannt)
	pcm       dbus.ObjectPath
	toPhone   func(pcm dbus.ObjectPath, p int) // setzt die Handy-Lautstärke
	toDevice  func(n int) error                // setzt die Lautstärke des Geräts

	sentPhone  echoes    // ans Handy gesetzte Werte (0..127)
	sentDevice echoes    // ans Gerät gesetzte Werte (%)
	lastSent   time.Time // letzte eigene Änderung, Gerät oder Handy
	connected  time.Time // Zeitpunkt, zu dem das Handy verbunden wurde
}

var vs = newVolState(setPhone, postVolume)

func newVolState(toPhone func(dbus.ObjectPath, int), toDevice func(int) error) *volState {
	return &volState{cur: -1, lastPhone: -1, toPhone: toPhone, toDevice: toDevice,
		sentPhone: echoes{}, sentDevice: echoes{}}
}

// postVolume setzt die Lautstärke des Geräts über leuchtfeuerd.
func postVolume(n int) error {
	if !lf.Connected() {
		return errNotConnected
	}
	return lf.Post("/volume", map[string]int{"volume": n}, nil)
}

// findPCM liefert den Pfad des A2DP-Empfangs-PCM (leer, wenn kein Handy verbunden ist).
func findPCM() dbus.ObjectPath {
	var pcms map[dbus.ObjectPath]map[string]dbus.Variant
	if err := bus.Object("org.bluealsa", "/org/bluealsa").Call("org.bluealsa.Manager1.GetPCMs", 0).Store(&pcms); err != nil {
		return ""
	}
	for p, props := range pcms {
		if t, _ := props["Transport"].Value().(string); t == a2dpSink {
			return p
		}
	}
	return ""
}

func setPhone(pcm dbus.ObjectPath, p int) {
	packed := uint16(p)<<8 | uint16(p)
	err := bus.Object("org.bluealsa", pcm).Call("org.freedesktop.DBus.Properties.Set", 0,
		"org.bluealsa.PCM1", "Volume", dbus.MakeVariant(packed)).Err
	if err != nil {
		log.Printf("Handy-Lautstärke setzen: %v", err)
	}
}

// lf: lokaler Bus von leuchtfeuerd (src/lfbus); verbindet selbst neu.
var lf = lfbus.New(lfbus.DefaultPath())

// setupBus meldet die Ereignisse an: Lautstärke, Bluetooth-Taste, Befehle der Weboberfläche, Vorrang anderer Quellen.
func setupBus() {
	lf.On("volume", func(b json.RawMessage) {
		var v lfbus.Volume
		if json.Unmarshal(b, &v) == nil && v.Known {
			vs.onVolume(v.Volume)
		}
	})
	lf.On("button", func(b json.RawMessage) {
		var v lfbus.Button
		if json.Unmarshal(b, &v) == nil && v.Name == "bluetooth" {
			pw.toggle(*window)
		}
	})
	// Befehle von leuchtfeuerd (Weboberfläche, Home Assistant)
	lf.On("bt-pairing", func(b json.RawMessage) {
		var v lfbus.Action
		if json.Unmarshal(b, &v) == nil && v.Action != "" {
			pw.Set(v.Action, *window)
		}
	})
	lf.On("bt-control", func(b json.RawMessage) {
		var v lfbus.Action
		if json.Unmarshal(b, &v) == nil && v.Action != "" {
			media.control(v.Action)
		}
	})
	// Eine andere Quelle beginnt zu spielen (Quellen-Regel "last"): Handy anhalten.
	// Ausgabe an einen Bluetooth-Lautsprecher (sink.go)
	lf.On("bt-sink", func(b json.RawMessage) {
		var v lfbus.Action
		if json.Unmarshal(b, &v) == nil && v.Action != "" {
			go sinks.command(v)
		}
	})
	lf.On("claim", func(b json.RawMessage) {
		var v lfbus.Claim
		if json.Unmarshal(b, &v) == nil && v.Source != "" && v.Source != "bluetooth" {
			media.control("pause")
		}
	})
	go lf.Run()
}

// echoWindow: so lange gilt ein selbst gesetzter Wert als Echo. Gerät und Handy melden verspätet; ändert
// das Handy schnell mehrere Stufen (42, 51, 57/127), kommen die Echos des Geräts (33, 40, 45 %) erst danach.
// Ohne dieses Fenster gingen sie als neue Änderung ans Handy zurück, und die Werte kreisten endlos.
const echoWindow = 2 * time.Second

// echoes: selbst gesetzte Werte mit Zeitpunkt.
type echoes map[int]time.Time

// echo meldet, ob v ein selbst gesetzter Wert innerhalb von echoWindow ist; räumt Abgelaufenes ab.
func (e echoes) echo(v int, now time.Time) bool {
	for k, t := range e {
		if now.Sub(t) > echoWindow {
			delete(e, k)
		}
	}
	_, ok := e[v]
	return ok
}

// sendPhone merkt sich den Wert fürs Handy als eigenen (Aufruf mit gehaltenem mu) und liefert ihn.
func (s *volState) sendPhone(n int, now time.Time) int {
	p := musicToPhone(n)
	s.lastPhone = p
	s.sentPhone[p] = now
	s.lastSent = now
	return p
}

// onVolume: das Gerät (Drehrad, Weboberfläche ...) hat die Lautstärke geändert.
func (s *volState) onVolume(n int) {
	now := time.Now()
	s.mu.Lock()
	first := s.cur < 0
	pcm, last := s.pcm, s.lastPhone

	// Echo: cur hält schon das neueste Ziel aus onPhone; ein spätes Echo einer früheren Stufe darf es nicht
	// zurücksetzen (51, 57, 51 am Handy: das Echo 40 % vor der letzten Stufe).
	echo := s.sentDevice.echo(n, now)
	if !echo {
		s.cur = n
	}
	push := pcm != "" && !echo && (last < 0 || phoneToMusic(last) != n)
	p := last
	if push {
		p = s.sendPhone(n, now)
	}
	s.mu.Unlock()

	if first {
		log.Printf("Lautstärke %d %%", n)
	}
	if push {
		log.Printf("Gerät %d %% -> Handy %d/127", n, p)
		s.toPhone(pcm, p)
	}
}

// onPhone verarbeitet eine Änderung der Handy-Lautstärke.
func (s *volState) onPhone(p int) {
	now := time.Now()
	s.mu.Lock()
	if s.pcm == "" {
		s.mu.Unlock()
		return // kein Handy verbunden: Startwert des Handys ist keine Änderung
	}
	known := p == s.lastPhone
	s.lastPhone = p

	// Kurz nach dem Verbinden meldet das Handy noch seinen alten Wert; der Abgleich holt es aufs Gerät.
	settling := now.Sub(s.connected) <= echoWindow
	if known || settling || s.sentPhone.echo(p, now) {
		s.mu.Unlock()
		return // Echo unserer eigenen Änderung oder alter Wert gleich nach dem Verbinden
	}

	// Ziel gleich vormerken: Folgestufen vergleichen mit ihm, nicht mit dem noch ausstehenden Echo.
	target := phoneToMusic(p)
	cur := s.cur
	if cur >= 0 && target != cur {
		s.cur = target
		s.sentDevice[target] = now
		s.lastSent = now
	}
	s.mu.Unlock()

	if cur < 0 || target == cur {
		return
	}
	if err := s.toDevice(target); err != nil {
		log.Printf("Lautstärke setzen: %v", err)

		// Gerät hat den Wert nicht übernommen: alten Wert zurück, damit der Abgleich das Handy zurückholt.
		s.mu.Lock()
		if s.cur == target {
			s.cur = cur
		}
		s.mu.Unlock()
		return
	}
	log.Printf("Handy %d/127 -> Gerät %d %%", p, target)
}

// onTick: Handy verbunden oder getrennt; nach Ruhe Handy auf den Wert des Geräts bringen (Gerät ist Master).
func (s *volState) onTick(pcm dbus.ObjectPath, now time.Time) {
	s.mu.Lock()
	changed := pcm != s.pcm
	s.pcm = pcm
	if changed {
		s.lastPhone = -1
		s.connected = now
	}
	cur, last := s.cur, s.lastPhone
	quiet := now.Sub(s.lastSent) > echoWindow
	differs := last >= 0 && phoneToMusic(last) != cur
	push := pcm != "" && cur >= 0 && (changed || (quiet && differs))
	p := last
	if push {
		p = s.sendPhone(cur, now)
	}
	s.mu.Unlock()

	if !push {
		return
	}
	if changed {
		log.Printf("Handy verbunden (%s): Gerät %d %% -> Handy %d/127", pcm, cur, p)
	} else {
		log.Printf("Abgleich: Gerät %d %% -> Handy %d/127", cur, p)
	}
	s.toPhone(pcm, p)
}

// onRemoved: das PCM verschwindet (Handy getrennt), auch wenn es gleich unter demselben Pfad wiederkommt.
func (s *volState) onRemoved(pcm dbus.ObjectPath) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if pcm != s.pcm {
		return
	}
	s.pcm = ""
	s.lastPhone = -1
}

// onAdded: ein A2DP-PCM erscheint (Handy verbunden); wie onTick bei neuem Pfad.
func (s *volState) onAdded(pcm dbus.ObjectPath, now time.Time) {
	s.onRemoved(pcm)
	s.onTick(pcm, now)
}

func volumeLoop() {
	sigs := make(chan *dbus.Signal, 32)
	bus.Signal(sigs)
	if err := bus.AddMatchSignal(dbus.WithMatchSender("org.bluealsa"),
		dbus.WithMatchInterface("org.freedesktop.DBus.Properties"),
		dbus.WithMatchMember("PropertiesChanged")); err != nil {
		log.Printf("Match: %v", err)
	}
	// Trennen und Verbinden unter demselben Pfad binnen eines Ticks sieht onTick nicht.
	if err := bus.AddMatchSignal(dbus.WithMatchSender("org.bluealsa"),
		dbus.WithMatchInterface("org.bluealsa.Manager1")); err != nil {
		log.Printf("Match: %v", err)
	}
	tick := time.NewTicker(time.Second)
	for {
		select {
		case sg := <-sigs:
			if sg.Name == sigPCMAdded || sg.Name == sigPCMRemove {
				onManager(sg)
				continue
			}
			if len(sg.Body) < 2 || !strings.HasPrefix(string(sg.Path), "/org/bluealsa/") {
				continue
			}
			if iface, _ := sg.Body[0].(string); iface != "org.bluealsa.PCM1" {
				continue
			}
			props, _ := sg.Body[1].(map[string]dbus.Variant)
			if v, ok := props["Volume"]; ok {
				packed, _ := v.Value().(uint16)
				vs.onPhone(int(packed>>8) & 0x7f)
			}
		case <-tick.C:
			vs.onTick(findPCM(), time.Now())
		}
	}
}

// onManager verarbeitet PCMAdded und PCMRemoved von bluealsa.
func onManager(sg *dbus.Signal) {
	if len(sg.Body) < 1 {
		return
	}
	pcm, _ := sg.Body[0].(dbus.ObjectPath)
	if sg.Name == sigPCMRemove {
		vs.onRemoved(pcm)
		return
	}
	if len(sg.Body) < 2 {
		return
	}
	props, _ := sg.Body[1].(map[string]dbus.Variant)
	if t, _ := props["Transport"].Value().(string); t == a2dpSink {
		vs.onAdded(pcm, time.Now())
	}
}
