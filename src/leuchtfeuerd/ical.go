package main

import (
	"bufio"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Kalender (iCalendar, RFC 5545) für das Briefing: Termine eines Tages aus einer ICS-Adresse (Google "Privatadresse
// im iCal-Format", Nextcloud, Outlook, Abfallkalender der Stadt ...). Unterstützt: ganztägige und zeitgebundene
// Termine, TZID (IANA und die üblichen Windows-Namen), Wiederholungen (RRULE: FREQ DAILY/WEEKLY/MONTHLY/YEARLY,
// INTERVAL, COUNT, UNTIL, BYDAY, BYMONTHDAY, BYMONTH), Ausnahmen (EXDATE), geänderte Einzeltermine (RECURRENCE-ID)
// und abgesagte Termine (STATUS:CANCELLED).

type calEvent struct {
	Summary string
	Start   time.Time
	End     time.Time
	AllDay  bool
}

type icsEvent struct {
	uid, summary, status string
	start, end           time.Time
	dur                  time.Duration
	allDay               bool
	rrule                map[string]string
	exdates              map[int64]bool
	recurID              time.Time
	hasRecur             bool
}

// Windows-Zeitzonen (Outlook/Exchange) -> IANA, die häufigsten.
var windowsTZ = map[string]string{
	"W. Europe Standard Time": "Europe/Berlin", "Central Europe Standard Time": "Europe/Budapest",
	"Romance Standard Time": "Europe/Paris", "Central European Standard Time": "Europe/Warsaw",
	"GMT Standard Time": "Europe/London", "UTC": "UTC", "Eastern Standard Time": "America/New_York",
	"Pacific Standard Time": "America/Los_Angeles", "Central Standard Time": "America/Chicago",
}

func icsLocation(tzid string, def *time.Location) *time.Location {
	tzid = strings.Trim(tzid, `"`)
	if tzid == "" {
		return def
	}
	if w, ok := windowsTZ[tzid]; ok {
		tzid = w
	}
	if l, err := time.LoadLocation(tzid); err == nil {
		return l
	}
	// "/mozilla.org/20050126_1/Europe/Berlin" und Ähnliches
	if i := strings.Index(tzid, "/"); i >= 0 {
		for p := tzid; strings.Contains(p, "/"); p = p[strings.Index(p, "/")+1:] {
			if l, err := time.LoadLocation(p); err == nil {
				return l
			}
		}
	}
	return def
}

// icsTime liest DTSTART/DTEND/EXDATE/RECURRENCE-ID: "20261001T090000Z", "...T090000" (TZID oder lokal), "20261001".
func icsTime(params map[string]string, v string, def *time.Location) (time.Time, bool, error) {
	v = strings.TrimSpace(v)
	if params["VALUE"] == "DATE" || len(v) == 8 {
		t, err := time.ParseInLocation("20060102", v, def)
		return t, true, err
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.Parse("20060102T150405Z", v)
		return t, false, err
	}
	t, err := time.ParseInLocation("20060102T150405", v, icsLocation(params["TZID"], def))
	return t, false, err
}

func icsUnescape(s string) string {
	r := strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`)
	return strings.TrimSpace(r.Replace(s))
}

// parseICSDuration: "PT1H30M", "P1D", "-PT15M" ...
func parseICSDuration(s string) time.Duration {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimLeft(s, "+-")
	s = strings.TrimPrefix(s, "P")
	var d time.Duration
	num := ""
	inTime := false
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			num += string(c)
		case c == 'T':
			inTime = true
		default:
			n, _ := strconv.Atoi(num)
			num = ""
			switch {
			case c == 'W':
				d += time.Duration(n) * 7 * 24 * time.Hour
			case c == 'D':
				d += time.Duration(n) * 24 * time.Hour
			case c == 'H' && inTime:
				d += time.Duration(n) * time.Hour
			case c == 'M' && inTime:
				d += time.Duration(n) * time.Minute
			case c == 'S' && inTime:
				d += time.Duration(n) * time.Second
			}
		}
	}
	if neg {
		d = -d
	}
	return d
}

// unfoldICS: Zeilen entfalten (Folgezeilen beginnen mit Leerzeichen/Tab).
func unfoldICS(data string) []string {
	var lines []string
	var cur strings.Builder // laufende Zeile; Anhängen statt += (sonst quadratisch)
	started := false
	sc := bufio.NewScanner(strings.NewReader(data))
	sc.Buffer(make([]byte, 256<<10), 1<<20)
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), "\r")
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && started {
			cur.WriteString(l[1:])
			continue
		}
		if started {
			lines = append(lines, cur.String())
		}
		cur.Reset()
		cur.WriteString(l)
		started = true
	}
	if started {
		lines = append(lines, cur.String())
	}
	return lines
}

// parseICS liest alle VEVENTs.
func parseICS(data string, def *time.Location) ([]icsEvent, error) {
	lines := unfoldICS(data)
	if !strings.Contains(data, "BEGIN:VCALENDAR") {
		return nil, errText("kein iCalendar (BEGIN:VCALENDAR fehlt)", "not an iCalendar (BEGIN:VCALENDAR missing)")
	}
	var out []icsEvent
	var ev *icsEvent
	depth := 0 // VALARM u. Ä. in VEVENT überspringen
	for _, l := range lines {
		key, val, params := icsLine(l)
		switch {
		case key == "BEGIN" && val == "VEVENT":
			ev = &icsEvent{exdates: map[int64]bool{}}
			depth = 0
			continue
		case key == "BEGIN" && ev != nil:
			depth++
			continue
		case key == "END" && val == "VEVENT" && ev != nil:
			if !ev.start.IsZero() {
				out = append(out, *ev)
			}
			ev = nil
			continue
		case key == "END" && ev != nil:
			depth--
			continue
		}
		if ev == nil || depth > 0 {
			continue
		}
		ev.setProp(key, val, params, def)
	}
	return out, nil
}

// icsLine zerlegt "NAME;P=x:Wert"; Name und Namen der Parameter in Großbuchstaben. Ohne ":" bleibt key leer (passt
// auf nichts).
func icsLine(l string) (key, val string, params map[string]string) {
	name, val, ok := strings.Cut(l, ":")
	if !ok {
		return
	}
	parts := strings.Split(name, ";")
	params = map[string]string{}
	for _, p := range parts[1:] {
		if k, v, ok := strings.Cut(p, "="); ok {
			params[strings.ToUpper(k)] = v
		}
	}
	return strings.ToUpper(parts[0]), val, params
}

// parseRRule: "FREQ=WEEKLY;BYDAY=MO" -> {FREQ: WEEKLY, BYDAY: MO}
func parseRRule(val string) map[string]string {
	rule := map[string]string{}
	for _, p := range strings.Split(val, ";") {
		if k, v, ok := strings.Cut(p, "="); ok {
			rule[strings.ToUpper(k)] = strings.ToUpper(v)
		}
	}
	return rule
}

// setProp übernimmt eine Angabe des Termins; Unbekanntes und Unlesbares bleibt weg.
func (ev *icsEvent) setProp(key, val string, params map[string]string, def *time.Location) {
	switch key {
	case "UID":
		ev.uid = val
	case "SUMMARY":
		ev.summary = icsUnescape(val)
	case "STATUS":
		ev.status = strings.ToUpper(val)
	case "DTSTART":
		t, allDay, err := icsTime(params, val, def)
		if err == nil {
			ev.start, ev.allDay = t, allDay
		}
	case "DTEND":
		if t, _, err := icsTime(params, val, def); err == nil {
			ev.end = t
		}
	case "DURATION":
		ev.dur = parseICSDuration(val)
	case "RRULE":
		ev.rrule = parseRRule(val)
	case "EXDATE":
		for _, v := range strings.Split(val, ",") {
			if t, allDay, err := icsTime(params, v, def); err == nil {
				ev.exdates[exKey(t, allDay)] = true
			}
		}
	case "RECURRENCE-ID":
		if t, _, err := icsTime(params, val, def); err == nil {
			ev.recurID, ev.hasRecur = t, true
		}
	}
}

// exKey: Ausnahme vergleichen (ganztägig nur nach Datum).
func exKey(t time.Time, allDay bool) int64 {
	if allDay {
		y, m, d := t.Date()
		return int64(y*10000 + int(m)*100 + d)
	}
	return t.Unix()
}

const maxByDayNum = 53 // Wochen im Jahr
const maxMonthDay = 31
const maxMonth = 12

var icsDays = map[string]time.Weekday{"SU": 0, "MO": 1, "TU": 2, "WE": 3, "TH": 4, "FR": 5, "SA": 6}

// recur: die Wiederholungsregel eines Termins (RRULE) samt Uhrzeit des ersten Termins.
type recur struct {
	freq       string
	interval   int
	byDay      []string
	byMonthDay []int
	byMonth    []int
	start      time.Time
	loc        *time.Location
	h, mi, se  int
}

func newRecur(e icsEvent) *recur {
	r := e.rrule
	c := &recur{freq: r["FREQ"], start: e.start, loc: e.start.Location()}
	c.h, c.mi, c.se = e.start.Clock()
	c.interval, _ = strconv.Atoi(r["INTERVAL"])
	if c.interval < 1 {
		c.interval = 1
	}
	// Zu kurze Einträge ("", "M"), unbekannte Tage und Zähler außerhalb ±53 entfallen; Doppelte nach Bedeutung
	// ("MO" = "0MO" = "+0MO") einmal.
	seen := map[string]bool{}
	for _, bd := range strings.Split(r["BYDAY"], ",") {
		key, ok := byDayKey(bd)
		if ok && !seen[key] {
			seen[key] = true
			c.byDay = append(c.byDay, key)
		}
	}
	c.byMonthDay = atoiList(r["BYMONTHDAY"], -maxMonthDay, maxMonthDay)
	c.byMonth = atoiList(r["BYMONTH"], 1, maxMonth)
	return c
}

// byDayKey: Wochentag mit optionalem Zähler in einer Schreibweise ("+02TU" -> "2TU", "0MO" -> "MO");
// ok false bei unbekanntem Tag oder Zähler außerhalb ±53.
func byDayKey(bd string) (string, bool) {
	if len(bd) < 2 {
		return "", false
	}
	day := bd[len(bd)-2:]
	if _, ok := icsDays[day]; !ok {
		return "", false
	}
	num := bd[:len(bd)-2]
	if num == "" {
		return day, true
	}
	n, err := strconv.Atoi(num)
	if err != nil || n < -maxByDayNum || n > maxByDayNum {
		return "", false
	}
	if n == 0 {
		return day, true
	}
	return strconv.Itoa(n) + day, true
}

// atoiList: "1,-1,x" -> [1 -1]; Ungültiges, 0, Werte außerhalb von lo..hi und Doppelte entfallen.
func atoiList(s string, lo, hi int) []int {
	var out []int
	for _, f := range strings.Split(s, ",") {
		n, err := strconv.Atoi(f)
		if err != nil || n < lo || n > hi || n == 0 || slices.Contains(out, n) {
			continue
		}
		out = append(out, n)
	}
	return out
}

// untilTime: Ende der Wiederholung (UNTIL), Null ohne Angabe.
func untilTime(u string, loc *time.Location) time.Time {
	if u == "" {
		return time.Time{}
	}
	t, _, err := icsTime(map[string]string{}, u, loc)
	if err != nil {
		return time.Time{}
	}
	if len(u) == 8 { // Datum: einschließlich des ganzen Tages
		t = t.Add(24*time.Hour - time.Second)
	}
	return t
}

// at: Tag y-m-d zur Uhrzeit des ersten Termins.
func (c *recur) at(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, c.h, c.mi, c.se, 0, c.loc)
}

// first: Beginn der ersten Periode (Tag, Woche, Monat, Jahr).
func (c *recur) first() time.Time {
	switch c.freq {
	case "MONTHLY":
		return c.at(c.start.Year(), c.start.Month(), 1)
	case "YEARLY":
		return c.at(c.start.Year(), 1, 1)
	}
	return c.start
}

// step: Beginn der nächsten Periode (Tage nach Kalenderdatum, nicht in Stunden: Uhrzeit bleibt).
func (c *recur) step(p time.Time) time.Time {
	switch c.freq {
	case "DAILY":
		return c.at(p.Year(), p.Month(), p.Day()+c.interval)
	case "WEEKLY":
		return c.at(p.Year(), p.Month(), p.Day()+7*c.interval)
	case "MONTHLY":
		return c.at(p.Year(), p.Month()+time.Month(c.interval), 1)
	default:
		return c.at(p.Year()+c.interval, p.Month(), 1)
	}
}

// period: Kandidaten der Periode ab p, sortiert.
func (c *recur) period(p time.Time) []time.Time {
	var out []time.Time
	switch c.freq {
	case "DAILY":
		out = []time.Time{p}
	case "WEEKLY":
		out = c.weekDays(p)
	case "MONTHLY", "YEARLY":
		out = c.monthDays(p)
	default:
		return nil
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	// dasselbe Datum über mehrere Regeln ("1,-31", "MO,1MO") zählt einmal
	return slices.CompactFunc(out, func(a, b time.Time) bool { return a.Equal(b) })
}

// weekDays: die BYDAY-Tage der Woche von p; ohne BYDAY nur p.
func (c *recur) weekDays(p time.Time) []time.Time {
	if len(c.byDay) == 0 {
		return []time.Time{p}
	}
	var out []time.Time
	// Woche ab Montag (WKST=MO, Standard)
	ws := p.AddDate(0, 0, -((int(p.Weekday()) + 6) % 7))
	for i := 0; i < 7; i++ {
		d := ws.AddDate(0, 0, i)
		for _, bd := range c.byDay {
			if wd, ok := icsDays[bd[len(bd)-2:]]; ok && wd == d.Weekday() {
				out = append(out, c.at(d.Year(), d.Month(), d.Day()))
			}
		}
	}
	return out
}

// months: die Monate der Periode p (Jahr: Monat des Starts oder BYMONTH).
func (c *recur) months(p time.Time) []time.Month {
	if c.freq != "YEARLY" {
		return []time.Month{p.Month()}
	}
	if len(c.byMonth) == 0 {
		return []time.Month{c.start.Month()}
	}
	var out []time.Month
	for _, m := range c.byMonth {
		out = append(out, time.Month(m))
	}
	return out
}

// monthDays: die Termine der Monate der Periode p.
func (c *recur) monthDays(p time.Time) []time.Time {
	var out []time.Time
	for _, mo := range c.months(p) {
		days := time.Date(p.Year(), mo+1, 0, 0, 0, 0, 0, c.loc).Day()
		switch {
		case len(c.byMonthDay) > 0:
			out = append(out, c.byMonthDayIn(p.Year(), mo, days)...)
		case len(c.byDay) > 0:
			out = append(out, c.byDayIn(p.Year(), mo, days)...)
		default:
			if d := c.start.Day(); d <= days {
				out = append(out, c.at(p.Year(), mo, d))
			}
		}
	}
	return out
}

// byMonthDayIn: BYMONTHDAY im Monat (negativ: vom Monatsende, -1 = letzter Tag).
func (c *recur) byMonthDayIn(y int, mo time.Month, days int) []time.Time {
	var out []time.Time
	for _, md := range c.byMonthDay {
		if md < 0 {
			md = days + md + 1
		}
		if md >= 1 && md <= days {
			out = append(out, c.at(y, mo, md))
		}
	}
	return out
}

// byDayIn: BYDAY im Monat, auch mit Zähler ("2TU", "-1FR"; ohne = jeder).
func (c *recur) byDayIn(y int, mo time.Month, days int) []time.Time {
	var out []time.Time
	for _, bd := range c.byDay {
		wd, ok := icsDays[bd[len(bd)-2:]]
		if !ok {
			continue
		}
		n, _ := strconv.Atoi(bd[:len(bd)-2]) // 0 = jeder
		var hits []int
		for d := 1; d <= days; d++ {
			if time.Date(y, mo, d, 0, 0, 0, 0, c.loc).Weekday() == wd {
				hits = append(hits, d)
			}
		}
		switch {
		case n == 0:
			for _, d := range hits {
				out = append(out, c.at(y, mo, d))
			}
		case n > 0 && n <= len(hits):
			out = append(out, c.at(y, mo, hits[n-1]))
		case n < 0 && -n <= len(hits):
			out = append(out, c.at(y, mo, hits[len(hits)+n]))
		}
	}
	return out
}

// jumpTo: per Datumsrechnung bis eine Periode vor das Ziel (from - 40 Tage) springen, damit skipTo nur noch
// wenige Schritte geht; p unverändert, wenn kein Sprung nötig ist. Der Sprung bleibt im Raster des Intervalls.
func (c *recur) jumpTo(p, from time.Time) time.Time {
	target := from.AddDate(0, 0, -40)
	switch c.freq {
	case "DAILY":
		return c.jumpDays(p, target, c.interval)
	case "WEEKLY":
		return c.jumpDays(p, target, 7*c.interval)
	case "MONTHLY":
		months := (target.Year()-p.Year())*12 + int(target.Month()-p.Month())
		n := months/c.interval - 1 // eine Periode Reserve
		if n <= 0 {
			return p
		}
		return c.at(p.Year(), p.Month()+time.Month(n*c.interval), 1)
	case "YEARLY":
		n := (target.Year()-p.Year())/c.interval - 1
		if n <= 0 {
			return p
		}
		return c.at(p.Year()+n*c.interval, p.Month(), 1)
	}
	return p
}

// jumpDays: p um ganze Perioden zu je periodDays Tagen bis eine Periode vor target verschieben.
func (c *recur) jumpDays(p, target time.Time, periodDays int) time.Time {
	days := dayNumber(target) - dayNumber(p)
	n := days/periodDays - 1 // eine Periode Reserve: p bleibt sicher vor dem Ziel
	if n <= 0 {
		return p
	}
	return c.at(p.Year(), p.Month(), p.Day()+n*periodDays) // Datum, nicht Zeitpunkt: keine Drift über die Sommerzeit
}

// dayNumber: Tage seit der Epoche nach dem Kalenderdatum von t (Zeitzone von t).
func dayNumber(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// skipTo: Perioden weit vor from überspringen (Termine seit Jahren); nur ohne COUNT.
func (c *recur) skipTo(p, from time.Time) time.Time {
	p = c.jumpTo(p, from)
	for i := 0; i < 200000; i++ {
		next := c.step(p)
		if !next.Before(from.AddDate(0, 0, -40)) {
			break
		}
		p = next
	}
	return p
}

// overlapIn: prüft, ob ein Termin mit Anfang s den Zeitraum [from, to) berührt.
func (e icsEvent) overlapIn(from, to time.Time) func(time.Time) bool {
	dur := e.dur
	if !e.end.IsZero() {
		dur = e.end.Sub(e.start)
	}
	if dur <= 0 && e.allDay {
		dur = 24 * time.Hour
	}
	return func(s time.Time) bool { return s.Before(to) && s.Add(dur).After(from) || s.Equal(from) }
}

// occurrences liefert die Anfangszeiten eines Termins im Zeitraum [from, to).
func (e icsEvent) occurrences(from, to time.Time) []time.Time {
	overlaps := e.overlapIn(from, to)
	if e.rrule == nil {
		if overlaps(e.start) {
			return []time.Time{e.start}
		}
		return nil
	}
	c := newRecur(e)
	count, _ := strconv.Atoi(e.rrule["COUNT"])
	until := untilTime(e.rrule["UNTIL"], c.loc)
	var out []time.Time
	n := 0
	p := c.first()
	if count == 0 {
		p = c.skipTo(p, from)
	}
	for i := 0; i < 5000 && p.Before(to); i++ {
		for _, t := range c.period(p) {
			if t.Before(e.start) {
				continue
			}
			if (!until.IsZero() && t.After(until)) || (count > 0 && n >= count) {
				return out
			}
			n++
			if !e.exdates[exKey(t, e.allDay)] && overlaps(t) {
				out = append(out, t)
			}
		}
		p = c.step(p)
	}
	return out
}

// eventsOn liefert die Termine eines Tages (Zeitzone loc), sortiert: ganztägige zuerst, dann nach Uhrzeit.
func eventsOn(evs []icsEvent, day time.Time, loc *time.Location) []calEvent {
	from := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	to := from.AddDate(0, 0, 1)
	// geänderte Einzeltermine: UID + ursprünglicher Zeitpunkt
	moved := map[string]bool{}
	for _, e := range evs {
		if e.hasRecur {
			moved[e.uid+"|"+fmt.Sprint(e.recurID.Unix())] = true
		}
	}
	var out []calEvent
	for _, e := range evs {
		if e.status == "CANCELLED" && !e.hasRecur {
			continue
		}
		dur := e.dur
		if !e.end.IsZero() {
			dur = e.end.Sub(e.start)
		}
		if e.allDay {
			// ganztägig: Datum in der Zeitzone des Tages (unabhängig von der Zeitzone der Datei)
			for _, t := range e.occurrences(from.AddDate(0, 0, -1), to.AddDate(0, 0, 1)) {
				s := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
				d := dur
				if d <= 0 {
					d = 24 * time.Hour
				}
				if s.Before(to) && s.Add(d).After(from) {
					out = append(out, calEvent{Summary: e.summary, Start: s, End: s.Add(d), AllDay: true})
				}
			}
			continue
		}
		for _, t := range e.occurrences(from, to) {
			if e.rrule != nil && moved[e.uid+"|"+fmt.Sprint(t.Unix())] {
				continue
			}
			if e.hasRecur && e.status == "CANCELLED" {
				continue
			}
			out = append(out, calEvent{Summary: e.summary, Start: t.In(loc), End: t.Add(dur).In(loc)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AllDay != out[j].AllDay {
			return out[i].AllDay
		}
		return out[i].Start.Before(out[j].Start)
	})
	return out
}
