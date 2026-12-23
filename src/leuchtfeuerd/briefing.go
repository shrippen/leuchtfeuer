package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Morgen-Briefing: eine kurze Folge aus Begrüßung (Datum, Feiertag), Wetter (Open-Meteo), Unwetterwarnungen (DWD über
// Bright Sky), Pollenflug (DWD), Terminen aus Kalendern (ICS, auch Müllabfuhr für morgen), Nachrichten als Podcast
// (z. B. tagesschau in 100 Sekunden), Texten aus Home Assistant (Vorlage, z. B. Fahrzeit zur Arbeit) und freiem Text.
//
// Texte werden gesprochen, wenn eine Sprachausgabe eingerichtet ist: Home Assistant (/api/tts_get_url mit der
// eingestellten TTS-Entität) oder eine eigene Adresse ({text} wird ersetzt, z. B. ein Piper-Server). Ohne Sprachausgabe
// spielt das Briefing nur Podcasts; die Texte stehen in der Vorschau der Oberfläche.
//
// Start: Taste/Aktion "briefing", Oberfläche, Home Assistant (MQTT-Knopf, API) oder als Weckton (Wecker-Ton
// "Briefing": erst ein Gong, dann das Briefing, danach optional ein Sender). Vor einem Weck-Briefing lädt leuchtfeuerd die
// Daten schon einige Minuten vorher, damit es pünktlich beginnt.

type BriefItem struct {
	Type   string `json:"type"`   // greeting | weather | warnings | pollen | calendar | podcast | ha | text
	On     bool   `json:"on"`     // aktiv
	Name   string `json:"name"`   // Bezeichnung (Kalender, Podcast)
	URL    string `json:"url"`    // Kalender (ICS) oder Podcast (RSS)
	Days   int    `json:"days"`   // Kalender: 0 = heute, 1 = morgen (Müllabfuhr) ...
	Text   string `json:"text"`   // text: der Text; ha: die Vorlage (Jinja)
	Region int    `json:"region"` // Pollen: Teilregion des DWD (oder Region, wenn sie keine Teile hat)
}

type BriefingSettings struct {
	Lang   string      `json:"lang"`  // de | en
	Place  string      `json:"place"` // Ort (Anzeige und Wetter-Ansage)
	Lat    float64     `json:"lat"`
	Lon    float64     `json:"lon"`
	Items  []BriefItem `json:"items"`
	Then   string      `json:"then"`   // danach: "" oder "radio:<Kennung>" (stations.go)
	TTS    string      `json:"tts"`    // "" (keine) | ha | url
	TTSURL string      `json:"ttsUrl"` // Adresse mit {text} (und {lang})
}

type HASettings struct {
	URL       string `json:"url"`       // http://homeassistant.local:8123
	Token     string `json:"token"`     // langlebiges Zugriffstoken (für Vorlagen: Administrator)
	TTSEngine string `json:"ttsEngine"` // z. B. tts.piper oder tts.home_assistant_cloud
}

func defaultBriefing() BriefingSettings {
	return BriefingSettings{Lang: "de", Items: []BriefItem{
		{Type: "greeting", On: true},
		{Type: "weather", On: true},
		{Type: "warnings", On: true},
		{Type: "calendar", On: false, Name: "Kalender"},
		{Type: "calendar", On: false, Name: "Müllabfuhr", Days: 1},
		{Type: "podcast", On: true, Name: podcastPresets[0].Name, URL: podcastPresets[0].URL},
	}}
}

type podcastPreset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Lang string `json:"lang"`
}

var podcastPresets = []podcastPreset{
	{"tagesschau in 100 Sekunden", "https://www.tagesschau.de/multimedia/sendung/tagesschau_in_100_sekunden/podcast-ts100-audio-100~podcast.xml", "de"},
	{"Deutschlandfunk – Die Nachrichten", "https://www.deutschlandfunk.de/nachrichten-108.xml", "de"},
	{"NPR News Now", "https://feeds.npr.org/500005/podcast.xml", "en"},
	{"BBC Global News Podcast", "https://podcasts.files.bbci.co.uk/p02nq0gn.rss", "en"},
}

var briefTypes = map[string]bool{"greeting": true, "weather": true, "warnings": true, "pollen": true, "calendar": true, "podcast": true, "ha": true, "text": true}

type briefSegment struct {
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`  // zu sprechen
	Audio string `json:"audio,omitempty"` // abzuspielen (Podcast)
	Error string `json:"error,omitempty"`
	url   string // fertige Adresse (Sprachausgabe aufgelöst)
}

type briefing struct {
	a      *app
	mu     sync.Mutex
	stop   chan struct{}
	run    bool
	alarm  bool // das laufende ist ein Weck-Briefing
	cache  []briefSegment
	cacheT time.Time // Zeitpunkt, für den der Vorrat gilt (Weckzeit)
	cacheB time.Time // wann er gebaut wurde
	// austauschbar für Tests
	base map[string]string // Dienst -> Basisadresse
}

func newBriefing(a *app) *briefing {
	return &briefing{a: a, base: map[string]string{
		"meteo": "https://api.open-meteo.com", "geo": "https://geocoding-api.open-meteo.com",
		"brightsky": "https://api.brightsky.dev", "dwd": "https://opendata.dwd.de",
	}}
}

func (b *briefing) settings() (BriefingSettings, HASettings) {
	s := b.a.st.Snapshot()
	return s.Briefing, s.HA
}

// ---- Texte ----

type tr struct{ de, en string }

func (t tr) in(lang string) string {
	if lang == "en" {
		return t.en
	}
	return t.de
}

var weekdayNames = map[string][]string{
	"de": {"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"},
	"en": {"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
}
var monthNames = map[string][]string{
	"de": {"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
	"en": {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
}

// sayTime: Uhrzeit so, wie eine Sprachausgabe sie gut vorliest ("7 Uhr 30" / "7:30 AM").
func sayTime(t time.Time, lang string) string {
	if lang == "en" {
		return t.Format("3:04 PM")
	}
	if t.Minute() == 0 {
		return fmt.Sprintf("%d Uhr", t.Hour())
	}
	return fmt.Sprintf("%d Uhr %d", t.Hour(), t.Minute())
}

func sayDate(t time.Time, lang string) string {
	if lang == "en" {
		return fmt.Sprintf("%s, %s %d", weekdayNames["en"][t.Weekday()], monthNames["en"][t.Month()-1], t.Day())
	}
	return fmt.Sprintf("%s, der %d. %s", weekdayNames["de"][t.Weekday()], t.Day(), monthNames["de"][t.Month()-1])
}

func (b *briefing) greeting(at time.Time, lang string) string {
	g := tr{"Guten Morgen.", "Good morning."}
	switch h := at.Hour(); {
	case h >= 18 || h < 4:
		g = tr{"Guten Abend.", "Good evening."}
	case h >= 11:
		g = tr{"Hallo.", "Hello."}
	}
	s := g.in(lang) + " " + tr{"Heute ist ", "Today is "}.in(lang) + sayDate(at, lang) + ". " +
		tr{"Es ist ", "It is "}.in(lang) + sayTime(at, lang) + "."
	if h := holidayName(b.a.st.Snapshot().Holidays, at); h != "" {
		s += " " + tr{"Heute ist Feiertag: ", "Today is a public holiday: "}.in(lang) + h + "."
	}
	return s
}

// ---- Home Assistant ----

// tts liefert eine abspielbare Adresse für einen Text (Home Assistant oder eigene Adresse).
func (b *briefing) tts(ctx context.Context, set BriefingSettings, ha HASettings, text string) (string, error) {
	switch set.TTS {
	case "ha":
		if ha.TTSEngine == "" {
			return "", errText("Home Assistant: TTS-Entität fehlt (z. B. tts.piper)", "Home Assistant: TTS entity missing (e.g. tts.piper)")
		}
		out, err := newHA(b.a.client, ha).post(ctx, "/api/tts_get_url", map[string]any{"engine_id": ha.TTSEngine, "message": text, "language": set.Lang})
		if err != nil {
			// Viele Entitäten kennen nur Sprachen mit Region ("de-DE", z. B. Pico TTS) und antworten auf "de" mit 500;
			// dann ohne Angabe, also in der Sprache der Entität
			var err2 error
			if out, err2 = newHA(b.a.client, ha).post(ctx, "/api/tts_get_url", map[string]any{"engine_id": ha.TTSEngine, "message": text}); err2 != nil {
				return "", err
			}
		}
		var r struct{ URL, Path string }
		if err := json.Unmarshal(out, &r); err != nil {
			return "", err
		}
		if r.Path != "" { // die Adresse von HA ist oft die interne; der Pfad mit unserer HA-Adresse passt sicher
			return newHA(b.a.client, ha).base() + r.Path, nil
		}
		return r.URL, nil
	case "url":
		if !strings.Contains(set.TTSURL, "{text}") {
			return "", errText("Sprachausgabe: Adresse braucht {text}", "text-to-speech: the address needs {text}")
		}
		return strings.NewReplacer("{text}", url.QueryEscape(text), "{lang}", url.QueryEscape(set.Lang)).Replace(set.TTSURL), nil
	}
	return "", nil
}

// ---- Aufbau ----

// Build stellt das Briefing für den Zeitpunkt at zusammen (alle Abrufe gleichzeitig, je höchstens 8 s).
// Mit speak werden die Texte gleich in Sprachausgabe-Adressen verwandelt.
func (b *briefing) Build(at time.Time, speak bool) []briefSegment {
	set, ha := b.settings()
	if set.Lang != "en" {
		set.Lang = "de"
	}
	items := []BriefItem{}
	for _, it := range set.Items {
		if it.On && briefTypes[it.Type] {
			items = append(items, it)
		}
	}
	out := mergeTexts(b.fetchAll(items, set, ha, at))
	if speak {
		b.speak(out, set, ha)
	}
	return out
}

// mergeTexts fasst aufeinanderfolgende Texte zusammen (eine Sprachausgabe statt vieler).
func mergeTexts(segs []briefSegment) []briefSegment {
	out := []briefSegment{}
	for _, s := range segs {
		if s.Text == "" && s.Audio == "" {
			if s.Error != "" {
				out = append(out, s)
			}
			continue
		}
		if n := len(out); s.Text != "" && n > 0 && out[n-1].Text != "" && out[n-1].Error == "" && len(out[n-1].Text) < 900 {
			out[n-1].Text += " " + s.Text
			out[n-1].Type += "+" + s.Type
			continue
		}
		out = append(out, s)
	}
	return out
}

// speak verwandelt die Abschnitte in abspielbare Adressen (Podcast direkt, Texte über die Sprachausgabe).
func (b *briefing) speak(out []briefSegment, set BriefingSettings, ha HASettings) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// Ohne ausdrückliche Wahl die Sprachausgabe von Home Assistant nehmen, wenn sie eingerichtet ist
	if set.TTS == "" && ha.URL != "" && ha.Token != "" && ha.TTSEngine != "" {
		set.TTS = "ha"
	}
	for i := range out {
		switch {
		case out[i].Audio != "":
			out[i].url = out[i].Audio
		case out[i].Text != "" && set.TTS == "":
			out[i].Error = errText("keine Sprachausgabe eingerichtet (Briefing: Sprachausgabe, oder Home Assistant mit TTS-Entität)",
				"no text-to-speech set up (Briefing: text-to-speech, or Home Assistant with a TTS entity)").Error()
			log.Printf("Briefing: %s", out[i].Error)
		case out[i].Text != "":
			u, err := b.tts(ctx, set, ha, out[i].Text)
			if err != nil {
				out[i].Error = relang(err).Error()
				log.Printf("Briefing Sprachausgabe: %v", err)
			}
			out[i].url = u
		}
	}
}

// ---- Abspielen ----

func (b *briefing) Running() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.run }

// wakes: Es läuft ein Weck-Briefing.
func (b *briefing) wakes() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.run && b.alarm }

// Stop beendet ein laufendes Briefing samt dem Ton, der gerade spielt (Wecker aus, Stopp, andere Quelle).
func (b *briefing) Stop() {
	b.mu.Lock()
	if b.stop != nil {
		close(b.stop)
		b.stop, b.run = nil, false
	}
	b.mu.Unlock()

	if k, _, _, _ := b.a.pl.Info(); k == "briefing" {
		b.a.pl.Stop()
	}
}

// Start spielt das Briefing jetzt (Taste, Oberfläche, Home Assistant).
func (b *briefing) Start(origin string) error {
	set, _ := b.settings()
	n := 0
	for _, it := range set.Items {
		if it.On {
			n++
		}
	}
	if n == 0 {
		return errText("im Briefing ist nichts eingeschaltet", "nothing is enabled in the briefing")
	}
	log.Printf("Briefing startet (%s)", origin)
	go b.play(nil, false)
	return nil
}

// StartForAlarm: Weck-Briefing (Gong, Briefing, danach ggf. Sender; meldet das Ende dem Wecker).
func (b *briefing) StartForAlarm(name string) {
	b.mu.Lock()
	var segs []briefSegment
	now := b.a.clock()
	if !b.cacheT.IsZero() && now.Sub(b.cacheT) < 3*time.Minute && now.Sub(b.cacheB) < 15*time.Minute {
		segs = b.cache
	}
	b.cache, b.cacheT = nil, time.Time{}
	b.mu.Unlock()
	log.Printf("Wecker %q: Briefing (%s)", name, map[bool]string{true: "vorbereitet", false: "wird geladen"}[segs != nil])
	go b.play(segs, true)
}

func (b *briefing) play(segs []briefSegment, forAlarm bool) {
	if !forAlarm && b.wakes() { // löst es ein Weck-Briefing ab, klingelt danach der Weckton
		b.a.sch.BriefingCut()
	}
	b.Stop() // ein laufendes ablösen
	stop := make(chan struct{})
	b.mu.Lock()
	b.stop, b.run, b.alarm = stop, true, forAlarm
	b.mu.Unlock()
	a := b.a
	defer func() {
		b.mu.Lock()
		if b.stop == stop { // sonst gestoppt oder von einem neuen Briefing abgelöst
			b.stop, b.run = nil, false
		}
		b.mu.Unlock()
		a.src.Update("briefing", "idle", nil)
	}()
	a.src.Update("briefing", "playing", map[string]string{"title": "Briefing"})
	a.pl.PlayTone("briefing", "Briefing", toneChime, false)
	if segs == nil {
		segs = b.Build(a.sch.Now(), true)
	}
	set, _ := b.settings()
	ok, played := b.playSegments(stop, segs)
	if !ok {
		if forAlarm && !closed(stop) {
			a.sch.BriefingCut()
		}
		return
	}
	thenURL, thenIdx := b.thenStation(set)
	if forAlarm {
		why := ""
		switch {
		case !played:
			why = reasonBriefingEmpty
		case set.Then != "" && thenIdx < 0:
			why = reasonStationGone
		}
		go a.sch.BriefingDone(why, thenURL)
		return
	}
	if thenIdx >= 0 {
		a.RadioPlay(thenIdx)
	}
}

// playSegments spielt die Abschnitte nacheinander: ok=false bei Abbruch oder anderer Wiedergabe, played = etwas lief.
func (b *briefing) playSegments(stop chan struct{}, segs []briefSegment) (ok, played bool) {
	for _, s := range segs {
		if s.url == "" {
			continue
		}
		if !b.waitIdle(stop, 30*time.Second) {
			return false, played
		}
		b.a.pl.PlayURL("briefing", "Briefing", s.url)
		ok, started := b.waitSegment(stop)
		if !ok {
			return false, played
		}
		played = played || started
		select {
		case <-stop:
			return false, played
		case <-time.After(400 * time.Millisecond):
		}
	}
	return b.waitIdle(stop, 10*time.Second), played
}

func closed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// thenStation liefert den Sender, der nach dem Briefing folgt (Adresse und Index; "", -1 = keiner).
func (b *briefing) thenStation(set BriefingSettings) (string, int) {
	s := b.a.st.Snapshot()
	i, ok := s.station(set.Then)
	if !ok {
		return "", -1
	}
	return s.Radio[i].URL, i
}

// waitIdle wartet, bis der Player frei ist (Gong zu Ende); false = abgebrochen oder andere Wiedergabe.
func (b *briefing) waitIdle(stop chan struct{}, max time.Duration) bool {
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		select {
		case <-stop: // zuerst prüfen: Stop leert auch den Player
			return false
		default:
		}
		k, _, _, _ := b.a.pl.Info()
		if k == "" {
			return true
		}
		if k != "briefing" {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// waitSegment wartet auf das Ende eines Abschnitts: ok=false bei Abbruch, started = er hat gespielt.
func (b *briefing) waitSegment(stop chan struct{}) (ok, started bool) {
	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		k, _, st, _ := b.a.pl.Info()
		if k != "briefing" {
			return k == "", started
		}
		started = started || st == "playing"
		select {
		case <-stop:
			return false, started
		case <-time.After(100 * time.Millisecond):
		}
	}
	return false, started
}

// Run: alle 30 s prüfen, ob in den nächsten 4 Minuten ein Weck-Briefing ansteht, und es vorbereiten.
func (b *briefing) Run() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for range t.C {
		b.prefetch()
	}
}

func (b *briefing) prefetch() {
	now := b.a.sch.Now()
	var next time.Time
	for _, al := range b.a.st.Snapshot().Alarms {
		if !al.Enabled || al.Source != "briefing" {
			continue
		}
		if t := b.a.sch.nextOccurrence(al, now); !t.IsZero() && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	if next.IsZero() || next.Sub(now) > 4*time.Minute {
		return
	}
	b.mu.Lock()
	have := b.cacheT.Equal(next)
	b.mu.Unlock()
	if have {
		return
	}
	segs := b.Build(next, true)
	b.mu.Lock()
	b.cache, b.cacheT, b.cacheB = segs, next, b.a.clock()
	b.mu.Unlock()
	log.Printf("Briefing für %s vorbereitet (%d Abschnitte)", next.Format("15:04"), len(segs))
}
