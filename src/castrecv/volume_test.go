package main

import (
	"errors"
	"os"
	"testing"

	"leuchtfeuer/lfbus"
)

type post struct {
	path string
	body any
}

// useBus ersetzt den Bus durch eine Attrappe und liefert die gesendeten Anfragen.
func useBus(t *testing.T, connected bool) *[]post {
	var sent []post
	old := bus
	bus = &busLink{c: lfbus.New(""), connected: func() bool { return connected },
		post: func(path string, body any) error { sent = append(sent, post{path, body}); return nil }}
	t.Cleanup(func() { bus = old })
	return &sent
}

// Ohne Bus ruft SET_VOLUME weder den Bus noch ALSA (amixer) auf.
func TestSetVolumeNoBus(t *testing.T) {
	marker := t.TempDir() + "/called"
	fake := t.TempDir()
	script := "#!/bin/sh\ntouch " + marker + "\n"
	if err := os.WriteFile(fake+"/amixer", []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fake+":"+os.Getenv("PATH"))
	sent := useBus(t, false)

	setVolume(map[string]any{"level": 0.5, "muted": true})

	if len(*sent) != 0 {
		t.Fatalf("Bus-Aufruf ohne Verbindung: %v", *sent)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("amixer wurde aufgerufen")
	}
	if v, m := getVolume(); v != 1 || m {
		t.Fatalf("ohne Bus: %v %v", v, m)
	}
}

// Mit Bus gehen Lautstärke und Stumm als POST /volume an leuchtfeuerd.
func TestSetVolumeViaBus(t *testing.T) {
	sent := useBus(t, true)

	setVolume(map[string]any{"level": 0.5, "muted": true})

	if len(*sent) != 2 {
		t.Fatalf("%v", *sent)
	}
	if p := (*sent)[0]; p.path != "/volume" || p.body.(map[string]int)["volume"] != 50 {
		t.Fatalf("%v", p)
	}
	if p := (*sent)[1]; p.path != "/volume" || p.body.(map[string]bool)["muted"] != true {
		t.Fatalf("%v", p)
	}
}
