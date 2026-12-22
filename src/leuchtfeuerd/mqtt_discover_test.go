package main

import (
	"encoding/json"
	"testing"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// pubClient merkt sich, was veröffentlicht wird.
type pubClient struct {
	mqtt.Client
	got map[string]any
}

func (c *pubClient) Publish(topic string, _ byte, _ bool, payload any) mqtt.Token {
	c.got[topic] = payload
	return nil
}

// Home Assistant bietet dieselben Höchstwerte an, die der Zeitplaner annimmt.
func TestDiscoverTimerLimits(t *testing.T) {
	ta := newTestApp(t, "2026-10-01 07:00:00")
	c := &pubClient{got: map[string]any{}}
	(&mqttBridge{app: ta.app, c: c, id: "x", base: "leuchtfeuer/x"}).discover("ha")

	for name, want := range map[string]int{"timer_minutes": maxTimerSecs / 60, "sleep_minutes": maxSleepMins} {
		var cfg struct{ Max int }
		b, _ := c.got["ha/number/leuchtfeuer_x/"+name+"/config"].([]byte)
		if err := json.Unmarshal(b, &cfg); err != nil || cfg.Max != want {
			t.Errorf("%s: höchstens %d (%v), erwartet %d", name, cfg.Max, err, want)
		}
	}
}
