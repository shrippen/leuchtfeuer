package main

import (
	"net/http"
	"net/url"
	"strings"
)

// Ein gespeichertes Geheimnis (Token von Home Assistant, MQTT-Passwort) gilt für den Rechner, für den es eingegeben wurde.
// Ein leeres Feld heißt "unverändert"; zeigt die Adresse aber auf einen anderen Rechner, muss es neu eingegeben werden.
// Sonst holte es sich, wer nur die Adresse ändern darf, an seinen eigenen Rechner.

var errNewToken = errText("Anderer Rechner: bitte das Token noch einmal eingeben", "Different computer: please enter the token again")

func sameHost(a, b string) bool {
	return strings.EqualFold(urlHost(a), urlHost(b))
}

func urlHost(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return s
	}
	return u.Hostname()
}

func putHA(w *webServer, r *http.Request) error {
	var v HASettings
	if err := decode(r, &v); err != nil {
		return err
	}
	if err := v.check(); err != nil {
		return err
	}
	var moved error
	err := w.app.st.Update(func(s *Settings) {
		if v.Token == "" { // leer = unverändert
			if s.HA.Token != "" && v.URL != "" && !sameHost(v.URL, s.HA.URL) {
				moved = errNewToken
				return
			}
			v.Token = s.HA.Token
		}
		s.HA = v
	})
	if moved != nil {
		return moved
	}
	return err
}

func putMQTT(w *webServer, r *http.Request) error {
	var v MQTTSettings
	if err := decode(r, &v); err != nil {
		return err
	}
	if err := v.check(); err != nil {
		return err
	}
	var moved error
	err := w.app.st.Update(func(s *Settings) {
		same := strings.EqualFold(v.Host, s.MQTT.Host)
		switch {
		case v.Pass != "":
		case same, v.Host == "": // leer = unverändert
			v.Pass = s.MQTT.Pass
		case v.User != "" && s.MQTT.Pass != "":
			moved = errText("Anderer Rechner: bitte das MQTT-Passwort noch einmal eingeben", "Different computer: please enter the MQTT password again")
			return
		}
		s.MQTT = v
	})
	if moved != nil {
		return moved
	}
	return err
}
