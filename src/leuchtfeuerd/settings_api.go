package main

import (
	"log"
	"net/http"
	"strings"
	"time"
)

// PUT /api/settings/<Bereich>: dekodieren, prüfen, speichern. Was ein Bereich erlaubt, prüft sein
// check() neben dem Typ (store.go, viz.go, ...); hier steht nur die Zuordnung.

type sectionFn func(w *webServer, r *http.Request) error

// section baut den Ablauf eines Bereichs. check darf den Wert bereinigen (nil = nichts zu prüfen),
// set übernimmt ihn in die Einstellungen.
func section[T any](check func(*T) error, set func(s *Settings, v T)) sectionFn {
	return func(w *webServer, r *http.Request) error {
		var v T
		if err := decode(r, &v); err != nil {
			return err
		}
		if check != nil {
			if err := check(&v); err != nil {
				return err
			}
		}
		return w.app.st.Update(func(s *Settings) { set(s, v) })
	}
}

var sections = map[string]sectionFn{
	"radio": section(checkRadio, func(s *Settings, v []Preset) {
		keepStationIDs(s.Radio, v)
		s.Radio = v
	}),
	"alarms":  section(checkAlarms, func(s *Settings, v []Alarm) { s.Alarms = v }),
	"buttons": section(checkButtons, func(s *Settings, v map[string]map[string]string) { s.Buttons = v }),
	"mqtt":    putMQTT,
	"wifi":    section((*WifiSettings).check, func(s *Settings, v WifiSettings) { s.Wifi = v }),
	"viz":     section((*VizSettings).check, func(s *Settings, v VizSettings) { s.Viz = v }),
	"sources": section((*SourceSettings).check, func(s *Settings, v SourceSettings) { s.Sources = v }),
	"quiet":   putQuiet,
	"eq":      section((*EqSettings).check, func(s *Settings, v EqSettings) { s.Eq = v }),
	"briefing": section((*BriefingSettings).check, func(s *Settings, v BriefingSettings) {
		s.Briefing = v
	}),
	"homeAssistant": putHA,
	"voice":         putVoice,
	"holidays":      section((*holidayReq).check, func(s *Settings, v holidayReq) { s.Holidays = v.Region }),
	"update":        section((*UpdateSettings).check, func(s *Settings, v UpdateSettings) { s.Update = v }),
	"syslog":        section((*SyslogSettings).check, func(s *Settings, v SyslogSettings) { s.Syslog = v }),
	"setup": section(nil, func(s *Settings, v struct {
		Done bool `json:"done"`
	}) {
		s.SetupDone = v.Done
	}),
	"timezone": section((*timezoneReq).check, func(s *Settings, v timezoneReq) { s.Timezone = v.Timezone }),
	"device":   (*webServer).putDevice,
	"https":    (*webServer).putHTTPS,
}

func (w *webServer) putSettings(name string, r *http.Request) error {
	put, ok := sections[name]
	if !ok {
		return errText("unbekannter Bereich %q", "unknown section %q", name)
	}
	return put(w, r)
}

type voiceReq struct {
	VoiceSettings
	Peer *string `json:"peer"` // fehlt = unverändert, sonst sperrte eine Anfrage ohne das Feld Home Assistant aus
}

func (v *voiceReq) check() error {
	if v.Peer != nil {
		v.VoiceSettings.Peer = *v.Peer
	}
	return v.VoiceSettings.check()
}

var putVoiceSettings = section((*voiceReq).check, func(s *Settings, v voiceReq) {
	if v.Peer == nil {
		v.VoiceSettings.Peer = s.Voice.Peer
	}
	s.Voice = v.VoiceSettings
})

// putVoice speichert und wendet die Einstellung an (Sprachassistent neu starten).
func putVoice(w *webServer, r *http.Request) error {
	if err := putVoiceSettings(w, r); err != nil {
		return err
	}
	if w.app.voice != nil {
		go w.app.voice.Apply()
	}
	return nil
}

var putQuietSettings = section((*QuietSettings).check, func(s *Settings, v QuietSettings) { s.Quiet = v })

// putQuiet speichert und wendet die Ruhezeit gleich an.
func putQuiet(w *webServer, r *http.Request) error {
	if err := putQuietSettings(w, r); err != nil {
		return err
	}
	w.app.checkQuiet(w.app.st.Snapshot().Quiet, w.app.sch.Now())
	return nil
}

func (w *webServer) putDevice(r *http.Request) error {
	a := w.app
	v := deviceSettings{SnapcastServer: a.cfg.Get("SNAPCAST_SERVER", "")} // fehlt das Feld, bleibt der Server
	if err := decode(r, &v); err != nil {
		return err
	}
	kv := map[string]string{}
	if v.Name != "" {
		kv["DEVICE_NAME"] = v.Name
	}
	kv["SENDSPIN_SERVER"] = v.SendspinServer
	v.SnapcastServer = strings.TrimSpace(v.SnapcastServer)
	// nur Geändertes prüfen: ein von Hand eingetragener Wert darf die übrigen Felder nicht sperren
	if v.SnapcastServer != a.cfg.Get("SNAPCAST_SERVER", "") {
		if err := checkSnapcastServer(v.SnapcastServer); err != nil {
			return err
		}
	}
	kv["SNAPCAST_SERVER"] = v.SnapcastServer
	if v.DHCPHostname != "" {
		kv["DHCP_HOSTNAME"] = v.DHCPHostname
	}
	if v.BluetoothPairing == "button" || v.BluetoothPairing == "always" {
		kv["BLUETOOTH_PAIRING"] = v.BluetoothPairing
	}
	if v.WebPassword != "" {
		if err := checkNewPassword(v.WebPassword); err != nil {
			return err
		}
		h, err := storePassword(a.cfg, v.WebPassword)
		if err != nil {
			return err
		}
		w.login.setHash(h)
	}
	return a.cfg.Set(kv)
}

func (w *webServer) putHTTPS(r *http.Request) error {
	a := w.app
	var v httpsSettings
	if err := decode(r, &v); err != nil {
		return err
	}
	kv, err := httpsConfig(v, readHTTPSSettings(a.cfg))
	if err != nil {
		return err
	}
	if err := sealConfigSecrets(dataDir, kv); err != nil {
		return err
	}
	if err := a.cfg.Set(kv); err != nil {
		return err
	}
	// die Weboberfläche startet mit der neuen Art neu (der Hook startet leuchtfeuerd binnen 30 s wieder)
	if !demoMode {
		log.Printf("HTTPS: Einstellung geändert (%q), Weboberfläche startet neu", kv["WEB_TLS"])
		go func() { time.Sleep(time.Second); restartService("leuchtfeuerd") }()
	}
	return nil
}
