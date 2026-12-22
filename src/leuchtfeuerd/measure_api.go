package main

import (
	"net/http"
)

// measureRoutes: Raum einmessen und Hörprobe.
func (w *webServer) measureRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	post("/api/measure/start", func(r *http.Request) error {
		var v struct{ Seconds int }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.meas.Start(v.Seconds)
	})
	post("/api/measure/stop", func(r *http.Request) error { a.meas.Stop(); return nil })
	post("/api/eq/preview", func(r *http.Request) error {
		if a.meas == nil {
			return errText("Hörprobe nicht verfügbar", "preview not available")
		}
		return a.meas.Preview()
	})
}
