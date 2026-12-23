package main

import "time"

// Klingeln: Der Signalton von Wecker und Timer beginnt neu, solange er gebraucht wird (Ausgabe gewechselt,
// Bluetooth-Lautsprecher weg oder noch nicht verbunden). Geprüft wird jede Sekunde (sched.go, tick).
//
//	Player leer                -> Ton neu starten
//	Timer oder Briefing        -> warten, danach klingelt der Wecker weiter
//	andere Wiedergabe (Radio)  -> von Hand gewählt, ersetzt den Ton endgültig

const timerRingFor = time.Minute

// startTone startet den Ton. Wurde währenddessen gestoppt, endet er gleich wieder: Sonst liefe er ohne Wecker oder
// Timer, und nichts könnte ihn beenden.
func (s *scheduler) startTone(kind, name string, seq []note, needed func() bool) {
	s.app.pl.PlayTone(kind, name, seq, true)
	if needed() {
		return
	}
	if k, _, _, _ := s.app.pl.Info(); k == kind {
		s.app.pl.Stop()
	}
}

// ringing: Der Wecker r klingelt noch (oder ein anderer, dem der Ton dann gehört).
func (s *scheduler) ringing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run != nil && s.run.Ringing
}

func (s *scheduler) playTone(r *alarmRun) {
	s.mu.Lock()
	r.tone, r.replaced = true, false
	s.mu.Unlock()
	s.startTone("alarm", r.Name, toneAlarm, s.ringing)
}

func (s *scheduler) checkAlarmTone(r *alarmRun) {
	s.mu.Lock()
	need := r.Ringing && r.tone && s.run == r
	s.mu.Unlock()
	if !need {
		return
	}
	switch kind, _, _, _ := s.app.pl.Info(); kind {
	case "":
		if !s.briefing() {
			s.playTone(r)
		}
	case "alarm", "timer", "briefing":
	default:
		s.dropAlarmSound(r)
	}
}

// briefing: Es läuft ein Briefing, auch in den Pausen zwischen seinen Abschnitten.
func (s *scheduler) briefing() bool { return s.app.brief != nil && s.app.brief.Running() }

// BriefingCut: Etwas anderes hat das Weck-Briefing unterbrochen. War es nur ein Timer, klingelt danach der Weckton.
func (s *scheduler) BriefingCut() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != nil && s.run.Ringing {
		s.run.tone = true
	}
}

// dropAlarmSound: Etwas anderes hat den Ton des Weckers ersetzt; er beginnt nicht neu.
func (s *scheduler) dropAlarmSound(r *alarmRun) {
	s.mu.Lock()
	r.tone, r.stream, r.replaced = false, false, true
	s.mu.Unlock()
}

func (s *scheduler) ringTimer(name string) {
	s.mu.Lock()
	s.timerRing, s.timerUntil = name, s.app.clock().Add(timerRingFor)
	s.mu.Unlock()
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

// StopPlayback ist „Stopp“ in der Wiedergabe: Klingelt es, enden Wecker oder Timer, sonst Briefing und Player.
func (s *scheduler) StopPlayback() {
	s.mu.Lock()
	r := s.run
	ringing := r != nil && r.Ringing
	s.mu.Unlock()
	kind, _, _, _ := s.app.pl.Info()
	if ringing && (kind == "" || kind == "alarm" || kind == "briefing") {
		s.StopAlarm()
		return
	}
	if (kind == "" || kind == "timer") && s.DismissTimer() {
		return
	}
	if ringing { // Radio hat den Ton des Weckers ersetzt
		s.dropAlarmSound(r)
	}
	if s.app.brief != nil {
		s.app.brief.Stop()
	}
	s.app.pl.Stop()
}
