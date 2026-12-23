package main

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Gruppen: mehrere Lautsprecher spielen gleichzeitig dasselbe. Einer leitet und verteilt seine Musik über Snapcast.
//
//	Handy ──► Quelle ──► Pipe je Quelle ──► snapserver ──► snapclient auf jedem Lautsprecher, auch der Leitung
//	          (Leitung)  (leuchtfeuer-pipe.c)              └► Quelle "group" ──► Klang, Lautstärke des Raums
//
// Wecker, Durchsagen, Briefing und Lautstärke bleiben je Raum: Sie laufen an den Pipes vorbei. Ein Mitglied darf selbst
// etwas spielen; danach gilt wieder die Gruppe (Quellen-Regel, sources.go).
//
// Wer die Gruppe anlegt, sagt der Leitung "lead" und den anderen "join" (über deren API-Schlüssel). Die Leitung kennt
// keine Schlüssel der Mitglieder; diese fragen sie alle 2 s mit dem Schlüssel der Gruppe nach dem Stand. Antwortet sie
// eine Minute nicht oder ist die Gruppe weg, spielt jeder wieder für sich.
//
// Der Stand (samt Schlüssel) steht nur im Speicher: Startet leuchtfeuerd auf der Leitung neu, ist die Gruppe aufgelöst.

const (
	roleLead   = "lead"
	roleMember = "member"

	groupSource  = "group"
	groupHeader  = "X-Leuchtfeuer-Group"
	groupState   = "/api/group/state" // ohne Anmeldung, nur mit dem Schlüssel der Gruppe
	groupPoll    = 2 * time.Second
	groupTimeout = time.Minute // so lange darf die Leitung schweigen oder ohne Mitglied sein
	maxGroup     = 16          // Lautsprecher je Gruppe
)

// localSources spielen nur in ihrem Raum und unterbrechen die Gruppe nicht für die anderen.
var localSources = map[string]bool{"alarm": true, "announce": true, "briefing": true, "measure": true}

type groupMember struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// groupLink: was ein Mitglied über die Leitung wissen muss.
type groupLink struct {
	Name        string `json:"name"`
	Host        string `json:"host"` // Adresse für den Ton
	Port        int    `json:"port"`
	URL         string `json:"url"` // Adresse für den Stand
	Fingerprint string `json:"fingerprint,omitempty"`
	Key         string `json:"key"`
}

type groupSettings struct {
	Role    string        `json:"role"`
	Link    groupLink     `json:"link"`
	Members []groupMember `json:"members,omitempty"` // nur bei der Leitung, ohne sie selbst
}

// groupPlaying: Antwort der Leitung an ihre Mitglieder.
type groupPlaying struct {
	State  string `json:"state"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
}

type groupMemberInfo struct {
	groupMember
	Self   bool `json:"self"`
	Online bool `json:"online"`
}

// groupInfo: Stand für Oberfläche, Home Assistant und den, der eine Gruppe anlegt.
type groupInfo struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Role    string            `json:"role"` // "" = spielt für sich
	Leader  string            `json:"leader,omitempty"`
	Members []groupMemberInfo `json:"members,omitempty"` // alle, auch die Leitung; nur dort bekannt
	CanLead bool              `json:"canLead"`
	CanJoin bool              `json:"canJoin"`
	Rank    int               `json:"rank"` // höher = leitet lieber
	Missing []string          `json:"missing,omitempty"`
}

type groupHub struct {
	a    *app
	id   string     // Kennung in Gruppen, je Start neu (die der Geräte ist ohne WLAN nicht eindeutig)
	op   sync.Mutex // ein Wechsel der Rolle zur Zeit
	mu   sync.Mutex
	set  groupSettings
	seen time.Time // zuletzt von der Leitung bzw. einem Mitglied gehört
	snap *snapServer
	stop context.CancelFunc // hält die Programme der Gruppe an
	web  webAddr

	// für Tests und Demo ersetzbar
	have   func(program string) bool
	start  func(ctx context.Context, name string, args ...string)
	infoFn func() groupInfo
}

// webAddr: unter welchem Port und mit welchem Zertifikat die eigene Oberfläche antwortet.
type webAddr struct {
	port        int
	tls         bool
	fingerprint string
}

func newGroupHub(a *app) *groupHub {
	return &groupHub{a: a, id: randomKey()[:16], snap: newSnapServer(runDir), have: haveProgram, start: superviseProgram}
}

// startPeers sucht andere Lautsprecher, meldet diesen bei ihnen an und hält eine Gruppe zusammen.
func (a *app) startPeers(web webAddr) {
	if web.port > 0 {
		go a.peers.Announce(web.port, web.tls)
	}
	go a.peers.mdns.Run()
	go a.peers.Browse()
	go a.spin.Run(a.peers)
	a.grp.web = web
	go a.grp.Run()
}

func (g *groupHub) settings() groupSettings {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.set
}

func (g *groupHub) Leading() bool { return g.settings().Role == roleLead }

func (g *groupHub) name() string { return g.a.cfg.Get("DEVICE_NAME", hw.DefaultName) }

// Info liefert den Stand dieses Lautsprechers.
func (g *groupHub) Info() groupInfo {
	if g.infoFn != nil {
		return g.infoFn()
	}
	set := g.settings()
	i := groupInfo{ID: g.id, Name: g.name(), Role: set.Role, Rank: hw.GroupRank, CanJoin: g.have(snapclientBin)}
	i.CanLead = i.CanJoin && g.have(snapserverBin)
	for _, p := range []string{snapclientBin, snapserverBin} {
		if !g.have(p) {
			i.Missing = append(i.Missing, p)
		}
	}
	if set.Role != "" {
		i.Leader = set.Link.Name
	}
	if set.Role == roleLead {
		on := g.snap.Clients()
		i.Members = []groupMemberInfo{{groupMember{i.ID, i.Name}, true, on[i.ID]}}
		for _, m := range set.Members {
			i.Members = append(i.Members, groupMemberInfo{m, false, on[m.ID]})
		}
	}
	return i
}

// groupBrief: die Gruppe im Status, ohne die anderen Lautsprecher zu fragen.
type groupBrief struct {
	Role    string   `json:"role"`              // "" = spielt für sich
	Leader  string   `json:"leader,omitempty"`  // Name des leitenden Lautsprechers
	Members []string `json:"members,omitempty"` // Namen aller, nur auf dem leitenden bekannt
}

func (g *groupHub) Brief() groupBrief {
	set := g.settings()
	if set.Role == "" {
		return groupBrief{}
	}
	b := groupBrief{Role: set.Role, Leader: set.Link.Name}
	if set.Role == roleLead {
		b.Members = append(b.Members, g.name())
		for _, m := range set.Members {
			b.Members = append(b.Members, m.Name)
		}
	}
	return b
}

// ---- Rolle dieses Lautsprechers ----

// Lead übernimmt die Leitung. host ist die eigene Adresse, wie die anderen sie erreichen.
func (g *groupHub) Lead(host string, members []groupMember) (groupLink, error) {
	if err := checkMembers(members); err != nil {
		return groupLink{}, err
	}
	if i := g.Info(); !i.CanLead {
		return groupLink{}, missingError(i)
	}
	link := groupLink{Name: g.name(), Host: host, Port: snapPort, URL: g.web.url(host), Fingerprint: g.web.fingerprint, Key: randomKey()}
	set := groupSettings{Role: roleLead, Link: link, Members: members}
	g.op.Lock()
	defer g.op.Unlock()
	if g.Leading() { // läuft schon: nur Mitglieder und Schlüssel ändern sich
		g.remember(set)
		return link, nil
	}
	return link, g.enter(set)
}

// Join tritt einer Gruppe bei.
func (g *groupHub) Join(link groupLink) error {
	if err := link.check(); err != nil {
		return err
	}
	if i := g.Info(); !i.CanJoin {
		return missingError(i)
	}
	g.op.Lock()
	defer g.op.Unlock()
	return g.enter(groupSettings{Role: roleMember, Link: link})
}

// remember setzt den Stand und meldet ihn.
func (g *groupHub) remember(set groupSettings) {
	g.mu.Lock()
	g.set, g.seen = set, g.a.clock()
	g.mu.Unlock()
	log.Printf("Gruppe: %s, Leitung %s", set.Role, set.Link.Name)
	g.a.emit("group", nil)
}

// enter verlässt die alte Gruppe und startet die Programme der neuen (op ist gesperrt).
func (g *groupHub) enter(set groupSettings) error {
	g.leave()
	if err := g.launch(set); err != nil {
		return err
	}
	g.remember(set)
	if set.Role == roleLead {
		g.a.writePorts()
		g.a.out.Reroute()
	}
	return nil
}

// launch startet snapserver (nur Leitung) und snapclient (alle).
func (g *groupHub) launch(set groupSettings) error {
	ctx, cancel := context.WithCancel(context.Background())
	host := set.Link.Host
	if set.Role == roleLead {
		host = "127.0.0.1"
		conf, err := g.snap.Prepare()
		if err != nil {
			cancel()
			return err
		}
		g.a.mix.DuckOnly(groupSource)
		g.start(ctx, snapserverBin, "-c", conf, "--logging.sink=stderr")
	}
	g.start(ctx, snapclientBin, "--host", host, "--port", fmt.Sprint(set.Link.Port), "--hostID", g.id,
		"--player", "alsa", "--soundcard", "leuchtfeuer_"+groupSource, "--mixer", "none", "--logsink", "stderr")
	g.mu.Lock()
	g.stop = cancel
	g.mu.Unlock()
	return nil
}

// Leave verlässt die Gruppe; bei der Leitung löst es sie auf (die Mitglieder merken es beim nächsten Nachfragen).
func (g *groupHub) Leave() {
	g.op.Lock()
	defer g.op.Unlock()
	g.leave()
}

// leaveIf verlässt die Gruppe nur, wenn es noch die mit diesem Schlüssel ist.
func (g *groupHub) leaveIf(key string) {
	g.op.Lock()
	defer g.op.Unlock()
	if g.settings().Link.Key == key {
		g.leave()
	}
}

func (g *groupHub) leave() {
	g.mu.Lock()
	role, stop := g.set.Role, g.stop
	g.set, g.stop = groupSettings{}, nil
	g.mu.Unlock()
	if role == "" {
		return
	}
	if stop != nil {
		stop()
	}
	log.Printf("Gruppe verlassen (%s)", role)
	g.a.mix.SetMuted(groupSource, false)
	if role == roleLead {
		g.snap.Close()
		g.a.mix.DuckOnly("")
		g.a.writePorts()
		g.a.out.Reroute()
	} else {
		g.a.src.Update(groupSource, "idle", nil)
	}
	g.a.emit("group", nil)
}

// Run hält die Gruppe zusammen und löst sie auf, wenn die Gegenseite fehlt.
func (g *groupHub) Run() {
	g.a.Listen(func(kind string, _ map[string]any) {
		if kind == "source" && g.Leading() {
			go g.snap.Select(g.a.src.Shared().Name)
		}
	})
	for range time.Tick(groupPoll) {
		g.tick()
	}
}

func (g *groupHub) tick() {
	set := g.settings()
	switch set.Role {
	case roleLead:
		g.watchMembers(set.Link.Key)
	case roleMember:
		g.askLeader(set.Link)
	}
}

func (g *groupHub) watchMembers(key string) {
	g.snap.Refresh()
	g.snap.Select(g.a.src.Shared().Name)
	for id, on := range g.snap.Clients() {
		if on && id != g.id {
			g.heard()
			return
		}
	}
	g.expire(key, "kein Mitglied da")
}

func (g *groupHub) askLeader(link groupLink) {
	now, code, err := fetchPlaying(link)
	if g.settings().Link.Key != link.Key {
		return // inzwischen eine andere Gruppe
	}
	if err == nil {
		g.heard()
		title := now.Title
		if title == "" {
			title = link.Name
		}
		g.a.src.Update(groupSource, now.State, map[string]string{"title": title, "artist": now.Artist, "album": now.Album})
		return
	}
	if code == http.StatusForbidden || code == http.StatusNotFound {
		log.Printf("Gruppe: %s hat sie aufgelöst", link.Name)
		g.leaveIf(link.Key)
		return
	}
	g.expire(link.Key, "Leitung antwortet nicht")
}

func (g *groupHub) heard() { g.mu.Lock(); g.seen = g.a.clock(); g.mu.Unlock() }

func (g *groupHub) expire(key, why string) {
	g.mu.Lock()
	over := g.a.clock().Sub(g.seen) > groupTimeout
	g.mu.Unlock()
	if over {
		log.Printf("Gruppe: %s", why)
		g.leaveIf(key)
	}
}

// Playing: Stand für ein Mitglied; ok nur mit dem Schlüssel der Gruppe.
func (g *groupHub) Playing(key string) (groupPlaying, bool) {
	set := g.settings()
	if set.Role != roleLead || subtle.ConstantTimeCompare([]byte(key), []byte(set.Link.Key)) != 1 {
		return groupPlaying{}, false
	}
	s := g.a.src.Shared()
	return groupPlaying{State: s.State, Title: s.Title, Artist: s.Artist, Album: s.Album}, true
}

// ---- Prüfen ----

func checkMembers(ms []groupMember) error {
	if len(ms) == 0 || len(ms) >= maxGroup {
		return errText("Eine Gruppe hat 2 bis %d Lautsprecher", "A group has 2 to %d speakers", maxGroup)
	}
	for _, m := range ms {
		if m.ID == "" {
			return errText("Lautsprecher ohne Kennung", "Speaker without an id")
		}
	}
	return nil
}

func (l groupLink) check() error {
	if l.Host == "" || strings.HasPrefix(l.Host, "-") || strings.ContainsAny(l.Host, " \t\n/") || l.Port < 1 || l.Port > 65535 || l.Key == "" {
		return errText("Angaben zur Leitung unvollständig", "Details of the leading speaker are incomplete")
	}
	if u, err := normPeerURL(l.URL); err != nil || u != l.URL {
		return errText("Adresse der Leitung ungültig", "Address of the leading speaker is invalid")
	}
	return nil
}

func missingError(i groupInfo) error {
	return errText("%s: es fehlt %s", "%s: %s is missing", i.Name, strings.Join(i.Missing, ", "))
}

// pickLeader wählt die Leitung: die gewünschte, sonst die mit dem höchsten Rang (Raspberry Pi vor Invoke), bei Gleichstand
// die erste.
func pickLeader(ps []groupPart, want string) (int, error) {
	if want != "" {
		i := slices.IndexFunc(ps, func(p groupPart) bool { return p.info.ID == want })
		if i < 0 {
			return 0, errText("Die Leitung gehört nicht zur Gruppe", "The leading speaker is not part of the group")
		}
		if !ps[i].info.CanLead {
			return 0, missingError(ps[i].info)
		}
		return i, nil
	}
	best := -1
	for i, p := range ps {
		if p.info.CanLead && (best < 0 || p.info.Rank > ps[best].info.Rank) {
			best = i
		}
	}
	if best < 0 {
		return 0, errText("Keiner der Lautsprecher kann die Gruppe leiten: Es fehlt %s", "None of the speakers can lead the group: %s is missing", snapserverBin)
	}
	return best, nil
}
