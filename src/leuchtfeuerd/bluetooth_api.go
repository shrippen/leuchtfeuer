package main

import "net/http"

// bluetoothRoutes: Bluetooth-Kopplung und die ältere Steuerung.
func (w *webServer) bluetoothRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	post("/api/bluetooth/pairing", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.Pair(v.Action)
	})
	post("/api/bluetooth/control", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.phoneControl(v.Action)
	})
}
