package main

import (
	"strings"
)

// Prüfungen der Briefing- und Home-Assistant-Einstellungen; die Typen stehen in briefing.go.

const (
	briefMaxItems = 20
	briefMaxDays  = 7
)

// check prüft einen Baustein; Kalender und Podcast brauchen, wenn aktiv, eine Adresse.
func (it *BriefItem) check(n int) error {
	if !briefTypes[it.Type] {
		return errText("Baustein %d: unbekannte Art %q", "block %d: unknown type %q", n, it.Type)
	}
	needsURL := (it.Type == "calendar" || it.Type == "podcast") && it.On
	if needsURL && !isHTTPURL(strings.Replace(it.URL, "webcal://", "https://", 1)) {
		return errText("Baustein %d (%s): Adresse nötig", "block %d (%s): address needed", n, it.Name)
	}
	it.Days = clamp(it.Days, 0, briefMaxDays)
	return nil
}

// check setzt die Sprache, prüft Ort, Bausteine, dann die Ausgabe.
func (v *BriefingSettings) check() error {
	if v.Lang != "en" {
		v.Lang = "de"
	}
	if v.Lat < -90 || v.Lat > 90 || v.Lon < -180 || v.Lon > 180 {
		return errText("Ort: Koordinaten ungültig", "location: invalid coordinates")
	}
	if len(v.Items) > briefMaxItems {
		return errText("höchstens %d Bausteine", "at most %d blocks", briefMaxItems)
	}
	for i := range v.Items {
		if err := v.Items[i].check(i + 1); err != nil {
			return err
		}
	}
	return v.checkOutput()
}

// checkOutput prüft Sprachausgabe und Folge-Quelle.
func (v *BriefingSettings) checkOutput() error {
	if v.TTS != "" && v.TTS != "ha" && v.TTS != "url" {
		return errText("Sprachausgabe: ha, url oder leer", "text-to-speech: ha, url or empty")
	}
	if v.TTS == "url" && !strings.Contains(v.TTSURL, "{text}") {
		return errText("Sprachausgabe: Adresse braucht {text}", "text-to-speech: the address needs {text}")
	}
	if v.Then != "" && !strings.HasPrefix(v.Then, "radio:") {
		return errText("danach: leer oder radio:<Sender-Kennung>", "then: empty or radio:<station id>")
	}
	return nil
}

// check schneidet Leerraum und Schrägstriche am Ende der Adresse ab.
func (v *HASettings) check() error {
	v.URL = strings.TrimRight(strings.TrimSpace(v.URL), "/")
	if v.URL != "" && !isHTTPURL(v.URL) {
		return errText("Home Assistant: Adresse mit http:// oder https://", "Home Assistant: address with http:// or https://")
	}
	return nil
}
