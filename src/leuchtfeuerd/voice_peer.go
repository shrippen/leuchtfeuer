package main

import (
	"context"
	"log"
	"net"
	"net/url"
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

const peerLookupTimeout = 2 * time.Second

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

// peerAllowed: Gehört ip zu einer der eingetragenen Adressen (IP oder Name)?
func peerAllowed(ip net.IP, set Settings) bool {
	hosts := []string{set.Voice.Peer}
	if u, err := url.Parse(set.HA.URL); err == nil {
		hosts = append(hosts, u.Hostname())
	}
	for _, h := range hosts {
		if h != "" && hostHas(h, ip) {
			return true
		}
	}
	return false
}

func hostHas(host string, ip net.IP) bool {
	if want := net.ParseIP(host); want != nil {
		return want.Equal(ip)
	}
	ctx, cancel := context.WithTimeout(context.Background(), peerLookupTimeout)
	defer cancel()
	found, err := net.DefaultResolver.LookupIPAddr(ctx, host)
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

// admit prüft die Gegenstelle und merkt sich eine abgewiesene für die Rückfrage in der Oberfläche.
func (v *voiceSat) admit(w *wyConn) bool {
	ip := peerIP(w.c)
	if ip != nil && peerAllowed(ip, v.a.st.Snapshot()) {
		return true
	}
	v.mu.Lock()
	news := v.waiting != ip.String()
	v.waiting = ip.String()
	v.mu.Unlock()
	if news { // Home Assistant versucht es alle paar Sekunden wieder
		log.Printf("Sprachassistent: %s abgewiesen, nicht als Home Assistant eingetragen", ip)
		v.a.emit("voice", nil)
	}
	return false
}

// Allow trägt die Adresse ein, die zuletzt abgewiesen wurde; Home Assistant verbindet sich von selbst wieder.
func (v *voiceSat) Allow(addr string) error {
	v.mu.Lock()
	known := addr != "" && addr == v.waiting
	v.mu.Unlock()
	if !known {
		return errText("Diese Adresse wartet nicht auf eine Freigabe", "this address is not waiting for approval")
	}
	if err := v.a.st.Update(func(s *Settings) { s.Voice.Peer = addr }); err != nil {
		return err
	}
	v.recheck()
	v.a.emit("settings", nil)
	return nil
}

// recheck gilt nach einer Änderung der Adressen: trennt, wer nicht mehr darf, und vergisst eine erledigte Rückfrage.
func (v *voiceSat) recheck() {
	set := v.a.st.Snapshot()
	v.mu.Lock()
	act, waiting := v.active, v.waiting
	v.mu.Unlock()
	if act != nil && act.c != nil && !peerAllowed(peerIP(act.c), set) {
		act.c.Close()
	}
	if waiting == "" || !peerAllowed(net.ParseIP(waiting), set) {
		return
	}
	v.mu.Lock()
	if v.waiting == waiting {
		v.waiting = ""
	}
	v.mu.Unlock()
}

// checkPeer verlangt eine Adresse oder einen Namen ohne "http://" und Port.
func checkPeer(p string) error {
	if strings.ContainsAny(p, " \t/@") || (strings.Contains(p, ":") && net.ParseIP(p) == nil) {
		return errText("Adresse von Home Assistant ohne http:// und Port, z. B. 192.168.1.10", "address of Home Assistant without http:// and port, e.g. 192.168.1.10")
	}
	return nil
}
