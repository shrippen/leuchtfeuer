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

// Modell aus Issue #1 (Eddy Zhiqiang Ji): Gerät und Handy melden jede Änderung, auch die eigene, als
// Echo zurück. settle liefert die Echos aus und gleicht nach Ruhe (onTick nach echoWindow) ab.
type volModel struct {
	s             *volState
	device, phone int
	devWrites     []int
	phoneWrites   []int
	echoDev       []int
	echoPhone     []int
	failDevice    bool
}

const modelPCM = dbus.ObjectPath("/pcm/phone1")

func newVolModel() *volModel {
	m := &volModel{device: 25, phone: musicToPhone(25)}
	m.s = newVolState(func(_ dbus.ObjectPath, p int) {
		m.phone = p
		m.phoneWrites = append(m.phoneWrites, p)
		m.echoPhone = append(m.echoPhone, p)
	}, func(n int) error {
		m.devWrites = append(m.devWrites, n)
		if m.failDevice {
			return errors.New("abgelehnt")
		}
		m.device = n
		m.echoDev = append(m.echoDev, n)
		return nil
	})
	m.s.cur, m.s.lastPhone, m.s.pcm = 25, m.phone, modelPCM
	return m
}

// userPhone: Nutzer ändert am Handy; userKnob: am Drehrad des Geräts.
func (m *volModel) userPhone(p int) { m.phone = p; m.s.onPhone(p) }
func (m *volModel) userKnob(n int)  { m.device = n; m.s.onVolume(n) }

// settle: verspätete Echos zustellen, dann nach Ruhe abgleichen; scheitert, wenn es nicht zur Ruhe kommt.
func (m *volModel) settle(t *testing.T) {
	t.Helper()
	now := time.Now()
	for i := 0; i < 50; i++ {
		dev, ph := m.echoDev, m.echoPhone
		m.echoDev, m.echoPhone = nil, nil
		for _, n := range dev {
			m.s.onVolume(n)
		}
		for _, p := range ph {
			m.s.onPhone(p)
		}
		now = now.Add(echoWindow + time.Second)
		m.s.onTick(modelPCM, now)
		if len(m.echoDev) == 0 && len(m.echoPhone) == 0 {
			return
		}
	}
	t.Fatalf("keine Ruhe: Gerät %v, Handy %v", m.devWrites, m.phoneWrites)
}

func (m *volModel) agree(t *testing.T) {
	t.Helper()
	if phoneToMusic(m.phone) != m.device {
		t.Fatalf("uneins: Gerät %d %%, Handy %d/127", m.device, m.phone)
	}
}

// Schnelle Handy-Stufen: die letzte erreicht das Gerät, nichts geht ans Handy zurück.
func TestModelPhoneRapidChanges(t *testing.T) {
	m := newVolModel()
	m.userPhone(38)
	m.userPhone(51)
	m.userPhone(64)
	m.settle(t)
	if m.device != 50 || len(m.phoneWrites) != 0 {
		t.Fatalf("Gerät %d %%, ans Handy %v", m.device, m.phoneWrites)
	}
}

// Schnelle Drehrad-Stufen und verspätete Meldungen: das Handy folgt der letzten, danach Ruhe.
func TestModelKnobChanges(t *testing.T) {
	m := newVolModel()
	m.userKnob(30)
	m.userKnob(40)
	m.settle(t)
	for i := 0; i < 50; i++ {
		m.s.onVolume(40)
		m.s.onTick(modelPCM, time.Now().Add(time.Duration(i+3)*echoWindow))
	}
	m.settle(t)
	m.agree(t)
	if m.phone != musicToPhone(40) || len(m.devWrites) != 0 {
		t.Fatalf("Handy %d/127, ans Gerät %v", m.phone, m.devWrites)
	}
}

// Jeder Handy-Wert (0..127) wird vom Gerät auf % gerundet; das Handy darf nicht auf den Rundungswert springen.
func TestModelQuantizedPhoneNoBounce(t *testing.T) {
	for p := 0; p <= 127; p++ {
		m := newVolModel()
		m.userPhone(p)
		m.settle(t)
		if m.phone != p {
			t.Fatalf("Handy %d -> %d", p, m.phone)
		}
	}
}

// Gleichzeitige Änderung in beiden Reihenfolgen: die spätere gewinnt, beide enden einig.
func TestModelConcurrentChanges(t *testing.T) {
	m := newVolModel()
	m.userPhone(51)
	m.userKnob(35)
	m.settle(t)
	m.agree(t)
	if m.device != 35 {
		t.Fatalf("Drehrad verloren: Gerät %d %%", m.device)
	}

	m = newVolModel()
	m.userKnob(35)
	m.userPhone(51)
	m.settle(t)
	m.agree(t)
	if m.device != 40 {
		t.Fatalf("Handy verloren: Gerät %d %%", m.device)
	}
}

// Lehnt das Gerät ab, ist die Meldung begrenzt und das Handy kehrt zum Wert des Geräts zurück; danach geht es wieder.
func TestModelFailedWriteDoesNotLoop(t *testing.T) {
	m := newVolModel()
	m.failDevice = true
	m.userPhone(51)
	m.settle(t)
	if len(m.devWrites) != 1 || m.device != 25 || m.phone != musicToPhone(25) {
		t.Fatalf("Gerät %d %%, Handy %d/127, Schreibzugriffe %v", m.device, m.phone, m.devWrites)
	}

	m.failDevice = false
	m.userPhone(64)
	m.settle(t)
	if m.device != 50 {
		t.Fatalf("keine Erholung: Gerät %d %%", m.device)
	}
}

// Verbindet sich ein anderes Handy, bekommt es den Wert des Geräts.
func TestModelReconnectNewPhone(t *testing.T) {
	m := newVolModel()
	m.userPhone(51)
	m.s.onTick("", time.Now())
	m.userKnob(20)
	m.phone = 64 // neues Handy
	m.s.onTick("/pcm/phone2", time.Now())
	if got := m.phoneWrites; len(got) == 0 || got[len(got)-1] != musicToPhone(20) {
		t.Fatalf("neues Handy: ans Handy %v, erwartet %d", got, musicToPhone(20))
	}
}

// Trennt und verbindet sich das Handy zwischen zwei Ticks unter demselben Pfad, zählt sein Startwert nicht
// als Änderung am Handy: Das Gerät behält den Wert, das Handy bekommt ihn.
func TestModelReconnectSamePath(t *testing.T) {
	m := newVolModel()
	m.userPhone(51)
	m.userKnob(20)
	if m.s.cur != 20 {
		t.Fatalf("Vorbedingung: Gerät %d %%", m.s.cur)
	}
	m.s.onRemoved(modelPCM)
	m.phone = 64 // Handy meldet beim Verbinden seinen eigenen Wert
	m.s.onPhone(64)
	m.s.onAdded(modelPCM, time.Now())
	if m.s.cur != 20 || len(m.devWrites) > 1 || m.phone != musicToPhone(20) {
		t.Fatalf("Gerät sprang auf %d %%; ans Gerät %v, ans Handy %v", m.s.cur, m.devWrites, m.phoneWrites)
	}
}

// Meldet das Handy seinen eigenen Wert erst nach dem Verbinden, zählt er ebenso nicht: Das Gerät bleibt
// Master, der Abgleich bringt das Handy auf den Wert des Geräts.
func TestModelReconnectLateReport(t *testing.T) {
	m := newVolModel()
	m.userPhone(51)
	m.userKnob(20)
	m.s.onRemoved(modelPCM)
	m.s.onAdded(modelPCM, time.Now())

	// Echo des Gerätewerts (25) kommt vor der Meldung des Handys (64).
	for _, p := range m.echoPhone {
		m.s.onPhone(p)
	}
	m.echoPhone = nil
	m.userPhone(64)
	m.settle(t)
	if m.s.cur != 20 || m.phone != musicToPhone(20) {
		t.Fatalf("Gerät %d %%, Handy %d/127; ans Gerät %v, ans Handy %v", m.s.cur, m.phone, m.devWrites, m.phoneWrites)
	}
}
