package main

import (
	"context"
	"log"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"
)

// mDNS-Anmeldungen dieses Geräts an einer Stelle: Weboberfläche (_leuchtfeuer._tcp), Sprachassistent (_wyoming._tcp) und
// Sendspin (_sendspin._tcp). zeroconf legt die Adressen beim Anmelden fest, und alle Dienste teilen sich den Rechnernamen:
// Eine einzige Anmeldung mit alter Adresse verfälscht auch die anderen. Ändern sich die Adressen (WLAN kommt nach Docker,
// neue Adresse vom Router), meldet mdnsHub deshalb alle ab und neu an; ohne IPv4-Adresse gibt es keine.
//
//	Announce ──► want ──┐
//	Adressen alle 10 s ─┴─► sync ──► zeroconf

const mdnsCheck = 10 * time.Second // so oft vergleicht Run die Adressen

type mdnsService struct {
	Instance string
	Type     string // z. B. _leuchtfeuer._tcp
	Port     int
	Text     []string
}

type mdnsHub struct {
	mu   sync.Mutex
	want []*mdnsEntry
	at   string // Adressen, unter denen die laufenden Anmeldungen gelten

	addrs    func() string                     // Adressen des Geräts; "" = kein Netz
	register func(mdnsService) (func(), error) // liefert die Abmeldung
}

type mdnsEntry struct {
	mdnsService
	stop func() // nil = gerade nicht angemeldet
	err  string // letzter Fehler, damit das Protokoll ihn nur einmal nennt
}

func newMdnsHub() *mdnsHub {
	return &mdnsHub{addrs: mdnsAddrs, register: mdnsRegister}
}

// Announce meldet einen Dienst an und hält ihn aktuell, bis die gelieferte Funktion ihn abmeldet.
func (h *mdnsHub) Announce(s mdnsService) (stop func()) {
	e := &mdnsEntry{mdnsService: s}
	h.mu.Lock()
	h.want = append(h.want, e)
	h.mu.Unlock()
	h.sync()
	return func() { h.drop(e) }
}

func (h *mdnsHub) drop(e *mdnsEntry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.want = slices.DeleteFunc(h.want, func(o *mdnsEntry) bool { return o == e })
	e.end()
}

// Run hält die Anmeldungen aktuell und wiederholt gescheiterte.
func (h *mdnsHub) Run() {
	for range time.Tick(mdnsCheck) {
		h.sync()
	}
}

func (h *mdnsHub) sync() {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := h.addrs()
	if at != h.at {
		// erst alle ab, dann an: Dazwischen darf keine Anmeldung noch die alte Adresse nennen
		for _, e := range h.want {
			e.end()
		}
		h.at = at
	}
	if at == "" {
		return
	}
	for _, e := range h.want {
		if e.stop == nil {
			e.begin(h.register)
		}
	}
}

// begin und end: nur unter mdnsHub.mu aufrufen.
func (e *mdnsEntry) begin(register func(mdnsService) (func(), error)) {
	stop, err := register(e.mdnsService)
	if err == nil {
		e.stop, e.err = stop, ""
		return
	}
	if e.err != err.Error() {
		e.err = err.Error()
		log.Printf("mDNS (%s): %v", e.Type, err)
	}
}

func (e *mdnsEntry) end() {
	if e.stop != nil {
		e.stop()
		e.stop = nil
	}
}

func mdnsRegister(s mdnsService) (func(), error) {
	srv, err := zeroconf.Register(s.Instance, s.Type, "local.", s.Port, s.Text, mdnsIfaces())
	if err != nil {
		return nil, err
	}
	return srv.Shutdown, nil
}

// browseMDNS sucht d lang nach dem Dienst-Typ und gibt jede Antwort an take; bei der Rückkehr ist take fertig.
func browseMDNS(typ string, d time.Duration, take func(*zeroconf.ServiceEntry)) error {
	r, err := zeroconf.NewResolver(zeroconf.SelectIfaces(mdnsIfaces()), zeroconf.SelectIPTraffic(zeroconf.IPv4))
	if err != nil {
		return err
	}
	entries := make(chan *zeroconf.ServiceEntry, 16)
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	done := make(chan struct{})
	go func() {
		for e := range entries {
			take(e)
		}
		close(done)
	}()
	if err := r.Browse(ctx, typ, "local.", entries); err != nil {
		return err
	}
	<-ctx.Done()
	<-done
	return nil
}

func hasIPv4(addrs []net.Addr) bool {
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
			return true
		}
	}
	return false
}

// mdnsIfaces: das WLAN, wenn es verbunden ist, sonst alle Schnittstellen (Kabel).
func mdnsIfaces() []net.Interface {
	ni, err := net.InterfaceByName(hw.WifiIface)
	if err != nil {
		return nil
	}
	if addrs, err := ni.Addrs(); err != nil || !hasIPv4(addrs) {
		return nil
	}
	return []net.Interface{*ni}
}

// mdnsAddrs: die Adressen, die eine Anmeldung jetzt nennen würde (auch IPv6); "" ohne IPv4-Adresse.
func mdnsAddrs() string {
	ifs := mdnsIfaces()
	if ifs == nil {
		ifs, _ = net.Interfaces()
	}
	var all []net.Addr
	for _, ni := range ifs {
		if ni.Flags&net.FlagUp == 0 || ni.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ni.Addrs()
		all = append(all, addrs...)
	}
	if !hasIPv4(all) {
		return ""
	}
	var out []string
	for _, a := range all {
		out = append(out, a.String())
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}
