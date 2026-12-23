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

// cutURL kürzt eine einzelne Adresse. Ein "@" hinter dem Rechner heißt meist: Im Passwort steht ein "/", und was wie der
// Rechner aussieht, ist der Name ("http://ich:12/x@radio.example").
func cutURL(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || strings.Contains(u.Path+u.RawQuery+u.Fragment, "@") {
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
	before := byte(' ')
	if start > 0 {
		before = line[start-1]
	}
	switch before {
	case '\'':
		if last := strings.LastIndexByte(line, '\''); last >= start {
			return last
		}
		return len(line)
	case '"':
		depth := backslashes(line[:start-1])
		for i := start; i < len(line); i++ {
			if n := backslashes(line[start:i]); line[i] == '"' && n <= depth {
				return i - n
			}
		}
		return len(line)
	}
	return plainEnd(line, start)
}

// plainEnd: "http://10.0.0.2:8123 nicht erreichbar" endet am Leerzeichen, denn der Rechner kann keines enthalten; mit
// einem "@" dahinter stand es im Passwort. Der Text danach bleibt in diesem Fall stehen.
func plainEnd(line string, start int) int {
	host, rest, ok := strings.Cut(line[start:], " ")
	if ok && strings.Count(host, "/") == 2 && !strings.Contains(rest, "@") {
		return start + len(host)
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
		return string(shortenURLs([]byte(v)))
	}
	return v
}
