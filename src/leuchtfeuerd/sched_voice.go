package main

import "time"

// Sprach-Timer: in Home Assistant per Sprache gestellt, hier als gewöhnlicher Timer geführt. Der Lautsprecher klingelt
// nach der eigenen Uhr, auch wenn Home Assistant weg ist. Zugeordnet wird über die Wyoming-Id; eine unbekannte Id (in
// Leuchtfeuer gelöscht oder schon geklingelt) bewirkt nichts.

func (s *scheduler) voiceTimer(wyID string) (Timer, bool) {
	for _, t := range s.app.st.Snapshot().Timers {
		if t.Wyoming == wyID {
			return t, true
		}
	}
	return Timer{}, false
}

// StartVoiceTimer legt den Timer an; eine doppelte Meldung ändert nichts.
func (s *scheduler) StartVoiceTimer(wyID, name string, secs int) error {
	if _, ok := s.voiceTimer(wyID); ok {
		return nil
	}
	return s.addTimer(Timer{Wyoming: wyID, Name: name, Total: secs})
}

// TimerRun: läuft ein Sprach-Timer oder ist er angehalten?
type TimerRun int

const (
	TimerRunning TimerRun = iota
	TimerPaused
)

// UpdateVoiceTimer übernimmt Restzeit und Pause; Werte außerhalb der Grenzen bleiben ohne Wirkung.
func (s *scheduler) UpdateVoiceTimer(wyID string, left int, run TimerRun) error {
	if left < 0 || left > maxTimerSecs {
		return errTimerSecs()
	}
	logSave("Timer", s.app.st.Update(func(st *Settings) {
		for i := range st.Timers {
			t := &st.Timers[i]
			if t.Wyoming != wyID {
				continue
			}
			t.Total = max(t.Total, left) // Füllstand: verlängerte Timer zählen ab der neuen Dauer
			t.End, t.Paused = s.app.clock().Add(time.Duration(left)*time.Second), 0
			if run == TimerPaused {
				t.Paused = max(left, 1) // 0 hieße "läuft"
			}
		}
	}))
	s.app.emit("timers", nil)
	return nil
}

// CancelVoiceTimer entfernt den Timer; ein gerade klingelnder anderer Timer bleibt unberührt.
func (s *scheduler) CancelVoiceTimer(wyID string) {
	logSave("Timer", s.app.st.Update(func(st *Settings) {
		var keep []Timer
		for _, t := range st.Timers {
			if t.Wyoming != wyID {
				keep = append(keep, t)
			}
		}
		st.Timers = keep
	}))
	s.app.emit("timers", nil)
}

// FinishVoiceTimer: Ein laufender Timer klingelt nach der eigenen Uhr. Nur ein angehaltener klingelt jetzt (das
// Fortsetzen kam nicht an).
func (s *scheduler) FinishVoiceTimer(wyID string) {
	if t, ok := s.voiceTimer(wyID); ok && t.Paused > 0 {
		s.fireOnce(t)
	}
}
