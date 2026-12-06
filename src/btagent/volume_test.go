package main

import (
	"errors"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// Handy (0..127) und Gerät (0..100 %) müssen sich ohne Drift hin und her abbilden lassen.
func TestVolumeMappingRoundTrip(t *testing.T) {
	for n := 0; n <= 100; n++ {
		if back := phoneToMusic(musicToPhone(n)); back != n {
			t.Errorf("%d %% -> %d/127 -> %d %%", n, musicToPhone(n), back)
		}
	}
	if musicToPhone(0) != 0 || musicToPhone(100) != 127 || phoneToMusic(127) != 100 {
		t.Fatal("Grenzen")
	}
}

// Ablauf aus dem Log vom 05.12.2026: Das Handy schickt drei Stufen schnell hintereinander, die Echos des Geräts
// kommen erst danach. Früher gingen die verspäteten Echos ans Handy zurück und die Werte kreisten endlos.
func TestVolumeLateEchoNoLoop(t *testing.T) {
	var toDev, toPhone, pushed []int
	s := newVolState(func(_ dbus.ObjectPath, p int) { toPhone = append(toPhone, p); pushed = append(pushed, p) },
		func(n int) error { toDev = append(toDev, n); return nil })
	s.cur, s.lastPhone, s.pcm = 33, 42, "/pcm"

	// Handy: 51, 57 schnell hintereinander; danach Echos des Geräts, dann Echos des Handys
	for round := 0; round < 5; round++ {
		phone := []int{51, 57}
		if round > 0 {
			phone, toPhone = toPhone, nil
		}
		for _, p := range phone {
			s.onPhone(p)
		}
		dev := toDev
		toDev = nil
		for _, n := range dev {
			s.onVolume(n)
		}
	}

	if len(pushed) > 0 {
		t.Fatalf("Echos gingen ans Handy zurück: %v", pushed)
	}
	if s.cur != 45 || s.lastPhone != 57 {
		t.Fatalf("Gerät %d %%, Handy %d/127; erwartet 45 %%, 57/127", s.cur, s.lastPhone)
	}
}

// Drehrad am Gerät erreicht das Handy weiter; bleibt das Handy abweichend, gleicht der Takt nach echoWindow ab.
func TestVolumeDeviceStillMaster(t *testing.T) {
	var pushed []int
	s := newVolState(func(_ dbus.ObjectPath, p int) { pushed = append(pushed, p) },
		func(int) error { return nil })
	s.cur, s.lastPhone, s.pcm = 33, 42, "/pcm"

	s.onVolume(50)
	if len(pushed) != 1 || pushed[0] != musicToPhone(50) {
		t.Fatalf("Drehrad: ans Handy %v, erwartet [%d]", pushed, musicToPhone(50))
	}

	// Handy meldet einen alten Wert, den wir selbst gesetzt hatten: Echo, nichts geht ans Gerät.
	s.sentPhone[42] = time.Now()
	s.onPhone(42)
	s.onTick("/pcm", time.Now())
	if len(pushed) != 1 {
		t.Fatalf("Abgleich vor Ablauf von echoWindow: %v", pushed)
	}

	s.onTick("/pcm", time.Now().Add(echoWindow+time.Second))
	if len(pushed) != 2 || pushed[1] != musicToPhone(50) {
		t.Fatalf("Abgleich: ans Handy %v", pushed)
	}
}

// Lehnt leuchtfeuerd die Lautstärke ab, bleibt das Gerät maßgeblich: Der Abgleich bringt das Handy zurück.
func TestVolumeDeviceRejects(t *testing.T) {
	var pushed []int
	s := newVolState(func(_ dbus.ObjectPath, p int) { pushed = append(pushed, p) },
		func(int) error { return errors.New("abgelehnt") })
	s.cur, s.lastPhone, s.pcm = 33, 42, "/pcm"

	s.onPhone(57)
	s.onTick("/pcm", time.Now().Add(echoWindow+time.Second))
	if s.cur != 33 || len(pushed) != 1 || pushed[0] != musicToPhone(33) {
		t.Fatalf("Gerät %d %%, ans Handy %v; erwartet 33 %%, [%d]", s.cur, pushed, musicToPhone(33))
	}
}

// Ein spätes Echo einer früheren Stufe darf den vorgemerkten Wert nicht überschreiben: Dreht der Nutzer am Handy
// wieder zurück (51, 57, 51), muss die letzte Stufe das Gerät erreichen.
func TestVolumeLateEchoKeepsTarget(t *testing.T) {
	var toDev, pushed []int
	s := newVolState(func(_ dbus.ObjectPath, p int) { pushed = append(pushed, p) },
		func(n int) error { toDev = append(toDev, n); return nil })
	s.cur, s.lastPhone, s.pcm = 33, 42, "/pcm"

	s.onPhone(51)
	s.onPhone(57)
	s.onVolume(40)
	s.onPhone(51)
	s.onVolume(45)
	s.onVolume(40)
	s.onTick("/pcm", time.Now().Add(echoWindow+time.Second))

	if s.cur != 40 || len(pushed) > 0 || toDev[len(toDev)-1] != 40 {
		t.Fatalf("Gerät %d %%, ans Gerät %v, ans Handy %v; erwartet 40 %%, zuletzt 40, nichts", s.cur, toDev, pushed)
	}
}
