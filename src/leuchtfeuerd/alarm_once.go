package main

import (
	"log"
	"time"
)

// Einmaliger Wecker (Alarm.OnDate): klingelt nur an seinem Tag und schaltet sich dann selbst ab. Ein Feiertag hält ihn
// nicht auf, der Tag ist ausdrücklich gewählt.
//
//	an ──► klingelt ──► gestoppt ──► aus
//	 └───► verpasst, länger als alarmLate ──► aus

// onceDay liefert den Tag eines einmaligen Weckers.
func (a Alarm) onceDay(loc *time.Location) (time.Time, bool) {
	d, err := time.ParseInLocation(dayFormat, a.OnDate, loc)
	return noon(d, 0), err == nil
}

// onceAt liefert den Weckzeitpunkt eines einmaligen Weckers, auch wenn er verschoben ist.
func (a Alarm) onceAt(loc *time.Location) (time.Time, bool) {
	day, ok := a.onceDay(loc)
	if !ok {
		return time.Time{}, false
	}
	return a.ringAt(day)
}

// oncePast: Der einmalige Wecker klingelt nicht mehr, auch nicht verspätet.
func (s *scheduler) oncePast(a Alarm, now time.Time) bool {
	at, ok := a.onceAt(now.Location())
	if !ok || !a.Enabled || !at.Before(now.Add(-alarmLate)) {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run == nil || s.run.ID != a.ID // klingelt oder schlummert noch
}

// endOnce schaltet die einmaligen Wecker ab, die verpasst sind. Kurz nach dem Start kann die Uhr noch falsch gehen, bis
// NTP sie stellt: dann abwarten.
func (s *scheduler) endOnce(list []Alarm, now time.Time) {
	s.mu.Lock()
	sure := s.clockSure
	s.mu.Unlock()
	if !sure {
		return
	}

	for _, a := range list {
		if !s.oncePast(a, now) {
			continue
		}
		log.Printf("Wecker %q: einmalig, vorbei", a.Name)
		logSave("Wecker", s.app.st.Update(func(st *Settings) {
			for i := range st.Alarms {
				if st.Alarms[i].ID == a.ID && st.Alarms[i].OnDate == a.OnDate {
					st.Alarms[i].Enabled = false
				}
			}
		}))
		s.app.emit("settings", nil)
	}
}
