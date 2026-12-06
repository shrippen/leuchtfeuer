package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed web
var webFS embed.FS

// wrapAuth schützt die Oberfläche mit Anmeldeseite und Sitzung.
var wrapAuth = func(w *webServer, h http.Handler) http.Handler { return w.auth(h) }

type webServer struct {
	app    *app
	login  *loginState
	tokens *tokenStore
	https  *httpsMgr // nil: nur HTTP
}

func randomPassword() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(rw http.ResponseWriter, v any) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(rw).Encode(v)
}

func fail(rw http.ResponseWriter, code int, err error) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(code)
	json.NewEncoder(rw).Encode(map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	return json.NewDecoder(r.Body).Decode(v)
}

// ---- Status ----

type statusResp struct {
	Name       string          `json:"name"`
	Version    string          `json:"version"`
	Volume     int             `json:"volume"`
	Muted      bool            `json:"muted"`
	VolKnown   bool            `json:"volumeKnown"`
	WampOK     bool            `json:"wamp"` // Verbindung zur Hersteller-Software (wie device.linkOK)
	Device     deviceStatus    `json:"device"`
	Output     outputStatus    `json:"output"` // gewählte Ausgabe der Tonkette
	Player     map[string]any  `json:"player"`
	Alarm      alarmState      `json:"alarm"`
	NextAlarm  string          `json:"nextAlarm"`
	NextName   string          `json:"nextAlarmName"`
	Timers     []timerView     `json:"timers"`
	Wifi       wifiStatus      `json:"wifi"`
	Sys        sysStatus       `json:"sys"`
	Bluetooth  btState         `json:"bluetooth"`
	BTMode     string          `json:"btMode"`
	MQTT       bool            `json:"mqtt"`
	Buttons    []buttonEvent   `json:"buttons"`
	Now        string          `json:"now"`
	Timezone   string          `json:"timezone"`
	WebDefault bool            `json:"webDefaultPassword"`
	Demo       bool            `json:"demo"`
	Viz        map[string]bool `json:"viz"` // Leuchtring-Visualizer: Tonabgriff gefunden, zeigt gerade an
	Sources    []sourceInfo    `json:"sources"`
	Active     string          `json:"activeSource"`
	SleepSecs  int             `json:"sleepSecs"`
	Clock      clockStatus     `json:"clock"`
	Update     updateInfo      `json:"update"`
	Holiday    string          `json:"holiday"` // heute Feiertag (Name) in der eingestellten Region
	Voice      voiceStatus     `json:"voice"`
	Briefing   bool            `json:"briefing"` // Briefing läuft
	HTTPS      httpsStatus     `json:"https"`
}

type timerView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Remaining int    `json:"remaining"`
	Total     int    `json:"total"`
}

func (w *webServer) status() statusResp {
	a := w.app
	vol, muted, known := a.vol.Get()
	kind, name, state, title := a.pl.Info()
	set := a.st.Snapshot()
	s := statusResp{
		Name: a.cfg.Get("DEVICE_NAME", hw.DefaultName), Version: a.version, Volume: vol, Muted: muted, VolKnown: known,
		WampOK: hw.linkOK == nil || hw.linkOK(a), Device: deviceStatus{ID: hw.ID, Model: hw.Model, Capabilities: hw.capabilities(), Link: hw.Link, LinkOK: hw.linkOK == nil || hw.linkOK(a)}, Player: map[string]any{"kind": kind, "name": name, "state": state, "title": title},
		Alarm: a.sch.State(), Wifi: a.wifiFn(), Sys: a.sysFn(), Bluetooth: a.btFn(),
		BTMode: a.cfg.Get("BLUETOOTH_PAIRING", "button"), MQTT: a.mqttOK(), Buttons: a.Buttons(),
		Now: a.sch.Now().Format(time.RFC3339), Timezone: set.Timezone, Demo: demoMode,
		Viz:     map[string]bool{"tap": demoMode, "active": false},
		Sources: a.src.List(), Active: a.src.Active(), SleepSecs: a.sch.SleepRemaining(), Clock: a.clkFn(),
		Update: a.updateStatus(), Holiday: holidayName(set.Holidays, a.sch.Now()), Output: a.out.Status(),
	}
	s.Sys.Services = a.svcFn()
	s.HTTPS = w.https.Status()
	if a.voice != nil {
		s.Voice = a.voice.Status()
	} else {
		s.Voice = voiceStatus{State: "off"}
	}
	if a.brief != nil {
		s.Briefing = a.brief.Running()
	}
	if a.viz != nil {
		s.Viz = a.viz.Status()
	}
	if t, n := a.sch.NextAlarm(); !t.IsZero() {
		s.NextAlarm, s.NextName = t.Format(time.RFC3339), n
	}
	s.Timers = []timerView{} // nie null ausliefern: die Oberfläche geht von Listen aus
	for _, t := range set.Timers {
		rem := int(t.End.Sub(a.clock()).Seconds())
		if rem < 0 {
			rem = 0
		}
		s.Timers = append(s.Timers, timerView{t.ID, t.Name, rem, t.Total})
	}
	return s
}

// ---- Einstellungen ----

type deviceSettings struct {
	Name             string `json:"name"`
	SendspinServer   string `json:"sendspinServer"`
	DHCPHostname     string `json:"dhcpHostname"`
	BluetoothPairing string `json:"bluetoothPairing"`
	AirPlay          string `json:"airplay"` // on | off (nur lesend; geschaltet wird über die Dienstgruppe airplay)
	WebPassword      string `json:"webPassword,omitempty"`
}

func (w *webServer) device() deviceSettings {
	c := w.app.cfg
	return deviceSettings{
		Name: c.Get("DEVICE_NAME", hw.DefaultName), SendspinServer: c.Get("SENDSPIN_SERVER", ""),
		DHCPHostname: hostName(c), BluetoothPairing: c.Get("BLUETOOTH_PAIRING", "button"),
		AirPlay: c.Get("AIRPLAY", "on"),
	}
}

func (w *webServer) settings() map[string]any {
	set := w.app.st.Redacted() // Passwörter und Schlüssel nie ausliefern
	if set.Radio == nil {
		set.Radio = []Preset{}
	}
	if set.Alarms == nil {
		set.Alarms = []Alarm{}
	}
	if set.Timers == nil {
		set.Timers = []Timer{}
	}
	if set.Buttons == nil {
		set.Buttons = map[string]map[string]string{}
	}
	return map[string]any{
		"settings": set, "device": w.device(), "actions": actionNames, "holidayRegions": holidayRegions,
		"sourceNames": sourceNames, "version": currentVersion(), "podcasts": podcastPresets, "copySections": copySections,
		"services": serviceDefs(), "groups": serviceGroups(w.app.cfg), "buttonNames": hw.ButtonNames,
		"https": readHTTPSSettings(w.app.cfg), "dnsProviders": dnsProviders,
	}
}

// newMux registers every address; routes adds the access check.
func (w *webServer) newMux() *http.ServeMux {
	a := w.app
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	mux.HandleFunc("/api/status", func(rw http.ResponseWriter, r *http.Request) { writeJSON(rw, w.status()) })
	mux.HandleFunc("/api/settings", func(rw http.ResponseWriter, r *http.Request) { writeJSON(rw, w.settings()) })
	mux.HandleFunc("/api/settings/", func(rw http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.Error(rw, "PUT nötig", http.StatusMethodNotAllowed)
			return
		}
		if err := w.putSettings(strings.TrimPrefix(r.URL.Path, "/api/settings/"), r); err != nil {
			fail(rw, 400, err)
			return
		}
		a.emit("settings", nil)
		writeJSON(rw, map[string]bool{"ok": true})
	})
	post := func(path string, f func(r *http.Request) error) {
		mux.HandleFunc(path, func(rw http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				http.Error(rw, "POST nötig", http.StatusMethodNotAllowed)
				return
			}
			if err := f(r); err != nil {
				fail(rw, 400, err)
				return
			}
			writeJSON(rw, map[string]bool{"ok": true})
		})
	}
	post("/api/volume", func(r *http.Request) error {
		var v struct {
			Volume *int `json:"volume"`
			Delta  *int `json:"delta"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		if v.Volume != nil {
			return a.vol.SetVolume(*v.Volume)
		}
		if v.Delta != nil {
			return a.vol.Adjust(*v.Delta)
		}
		return fmt.Errorf("volume oder delta nötig")
	})
	post("/api/mute", func(r *http.Request) error {
		var v struct {
			Muted bool `json:"muted"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.vol.SetMute(v.Muted)
	})
	post("/api/radio/play", func(r *http.Request) error {
		var v struct {
			Index int `json:"index"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.RadioPlay(v.Index)
	})
	post("/api/radio/url", func(r *http.Request) error { // beliebigen Stream als Webradio (Home Assistant, Sendersuche)
		var v struct{ Name, URL, UUID string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.PlayStream(v.Name, v.URL, v.UUID)
	})
	post("/api/radio/stop", func(r *http.Request) error { // stoppt auch ein laufendes Briefing
		if a.brief != nil {
			a.brief.Stop()
		}
		a.pl.Stop()
		return nil
	})
	post("/api/alarm/stop", func(r *http.Request) error { return a.Do("alarm_stop") })
	post("/api/alarm/snooze", func(r *http.Request) error { return a.Do("alarm_snooze") })
	post("/api/timers", func(r *http.Request) error {
		var v struct {
			Name    string `json:"name"`
			Seconds int    `json:"seconds"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		if v.Seconds < 1 || v.Seconds > 24*3600 {
			return fmt.Errorf("Dauer 1 s bis 24 h")
		}
		a.sch.AddTimer(v.Name, v.Seconds)
		return nil
	})
	post("/api/timers/cancel", func(r *http.Request) error {
		var v struct {
			ID string `json:"id"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		a.sch.CancelTimer(v.ID)
		return nil
	})
	post("/api/action", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.Do(v.Action)
	})
	post("/api/bluetooth/pairing", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.Pair(v.Action)
	})
	post("/api/services/restart", func(r *http.Request) error {
		var v struct {
			Name string `json:"name"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return restartService(v.Name)
	})
	mux.HandleFunc("/metrics", w.metrics)
	getJ := func(path string, f func(r *http.Request) (any, error)) {
		mux.HandleFunc(path, func(rw http.ResponseWriter, r *http.Request) {
			v, err := f(r)
			if err != nil {
				fail(rw, 400, err)
				return
			}
			writeJSON(rw, v)
		})
	}
	// Sendersuche
	getJ("/api/radio/search", func(r *http.Request) (any, error) {
		return a.rb.Search(r.URL.Query().Get("q"), r.URL.Query().Get("country"))
	})
	// Klänge austauschen
	getJ("/api/sounds", func(r *http.Request) (any, error) {
		return map[string]any{"tones": listTones(), "vendor": a.sounds.Scan(r.URL.Query().Get("rescan") == "1")}, nil
	})
	post("/api/sounds/upload", func(r *http.Request) error {
		t := r.URL.Query().Get("target")
		b, err := readUpload(r.Body)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return fmt.Errorf("keine Datei")
		}
		if id, ok := strings.CutPrefix(t, "tone:"); ok {
			return replaceTone(id, b)
		}
		if p, ok := strings.CutPrefix(t, "vendor:"); ok {
			return a.sounds.ReplaceVendor(p, b)
		}
		return fmt.Errorf("Ziel tone:<Name> oder vendor:<Pfad>")
	})
	post("/api/sounds/reset", func(r *http.Request) error {
		var v struct{ Target string }
		if err := decode(r, &v); err != nil {
			return err
		}
		if id, ok := strings.CutPrefix(v.Target, "tone:"); ok {
			return resetTone(id)
		}
		if p, ok := strings.CutPrefix(v.Target, "vendor:"); ok {
			return a.sounds.ResetVendor(p)
		}
		return fmt.Errorf("Ziel tone:<Name> oder vendor:<Pfad>")
	})
	post("/api/sounds/play", func(r *http.Request) error { // auf dem Lautsprecher anhören (über die Durchsage)
		var v struct {
			Target   string
			Original bool
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		name, b, err := a.sounds.soundSource(v.Target, v.Original)
		if err != nil {
			return err
		}
		f, err := os.CreateTemp("", "lf-preview-*.wav")
		if err != nil {
			return err
		}
		f.Write(b)
		f.Close()
		time.AfterFunc(5*time.Minute, func() { os.Remove(f.Name()) })
		return a.ann.Play(announceReq{file: f.Name(), Name: name})
	})
	mux.HandleFunc("/api/sounds/file", func(rw http.ResponseWriter, r *http.Request) { // im Browser anhören
		name, b, err := a.sounds.soundSource(r.URL.Query().Get("target"), r.URL.Query().Get("original") == "1")
		if err != nil {
			fail(rw, 400, err)
			return
		}
		rw.Header().Set("Content-Type", "audio/wav")
		rw.Header().Set("Content-Disposition", `inline; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
		rw.Header().Set("Cache-Control", "no-store")
		rw.Write(b)
	})
	// Raum einmessen
	post("/api/measure/start", func(r *http.Request) error {
		var v struct{ Seconds int }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.meas.Start(v.Seconds)
	})
	post("/api/measure/stop", func(r *http.Request) error { a.meas.Stop(); return nil })
	// Briefing
	getJ("/api/briefing/preview", func(r *http.Request) (any, error) {
		if a.brief == nil {
			return nil, fmt.Errorf("Briefing nicht verfügbar")
		}
		return a.brief.Build(a.sch.Now(), false), nil
	})
	post("/api/briefing/start", func(r *http.Request) error {
		if a.brief == nil {
			return fmt.Errorf("Briefing nicht verfügbar")
		}
		return a.brief.Start("api")
	})
	post("/api/briefing/stop", func(r *http.Request) error {
		if a.brief != nil {
			a.brief.Stop()
		}
		if k, _, _, _ := a.pl.Info(); k == "briefing" {
			a.pl.Stop()
		}
		return nil
	})
	getJ("/api/briefing/geocode", func(r *http.Request) (any, error) {
		return a.brief.Geocode(r.URL.Query().Get("q"), r.URL.Query().Get("lang"))
	})
	getJ("/api/briefing/pollen-regions", func(r *http.Request) (any, error) { return a.brief.PollenRegions() })
	// Auswahllisten der Oberfläche (options.go)
	getJ("/api/audio/inputs", func(r *http.Request) (any, error) {
		if demoMode { // nie die Soundkarten des Rechners zeigen, auf dem die Demo läuft
			return audioInputs(""), nil
		}
		return audioInputs("/proc/asound"), nil
	})
	getJ("/api/ha/options", func(r *http.Request) (any, error) { return a.haOptions() })
	getJ("/api/discover", func(r *http.Request) (any, error) { return discover(r.URL.Query().Get("kind")) })
	getJ("/api/audio/level", func(r *http.Request) (any, error) { return a.micLevel(r.URL.Query().Get("dev")) })
	mux.HandleFunc("/api/ha/test", func(rw http.ResponseWriter, r *http.Request) {
		var v struct{ URL, Token string }
		if r.Method != http.MethodPost || decode(r, &v) != nil {
			http.Error(rw, `{"error":"POST {url, token}"}`, http.StatusBadRequest)
			return
		}
		writeJSON(rw, a.haTest(v.URL, v.Token))
	})
	mux.HandleFunc("/api/briefing/check-calendar", func(rw http.ResponseWriter, r *http.Request) {
		var v struct {
			URL  string `json:"url"`
			Days int    `json:"days"`
		}
		if r.Method != http.MethodPost || decode(r, &v) != nil {
			http.Error(rw, `{"error":"POST {url, days}"}`, http.StatusBadRequest)
			return
		}
		res, err := a.checkCalendar(v.URL, v.Days)
		if err != nil {
			rw.WriteHeader(http.StatusBadGateway)
			writeJSON(rw, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(rw, res)
	})
	post("/api/eq/preview", func(r *http.Request) error {
		if a.meas == nil {
			return fmt.Errorf("Hörprobe nicht verfügbar")
		}
		return a.meas.Preview()
	})
	// Sprachassistent
	post("/api/voice/listen", func(r *http.Request) error {
		if a.voice == nil {
			return fmt.Errorf("Sprachassistent nicht verfügbar")
		}
		return a.voice.PushToTalk()
	})
	// andere Leuchtfeuer
	getJ("/api/peers", func(r *http.Request) (any, error) {
		if a.peers == nil {
			return map[string]any{"peers": []peerStatus{}, "found": []foundPeer{}}, nil
		}
		return map[string]any{"peers": a.peers.Status(), "found": a.peers.Found()}, nil
	})
	post("/api/peers/add", func(r *http.Request) error {
		var v struct{ Name, URL, Token string }
		if err := decode(r, &v); err != nil {
			return err
		}
		_, err := a.peers.Add(v.Name, v.URL, v.Token)
		return err
	})
	post("/api/peers/delete", func(r *http.Request) error {
		var v struct{ URL string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.peers.Delete(v.URL)
	})
	post("/api/peers/copy", func(r *http.Request) error {
		var v struct {
			URL      string
			Sections []string
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.peers.Copy(v.URL, v.Sections)
	})
	post("/api/peers/update", func(r *http.Request) error {
		var v struct{ URL string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.peers.Update(v.URL)
	})
	post("/api/peers/action", func(r *http.Request) error {
		var v struct{ URL, Action string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.peers.Action(v.URL, v.Action)
	})
	mux.HandleFunc("/api/logs/stream", func(rw http.ResponseWriter, r *http.Request) {
		if a.logs == nil {
			fail(rw, 503, fmt.Errorf("Protokolle nicht verfügbar"))
			return
		}
		a.logs.stream(rw, r)
	})
	mux.HandleFunc("/api/logs/names", func(rw http.ResponseWriter, r *http.Request) { writeJSON(rw, logNames()) })
	mux.HandleFunc("/api/tokens", func(rw http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(rw, w.tokens.List())
		case http.MethodPost:
			var v struct{ Name, Scope string }
			if err := decode(r, &v); err != nil {
				fail(rw, 400, err)
				return
			}
			tok, t, err := w.tokens.Create(v.Name, v.Scope)
			if err != nil {
				fail(rw, 400, err)
				return
			}
			log.Printf("API-Schlüssel %q (%s) angelegt", t.Name, t.Scope)
			writeJSON(rw, map[string]any{"token": tok, "info": t})
		default:
			http.Error(rw, "GET oder POST", http.StatusMethodNotAllowed)
		}
	})
	post("/api/tokens/delete", func(r *http.Request) error {
		var v struct{ ID string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return w.tokens.Delete(v.ID)
	})
	mux.HandleFunc("/api/ssh-keys", func(rw http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			k, err := listSSHKeys()
			if err != nil {
				fail(rw, 500, err)
				return
			}
			writeJSON(rw, k)
		case http.MethodPost:
			var v struct{ Key string }
			if err := decode(r, &v); err != nil {
				fail(rw, 400, err)
				return
			}
			k, err := addSSHKey(v.Key)
			if err != nil {
				fail(rw, 400, err)
				return
			}
			log.Printf("SSH-Schlüssel %s (%s) eingetragen", k.Fingerprint, k.Comment)
			writeJSON(rw, k)
		default:
			http.Error(rw, "GET oder POST", http.StatusMethodNotAllowed)
		}
	})
	post("/api/ssh-keys/delete", func(r *http.Request) error {
		var v struct{ Fingerprint string }
		if err := decode(r, &v); err != nil {
			return err
		}
		if err := deleteSSHKey(v.Fingerprint); err != nil {
			return err
		}
		log.Printf("SSH-Schlüssel %s entfernt", v.Fingerprint)
		return nil
	})
	mux.HandleFunc("/api/logs", func(rw http.ResponseWriter, r *http.Request) {
		t, err := tailLog(r.URL.Query().Get("name"), 200)
		if err != nil {
			fail(rw, 400, err)
			return
		}
		writeJSON(rw, map[string]string{"log": t})
	})
	mux.HandleFunc("/api/wifi/scan", func(rw http.ResponseWriter, r *http.Request) { writeJSON(rw, a.wifi.Scan()) })
	post("/api/wifi/roam", func(r *http.Request) error {
		var v struct {
			BSSID string `json:"bssid"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.wifi.RoamTo(v.BSSID)
	})
	mux.HandleFunc("/api/led/test", func(rw http.ResponseWriter, r *http.Request) {
		a.led.Animate("success", false)
		writeJSON(rw, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/events", w.events)
	// Ausgabe der Tonkette (output.go)
	mux.HandleFunc("/api/outputs", func(rw http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(rw, a.out.List())
		case http.MethodPut:
			var v struct {
				ID string `json:"id"`
			}
			if err := decode(r, &v); err != nil {
				fail(rw, 400, err)
				return
			}
			if err := a.out.Set(v.ID); err != nil {
				fail(rw, 400, err)
				return
			}
			writeJSON(rw, a.out.List())
		default:
			http.Error(rw, "GET oder PUT nötig", http.StatusMethodNotAllowed)
		}
	})
	post("/api/outputs/bluetooth", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
			Addr   string `json:"addr"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.out.Bluetooth(v.Action, v.Addr)
	})
	post("/api/services/group", func(r *http.Request) error {
		var v struct {
			Group   string `json:"group"`
			Enabled bool   `json:"enabled"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		if err := setGroup(a.cfg, v.Group, v.Enabled); err != nil {
			return err
		}
		a.emit("settings", nil)
		return nil
	})
	post("/api/announce", func(r *http.Request) error {
		var v announceReq
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.ann.Play(v)
	})
	post("/api/sleep", func(r *http.Request) error {
		var v struct {
			Minutes int `json:"minutes"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		a.sch.SetSleep(clamp(v.Minutes, 0, 600))
		return nil
	})
	post("/api/alarms/skip", func(r *http.Request) error {
		var v struct {
			ID   string `json:"id"`
			Skip bool   `json:"skip"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		_, err := a.sch.SkipNext(v.ID, v.Skip)
		return err
	})
	post("/api/bluetooth/control", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		switch v.Action {
		case "play", "pause", "stop", "next", "previous":
			a.bus.Publish("bt-control", map[string]string{"action": v.Action})
			return nil
		}
		return fmt.Errorf("play, pause, stop, next oder previous")
	})
	mux.HandleFunc("/api/backup", func(rw http.ResponseWriter, r *http.Request) {
		sendTarGz(rw, fileName("leuchtfeuer-sicherung", a.cfg.Get("DEVICE_NAME", hw.DefaultName)), writeBackup)
	})
	mux.HandleFunc("/api/diag", func(rw http.ResponseWriter, r *http.Request) {
		sendTarGz(rw, fileName("leuchtfeuer-diagnose", a.cfg.Get("DEVICE_NAME", hw.DefaultName)), w.writeDiag)
	})
	post("/api/restore", func(r *http.Request) error {
		n, err := restoreBackup(http.MaxBytesReader(nil, r.Body, 60<<20))
		if err != nil {
			return err
		}
		log.Printf("Sicherung zurückgespielt (%d Dateien), Dienste starten neu", n)
		restartAllServices()
		return nil
	})
	mux.HandleFunc("/api/update", func(rw http.ResponseWriter, r *http.Request) {
		info, err := a.checkUpdate()
		if err != nil {
			info.Message = err.Error()
		}
		writeJSON(rw, info)
	})
	post("/api/update/install", func(r *http.Request) error { return a.startUpdate() })
	post("/api/update/upload", func(r *http.Request) error {
		r.Body = http.MaxBytesReader(nil, r.Body, 310<<20)
		return a.uploadUpdate(r)
	})
	post("/api/update/rollback", func(r *http.Request) error { return rollbackUpdate() })
	return mux
}

func (w *webServer) routes() http.Handler {
	return wrapAuth(w, w.newMux())
}

// events: Server-Sent Events statt Abfrage alle 2 s. Bei jeder Änderung (Lautstärke, Quelle, Wecker, Einstellungen ...)
// und sonst alle 10 s kommt der vollständige Status; "settings" meldet geänderte Einstellungen. Timer zählt die
// Oberfläche selbst herunter.
func (w *webServer) events(rw http.ResponseWriter, r *http.Request) {
	fl, ok := rw.(http.Flusher)
	if !ok {
		http.Error(rw, "kein Streaming", http.StatusInternalServerError)
		return
	}
	rw.Header().Set("Content-Type", "text/event-stream")
	rw.Header().Set("Cache-Control", "no-store")
	rw.Header().Set("X-Accel-Buffering", "no")
	kick := make(chan string, 8)
	stop := w.app.Listen(func(kind string, _ map[string]any) {
		select {
		case kick <- kind:
		default:
		}
	})
	defer stop()
	send := func(event string, v any) bool {
		b, _ := json.Marshal(v)
		if _, err := fmt.Fprintf(rw, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return false
		}
		fl.Flush()
		return true
	}
	if !send("status", w.status()) {
		return
	}
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case kind := <-kick:
			time.Sleep(150 * time.Millisecond) // Ereignisse bündeln
			settings := kind == "settings"
		drain:
			for {
				select {
				case k := <-kick:
					settings = settings || k == "settings"
				default:
					break drain
				}
			}
			if settings && !send("settings", map[string]bool{"changed": true}) {
				return
			}
			if !send("status", w.status()) {
				return
			}
		case <-t.C:
			if !send("status", w.status()) {
				return
			}
		}
	}
}

// Run startet die Weboberfläche; mit WEB_TLS="on" oder "acme" zusätzlich HTTPS (HTTP leitet dann um).
func (w *webServer) Run(addr string) {
	h := w.routes()
	if w.https != nil {
		port := w.app.cfg.Get("WEB_TLS_PORT", "443")
		w.login.secure = true
		go func() {
			srv := &http.Server{Addr: addr, Handler: redirectHTTPS(port), ReadHeaderTimeout: 10 * time.Second}
			log.Printf("HTTP auf %s leitet auf HTTPS um", addr)
			log.Print(srv.ListenAndServe())
		}()
		w.https.Start(context.Background())
		srv := &http.Server{Addr: ":" + port, Handler: h, ReadHeaderTimeout: 10 * time.Second, TLSConfig: w.https.TLSConfig()}
		log.Printf("Weboberfläche auf :%s (HTTPS, %s)", port, map[string]string{"on": "eigenes Zertifikat", "acme": "Let's Encrypt"}[w.https.mode])
		log.Fatal(srv.ListenAndServeTLS("", ""))
	}
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Weboberfläche auf %s ", addr)
	log.Fatal(srv.ListenAndServe())
}
