package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Prüfungen von putSettings je Bereich: Meldungen wörtlich, Grenzen, Reihenfolge bei mehreren Fehlern.

type putCase struct {
	name, section, body string
	err                 string // wörtliche Fehlermeldung, leer = gültig
	check               func(t *testing.T, s Settings)
}

func runPutCases(t *testing.T, cases []putCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ta := newTestApp(t, "2026-01-05 08:00:00")
			w := &webServer{app: ta.app}
			r := httptest.NewRequest(http.MethodPut, "/api/settings/"+c.section, strings.NewReader(c.body))
			err := w.putSettings(c.section, r)
			if c.err != "" {
				checkPutErr(t, err, c.err)
				return
			}
			if err != nil {
				t.Fatalf("unerwarteter Fehler: %v", err)
			}
			if c.check != nil {
				c.check(t, ta.st.S)
			}
		})
	}
}

// checkPutErr: jede Meldung ist zweisprachig, der deutsche Teil wörtlich. Ausnahme: Fehler der JSON-Bibliothek.
func checkPutErr(t *testing.T, err error, de string) {
	t.Helper()
	if err == nil {
		t.Fatalf("kein Fehler, erwartet %q", de)
	}
	got := err.Error()
	if got != "unexpected EOF" {
		got, _ = checkBilingual(t, got)
	}
	if got != de {
		t.Fatalf("Fehler %q, erwartet %q", got, de)
	}
}

func TestPutRadioAlarmsButtons(t *testing.T) {
	runPutCases(t, []putCase{
		{name: "radio ok", section: "radio", body: `[{"name":" A ","url":" https://x.de/s "}]`, check: func(t *testing.T, s Settings) {
			if len(s.Radio) != 1 || s.Radio[0].Name != "A" || s.Radio[0].URL != "https://x.de/s" {
				t.Fatalf("%+v", s.Radio)
			}
		}},
		{name: "radio http", section: "radio", body: `[{"name":"A","url":"http://x"}]`},
		{name: "radio ohne Name", section: "radio", body: `[{"name":"","url":"http://x"}]`, err: "Sender 1: Name und http(s)-Adresse nötig"},
		{name: "radio ftp", section: "radio", body: `[{"name":"A","url":"http://x"},{"name":"B","url":"ftp://x"}]`, err: "Sender 2: Name und http(s)-Adresse nötig"},
		{name: "radio kaputt", section: "radio", body: `[`, err: "unexpected EOF"},

		{name: "alarm Grenzen", section: "alarms", body: `[{"time":"07:30","volume":500,"rampSecs":-1,"snoozeMin":99,"maxMins":999,"sunriseMin":61,"fadeOutSecs":121,"skipDate":"quatsch"}]`,
			check: func(t *testing.T, s Settings) {
				a := s.Alarms[0]
				if a.ID == "" || a.Volume != 100 || a.RampSecs != 0 || a.Snooze != 60 || a.MaxMins != 240 || a.Sunrise != 60 || a.FadeOut != 120 || a.SkipDate != "" {
					t.Fatalf("%+v", a)
				}
			}},
		{name: "alarm Obergrenzen", section: "alarms", body: `[{"id":"x","time":"07:30","rampSecs":5000,"skipDate":"2026-02-03"}]`,
			check: func(t *testing.T, s Settings) {
				if a := s.Alarms[0]; a.ID != "x" || a.RampSecs != 1800 || a.SkipDate != "2026-02-03" {
					t.Fatalf("%+v", a)
				}
			}},
		{name: "alarm Zeit", section: "alarms", body: `[{"time":"07:30"},{"time":"7.30"}]`, err: "Wecker 2: Uhrzeit HH:MM nötig"},
		{name: "alarm Zeit vor Adresse", section: "alarms", body: `[{"time":"x","source":"url:ftp://a"}]`, err: "Wecker 1: Uhrzeit HH:MM nötig"},
		{name: "alarm Adresse", section: "alarms", body: `[{"time":"07:30","source":"url:ftp://a"}]`, err: "Wecker 1: Adresse muss mit http:// oder https:// beginnen"},
		{name: "alarm Adresse ok", section: "alarms", body: `[{"time":"07:30","source":"url:http://a"},{"time":"07:30","source":"radio:1"}]`},

		{name: "tasten ok", section: "buttons", body: `{"mic":{"short":"mute_toggle"}}`},
		{name: "tasten unbekannt", section: "buttons", body: `{"mic":{"short":"gibtsnicht"}}`, err: `Taste mic/short: unbekannte Aktion "gibtsnicht"`},
	})
}

func TestPutMQTTWifiViz(t *testing.T) {
	runPutCases(t, []putCase{
		{name: "mqtt Standard", section: "mqtt", body: `{"host":"h"}`, check: func(t *testing.T, s Settings) {
			if s.MQTT.Port != 1883 || s.MQTT.Discovery != "homeassistant" {
				t.Fatalf("%+v", s.MQTT)
			}
		}},
		{name: "mqtt TLS", section: "mqtt", body: `{"tls":true}`, check: func(t *testing.T, s Settings) {
			if s.MQTT.Port != 8883 {
				t.Fatalf("%+v", s.MQTT)
			}
		}},
		{name: "mqtt TLS eigener Port", section: "mqtt", body: `{"tls":true,"port":9999,"discovery":"x"}`, check: func(t *testing.T, s Settings) {
			if s.MQTT.Port != 9999 || s.MQTT.Discovery != "x" {
				t.Fatalf("%+v", s.MQTT)
			}
		}},
		{name: "wifi unten", section: "wifi", body: `{"intervalSec":1,"lossPct":0,"rttMs":1,"penaltyMins":0}`, check: func(t *testing.T, s Settings) {
			if w := s.Wifi; w.IntervalSec != 10 || w.LossPct != 1 || w.RttMs != 20 || w.PenaltyMins != 1 {
				t.Fatalf("%+v", w)
			}
		}},
		{name: "wifi oben", section: "wifi", body: `{"intervalSec":9999,"lossPct":101,"rttMs":99999,"penaltyMins":9999}`, check: func(t *testing.T, s Settings) {
			if w := s.Wifi; w.IntervalSec != 600 || w.LossPct != 100 || w.RttMs != 5000 || w.PenaltyMins != 1440 {
				t.Fatalf("%+v", w)
			}
		}},
		{name: "viz Grenzen", section: "viz", body: `{"mode":"pulse","color":"custom","rgb":[-5,300,7],"brightness":1,"rotate":99}`, check: func(t *testing.T, s Settings) {
			if v := s.Viz; v.Brightness != 5 || v.Rotate != 11 || v.RGB != [3]int{0, 255, 7} {
				t.Fatalf("%+v", v)
			}
		}},
		{name: "viz hell", section: "viz", body: `{"mode":"off","color":"rainbow","brightness":500,"rotate":-3}`, check: func(t *testing.T, s Settings) {
			if v := s.Viz; v.Brightness != 100 || v.Rotate != 0 {
				t.Fatalf("%+v", v)
			}
		}},
		{name: "viz Anzeige", section: "viz", body: `{"mode":"x","color":"y"}`, err: `unbekannte Anzeige "x"`},
		{name: "viz Farbe", section: "viz", body: `{"mode":"off","color":"y"}`, err: `unbekannte Farbe "y"`},
	})
}

func TestPutSourcesEqBriefing(t *testing.T) {
	runPutCases(t, []putCase{
		{name: "ruhezeit Uhrzeit", section: "quiet", body: `{"from":"25:00","to":"07:00"}`, err: `ungültige Uhrzeit "25:00"`},
		{name: "ruhezeit leer", section: "quiet", body: `{"from":"07:00","to":"7:00"}`, err: "Beginn und Ende der Ruhezeit sind gleich"},
		{name: "ruhezeit Grenzen", section: "quiet", body: `{"enabled":true,"from":"22:00","to":"7:00","max":500,"announce":-3,"ring":101}`, check: func(t *testing.T, s Settings) {
			if want := (QuietSettings{Enabled: true, From: "22:00", To: "07:00", Max: 100, Ring: 100}); s.Quiet != want {
				t.Fatalf("%+v", s.Quiet)
			}
		}},
		{name: "quellen Regel", section: "sources", body: `{"policy":"x"}`, err: "Quellen-Regel last oder mix"},
		{name: "quellen Grenzen", section: "sources", body: `{"policy":"mix","max":500,"duckDB":99,"limits":{"a":{"max":200,"start":-1,"trimDB":50},"b":{"max":0,"start":0,"trimDB":0}}}`,
			check: func(t *testing.T, s Settings) {
				v := s.Sources
				if v.Max != 100 || v.DuckDB != 40 || len(v.Limits) != 1 || v.Limits["a"] != (SourceLimit{Max: 100, Start: 0, TrimDB: 20}) {
					t.Fatalf("%+v", v)
				}
			}},
		{name: "eq Grenzen", section: "eq", body: `{"version":7,"bass":50,"treble":-50,"room":[{"hz":5,"db":9,"q":0}]}`, check: func(t *testing.T, s Settings) {
			v := s.Eq
			if v.Version != 1 || v.Bass != 12 || v.Treble != -12 || len(v.Room) != 1 || v.Room[0] != (PEQBand{Hz: 20, DB: 6, Q: 0.3}) {
				t.Fatalf("%+v", v)
			}
		}},

		{name: "briefing Sprache", section: "briefing", body: `{"lang":"fr"}`, check: func(t *testing.T, s Settings) {
			if s.Briefing.Lang != "de" {
				t.Fatalf("%+v", s.Briefing)
			}
		}},
		{name: "briefing en", section: "briefing", body: `{"lang":"en"}`, check: func(t *testing.T, s Settings) {
			if s.Briefing.Lang != "en" {
				t.Fatalf("%+v", s.Briefing)
			}
		}},
		{name: "briefing Ort", section: "briefing", body: `{"lat":91}`, err: "Ort: Koordinaten ungültig"},
		{name: "briefing Ort Lon", section: "briefing", body: `{"lon":-181}`, err: "Ort: Koordinaten ungültig"},
		{name: "briefing Ort vor Bausteinen", section: "briefing", body: `{"lat":91,"items":[{"type":"x"}]}`, err: "Ort: Koordinaten ungültig"},
		{name: "briefing zu viele", section: "briefing", body: `{"items":[` + strings.Repeat(`{"type":"text"},`, 20) + `{"type":"text"}]}`, err: "höchstens 20 Bausteine"},
		{name: "briefing 20", section: "briefing", body: `{"items":[` + strings.Repeat(`{"type":"text"},`, 19) + `{"type":"text"}]}`},
		{name: "briefing Art", section: "briefing", body: `{"items":[{"type":"text"},{"type":"x"}]}`, err: `Baustein 2: unbekannte Art "x"`},
		{name: "briefing Kalender ohne Adresse", section: "briefing", body: `{"items":[{"type":"calendar","on":true,"name":"K","url":"ftp://x"}]}`, err: "Baustein 1 (K): Adresse nötig"},
		{name: "briefing Podcast ohne Adresse", section: "briefing", body: `{"items":[{"type":"podcast","on":true,"name":"P"}]}`, err: "Baustein 1 (P): Adresse nötig"},
		{name: "briefing Kalender aus", section: "briefing", body: `{"items":[{"type":"calendar","on":false,"url":"ftp://x"}]}`},
		{name: "briefing webcal", section: "briefing", body: `{"items":[{"type":"calendar","on":true,"url":"webcal://x"},{"type":"podcast","on":true,"url":"http://x"},{"type":"calendar","on":true,"url":"https://x","days":9}]}`,
			check: func(t *testing.T, s Settings) {
				if s.Briefing.Items[2].Days != 7 {
					t.Fatalf("%+v", s.Briefing.Items)
				}
			}},
		{name: "briefing Baustein 1 vor Art 2", section: "briefing", body: `{"items":[{"type":"calendar","on":true,"url":""},{"type":"x"}]}`, err: "Baustein 1 (): Adresse nötig"},
		{name: "briefing Sprachausgabe", section: "briefing", body: `{"tts":"x"}`, err: "Sprachausgabe: ha, url oder leer"},
		{name: "briefing Sprachausgabe Adresse", section: "briefing", body: `{"tts":"url","ttsUrl":"http://x"}`, err: "Sprachausgabe: Adresse braucht {text}"},
		{name: "briefing Sprachausgabe ok", section: "briefing", body: `{"tts":"url","ttsUrl":"http://x?t={text}","then":"radio:1"}`},
		{name: "briefing danach", section: "briefing", body: `{"then":"x"}`, err: "danach: leer oder radio:<Sender-Kennung>"},
		{name: "briefing Sprachausgabe vor danach", section: "briefing", body: `{"tts":"x","then":"x"}`, err: "Sprachausgabe: ha, url oder leer"},
	})
}

func TestPutHAVoiceHolidays(t *testing.T) {
	runPutCases(t, []putCase{
		{name: "ha Adresse", section: "homeAssistant", body: `{"url":"ftp://x"}`, err: "Home Assistant: Adresse mit http:// oder https://"},
		{name: "ha bereinigt", section: "homeAssistant", body: `{"url":" http://ha:8123/// ","token":"t"}`, check: func(t *testing.T, s Settings) {
			if s.HA.URL != "http://ha:8123" || s.HA.Token != "t" {
				t.Fatalf("%+v", s.HA)
			}
		}},
		{name: "ha leer", section: "homeAssistant", body: `{"url":""}`},

		{name: "voice Standard", section: "voice", body: `{"mic":" hw:1 ","duckDB":99}`, check: func(t *testing.T, s Settings) {
			if v := s.Voice; v.Port != 10700 || v.Mode != "wake" || v.Mic != "hw:1" || v.DuckDB != 40 {
				t.Fatalf("%+v", v)
			}
		}},
		{name: "voice Port unten", section: "voice", body: `{"port":80,"mode":"button"}`, check: func(t *testing.T, s Settings) {
			if v := s.Voice; v.Port != 1024 || v.Mode != "button" {
				t.Fatalf("%+v", v)
			}
		}},
		{name: "voice Port oben", section: "voice", body: `{"port":70000}`, check: func(t *testing.T, s Settings) {
			if s.Voice.Port != 65535 {
				t.Fatalf("%+v", s.Voice)
			}
		}},
		{name: "voice Mikrofon", section: "voice", body: `{"mic":"a b"}`, err: "Mikrofon: ALSA-Gerätename wie leuchtfeuer_mic oder plughw:2,0"},
		{name: "voice Mikrofon Zeichen", section: "voice", body: `{"mic":"a;b"}`, err: "Mikrofon: ALSA-Gerätename wie leuchtfeuer_mic oder plughw:2,0"},

		{name: "Feiertage", section: "holidays", body: `{"region":"DE-BY"}`, check: func(t *testing.T, s Settings) {
			if s.Holidays != "DE-BY" {
				t.Fatal(s.Holidays)
			}
		}},
		{name: "Feiertage aus", section: "holidays", body: `{"region":""}`},
		{name: "Feiertage unbekannt", section: "holidays", body: `{"region":"FR"}`, err: `unbekannte Feiertags-Region "FR"`},
	})
}

func TestPutUpdateSyslogMisc(t *testing.T) {
	runPutCases(t, []putCase{
		{name: "update http", section: "update", body: `{"url":"http://x"}`, err: "Release-Adresse muss mit https:// beginnen"},
		{name: "update https", section: "update", body: `{"url":"https://x"}`},
		{name: "update leer", section: "update", body: `{}`},

		{name: "syslog Adresse nötig", section: "syslog", body: `{"enabled":true,"host":"  "}`, err: "Syslog: Adresse nötig"},
		{name: "syslog Port in Adresse", section: "syslog", body: `{"host":"a:514"}`, err: "Syslog: nur Name oder IP-Adresse, Port extra"},
		{name: "syslog Pfad", section: "syslog", body: `{"host":"a/b"}`, err: "Syslog: nur Name oder IP-Adresse, Port extra"},
		{name: "syslog IPv6", section: "syslog", body: `{"host":"[::1]","port":70000,"proto":"x"}`, check: func(t *testing.T, s Settings) {
			if v := s.Syslog; v.Host != "[::1]" || v.Port != 65535 || v.Proto != "udp" {
				t.Fatalf("%+v", v)
			}
		}},
		{name: "syslog Standard", section: "syslog", body: `{"host":" h ","proto":"tcp"}`, check: func(t *testing.T, s Settings) {
			if v := s.Syslog; v.Host != "h" || v.Port != 514 || v.Proto != "tcp" {
				t.Fatalf("%+v", v)
			}
		}},
		{name: "syslog Port unten", section: "syslog", body: `{"port":-4}`, check: func(t *testing.T, s Settings) {
			if s.Syslog.Port != 1 {
				t.Fatalf("%+v", s.Syslog)
			}
		}},

		{name: "Einrichtung", section: "setup", body: `{"done":true}`, check: func(t *testing.T, s Settings) {
			if !s.SetupDone {
				t.Fatal("setupDone fehlt")
			}
		}},
		{name: "Zeitzone", section: "timezone", body: `{"timezone":"Europe/Paris"}`, check: func(t *testing.T, s Settings) {
			if s.Timezone != "Europe/Paris" {
				t.Fatal(s.Timezone)
			}
		}},
		{name: "Zeitzone unbekannt", section: "timezone", body: `{"timezone":"Mars/Olympus"}`, err: `Zeitzone "Mars/Olympus" unbekannt`},
		{name: "Bereich unbekannt", section: "nix", body: `{}`, err: `unbekannter Bereich "nix"`},
	})
}

func TestIsHTTPURL(t *testing.T) {
	for u, want := range map[string]bool{"http://a": true, "https://a": true, "ftp://a": false, "": false, "HTTP://a": false, "webcal://a": false, " http://a": false} {
		if got := isHTTPURL(u); got != want {
			t.Errorf("isHTTPURL(%q) = %v", u, got)
		}
	}
}

func TestPutDevice(t *testing.T) {
	ta := newTestApp(t, "2026-01-05 08:00:00")
	w := &webServer{app: ta.app}
	put := func(body string) error {
		return w.putSettings("device", httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body)))
	}
	if err := put(`{"name":"Küche","sendspinServer":"s","dhcpHostname":"k","bluetoothPairing":"always"}`); err != nil {
		t.Fatal(err)
	}
	d := w.device()
	if d.Name != "Küche" || d.SendspinServer != "s" || d.DHCPHostname != "k" || d.BluetoothPairing != "always" {
		t.Fatalf("%+v", d)
	}

	// ungültiger Kopplungsmodus bleibt unverändert
	if err := put(`{"bluetoothPairing":"nie"}`); err != nil {
		t.Fatal(err)
	}
	if got := w.device().BluetoothPairing; got != "always" {
		t.Fatalf("Kopplung %q", got)
	}
}

// Snapcast braucht einen Server: gespeichert wie SENDSPIN_SERVER, geprüft auf Name oder IP mit Port (Q1-09).
func TestPutDeviceSnapcast(t *testing.T) {
	ta := newTestApp(t, "2026-01-05 08:00:00")
	w := &webServer{app: ta.app}
	put := func(server string) error {
		b, _ := json.Marshal(map[string]string{"snapcastServer": server})
		return w.putSettings("device", httptest.NewRequest(http.MethodPut, "/", bytes.NewReader(b)))
	}
	for _, ok := range []string{"192.168.1.20", "nas", "snap.fritz.box:1704", ""} {
		if err := put(ok); err != nil {
			t.Fatalf("%q: %v", ok, err)
		}
		if got := ta.app.cfg.Get("SNAPCAST_SERVER", "-"); got != ok {
			t.Fatalf("%q gespeichert als %q", ok, got)
		}
	}
	for _, bad := range []string{"a b", "nas;reboot", "$(id)", "`id`", "http://nas", "-x", "nas:0", "nas:70000", "fe80::1"} {
		if err := put(bad); err == nil {
			t.Errorf("%q angenommen", bad)
		}
	}
	if got := ta.app.cfg.Get("SNAPCAST_SERVER", "-"); got != "" {
		t.Fatalf("nach Fehlern %q", got)
	}

	// ein von Hand eingetragener Wert, der unverändert mitkommt, verhindert das Speichern nicht
	if err := ta.app.cfg.Set(map[string]string{"SNAPCAST_SERVER": "fe80::1"}); err != nil {
		t.Fatal(err)
	}
	if err := put("fe80::1"); err != nil {
		t.Fatal(err)
	}
	// eine vor dem Update geöffnete Seite schickt das Feld nicht: der Server bleibt
	if err := w.putSettings("device", httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"name":"Bad"}`))); err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(w.device()); !bytes.Contains(b, []byte(`"snapcastServer":"fe80::1"`)) {
		t.Fatalf("gelesen %s", b)
	}
}
