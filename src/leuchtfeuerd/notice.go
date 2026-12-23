package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Update-Hinweis: höchstens einmal am Tag nach der neuesten Version fragen (versions.json der shrippen-Projekte,
// Format: shrippen.github.io/overview/VERSIONS.md) und in der Weboberfläche darauf hinweisen. Lädt und installiert
// nichts (das macht update.go auf Knopfdruck). Die Antwort liegt in einer kleinen Datei im Datenordner; Fehler
// bleiben still.

const (
	versionsURL    = "https://shrippen.github.io/versions.json"
	versionsFormat = 1
	projectID      = "leuchtfeuer"
	noticeFile     = "update-check.json"
	noticeInterval = 24 * time.Hour
	noticeDelay    = 5 * time.Minute // nach dem Start: WLAN und Uhr stehen noch nicht sofort
	noticeMaxBytes = 1 << 20
)

// noticeCache: Stand der letzten Abfrage.
type noticeCache struct {
	Checked   time.Time `json:"checked"` // letzter Versuch, auch ein gescheiterter
	Version   string    `json:"version"`
	URL       string    `json:"url"`
	Dismissed string    `json:"dismissed"` // ausgeblendete Version
}

type updateNotice struct {
	mu      sync.Mutex
	path    string // Cache-Datei
	source  string // Adresse von versions.json
	current string // eigene Version
	client  *http.Client
	clock   func() time.Time
	off     func() bool // abgeschaltet: nicht abrufen, nichts zeigen
}

func (n *updateNotice) load() noticeCache {
	var c noticeCache
	if b, err := os.ReadFile(n.path); err == nil {
		json.Unmarshal(b, &c)
	}
	return c
}

// change ändert die Cache-Datei unter Sperre und speichert atomar.
func (n *updateNotice) change(f func(*noticeCache)) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := n.load()
	f(&c)
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.WriteFile(n.path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(n.path+".new", n.path)
}

// Run fragt im Hintergrund; check entscheidet, ob ein Abruf fällig ist.
func (n *updateNotice) Run() {
	time.Sleep(noticeDelay)
	for {
		n.check()
		time.Sleep(time.Hour)
	}
}

// check ruft versions.json ab, wenn der letzte Versuch mehr als einen Tag her ist. Der Zeitpunkt wird vorher
// gespeichert, damit auch Fehler und Neustarts nicht öfter fragen. (Abs: ohne Echtzeituhr kann die Zeit springen.)
func (n *updateNotice) check() {
	now := n.clock()
	if n.off() || now.Sub(n.load().Checked).Abs() < noticeInterval {
		return
	}
	if err := n.change(func(c *noticeCache) { c.Checked = now }); err != nil {
		return // ohne Merkzettel nicht abrufen: sonst jede Stunde
	}
	version, url, err := n.fetch()
	if err != nil {
		return
	}
	logSave("Update-Hinweis", n.change(func(c *noticeCache) { c.Version, c.URL = version, url }))
}

// fetch liest Version und Release-Seite aus versions.json (nur Format 1 und https-Links).
func (n *updateNotice) fetch() (version, url string, err error) {
	res, err := n.client.Get(n.source)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("%s: %s", n.source, res.Status)
	}
	var v struct {
		Format   int `json:"format"`
		Projects map[string]struct {
			Version string `json:"version"`
			URL     string `json:"url"`
		} `json:"projects"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, noticeMaxBytes)).Decode(&v); err != nil {
		return "", "", err
	}
	p := v.Projects[projectID]
	if v.Format != versionsFormat || !strings.HasPrefix(p.URL, "https://") {
		return "", "", fmt.Errorf("versions.json: unbekanntes Format oder Link ohne https")
	}
	return p.Version, p.URL, nil
}

// Hint liefert die neuere Version und ihre Release-Seite; leer = nichts zu zeigen.
func (n *updateNotice) Hint() (version, url string) {
	if n == nil || n.off() {
		return "", ""
	}
	c := n.load()
	if c.Version == c.Dismissed || !newerVersion(c.Version, n.current) {
		return "", ""
	}
	return c.Version, c.URL
}

// Dismiss blendet den Hinweis aus, bis eine andere Version erscheint.
func (n *updateNotice) Dismiss() error {
	if n == nil {
		return errText("Update-Hinweis nicht verfügbar", "update hint not available")
	}
	return n.change(func(c *noticeCache) { c.Dismissed = c.Version })
}

// versionParts zerlegt "1.0.10" oder "v1.0.10" in Zahlen.
func versionParts(v string) ([]int, bool) {
	var out []int
	for _, p := range strings.Split(strings.TrimPrefix(v, "v"), ".") {
		i, err := strconv.Atoi(p)
		if err != nil || i < 0 {
			return nil, false
		}
		out = append(out, i)
	}
	return out, true
}

// newerVersion vergleicht numerisch (fehlende Teile = 0). Beim Release zählt nur der Teil vor "-" oder "+"; die
// eigene Version muss ein Release sein: Entwicklungsstände ("v1.0.4-3-gabc", "dev") bekommen keinen Hinweis.
func newerVersion(latest, current string) bool {
	if i := strings.IndexAny(latest, "-+"); i >= 0 {
		latest = latest[:i]
	}
	l, lok := versionParts(latest)
	c, cok := versionParts(current)
	if !lok || !cok {
		return false
	}
	for len(l) < len(c) {
		l = append(l, 0)
	}
	for len(c) < len(l) {
		c = append(c, 0)
	}
	return slices.Compare(l, c) > 0
}

// startNotice startet die Abfrage im Hintergrund.
func startNotice(a *app) *updateNotice {
	n := newAppNotice(a)
	go n.Run()
	return n
}

// noticeLocked: außerhalb der Weboberfläche abgeschaltet; der Schalter dort hätte dann keine Wirkung.
func noticeLocked(cfg *shellConfig) bool {
	return envOr("LEUCHTFEUER_UPDATE_CHECK", cfg.Get("LEUCHTFEUER_UPDATE_CHECK", "")) == "0"
}

// newAppNotice: abgeschaltet im Demo-Modus, in den Einstellungen oder mit LEUCHTFEUER_UPDATE_CHECK=0 (Umgebung des
// Dienstes oder Datei config).
func newAppNotice(a *app) *updateNotice {
	return &updateNotice{
		path: dataDir + "/" + noticeFile, source: versionsURL, current: a.version,
		client: &http.Client{Timeout: 20 * time.Second}, clock: time.Now,
		off: func() bool {
			return demoMode || noticeLocked(a.cfg) || a.st.Snapshot().Update.NoCheck
		},
	}
}
