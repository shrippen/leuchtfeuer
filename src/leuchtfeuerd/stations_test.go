package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Wecker und Briefing zeigen auf einen Sender, nicht auf seinen Platz in der Liste.

const threeStations = `[{"name":"A","url":"http://a"},{"name":"B","url":"http://b"},{"name":"C","url":"http://c"}]`

func put(t *testing.T, ta *testApp, section, body string) {
	t.Helper()
	w := &webServer{app: ta.app}
	r := httptest.NewRequest(http.MethodPut, "/api/settings/"+section, strings.NewReader(body))
	if err := w.putSettings(section, r); err != nil {
		t.Fatalf("%s: %v", section, err)
	}
}

// stationApp: drei Sender, Wecker um 07:00 und „Danach“ des Briefings auf Sender B.
func stationApp(t *testing.T) *testApp {
	t.Helper()
	ta := newTestApp(t, "2026-10-05 06:00:00")
	ta.brief = newBriefing(ta.app)
	put(t, ta, "radio", threeStations)
	put(t, ta, "alarms", `[{"id":"a","name":"Früh","time":"07:00","enabled":true,"source":"radio:1"}]`)
	put(t, ta, "briefing", `{"then":"radio:1"}`)
	return ta
}

func ringURL(ta *testApp) string {
	ta.at("2026-10-05 07:00:00")
	ta.sch.tick()
	return ta.pl.url
}

func thenURL(ta *testApp) string {
	set, _ := ta.brief.settings()
	u, _ := ta.brief.thenStation(set)
	return u
}

func TestStationKeptAfterListChange(t *testing.T) {
	cases := []struct {
		name string
		edit func(s *Settings) // Änderung an der Liste, wie die Oberfläche sie schickt
		want string
	}{
		{"umsortiert", func(s *Settings) { s.Radio[0], s.Radio[1] = s.Radio[1], s.Radio[0] }, "http://b"},
		{"davor gelöscht", func(s *Settings) { s.Radio = s.Radio[1:] }, "http://b"},
		{"davor eingefügt", func(s *Settings) { s.Radio = append([]Preset{{Name: "N", URL: "http://n"}}, s.Radio...) }, "http://b"},
		{"umbenannt und verschoben", func(s *Settings) {
			s.Radio[1].Name = "B neu"
			s.Radio[1], s.Radio[2] = s.Radio[2], s.Radio[1]
		}, "http://b"},
		{"neue Adresse und verschoben", func(s *Settings) {
			s.Radio[1].URL = "http://b2"
			s.Radio[1], s.Radio[0] = s.Radio[0], s.Radio[1]
		}, "http://b2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ta := stationApp(t)
			set := ta.st.Snapshot()
			c.edit(&set)
			put(t, ta, "radio", toJSON(t, set.Radio))

			if got := thenURL(ta); got != c.want {
				t.Errorf("Briefing danach: %q, erwartet %q", got, c.want)
			}
			if got := ringURL(ta); got != c.want {
				t.Errorf("Wecker spielt %q, erwartet %q", got, c.want)
			}
		})
	}
}

// Ein Client, der die Kennung nicht kennt (ältere Oberfläche, eigenes Skript), schickt nur Name und Adresse.
func TestStationKeptWithoutID(t *testing.T) {
	for name, body := range map[string]string{
		"umsortiert":     `[{"name":"C","url":"http://c"},{"name":"B","url":"http://b"},{"name":"A","url":"http://a"}]`,
		"neue Adresse":   `[{"name":"C","url":"http://c"},{"name":"A","url":"http://a"},{"name":"B","url":"http://b"}]`,
		"davor gelöscht": `[{"name":"B","url":"http://b"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			ta := stationApp(t)
			put(t, ta, "radio", body)
			if got := ringURL(ta); got != "http://b" {
				t.Fatalf("Wecker spielt %q", got)
			}
		})
	}
	ta := stationApp(t)
	put(t, ta, "radio", `[{"name":"B","url":"http://b-neu"},{"name":"A","url":"http://a"}]`)
	if got := ringURL(ta); got != "http://b-neu" {
		t.Fatalf("Adresse geändert: Wecker spielt %q", got)
	}
}

// Gelöschter Sender: der Weckton klingelt, und der Zustand nennt den Grund.
func TestStationDeleted(t *testing.T) {
	ta := stationApp(t)
	put(t, ta, "radio", `[{"name":"A","url":"http://a"},{"name":"C","url":"http://c"}]`)
	if got := thenURL(ta); got != "" {
		t.Errorf("Briefing danach: %q", got)
	}
	if got := ringURL(ta); got != "" || ta.pl.kind != "alarm" {
		t.Fatalf("kein Weckton: %q %q", ta.pl.kind, got)
	}
	if st := ta.sch.State(); st.State != "ringing" || st.Reason != reasonStationGone {
		t.Fatalf("Zustand %+v", st)
	}

	// auch nach einem Neustart bleibt der Verweis leer, statt auf einen anderen Sender zu fallen
	st := loadStore(ta.st.path)
	if _, ok := st.S.station(st.S.Alarms[0].Source); ok {
		t.Fatalf("Verweis lebt wieder: %+v", st.S)
	}

	// kommt der Sender zurück (Rückgängig, neu gesucht), gilt der Wecker wieder
	put(t, ta, "radio", threeStations)
	if got := thenURL(ta); got != "http://b" {
		t.Errorf("nach Wiederanlegen: %q", got)
	}
}

// Weck-Briefing: fehlt der Sender danach, klingelt der Weckton weiter, statt still zu enden.
func TestBriefingAlarmStationGone(t *testing.T) {
	ta := stationApp(t)
	put(t, ta, "alarms", `[{"id":"a","name":"Früh","time":"07:00","enabled":true,"source":"tone"}]`)
	put(t, ta, "radio", `[{"name":"A","url":"http://a"}]`)
	ringURL(ta)
	ta.pl.Stop()
	ta.sch.BriefingDone(reasonStationGone, "")
	if ta.pl.kind != "alarm" || ta.sch.State().Reason != reasonStationGone {
		t.Fatalf("still: %q %+v", ta.pl.kind, ta.sch.State())
	}
}

// Einstellungen bis 1.0.4 nennen den Platz: Beim Laden wird daraus die Kennung, ohne dass etwas verloren geht.
const oldSettings = `{"setupDone":true,"timezone":"Europe/Berlin","radio":[{"name":"A","url":"http://a","uuid":"u1"},{"name":"B","url":"http://b"},{"name":"B2","url":"http://b"}],
	"alarms":[{"id":"1","name":"x","time":"07:00","days":[1],"enabled":true,"source":"radio:1","volume":40,"skipDate":"2026-10-06"},
	{"id":"2","time":"08:00","source":"radio:2"},{"id":"3","time":"09:00","source":"radio:7"},{"id":"4","time":"10:00","source":"tone"},{"id":"5","time":"11:00","source":"url:http://z"}],
	"briefing":{"items":[],"then":"radio:0"}}`

func loadOld(t *testing.T) (Settings, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "leuchtfeuerd.json")
	if err := os.WriteFile(path, []byte(oldSettings), 0o600); err != nil {
		t.Fatal(err)
	}
	return loadStore(path).S, path
}

func TestStationMigration(t *testing.T) {
	s, _ := loadOld(t)
	for i, want := range []int{1, 2, -1} {
		got, ok := s.station(s.Alarms[i].Source)
		if ok != (want >= 0) || got != max(want, 0) {
			t.Errorf("Wecker %d (%s): Sender %d %v, erwartet %d", i+1, s.Alarms[i].Source, got, ok, want)
		}
	}
	if i, ok := s.station(s.Briefing.Then); !ok || i != 0 {
		t.Errorf("Briefing danach: %q", s.Briefing.Then)
	}
	if s.Alarms[3].Source != "tone" || s.Alarms[4].Source != "url:http://z" {
		t.Errorf("andere Töne verändert: %+v", s.Alarms)
	}
}

func TestStationMigrationKeepsRest(t *testing.T) {
	s, path := loadOld(t)
	a := s.Alarms[0]
	if a.Name != "x" || a.Volume != 40 || a.SkipDate != "2026-10-06" || len(a.Days) != 1 || s.Radio[0].UUID != "u1" || len(s.Radio) != 3 {
		t.Errorf("Angaben verloren: %+v %+v", a, s.Radio)
	}

	// zweimal laden ergibt dasselbe (die Datei wird erst mit der nächsten Änderung geschrieben)
	if again := loadStore(path).S; again.Alarms[0].Source != a.Source || again.Briefing.Then != s.Briefing.Then {
		t.Errorf("nicht gleich: %+v", again)
	}
}

// Kopieren auf ein anderes Gerät: Derselbe Sender hat dort dieselbe Kennung.
func TestStationSameIDOnOtherSpeaker(t *testing.T) {
	a, b := stationApp(t), newTestApp(t, "2026-10-05 06:00:00")
	put(t, b, "radio", `[{"name":"B","url":"http://b"},{"name":"X","url":"http://x"}]`)
	put(t, b, "alarms", toJSON(t, a.st.Snapshot().Alarms))
	if got := ringURL(b); got != "http://b" {
		t.Fatalf("kopierter Wecker spielt %q", got)
	}
}

// Startet der Sender nicht, nennt der Zustand auch das.
func TestStreamFailedReason(t *testing.T) {
	ta := stationApp(t)
	ringURL(ta)
	if r := ta.sch.State().Reason; r != "" {
		t.Fatalf("Grund ohne Störung: %q", r)
	}
	ta.pl.state = "buffering"
	ta.now = ta.now.Add(alarmStreamWait + time.Second)
	ta.sch.tick()
	if r := ta.sch.State().Reason; r != reasonStreamFailed {
		t.Fatalf("Grund %q", r)
	}
}
