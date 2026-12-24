package main

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// Eine Adresse kann selbst das Geheimnis sein: Kalender, Schlüssel in der Anfrage, Name:Passwort@. Im Diagnosepaket
// bleibt davon nur der Rechner. Was sich nicht sicher als Adresse lesen lässt, fällt ganz weg.
//
//	https://kalender.example/ical/abc  →  https://kalender.example/…

const removed = "(entfernt)"

// Anfang einer Adresse; JSON schreibt "/" auch als "\/"
var urlStart = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*:(?:\\*/){2}`)

// So sieht ein Rechner aus, auch mit Port oder als IPv6-Adresse. Bei "http://a.example&key=x" hielte Go alles für seinen Namen.
var plainHost = regexp.MustCompile(`^[\pL\pN._:\[\]-]+$`)

// cutURL kürzt eine einzelne Adresse. Ein "@" hinter dem Rechner heißt meist: Im Passwort steht ein "/", und was wie der
// Rechner aussieht, ist der Name ("http://ich:12/x@radio.example").
func cutURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !plainHost.MatchString(u.Host) || strings.Contains(u.Path+u.RawQuery+u.Fragment, "@") {
		return removed, false
	}
	return u.Scheme + "://" + u.Host + "/…", true
}

// shortenURLs kürzt jede Adresse in einem Text, Zeile für Zeile.
func shortenURLs(b []byte) []byte {
	lines := strings.Split(string(b), "\n")
	for i := range lines {
		lines[i] = shortenLine(lines[i])
	}
	return []byte(strings.Join(lines, "\n"))
}

// shortenLine: Eine Adresse in Anführungszeichen endet am schließenden, jede andere erst mit der Zeile, denn sie darf
// Leerzeichen enthalten. Nach einer unlesbaren fällt der Rest weg: Go wiederholt Teile davon in seiner Meldung.
func shortenLine(line string) string {
	var out strings.Builder
	for {
		at := urlStart.FindStringIndex(line)
		if at == nil {
			out.WriteString(line)
			return out.String()
		}
		out.WriteString(line[:at[0]])
		end := addressEnd(line, at[0])
		cut, ok := cutURL(strings.ReplaceAll(line[at[0]:end], `\/`, "/"))
		out.WriteString(cut)
		if !ok {
			return out.String()
		}
		line = line[end:]
	}
}

// addressEnd: Ein " in der Adresse selbst steht maskiert da, mit mehr Backslashes davor als das öffnende
// ("http://a.example/x\"y"). Im Zweifel gehört eher zu viel zur Adresse als zu wenig.
func addressEnd(line string, start int) int {
	if start == 0 {
		return len(line)
	}
	switch line[start-1] {
	case '\'':
		if last := strings.LastIndexByte(line, '\''); last >= start {
			return last
		}
	case '"':
		depth := backslashes(line[:start-1])
		for i := start; i < len(line); i++ {
			if line[i] != '"' {
				continue
			}
			if n := backslashes(line[start:i]); n <= depth {
				return i - n
			}
		}
	}
	return len(line)
}

func backslashes(s string) int { return len(s) - len(strings.TrimRight(s, `\`)) }

// diagJSON schreibt v lesbar auf und kürzt dabei die Adressen: Felder, die eine enthalten ("url", "ttsUrl"), als Ganzes,
// auch ohne "https://"; in allen anderen Texten jede, die darin vorkommt.
func diagJSON(v any) []byte {
	b, _ := json.Marshal(v)
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var tree any
	if dec.Decode(&tree) != nil {
		return nil
	}
	out, _ := json.MarshalIndent(shortenTree("", tree), "", "  ")
	return out
}

func shortenTree(key string, v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k := range v {
			v[k] = shortenTree(k, v[k])
		}
	case []any:
		for i := range v {
			v[i] = shortenTree(key, v[i])
		}
	case string:
		if v != "" && strings.HasSuffix(strings.ToLower(key), "url") {
			cut, _ := cutURL(v)
			return cut
		}
		return shortenLine(v) // als Ganzes: auch eine Adresse mit Zeilenumbruch endet erst mit dem Text
	}
	return v
}
