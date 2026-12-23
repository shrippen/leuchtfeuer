package main

import (
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Schritte beim Start des Dienstes; die Reihenfolge steht in main().

// initPassword liefert den Hash des Passworts der Weboberfläche; fehlt eines, erzeugt es eins und protokolliert es.
func initPassword(cfg *shellConfig) string {
	hash := cfg.Get("WEB_PASSWORD_HASH", "")
	if plain := cfg.Get("WEB_PASSWORD", ""); plain != "" { // Altbestand: Klartext einmalig in einen Hash umwandeln
		if hash == "" && checkNewPassword(plain) == nil {
			hash, _ = storePassword(cfg, plain)
		} else {
			cfg.Delete("WEB_PASSWORD")
		}
	}
	if hash != "" {
		return hash
	}

	pw := randomPassword()
	hash, err := storePassword(cfg, pw)
	if err != nil {
		log.Printf("Passwort speichern: %v", err)
	}
	log.Printf("Weboberfläche: kein Passwort gesetzt, einmalig erzeugt: %s (ändern: scripts/set-web-password.sh)", pw)
	return hash
}

// startMixer richtet Tonkette und Quellen-Regler ein.
func (a *app) startMixer() {
	// Lautstärke ("Leuchtfeuer Music": gespiegelt oder eigen) und Quellen-Regler
	a.out.ensureConf()
	a.mix = newMixSync(amixer{card: hw.MixerCard})
	a.mix.mirror = hw.MirrorCtl
	a.mix.SetTrims(a.st.Snapshot().Sources.Trims())
	a.Listen(func(kind string, _ map[string]any) {
		if kind == "settings" {
			a.mix.SetTrims(a.st.Snapshot().Sources.Trims())
		}
	})
	go a.mix.Run()
}

// startRing startet Visualizer und Szenen, wenn das Gerät einen Leuchtring hat.
func (a *app) startRing() {
	if hw.ring == nil {
		return
	}
	a.viz = newVisualizer(a, hw.ring.writer())
	a.viz.scenes = []ringScene{a.voiceScene, a.sunriseScene, a.timerScene}
	a.led = holdLED{ledAPI: a.led, v: a.viz}
	go a.viz.Run()
}

// startNet startet, was andere Lautsprecher brauchen (Suche, Anmeldung, Gruppe); liefert HTTPS für die Weboberfläche (nil: nur HTTP).
func (a *app) startNet(listen string) *httpsMgr {
	a.peers = newPeerHub(a)
	webPort, _ := strconv.Atoi(strings.TrimPrefix(listen, ":"))
	https, err := newHTTPS(a.cfg, dataDir)
	if err != nil {
		log.Printf("HTTPS: %v - weiter nur mit HTTP", err)
	}
	tlsOn := https != nil
	if tlsOn {
		webPort, _ = strconv.Atoi(a.cfg.Get("WEB_TLS_PORT", "443"))
	}
	a.startPeers(webAddr{port: webPort, tls: tlsOn, fingerprint: https.selfFingerprint()})
	return https
}

// serveWeb startet die Weboberfläche und läuft, solange der Dienst läuft.
func (a *app) serveWeb(listen, sessPath, hash string, https *httpsMgr) {
	w := &webServer{app: a, login: newLoginState(hash), tokens: loadTokens(filepath.Join(dataDir, "tokens.json")), https: https}
	w.login.load(sessPath)
	go w.login.janitor()
	go func() {
		for range time.Tick(10 * time.Minute) {
			w.tokens.flush()
		}
	}()
	w.Run(listen)
}
