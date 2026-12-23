package main

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// Einstellungen von leuchtfeuerd (Weboberfläche, Home Assistant, Wecker, Tasten ...), als JSON auf /data.
// Gemeinsame Schlüssel der Dienst-Skripte (Gerätename, Sendspin-Server, Bluetooth-Modus ...) stehen in der
// Shell-Konfiguration, siehe cfg.go.

type Preset struct {
	ID   string `json:"id,omitempty"` // Ziel der Verweise von Wecker und Briefing (stations.go)
	Name string `json:"name"`
	URL  string `json:"url"`
	UUID string `json:"uuid,omitempty"` // aus der Sendersuche (radio-browser.info)
}

type Alarm struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Time     string `json:"time"` // "07:30"
	Days     []int  `json:"days"` // 0 = Sonntag ... 6 = Samstag; leer = täglich
	Enabled  bool   `json:"enabled"`
	Source   string `json:"source"` // "tone", "briefing", "radio:<Kennung>" (stations.go) oder "url:<Adresse>" (Stream oder Datei, z. B. vom Musikserver)
	Volume   int    `json:"volume"` // Ziel-Lautstärke in %, 0 = unverändert
	RampSecs int    `json:"rampSecs"`
	Snooze   int    `json:"snoozeMin"`
	MaxMins  int    `json:"maxMins"` // automatisch stoppen
	// Lichtwecker: so viele Minuten vor der Weckzeit wird der Leuchtring langsam heller (rot -> warmweiß), 0 = aus
	Sunrise int `json:"sunriseMin"`
	// Beim Stoppen über so viele Sekunden leiser werden, statt abrupt zu enden
	FadeOut int `json:"fadeOutSecs"`
	// An Feiertagen (Settings.Holidays) nicht klingeln
	SkipHolidays bool `json:"skipHolidays"`
	// Einmal aussetzen: an diesem Tag (JJJJ-MM-TT, Zeitzone des Weckers) nicht klingeln
	SkipDate string `json:"skipDate"`
	// Einmaliger Wecker: nur an diesem Tag, danach schaltet er sich ab (alarm_once.go); leer = nach Wochentagen
	OnDate string `json:"onDate,omitempty"`
	// Einmal verschieben (alarm_move.go)
	Move *AlarmMove `json:"move,omitempty"`
}

type Timer struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	End   time.Time `json:"end"`
	Total int       `json:"total"` // Sekunden
	// Sprach-Timer: Id in Home Assistant; angehalten: Restzeit in Sekunden (dann gilt End nicht)
	Wyoming string `json:"wyoming,omitempty"`
	Paused  int    `json:"paused,omitempty"`
}

type MQTTSettings struct {
	Enabled   bool   `json:"enabled"`
	TLS       bool   `json:"tls"`      // verschlüsselt (mqtts, meist Port 8883)
	Insecure  bool   `json:"insecure"` // Zertifikat nicht prüfen (selbst signierter Broker)
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	Pass      string `json:"pass"`
	Discovery string `json:"discovery"` // Präfix der HA-Erkennung, Standard "homeassistant"
}

type WifiSettings struct {
	Enabled     bool `json:"enabled"`
	IntervalSec int  `json:"intervalSec"`
	LossPct     int  `json:"lossPct"`     // ab diesem Paketverlust gilt die Verbindung als schlecht
	RttMs       int  `json:"rttMs"`       // ab dieser mittleren Laufzeit
	Prefer5GHz  bool `json:"prefer5GHz"`  // 5-GHz-Kandidaten zuerst
	PenaltyMins int  `json:"penaltyMins"` // so lange meidet er einen als schlecht erkannten Access Point
	DryRun      bool `json:"dryRun"`      // nur protokollieren, nicht wechseln
}

type Settings struct {
	SetupDone bool                         `json:"setupDone"` // Einrichtungsassistent der Oberfläche durchlaufen
	Timezone  string                       `json:"timezone"`
	Radio     []Preset                     `json:"radio"`
	Alarms    []Alarm                      `json:"alarms"`
	Rung      map[string]time.Time         `json:"rung"` // Wecker-Id -> zuletzt beendeter Weckzeitpunkt (alarm_due.go)
	Timers    []Timer                      `json:"timers"`
	Buttons   map[string]map[string]string `json:"buttons"` // Taste -> Druckart -> Aktion
	MQTT      MQTTSettings                 `json:"mqtt"`
	Wifi      WifiSettings                 `json:"wifi"`
	Viz       VizSettings                  `json:"viz"`      // Leuchtring als Visualizer (viz.go)
	Sources   SourceSettings               `json:"sources"`  // Quellen-Regel und Lautstärkegrenzen (sources.go)
	Quiet     QuietSettings                `json:"quiet"`    // Ruhezeit (quiet.go)
	Eq        EqSettings                   `json:"eq"`       // Klang (eq.go)
	Holidays  string                       `json:"holidays"` // Feiertage für Wecker: "" = aus, "DE" oder "DE-<Land>" (holidays.go)
	Update    UpdateSettings               `json:"update"`   // Updates aus der Oberfläche (update.go)
	Syslog    SyslogSettings               `json:"syslog"`   // Protokolle an einen Syslog-Server (logs.go)
	Briefing  BriefingSettings             `json:"briefing"` // Morgen-Briefing (briefing.go)
	HA        HASettings                   `json:"homeAssistant"`
	Voice     VoiceSettings                `json:"voice"`  // Sprachassistent (voice.go)
	Peers     []Peer                       `json:"peers"`  // andere Leuchtfeuer (peers.go)
	Output    OutputSettings               `json:"output"` // Ausgabe der Tonkette (output.go); gerätebezogen, wird nicht zwischen Geräten kopiert
}

func defaultSettings() Settings {
	return Settings{
		Timezone: "Europe/Berlin",
		Radio: []Preset{
			{Name: "SomaFM Groove Salad", URL: "http://ice1.somafm.com/groovesalad-128-mp3"},
			{Name: "Radio Paradise", URL: "http://stream.radioparadise.com/mp3-128"},
			{Name: "Deutschlandfunk", URL: "https://st01.sslstream.dlf.de/dlf/01/128/mp3/stream.mp3"},
		},
		Buttons: map[string]map[string]string{
			"mic": {"short": "mute_toggle"},
		},
		MQTT:     MQTTSettings{Port: 1883, Discovery: "homeassistant"},
		Wifi:     WifiSettings{Enabled: true, IntervalSec: 20, LossPct: 20, RttMs: 150, Prefer5GHz: false, PenaltyMins: 30},
		Viz:      VizSettings{Mode: "off", Color: "rainbow", Brightness: 60, TimerRing: true},
		Sources:  SourceSettings{Policy: "last", Limits: map[string]SourceLimit{}, DuckDB: 15},
		Quiet:    defaultQuietHours(),
		Eq:       defaultEq(),
		Briefing: defaultBriefing(),
		Voice:    defaultVoice(),
	}
}

type store struct {
	mu   sync.Mutex
	path string
	S    Settings
}

func loadStore(path string) *store {
	st := &store{path: path, S: defaultSettings()}
	if b, err := os.ReadFile(path); err == nil {
		var s Settings
		if json.Unmarshal(b, &s) == nil {
			if !bytes.Contains(b, []byte(`"setupDone"`)) {
				s.SetupDone = true // vorhandene Installation: schon eingerichtet, kein Assistent
			}
			st.S = mergeDefaults(s)
		}
	}
	linkStations(&st.S)
	return st
}

// mergeDefaults füllt Lücken einer älteren Datei mit Standardwerten.
func mergeDefaults(s Settings) Settings {
	d := defaultSettings()
	if s.Timezone == "" {
		s.Timezone = d.Timezone
	}
	if s.Radio == nil {
		s.Radio = d.Radio
	}
	if s.Buttons == nil {
		s.Buttons = d.Buttons
	}
	if s.MQTT.Port == 0 {
		s.MQTT.Port = d.MQTT.Port
	}
	if s.MQTT.Discovery == "" {
		s.MQTT.Discovery = d.MQTT.Discovery
	}
	if s.Wifi.IntervalSec == 0 {
		s.Wifi = d.Wifi
	}
	if s.Viz.Mode == "" {
		s.Viz = d.Viz
	}
	if s.Sources.Policy == "" {
		s.Sources.Policy = d.Sources.Policy
		s.Sources.DuckDB = d.Sources.DuckDB
	}
	if s.Sources.Limits == nil {
		s.Sources.Limits = map[string]SourceLimit{}
	}
	if s.Quiet.From == "" {
		s.Quiet = d.Quiet
	}
	if s.Eq.Version == 0 {
		s.Eq = d.Eq
	}
	if s.Briefing.Items == nil {
		s.Briefing = d.Briefing
	}
	if s.Voice.Port == 0 {
		s.Voice = d.Voice
	}
	return s
}

// Update wendet f unter Sperre an und speichert danach atomar.
func (st *store) Update(f func(s *Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	f(&st.S)
	linkStations(&st.S)
	b, err := json.MarshalIndent(st.S, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(st.path, b, permPrivate)
}

// logSave protokolliert einen Fehler beim Speichern, den der Aufrufer nicht weitergeben kann.
func logSave(what string, err error) {
	if err != nil {
		log.Printf("%s speichern: %v", what, err)
	}
}

// Viz liefert die Visualizer-Einstellungen ohne JSON-Rundlauf (wird 25-mal je Sekunde gelesen).
// RGB ist ein Array (kein Slice): die Kopie teilt nichts.
func (st *store) Viz() VizSettings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.S.Viz
}

// Redacted liefert eine Kopie ohne Geheimnisse (für die Oberfläche und das Diagnosepaket).
// Leere Geheimnisse bedeuten beim Speichern "unverändert".
func (st *store) Redacted() Settings {
	s := st.Snapshot()
	s.MQTT.Pass = ""
	s.HA.Token = ""
	for i := range s.Peers {
		s.Peers[i].Token = ""
	}
	return s
}

// Snapshot liefert eine Kopie (JSON-Rundlauf, damit Slices/Maps nicht geteilt werden).
func (st *store) Snapshot() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	b, _ := json.Marshal(st.S)
	var s Settings
	json.Unmarshal(b, &s)
	return s
}

// checkRadio schneidet Leerraum ab; jeder Sender braucht Name und http(s)-Adresse.
func checkRadio(list *[]Preset) error {
	v := *list
	for i := range v {
		v[i].Name, v[i].URL = strings.TrimSpace(v[i].Name), strings.TrimSpace(v[i].URL)
		if v[i].Name == "" || !isHTTPURL(v[i].URL) {
			return errText("Sender %d: Name und http(s)-Adresse nötig", "station %d: name and http(s) address needed", i+1)
		}
	}
	return nil
}

// checkButtons lässt nur bekannte Aktionen zu.
func checkButtons(m *map[string]map[string]string) error {
	known := map[string]bool{}
	for _, n := range actionNames {
		known[n] = true
	}
	for b, presses := range *m {
		for p, act := range presses {
			if !known[act] {
				return errText("Taste %s/%s: unbekannte Aktion %q", "button %s/%s: unknown action %q", b, p, act)
			}
		}
	}
	return nil
}

// check setzt Standardwerte; TLS ohne eigenen Port wechselt auf den TLS-Port.
func (v *MQTTSettings) check() error {
	if v.Port == 0 {
		v.Port = 1883
	}
	if v.Discovery == "" {
		v.Discovery = "homeassistant"
	}
	if v.TLS && v.Port == 1883 {
		v.Port = 8883
	}
	return nil
}

// check hält die Schwellen in sinnvollen Grenzen.
func (v *WifiSettings) check() error {
	v.IntervalSec = clamp(v.IntervalSec, 10, 600)
	v.LossPct = clamp(v.LossPct, 1, 100)
	v.RttMs = clamp(v.RttMs, 20, 5000)
	v.PenaltyMins = clamp(v.PenaltyMins, 1, 1440)
	return nil
}

type timezoneReq struct {
	Timezone string `json:"timezone"`
}

func (v *timezoneReq) check() error {
	if _, err := time.LoadLocation(v.Timezone); err != nil {
		return errText("Zeitzone %q unbekannt", "unknown time zone %q", v.Timezone)
	}
	return nil
}
