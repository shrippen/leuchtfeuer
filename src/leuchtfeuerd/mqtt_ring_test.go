package main

import "testing"

// MQTT-Ringbefehl (HA-Licht, JSON-Schema, Helligkeitsskala 100), jeder Schritt auf dem Stand davor.
func TestMQTTRingValues(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 20:00:00")
	m := &mqttBridge{app: ta.app}
	want := VizSettings{Mode: "off", Color: "rainbow", Brightness: 60, TimerRing: true}

	step := func(payload string, change func(v *VizSettings)) {
		t.Helper()
		change(&want)
		m.ringCommand(payload)
		if got := ta.st.Viz(); got != want {
			t.Fatalf("%s: %+v, erwartet %+v", payload, got, want)
		}
	}
	same := func(*VizSettings) {}

	step(`{"state":"ON"}`, func(v *VizSettings) { v.Mode = "static" })
	step(`{"state":"ON","brightness":100}`, func(v *VizSettings) { v.Brightness = 100 })
	step(`{"state":"ON","brightness":0}`, func(v *VizSettings) { v.Brightness = 5 })
	step(`{"state":"ON","brightness":255}`, func(v *VizSettings) { v.Brightness = 100 })
	step(`{"state":"ON","brightness":-3}`, func(v *VizSettings) { v.Brightness = 5 })
	step(`{"state":"ON","color":{"r":1,"g":2,"b":3}}`, func(v *VizSettings) { v.Color, v.RGB = "custom", [3]int{1, 2, 3} })
	step(`{"state":"ON","color":{"r":-5,"g":300,"b":255}}`, func(v *VizSettings) { v.RGB = [3]int{0, 255, 255} })
	step(`{"state":"ON","effect":"Pegel"}`, func(v *VizSettings) { v.Mode = "level" })
	step(`{"state":"ON","effect":"unbekannt"}`, same)
	step(`{"state":"ON",`, same)
	step(`{"state":"ON","brightness":"hell"}`, same)
	step(`ON`, same)
	step(`{"state":"OFF","brightness":40}`, func(v *VizSettings) { v.Mode = "off" })
}

// Der Befehl geht durch die Prüfung des Bereichs: sie bereinigt, und was sie ablehnt, wird nicht gespeichert.
func TestMQTTRingUsesCheck(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 20:00:00")
	m := &mqttBridge{app: ta.app}
	set := func(f func(v *VizSettings)) {
		if err := ta.st.Update(func(s *Settings) { f(&s.Viz) }); err != nil {
			t.Fatal(err)
		}
	}

	set(func(v *VizSettings) { v.Rotate = 99 })
	m.ringCommand(`{"state":"ON"}`)
	if v := ta.st.Viz(); v.Rotate != vizLEDs-1 {
		t.Fatalf("Drehung nicht begrenzt: %+v", v)
	}

	set(func(v *VizSettings) { v.Color = "unbekannt" })
	before := ta.st.Viz()
	m.ringCommand(`{"state":"OFF"}`)
	if v := ta.st.Viz(); v != before {
		t.Fatalf("Ungültiges gespeichert: %+v", v)
	}
}
