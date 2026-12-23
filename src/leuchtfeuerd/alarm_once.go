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

// EnableAlarm schaltet einen Wecker ein oder aus (Home Assistant). Ist der Tag eines einmaligen vorbei, bekommt er beim
// Einschalten den nächsten; dieselbe Regel wie onceDate in web/pages/alarms.js.
func (s *scheduler) EnableAlarm(id string, on bool) error {
	now := s.Now()
	bad := errText("Wecker %q nicht gefunden", "alarm %q not found", id)
	err := s.app.st.Update(func(st *Settings) {
		for i := range st.Alarms {
			a := &st.Alarms[i]
			if a.ID != id {
				continue
			}
			bad = nil
			if on && !a.Enabled {
				a.renewOnce(now)
			}
			a.Enabled = on
		}
	})
	if bad != nil {
		return bad
	}
	s.app.emit("settings", nil)
	return err
}

// renewOnce gibt einem einmaligen Wecker, dessen Zeit vorbei ist, den nächsten Tag: heute oder morgen.
func (a *Alarm) renewOnce(now time.Time) {
	at, once := a.onceAt(now.Location())
	if !once || at.After(now) {
		return
	}
	day := noon(now, 0)
	if today, ok := clockOn(day, a.Time); !ok || !today.After(now) {
		day = noon(now, 1)
	}
	a.OnDate, a.Days = day.Format(dayFormat), []int{int(day.Weekday())}
	a.SkipDate, a.Move = "", nil
}
