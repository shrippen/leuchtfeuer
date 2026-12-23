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

// audible: Der Wecker klingelt, und nichts anderes hat seinen Ton ersetzt; mit gehaltener Sperre aufrufen.
func (r *alarmRun) audible() bool { return r != nil && r.Ringing && r.sound != soundReplaced }

func (s *scheduler) ringsAlarm() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run.audible()
}
