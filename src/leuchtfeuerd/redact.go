package main

import (
	"bytes"
	"regexp"
)

// Protokolle verlassen das Gerät: Diagnosepaket, Protokollansicht, Syslog. Bis 1.0.4 stand darin das Passwort, das
// leuchtfeuerd ohne eigenes Passwort erzeugte; alte Dateien können es noch enthalten.

const maxLogTail = 256 << 10 // so viel vom Ende eines Protokolls wird gelesen

var loggedPassword = regexp.MustCompile(`(einmalig erzeugt: )\S+`)

func hidePassword(line string) string { return loggedPassword.ReplaceAllString(line, "${1}(entfernt)") }

// readLog liest das Ende eines Protokolls ohne das alte Passwort. Beginnt der Ausschnitt mitten in einer Zeile, fällt
// deren Rest weg: Er könnte mitten im Passwort anfangen.
func readLog(path string) ([]byte, error) {
	b, err := readTail(path, maxLogTail)
	if err != nil {
		return nil, err
	}
	if len(b) == maxLogTail {
		b = b[bytes.IndexByte(b, '\n')+1:]
	}
	return []byte(hidePassword(string(b))), nil
}
