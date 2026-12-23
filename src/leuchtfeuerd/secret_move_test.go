package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Gespeicherte Zugangsdaten gehen nur an die Adresse, für die sie eingegeben wurden: Sonst holte sich ein Programm mit
// API-Schlüssel das Token von Home Assistant, indem es nur die Adresse ändert.

func TestHATestKeepsToken(t *testing.T) {
	var got []string
	evil := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Authorization"))
	}))
	defer evil.Close()
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.st.Update(func(s *Settings) { s.HA = HASettings{URL: "http://192.168.1.10:8123", Token: "geheim"} })

	if r := ta.haTest(evil.URL, ""); r.OK || !strings.Contains(r.Message, "Token") {
		t.Errorf("Antwort: %+v", r)
	}
	if len(got) != 0 {
		t.Errorf("fremde Adresse bekam %q", got)
	}
}

func TestSecretStaysWithAddress(t *testing.T) {
	cases := []struct {
		name, section, body string
		ok                  bool
	}{
		{"HA andere Adresse ohne Token", "homeAssistant", `{"url":"http://10.0.0.9:8123"}`, false},
		{"HA andere Adresse mit Token", "homeAssistant", `{"url":"http://10.0.0.9:8123","token":"neu"}`, true},
		{"HA gleicher Rechner, https", "homeAssistant", `{"url":"https://192.168.1.10"}`, true},
		{"HA abgeschaltet", "homeAssistant", `{"url":""}`, true},
		{"MQTT anderer Rechner ohne Passwort", "mqtt", `{"enabled":true,"host":"10.0.0.9","user":"u"}`, false},
		{"MQTT anderer Rechner mit Passwort", "mqtt", `{"enabled":true,"host":"10.0.0.9","user":"u","pass":"neu"}`, true},
		{"MQTT anderer Rechner ohne Anmeldung", "mqtt", `{"enabled":true,"host":"10.0.0.9"}`, true},
		{"MQTT gleicher Rechner", "mqtt", `{"enabled":true,"host":"192.168.1.10","port":8883,"user":"u"}`, true},
	}
	for _, c := range cases {
		ta := newTestApp(t, "2026-10-05 07:00:00")
		ta.st.Update(func(s *Settings) {
			s.HA = HASettings{URL: "http://192.168.1.10:8123", Token: "geheim"}
			s.MQTT = MQTTSettings{Enabled: true, Host: "192.168.1.10", Port: 1883, User: "u", Pass: "geheim"}
		})
		w := &webServer{app: ta.app}
		err := w.putSettings(c.section, httptest.NewRequest(http.MethodPut, "/", strings.NewReader(c.body)))
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
		s := ta.st.Snapshot()
		if s.MQTT.Host == "10.0.0.9" && s.MQTT.Pass == "geheim" || strings.Contains(s.HA.URL, "10.0.0.9") && s.HA.Token == "geheim" {
			t.Errorf("%s: altes Geheimnis an neuer Adresse", c.name)
		}
	}
}
