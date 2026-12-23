package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"regexp"
	"strconv"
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

func writeJSON(rw http.ResponseWriter, v any) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(rw).Encode(v)
}

func fail(rw http.ResponseWriter, code int, err error) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(code)
	json.NewEncoder(rw).Encode(map[string]string{"error": relang(err).Error()})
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
	WampOK     bool            `json:"wamp"` // veraltet, entfällt mit 2.0: wie device.linkOK
	Device     deviceStatus    `json:"device"`
	Output     outputStatus    `json:"output"` // gewählte Ausgabe der Tonkette
	Player     map[string]any  `json:"player"`
	Alarm      alarmState      `json:"alarm"`
	NextAlarm  string          `json:"nextAlarm"`
	NextName   string          `json:"nextAlarmName"`
	NextID     string          `json:"nextAlarmId"`
	AlarmTimes ringTimes       `json:"alarmTimes"` // nächster Weckzeitpunkt je Wecker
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
	Quiet      bool            `json:"quiet"` // gerade Ruhezeit
	Group      groupBrief      `json:"group"`
	Clock      clockStatus     `json:"clock"`
	Update     updateInfo      `json:"update"`
	Holiday    string          `json:"holiday"` // heute Feiertag (Name) in der eingestellten Region
	Voice      voiceStatus     `json:"voice"`
	Briefing   bool            `json:"briefing"` // Briefing läuft
	HTTPS      httpsStatus     `json:"https"`
	Spotify    string          `json:"spotify"`
	Sendspin   sendspinReport  `json:"sendspin"`
}

type timerView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Remaining int    `json:"remaining"`
	Total     int    `json:"total"`
	Paused    bool   `json:"paused,omitempty"`
}

func (w *webServer) status() statusResp {
	a := w.app
	vol, muted, known := a.vol.Get()
	kind, name, state, title := a.pl.Info()
	set := a.st.Snapshot()
	s := statusResp{
		Name: a.cfg.Get("DEVICE_NAME", hw.DefaultName), Version: a.version, Volume: vol, Muted: muted, VolKnown: known,
		WampOK: hw.linkOK == nil || hw.linkOK(a), Device: hw.status(a), Player: map[string]any{"kind": kind, "name": name, "state": state, "title": title},
		Alarm: a.sch.State(), Wifi: a.wifiFn(), Sys: a.sysFn(), Bluetooth: a.btFn(),
		BTMode: a.cfg.Get("BLUETOOTH_PAIRING", "button"), MQTT: a.mqttOK(), Buttons: a.Buttons(),
		Now: a.sch.Now().Format(time.RFC3339), Timezone: set.Timezone, Demo: demoMode,
		Viz:     map[string]bool{"tap": demoMode, "active": false},
		Sources: a.src.List(), Active: a.src.Active(), SleepSecs: a.sch.SleepRemaining(), Clock: a.clkFn(),
		Update: a.updateStatus(), Holiday: holidayName(set.Holidays, a.sch.Now()), Output: a.out.Status(), Sendspin: a.spin.Status(),
	}
	_, s.Quiet = a.quiet.now()
	s.Group = a.grp.Brief()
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
	if a.logs != nil {
		s.Spotify = a.logs.Spotify()
	}
	if a.viz != nil {
		s.Viz = a.viz.Status()
	}
	if t, n := a.sch.NextAlarm(); !t.IsZero() {
		s.NextAlarm, s.NextName, s.NextID = t.Format(time.RFC3339), n.Name, n.ID
	}
	s.AlarmTimes = a.sch.AlarmTimes()
	s.Timers = []timerView{} // nie null ausliefern: die Oberfläche geht von Listen aus
	for _, t := range set.Timers {
		rem := int(t.End.Sub(a.clock()).Seconds())
		if rem < 0 {
			rem = 0
		}
		if t.Paused > 0 {
			rem = t.Paused
		}
		s.Timers = append(s.Timers, timerView{t.ID, t.Name, rem, t.Total, t.Paused > 0})
	}
	return s
}

// ---- Einstellungen ----

type deviceSettings struct {
	Name             string `json:"name"`
	SendspinServer   string `json:"sendspinServer"`
	SnapcastServer   string `json:"snapcastServer"`
	DHCPHostname     string `json:"dhcpHostname"`
	BluetoothPairing string `json:"bluetoothPairing"`
	AirPlay          string `json:"airplay"` // on | off (nur lesend; geschaltet wird über die Dienstgruppe airplay)
	WebPassword      string `json:"webPassword,omitempty"`
}

// Name oder IPv4, Port wahlweise: snapclient.sh trennt am letzten Doppelpunkt, IPv6 geht damit nicht.
var snapServerRe = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_-]*[A-Za-z0-9_])?(?:\.[A-Za-z0-9_](?:[A-Za-z0-9_-]*[A-Za-z0-9_])?)*\.?(?::([0-9]{1,5}))?$`)

func checkSnapcastServer(v string) error {
	m := snapServerRe.FindStringSubmatch(v)
	if v == "" || m != nil && validPort(m[1]) {
		return nil
	}
	return errText("Snapcast-Server: Name oder IP-Adresse, Port wahlweise (z. B. nas:1704)", "Snapcast server: name or IP address, port optional (e.g. nas:1704)")
}

// validPort: leer (Standardport) oder 1 bis 65535.
func validPort(p string) bool {
	if p == "" {
		return true
	}
	n, err := strconv.Atoi(p)
	return err == nil && n >= 1 && n <= 65535
}

func (w *webServer) device() deviceSettings {
	c := w.app.cfg
	return deviceSettings{
		Name: c.Get("DEVICE_NAME", hw.DefaultName), SendspinServer: c.Get("SENDSPIN_SERVER", ""), SnapcastServer: c.Get("SNAPCAST_SERVER", ""),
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
		"sourceNames": sourceNames, "announceTones": toneNames(), "version": currentVersion(), "podcasts": podcastPresets, "copySections": copySections,
		"services": serviceDefs(), "groups": serviceGroups(w.app.cfg), "buttonNames": hw.ButtonNames,
		"https": readHTTPSSettings(w.app.cfg), "dnsProviders": dnsProviders,
	}
}

// newMux registers every address; routes adds the access check.
func (w *webServer) newMux() *http.ServeMux {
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
		w.app.emit("settings", nil)
		writeJSON(rw, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/metrics", w.metrics)
	for _, add := range []func(*http.ServeMux){
		w.volumeRoutes, w.radioRoutes, w.alarmRoutes, w.timerRoutes, w.playerRoutes, w.actionRoutes,
		w.soundRoutes, w.measureRoutes, w.briefingRoutes, w.optionRoutes, w.peerRoutes, w.accessRoutes, w.deviceRoutes,
		w.wifiRoutes, w.bluetoothRoutes,
		w.outputRoutes, w.sendspinRoutes, w.announceRoutes, w.backupRoutes, w.updateRoutes,
		w.groupRoutes,
	} {
		add(mux)
	}
	return mux
}

func (w *webServer) routes() http.Handler {
	return w.withGroupState(wrapAuth(w, w.newMux()))
}

// postRoute registers POST-only handlers that answer {"ok":true} or 400 with the error.
func postRoute(mux *http.ServeMux) func(string, func(*http.Request) error) {
	return func(path string, f func(r *http.Request) error) {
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
}

// getRoute registers handlers that answer a JSON value or 400 with the error.
func getRoute(mux *http.ServeMux) func(string, func(*http.Request) (any, error)) {
	return func(path string, f func(r *http.Request) (any, error)) {
		mux.HandleFunc(path, func(rw http.ResponseWriter, r *http.Request) {
			v, err := f(r)
			if err != nil {
				fail(rw, 400, err)
				return
			}
			writeJSON(rw, v)
		})
	}
}

// actionRoutes: benannte Aktionen, Dienste neu starten.
func (w *webServer) actionRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	post("/api/action", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.Do(v.Action)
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
}

// optionRoutes: Auswahllisten der Oberfläche (options.go) und Sprachassistent.
func (w *webServer) optionRoutes(mux *http.ServeMux) {
	a := w.app
	post, getJ := postRoute(mux), getRoute(mux)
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
	post("/api/voice/listen", func(r *http.Request) error {
		if a.voice == nil {
			return errText("Sprachassistent nicht verfügbar", "voice assistant not available")
		}
		return a.voice.PushToTalk()
	})
	post("/api/voice/allow", func(r *http.Request) error {
		var v struct {
			Address string `json:"address"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		if a.voice == nil {
			return errText("Sprachassistent nicht verfügbar", "voice assistant not available")
		}
		return a.voice.Allow(v.Address)
	})
}

// deviceRoutes: Protokolle, LED, Ereignisse, Dienstgruppen.
func (w *webServer) deviceRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	mux.HandleFunc("/api/logs/stream", func(rw http.ResponseWriter, r *http.Request) {
		if a.logs == nil {
			fail(rw, 503, errText("Protokolle nicht verfügbar", "logs not available"))
			return
		}
		a.logs.stream(rw, r)
	})
	mux.HandleFunc("/api/logs/names", func(rw http.ResponseWriter, r *http.Request) { writeJSON(rw, logNames()) })
	mux.HandleFunc("/api/logs", func(rw http.ResponseWriter, r *http.Request) {
		t, err := tailLog(r.URL.Query().Get("name"), 200)
		if err != nil {
			fail(rw, 400, err)
			return
		}
		writeJSON(rw, map[string]string{"log": t})
	})
	mux.HandleFunc("/api/led/test", func(rw http.ResponseWriter, r *http.Request) {
		a.led.Animate("success", false)
		writeJSON(rw, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/events", w.events)
	// Ausgabe der Tonkette (output.go)
	post("/api/services/group", func(r *http.Request) error {
		var v groupChange
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.switchGroup(v)
	})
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
