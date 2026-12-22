package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Snapcast für Gruppen: Programme starten, Quelle wählen, Verbundene kennen.
//
// Eigene Ports, damit ein vorhandener Snapserver weiterläuft. Die Steuerung (JSON-RPC) nimmt ohne Anmeldung Befehle an und
// kann in älteren Versionen Programme starten; sie hört deshalb nur auf 127.0.0.1. Im Netz ist nur der Ton.

const (
	snapserverBin = "snapserver"
	snapclientBin = "snapclient"
	snapPort      = 1714
	snapCtlPort   = 1715
	snapBufferMs  = 1000 // so viel später kommt der Ton; weniger verträgt schlechtes WLAN nicht
)

type snapServer struct {
	dir  string
	addr string // Steuerung

	mu     sync.Mutex
	pipes  []*os.File
	groups map[string]string // Snapcast-Gruppe -> Quelle
	online map[string]bool   // Kennung -> verbunden

	ctlMu    sync.Mutex // eine Anfrage nach der anderen
	ctl      net.Conn   // bleibt offen: Der Snapserver protokolliert jede neue Verbindung
	ctlLines *bufio.Scanner
}

func newSnapServer(dir string) *snapServer {
	return &snapServer{dir: dir, addr: fmt.Sprintf("127.0.0.1:%d", snapCtlPort)}
}

// groupPipe: Pipe einer Quelle; daran erkennt sources.go auch, dass sie spielt.
func groupPipe(dir, source string) string { return filepath.Join(dir, "leuchtfeuer-group-"+source) }

// pipedSources: alles, was die Leitung verteilt.
func pipedSources() []string {
	var out []string
	for _, s := range sourceNames {
		if s != groupSource {
			out = append(out, s)
		}
	}
	return out
}

// Prepare legt die Pipes an und schreibt die Konfiguration. Die Pipes bleiben hier offen: Sieht der Snapserver ihr Ende,
// liest er sie erst nach Sekunden wieder.
func (s *snapServer) Prepare() (conf string, err error) {
	s.Close()
	data := filepath.Join(s.dir, "leuchtfeuer-snapserver")
	if err := os.RemoveAll(data); err != nil { // alte Zuordnungen von Lautsprechern
		return "", err
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[server]\ndatadir = %s\n[http]\nenabled = false\n[tcp]\nenabled = true\nbind_to_address = 127.0.0.1\nport = %d\n", data, snapCtlPort)
	fmt.Fprintf(&b, "[stream]\nbind_to_address = 0.0.0.0\nport = %d\nsampleformat = 48000:16:2\ncodec = flac\nbuffer = %d\n", snapPort, snapBufferMs)
	for _, src := range pipedSources() {
		p := groupPipe(s.dir, src)
		f, err := openPipe(p)
		if err != nil {
			s.Close()
			return "", err
		}
		s.mu.Lock()
		s.pipes = append(s.pipes, f)
		s.mu.Unlock()
		fmt.Fprintf(&b, "source = pipe://%s?name=%s&mode=read\n", p, src)
	}
	conf = filepath.Join(data, "snapserver.conf")
	return conf, os.WriteFile(conf, []byte(b.String()), 0o600)
}

func openPipe(path string) (*os.File, error) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		return nil, fmt.Errorf("Pipe %s: %v", path, err)
	}
	return os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK, 0)
}

func (s *snapServer) Close() {
	s.ctlMu.Lock()
	s.hangUp()
	s.ctlMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.pipes {
		f.Close()
		os.Remove(f.Name())
	}
	s.pipes, s.groups, s.online = nil, nil, nil
}

// Clients: wer verbunden ist (Kennung -> ja).
func (s *snapServer) Clients() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]bool{}
	for id, on := range s.online {
		out[id] = on
	}
	return out
}

type snapStatus struct {
	Server struct {
		Groups []struct {
			ID      string `json:"id"`
			Stream  string `json:"stream_id"`
			Clients []struct {
				ID        string `json:"id"`
				Connected bool   `json:"connected"`
			} `json:"clients"`
		} `json:"groups"`
	} `json:"server"`
}

// Refresh fragt den Snapserver, wer verbunden ist und was er hört.
func (s *snapServer) Refresh() {
	var st snapStatus
	err := s.rpc("Server.GetStatus", nil, &st)
	groups, online := map[string]string{}, map[string]bool{}
	for _, g := range st.Server.Groups {
		groups[g.ID] = g.Stream
		for _, c := range g.Clients {
			online[c.ID] = online[c.ID] || c.Connected
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil { // startet noch oder ist gestorben; superviseProgram kümmert sich
		s.online = nil
		return
	}
	s.groups, s.online = groups, online
}

// Select lässt alle dieselbe Quelle hören; "" ändert nichts.
func (s *snapServer) Select(source string) {
	if source == "" {
		return
	}
	s.mu.Lock()
	var wrong []string
	for id, stream := range s.groups {
		if stream != source {
			wrong = append(wrong, id)
		}
	}
	s.mu.Unlock()
	for _, id := range wrong {
		if err := s.rpc("Group.SetStream", map[string]string{"id": id, "stream_id": source}, nil); err != nil {
			log.Printf("Gruppe: Quelle %s: %v", source, err)
			return
		}
		s.mu.Lock()
		if s.groups != nil {
			s.groups[id] = source
		}
		s.mu.Unlock()
	}
}

const rpcID = 1

// rpc stellt eine Anfrage; Meldungen, die der Snapserver dazwischen schickt, haben keine id.
func (s *snapServer) rpc(method string, params, out any) error {
	s.ctlMu.Lock()
	defer s.ctlMu.Unlock()
	if s.ctl == nil {
		c, err := net.DialTimeout("tcp", s.addr, time.Second)
		if err != nil {
			return err
		}
		s.ctl, s.ctlLines = c, bufio.NewScanner(c)
		s.ctlLines.Buffer(nil, 1<<20)
	}
	err := s.ask(method, params, out)
	if err != nil {
		s.hangUp() // die nächste Anfrage verbindet neu
	}
	return err
}

func (s *snapServer) hangUp() {
	if s.ctl != nil {
		s.ctl.Close()
	}
	s.ctl, s.ctlLines = nil, nil
}

// ask: eine Anfrage auf der offenen Verbindung.
func (s *snapServer) ask(method string, params, out any) error {
	c, lines := s.ctl, s.ctlLines
	c.SetDeadline(time.Now().Add(2 * time.Second))
	req := map[string]any{"id": rpcID, "jsonrpc": "2.0", "method": method}
	if params != nil {
		req["params"] = params
	}
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := c.Write(append(b, "\r\n"...)); err != nil {
		return err
	}
	for lines.Scan() {
		var r struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(lines.Bytes(), &r) != nil || r.ID != rpcID {
			continue
		}
		if r.Error != nil {
			return fmt.Errorf("%s: %s", method, r.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(r.Result, out)
	}
	return fmt.Errorf("%s: keine Antwort", method)
}

// ---- Tonkette der Leitung ----

const groupConfMark = "# Gruppe: Quellen in Pipes statt auf die Karte\n"

// groupALSA: Definitionen für output.conf, solange dieser Lautsprecher leitet. Der Regler je Quelle bleibt, dahinter kommt
// die Pipe; "leuchtfeuer_group", Wecker und Durchsagen gehen weiter auf die Karte.
func groupALSA(dir string) string {
	var b strings.Builder
	b.WriteString(groupConfMark)
	for _, s := range pipedSources() {
		fmt.Fprintf(&b, `pcm.!leuchtfeuer_%[1]s_vol {
    type softvol
    slave.pcm {
        type plug
        slave {
            pcm { type leuchtfeuer_pipe path "%[2]s" }
            rate 48000
            channels 2
            format S16_LE
        }
    }
    control { name "Quelle %[1]s" card "%[3]s" }
}
`, s, groupPipe(dir, s), hw.MixerCard)
	}
	return b.String()
}

// ---- Programme ----

// haveProgram sucht wie die Dienste: erst im eigenen Ordner, dann im System.
func haveProgram(name string) bool { return programPath(name) != "" }

func programPath(name string) string {
	own := filepath.Join(dataDir, "bin", name)
	if st, err := os.Stat(own); err == nil && st.Mode()&0o111 != 0 {
		return own
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return p
}

const restartPause = 2 * time.Second

// superviseProgram hält ein Programm am Laufen, bis ctx endet. Es stirbt mit leuchtfeuerd und schreibt in dessen Protokoll.
func superviseProgram(ctx context.Context, name string, args ...string) {
	go func() {
		runtime.LockOSThread() // Pdeathsig gilt dem Thread, der das Programm startet
		defer runtime.UnlockOSThread()
		for {
			cmd := exec.CommandContext(ctx, programPath(name), args...)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
			cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
			cmd.WaitDelay = 3 * time.Second
			err := cmd.Run()
			if ctx.Err() != nil {
				return
			}
			log.Printf("Gruppe: %s beendet (%v), Neustart", name, err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(restartPause):
			}
		}
	}()
}
