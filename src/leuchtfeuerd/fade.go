package main

import (
	"context"
	"time"
)

// Ausblenden: Der Wecker wird leiser, bevor er endet; danach gilt wieder die Lautstärke von vorher. Je Wecker läuft
// höchstens ein Ausblenden. Ein zweites „Stopp“ beendet den Wecker sofort, Schlummern bricht nur das Ausblenden ab.

// StopAlarm beendet den Wecker; mit "Ausblenden" (FadeOut) wird er vorher über einige Sekunden leiser.
func (s *scheduler) StopAlarm() bool {
	s.mu.Lock()
	r := s.run
	if r == nil || !r.Ringing || r.FadeOut <= 0 || r.fade != nil {
		s.mu.Unlock()
		return s.stopAlarmNow()
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.fade = cancel
	r.stopRamp()
	s.mu.Unlock()
	go s.fadeAlarm(ctx, r)
	return true
}

func (s *scheduler) fadeAlarm(ctx context.Context, r *alarmRun) {
	before, _, _ := s.app.vol.Get()
	s.fade(ctx, r.FadeOut)
	s.mu.Lock()
	cur := s.run
	snoozed := cur == r && !r.Ringing
	s.mu.Unlock()
	if cur != nil && cur != r { // ein anderer Wecker klingelt mit seiner Lautstärke
		return
	}
	if cur == r && !snoozed {
		s.stopAlarmNow()
	}
	if !snoozed && r.Volume > 0 && r.prevVol > 0 {
		before = r.prevVol
	}
	if before > 0 {
		s.app.vol.SetVolume(before)
	}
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
			s.app.vol.SetVolume(v - v*i/steps)
		}
	}
}
