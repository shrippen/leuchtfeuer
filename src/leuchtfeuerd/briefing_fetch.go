package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Abruf der Briefing-Quellen: Wetter, Warnungen, Pollen, Kalender, Podcast, Ortssuche.

// ---- Abruf ----

func (b *briefing) get(ctx context.Context, u string, hdr map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", radioBrowserUA)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", req.URL.Host, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func (b *briefing) getJSON(ctx context.Context, u string, v any) error {
	body, err := b.get(ctx, u, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

// ---- Wetter und Warnungen ----

// WMO-Wettercodes (Open-Meteo)
func weatherText(code int, lang string) string {
	m := map[int]tr{
		0: {"klar", "clear"}, 1: {"überwiegend klar", "mainly clear"}, 2: {"teils bewölkt", "partly cloudy"}, 3: {"bedeckt", "overcast"},
		45: {"neblig", "foggy"}, 48: {"neblig mit Reif", "foggy with rime"},
		51: {"leichter Nieselregen", "light drizzle"}, 53: {"Nieselregen", "drizzle"}, 55: {"starker Nieselregen", "dense drizzle"},
		56: {"gefrierender Nieselregen", "freezing drizzle"}, 57: {"gefrierender Nieselregen", "freezing drizzle"},
		61: {"leichter Regen", "light rain"}, 63: {"Regen", "rain"}, 65: {"starker Regen", "heavy rain"},
		66: {"gefrierender Regen", "freezing rain"}, 67: {"gefrierender Regen", "freezing rain"},
		71: {"leichter Schneefall", "light snow"}, 73: {"Schneefall", "snow"}, 75: {"starker Schneefall", "heavy snow"}, 77: {"Schneegriesel", "snow grains"},
		80: {"leichte Regenschauer", "light showers"}, 81: {"Regenschauer", "showers"}, 82: {"heftige Regenschauer", "violent showers"},
		85: {"Schneeschauer", "snow showers"}, 86: {"starke Schneeschauer", "heavy snow showers"},
		95: {"Gewitter", "thunderstorms"}, 96: {"Gewitter mit Hagel", "thunderstorms with hail"}, 99: {"Gewitter mit Hagel", "thunderstorms with hail"},
	}
	if t, ok := m[code]; ok {
		return t.in(lang)
	}
	return ""
}

func roundInt(v float64) int {
	if v < 0 {
		return -int(-v + 0.5)
	}
	return int(v + 0.5)
}

func (b *briefing) weather(ctx context.Context, set BriefingSettings) (string, error) {
	if set.Lat == 0 && set.Lon == 0 {
		return "", errText("kein Ort eingestellt", "no location set")
	}
	q := url.Values{
		"latitude": {strconv.FormatFloat(set.Lat, 'f', 4, 64)}, "longitude": {strconv.FormatFloat(set.Lon, 'f', 4, 64)},
		"current":  {"temperature_2m,weather_code,wind_speed_10m"},
		"daily":    {"weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max"},
		"timezone": {"auto"}, "forecast_days": {"1"},
	}
	var r struct {
		Current struct {
			Temp float64 `json:"temperature_2m"`
			Code int     `json:"weather_code"`
			Wind float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Code []int     `json:"weather_code"`
			Max  []float64 `json:"temperature_2m_max"`
			Min  []float64 `json:"temperature_2m_min"`
			Rain []*int    `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := b.getJSON(ctx, b.base["meteo"]+"/v1/forecast?"+q.Encode(), &r); err != nil {
		return "", err
	}
	if len(r.Daily.Max) == 0 || len(r.Daily.Min) == 0 {
		return "", errText("Open-Meteo: keine Vorhersage", "Open-Meteo: no forecast")
	}
	l := set.Lang
	deg := func(v float64) string { return strconv.Itoa(roundInt(v)) }
	var sb strings.Builder
	if set.Place != "" {
		sb.WriteString(tr{"Das Wetter in " + set.Place + ": ", "The weather in " + set.Place + ": "}.in(l))
	} else {
		sb.WriteString(tr{"Das Wetter: ", "The weather: "}.in(l))
	}
	sb.WriteString(tr{"zurzeit " + deg(r.Current.Temp) + " Grad", "currently " + deg(r.Current.Temp) + " degrees"}.in(l))
	if w := weatherText(r.Current.Code, l); w != "" {
		sb.WriteString(tr{" und ", " and "}.in(l) + w)
	}
	sb.WriteString(". ")
	sb.WriteString(tr{"Heute " + deg(r.Daily.Min[0]) + " bis " + deg(r.Daily.Max[0]) + " Grad", "Today " + deg(r.Daily.Min[0]) + " to " + deg(r.Daily.Max[0]) + " degrees"}.in(l))
	if len(r.Daily.Code) > 0 && r.Daily.Code[0] != r.Current.Code {
		if w := weatherText(r.Daily.Code[0], l); w != "" {
			sb.WriteString(", " + w)
		}
	}
	if len(r.Daily.Rain) > 0 && r.Daily.Rain[0] != nil {
		if p := *r.Daily.Rain[0]; p >= 20 {
			sb.WriteString(tr{", Regenwahrscheinlichkeit " + strconv.Itoa(p) + " Prozent", ", " + strconv.Itoa(p) + " percent chance of rain"}.in(l))
		}
	}
	sb.WriteString(".")
	if r.Current.Wind >= 40 {
		sb.WriteString(tr{" Es ist windig.", " It is windy."}.in(l))
	}
	return sb.String(), nil
}

func (b *briefing) warnings(ctx context.Context, set BriefingSettings, at time.Time) (string, error) {
	if set.Lat == 0 && set.Lon == 0 {
		return "", errText("kein Ort eingestellt", "no location set")
	}
	var r struct {
		Alerts []struct {
			HeadlineDE string    `json:"headline_de"`
			HeadlineEN string    `json:"headline_en"`
			EventDE    string    `json:"event_de"`
			EventEN    string    `json:"event_en"`
			Severity   string    `json:"severity"`
			Expires    time.Time `json:"expires"`
		} `json:"alerts"`
	}
	u := fmt.Sprintf("%s/alerts?lat=%.4f&lon=%.4f", b.base["brightsky"], set.Lat, set.Lon)
	if err := b.getJSON(ctx, u, &r); err != nil {
		return "", err
	}
	var parts []string
	seen := map[string]bool{}
	for _, al := range r.Alerts {
		if al.Severity == "minor" { // Hinweise auf leichte Wetterlagen nicht vorlesen
			continue
		}
		h := tr{al.HeadlineDE, al.HeadlineEN}.in(set.Lang)
		if h == "" {
			h = tr{"Warnung vor " + strings.ToLower(al.EventDE), "Warning of " + strings.ToLower(al.EventEN)}.in(set.Lang)
		}
		if seen[h] {
			continue
		}
		seen[h] = true
		if !al.Expires.IsZero() {
			h += tr{" bis ", " until "}.in(set.Lang) + sayTime(al.Expires.In(at.Location()), set.Lang)
		}
		parts = append(parts, h)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return tr{"Achtung: ", "Attention: "}.in(set.Lang) + strings.Join(parts, ". ") + ".", nil
}

// ---- Pollenflug (DWD) ----

type pollenRegion struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type dwdPollen struct {
	Content []struct {
		RegionID   int    `json:"region_id"`
		RegionName string `json:"region_name"`
		PartID     int    `json:"partregion_id"`
		PartName   string `json:"partregion_name"`
		Pollen     map[string]struct {
			Today    string `json:"today"`
			Tomorrow string `json:"tomorrow"`
		} `json:"Pollen"`
	} `json:"content"`
}

func (b *briefing) pollenData(ctx context.Context) (dwdPollen, error) {
	var d dwdPollen
	err := b.getJSON(ctx, b.base["dwd"]+"/climate_environment/health/alerts/s31fg.json", &d)
	return d, err
}

// PollenRegions: Auswahlliste für die Oberfläche.
func (b *briefing) PollenRegions() ([]pollenRegion, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	d, err := b.pollenData(ctx)
	if err != nil {
		return nil, err
	}
	out := []pollenRegion{}
	for _, c := range d.Content {
		id, name := c.PartID, c.RegionName+" – "+c.PartName
		if c.PartID <= 0 {
			id, name = c.RegionID, c.RegionName
		}
		out = append(out, pollenRegion{id, name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

var pollenLevels = map[string]tr{
	"1": {"gering", "low"}, "1-2": {"gering bis mittel", "low to moderate"},
	"2": {"mittel", "moderate"}, "2-3": {"mittel bis hoch", "moderate to high"}, "3": {"hoch", "high"},
}
var pollenNames = map[string]tr{
	"Hasel": {"Hasel", "hazel"}, "Erle": {"Erle", "alder"}, "Esche": {"Esche", "ash"}, "Birke": {"Birke", "birch"},
	"Graeser": {"Gräser", "grass"}, "Roggen": {"Roggen", "rye"}, "Beifuss": {"Beifuß", "mugwort"}, "Ambrosia": {"Ambrosia", "ragweed"},
}

func (b *briefing) pollen(ctx context.Context, it BriefItem, lang string) (string, error) {
	if it.Region == 0 {
		return "", errText("keine Pollen-Region gewählt", "no pollen region selected")
	}
	d, err := b.pollenData(ctx)
	if err != nil {
		return "", err
	}
	for _, c := range d.Content {
		if c.PartID != it.Region && !(c.PartID <= 0 && c.RegionID == it.Region) {
			continue
		}
		var names []string
		for k := range c.Pollen {
			names = append(names, k)
		}
		sort.Strings(names)
		var parts []string
		for _, k := range names {
			if lv, ok := pollenLevels[c.Pollen[k].Today]; ok { // "0" und "0-1" nicht erwähnen
				n := pollenNames[k].in(lang)
				if n == "" {
					n = k
				}
				parts = append(parts, n+" "+lv.in(lang))
			}
		}
		if len(parts) == 0 {
			return "", nil
		}
		return tr{"Pollenflug heute: ", "Pollen today: "}.in(lang) + strings.Join(parts, ", ") + ".", nil
	}
	return "", errText("Pollen-Region %d nicht gefunden", "pollen region %d not found", it.Region)
}

// ---- Kalender ----

func (b *briefing) calendar(ctx context.Context, it BriefItem, at time.Time, lang string) (string, error) {
	evs, err := b.loadCalendar(ctx, it.URL, at.Location())
	if errors.Is(err, errCalURL) {
		return "", errText("Kalender %q: keine Adresse", "calendar %q: no address", it.Name)
	}
	if err != nil {
		return "", err
	}
	day := at.AddDate(0, 0, clamp(it.Days, 0, briefMaxDays))
	list := eventsOn(evs, day, at.Location())
	if it.Days == 0 { // heute: was schon vorbei ist, nicht mehr
		var keep []calEvent
		for _, e := range list {
			if e.AllDay || e.End.After(at) {
				keep = append(keep, e)
			}
		}
		list = keep
	}
	if len(list) == 0 {
		return "", nil // nichts vorzulesen
	}
	when := tr{"Heute", "Today"}
	switch it.Days {
	case 0:
	case 1:
		when = tr{"Morgen", "Tomorrow"}
	default:
		when = tr{"Am " + sayDate(day, "de"), "On " + sayDate(day, "en")}
	}
	label := ""
	if it.Name != "" {
		label = it.Name + ". "
	}
	var parts []string
	for _, e := range list {
		if len(parts) == 6 {
			parts = append(parts, tr{fmt.Sprintf("und %d weitere", len(list)-6), fmt.Sprintf("and %d more", len(list)-6)}.in(lang))
			break
		}
		if e.AllDay {
			parts = append(parts, e.Summary)
		} else {
			parts = append(parts, tr{"um ", "at "}.in(lang)+sayTime(e.Start, lang)+" "+e.Summary)
		}
	}
	return label + when.in(lang) + ": " + strings.Join(parts, ", ") + ".", nil
}

// ---- Podcast (RSS) ----

func (b *briefing) podcast(ctx context.Context, it BriefItem) (string, error) {
	body, err := b.get(ctx, it.URL, nil)
	if err != nil {
		return "", err
	}
	var rss struct {
		Items []struct {
			PubDate   string `xml:"pubDate"`
			Enclosure struct {
				URL string `xml:"url,attr"`
			} `xml:"enclosure"`
		} `xml:"channel>item"`
	}
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false
	if err := dec.Decode(&rss); err != nil {
		return "", errText("Podcast: %v", "podcast: %v", err)
	}
	best, bestT := "", time.Time{}
	for _, item := range rss.Items {
		u := item.Enclosure.URL
		if u == "" {
			continue
		}
		t, _ := parseRSSDate(item.PubDate)
		if best == "" || t.After(bestT) {
			best, bestT = u, t
		}
	}
	if best == "" {
		return "", errText("Podcast ohne Folge", "podcast without an episode")
	}
	// BBC liefert http-Adressen, die auch über https gehen
	if strings.HasPrefix(best, "http://open.live.bbc.co.uk/") {
		best = "https://" + strings.TrimPrefix(strings.Replace(best, "/proto/http/", "/proto/https/", 1), "http://")
	}
	return best, nil
}

func parseRSSDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, f := range []string{time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", time.RFC3339} {
		if t, err := time.Parse(f, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errText("Datum %q", "date %q", s)
}

// Geocode: Ortssuche für die Oberfläche (Open-Meteo).
type geoPlace struct {
	Name    string  `json:"name"`
	Admin   string  `json:"admin"`
	Country string  `json:"country"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
}

func (b *briefing) Geocode(q, lang string) ([]geoPlace, error) {
	q = strings.TrimSpace(q)
	if len([]rune(q)) < 2 {
		return nil, errText("mindestens 2 Zeichen", "at least 2 characters")
	}
	if lang != "en" {
		lang = "de"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var r struct {
		Results []struct {
			Name    string  `json:"name"`
			Admin1  string  `json:"admin1"`
			Country string  `json:"country"`
			Lat     float64 `json:"latitude"`
			Lon     float64 `json:"longitude"`
		} `json:"results"`
	}
	u := b.base["geo"] + "/v1/search?" + url.Values{"name": {q}, "count": {"8"}, "language": {lang}, "format": {"json"}}.Encode()
	if err := b.getJSON(ctx, u, &r); err != nil {
		return nil, err
	}
	out := []geoPlace{}
	for _, x := range r.Results {
		out = append(out, geoPlace{x.Name, x.Admin1, x.Country, x.Lat, x.Lon})
	}
	return out, nil
}

// fetchAll holt alle Abschnitte gleichzeitig, je höchstens 8 s; Reihenfolge wie items.
func (b *briefing) fetchAll(items []BriefItem, set BriefingSettings, ha HASettings, at time.Time) []briefSegment {
	segs := make([]briefSegment, len(items))
	var wg sync.WaitGroup
	for i, it := range items {
		wg.Add(1)
		go func(i int, it BriefItem) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			segs[i] = b.fetchItem(ctx, it, set, ha, at)
		}(i, it)
	}
	wg.Wait()
	return segs
}

// fetchItem holt den Abschnitt einer Quelle; ein Fehler steht im Abschnitt und im Log.
func (b *briefing) fetchItem(ctx context.Context, it BriefItem, set BriefingSettings, ha HASettings, at time.Time) briefSegment {
	seg := briefSegment{Type: it.Type}
	var err error
	switch it.Type {
	case "greeting":
		seg.Text = b.greeting(at, set.Lang)
	case "weather":
		seg.Text, err = b.weather(ctx, set)
	case "warnings":
		seg.Text, err = b.warnings(ctx, set, at)
	case "pollen":
		seg.Text, err = b.pollen(ctx, it, set.Lang)
	case "calendar":
		seg.Text, err = b.calendar(ctx, it, at, set.Lang)
	case "podcast":
		seg.Audio, err = b.podcast(ctx, it)
	case "ha":
		seg.Text, err = newHA(b.client, ha).template(ctx, it.Text)
	case "text":
		seg.Text = strings.TrimSpace(it.Text)
	}
	if err != nil {
		seg.Error = relang(err).Error()
		log.Printf("Briefing %s: %v", it.Type, err)
	}
	return seg
}
