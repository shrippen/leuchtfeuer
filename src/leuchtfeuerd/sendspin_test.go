package main

import (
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

// Die Anmeldung nennt die Adressen von ihrem Beginn: Kommt das WLAN später, gilt sie neu; ohne Adresse gibt es keine.
func TestSendspinAnnounceFollowsAddress(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	var log []string
	ta.spin.announce = func(int) func() {
		log = append(log, "an")
		return func() { log = append(log, "ab") }
	}
	for _, addr := range []string{"", "172.17.0.1", "172.17.0.1", "192.168.7.2", ""} {
		ta.spin.addrs = func() string { return addr }
		ta.spin.Report(sendspinReport{Port: 8928})
	}
	if got := strings.Join(log, " "); got != "an ab an ab" {
		t.Fatalf("mDNS: %q, erwartet je Adresse eine Anmeldung", got)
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
	s := statusResp{Sendspin: sendspinReport{Pairing: "code", Code: "042735"}}
	if r := s.redacted().Sendspin; r.Code != "" || r.Pairing != "code" {
		t.Fatalf("Diagnosepaket: %+v", r)
	}
}
