package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Ausgabe: wohin die Tonkette am Ende spielt (asound-music.conf: leuchtfeuer_sink).
//
//	default      der Ausgang des Zielgeräts (Invoke: DSP, generic: ALSA_CARD)
//	card:<ID>    eine andere Soundkarte der Hardware (dmix, 48 kHz; soundcard.go)
//	bt:<MAC>     ein Bluetooth-Lautsprecher (bluez-alsa als A2DP-Quelle; btagent koppelt und verbindet)
//
// Die Wahl steht in den Einstellungen (output) und als Definition "pcm.!leuchtfeuer_sink" in $LEUCHTFEUER_DIR/output.conf,
// die asound-music.conf einbindet. ALSA liest sie beim Start eines Programms; nach dem Wechsel startet leuchtfeuerd
// deshalb die Audiodienste neu (der Hook startet sie sofort wieder, SIGUSR1) und hält die eigene Wiedergabe an.

type OutputSettings struct {
	ID   string `json:"id"`   // "" = default
	Name string `json:"name"` // Anzeigename des Lautsprechers (für bt:), falls btagent ihn gerade nicht meldet
}

type outputInfo struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"` // default | card | bluetooth
	Name      string `json:"name"`
	Type      string `json:"type,omitempty"` // Art der Karte (soundcard.go), nur bei Geräten mit Soundkarten-Hilfe
	Available bool   `json:"available"`      // Karte da / Lautsprecher verbunden
	Current   bool   `json:"current"`
}

// btDevice: ein Gerät, das btagent meldet (nur solche mit A2DP-Senke).
type btDevice struct {
	Addr      string `json:"addr"`
	Name      string `json:"name"`
	Paired    bool   `json:"paired"`
	Connected bool   `json:"connected"`
	RSSI      int    `json:"rssi,omitempty"` // nur während der Suche
}

type btReport struct {
	Devices  []btDevice `json:"devices"`
	Scanning bool       `json:"scanning"`
	Busy     string     `json:"busy,omitempty"`  // Adresse, mit der btagent gerade koppelt/verbindet
	Error    string     `json:"error,omitempty"` // letzter Fehler
}

type outputResp struct {
	Current   string       `json:"current"`
	Outputs   []outputInfo `json:"outputs"`
	Bluetooth struct {
		Available bool       `json:"available"` // btagent meldet sich
		Scanning  bool       `json:"scanning"`
		Busy      string     `json:"busy,omitempty"`
		Error     string     `json:"error,omitempty"`
		Devices   []btDevice `json:"devices"`
	} `json:"bluetooth"`
}

type outputMgr struct {
	a      *app
	mu     sync.Mutex
	bt     btReport
	btSeen time.Time
	// für Tests ersetzbar
	procDir  string // /proc/asound
	confFile func() string
	restart  func() // Audiodienste neu starten
	play     func(dev string, env []string, pcm []byte) (string, error)
	testMu   sync.Mutex // ein Testton zur Zeit
}

var macRe = regexp.MustCompile(`^[0-9A-Fa-f]{2}(:[0-9A-Fa-f]{2}){5}$`)

func newOutputMgr(a *app) *outputMgr {
	m := &outputMgr{a: a, procDir: "/proc/asound", play: aplayPCM}
	m.confFile = func() string { return filepath.Join(dataDir, "output.conf") }
	m.restart = m.restartAudio
	return m
}

// cardOutputs: die Soundkarten als wählbare Ausgaben.
func (m *outputMgr) cardOutputs() []outputInfo {
	var out []outputInfo
	for _, c := range m.soundCards() {
		o := outputInfo{ID: "card:" + c.ID, Kind: "card", Name: c.Name, Available: true}
		if hw.soundCards {
			o.Type = cardType(c)
		}
		out = append(out, o)
	}
	return out
}

// Report nimmt den Zustand von btagent entgegen und liefert die gewünschte Verbindung zurück ("" = keine).
func (m *outputMgr) Report(r btReport) (want string) {
	m.mu.Lock()
	changed := fmt.Sprint(m.bt) != fmt.Sprint(r) || time.Since(m.btSeen) > time.Minute
	m.bt, m.btSeen = r, time.Now()
	m.mu.Unlock()
	if changed {
		m.a.emit("output", nil)
	}
	if addr, ok := strings.CutPrefix(m.a.st.Snapshot().Output.ID, "bt:"); ok {
		return addr
	}
	return ""
}

func (m *outputMgr) btAvailable() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.btSeen.IsZero() && time.Since(m.btSeen) < 15*time.Second
}

// List: alle wählbaren Ausgaben und der Zustand der Bluetooth-Suche.
func (m *outputMgr) List() outputResp {
	cur := m.a.st.Snapshot().Output
	var r outputResp
	r.Current = cur.ID
	if r.Current == "" {
		r.Current = "default"
	}
	r.Outputs = append(r.Outputs, outputInfo{ID: "default", Kind: "default", Name: "Standard", Available: true})
	r.Outputs = append(r.Outputs, m.cardOutputs()...)
	m.mu.Lock()
	bt := m.bt
	m.mu.Unlock()
	r.Bluetooth.Available = m.btAvailable()
	r.Bluetooth.Scanning, r.Bluetooth.Busy, r.Bluetooth.Error = bt.Scanning, bt.Busy, bt.Error
	r.Bluetooth.Devices = bt.Devices
	if r.Bluetooth.Devices == nil {
		r.Bluetooth.Devices = []btDevice{}
	}
	seen := map[string]bool{}
	for _, d := range bt.Devices {
		if !d.Paired && !d.Connected {
			continue // nur gekoppelte sind wählbar; neue erst koppeln
		}
		seen["bt:"+d.Addr] = true
		r.Outputs = append(r.Outputs, outputInfo{ID: "bt:" + d.Addr, Kind: "bluetooth", Name: d.Name, Available: d.Connected})
	}
	if strings.HasPrefix(cur.ID, "bt:") && !seen[cur.ID] { // gewählt, aber btagent meldet es nicht
		r.Outputs = append(r.Outputs, outputInfo{ID: cur.ID, Kind: "bluetooth", Name: cur.Name})
	}
	listed := slices.ContainsFunc(r.Outputs, func(o outputInfo) bool { return o.ID == cur.ID })
	if strings.HasPrefix(cur.ID, "card:") && !listed { // gewählt, aber abgezogen
		r.Outputs = append(r.Outputs, outputInfo{ID: cur.ID, Kind: "card", Name: cur.Name})
	}
	for i := range r.Outputs {
		r.Outputs[i].Current = r.Outputs[i].ID == r.Current
	}
	return r
}

// dmixPCM: Definition eines PCM, das sich über dmix die Karte teilt.
func dmixPCM(name string, ipcKey int, card string, dev int) string {
	return fmt.Sprintf(`pcm.!%s {
    type plug
    slave.pcm {
        type dmix
        ipc_key %d
        ipc_perm 0660
        slave {
            pcm "hw:%s,%d"
            rate 48000
            format S16_LE
            period_size 1024
            buffer_size 8192
        }
    }
}
`, name, ipcKey, card, dev)
}

// confFor: Inhalt von output.conf für eine Ausgabe.
func (m *outputMgr) confFor(id string) string {
	const head = "# von leuchtfeuerd geschrieben (Weboberfläche > Einstellungen > Ausgabe), nicht von Hand ändern\n"
	switch {
	case id == "" || id == "default":
		return head
	case strings.HasPrefix(id, "card:"):
		ref := strings.TrimPrefix(id, "card:")
		if !cardRefRe.MatchString(ref) { // z. B. aus einer fremden Sicherung: nie ungeprüft in die ALSA-Konfiguration
			return head
		}
		c, _ := m.findCard(ref) // abgezogene Karte: Gerät 0
		return head + dmixPCM("leuchtfeuer_sink", 4731, ref, c.Dev)
	case strings.HasPrefix(id, "bt:"):
		addr := strings.TrimPrefix(id, "bt:")
		if !macRe.MatchString(addr) { // wie bei der Karte: die Einstellung kann aus einer fremden Sicherung stammen
			return head
		}
		return head + fmt.Sprintf(`pcm.!leuchtfeuer_sink {
    type plug
    slave.pcm {
        type bluealsa
        device "%s"
        profile "a2dp"
    }
}
`, strings.ToUpper(addr))
	}
	return head
}

// resolve prüft eine Wahl und liefert die ID zum Speichern samt Anzeigename; nur Vorhandenes wird angenommen.
func (m *outputMgr) resolve(id string) (string, string, error) {
	id = strings.TrimSpace(id)
	switch {
	case id == "" || id == "default":
		return "", "", nil
	case strings.HasPrefix(id, "card:"):
		c, ok := m.findCard(strings.TrimPrefix(id, "card:"))
		if !ok {
			return "", "", errText("Soundkarte nicht gefunden", "sound card not found")
		}
		return "card:" + c.ID, c.Name, nil
	case strings.HasPrefix(id, "bt:"):
		return m.resolveBT(strings.ToUpper(strings.TrimPrefix(id, "bt:")))
	}
	return "", "", errText("unbekannte Ausgabe", "unknown output")
}

func (m *outputMgr) resolveBT(addr string) (string, string, error) {
	if !macRe.MatchString(addr) {
		return "", "", errText("ungültige Bluetooth-Adresse", "invalid Bluetooth address")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.bt.Devices {
		if strings.EqualFold(d.Addr, addr) && (d.Paired || d.Connected) {
			return "bt:" + addr, d.Name, nil
		}
	}
	return "", "", errText("Lautsprecher nicht gekoppelt (erst suchen und koppeln)", "speaker not paired (search and pair first)")
}

// Set wählt die Ausgabe: schreibt output.conf, merkt sie, startet Audiodienste neu.
func (m *outputMgr) Set(id string) error {
	id, name, err := m.resolve(id)
	if err != nil {
		return err
	}
	cur := m.a.st.Snapshot().Output
	if cur.ID == id {
		return nil
	}
	if err := writeFileAtomic(m.confFile(), []byte(m.confFor(id)+m.groupPart())); err != nil {
		return err
	}
	if err := m.a.st.Update(func(s *Settings) { s.Output = OutputSettings{ID: id, Name: name} }); err != nil {
		return err
	}
	if addr, ok := strings.CutPrefix(id, "bt:"); ok {
		m.a.bus.Publish("bt-sink", map[string]string{"action": "connect", "addr": addr})
	}
	kind, ringing, _, _ := m.a.pl.Info()
	m.a.pl.Stop()        // laufende Wiedergabe von leuchtfeuerd selbst (Radio, Wecker) spielt sonst auf der alten Ausgabe zu Ende
	if kind == "timer" { // ein klingelnder Wecker beginnt von selbst neu (sched.go, checkAlarmTone)
		m.a.pl.PlayTone("timer", ringing, toneTimer, true)
	}
	go m.restart()
	m.a.emit("output", nil)
	return nil
}

// Bluetooth: Befehle der Weboberfläche an btagent (scan | stop | connect | disconnect | forget).
func (m *outputMgr) Bluetooth(action, addr string) error {
	switch action {
	case "scan", "stop":
	case "connect", "disconnect", "forget":
		if !macRe.MatchString(addr) {
			return errText("ungültige Bluetooth-Adresse", "invalid Bluetooth address")
		}
	default:
		return errText("unbekannte Aktion", "unknown action")
	}
	if !m.btAvailable() {
		return errText("Bluetooth ist nicht verfügbar (Dienst Bluetooth-Agent aus oder nicht installiert)", "Bluetooth is not available (Bluetooth agent service off or not installed)")
	}
	if action == "forget" && strings.EqualFold(m.a.st.Snapshot().Output.ID, "bt:"+addr) {
		m.Set("default")
	}
	m.a.bus.Publish("bt-sink", map[string]string{"action": action, "addr": strings.ToUpper(addr)})
	return nil
}

// Dienste, die ALSA nicht selbst benutzen, bleiben stehen.
var keepRunning = map[string]bool{"leuchtfeuerd": true, "bluetoothd": true, "btagent": true, "bluealsa": true, "dbus-daemon": true, "avahi-daemon": true}

// restartAudio beendet die laufenden Audiodienste; der Hook startet sie sofort neu (SIGUSR1) und zählt das nicht als Ausfall.
func (m *outputMgr) restartAudio() {
	n := 0
	for _, d := range serviceDefs() {
		if keepRunning[d.Process] || d.Group == "core" || !pidAlive(readPid(d.Name)) {
			continue
		}
		if restartService(d.Name) == nil {
			n++
		}
	}
	if b, err := os.ReadFile(filepath.Join(runDir, "leuchtfeuer-hook.pid")); err == nil {
		var pid int
		fmt.Sscan(string(b), &pid)
		if pid > 0 {
			syscall.Kill(pid, syscall.SIGUSR1)
		}
	}
	log.Printf("Ausgabe gewechselt: %d Audiodienste neu gestartet", n)
}

// ensureConf legt output.conf an (leer oder passend zur gespeicherten Wahl); asound-music.conf bindet sie ein.
func (m *outputMgr) ensureConf() {
	m.migrateCard()
	id := m.a.st.Snapshot().Output.ID
	b, err := os.ReadFile(m.confFile())
	conf, _, led := strings.Cut(string(b), groupConfMark)
	if led { // leuchtfeuerd endete als Leitung einer Gruppe: Laufende Dienste spielen noch in deren Pipes
		defer func() { go m.restart() }()
	}
	if err == nil && !led && m.keepConf(id, conf) {
		return
	}
	want := m.confFor(id)
	if m.keepConf(id, conf) {
		want = conf
	}
	if err != nil || string(b) != want {
		if err := writeFileAtomic(m.confFile(), []byte(want)); err != nil {
			log.Printf("output.conf: %v", err)
		}
	}
}

// keepConf: Fehlt die gewählte Karte beim Start (USB noch nicht da), ist ihr Wiedergabegerät unbekannt; eine
// vorhandene Definition dieser Karte bleibt dann stehen.
func (m *outputMgr) keepConf(id, conf string) bool {
	ref, ok := strings.CutPrefix(id, "card:")
	if !ok {
		return false
	}
	_, found := m.findCard(ref)
	return !found && strings.Contains(conf, `"hw:`+ref+`,`)
}

// migrateCard: bis 1.0.4 stand die Kartennummer in den Einstellungen; sie wird zur ID, solange die Karte da ist.
func (m *outputMgr) migrateCard() {
	ref, ok := strings.CutPrefix(m.a.st.Snapshot().Output.ID, "card:")
	if _, err := strconv.Atoi(ref); !ok || err != nil {
		return
	}
	c, ok := m.findCard(ref)
	if !ok {
		return
	}
	logSave("Ausgabe", m.a.st.Update(func(s *Settings) { s.Output = OutputSettings{ID: "card:" + c.ID, Name: c.Name} }))
}

// groupPart: Zusatz zu output.conf, solange dieser Lautsprecher eine Gruppe leitet (group.go).
func (m *outputMgr) groupPart() string {
	if !m.a.grp.Leading() {
		return ""
	}
	return groupALSA(runDir)
}

// Reroute lenkt die Quellen in die Gruppe oder zurück auf die Karte; die Wiedergabe endet dabei, ein Wecker nicht.
func (m *outputMgr) Reroute() {
	b, err := os.ReadFile(m.confFile())
	if err != nil {
		b = []byte(m.confFor(m.a.st.Snapshot().Output.ID))
	}
	conf, _, _ := strings.Cut(string(b), groupConfMark)
	if err := writeFileAtomic(m.confFile(), []byte(conf+m.groupPart())); err != nil {
		log.Printf("output.conf: %v", err)
		return
	}
	m.a.RadioStop()
	go m.restart()
}

func writeFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// outputStatus: kurz für /api/status (Übersicht der Weboberfläche).
type outputStatus struct {
	ID   string `json:"id"` // default | card:<ID> | bt:<MAC>
	Name string `json:"name"`
	OK   bool   `json:"ok"` // Karte da / Lautsprecher verbunden
}

func (m *outputMgr) Status() outputStatus {
	for _, o := range m.List().Outputs {
		if o.Current {
			return outputStatus{ID: o.ID, Name: o.Name, OK: o.Available}
		}
	}
	return outputStatus{ID: "default", Name: "Standard", OK: true}
}
