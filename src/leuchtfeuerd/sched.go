package main

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// Wecker und Timer. Zeiten gelten in der eingestellten Zeitzone (das Gerät selbst läuft auf Pacific Time).

type alarmRun struct {
	Alarm
	Started   time.Time
	due       time.Time // Weckzeitpunkt, zu dem dieses Klingeln gehört (alarm_due.go)
	Ringing   bool
	SnoozedTo time.Time
	prevVol   int
	rampStop  chan struct{}
	stream    bool      // spielt einen Stream (Sender oder Adresse)
	streamAt  time.Time // Start des Streams
	fallback  bool      // klingelt mit dem Ersatzton
	tone      bool      // spielt den Signalton
	reason    string    // warum (reasonStationGone ...)
}

// Wecker-Ersatz: Startet der Stream nicht binnen alarmStreamWait oder endet er, bevor der Wecker gestoppt wurde
// (WLAN weg, Sender tot, Datei zu Ende), klingelt der eingebaute Weckton weiter.
const alarmStreamWait = 15 * time.Second

type scheduler struct {
	app       *app
	mu        sync.Mutex
	fired     map[string]time.Time // Wecker-ID -> Weckzeitpunkt der letzten Auslösung
	lastTick  time.Time            // vorige Prüfung (alarm_due.go)
	firstTick time.Time            // erste Prüfung seit dem Start
	clockSure bool                 // Uhr lief lange genug oder wurde schon zurückgestellt (forgetFuture)
	run       *alarmRun
	tdone     map[string]bool
	tlocal    *time.Location

	// Schlummertimer: zu diesem Zeitpunkt leiser werden und alles anhalten
	sleepEnd  time.Time
	sleepBusy bool
}

func newScheduler(a *app) *scheduler {
	return &scheduler{app: a, fired: map[string]time.Time{}, tdone: map[string]bool{}}
}

func (s *scheduler) location() *time.Location {
	tz := s.app.st.Snapshot().Timezone
	if s.tlocal != nil && s.tlocal.String() == tz {
		return s.tlocal
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		log.Printf("Zeitzone %q unbekannt (%v), nehme UTC", tz, err)
		loc = time.UTC
	}
	s.tlocal = loc
	return loc
}

func (s *scheduler) Now() time.Time { return s.app.clock().In(s.location()) }

func dayMatch(days []int, wd time.Weekday) bool {
	if len(days) == 0 {
		return true
	}
	for _, d := range days {
		if d == int(wd) {
			return true
		}
	}
	return false
}

func (s *scheduler) Run() {
	t := time.NewTicker(time.Second)
	for range t.C {
		s.tick()
	}
}

func (s *scheduler) tick() {
	now := s.Now()
	set := s.app.st.Snapshot()
	s.mu.Lock()
	run := s.run
	s.mu.Unlock()

	if run != nil {
		s.checkAlarmStream(run)
		s.checkAlarmTone(run)
		if run.Ringing && run.MaxMins > 0 && s.app.clock().Sub(run.Started) > time.Duration(run.MaxMins)*time.Minute {
			log.Printf("Wecker %q: automatisch gestoppt", run.Name)
			s.StopAlarm()
		} else if !run.Ringing && !run.SnoozedTo.IsZero() && now.After(run.SnoozedTo) {
			s.ring(run.Alarm, run.due, true)
		}
	}
	s.forgetPast(set.Alarms, now)
	s.ringDue(set, now)
	// Schlummertimer
	s.mu.Lock()
	sleepDue := !s.sleepEnd.IsZero() && !s.app.clock().Before(s.sleepEnd) && !s.sleepBusy
	if sleepDue {
		s.sleepBusy = true
	}
	s.mu.Unlock()
	if sleepDue {
		go s.sleepNow()
	}
	// Timer
	for _, tm := range set.Timers {
		if tm.Paused == 0 && !tm.End.After(s.app.clock()) {
			s.fireOnce(tm)
		}
	}
}

// fireOnce lässt jeden Timer höchstens einmal klingeln.
func (s *scheduler) fireOnce(t Timer) {
	s.mu.Lock()
	done := s.tdone[t.ID]
	s.tdone[t.ID] = true
	s.mu.Unlock()
	if !done {
		s.fireTimer(t)
	}
}

func (s *scheduler) ring(a Alarm, due time.Time, resume bool) {
	log.Printf("Wecker %q klingelt", a.Name)
	vol, _, _ := s.app.vol.Get()
	r := &alarmRun{Alarm: a, Started: s.app.clock(), due: due, Ringing: true, prevVol: vol, rampStop: make(chan struct{})}
	s.mu.Lock()
	old := s.run
	if old != nil && old.rampStop != nil {
		close(old.rampStop)
	}
	s.run = r
	s.mu.Unlock()
	if old != nil && old.ID != a.ID { // abgelöst
		s.markRung(old)
	}
	if a.Volume > 0 {
		if a.RampSecs > 0 && !resume {
			go s.ramp(r, a.Volume, a.RampSecs)
		} else {
			s.app.vol.SetVolume(a.Volume)
		}
	}
	s.app.vol.SetMute(false)
	s.app.src.Update("alarm", "playing", map[string]string{"title": a.Name})
	url := ""
	switch {
	case strings.HasPrefix(a.Source, stationRef):
		set := s.app.st.Snapshot()
		if i, ok := set.station(a.Source); ok {
			url = set.Radio[i].URL
			break
		}
		log.Printf("Wecker %q: Sender nicht mehr in der Liste, Weckton", a.Name)
		s.mu.Lock()
		r.reason = reasonStationGone
		s.mu.Unlock()
	case strings.HasPrefix(a.Source, "url:"):
		url = strings.TrimPrefix(a.Source, "url:")
	case a.Source == "briefing":
		if s.app.brief != nil { // das Briefing meldet sein Ende selbst (BriefingDone)
			s.app.brief.StartForAlarm(a.Name)
			url = "-"
		}
	}
	switch url {
	case "-": // Briefing (briefing.go) spielt selbst
	case "":
		s.playTone(r)
	default:
		s.mu.Lock()
		r.stream, r.streamAt = true, s.app.clock()
		s.mu.Unlock()
		s.app.pl.PlayURL("alarm", a.Name, url)
	}
	s.app.led.Animate("alarm", true)
	s.app.emit("alarm", map[string]any{"name": a.Name, "state": "ringing"})
}

// checkAlarmStream: Ersatzton, wenn der Weck-Stream nicht startet oder vorzeitig endet.
func (s *scheduler) checkAlarmStream(r *alarmRun) {
	s.mu.Lock()
	need := r.Ringing && r.stream && !r.fallback && s.run == r
	at := r.streamAt
	s.mu.Unlock()
	if !need {
		return
	}
	kind, _, state, _ := s.app.pl.Info()
	why := ""
	switch {
	case kind != "alarm":
		why = "Stream beendet"
	case kind == "alarm" && state != "playing" && s.app.clock().Sub(at) > alarmStreamWait:
		why = "Stream startet nicht"
	}
	if why == "" {
		return
	}
	s.mu.Lock()
	r.fallback, r.reason = true, reasonStreamFailed
	s.mu.Unlock()
	log.Printf("Wecker %q: %s, Ersatzton", r.Name, why)
	s.playTone(r)
	s.app.emit("alarm", map[string]any{"name": r.Name, "state": "ringing", "fallback": true})
}

func (s *scheduler) playTone(r *alarmRun) {
	s.mu.Lock()
	r.tone = true
	s.mu.Unlock()
	s.app.pl.PlayTone("alarm", r.Name, toneAlarm, true)
}

// checkAlarmTone: Der Signalton beginnt neu, wenn er abbricht, bevor der Wecker gestoppt wurde (Ausgabe gewechselt,
// Bluetooth-Lautsprecher weg). Spielt inzwischen etwas anderes, bleibt es dabei.
func (s *scheduler) checkAlarmTone(r *alarmRun) {
	s.mu.Lock()
	need := r.Ringing && r.tone && s.run == r
	s.mu.Unlock()
	if !need {
		return
	}
	if kind, _, _, _ := s.app.pl.Info(); kind == "" {
		s.playTone(r)
	}
}

// BriefingDone: Das Weck-Briefing ist zu Ende. Mit einem Anschluss-Sender spielt der als Weckton weiter (mit Ersatz),
// sonst ist der Wecker erledigt. Mit einem Grund (nichts gespielt, Sender danach fehlt) klingelt der Weckton.
func (s *scheduler) BriefingDone(why, thenURL string) {
	s.mu.Lock()
	r := s.run
	ok := r != nil && r.Ringing
	s.mu.Unlock()
	if !ok {
		return
	}
	switch {
	case why != "":
		log.Printf("Wecker %q: Briefing: %s, Ersatzton", r.Name, why)
		s.mu.Lock()
		r.fallback, r.reason = true, why
		s.mu.Unlock()
		s.playTone(r)
	case thenURL != "":
		s.mu.Lock()
		r.stream, r.streamAt = true, s.app.clock()
		s.mu.Unlock()
		s.app.pl.PlayURL("alarm", r.Name, thenURL)
	default:
		s.stopAlarmNow()
	}
}

// ramp erhöht die Lautstärke schrittweise bis zum Ziel.
func (s *scheduler) ramp(r *alarmRun, target, secs int) {
	start := 5
	if target < start {
		start = target
	}
	s.app.vol.SetVolume(start)
	steps := target - start
	if steps <= 0 {
		return
	}
	iv := time.Duration(secs) * time.Second / time.Duration(steps)
	if iv < 500*time.Millisecond {
		iv = 500 * time.Millisecond
	}
	t := time.NewTicker(iv)
	defer t.Stop()
	for v := start + 1; v <= target; v++ {
		select {
		case <-r.rampStop:
			return
		case <-t.C:
			s.app.vol.SetVolume(v)
		}
	}
}

func (s *scheduler) endRun(restore bool) *alarmRun {
	s.mu.Lock()
	r := s.run
	s.run = nil
	s.mu.Unlock()
	if r == nil {
		return nil
	}
	s.markRung(r)
	defer s.app.src.Update("alarm", "idle", nil)
	if s.app.brief != nil {
		s.app.brief.Stop()
	}
	if r.rampStop != nil {
		select {
		case <-r.rampStop:
		default:
			close(r.rampStop)
		}
	}
	if k, _, _, _ := s.app.pl.Info(); k == "alarm" {
		s.app.pl.Stop()
	}
	s.app.led.Off()
	if restore && r.Volume > 0 && r.prevVol > 0 {
		s.app.vol.SetVolume(r.prevVol)
	}
	return r
}

// StopAlarm beendet den Wecker; mit "Ausblenden" (FadeOut) wird er vorher über einige Sekunden leiser.
func (s *scheduler) StopAlarm() bool {
	s.mu.Lock()
	r := s.run
	s.mu.Unlock()
	if r != nil && r.Ringing && r.FadeOut > 0 {
		if r.rampStop != nil {
			select {
			case <-r.rampStop:
			default:
				close(r.rampStop)
			}
			r.rampStop = nil
		}
		go func() {
			s.fade(r.FadeOut)
			s.mu.Lock()
			same := s.run == r
			s.mu.Unlock()
			if same {
				s.stopAlarmNow()
			}
		}()
		return true
	}
	return s.stopAlarmNow()
}

// fade senkt die Lautstärke über secs Sekunden auf 0 (ohne sie zu speichern).
func (s *scheduler) fade(secs int) {
	v, _, _ := s.app.vol.Get()
	if v <= 0 || secs <= 0 {
		return
	}
	steps := v
	if steps > 20 {
		steps = 20
	}
	iv := time.Duration(secs) * time.Second / time.Duration(steps)
	for i := 1; i <= steps; i++ {
		time.Sleep(iv)
		s.app.vol.SetVolume(v - v*i/steps)
	}
}

func (s *scheduler) stopAlarmNow() bool {
	r := s.endRun(true)
	if r != nil {
		s.app.emit("alarm", map[string]any{"name": r.Name, "state": "stopped"})
	}
	return r != nil
}

// Snooze stoppt den Ton und lässt den Wecker nach Snooze-Minuten erneut klingeln.
func (s *scheduler) Snooze() bool {
	s.mu.Lock()
	r := s.run
	s.mu.Unlock()
	if r == nil || !r.Ringing {
		return false
	}
	mins := r.Snooze
	if mins <= 0 {
		mins = 9
	}
	s.mu.Lock() // erst den Zustand, dann den Ton: sonst hielte die Prüfung das Ende für einen Abbruch
	r.Ringing = false
	r.fallback = false
	r.tone = false
	r.SnoozedTo = s.Now().Add(time.Duration(mins) * time.Minute)
	s.mu.Unlock()
	if s.app.brief != nil {
		s.app.brief.Stop()
	}
	if k, _, _, _ := s.app.pl.Info(); k == "alarm" {
		s.app.pl.Stop()
	}
	s.app.led.Off()
	s.app.src.Update("alarm", "idle", nil)
	s.app.emit("alarm", map[string]any{"name": r.Name, "state": "snoozed"})
	return true
}

type alarmState struct {
	Active  bool      `json:"active"`
	Name    string    `json:"name"`
	State   string    `json:"state"` // ringing | snoozed | idle
	SnoozeT time.Time `json:"snoozeUntil,omitempty"`
	Reason  string    `json:"reason,omitempty"` // warum der Weckton statt des gewählten Tons klingelt
}

func (s *scheduler) State() alarmState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return alarmState{State: "idle"}
	}
	st := "ringing"
	if !s.run.Ringing {
		st = "snoozed"
	}
	return alarmState{Active: true, Name: s.run.Name, State: st, SnoozeT: s.run.SnoozedTo, Reason: s.run.reason}
}

// ringsOn: klingelt der Wecker am Tag von t (Wochentag, einmal aussetzen, Feiertage)?
func (s *scheduler) ringsOn(a Alarm, t time.Time) bool {
	if !dayMatch(a.Days, t.Weekday()) {
		return false
	}
	if a.SkipDate != "" && a.SkipDate == t.Format("2006-01-02") {
		return false
	}
	if a.SkipHolidays && holidayName(s.app.st.Snapshot().Holidays, t) != "" {
		return false
	}
	return true
}

// nextOccurrence liefert den nächsten Weckzeitpunkt eines Weckers nach now (Nullwert: keiner in 2 Wochen).
func (s *scheduler) nextOccurrence(a Alarm, now time.Time) time.Time {
	_, at := s.nextRing(a, now)
	return at
}

// NextAlarm liefert den nächsten Weckzeitpunkt und den Wecker (Nullwert, wenn keiner aktiv ist).
func (s *scheduler) NextAlarm() (time.Time, Alarm) {
	now := s.Now()
	var best time.Time
	var next Alarm
	for _, a := range s.app.st.Snapshot().Alarms {
		if !a.Enabled {
			continue
		}
		if t := s.nextOccurrence(a, now); !t.IsZero() && (best.IsZero() || t.Before(best)) {
			best, next = t, a
		}
	}
	return best, next
}

// SkipNext lässt den nächsten Termin eines Weckers einmal ausfallen (oder hebt das wieder auf).
func (s *scheduler) SkipNext(id string, skip bool) (string, error) {
	now := s.Now()
	var day string
	err := s.app.st.Update(func(st *Settings) {
		for i := range st.Alarms {
			if st.Alarms[i].ID != id {
				continue
			}
			if !skip {
				st.Alarms[i].SkipDate = ""
				return
			}
			a := st.Alarms[i]
			a.SkipDate = ""
			if t, _ := s.nextRing(a, now); !t.IsZero() {
				day = t.Format("2006-01-02")
				st.Alarms[i].SkipDate = day
			}
		}
	})
	if err == nil && skip && day == "" {
		return "", errText("kein nächster Termin", "no next occurrence")
	}
	s.app.emit("settings", nil)
	return day, err
}

// SunriseProgress: läuft gerade ein Lichtwecker? p = 0 ... 1 bis zur Weckzeit.
func (s *scheduler) SunriseProgress() (float64, bool) {
	now := s.Now()
	s.mu.Lock()
	ringing := s.run != nil
	s.mu.Unlock()
	if ringing {
		return 0, false
	}
	best, ok := 0.0, false
	for _, a := range s.app.st.Snapshot().Alarms {
		if !a.Enabled || a.Sunrise <= 0 {
			continue
		}
		t := s.nextOccurrence(a, now.Add(-time.Second))
		if t.IsZero() {
			continue
		}
		win := time.Duration(a.Sunrise) * time.Minute
		if left := t.Sub(now); left >= 0 && left <= win {
			p := 1 - float64(left)/float64(win)
			if !ok || p > best {
				best, ok = p, true
			}
		}
	}
	return best, ok
}

// ---- Schlummertimer ----

// Grenzen für jeden Weg (Weboberfläche, MQTT, Tasten).
const (
	maxSleepMins = 600
	maxTimerSecs = 24 * 3600
	maxTimers    = 50  // der Port des Sprachassistenten hat keine Anmeldung
	maxTimerText = 100 // Zeichen je Name und Kennung, aus demselben Grund
)

// SetSleep startet den Schlummertimer (Minuten, höchstens maxSleepMins; 0 = aus).
func (s *scheduler) SetSleep(mins int) {
	mins = min(mins, maxSleepMins)
	s.mu.Lock()
	if mins <= 0 {
		s.sleepEnd = time.Time{}
	} else {
		s.sleepEnd = s.app.clock().Add(time.Duration(mins) * time.Minute)
	}
	s.mu.Unlock()
	s.app.emit("sleep", nil)
}

// SleepRemaining: Sekunden bis zum Schlummer-Ende (0 = aus).
func (s *scheduler) SleepRemaining() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sleepEnd.IsZero() {
		return 0
	}
	r := int(s.sleepEnd.Sub(s.app.clock()).Seconds())
	if r < 1 {
		r = 1
	}
	return r
}

// sleepNow: 30 s ausblenden, alles anhalten, alte Lautstärke wiederherstellen (für das nächste Mal).
func (s *scheduler) sleepNow() {
	log.Printf("Schlummertimer abgelaufen: ausblenden und anhalten")
	v, _, _ := s.app.vol.Get()
	s.fade(30)
	s.app.src.StopAll()
	time.Sleep(time.Second)
	if v > 0 {
		s.app.vol.SetVolume(v)
	}
	s.mu.Lock()
	s.sleepEnd, s.sleepBusy = time.Time{}, false
	s.mu.Unlock()
	s.app.emit("sleep", nil)
}

// ---- Timer ----

func newID() string { return fmt.Sprintf("%x", time.Now().UnixNano()&0xffffffffff) }

func errTimerSecs() error {
	return errText("Dauer 1 s bis %d h", "duration 1 s to %d h", maxTimerSecs/3600)
}

// AddTimer startet einen Timer (1 s bis maxTimerSecs).
func (s *scheduler) AddTimer(name string, secs int) error {
	return s.addTimer(Timer{Name: name, Total: secs})
}

// addTimer prüft die Dauer (t.Total), ergänzt Id, Ende und Namen und speichert.
func (s *scheduler) addTimer(t Timer) error {
	if t.Total < 1 || t.Total > maxTimerSecs {
		return errTimerSecs()
	}
	if len(s.app.st.Snapshot().Timers) >= maxTimers {
		return errText("höchstens %d Timer", "at most %d timers", maxTimers)
	}
	if n := []rune(t.Name); len(n) > maxTimerText {
		t.Name = string(n[:maxTimerText])
	}
	if t.Name == "" {
		t.Name = fmt.Sprintf("%d:%02d", t.Total/60, t.Total%60)
	}
	t.ID, t.End = newID(), s.app.clock().Add(time.Duration(t.Total)*time.Second)
	logSave("Timer", s.app.st.Update(func(st *Settings) { st.Timers = append(st.Timers, t) }))
	s.app.emit("timer", map[string]any{"name": t.Name, "state": "started"})
	return nil
}

// dropExpired: beim Start abgelaufene Timer verwerfen, damit sie nicht nachklingeln; angehaltene bleiben.
func (s *scheduler) dropExpired() {
	logSave("Timer", s.app.st.Update(func(st *Settings) {
		var keep []Timer
		for _, t := range st.Timers {
			if t.Paused > 0 || t.End.After(s.app.clock()) {
				keep = append(keep, t)
			}
		}
		st.Timers = keep
	}))
}

func (s *scheduler) CancelTimer(id string) {
	logSave("Timer", s.app.st.Update(func(st *Settings) {
		var keep []Timer
		for _, t := range st.Timers {
			if t.ID != id && id != "*" {
				keep = append(keep, t)
			}
		}
		st.Timers = keep
	}))
	if k, _, _, _ := s.app.pl.Info(); k == "timer" {
		s.app.pl.Stop()
		s.app.led.Off()
	}
}

func (s *scheduler) fireTimer(t Timer) {
	log.Printf("Timer %q abgelaufen", t.Name)
	s.app.pl.PlayTone("timer", t.Name, toneTimer, true)
	s.app.led.Animate("timer", true)
	s.app.emit("timer", map[string]any{"name": t.Name, "state": "finished"})
	// Ton nach 60 s von selbst beenden; Timer aus der Liste nehmen
	go func() {
		time.Sleep(60 * time.Second)
		if k, n, _, _ := s.app.pl.Info(); k == "timer" && n == t.Name {
			s.app.pl.Stop()
			s.app.led.Off()
		}
	}()
	logSave("Timer", s.app.st.Update(func(st *Settings) {
		var keep []Timer
		for _, x := range st.Timers {
			if x.ID != t.ID {
				keep = append(keep, x)
			}
		}
		st.Timers = keep
	}))
}

// DismissTimer beendet einen klingelnden Timer.
func (s *scheduler) DismissTimer() bool {
	if k, _, _, _ := s.app.pl.Info(); k == "timer" {
		s.app.pl.Stop()
		s.app.led.Off()
		return true
	}
	return false
}

// checkAlarms vergibt fehlende Ids und hält Werte in Grenzen; ein ungültiges Aussetz-Datum entfällt.
func checkAlarms(list *[]Alarm) error {
	v := *list
	for i := range v {
		if v[i].ID == "" {
			v[i].ID = newID()
		}
		if _, err := time.Parse("15:04", v[i].Time); err != nil {
			return errText("Wecker %d: Uhrzeit HH:MM nötig", "alarm %d: time HH:MM needed", i+1)
		}
		v[i].Volume = clamp(v[i].Volume, 0, 100)
		v[i].RampSecs = clamp(v[i].RampSecs, 0, 1800)
		v[i].Snooze = clamp(v[i].Snooze, 0, 60)
		v[i].MaxMins = clamp(v[i].MaxMins, 0, 240)
		v[i].Sunrise = clamp(v[i].Sunrise, 0, 60)
		v[i].FadeOut = clamp(v[i].FadeOut, 0, 120)
		if v[i].SkipDate != "" {
			if _, err := time.Parse("2006-01-02", v[i].SkipDate); err != nil {
				v[i].SkipDate = ""
			}
		}
		if v[i].Move != nil && !v[i].Move.valid() {
			v[i].Move = nil
		}
		if u, ok := strings.CutPrefix(v[i].Source, "url:"); ok && !isHTTPURL(u) {
			return errText("Wecker %d: Adresse muss mit http:// oder https:// beginnen", "alarm %d: address must start with http:// or https://", i+1)
		}
	}
	return nil
}
