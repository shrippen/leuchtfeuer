package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

// fakeBluez antwortet als org.bluez auf die Geräteliste, die Adapter-Werte und das Setzen von Eigenschaften.
type fakeBluez struct {
	objs mediaObjects
	set  chan string // gesetzte Eigenschaften
}

func (f fakeBluez) GetManagedObjects() (mediaObjects, *dbus.Error) { return f.objs, nil }

func (f fakeBluez) GetAll(string) (map[string]dbus.Variant, *dbus.Error) {
	return map[string]dbus.Variant{}, nil
}

func (f fakeBluez) Set(iface, prop string, _ dbus.Variant) *dbus.Error {
	f.set <- iface + " " + prop
	return nil
}

// testBus startet einen eigenen D-Bus und setzt ihn als Verbindung des Programms.
func testBus(t *testing.T) *dbus.Conn {
	t.Helper()
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address=1", "--address=unix:dir="+t.TempDir())
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("kein dbus-daemon: %v", err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	addr := make([]byte, 512)
	n, err := out.Read(addr)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := dbus.Connect(strings.TrimSpace(string(addr[:n])))
	if err != nil {
		t.Fatal(err)
	}
	old := bus
	bus = conn
	t.Cleanup(func() { bus = old; conn.Close() })
	return conn
}

func TestBluezQueries(t *testing.T) {
	conn := testBus(t)
	t.Setenv("LEUCHTFEUER_RUN", t.TempDir())

	// ohne BlueZ: leer, nur die Wiedergabe erfährt den Fehler
	if o := managedObjects(); o != nil {
		t.Fatalf("ohne BlueZ: %v", o)
	}
	if s := pairedSet(); s == nil || len(s) != 0 {
		t.Fatalf("ohne BlueZ: %v", s)
	}
	if _, err := bluezMediaObjects(); err == nil {
		t.Fatal("ohne BlueZ kein Fehler")
	}

	const path = dbus.ObjectPath("/org/bluez/hci0/dev_AA_BB_CC_DD_EE_01")
	f := fakeBluez{set: make(chan string, 32), objs: mediaObjects{
		path:                    dev("AA:BB:CC:DD:EE:01", "Box", nil, 0x240414, true, false),
		"/org/bluez/hci0/dev_2": dev("AA:BB:CC:DD:EE:02", "Fremd", nil, 0, false, false),
	}}
	conn.Export(f, "/", "org.freedesktop.DBus.ObjectManager")
	conn.Export(f, "/org/bluez/hci0", "org.freedesktop.DBus.Properties")
	conn.Export(f, path, "org.freedesktop.DBus.Properties")
	if _, err := conn.RequestName(bluez, 0); err != nil {
		t.Fatal(err)
	}

	if o := managedObjects(); len(o) != 2 {
		t.Fatalf("Objekte: %v", o)
	}
	if s := pairedSet(); len(s) != 1 || !s["AA:BB:CC:DD:EE:01"] {
		t.Fatalf("gekoppelt: %v", s)
	}
	if o, err := bluezMediaObjects(); err != nil || len(o) != 2 {
		t.Fatalf("Wiedergabe: %v %v", o, err)
	}

	// tick vertraut dem gekoppelten Gerät
	*adapter = "hci0"
	tick()
	for len(f.set) > 0 {
		if <-f.set == "org.bluez.Device1 Trusted" {
			return
		}
	}
	t.Fatal("gekoppeltes Gerät nicht vertraut")
}
