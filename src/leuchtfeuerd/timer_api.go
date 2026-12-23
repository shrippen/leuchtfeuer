package main

import "net/http"

// timerRoutes: Küchentimer und Schlummertimer.
func (w *webServer) timerRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	post("/api/timers", func(r *http.Request) error {
		var v struct {
			Name    string `json:"name"`
			Seconds int    `json:"seconds"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.sch.AddTimer(v.Name, v.Seconds)
	})
	post("/api/timers/cancel", func(r *http.Request) error {
		var v struct {
			ID string `json:"id"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		a.sch.CancelTimer(v.ID)
		return nil
	})
	post("/api/sleep", func(r *http.Request) error {
		var v struct {
			Minutes int `json:"minutes"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		a.sch.SetSleep(v.Minutes)
		return nil
	})
}
