package main

import (
	"testing"
	"time"
)

// quietApp: Ruhezeit 22:00 bis 07:00, höchstens 20 %, Durchsagen 15 %, Leuchtring halb so hell.
func quietApp(t *testing.T, now string) *testApp {
	t.Helper()
	ta := newTestApp(t, now)
	ta.st.Update(func(s *Settings) {
		s.Quiet = QuietSettings{Enabled: true, From: "22:00", To: "07:00", Max: 20, Announce: 15, Ring: 50}
	})
	ta.sch.tick()
	return ta
}

func (ta *testApp) tickAtLocal(s string) {
	ta.at(s)
	ta.sch.tick()
}

func TestQuietCovers(t *testing.T) {
	night, day := QuietSettings{From: "22:00", To: "07:00"}, QuietSettings{From: "13:00", To: "15:00"}
	for _, c := range []struct {
		q    QuietSettings
		at   string
		want bool
	}{
		{night, "21:59", false}, {night, "22:00", true}, {night, "00:00", true}, {night, "06:59", true}, {night, "07:00", false},
		{day, "12:59", false}, {day, "13:00", true}, {day, "14:59", true}, {day, "15:00", false},
	} {
		now, _ := time.Parse(clockFormat, c.at)
		if c.q.covers(now) != c.want {
			t.Errorf("%s-%s um %s: erwartet %v", c.q.From, c.q.To, c.at, c.want)
		}
	}
}

// Zu Beginn wird es leiser, lauter stellen geht nicht über die Grenze, danach bleibt die Lautstärke.
func TestQuietVolume(t *testing.T) {
	ta := quietApp(t, "2026-10-01 21:59:59")
	if ta.vol.level() != 30 {
		t.Fatalf("vor der Ruhezeit %d %%", ta.vol.level())
	}
	ta.tickAtLocal("2026-10-01 22:00:00")
	if ta.vol.level() != 20 {
		t.Errorf("Beginn: %d %%", ta.vol.level())
	}
	ta.vol.SetVolume(60)
	ta.src.EnforceMax()
	if ta.vol.level() != 20 {
		t.Errorf("lauter gestellt: %d %%", ta.vol.level())
	}
	ta.tickAtLocal("2026-10-02 07:00:00")
	if ta.vol.level() != 20 {
		t.Errorf("Ende: %d %%, von selbst geändert", ta.vol.level())
	}
	ta.vol.SetVolume(60)
	ta.src.EnforceMax()
	if ta.vol.level() != 60 {
		t.Errorf("nach der Ruhezeit begrenzt: %d %%", ta.vol.level())
	}
}

// Die kleinere Grenze gilt, auch die einer Quelle.
func TestQuietLowestLimit(t *testing.T) {
	ta := quietApp(t, "2026-10-01 23:00:00")
	ta.st.Update(func(s *Settings) { s.Sources.Max = 10 })
	ta.sch.tick()
	if ta.vol.level() != 10 {
		t.Errorf("%d %%", ta.vol.level())
	}
}

// Ein Wecker in der Ruhezeit klingelt so laut wie eingestellt, danach gilt die Grenze wieder.
func TestQuietAlarmLoud(t *testing.T) {
	ta := quietApp(t, "2026-10-01 23:00:00")
	ta.st.Update(func(s *Settings) {
		s.Alarms = []Alarm{{ID: "a", Name: "Früh", Time: "06:00", Enabled: true, Source: "tone", Volume: 55}}
	})
	ta.sch.tick()
	ta.tickAtLocal("2026-10-02 06:00:00")
	ta.tickAtLocal("2026-10-02 06:00:01")
	if ta.vol.level() != 55 {
		t.Errorf("Wecker klingelt mit %d %%", ta.vol.level())
	}
	ta.vol.SetVolume(60)
	ta.sch.StopAlarm()
	ta.tickAtLocal("2026-10-02 06:01:00")
	if ta.vol.level() != 20 {
		t.Errorf("nach dem Wecker %d %%", ta.vol.level())
	}
}

// Lautstärke 0 nimmt die des Lautsprechers: nachts die leise, am Tag die von Hand gestellte, nie eine von früher.
func TestQuietAlarmUnchanged(t *testing.T) {
	ta := quietApp(t, "2026-10-01 21:00:00")
	ta.vol.SetVolume(90)
	ta.st.Update(func(s *Settings) {
		s.Alarms = []Alarm{{ID: "a", Time: "06:00", Enabled: true, Source: "tone"}, {ID: "b", Time: "15:00", Enabled: true, Source: "tone"}}
	})
	ta.tickAtLocal("2026-10-01 22:00:00")
	ta.tickAtLocal("2026-10-02 06:00:00")
	if ta.vol.level() != 20 {
		t.Errorf("nachts %d %%", ta.vol.level())
	}
	ta.sch.StopAlarm()

	ta.tickAtLocal("2026-10-02 12:00:00")
	ta.vol.SetVolume(50)
	ta.vol.SetVolume(20)
	ta.tickAtLocal("2026-10-02 15:00:00")
	if ta.vol.level() != 20 {
		t.Errorf("am Tag %d %%", ta.vol.level())
	}
}

func TestQuietAnnounce(t *testing.T) {
	ta := quietApp(t, "2026-10-01 23:00:00")
	for _, c := range []struct {
		vol, pct, want int
		muted          bool
	}{
		{vol: 20, pct: 0, want: 15}, {vol: 20, pct: 80, want: 15}, {vol: 20, pct: 5, want: 5},
		{vol: 10, pct: 0, want: 0},                // folgt dem Gerät, das ist leise genug
		{vol: 20, pct: 0, want: 0, muted: true},   // stumm bleibt stumm
		{vol: 20, pct: 80, want: 15, muted: true}, // ausdrücklich laut: hörbar, aber begrenzt
	} {
		ta.vol.SetVolume(c.vol)
		ta.vol.SetMute(c.muted)
		if got := ta.quietAnnounce(c.pct); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
	ta.tickAtLocal("2026-10-02 12:00:00")
	if got := ta.quietAnnounce(80); got != 80 {
		t.Errorf("am Tag begrenzt: %d", got)
	}
}

type ringLog struct{ last ringFrame }

func (r *ringLog) Write(f *ringFrame) error { r.last = *f; return nil }

// Lampe und Timer werden dunkler, der Lichtwecker nicht.
func TestQuietRing(t *testing.T) {
	ta := quietApp(t, "2026-10-01 21:00:00")
	ta.st.Update(func(s *Settings) {
		s.Viz = VizSettings{Mode: "static", Color: "white", Brightness: 100, TimerRing: true}
	})
	ring := &ringLog{}
	v := newVisualizer(ta.app, ring)
	v.scenes = []ringScene{ta.sunriseScene, ta.timerScene}
	show := func() byte { v.step(ta.now); return ring.last[0][2] }

	day := show()
	ta.tickAtLocal("2026-10-01 23:00:00")
	if night := show(); day == 0 || night != day/2 {
		t.Errorf("Lampe: %d am Tag, %d in der Ruhezeit", day, night)
	}

	ta.st.Update(func(s *Settings) { s.Timers = []Timer{{ID: "t", End: ta.now.Add(time.Minute), Total: 60}} })
	dim := show()
	ta.st.Update(func(s *Settings) { s.Quiet.Enabled = false })
	ta.sch.tick()
	if bright := show(); bright == 0 || dim != bright/2 {
		t.Errorf("Timer: %d am Tag, %d in der Ruhezeit", bright, dim)
	}

	ta.st.Update(func(s *Settings) {
		s.Timers, s.Quiet.Enabled = nil, true
		s.Alarms = []Alarm{{ID: "a", Time: "06:00", Enabled: true, Source: "tone", Sunrise: 30}}
	})
	ta.tickAtLocal("2026-10-02 05:59:00")
	show()
	p, ok := ta.sch.SunriseProgress()
	if want := sunriseColor(p); !ok || ring.last[0] != want {
		t.Errorf("Lichtwecker: %v, erwartet %v", ring.last[0], want)
	}
}

// Hat ein Radio den Weckton ersetzt, klingelt nichts mehr: die Grenze gilt.
func TestQuietAlarmReplaced(t *testing.T) {
	ta := quietApp(t, "2026-10-01 23:00:00")
	ta.st.Update(func(s *Settings) {
		s.Alarms = []Alarm{{ID: "a", Name: "Früh", Time: "05:00", Enabled: true, Source: "tone", Volume: 55, MaxMins: 30}}
	})
	ta.tickAtLocal("2026-10-02 05:00:00")
	ta.sch.mu.Lock()
	ta.sch.run.sound = soundReplaced
	ta.sch.mu.Unlock()
	ta.vol.SetVolume(90)
	ta.tickAtLocal("2026-10-02 05:10:00")
	if ta.vol.level() != 20 {
		t.Errorf("Radio spielt mit %d %%", ta.vol.level())
	}
}

// Nach dem Start steht die Uhr mitunter auf 1970: keine Ruhezeit, sonst bliebe der Lautsprecher am Tag leise.
func TestQuietClockNotSet(t *testing.T) {
	ta := quietApp(t, "1970-01-01 01:00:00")
	ta.sch.tick()
	if ta.vol.level() != 30 {
		t.Errorf("ohne gestellte Uhr %d %%", ta.vol.level())
	}
}

func TestQuietVoiceRing(t *testing.T) {
	ta := quietApp(t, "2026-10-01 23:00:00")
	ta.voice = newVoice(ta.app)
	ta.voice.state = voiceSpeaking
	ta.st.Update(func(s *Settings) { s.Voice.Enabled, s.Voice.Mic, s.Quiet.Ring = true, "x", 0 })
	ta.sch.tick()
	var fr ringFrame
	if ta.voiceScene(ta.now, &fr); fr != (ringFrame{}) {
		t.Errorf("Leuchtring aus, der Sprachassistent zeigt %v", fr[0])
	}
}
