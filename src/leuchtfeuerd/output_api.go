package main

import (
	"net/http"
)

// outputRoutes: Ausgabe der Tonkette.
func (w *webServer) outputRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	mux.HandleFunc("/api/outputs", func(rw http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(rw, a.out.List())
		case http.MethodPut:
			var v struct {
				ID string `json:"id"`
			}
			if err := decode(r, &v); err != nil {
				fail(rw, 400, err)
				return
			}
			if err := a.out.Set(v.ID); err != nil {
				fail(rw, 400, err)
				return
			}
			writeJSON(rw, a.out.List())
		default:
			http.Error(rw, "GET oder PUT nötig", http.StatusMethodNotAllowed)
		}
	})
	post("/api/outputs/bluetooth", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
			Addr   string `json:"addr"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.out.Bluetooth(v.Action, v.Addr)
	})
}
