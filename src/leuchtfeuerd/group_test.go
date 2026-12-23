package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// started: Programme, die eine Gruppe gestartet hat, statt sie zu starten.
type started struct {
	mu   sync.Mutex
	runs []string
	live int
}

func (s *started) run(ctx context.Context, name string, args ...string) {
	s.mu.Lock()
	s.runs = append(s.runs, name+" "+strings.Join(args, " "))
	s.live++
	s.mu.Unlock()
	context.AfterFunc(ctx, func() { s.mu.Lock(); s.live--; s.mu.Unlock() })
}

func (s *started) state() (string, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.runs, "\n"), s.live
}

type groupApp struct {
	*testApp
	web   *webServer
	url   string
	progs *started
	conf  string
}

// newGroupApp: ein Lautsprecher mit Weboberfläche, ohne echtes Snapcast. Der Server hört auf der Adresse dieses Rechners im
// Netz: Über 127.0.0.1 gibt es keine Gruppe.
func newGroupApp(t *testing.T, name string) *groupApp {
	t.Helper()
	ta := fullTestApp(t)
	ta.cfg.Set(map[string]string{"DEVICE_NAME": name})
	g := &groupApp{testApp: ta, progs: &started{}, conf: filepath.Join(t.TempDir(), "output.conf")}
	ta.out.confFile = func() string { return g.conf }
	ta.grp.snap = newSnapServer(t.TempDir())
	ta.grp.have = func(string) bool { return true }
	ta.grp.start = g.progs.run
	g.web = &webServer{app: ta.app, login: newLoginState(hashPassword("geheim1")), tokens: loadTokens(t.TempDir() + "/t.json")}

	host, err := ownAddress("http://192.0.2.1")
	if err != nil {
		t.Skipf("kein Netz: %v", err)
	}
	l, err := net.Listen("tcp4", host+":0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &httptest.Server{Listener: l, Config: &http.Server{Handler: g.web.routes()}}
	srv.Start()
	t.Cleanup(srv.Close)
	t.Cleanup(ta.grp.Leave)
	g.url = srv.URL
	ta.grp.web = webAddr{port: l.Addr().(*net.TCPAddr).Port}
	return g
}

func (g *groupApp) knows(t *testing.T, o *groupApp) {
	t.Helper()
	tok, _, _ := o.web.tokens.Create("Gruppe", "full")
	if _, err := g.peers.Add("", o.url, tok); err != nil {
		t.Fatal(err)
	}
}

func usePortsFile(t *testing.T) string {
	t.Helper()
	old := portsFile
	portsFile = filepath.Join(t.TempDir(), "ports")
	t.Cleanup(func() { portsFile = old })
	return portsFile
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ledByPeer: Die Küche (Invoke, kann nicht leiten) legt eine Gruppe an, das Wohnzimmer (Raspberry Pi) leitet.
func ledByPeer(t *testing.T) (invoke, pi *groupApp) {
	t.Helper()
	invoke, pi = newGroupApp(t, "Küche"), newGroupApp(t, "Wohnzimmer")
	invoke.knows(t, pi)
	invoke.grp.have = func(p string) bool { return p != snapserverBin }
	if err := invoke.grp.Create([]string{pi.url}, ""); err != nil {
		t.Fatal(err)
	}
	if a, b := invoke.grp.Info(), pi.grp.Info(); a.Role != roleMember || b.Role != roleLead || a.Leader != "Wohnzimmer" || len(b.Members) != 2 {
		t.Fatalf("Rollen: %+v / %+v", a, b)
	}
	return invoke, pi
}

func TestGroupPrograms(t *testing.T) {
	usePortsFile(t)
	invoke, pi := ledByPeer(t)
	runs, _ := pi.progs.state()
	if !strings.Contains(runs, "snapserver -c ") || !strings.Contains(runs, "snapclient --host 127.0.0.1") {
		t.Fatalf("Leitung startet: %s", runs)
	}
	host := strings.Split(strings.TrimPrefix(pi.url, "http://"), ":")[0]
	if runs, _ := invoke.progs.state(); !strings.Contains(runs, "snapclient --host "+host+" --port 1714") || strings.Contains(runs, "snapserver") {
		t.Fatalf("Mitglied startet: %s", runs)
	}
	pi.grp.Leave()
	invoke.grp.tick()
	for _, g := range []*groupApp{pi, invoke} {
		waitFor(t, "Programme beendet", func() bool { _, n := g.progs.state(); return n == 0 })
	}
}

// Nur auf der Leitung laufen die Quellen in Pipes, nach dem Auflösen wieder auf die Karte.
func TestGroupOutput(t *testing.T) {
	ports := usePortsFile(t)
	invoke, pi := ledByPeer(t)
	conf := read(t, pi.conf)
	if !strings.Contains(conf, "pcm.!leuchtfeuer_spotify_vol") || strings.Contains(conf, "pcm.!leuchtfeuer_group") {
		t.Fatalf("Tonkette der Leitung: %s", conf)
	}
	if _, err := os.Stat(invoke.conf); err == nil && strings.Contains(read(t, invoke.conf), "leuchtfeuer_pipe") {
		t.Fatal("Mitglied spielt in Pipes")
	}
	if !strings.Contains(read(t, ports), "tcp 1714 ") {
		t.Fatal("Firewall: Port der Gruppe zu")
	}

	pi.grp.Leave()
	if c := read(t, pi.conf); strings.Contains(c, "leuchtfeuer_pipe") {
		t.Fatalf("Tonkette nach dem Auflösen: %s", c)
	}
	if strings.Contains(read(t, ports), "1714") {
		t.Fatal("Port der Gruppe noch offen")
	}
}

// Das Mitglied zeigt, was die Leitung spielt, und merkt, wenn sie die Gruppe auflöst.
func TestGroupMemberFollows(t *testing.T) {
	usePortsFile(t)
	invoke, pi := ledByPeer(t)
	pi.src.Update("spotify", "playing", map[string]string{"title": "Lied", "artist": "Band"})
	invoke.grp.tick()
	if s := invoke.src.List(); len(s) != 1 || s[0].Name != groupSource || s[0].Title != "Lied" || s[0].Artist != "Band" {
		t.Fatalf("Mitglied zeigt: %+v", s)
	}

	pi.grp.Leave()
	invoke.grp.tick()
	if i := invoke.grp.Info(); i.Role != "" || len(invoke.src.List()) != 0 {
		t.Fatalf("Mitglied nach dem Auflösen: %+v %+v", i, invoke.src.List())
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

// Eine zweite Gruppe mit weniger Lautsprechern löst die erste ab, ohne die Wiedergabe der Leitung neu zu starten.
func TestGroupShrink(t *testing.T) {
	usePortsFile(t)
	a, b, c := newGroupApp(t, "A"), newGroupApp(t, "B"), newGroupApp(t, "C")
	a.knows(t, b)
	a.knows(t, c)
	if err := a.grp.Create([]string{b.url, c.url}, ""); err != nil {
		t.Fatal(err)
	}
	before, _ := a.progs.state()
	if err := a.grp.Create([]string{b.url}, ""); err != nil {
		t.Fatal(err)
	}
	if after, _ := a.progs.state(); after != before {
		t.Fatalf("Leitung hat neu gestartet: %s", after)
	}
	b.grp.tick()
	c.grp.tick()
	if b.grp.Info().Role != roleMember || c.grp.Info().Role != "" {
		t.Fatalf("B %q, C %q", b.grp.Info().Role, c.grp.Info().Role)
	}
}

func TestGroupRefused(t *testing.T) {
	usePortsFile(t)
	a, b := newGroupApp(t, "A"), newGroupApp(t, "B")
	a.knows(t, b)
	if a.grp.Create(nil, "") == nil || a.grp.Create([]string{"http://fremd"}, "") == nil || a.grp.Create([]string{b.url}, "wer") == nil {
		t.Fatal("unmögliche Gruppe angelegt")
	}
	b.grp.have = func(string) bool { return false }
	if err := a.grp.Create([]string{b.url}, ""); err == nil || !strings.Contains(err.Error(), "B: es fehlt snapclient") {
		t.Fatalf("ohne snapclient: %v", err)
	}
	b.grp.have = func(string) bool { return true }

	// alle Einladungen scheitern: Die Leitung bleibt nicht allein zurück
	b.grp.start = func(context.Context, string, ...string) {}
	b.web.tokens = loadTokens(t.TempDir() + "/leer.json")
	if err := a.grp.Create([]string{b.url}, ""); err == nil || a.grp.Info().Role != "" {
		t.Fatalf("Leitung ohne Mitglied: %v %+v", err, a.grp.Info())
	}

	for _, l := range []groupLink{
		{},
		{Host: "-c/etc/passwd", Port: 1, URL: "http://a", Key: "k"},
		{Host: "a", Port: 1, URL: "http://a/pfad", Key: "k"},
		{Host: "a", Port: 0, URL: "http://a", Key: "k"},
		{Host: "a", Port: 1, URL: "http://a"},
	} {
		if a.grp.Join(l) == nil {
			t.Errorf("angenommen: %+v", l)
		}
	}
}

// Den Stand der Gruppe gibt es ohne Anmeldung nur mit ihrem Schlüssel.
func TestGroupStateNeedsKey(t *testing.T) {
	usePortsFile(t)
	a := newGroupApp(t, "A")
	ask := func(key string) int {
		_, code, _ := fetchPlaying(groupLink{URL: a.url, Key: key})
		return code
	}
	if ask("") != http.StatusForbidden {
		t.Fatal("ohne Gruppe beantwortet")
	}
	link, err := a.grp.Lead("192.0.2.1", []groupMember{{"b", "B"}})
	if err != nil {
		t.Fatal(err)
	}
	if ask("") != http.StatusForbidden || ask("falsch") != http.StatusForbidden || ask(link.Key) != http.StatusOK {
		t.Fatal("Schlüssel der Gruppe nicht geprüft")
	}
	b, _ := json.Marshal(a.grp.Info())
	if strings.Contains(string(b), link.Key) {
		t.Fatal("Schlüssel in der Anzeige")
	}
}

// Schweigt die Leitung oder fehlen alle Mitglieder, endet die Gruppe nach einer Minute von selbst.
func TestGroupTimeout(t *testing.T) {
	usePortsFile(t)
	m, l := newGroupApp(t, "Mitglied"), newGroupApp(t, "Leitung")
	if err := m.grp.Join(groupLink{Name: "weg", Host: "127.0.0.1", Port: 1714, URL: "http://127.0.0.1:1", Key: "k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.grp.Lead("192.0.2.1", []groupMember{{"b", "B"}}); err != nil {
		t.Fatal(err)
	}
	l.grp.snap.addr = "127.0.0.1:1"
	for _, g := range []*groupApp{m, l} {
		g.grp.tick()
		g.now = g.now.Add(50 * time.Second)
		g.grp.tick()
		if g.grp.Info().Role == "" {
			t.Fatalf("%s: zu früh aufgelöst", g.grp.name())
		}
		g.now = g.now.Add(11 * time.Second)
		g.grp.tick()
		if g.grp.Info().Role != "" {
			t.Fatalf("%s: nicht aufgelöst", g.grp.name())
		}
	}
}

// Auf der Leitung unterbricht ein Wecker nur den eigenen Raum; die Quellen spielen für die anderen weiter.
func TestLeaderAlarmKeepsGroup(t *testing.T) {
	usePortsFile(t)
	a := newGroupApp(t, "A")
	if _, err := a.grp.Lead("192.0.2.1", []groupMember{{"b", "B"}}); err != nil {
		t.Fatal(err)
	}
	a.src.Update("upnp", "playing", nil)
	a.src.Update("alarm", "playing", nil)
	if !a.mix.Muted(groupSource) || a.mix.Muted("upnp") || a.src.Shared().Name != "upnp" {
		t.Fatalf("Wecker: stumm %v, verteilt %q", a.mix.MutedList(), a.src.Shared().Name)
	}
	a.src.Update("alarm", "idle", nil)
	if a.mix.Muted(groupSource) {
		t.Fatal("Raum bleibt nach dem Wecker stumm")
	}
	// Durchsage: nur der eigene Raum wird leiser
	a.mix.Duck(duckAnnounce, 20)
	if a.mix.target("upnp") != softvolMax || a.mix.target(groupSource) != softvolForDB(20) {
		t.Fatal("Durchsage senkt die Gruppe ab")
	}
	a.grp.Leave()
	if a.mix.target("upnp") != softvolForDB(20) {
		t.Fatal("Absenken bleibt nach der Gruppe beschränkt")
	}
}

// Der Wecker beendet das Webradio der Gruppe; der Raum bleibt stumm, bis auch der Wecker endet.
func TestLeaderAlarmStaysAlone(t *testing.T) {
	usePortsFile(t)
	a := newGroupApp(t, "A")
	if _, err := a.grp.Lead("192.0.2.1", []groupMember{{"b", "B"}}); err != nil {
		t.Fatal(err)
	}
	a.src.Update("radio", "playing", nil)
	a.src.Update("alarm", "playing", nil)
	a.src.Update("radio", "idle", nil)
	a.now = a.now.Add(6 * time.Second)
	a.src.tick()
	if !a.mix.Muted(groupSource) {
		t.Fatal("Raum spielt über den Wecker")
	}
	a.src.Update("alarm", "idle", nil)
	if a.mix.Muted(groupSource) {
		t.Fatal("Raum bleibt nach dem Wecker stumm")
	}
}

// Die Steuerung des Snapservers behält eine Verbindung: Er protokolliert jede neue.
func TestSnapOneConnection(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var conns atomic.Int32
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			n := conns.Add(1)
			go func() {
				in := bufio.NewScanner(c)
				for i := 0; in.Scan(); i++ {
					if n == 1 && i == 3 { // Snapserver startet neu
						c.Close()
						return
					}
					fmt.Fprint(c, "{\"method\":\"Client.OnConnect\"}\r\n{\"id\":1,\"result\":{\"server\":{\"groups\":[{\"id\":\"g\",\"clients\":[{\"id\":\"b\",\"connected\":true}]}]}}}\r\n")
				}
			}()
		}
	}()
	s := newSnapServer(t.TempDir())
	s.addr = l.Addr().String()
	defer s.Close()
	for i, want := range []int32{1, 1, 1, 1, 2, 2} {
		s.Refresh()
		if conns.Load() != want || s.Clients()["b"] != (i != 3) {
			t.Fatalf("Abfrage %d: %d Verbindungen, erwartet %d, %v", i, conns.Load(), want, s.Clients())
		}
	}
}

// Endete leuchtfeuerd als Leitung (Absturz, Update), spielen die Quellen danach wieder auf die Karte.
func TestGroupLeftoverConf(t *testing.T) {
	a := newGroupApp(t, "A")
	restarted := make(chan bool, 2)
	a.out.restart = func() { restarted <- true }
	os.WriteFile(a.conf, []byte(a.out.confFor("")+groupALSA("/run")), 0o644)
	a.out.ensureConf()
	if c := read(t, a.conf); strings.Contains(c, "leuchtfeuer_pipe") {
		t.Fatalf("output.conf: %s", c)
	}
	select {
	case <-restarted:
	case <-time.After(time.Second):
		t.Fatal("Dienste spielen weiter in die Pipes")
	}
}

func TestPickLeader(t *testing.T) {
	part := func(id string, rank int, can bool) groupPart {
		return groupPart{info: groupInfo{ID: id, Name: id, Rank: rank, CanLead: can}}
	}
	ps := []groupPart{part("invoke", 0, true), part("pi", 1, true), part("pi2", 1, true), part("alt", 1, false)}
	for want, idx := range map[string]int{"": 1, "invoke": 0, "pi2": 2} {
		if i, err := pickLeader(ps, want); err != nil || i != idx {
			t.Errorf("%q: %d %v", want, i, err)
		}
	}
	for _, bad := range []string{"alt", "fremd"} {
		if _, err := pickLeader(ps, bad); err == nil {
			t.Errorf("%q leitet", bad)
		}
	}
	if _, err := pickLeader(ps[3:], ""); err == nil {
		t.Error("niemand kann leiten")
	}
}

// fakeSnap: Steuerung eines Snapservers mit zwei Gruppen.
func fakeSnap(t *testing.T) (addr string, calls func() []string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var mu sync.Mutex
	var got []string
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			mu.Lock()
			got = append(got, line)
			mu.Unlock()
			fmt.Fprint(c, `{"jsonrpc":"2.0","method":"Client.OnConnect"}`+"\r\n")
			if strings.Contains(line, "Server.GetStatus") {
				fmt.Fprint(c, `{"id":1,"jsonrpc":"2.0","result":{"server":{"groups":[{"id":"g1","stream_id":"radio","clients":[{"id":"a","connected":true}]},{"id":"g2","stream_id":"spotify","clients":[{"id":"b","connected":false}]}]}}}`+"\r\n")
			} else {
				fmt.Fprint(c, `{"id":1,"jsonrpc":"2.0","result":{}}`+"\r\n")
			}
			c.Close()
		}
	}()
	return l.Addr().String(), func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

func TestSnapServerControl(t *testing.T) {
	s := newSnapServer(t.TempDir())
	addr, calls := fakeSnap(t)
	s.addr = addr
	s.Refresh()
	if c := s.Clients(); !c["a"] || c["b"] {
		t.Fatalf("verbunden: %v", c)
	}
	s.Select("spotify")
	s.Select("spotify")
	s.Select("")
	got := calls()
	if len(got) != 2 || !strings.Contains(got[1], `"Group.SetStream"`) || !strings.Contains(got[1], `"id":"g1","stream_id":"spotify"`) {
		t.Fatalf("Befehle: %q", got)
	}
}

func TestSnapServerConf(t *testing.T) {
	s := newSnapServer(t.TempDir())
	conf, err := s.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	b := read(t, conf)
	// Die Steuerung nimmt Befehle ohne Anmeldung an: nie im Netz
	if !strings.Contains(b, "[tcp]\nenabled = true\nbind_to_address = 127.0.0.1\n") || !strings.Contains(b, "[http]\nenabled = false\n") {
		t.Fatalf("Steuerung offen: %s", b)
	}
	for _, src := range pipedSources() {
		st, err := os.Stat(groupPipe(s.dir, src))
		if err != nil || st.Mode()&os.ModeNamedPipe == 0 || !strings.Contains(b, "?name="+src+"&") {
			t.Errorf("Pipe %s: %v", src, err)
		}
	}
	s.Close()
	if left, _ := filepath.Glob(groupPipe(s.dir, "*")); len(left) != 0 {
		t.Fatalf("Pipes bleiben liegen: %v", left)
	}
}
