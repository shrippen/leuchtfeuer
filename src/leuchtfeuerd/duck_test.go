package main

import (
	"testing"
	"time"
)

// Durchsage und Sprachassistent senken die Musik zugleich ab: Endet das eine, bleibt sie für das andere leise.
func TestDuckForBoth(t *testing.T) {
	ta := newTestApp(t, "2026-10-05 07:00:00")
	ta.st.Update(func(s *Settings) { s.Sources.DuckDB, s.Voice.DuckDB = 15, 20 })
	pl := &fakePlayer{}
	ta.ann.pl = pl
	v := newVoice(ta.app)
	want := func(when string, db int) {
		t.Helper()
		if got := ta.mix.target("radio"); got != softvolForDB(db) {
			t.Fatalf("%s: Regler %d statt %d", when, got, softvolForDB(db))
		}
	}
	announce := func() chan struct{} {
		done := make(chan struct{})
		go func() { ta.ann.run(announceReq{Tone: "chime"}); close(done) }()
		time.Sleep(250 * time.Millisecond)
		return done
	}

	v.beginInteraction()
	done := announce()
	want("beide", 20)
	pl.Stop()
	<-done
	want("Durchsage zu Ende, Gespräch läuft", 20)

	done = announce()
	v.endInteraction(false)
	want("Gespräch zu Ende, Durchsage läuft", 15)
	pl.Stop()
	<-done
	want("beide zu Ende", 0)
}
