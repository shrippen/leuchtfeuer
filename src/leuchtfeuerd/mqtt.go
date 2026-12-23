package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// Home-Assistant-Anbindung über MQTT mit automatischer Erkennung (MQTT Discovery). Home Assistant kennt über MQTT
// keinen Media-Player; angeboten werden deshalb Lautstärke (number), Stumm (switch), Radio-Sender (select),
// Bluetooth-Kopplung (switch), Wecker-/Timer-Tasten (button), Timer und Schlummertimer (number), Messwerte und
// "Läuft gerade" (sensor), Tastendrücke (event), der Leuchtring (light: Farbe, Helligkeit, Effekte) und Durchsagen
// (text: Adresse einer Audiodatei/TTS, chime | bell | beep oder JSON wie POST /api/announce, auch mit targets). Optional verschlüsselt (TLS).

type mqttBridge struct {
	app    *app
	mu     sync.Mutex
	c      mqtt.Client
	cfgKey string
	id     string
	base   string
}

func newMQTT(a *app) *mqttBridge {
	m := &mqttBridge{app: a}
	b, _ := os.ReadFile("/sys/class/net/" + hw.WifiIface + "/address")
	m.id = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(string(b)), ":", ""))
	if m.id == "" {
		m.id = "leuchtfeuer"
	}
	m.base = "leuchtfeuer/" + m.id
	a.Listen(m.onEvent)
	return m
}

func (m *mqttBridge) connected() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.c != nil && m.c.IsConnectionOpen()
}

func (m *mqttBridge) Run() {
	for {
		s := m.app.st.Snapshot().MQTT
		key := fmt.Sprintf("%v|%s|%d|%s|%s|%s|%s|%v|%v", s.Enabled, s.Host, s.Port, s.User, s.Pass, s.Discovery, m.app.cfg.Get("DEVICE_NAME", hw.DefaultName), s.TLS, s.Insecure)
		m.mu.Lock()
		changed := key != m.cfgKey
		m.mu.Unlock()
		if changed {
			m.disconnect()
			m.mu.Lock()
			m.cfgKey = key
			m.mu.Unlock()
			if s.Enabled && s.Host != "" {
				m.connect(s)
			}
		}
		if m.connected() {
			m.publishState()
		}
		time.Sleep(15 * time.Second)
	}
}

func (m *mqttBridge) disconnect() {
	m.mu.Lock()
	c := m.c
	m.c = nil
	m.mu.Unlock()
	if c != nil {
		m.publish("status", "offline", true)
		c.Disconnect(250)
	}
}

func (m *mqttBridge) publish(sub, payload string, retain bool) {
	m.mu.Lock()
	c := m.c
	m.mu.Unlock()
	if c != nil && c.IsConnectionOpen() {
		c.Publish(m.base+"/"+sub, 0, retain, payload)
	}
}

func (m *mqttBridge) connect(s MQTTSettings) {
	scheme := "tcp"
	if s.TLS {
		scheme = "ssl"
	}
	opts := mqtt.NewClientOptions().
		AddBroker(fmt.Sprintf("%s://%s:%d", scheme, s.Host, s.Port)).
		SetClientID("leuchtfeuer-"+m.id).
		SetAutoReconnect(true).SetConnectRetry(true).SetConnectRetryInterval(10*time.Second).
		SetKeepAlive(30*time.Second).
		SetWill(m.base+"/status", "offline", 0, true)
	if s.User != "" {
		opts.SetUsername(s.User).SetPassword(s.Pass)
	}
	if s.TLS {
		opts.SetTLSConfig(&tls.Config{InsecureSkipVerify: s.Insecure, MinVersion: tls.VersionTLS12})
	}
	opts.SetOnConnectHandler(func(c mqtt.Client) {
		log.Printf("MQTT verbunden (%s:%d)", s.Host, s.Port)
		m.subscribe(c)
		c.Publish("invoke/"+m.id+"/status", 0, true, "") // alte Verfügbarkeit (vor der Umbenennung) löschen
		m.discover(s.Discovery)
		m.publish("status", "online", true)
		m.publishState()
	})
	opts.SetConnectionLostHandler(func(c mqtt.Client, err error) { log.Printf("MQTT getrennt: %v", err) })
	c := mqtt.NewClient(opts)
	c.Connect() // Wiederholung übernimmt die Bibliothek (ConnectRetry)
	m.mu.Lock()
	m.c = c
	m.mu.Unlock()
}

func (m *mqttBridge) subscribe(c mqtt.Client) {
	c.Subscribe(m.base+"/+/set", 0, func(_ mqtt.Client, msg mqtt.Message) {
		parts := strings.Split(msg.Topic(), "/")
		if len(parts) < 2 {
			return
		}
		m.command(parts[len(parts)-2], strings.TrimSpace(string(msg.Payload())))
	})
	c.Subscribe(m.base+"/+/press", 0, func(_ mqtt.Client, msg mqtt.Message) {
		parts := strings.Split(msg.Topic(), "/")
		m.command(parts[len(parts)-2], "PRESS")
	})
}

// startTimer: Minuten aus Home Assistant; die Grenzen prüft der Wecker-Teil.
func (m *mqttBridge) startTimer(payload string) {
	v, err := strconv.ParseFloat(payload, 64)
	if err != nil {
		return
	}
	// erst begrenzen, dann umrechnen: sehr große Zahlen passen nicht in int
	secs := int(min(v*60, maxTimerSecs+1))
	if err := m.app.sch.AddTimer("", secs); err != nil {
		log.Printf("MQTT-Timer: %v", err)
	}
}

func (m *mqttBridge) command(name, payload string) {
	a := m.app
	switch name {
	case "volume":
		if v, err := strconv.ParseFloat(payload, 64); err == nil {
			a.vol.SetVolume(int(v))
		}
	case "mute":
		a.vol.SetMute(payload == "ON")
	case "radio":
		if payload == "off" || payload == "" {
			a.RadioStop()
			return
		}
		for i, p := range a.st.Snapshot().Radio {
			if p.Name == payload {
				a.RadioPlay(i)
			}
		}
	case "pairing":
		act := pairClose
		if payload == "ON" {
			act = pairOpen
		}
		if err := a.Pair(act); err != nil {
			log.Printf("MQTT-Kopplung: %v", err)
		}
	case "timer_minutes":
		m.startTimer(payload)
	case "alarm_stop", "alarm_snooze", "timer_dismiss", "chime", "briefing", "voice":
		if err := a.Do(name); err != nil {
			log.Printf("MQTT-Befehl %s: %v", name, err)
		}
	case "sleep_minutes":
		if v, err := strconv.ParseFloat(payload, 64); err == nil {
			a.sch.SetSleep(int(min(v, maxSleepMins)))
		}
	case "announce":
		r, err := mqttAnnounce(payload)
		if err != nil {
			log.Printf("MQTT-Durchsage: %v", err)
			return
		}
		go func() { // ein stummer Peer darf die nächsten MQTT-Befehle nicht aufhalten
			if _, err := a.ann.Send(r); err != nil {
				log.Printf("MQTT-Durchsage: %v", err)
			}
		}()
	case "ring":
		if hw.ring != nil {
			m.ringCommand(payload)
		}
	default:
		m.controlCommand(name, payload)
	}
	m.publishState()
}

func (m *mqttBridge) onEvent(kind string, data map[string]any) {
	if !m.connected() {
		return
	}
	switch kind {
	case "button":
		b, _ := json.Marshal(map[string]any{"event_type": data["button"], "value": data["value"]})
		m.publish("button", string(b), false)
	case "alarm", "timer":
		b, _ := json.Marshal(data)
		m.publish(kind, string(b), false)
		m.publishState()
	default:
		m.publishState()
	}
}

// ---- Player-Tasten (control.go) ----

// Beschriftung und Symbol der Player-Tasten in Home Assistant.
var controlButtons = map[string][2]string{
	ctlPlay:     {"Weiter", "mdi:play"},
	ctlPause:    {"Pause", "mdi:pause"},
	ctlNext:     {"Nächster", "mdi:skip-next"},
	ctlPrevious: {"Zurück", "mdi:skip-previous"},
}

// discoverControls legt die Tasten an; verfügbar sind sie nur, wenn die Quelle im Vordergrund sie kann.
func (m *mqttBridge) discoverControls(put func(comp, obj string, cfg map[string]any)) {
	for _, c := range controlNames {
		put("button", "source_"+c, map[string]any{
			"name": controlButtons[c][0], "icon": controlButtons[c][1],
			"command_topic": m.base + "/control/set", "payload_press": c,
			"availability_mode": "all",
			"availability": []map[string]string{
				{"topic": m.base + "/status"}, {"topic": m.base + "/control/" + c + "/available"},
			},
		})
	}
}

func (m *mqttBridge) publishControls() {
	s, _ := m.app.src.target("")
	for _, c := range controlNames {
		state := "offline"
		if slices.Contains(s.Controls, c) {
			state = "online"
		}
		m.publish("control/"+c+"/available", state, true)
	}
}

// controlCommand: Thema <base>/control/set mit play, pause, next oder previous.
func (m *mqttBridge) controlCommand(name, payload string) {
	if name != "control" {
		return
	}
	if err := m.app.Control("", payload); err != nil {
		logf("MQTT-Player-Taste %s: %v", payload, err)
	}
}

// ---- Leuchtring als Licht (JSON-Schema) ----

var ringEffects = [][2]string{{"static", "Statisch"}, {"spectrum", "Spektrum"}, {"level", "Pegel"}, {"pulse", "Puls"}}

func ringEffectNames() []string {
	var out []string
	for _, e := range ringEffects {
		out = append(out, e[1])
	}
	return out
}

func (m *mqttBridge) ringState() string {
	v := m.app.st.Snapshot().Viz
	st := map[string]any{"state": onOff(v.Mode != "off"), "brightness": v.Brightness, "color_mode": "rgb"}
	c := [3]float64{1, 1, 1}
	if v.Color == "custom" {
		c = [3]float64{float64(v.RGB[0]) / 255, float64(v.RGB[1]) / 255, float64(v.RGB[2]) / 255}
	} else if x, ok := vizColors[v.Color]; ok && v.Color != "rainbow" {
		c = x
	}
	st["color"] = map[string]int{"r": int(c[0] * 255), "g": int(c[1] * 255), "b": int(c[2] * 255)}
	for _, e := range ringEffects {
		if e[0] == v.Mode {
			st["effect"] = e[1]
		}
	}
	b, _ := json.Marshal(st)
	return string(b)
}

func (m *mqttBridge) ringCommand(payload string) {
	var c struct {
		State      string `json:"state"`
		Brightness *int   `json:"brightness"`
		Color      *struct {
			R, G, B int
		} `json:"color"`
		Effect string `json:"effect"`
	}
	if json.Unmarshal([]byte(payload), &c) != nil {
		return
	}
	// apply überträgt den Befehl; Grenzen setzt allein die Prüfung des Bereichs
	apply := func(v *VizSettings) {
		if c.State == "OFF" {
			v.Mode = "off"
			return
		}
		if c.Effect != "" {
			for _, e := range ringEffects {
				if e[1] == c.Effect {
					v.Mode = e[0]
				}
			}
		} else if v.Mode == "off" {
			v.Mode = "static"
		}
		if c.Brightness != nil {
			v.Brightness = *c.Brightness
		}
		if c.Color != nil {
			v.Color, v.RGB = "custom", [3]int{c.Color.R, c.Color.G, c.Color.B}
		}
	}

	// an einer Kopie ändern: was die Prüfung ablehnt, wird nicht übernommen
	var invalid error
	logSave("Leuchtring", m.app.st.Update(func(s *Settings) {
		v := s.Viz
		apply(&v)
		if invalid = v.check(); invalid == nil {
			s.Viz = v
		}
	}))
	if invalid != nil {
		log.Printf("MQTT-Leuchtring: %v", invalid)
		return
	}
	m.app.emit("settings", nil)
}

func onOff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

func (m *mqttBridge) publishState() {
	if !m.connected() {
		return
	}
	a := m.app
	vol, muted, _ := a.vol.Get()
	m.publish("volume", strconv.Itoa(vol), true)
	m.publish("mute", onOff(muted), true)
	kind, name, state, title := a.pl.Info()
	radio := "off"
	if kind == "radio" {
		radio = name
	}
	m.publish("radio", radio, true)
	m.publish("player", map[bool]string{true: kind + ": " + name, false: "idle"}[kind != ""], true)
	_, _ = state, title
	// "Läuft gerade" über alle Quellen
	src, stitle, sartist := "idle", "", ""
	if act := a.src.Active(); act != "" {
		src = act
		for _, x := range a.src.List() {
			if x.Name == act {
				stitle, sartist = x.Title, x.Artist
			}
		}
	}
	m.publish("source", src, true)
	m.publish("title", stitle, true)
	m.publish("artist", sartist, true)
	m.publishControls()
	m.publish("sleep_minutes", strconv.Itoa((a.sch.SleepRemaining()+59)/60), true)
	m.publish("ring", m.ringState(), true)
	ws := a.wifiFn()
	m.publish("wifi_rssi", strconv.Itoa(ws.RSSI), true)
	m.publish("wifi_loss", strconv.Itoa(ws.LossPct), true)
	sys := a.sysFn()
	m.publish("temperature", strconv.FormatFloat(sys.TempC, 'f', 0, 64), true)
	m.publish("uptime", strconv.Itoa(sys.UptimeSecs), true)
	if t, _ := a.sch.NextAlarm(); !t.IsZero() {
		m.publish("next_alarm", t.Format(time.RFC3339), true)
	} else {
		m.publish("next_alarm", "unknown", true)
	}
	m.publish("alarm_state", a.sch.State().State, true)
	m.publish("pairing", onOff(a.btFn().Open), true)
	m.publish("timers", strconv.Itoa(len(a.st.Snapshot().Timers)), true)
}

func (m *mqttBridge) discover(prefix string) {
	a := m.app
	dev := map[string]any{
		"identifiers":  []string{"leuchtfeuer_" + m.id},
		"name":         a.cfg.Get("DEVICE_NAME", hw.DefaultName),
		"manufacturer": hw.Manufacturer,
		"model":        hw.Model + " (Leuchtfeuer)",
		"sw_version":   a.version,
	}
	put := func(comp, obj string, cfg map[string]any) {
		cfg["unique_id"] = "leuchtfeuer_" + m.id + "_" + obj
		cfg["object_id"] = "leuchtfeuer_" + obj
		cfg["device"] = dev
		if cfg["availability"] == nil {
			cfg["availability_topic"] = m.base + "/status"
		}
		b, _ := json.Marshal(cfg)
		m.mu.Lock()
		c := m.c
		m.mu.Unlock()
		if c != nil {
			c.Publish(fmt.Sprintf("%s/%s/leuchtfeuer_%s/%s/config", prefix, comp, m.id, obj), 0, true, b)
			// bis Oktober 2026 hießen Themen und Entitäten "invoke": alte Einträge in Home Assistant entfernen
			c.Publish(fmt.Sprintf("%s/%s/invoke_%s/%s/config", prefix, comp, m.id, obj), 0, true, "")
		}
	}
	T := func(s string) string { return m.base + "/" + s }
	stations := []string{"off"}
	for _, p := range a.st.Snapshot().Radio {
		stations = append(stations, p.Name)
	}
	put("number", "volume", map[string]any{"name": "Lautstärke", "state_topic": T("volume"), "command_topic": T("volume/set"),
		"min": 0, "max": 100, "step": 1, "icon": "mdi:volume-high", "unit_of_measurement": "%"})
	put("switch", "mute", map[string]any{"name": "Stumm", "state_topic": T("mute"), "command_topic": T("mute/set"), "icon": "mdi:volume-off"})
	put("select", "radio", map[string]any{"name": "Webradio", "state_topic": T("radio"), "command_topic": T("radio/set"), "options": stations, "icon": "mdi:radio"})
	put("sensor", "player", map[string]any{"name": "Wiedergabe", "state_topic": T("player"), "icon": "mdi:play-circle"})
	put("sensor", "title", map[string]any{"name": "Titel", "state_topic": T("title"), "icon": "mdi:music-note"})
	put("switch", "pairing", map[string]any{"name": "Bluetooth-Kopplung offen", "state_topic": T("pairing"), "command_topic": T("pairing/set"), "icon": "mdi:bluetooth-connect"})
	put("number", "timer_minutes", map[string]any{"name": "Timer starten", "command_topic": T("timer_minutes/set"), "min": 1, "max": maxTimerSecs / 60, "step": 1, "unit_of_measurement": "min", "icon": "mdi:timer-outline", "mode": "box"})
	put("sensor", "timers", map[string]any{"name": "Laufende Timer", "state_topic": T("timers"), "icon": "mdi:timer-sand"})
	put("button", "alarm_stop", map[string]any{"name": "Wecker stoppen", "command_topic": T("alarm_stop/press"), "icon": "mdi:alarm-off"})
	put("button", "alarm_snooze", map[string]any{"name": "Wecker schlummern", "command_topic": T("alarm_snooze/press"), "icon": "mdi:alarm-snooze"})
	put("button", "timer_dismiss", map[string]any{"name": "Timer beenden", "command_topic": T("timer_dismiss/press"), "icon": "mdi:timer-off"})
	put("sensor", "next_alarm", map[string]any{"name": "Nächster Wecker", "state_topic": T("next_alarm"), "device_class": "timestamp", "icon": "mdi:alarm"})
	put("sensor", "alarm_state", map[string]any{"name": "Wecker-Zustand", "state_topic": T("alarm_state"), "icon": "mdi:alarm-light"})
	put("sensor", "wifi_rssi", map[string]any{"name": "WLAN-Signal", "state_topic": T("wifi_rssi"), "device_class": "signal_strength", "unit_of_measurement": "dBm", "entity_category": "diagnostic"})
	put("sensor", "wifi_loss", map[string]any{"name": "WLAN-Paketverlust", "state_topic": T("wifi_loss"), "unit_of_measurement": "%", "icon": "mdi:wifi-alert", "entity_category": "diagnostic"})
	put("sensor", "temperature", map[string]any{"name": "Temperatur", "state_topic": T("temperature"), "device_class": "temperature", "unit_of_measurement": "°C", "entity_category": "diagnostic"})
	put("sensor", "uptime", map[string]any{"name": "Laufzeit", "state_topic": T("uptime"), "device_class": "duration", "unit_of_measurement": "s", "entity_category": "diagnostic"})
	put("sensor", "source", map[string]any{"name": "Quelle", "state_topic": T("source"), "icon": "mdi:speaker-wireless"})
	put("sensor", "artist", map[string]any{"name": "Interpret", "state_topic": T("artist"), "icon": "mdi:account-music"})
	put("number", "sleep_minutes", map[string]any{"name": "Schlummertimer", "state_topic": T("sleep_minutes"), "command_topic": T("sleep_minutes/set"),
		"min": 0, "max": maxSleepMins, "step": 5, "unit_of_measurement": "min", "icon": "mdi:sleep", "mode": "box"})
	put("text", "announce", map[string]any{"name": "Durchsage", "command_topic": T("announce/set"), "mode": "text", "max": 255, "icon": "mdi:bullhorn"})
	put("button", "chime", map[string]any{"name": "Gong", "command_topic": T("chime/press"), "icon": "mdi:bell-ring"})
	put("button", "briefing", map[string]any{"name": "Briefing abspielen", "command_topic": T("briefing/press"), "icon": "mdi:weather-sunset-up"})
	put("button", "voice", map[string]any{"name": "Sprachassistent zuhören", "command_topic": T("voice/press"), "icon": "mdi:microphone"})
	m.discoverControls(put)
	// Erweiterungen des Geräts; fehlt eine, wird ihre Entität entfernt (leere Konfiguration)
	drop := func(comp, obj string) {
		m.mu.Lock()
		c := m.c
		m.mu.Unlock()
		if c != nil {
			c.Publish(fmt.Sprintf("%s/%s/leuchtfeuer_%s/%s/config", prefix, comp, m.id, obj), 0, true, "")
		}
	}
	if hw.ring != nil {
		put("light", "ring", map[string]any{"name": "Leuchtring", "schema": "json", "state_topic": T("ring"), "command_topic": T("ring/set"),
			"brightness": true, "brightness_scale": 100, "supported_color_modes": []string{"rgb"}, "effect": true,
			"effect_list": ringEffectNames(), "icon": "mdi:led-strip-variant"})
	} else {
		drop("light", "ring")
	}
	if hw.buttons {
		put("event", "button", map[string]any{"name": "Taste", "state_topic": T("button"), "event_types": hw.ButtonNames})
	} else {
		drop("event", "button")
	}
}

// mqttAnnounce liest eine Durchsage: JSON wie POST /api/announce, Name eines Signaltons oder Adresse.
func mqttAnnounce(payload string) (announceReq, error) {
	if strings.HasPrefix(payload, "{") {
		var r announceReq
		err := json.Unmarshal([]byte(payload), &r)
		return r, err
	}
	if toneNotes(payload) != nil {
		return announceReq{Tone: payload}, nil
	}
	return announceReq{URL: payload}, nil
}
