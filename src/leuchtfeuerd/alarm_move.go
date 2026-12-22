package main

import (
	"fmt"
	"strings"
	"time"
)

// Den nächsten Termin eines Weckers einmalig verschieben ("morgen eine Stunde später"); der Wochenplan bleibt.

// maxMove: weiter als das von der üblichen Weckzeit weg ist kein Verschieben mehr. Unter einem Tag, damit sich Termine
// nicht überholen.
const maxMove = 12 * time.Hour

const dayFormat = "2006-01-02"

// AlarmMove gilt nur für den Termin am Tag Day und nur, solange der Wecker auf From steht: Wer die Uhrzeit ändert,
// meint die neue.
type AlarmMove struct {
	Day  string    `json:"day"`  // Tag des üblichen Termins ("2026-12-23")
	From string    `json:"from"` // übliche Uhrzeit (Alarm.Time)
	To   time.Time `json:"to"`   // klingelt stattdessen dann

	// Prev: der Termin davor hat vorgezogen schon geklingelt; ohne ihn klingelte es zur üblichen Zeit noch einmal
	Prev *AlarmMove `json:"prev,omitempty"`
}

// ringAt liefert den Weckzeitpunkt für den Tag von day, verschoben oder wie üblich.
func (a Alarm) ringAt(day time.Time) (time.Time, bool) {
	for m := a.Move; m != nil; m = m.Prev {
		if m.Day == day.Format(dayFormat) && m.From == a.Time {
			return m.To.In(day.Location()), true
		}
	}
	return clockOn(day, a.Time)
}

// movePast: Tag und neue Zeit sind vorbei, oder die Uhrzeit des Weckers ist geändert.
func (a Alarm) movePast(now time.Time) bool {
	m := a.Move
	if m == nil {
		return false
	}
	return m.From != a.Time || (m.Day < now.Format(dayFormat) && m.To.Before(now.Add(-alarmLate)))
}

// valid: Tag lesbar und neue Zeit in der Nähe; sonst fiele der Termin still aus.
func (m *AlarmMove) valid() bool {
	day, err := time.Parse(dayFormat, m.Day)
	if err != nil || (m.Prev != nil && (m.Prev.Prev != nil || !m.Prev.valid())) {
		return false
	}
	return m.To.Sub(day).Abs() < 72*time.Hour // Tag plus maxMove plus Zeitzone, großzügig
}

// MoveNext verschiebt den nächsten Termin um mins Minuten (auch mehrmals nacheinander); 0 nimmt es zurück.
func (s *scheduler) MoveNext(id string, mins int) error {
	now := s.Now()
	bad := fmt.Errorf("kein nächster Termin / no next alarm")
	err := s.app.st.Update(func(st *Settings) {
		for i := range st.Alarms {
			if a := &st.Alarms[i]; a.ID == id {
				bad = s.moveAlarm(a, now, mins)
				return
			}
		}
	})
	if bad != nil {
		return bad
	}
	s.app.emit("settings", nil)
	return err
}

// rungMove liefert das Verschieben, dessen neue Zeit schon da war; es gilt weiter, bis auch die übliche vorbei ist.
func (a Alarm) rungMove(now time.Time) *AlarmMove {
	for m := a.Move; m != nil; m = m.Prev {
		if !m.To.After(now) {
			return &AlarmMove{Day: m.Day, From: m.From, To: m.To}
		}
	}
	return nil
}

// moveAlarm läuft unter der Sperre der Einstellungen.
func (s *scheduler) moveAlarm(a *Alarm, now time.Time, mins int) error {
	prev := a.rungMove(now)
	if mins == 0 {
		a.Move = prev
		return nil
	}
	day, at := s.nextRing(*a, now)
	if at.IsZero() {
		return fmt.Errorf("kein nächster Termin / no next alarm")
	}

	to := at.Add(time.Duration(mins) * time.Minute)
	usual, _ := clockOn(day, a.Time)
	switch {
	case !to.After(now):
		return fmt.Errorf("die neue Zeit ist schon vorbei / the new time has already passed")
	case to.Sub(usual).Abs() > maxMove:
		return fmt.Errorf("höchstens %d Stunden verschieben / move by at most %[1]d hours", int(maxMove.Hours()))
	case to.Equal(usual):
		a.Move = prev
	default:
		a.Move = &AlarmMove{Day: day.Format(dayFormat), From: a.Time, To: to, Prev: prev}
	}
	return nil
}

// forgetPast räumt auf, was nur für einen Termin galt und vorbei ist: Aussetzen und Verschieben.
func (s *scheduler) forgetPast(list []Alarm, now time.Time) {
	today := now.Format(dayFormat)
	for _, a := range list {
		skipped := a.SkipDate != "" && strings.Compare(a.SkipDate, today) < 0
		moved := a.movePast(now)
		if !skipped && !moved {
			continue
		}
		logSave("Wecker", s.app.st.Update(func(st *Settings) {
			for i := range st.Alarms {
				if st.Alarms[i].ID != a.ID {
					continue
				}
				if skipped {
					st.Alarms[i].SkipDate = ""
				}
				if moved {
					st.Alarms[i].Move = nil
				}
			}
		}))
	}
}
