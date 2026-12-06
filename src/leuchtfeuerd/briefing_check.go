package main

import (
	"fmt"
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
		return fmt.Errorf("Baustein %d: unbekannte Art %q", n, it.Type)
	}
	needsURL := (it.Type == "calendar" || it.Type == "podcast") && it.On
	if needsURL && !(isHTTPURL(it.URL) || strings.HasPrefix(it.URL, "webcal://")) {
		return fmt.Errorf("Baustein %d (%s): Adresse nötig", n, it.Name)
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
		return fmt.Errorf("Ort: Koordinaten ungültig")
	}
	if len(v.Items) > briefMaxItems {
		return fmt.Errorf("höchstens %d Bausteine", briefMaxItems)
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
		return fmt.Errorf("Sprachausgabe: ha, url oder leer")
	}
	if v.TTS == "url" && !strings.Contains(v.TTSURL, "{text}") {
		return fmt.Errorf("Sprachausgabe: Adresse braucht {text}")
	}
	if v.Then != "" && !strings.HasPrefix(v.Then, "radio:") {
		return fmt.Errorf("danach: leer oder radio:<Nummer>")
	}
	return nil
}

// check schneidet Leerraum und Schrägstriche am Ende der Adresse ab.
func (v *HASettings) check() error {
	v.URL = strings.TrimRight(strings.TrimSpace(v.URL), "/")
	if v.URL != "" && !isHTTPURL(v.URL) {
		return fmt.Errorf("Home Assistant: Adresse mit http:// oder https://")
	}
	return nil
}
