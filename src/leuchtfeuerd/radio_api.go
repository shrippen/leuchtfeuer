package main

import "net/http"

// radioRoutes: Webradio und Sendersuche.
func (w *webServer) radioRoutes(mux *http.ServeMux) {
	a := w.app
	post, getJ := postRoute(mux), getRoute(mux)
	post("/api/radio/play", func(r *http.Request) error {
		var v struct {
			Index int `json:"index"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.RadioPlay(v.Index)
	})
	post("/api/radio/url", func(r *http.Request) error { // beliebigen Stream als Webradio (Home Assistant, Sendersuche)
		var v struct{ Name, URL, UUID string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.PlayStream(v.Name, v.URL, v.UUID)
	})
	post("/api/radio/stop", func(r *http.Request) error { a.sch.StopPlayback(); return nil })
	getJ("/api/radio/search", func(r *http.Request) (any, error) {
		return a.rb.Search(r.URL.Query().Get("q"), r.URL.Query().Get("country"))
	})
}
