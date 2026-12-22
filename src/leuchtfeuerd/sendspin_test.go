package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Der Empfänger meldet sich: mDNS an, Kopplung sichtbar; bleibt er still, verschwindet beides.
func TestSendspinReport(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	var log []string
	ta.spin.announce = func(int) func() {
		log = append(log, "an")
		return func() { log = append(log, "ab") }
	}
	bus := httptest.NewServer(ta.bus.handler())
	defer bus.Close()
	send := func(body string) {
		t.Helper()
		res, err := http.Post(bus.URL+"/sendspin", "application/json", strings.NewReader(body))
		if err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("Meldung abgelehnt: %v %v", err, res)
		}
		res.Body.Close()
	}

	send(`{"port":8928,"connected":true,"server":"Music Assistant","pairing":"code","code":"042735"}`)
	send(`{"port":8928,"connected":true,"server":"Music Assistant","pairing":"code","code":"042735"}`)
	if s := ta.spin.Status(); s.Code != "042735" || s.Server != "Music Assistant" {
		t.Fatalf("Status: %+v", s)
	}
	ta.src.Update("sendspin", "playing", nil)
	ta.now = ta.now.Add(2 * time.Minute)
	ta.spin.tick()
	ta.spin.tick()
	if s := ta.spin.Status(); s != (sendspinReport{}) {
		t.Fatalf("Empfänger weg, Status noch da: %+v", s)
	}
	if a := ta.src.Active(); a != "" {
		t.Fatalf("Empfänger weg, spielt noch: %q", a)
	}
	if got := strings.Join(log, " "); got != "an ab" {
		t.Fatalf("mDNS: %q, erwartet einmal an und einmal ab", got)
	}
}

// Verbindet sich der Empfänger selbst (SENDSPIN_SERVER), lädt kein mDNS-Eintrag einen zweiten Server ein.
func TestSendspinOwnConnection(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.spin.announce = func(int) func() { t.Fatal("trotz fester Verbindung angemeldet"); return nil }
	ta.spin.Report(sendspinReport{Connected: true})
}

func TestSendspinPairAction(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	c := make(chan busEvent, 1)
	ta.bus.subs[99] = c
	if err := ta.spin.Pair("toaster"); err == nil {
		t.Fatal("unbekannte Aktion angenommen")
	}
	if err := ta.spin.Pair(sendspinAllow); err == nil {
		t.Fatal("Antwort ohne offene Kopplung angenommen")
	}
	ta.spin.Report(sendspinReport{Pairing: "asked"})
	if err := ta.spin.Pair(sendspinAllow); err != nil {
		t.Fatal(err)
	}
	if e := <-c; e.Name != "sendspin-pairing" || e.Data.(map[string]string)["action"] != sendspinAllow {
		t.Fatalf("Ereignis: %+v", e)
	}
}

// Scheitert die mDNS-Anmeldung (Netz noch nicht da), versucht es die nächste Meldung wieder.
func TestSendspinAnnounceRetry(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	tries := 0
	ta.spin.announce = func(int) func() {
		tries++
		if tries == 1 {
			return nil
		}
		return func() {}
	}
	for range 3 {
		ta.spin.Report(sendspinReport{Port: 8928})
	}
	if tries != 2 {
		t.Fatalf("Anmeldungen: %d, erwartet 2", tries)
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

// Das Diagnosepaket geht an andere: Der Kopplungscode bleibt draußen.
func TestDiagWithoutPairingCode(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.spin.Report(sendspinReport{Pairing: "code", Code: "042735"})
	var buf bytes.Buffer
	if err := (&webServer{app: ta.app}).writeDiag(&buf); err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	pack, _ := io.ReadAll(zr)
	if !bytes.Contains(pack, []byte(`"pairing": "code"`)) || bytes.Contains(pack, []byte("042735")) {
		t.Fatal("Kopplungscode im Diagnosepaket")
	}
}
