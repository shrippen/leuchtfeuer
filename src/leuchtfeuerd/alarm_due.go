package main

import (
	"log"
	"time"
)

// Wann ein Wecker dran ist. Gerechnet wird mit Zeitpunkten, nicht mit der angezeigten Uhrzeit: Bei der Zeitumstellung
// gibt es eine Uhrzeit nicht oder zweimal, und eine gestellte Uhr kann eine Minute überspringen oder wiederholen.
//
//	vorige Prüfung        Weckzeit        jetzt
//	──────┼──────────────────●─────────────┼──────►   klingelt, höchstens alarmLate verspätet
//
// Settings.Rung merkt sich je Wecker den zuletzt beendeten Weckzeitpunkt. Nach einem Neustart klingelt deshalb nach, was
// verpasst oder unterbrochen wurde, aber nichts, was schon gestoppt ist.

// alarmLate: So lange nach der Weckzeit klingelt ein verpasster Wecker noch (Neustart, Stromausfall, gestellte Uhr).
const alarmLate = 30 * time.Minute

// noon: ein Zeitpunkt am Tag von t, d Tage weiter; mittags stellt niemand die Uhr um.
func noon(t time.Time, d int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+d, 12, 0, 0, 0, t.Location())
}

// clockOn liefert den Zeitpunkt der Uhrzeit hm ("07:30") am Tag von day.
//   - Uhrzeit fällt aus (März, 02:30): der erste Augenblick danach (03:00), damit niemand verschläft.
//   - Uhrzeit kommt doppelt (Oktober): das erste Mal.
func clockOn(day time.Time, hm string) (time.Time, bool) {
	c, err := time.Parse("15:04", hm)
	if err != nil {
		return time.Time{}, false
	}
	t := time.Date(day.Year(), day.Month(), day.Day(), c.Hour(), c.Minute(), 0, 0, day.Location())
	start, end := t.ZoneBounds()

	// Fällt die Uhrzeit aus, weicht Go in die Zone davor oder danach aus (auch auf den Vortag).
	want := time.Date(day.Year(), day.Month(), day.Day(), c.Hour(), c.Minute(), 0, 0, time.UTC)
	got := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC)
	switch {
	case got.After(want):
		return start, true
	case got.Before(want):
		return end, true
	}

	if start.IsZero() {
		return t, true
	}
	_, off := t.Zone()
	_, before := start.Add(-time.Second).Zone()
	if first := t.Add(time.Duration(off-before) * time.Second); first.Before(start) {
		return first, true
	}
	return t, true
}

// nextRing liefert den nächsten Weckzeitpunkt nach now und den Tag, zu dem er gehört (Nullwert: keiner in 2 Wochen).
func (s *scheduler) nextRing(a Alarm, now time.Time) (day, at time.Time) {
	if day, ok := a.onceDay(now.Location()); ok { // auch weiter voraus als zwei Wochen
		if at, ok := a.ringAt(day); ok && at.After(now) && s.ringsOn(a, day) {
			return day, at
		}
		return time.Time{}, time.Time{}
	}
	for d := -1; d < 15; d++ { // ab gestern: kann über Mitternacht verschoben sein
		day = noon(now, d)
		at, ok := a.ringAt(day)
		if ok && at.After(now) && s.ringsOn(a, day) {
			return day, at
		}
	}
	return time.Time{}, time.Time{}
}

// lastRing liefert den Weckzeitpunkt in (from, now] (Nullwert: keiner).
func (s *scheduler) lastRing(a Alarm, from, now time.Time) time.Time {
	for d := 1; d >= -1; d-- { // gestern: kurz nach Mitternacht; morgen: vorgezogen
		day := noon(now, d)
		at, ok := a.ringAt(day)
		if ok && at.After(from) && !at.After(now) && s.ringsOn(a, day) {
			return at
		}
	}
	return time.Time{}
}

// checkedUntil: Bis hierhin sind Weckzeiten schon geprüft. Beim ersten Start mit dieser Fassung ist unbekannt, was schon
// geklingelt hat; dann zählt wie nach einer zurückgestellten Uhr nur die laufende Minute.
func (s *scheduler) checkedUntil(now time.Time, set Settings) time.Time {
	s.mu.Lock()
	last := s.lastTick
	s.lastTick = now
	if s.firstTick.IsZero() {
		s.firstTick = now
	}
	s.clockSure = s.clockSure || last.After(now) || now.Sub(s.firstTick) >= alarmLate
	s.mu.Unlock()

	if set.Rung == nil {
		logSave("Wecker", s.app.st.Update(func(st *Settings) { st.Rung = map[string]time.Time{} }))
	}
	if last.After(now) || (last.IsZero() && set.Rung == nil) {
		return now.Truncate(time.Minute).Add(-time.Nanosecond)
	}
	if late := now.Add(-alarmLate); last.Before(late) {
		return late
	}
	return last
}

// ringDue lässt jeden fälligen Wecker einmal klingeln.
func (s *scheduler) ringDue(set Settings, now time.Time) {
	from := s.checkedUntil(now, set)
	s.forgetFuture(set, now)
	for _, a := range set.Alarms {
		if !a.Enabled {
			continue
		}
		at := s.lastRing(a, from, now)
		if at.IsZero() || at.Equal(set.Rung[a.ID]) {
			continue
		}

		s.mu.Lock()
		already := s.fired[a.ID].Equal(at)
		s.fired[a.ID] = at
		s.mu.Unlock()
		if !already {
			s.ring(a, at, false)
		}
	}
}

// forgetFuture: Ging die Uhr weit vor, liegt das letzte Klingeln in der Zukunft; zur richtigen Zeit klingelt es wieder.
// Gleich nach dem Start kann es auch die Uhr sein, die noch nachgeht, bis NTP sie stellt: dann abwarten.
func (s *scheduler) forgetFuture(set Settings, now time.Time) {
	limit := now.Add(alarmLate)
	s.mu.Lock()
	if !s.clockSure {
		s.mu.Unlock()
		return
	}
	for id, at := range s.fired {
		if at.After(limit) {
			delete(s.fired, id)
		}
	}
	s.mu.Unlock()

	for id, at := range set.Rung {
		if at.After(limit) {
			log.Printf("Wecker %s: Uhr zurückgestellt, letztes Klingeln vergessen", id)
			delete(set.Rung, id)
			logSave("Wecker", s.app.st.Update(func(st *Settings) { delete(st.Rung, id) }))
		}
	}
}

// markRung hält fest, dass dieser Weckzeitpunkt erledigt ist; Einträge gelöschter Wecker entfallen.
func (s *scheduler) markRung(r *alarmRun) {
	ended := false
	logSave("Wecker", s.app.st.Update(func(st *Settings) {
		rung := map[string]time.Time{}
		for i, a := range st.Alarms {
			if at, ok := st.Rung[a.ID]; ok {
				rung[a.ID] = at
			}
			if a.ID != r.ID {
				continue
			}
			rung[a.ID] = r.due
			if at, ok := a.onceAt(r.due.Location()); ok && at.Equal(r.due) {
				st.Alarms[i].Enabled = false // einmalig: erledigt
				ended = true
			}
		}
		st.Rung = rung
	}))
	if ended {
		s.app.emit("settings", nil)
	}
}
