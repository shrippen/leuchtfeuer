package main

import "net/http"

// playerRoutes: Player-Tasten (control.go) und Titelbild (cover.go) der laufenden Quelle.
func (w *webServer) playerRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	post("/api/source/control", func(r *http.Request) error {
		var v struct {
			Action string `json:"action"`
			Source string `json:"source"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.Control(v.Source, v.Action)
	})
	mux.HandleFunc("/api/source/cover", func(rw http.ResponseWriter, r *http.Request) {
		img, ok := a.src.Cover(r.URL.Query().Get("source"))
		if !ok {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Content-Type", img.mime)
		// die Seite hängt den Schlüssel an die Adresse (?k=...): ein neues Bild hat eine neue Adresse
		rw.Header().Set("Cache-Control", "private, max-age=86400")
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		rw.Write(img.data)
	})
}
