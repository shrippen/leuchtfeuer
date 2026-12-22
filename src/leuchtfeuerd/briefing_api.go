package main

import (
	"net/http"
)

// briefingRoutes: Briefing und Kalenderprüfung.
func (w *webServer) briefingRoutes(mux *http.ServeMux) {
	a := w.app
	post, getJ := postRoute(mux), getRoute(mux)
	getJ("/api/briefing/preview", func(r *http.Request) (any, error) {
		if a.brief == nil {
			return nil, errText("Briefing nicht verfügbar", "briefing not available")
		}
		return a.brief.Build(a.sch.Now(), false), nil
	})
	post("/api/briefing/start", func(r *http.Request) error {
		if a.brief == nil {
			return errText("Briefing nicht verfügbar", "briefing not available")
		}
		return a.brief.Start("api")
	})
	post("/api/briefing/stop", func(r *http.Request) error {
		if a.brief != nil {
			a.brief.Stop()
		}
		if k, _, _, _ := a.pl.Info(); k == "briefing" {
			a.pl.Stop()
		}
		return nil
	})
	getJ("/api/briefing/geocode", func(r *http.Request) (any, error) {
		return a.brief.Geocode(r.URL.Query().Get("q"), r.URL.Query().Get("lang"))
	})
	getJ("/api/briefing/pollen-regions", func(r *http.Request) (any, error) { return a.brief.PollenRegions() })
	mux.HandleFunc("/api/briefing/check-calendar", func(rw http.ResponseWriter, r *http.Request) {
		var v struct {
			URL  string `json:"url"`
			Days int    `json:"days"`
		}
		if r.Method != http.MethodPost || decode(r, &v) != nil {
			http.Error(rw, `{"error":"POST {url, days}"}`, http.StatusBadRequest)
			return
		}
		res, err := a.checkCalendar(v.URL, v.Days)
		if err != nil {
			rw.WriteHeader(http.StatusBadGateway)
			writeJSON(rw, map[string]string{"error": relang(err).Error()})
			return
		}
		writeJSON(rw, res)
	})
}
