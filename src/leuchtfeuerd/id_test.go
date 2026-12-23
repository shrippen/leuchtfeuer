package main

import "testing"

// Die Kennung steht in Home Assistant und im Netz: je Schnittstelle bleibt ihr Wert, ohne Adresse heißt sie "leuchtfeuer".
func TestDeviceID(t *testing.T) {
	old := hw
	t.Cleanup(func() { hw = old })
	ta := newTestApp(t, "2026-10-05 07:00:00")

	// lo hat unter Linux immer eine Adresse aus Nullen
	for iface, want := range map[string]string{"lo": "000000000000", "gibtsnicht0": "leuchtfeuer"} {
		hw.WifiIface = iface
		m, p := newMQTT(ta.app), newPeerHub(ta.app)
		if m.id != want || m.base != "leuchtfeuer/"+want || p.id != want {
			t.Errorf("%s: mqtt %q (%q), peers %q, erwartet %q", iface, m.id, m.base, p.id, want)
		}
	}
}
