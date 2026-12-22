package main

import (
	"errors"
	"github.com/godbus/dbus/v5"
	"reflect"
	"testing"
)

const (
	phoneA  dbus.ObjectPath = "/org/bluez/hci0/dev_A"
	phoneB  dbus.ObjectPath = "/org/bluez/hci0/dev_B"
	playerA dbus.ObjectPath = "/org/bluez/hci0/dev_A/avrcp/player1"
	playerB dbus.ObjectPath = "/org/bluez/hci0/dev_B/avrcp/player1"
)

func mediaFixture(device, player dbus.ObjectPath, playerStatus, transportStatus string) mediaObjects {
	o := mediaObjects{}
	if player != "" {
		o[player] = map[string]map[string]dbus.Variant{"org.bluez.MediaPlayer1": {
			"Device": dbus.MakeVariant(device), "Status": dbus.MakeVariant(playerStatus),
			"Track": dbus.MakeVariant(map[string]dbus.Variant{"Title": dbus.MakeVariant(string(device))}),
		}}
	}
	if transportStatus != "" {
		o[dbus.ObjectPath(string(device)+"/fd0")] = map[string]map[string]dbus.Variant{"org.bluez.MediaTransport1": {
			"Device": dbus.MakeVariant(device), "State": dbus.MakeVariant(transportStatus),
			"UUID": dbus.MakeVariant("0000110B-0000-1000-8000-00805F9B34FB"),
		}}
	}
	return o
}

func TestMediaPlayingRequiresIncomingTransport(t *testing.T) {
	for _, status := range []string{"playing", "forward-seek", "reverse-seek", "buffering"} {
		for _, transport := range []string{"", "idle", "pending", "active"} {
			t.Run(status+"/"+transport, func(t *testing.T) {
				p, s := selectMedia(mediaFixture(phoneA, playerA, status, transport), "")
				want := "paused"
				if transport == "active" {
					want = "playing"
				}
				if p != playerA || s["state"] != want {
					t.Fatalf("player=%s state=%v; want %s", p, s, want)
				}
			})
		}
	}
}

func TestMediaRoutingTransitionsAndDisconnect(t *testing.T) {
	previous := dbus.ObjectPath("")
	for _, transport := range []string{"idle", "active", "idle", "active"} {
		p, s := selectMedia(mediaFixture(phoneA, playerA, "playing", transport), previous)
		want := "paused"
		if transport == "active" {
			want = "playing"
		}
		if s["state"] != want {
			t.Fatalf("%s: %v", transport, s)
		}
		previous = p
	}
	p, s := selectMedia(mediaObjects{}, previous)
	if p != "" || s["state"] != "idle" || s["title"] != "" {
		t.Fatalf("disconnect retained stale state: %s %v", p, s)
	}
	p, s = selectMedia(mediaFixture(phoneA, playerA, "playing", "idle"), previous)
	if p != playerA || s["state"] != "paused" {
		t.Fatalf("reconnect inherited playback: %s %v", p, s)
	}
}

func TestMediaIncomingTransportBelongsToSameDevice(t *testing.T) {
	o := mediaFixture(phoneA, playerA, "playing", "idle")
	for p, v := range mediaFixture(phoneB, "", "", "active") {
		o[p] = v
	}
	p, s := selectMedia(o, playerA)
	if p != "" || s["state"] != "playing" || s["title"] != "" {
		t.Fatalf("audio-only phone B borrowed phone A player: %s %v", p, s)
	}
	for p, v := range mediaFixture(phoneB, playerB, "playing", "active") {
		o[p] = v
	}
	p, s = selectMedia(o, playerA)
	if p != playerB || s["title"] != string(phoneB) {
		t.Fatalf("wrong active phone: %s %v", p, s)
	}
}

func TestMediaOutgoingAndMissingDeviceCannotClaimPlayback(t *testing.T) {
	for _, kind := range []string{"outgoing", "missing transport device", "missing player device"} {
		t.Run(kind, func(t *testing.T) {
			o := mediaFixture(phoneA, playerA, "playing", "active")
			tr := o[dbus.ObjectPath(string(phoneA)+"/fd0")]["org.bluez.MediaTransport1"]
			switch kind {
			case "outgoing":
				tr["UUID"] = dbus.MakeVariant("0000110a-0000-1000-8000-00805f9b34fb")
			case "missing transport device":
				delete(tr, "Device")
			case "missing player device":
				delete(o[playerA]["org.bluez.MediaPlayer1"], "Device")
			}
			p, s := selectMedia(o, playerA)
			if kind == "missing player device" {
				if p != "" || s["state"] != "playing" || s["title"] != "" {
					t.Fatalf("must use audio-only state: %s %v", p, s)
				}
			} else if s["state"] == "playing" {
				t.Fatalf("invalid incoming transport claimed playback: %v", s)
			}
		})
	}
}

func TestMediaSelectionStableAndUsesAddressedPlayer(t *testing.T) {
	o := mediaFixture(phoneA, playerA, "playing", "active")
	for p, v := range mediaFixture(phoneB, playerB, "playing", "active") {
		o[p] = v
	}
	for i := 0; i < 30; i++ {
		p, _ := selectMedia(o, "")
		if p != playerA {
			t.Fatalf("nondeterministic selection: %s", p)
		}
		p, _ = selectMedia(o, playerB)
		if p != playerB {
			t.Fatalf("switched active device without reason: %s", p)
		}
	}
	alt := dbus.ObjectPath(string(phoneA) + "/avrcp/player2")
	o[alt] = o[playerA]
	o[phoneA] = map[string]map[string]dbus.Variant{"org.bluez.MediaControl1": {"Player": dbus.MakeVariant(alt)}}
	p, _ := selectMedia(o, playerA)
	if p != alt {
		t.Fatalf("ignored addressed player: %s", p)
	}
}

func TestMediaPauseRechecksRouteInsteadOfCachedPlaying(t *testing.T) {
	current := mediaFixture(phoneA, playerA, "playing", "idle")
	var calls []string
	m := &mediaState{player: playerA, last: map[string]any{"state": "playing"},
		readObjects: func() (mediaObjects, error) { return current, nil },
		callControl: func(p dbus.ObjectPath, method string) error { calls = append(calls, string(p)+":"+method); return nil },
	}
	m.control("pause")
	if len(calls) != 0 {
		t.Fatalf("paused phone now using AirPlay: %v", calls)
	}
	current = mediaFixture(phoneA, playerA, "playing", "active")
	m.control("pause")
	if len(calls) != 1 || calls[0] != string(playerA)+":Pause" {
		t.Fatalf("incoming audio not paused: %v", calls)
	}
	current = mediaFixture(phoneA, playerA, "paused", "idle")
	m.control("play")
	if len(calls) != 2 || calls[1] != string(playerA)+":Play" {
		t.Fatalf("paused player cannot resume: %v", calls)
	}
	m.readObjects = func() (mediaObjects, error) { return nil, errors.New("BlueZ gone") }
	m.control("pause")
	if len(calls) != 2 {
		t.Fatalf("used stale player after read failure: %v", calls)
	}
}

// Tasten nur mit AVRCP-Player, und nicht, solange das Handy woanders spielt.
func TestMediaControls(t *testing.T) {
	for _, c := range []struct {
		player            dbus.ObjectPath
		status, transport string
		want              []string
	}{
		{playerA, "playing", "active", []string{"pause", "next", "previous"}},
		{playerA, "paused", "idle", []string{"play", "next", "previous"}},
		{playerA, "playing", "idle", []string{}},
		{"", "", "active", nil},
	} {
		_, s := selectMedia(mediaFixture(phoneA, c.player, c.status, c.transport), "")
		got, _ := s["controls"].([]string)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s/%s: %v statt %v", c.status, c.transport, got, c.want)
		}
	}
}
