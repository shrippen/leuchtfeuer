package main

import (
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"
)

// Sendspin (Music Assistant): Der Empfänger src/sendspin meldet sich über den lokalen Bus (POST /sendspin), sobald sich
// etwas ändert und sonst alle 20 s. leuchtfeuerd lädt damit per mDNS die Server ein (_sendspin._tcp) und zeigt in der
// Weboberfläche die Kopplung:
//
//	Server will koppeln ──► "code" (6 Ziffern, im Server eintippen) ──► gekoppelt
//	nach zu vielen falschen Codes:  "asked" ──[Erlauben]──► "code"
//
// Ohne Kopplung spielt der Lautsprecher auch, ebenso verschlüsselt; gekoppelt weiß der Server, mit wem er spricht.

const (
	sendspinGone = time.Minute // so lange gilt die letzte Meldung

	sendspinAllow  = "allow"
	sendspinCancel = "cancel"
)

type sendspinReport struct {
	Port      int    `json:"port,omitempty"` // Port für Server, 0 = der Empfänger verbindet sich selbst (SENDSPIN_SERVER)
	Connected bool   `json:"connected"`
	Paired    bool   `json:"paired"`
	Server    string `json:"server"`
	Pairing   string `json:"pairing"` // "" | asked | code | failed
	Code      string `json:"code"`    // Kopplungscode, solange pairing = code
}

type sendspinHub struct {
	a        *app
	mu       sync.Mutex
	last     sendspinReport
	seen     time.Time
	announce func(port int) (stop func()) // liefert nil, wenn es nicht geht; selbst nil bis Run: vorher kennt der Dienst seine Kennung nicht
	stop     func()                       // laufende mDNS-Anmeldung
	addrs    func() string                // IPv4-Adressen, unter denen die Anmeldung gilt; "" = kein Netz
	at       string                       // Port und Adressen der laufenden Anmeldung
}

func newSendspinHub(a *app) *sendspinHub {
	return &sendspinHub{a: a, addrs: mdnsAddrs}
}

// busReport: POST /sendspin am lokalen Bus.
func (h *sendspinHub) busReport(r *http.Request) error {
	var v sendspinReport
	if err := decode(r, &v); err != nil {
		return err
	}
	h.Report(v)
	return nil
}

// Report nimmt eine Meldung des Empfängers an.
func (h *sendspinHub) Report(r sendspinReport) {
	h.mu.Lock()
	changed := h.last != r
	h.last, h.seen = r, h.a.clock()
	h.apply(r.Port)
	h.mu.Unlock()
	if changed {
		h.a.emit("sendspin", nil)
	}
}

// Status liefert den letzten Stand; leer, wenn der Empfänger nicht (mehr) läuft.
func (h *sendspinHub) Status() sendspinReport {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.expired() {
		return sendspinReport{}
	}
	return h.last
}

// tick räumt nach einem beendeten Empfänger auf: mDNS abmelden, Quelle nicht länger als spielend führen.
func (h *sendspinHub) tick() {
	h.mu.Lock()
	gone := h.expired() && h.last != (sendspinReport{})
	if gone {
		h.last = sendspinReport{}
		h.apply(0)
	}
	h.mu.Unlock()
	if gone {
		h.a.src.Update("sendspin", "idle", nil)
	}
}

// Run beginnt mit den mDNS-Anmeldungen; die nächste Meldung des Empfängers löst die erste aus.
func (h *sendspinHub) Run(p *peerHub) {
	h.mu.Lock()
	h.announce = p.SendspinZeroconf
	h.mu.Unlock()
	for range time.Tick(10 * time.Second) {
		h.tick()
	}
}

// expired und apply: nur unter mu aufrufen.
func (h *sendspinHub) expired() bool { return h.a.clock().Sub(h.seen) > sendspinGone }

// apply gleicht die mDNS-Anmeldung an Port (0 = keine) und Adressen an; jede Meldung des Empfängers prüft es.
func (h *sendspinHub) apply(port int) {
	at := ""
	if addrs := h.addrs(); port > 0 && addrs != "" {
		at = fmt.Sprint(port, " ", addrs)
	}
	if at == h.at || h.announce == nil {
		return
	}
	if h.stop != nil {
		h.stop()
		h.stop = nil
	}
	h.at = ""
	if at == "" {
		return
	}
	// gescheitert (Netz noch nicht da): Die nächste Meldung des Empfängers versucht es wieder
	if h.stop = h.announce(port); h.stop != nil {
		h.at = at
	}
}

// Pair gibt die Entscheidung des Nutzers an den Empfänger weiter.
func (h *sendspinHub) Pair(action string) error {
	if action != sendspinAllow && action != sendspinCancel {
		return fmt.Errorf("allow oder cancel")
	}
	if h.Status().Pairing == "" {
		return fmt.Errorf("keine Kopplung offen")
	}
	h.a.bus.Publish("sendspin-pairing", map[string]string{"action": action})
	return nil
}

// SendspinZeroconf lädt Sendspin-Server ein, sich mit dem Empfänger zu verbinden; nil, wenn es nicht geht.
func (h *peerHub) SendspinZeroconf(port int) func() {
	name := h.a.cfg.Get("DEVICE_NAME", hw.DefaultName)
	txt := []string{"path=/sendspin", "name=" + name}
	srv, err := zeroconf.Register("Leuchtfeuer-"+h.id, "_sendspin._tcp", "local.", port, txt, mdnsIfaces())
	if err != nil {
		log.Printf("mDNS (_sendspin._tcp): %v", err)
		return nil
	}
	return srv.Shutdown
}

func (w *webServer) sendspinRoutes(mux *http.ServeMux) {
	postRoute(mux)("/api/sendspin/pairing", func(r *http.Request) error {
		var v struct{ Action string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return w.app.spin.Pair(v.Action)
	})
}
