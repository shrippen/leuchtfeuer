package main

import (
	"log"
	"net/http"
)

// accessRoutes: Zugang: API-Schlüssel und SSH-Schlüssel.
func (w *webServer) accessRoutes(mux *http.ServeMux) {
	post := postRoute(mux)
	mux.HandleFunc("/api/tokens", func(rw http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(rw, w.tokens.List())
		case http.MethodPost:
			var v struct{ Name, Scope string }
			if err := decode(r, &v); err != nil {
				fail(rw, 400, err)
				return
			}
			tok, t, err := w.tokens.CreateUnique(v.Name, v.Scope)
			if err != nil {
				fail(rw, 400, err)
				return
			}
			log.Printf("API-Schlüssel %q (%s) angelegt", t.Name, t.Scope)
			writeJSON(rw, map[string]any{"token": tok, "info": t})
		default:
			http.Error(rw, "GET oder POST", http.StatusMethodNotAllowed)
		}
	})
	post("/api/tokens/delete", func(r *http.Request) error {
		var v struct{ ID string }
		if err := decode(r, &v); err != nil {
			return err
		}
		return w.tokens.Delete(v.ID)
	})
	mux.HandleFunc("/api/ssh-keys", func(rw http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			k, err := listSSHKeys()
			if err != nil {
				fail(rw, 500, err)
				return
			}
			writeJSON(rw, k)
		case http.MethodPost:
			var v struct{ Key string }
			if err := decode(r, &v); err != nil {
				fail(rw, 400, err)
				return
			}
			k, err := addSSHKey(v.Key)
			if err != nil {
				fail(rw, 400, err)
				return
			}
			log.Printf("SSH-Schlüssel %s (%s) eingetragen", k.Fingerprint, k.Comment)
			writeJSON(rw, k)
		default:
			http.Error(rw, "GET oder POST", http.StatusMethodNotAllowed)
		}
	})
	post("/api/ssh-keys/delete", func(r *http.Request) error {
		var v struct{ Fingerprint string }
		if err := decode(r, &v); err != nil {
			return err
		}
		if err := deleteSSHKey(v.Fingerprint); err != nil {
			return err
		}
		log.Printf("SSH-Schlüssel %s entfernt", v.Fingerprint)
		return nil
	})
}
