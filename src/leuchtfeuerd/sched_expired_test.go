package main

import (
	"testing"
	"time"
)

// Nach einem Neustart fallen abgelaufene Timer weg, gemessen an der Uhr des Dienstes.
func TestDropExpired(t *testing.T) {
	ta := newTestApp(t, "2100-01-01 12:00:00")
	ta.st.Update(func(s *Settings) {
		s.Timers = []Timer{
			{ID: "alt", End: ta.now.Add(-time.Second)},
			{ID: "jetzt", End: ta.now},
			{ID: "offen", End: ta.now.Add(time.Second)},
		}
	})

	ta.sch.dropExpired()

	got := loadStore(ta.st.path).Snapshot().Timers
	if len(got) != 1 || got[0].ID != "offen" {
		t.Errorf("übrig: %+v", got)
	}
	if ta.pl.plays != 0 {
		t.Error("abgelaufener Timer klingelt")
	}
}
