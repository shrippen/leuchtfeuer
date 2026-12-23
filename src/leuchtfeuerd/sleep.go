package main

import (
	"context"
	"log"
	"time"
)

// Schlummertimer: blendet aus und hält alles an.

// maxSleepMins gilt für jeden Weg (Weboberfläche, MQTT, Tasten).
const maxSleepMins = 600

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
	s.fadeToSleep()
	s.app.src.StopAll()
	time.Sleep(time.Second)
	s.endSleepFade()
	s.mu.Lock()
	s.sleepEnd, s.sleepBusy = time.Time{}, false
	s.mu.Unlock()
	s.app.emit("sleep", nil)
}

// sleepFading: ein laufendes Ausblenden des Schlummertimers.
type sleepFading struct {
	vol    int // Lautstärke von vorher
	cancel context.CancelFunc
	done   chan struct{} // zu, sobald die Lautstärke nicht mehr sinkt
}

// fadeToSleep blendet aus; endSleepFade stellt danach die Lautstärke von vorher wieder her. Klingelt ein Wecker
// oder Timer, wird er nicht leiser; hat ein Radio seinen Ton ersetzt, blendet das Radio aus.
func (s *scheduler) fadeToSleep() {
	v, _, _ := s.app.vol.Get()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &sleepFading{vol: v, cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	alarm := s.run != nil && s.run.Ringing && s.run.sound != soundReplaced
	if alarm || !s.timerUntil.IsZero() {
		s.mu.Unlock()
		return
	}
	s.sleepRun = f
	s.mu.Unlock()
	s.fade(ctx, s.sleepFade)
	close(f.done)
}

// endSleepFade beendet das Ausblenden (alles ist still, oder ein Wecker oder Timer klingelt), stellt die Lautstärke von
// vorher wieder her und nennt sie (0 = es lief keines).
func (s *scheduler) endSleepFade() int {
	s.mu.Lock()
	f := s.sleepRun
	s.sleepRun = nil
	s.mu.Unlock()
	if f == nil {
		return 0
	}
	f.cancel()
	<-f.done
	if f.vol > 0 {
		s.app.vol.SetVolume(f.vol)
	}
	return f.vol
}

// wakeFromSleep: Klingelt r mitten im Ausblenden, zählt als „vorher“ die Lautstärke von vor dem Ausblenden.
func (s *scheduler) wakeFromSleep(r *alarmRun) {
	v := s.endSleepFade()
	if v == 0 {
		return
	}
	s.mu.Lock()
	r.prevVol = v
	s.mu.Unlock()
}
