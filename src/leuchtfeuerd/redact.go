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

// Eine Adresse kann selbst das Geheimnis sein (Kalender, Schlüssel in der Anfrage, Name:Passwort@). Das Ende ist ein
// Leerzeichen oder Anführungszeichen; "\u0026" steht in JSON für & und gehört noch dazu.
var fullURL = regexp.MustCompile(`(?i)(\b[a-z][a-z0-9+.-]*://)(?:(?:[^\s"/?#\\]|\\[^"\s])*@)?([^\s"/?#@\\]*)(?:[^\s"\\]|\\[^"\s])*`)

// shortenURLs lässt von jeder Adresse nur den Rechner stehen: "https://kalender.example/ical/abc" → "https://kalender.example/…"
func shortenURLs(b []byte) []byte { return fullURL.ReplaceAll(b, []byte("${1}${2}/…")) }
