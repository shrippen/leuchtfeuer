package main

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrText(t *testing.T) {
	inner := errText("innen %d", "inner %d", 7)
	cause := errors.New("x / y")
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"Formatierung", errText("Port %d ungültig", "invalid port %d", 0), "Port 0 ungültig / invalid port 0"},
		{"verschachtelt", errText("außen: %v", "outer: %v", inner), "außen: innen 7 / outer: inner 7"},
		{"verpackt", errText("a: %v", "b: %v", fmt.Errorf("tls: %w", inner)), "a: tls: innen 7 / b: tls: inner 7"},
		{"relang", relang(fmt.Errorf("tls: %w (x)", inner)), "tls: innen 7 (x) / tls: inner 7 (x)"},
		{"relang fremd", relang(cause), "x / y"},
		{"relang schon zweisprachig", relang(inner), "innen 7 / inner 7"},
		{"Trenner im Text", errText("Name %q", "name %q", "a / b"), `Name "a/b" / name "a/b"`},
		{"Trenner im Fehler", errText("Uhr: %v", "Clock: %v", cause), "Uhr: x/y / Clock: x/y"},
		{"anderer Lautsprecher", peerErr("Küche", "de / en"), "Küche: de / Küche: en"},
		{"anderer Lautsprecher einsprachig", peerErr("Küche", "404 Not Found"), "Küche: 404 Not Found"},
	} {
		if got := c.err.Error(); got != c.want {
			t.Errorf("%s: %q, erwartet %q", c.name, got, c.want)
		}
	}
}

func TestErrTextUnwrap(t *testing.T) {
	err := errText("%s: %v", "%s: %v", "K", errSecretForeign)
	if !errors.Is(err, errSecretForeign) || !errors.Is(relang(fmt.Errorf("y: %w", err)), errSecretForeign) {
		t.Fatal("errors.Is")
	}
	var b *biErr
	if !errors.As(fmt.Errorf("y: %w", err), &b) || b != err {
		t.Fatal("errors.As")
	}
}

// Zertifikats- und Anbieterfehler der DNS-Tabelle sind zweisprachig.
func TestDNSTextsBilingual(t *testing.T) {
	for _, d := range dnsProviders {
		if d.Need != nil {
			checkBilingual(t, d.Need.Error())
		}
		for _, f := range d.Fields {
			checkBilingual(t, f.Bad.Error())
		}
	}
}

func TestHTTPSFormBilingual(t *testing.T) {
	ok := httpsSettings{Mode: "acme", Port: 443, Domain: "a.example.org", DNS: "netcup", Token: "t"}
	for _, change := range []func(*httpsSettings){
		func(v *httpsSettings) { v.Mode = "x" },
		func(v *httpsSettings) { v.Port = 0 },
		func(v *httpsSettings) { v.Domain = "x" },
		func(v *httpsSettings) { v.DNS = "" },
		func(v *httpsSettings) { v.Email = "x" },
		func(v *httpsSettings) { v.Token = "" },
		func(*httpsSettings) {}, // netcup ohne Kundennummer
	} {
		v := ok
		change(&v)
		if _, err := httpsConfig(v, httpsSettings{}); err != nil {
			checkBilingual(t, err.Error())
		} else {
			t.Errorf("kein Fehler: %+v", v)
		}
	}
}

// Mehrere Fehler, etwa je Mitglied einer Gruppe, ergeben eine Meldung mit genau einem Sprachtrenner.
func TestJoinErrs(t *testing.T) {
	err := errText("Nicht dabei: %v", "Not joined: %v", joinErrs([]error{peerErr("Bad", "nein / no"), errors.New("EOF")}))
	if want := "Nicht dabei: Bad: nein; EOF / Not joined: Bad: no; EOF"; err.Error() != want {
		t.Errorf("%q, erwartet %q", err, want)
	}
}
