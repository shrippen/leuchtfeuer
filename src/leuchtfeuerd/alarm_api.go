package main

import "net/http"

// alarmRoutes: Wecker.
func (w *webServer) alarmRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	post("/api/alarm/stop", func(r *http.Request) error { return a.Do("alarm_stop") })
	post("/api/alarm/snooze", func(r *http.Request) error { return a.Do("alarm_snooze") })
	post("/api/alarms/skip", func(r *http.Request) error {
		var v struct {
			ID   string `json:"id"`
			Skip bool   `json:"skip"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		_, err := a.sch.SkipNext(v.ID, v.Skip)
		return err
	})
	post("/api/alarms/enable", func(r *http.Request) error {
		var v struct {
			ID      string `json:"id"`
			Enabled bool   `json:"enabled"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.sch.EnableAlarm(v.ID, v.Enabled)
	})
	post("/api/alarms/move", func(r *http.Request) error {
		var v struct {
			ID      string `json:"id"`
			Minutes int    `json:"minutes"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.sch.MoveNext(v.ID, v.Minutes)
	})
}
