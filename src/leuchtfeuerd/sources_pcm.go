package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Erkennung über das ALSA-Gerät: UPnP, Tidal und Snapcast melden ihre Wiedergabe nicht selbst.

// pcmGroups liefert die Dienstgruppen, deren Prozesse gerade ein Wiedergabegerät offen haben.
func (h *sourceHub) pcmGroups() map[string]bool {
	svcPid := map[int]string{} // PID des Dienstskripts -> Gruppe
	for _, d := range serviceDefs() {
		if p := readPid(d.Name); p > 0 {
			svcPid[p] = d.Group
		}
	}
	open := map[string]bool{}
	ents, _ := os.ReadDir(h.procRoot)
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		fds, err := os.ReadDir(filepath.Join(h.procRoot, e.Name(), "fd"))
		if err != nil {
			continue
		}
		has := false
		for _, fd := range fds {
			t, err := os.Readlink(filepath.Join(h.procRoot, e.Name(), "fd", fd.Name()))
			if err == nil && isPlayback(t) {
				has = true
				break
			}
		}
		if !has {
			continue
		}
		// über die Eltern zum Dienstskript (die Dienste enden mit exec: meist ist es der Prozess selbst)
		for p, i := pid, 0; p > 1 && i < 8; i++ {
			if g, ok := svcPid[p]; ok {
				open[g] = true
				break
			}
			p = h.ppid(p)
		}
	}
	return open
}

// isPlayback: Wiedergabegerät einer Karte oder, auf der Leitung einer Gruppe, die Pipe einer Quelle.
func isPlayback(file string) bool {
	return (strings.HasPrefix(file, "/dev/snd/pcm") && strings.HasSuffix(file, "p")) || strings.HasPrefix(file, groupPipe(runDir, ""))
}

func (h *sourceHub) ppid(pid int) int {
	b, err := os.ReadFile(filepath.Join(h.procRoot, strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return 0
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 2 {
		return 0
	}
	p, _ := strconv.Atoi(f[1])
	return p
}
