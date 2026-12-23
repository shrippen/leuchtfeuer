package main

import "os"

// Zugriffsrechte der Dateien, die der Dienst schreibt.
const (
	permPrivate os.FileMode = 0o600 // nur der Administrator: Einstellungen, Schlüssel, Anmeldungen
	permShared  os.FileMode = 0o644 // auch die Empfänger und die Tonausgabe lesen mit
)

// writeFileAtomic schreibt erst eine Zwischendatei und benennt sie um: Bei Stromausfall bleibt die alte Datei ganz.
func writeFileAtomic(path string, b []byte, perm os.FileMode) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, b, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
