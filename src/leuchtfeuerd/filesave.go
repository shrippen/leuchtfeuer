package main

import (
	"os"
	"sync"
)

// Zugriffsrechte der Dateien, die der Dienst schreibt.
const (
	permPrivate os.FileMode = 0o600 // nur der Administrator: Einstellungen, Schlüssel, Anmeldungen
	permShared  os.FileMode = 0o644 // auch die Empfänger und die Tonausgabe lesen mit
)

// saveMu: Alle Wege zu einer Datei (Speichern, Zurückspielen einer Sicherung) teilen sich deren Zwischendatei.
var saveMu sync.Mutex

// writeFileAtomic schreibt erst eine Zwischendatei und benennt sie um: Bei Stromausfall bleibt die alte Datei ganz.
func writeFileAtomic(path string, b []byte, perm os.FileMode) error {
	saveMu.Lock()
	defer saveMu.Unlock()

	tmp := path + ".new"
	if err := os.WriteFile(tmp, b, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
