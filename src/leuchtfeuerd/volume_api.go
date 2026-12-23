package main

import "net/http"

// volumeRoutes: Lautstärke und Stumm.
func (w *webServer) volumeRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	post("/api/volume", func(r *http.Request) error {
		var v struct {
			Volume *int `json:"volume"`
			Delta  *int `json:"delta"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		if v.Volume != nil {
			return a.vol.SetVolume(*v.Volume)
		}
		if v.Delta != nil {
			return a.vol.Adjust(*v.Delta)
		}
		return errText("volume oder delta nötig", "volume or delta needed")
	})
	post("/api/mute", func(r *http.Request) error {
		var v struct {
			Muted bool `json:"muted"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.vol.SetMute(v.Muted)
	})
}
