package main

import (
	"context"
	"log"
	"maps"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Wer mit dem Sprachassistenten reden darf. Wyoming kennt keine Anmeldung: Wer sich verbindet, bekommt den Ton des Mikrofons
// und kann antworten. Darum gilt nur die Adresse von Home Assistant:
//
//	Verbindung ── Adresse unter "Sprachassistent" (Voice.Peer) ──────┐
//	           ── oder Rechner aus "Home Assistant" (HA.URL) ────────┴─► Mikrofon, Antwort, Timer
//	           ── sonst: abgewiesen; die Oberfläche fragt, ob das Home Assistant ist (Allow)
//
// Name und Fähigkeiten (describe) nennt der Lautsprecher jedem, sonst fände Home Assistant ihn beim Einrichten nicht.

const (
	peerLookupTimeout = 2 * time.Second
	maxWaiting        = 5 // so viele abgewiesene Adressen merkt er sich
)

var lookupHost = net.DefaultResolver.LookupIPAddr // austauschbar für Tests

// openEvents darf jeder schicken.
var openEvents = map[string]bool{"describe": true, "ping": true}

// peerIP: die Adresse der Gegenstelle ohne Port, IPv4 auch in IPv6-Schreibweise.
func peerIP(c net.Conn) net.IP {
	host, _, err := net.SplitHostPort(c.RemoteAddr().String())
	if err != nil {
		return nil
	}
	host, _, _ = strings.Cut(host, "%") // Zone: fe80::1%wlan0
	return net.ParseIP(host)
}

// peerHosts: die eingetragenen Adressen (IP oder Name).
func peerHosts(set Settings) []string {
	hosts := []string{set.Voice.Peer}
	if u, err := url.Parse(set.HA.URL); err == nil {
		hosts = append(hosts, u.Hostname())
	}
	return hosts
}

// peerAllowed: Gehört ip zu einer der eingetragenen Adressen?
func peerAllowed(ip net.IP, set Settings) bool {
	return slices.ContainsFunc(peerHosts(set), func(h string) bool { return h != "" && hostHas(h, ip) })
}

func hostHas(host string, ip net.IP) bool {
	if want := net.ParseIP(host); want != nil {
		return want.Equal(ip)
	}
	ctx, cancel := context.WithTimeout(context.Background(), peerLookupTimeout)
	defer cancel()
	found, err := lookupHost(ctx, host)
	if err != nil {
		return false
	}
	for _, a := range found {
		if a.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// may: Darf w dieses Ereignis schicken? Eine zugelassene Verbindung bleibt es, bis recheck sie schließt.
func (v *voiceSat) may(w *wyConn, event string) bool {
	if openEvents[event] || w.ok {
		return true
	}
	v.mu.Lock()
	v.admitted[w] = true // vor der Prüfung: eine Änderung währenddessen sieht recheck
	v.mu.Unlock()

	ip := peerIP(w.c)
	if w.ok = ip != nil && peerAllowed(ip, v.a.st.Snapshot()); w.ok {
		return true
	}
	v.mu.Lock()
	delete(v.admitted, w)
	v.mu.Unlock()
	v.ask(ip.String())
	return false
}

// ask merkt sich eine abgewiesene Adresse für die Rückfrage in der Oberfläche.
func (v *voiceSat) ask(ip string) {
	v.mu.Lock()
	known := slices.Contains(v.waiting, ip)
	if !known {
		v.waiting = append(v.waiting, ip)
		v.waiting = v.waiting[max(0, len(v.waiting)-maxWaiting):]
	}
	v.mu.Unlock()
	if known { // Home Assistant versucht es alle paar Sekunden wieder
		return
	}
	log.Printf("Sprachassistent: %s abgewiesen, nicht als Home Assistant eingetragen", ip)
	v.a.emit("voice", nil)
}

// Allow trägt eine abgewiesene Adresse ein; Home Assistant verbindet sich von selbst wieder.
func (v *voiceSat) Allow(addr string) error {
	v.mu.Lock()
	known := slices.Contains(v.waiting, addr)
	v.mu.Unlock()
	if !known {
		return errText("Diese Adresse wartet nicht auf eine Freigabe", "this address is not waiting for approval")
	}
	if err := v.a.st.Update(func(s *Settings) { s.Voice.Peer = addr }); err != nil {
		return err
	}
	v.checkHosts()
	v.a.emit("settings", nil)
	return nil
}

// watchHosts prüft neu, sobald sich eine der Adressen ändert.
func (v *voiceSat) watchHosts() {
	v.hosts = peerHosts(v.a.st.Snapshot())
	v.a.Listen(func(kind string, _ map[string]any) {
		if kind == "settings" {
			go v.checkHosts() // fragt vielleicht das DNS
		}
	})
}

// checkHosts: Nach anderen Einstellungen wird nicht neu geprüft. Antwortet das DNS gerade nicht, wäre Home Assistant sonst nach
// jedem Speichern getrennt.
func (v *voiceSat) checkHosts() {
	v.hostsMu.Lock() // auch um das Lesen: ein überholter Aufruf darf keinen alten Stand merken
	hosts := peerHosts(v.a.st.Snapshot())
	same := slices.Equal(hosts, v.hosts)
	v.hosts = hosts
	v.hostsMu.Unlock()
	if !same {
		v.recheck()
	}
}

// recheck gilt nach einer Änderung der Adressen: trennt, wer nicht mehr darf, und beendet erledigte Rückfragen.
func (v *voiceSat) recheck() {
	set := v.a.st.Snapshot()
	v.mu.Lock()
	open, waiting := slices.Collect(maps.Keys(v.admitted)), slices.Clone(v.waiting)
	v.mu.Unlock()
	for _, w := range open {
		if !peerAllowed(peerIP(w.c), set) {
			w.c.Close()
		}
	}

	answered := slices.ContainsFunc(waiting, func(ip string) bool { return peerAllowed(net.ParseIP(ip), set) })
	if !answered {
		return
	}
	v.mu.Lock()
	v.waiting = nil // die übrigen waren nicht Home Assistant; wer es wieder versucht, wird wieder gefragt
	v.mu.Unlock()
	v.a.emit("voice", nil)
}

// checkPeer verlangt eine Adresse oder einen Namen ohne "http://" und Port.
func checkPeer(p string) error {
	if strings.ContainsAny(p, " \t/@") || (strings.Contains(p, ":") && net.ParseIP(p) == nil) {
		return errText("Adresse von Home Assistant ohne http:// und Port, z. B. 192.168.1.10", "address of Home Assistant without http:// and port, e.g. 192.168.1.10")
	}
	return nil
}
