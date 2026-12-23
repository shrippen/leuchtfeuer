package main

import (
	"context"
	"time"
)

// Ausblenden: Der Wecker wird leiser, bevor er endet; danach gilt wieder die Lautstärke von vorher. Je Wecker läuft
// höchstens ein Ausblenden. Ein zweites „Stopp“ beendet den Wecker sofort, Schlummern bricht nur das Ausblenden ab.

// StopAlarm beendet den Wecker; mit "Ausblenden" (FadeOut) wird er vorher über einige Sekunden leiser.
func (s *scheduler) StopAlarm() bool {
	vol, _, _ := s.app.vol.Get()
	s.mu.Lock()
	r := s.run
	if r == nil || !r.Ringing || r.FadeOut <= 0 || r.fade != nil {
		s.mu.Unlock()
		return s.stopAlarmNow()
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.fade = cancel
	if r.Volume == 0 { // während des Klingelns von Hand verstellt
		r.prevVol = vol
	}
	r.stopRamp()
	s.mu.Unlock()
	go s.fadeAlarm(ctx, r)
	return true
}

func (s *scheduler) fadeAlarm(ctx context.Context, r *alarmRun) {
	s.fade(ctx, r.FadeOut)
	s.mu.Lock()
	cur := s.run
	s.mu.Unlock()
	if cur != nil && cur != r { // ein anderer Wecker hat übernommen, auch die Lautstärke von vorher
		return
	}
	if cur == r && r.Ringing {
		s.stopAlarmNow()
		return
	}
	s.restoreVolume(r) // ein letzter Schritt kann das Zurückstellen überholt haben
}

// restoreVolume: Nach Klingeln oder Ausblenden gilt wieder die Lautstärke von vorher.
func (s *scheduler) restoreVolume(r *alarmRun) {
	if (r.Volume > 0 || r.fade != nil) && r.prevVol > 0 {
		s.app.vol.SetVolume(r.prevVol)
	}
}

// takeVolume: Löst r einen klingelnden Wecker ab, zählt als „vorher“ die Lautstärke von vor beiden; mit gehaltener
// Sperre aufrufen.
func (r *alarmRun) takeVolume(old *alarmRun) bool {
	if old == nil || !old.Ringing || old.prevVol <= 0 || (old.Volume == 0 && old.fade == nil) {
		return false
	}
	r.prevVol = old.prevVol
	return true
}

// stopRamp beendet das Lauterwerden; mit gehaltener Sperre aufrufen.
func (r *alarmRun) stopRamp() {
	if r == nil || r.rampStop == nil {
		return
	}
	select {
	case <-r.rampStop:
	default:
		close(r.rampStop)
	}
}

// cancelFade: mit gehaltener Sperre aufrufen.
func (r *alarmRun) cancelFade() {
	if r != nil && r.fade != nil {
		r.fade()
	}
}

// fade senkt die Lautstärke über secs Sekunden auf 0 (ohne sie zu speichern), bis ctx endet.
func (s *scheduler) fade(ctx context.Context, secs int) {
	v, _, _ := s.app.vol.Get()
	if v <= 0 || secs <= 0 {
		return
	}
	steps := v
	if steps > 20 {
		steps = 20
	}
	t := time.NewTicker(time.Duration(secs) * time.Second / time.Duration(steps))
	defer t.Stop()
	for i := 1; i <= steps; i++ {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if ctx.Err() != nil {
				return
			}
			s.app.vol.SetVolume(v - v*i/steps)
		}
	}
}

// ---- Schlummertimer ----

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
