package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	_ "time/tzdata" // alle Zeitzonen, die die Oberfläche anbietet, auch ohne /usr/share/zoneinfo
)

var version = "dev"

func main() {
	// Aufruf aus librespot (--onevent) und shairport-sync: Ereignis weitergeben und sofort enden (events.go)
	if len(os.Args) >= 3 && os.Args[1] == "-source-event" {
		sendSourceEvent(os.Args[2], os.Args[3:])
		return
	}
	cfgPath := flag.String("config", filepath.Join(dataDir, "config"), "Shell-Konfiguration")
	dataPath := flag.String("data", filepath.Join(dataDir, "leuchtfeuerd.json"), "Einstellungen von leuchtfeuerd")
	listen := flag.String("listen", ":80", "Adresse der Weboberfläche")
	sessPath := flag.String("sessions", filepath.Join(dataDir, "sessions.json"), "Ablage der Anmelde-Sitzungen")
	setPass := flag.Bool("set-password", false, "Passwort der Weboberfläche aus der ersten Zeile von stdin setzen (gehasht) und beenden")
	wdAlive := flag.String("watchdog", "", "Hardware-Watchdog füttern, solange diese Lebenszeichen-Datei frisch ist (vom Hook)")
	wdDev := flag.String("watchdog-dev", "/dev/watchdog", "Watchdog-Gerät")
	flag.Parse()
	if *wdAlive != "" {
		runWatchdog(*wdAlive, *wdDev)
		return
	}
	if *setPass {
		if err := setPasswordFromStdin(*cfgPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if demoRequested() {
		runDemo(*listen)
		return
	}
	log.SetFlags(log.LstdFlags)

	cfg := &shellConfig{path: *cfgPath}
	selectTarget(envOr("LEUCHTFEUER_TARGET", cfg.Get("TARGET", defaultTarget)))
	if c := cfg.Get("ALSA_CARD", ""); c != "" {
		hw.MixerCard = c
	}
	if w := cfg.Get("WIFI_IFACE", ""); w != "" {
		hw.WifiIface = w
	}
	st := loadStore(*dataPath)
	if st.S.Timezone == "" || st.S.Timezone == "Europe/Berlin" {
		if tz := cfg.Get("TIMEZONE", ""); tz != "" {
			logSave("Zeitzone", st.Update(func(s *Settings) { s.Timezone = tz }))
		}
	}
	a := newApp(cfg, st)

	hash := initPassword(cfg)
	a.startMixer()
	// Treiber des Zielgeräts (Invoke: WAMP-Router, Tasten), lokaler Bus für btagent und castrecv
	if hw.start != nil {
		hw.start(a)
	}
	go a.bus.Serve(busSock)
	go a.sch.Run()
	go a.wifi.Run()
	go a.mq.Run()
	go a.src.Run()
	go a.serveEvents()
	go a.readAirplayMeta()
	go a.watchClock()
	a.eq = newEqWriter(a, eqPath)
	go a.eq.Run()
	a.startRing()
	a.sch.dropExpired() // nach einem Neustart nicht erneut klingeln
	a.logs = newLogHub(a)
	go a.logs.Run()
	a.brief = newBriefing(a)
	go a.brief.Run()
	a.notice = startNotice(a) // Update-Hinweis
	https := a.startNet(*listen)
	a.voice = newVoice(a)
	a.voice.zc = a.peers.AnnounceWyoming
	a.voice.Apply()
	go a.voice.Run()
	a.serveWeb(*listen, *sessPath, hash, https)
}
