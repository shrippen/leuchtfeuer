package main

import (
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
)

// fakeMdns hält fest, was gerade unter welcher Adresse angemeldet ist.
type fakeMdns struct {
	addr string
	on   []string // "Dienst@Adresse"
	log  []string
	fail int
}

func (f *fakeMdns) hub() *mdnsHub {
	return &mdnsHub{addrs: func() string { return f.addr }, register: func(s mdnsService) (func(), error) {
		if f.fail > 0 {
			f.fail--
			return nil, errors.New("kein Netz")
		}
		e := s.Type + "@" + f.addr
		f.on, f.log = append(f.on, e), append(f.log, "an "+e)
		return func() {
			f.on, f.log = slices.DeleteFunc(f.on, func(o string) bool { return o == e }), append(f.log, "ab "+e)
		}, nil
	}}
}

// Kommt das WLAN nach Docker, dürfen Weboberfläche, Sprachassistent und Sendspin nur noch die neue Adresse nennen.
func TestMdnsFollowsAddress(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	f := &fakeMdns{addr: "172.17.0.1"}
	p := newPeerHub(ta.app)
	p.mdns = f.hub()
	p.Announce(80, false)
	p.AnnounceWyoming(10700)
	ta.spin.announce = p.AnnounceSendspin
	ta.spin.Report(sendspinReport{Port: 8928})
	for _, addr := range []string{"172.17.0.1", "192.168.7.2", "", "192.168.7.3"} {
		f.addr = addr
		p.mdns.sync()
		var want []string
		for _, s := range []string{"_leuchtfeuer._tcp", "_wyoming._tcp", "_sendspin._tcp"} {
			if addr != "" {
				want = append(want, s+"@"+addr)
			}
		}
		if !slices.Equal(f.on, want) {
			t.Fatalf("Adresse %q: angemeldet %q, erwartet %q", addr, f.on, want)
		}
	}
	// beim Wechsel erst alle ab, dann an
	if l := strings.Join(f.log[3:9], ","); strings.LastIndex(l, "ab ") > strings.Index(l, "an ") {
		t.Fatalf("Reihenfolge beim Wechsel: %s", l)
	}
}

// Ohne Änderung bleibt eine Anmeldung stehen, eine gescheiterte wird wiederholt, eine abgemeldete kommt nicht wieder.
func TestMdnsRetryAndStop(t *testing.T) {
	f := &fakeMdns{addr: "192.168.7.2", fail: 1}
	h := f.hub()
	stop := h.Announce(mdnsService{Type: "a"})
	if len(f.on) != 0 {
		t.Fatalf("trotz Fehler angemeldet: %q", f.on)
	}
	h.sync()
	h.sync()
	next := h.Announce(mdnsService{Type: "a"})
	stop() // die alte Abmeldung trifft nicht die neue Anmeldung
	stop()
	h.sync()
	next()
	f.addr = "192.168.7.3"
	h.sync()
	if got := strings.Join(f.log, ","); got != "an a@192.168.7.2,an a@192.168.7.2,ab a@192.168.7.2,ab a@192.168.7.2" {
		t.Fatalf("Verlauf: %s", got)
	}
}

// Am Kabel hat das WLAN keine Adresse: Dann gilt die Anmeldung für alle Schnittstellen.
func TestMdnsIfaceNeedsAddress(t *testing.T) {
	v4 := &net.IPNet{IP: net.IPv4(192, 168, 7, 2), Mask: net.CIDRMask(24, 32)}
	v6 := &net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)}
	if hasIPv4(nil) || hasIPv4([]net.Addr{v6}) {
		t.Fatal("Schnittstelle ohne IPv4-Adresse gewählt")
	}
	if !hasIPv4([]net.Addr{v6, v4}) {
		t.Fatal("Schnittstelle mit Adresse verworfen")
	}
}
