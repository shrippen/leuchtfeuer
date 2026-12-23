package main

import (
	"fmt"
	"log"
	"time"
)

// Küchentimer: anlegen, abbrechen, klingeln.

const timerRingFor = time.Minute

// Grenzen für jeden Weg (Weboberfläche, MQTT, Tasten).
const (
	maxTimerSecs = 24 * 3600
	maxTimers    = 50  // der Port des Sprachassistenten hat keine Anmeldung
	maxTimerText = 100 // Zeichen je Name und Kennung, aus demselben Grund
)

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
	s.DismissTimer()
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

func (s *scheduler) fireTimer(t Timer) {
	log.Printf("Timer %q abgelaufen", t.Name)
	s.ringTimer(t.Name)
	s.app.led.Animate("timer", true)
	s.app.emit("timer", map[string]any{"name": t.Name, "state": "finished"})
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

func (s *scheduler) ringTimer(name string) {
	s.mu.Lock()
	s.timerRing, s.timerUntil = name, s.app.clock().Add(timerRingFor)
	s.mu.Unlock()
	s.endSleepFade()
	s.playTimerTone(name)
}

func (s *scheduler) playTimerTone(name string) {
	s.startTone("timer", name, toneTimer, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return !s.timerUntil.IsZero()
	})
}

func (s *scheduler) checkTimerTone() {
	s.mu.Lock()
	name, until := s.timerRing, s.timerUntil
	s.mu.Unlock()
	if until.IsZero() {
		return
	}
	kind, _, _, _ := s.app.pl.Info()
	over := !s.app.clock().Before(until)
	switch {
	case over && (kind == "" || kind == "timer"):
		s.DismissTimer()
	case kind == "":
		s.playTimerTone(name)
	case kind != "timer":
		s.mu.Lock()
		s.timerUntil = time.Time{}
		s.mu.Unlock()
	}
}

// DismissTimer beendet einen klingelnden Timer.
func (s *scheduler) DismissTimer() bool {
	s.mu.Lock()
	ringing := !s.timerUntil.IsZero()
	s.timerUntil = time.Time{}
	s.mu.Unlock()
	kind, _, _, _ := s.app.pl.Info()
	if kind == "timer" {
		s.app.pl.Stop()
	}
	if !ringing && kind != "timer" {
		return false
	}
	s.app.led.Off()
	return true
}
