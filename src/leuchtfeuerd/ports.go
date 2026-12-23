package main

import (
	"fmt"
	"os"
	"strings"
)

// writePorts: zusätzliche Ports, die leuchtfeuerd braucht (Sprachassistent, Leitung einer Gruppe), für die Firewall des
// Hooks ($LEUCHTFEUER_DIR/ports.leuchtfeuerd, gleiches Format wie ports.local).
func (a *app) writePorts() {
	var lines []string
	if set := a.st.Snapshot().Voice; set.Enabled && set.Mic != "" {
		lines = append(lines, fmt.Sprintf("tcp %d sprachassistent", set.Port))
	}
	if a.grp.Leading() {
		lines = append(lines, fmt.Sprintf("tcp %d gruppe", snapPort))
	}
	body := "# von leuchtfeuerd geschrieben, nicht von Hand ändern\n" + strings.Join(lines, "\n")
	if len(lines) > 0 {
		body += "\n"
	}
	if b, err := os.ReadFile(portsFile); err == nil && string(b) == body {
		return
	}
	logSave("Ports", writeFileAtomic(portsFile, []byte(body), permShared))
}
