package main

import (
	"net/http"
)

// peerRoutes: andere Leuchtfeuer.
func (w *webServer) peerRoutes(mux *http.ServeMux) {
	a := w.app
	post, getJ := postRoute(mux), getRoute(mux)
	getJ("/api/peers", func(r *http.Request) (any, error) {
		if a.peers == nil {
			return map[string]any{"peers": []peerStatus{}, "found": []foundPeer{}}, nil
		}
		return map[string]any{"peers": a.peers.Status(), "found": a.peers.Found()}, nil
	})
	post("/api/peers/add", func(r *http.Request) error {
		var v struct{ Name, URL, Token string }
		if err := decode(r, &v); err != nil {
			return err
		}
		_, err := a.peers.Add(v.Name, v.URL, v.Token)
		return err
	})
	post("/api/peers/delete", func(r *http.Request) error {
		var v struct{ URL string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.peers.Delete(v.URL)
	})
	post("/api/peers/copy", func(r *http.Request) error {
		var v struct {
			URL      string
			Sections []string
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.peers.Copy(v.URL, v.Sections)
	})
	post("/api/peers/update", func(r *http.Request) error {
		var v struct{ URL string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.peers.Update(v.URL)
	})
	post("/api/peers/action", func(r *http.Request) error {
		var v struct{ URL, Action string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.peers.Action(v.URL, v.Action)
	})
}
