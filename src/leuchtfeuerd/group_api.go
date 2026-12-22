package main

import (
	"net/http"
)

// groupRoutes: Gruppen. create nutzt die Oberfläche; lead, join und leave ruft auch ein anderer Lautsprecher auf.
func (w *webServer) groupRoutes(mux *http.ServeMux) {
	a := w.app
	post, getJ := postRoute(mux), getRoute(mux)
	getJ("/api/group", func(*http.Request) (any, error) { return a.grp.Info(), nil })
	post("/api/group/create", func(r *http.Request) error {
		var v struct {
			Members []string `json:"members"`
			Leader  string   `json:"leader"`
		}
		if err := decode(r, &v); err != nil {
			return err
		}
		return a.grp.Create(v.Members, v.Leader)
	})
	mux.HandleFunc("/api/group/lead", w.groupLead)
	post("/api/group/join", func(r *http.Request) error {
		var l groupLink
		if err := decode(r, &l); err != nil {
			return err
		}
		return a.grp.Join(l)
	})
	post("/api/group/leave", func(*http.Request) error {
		a.grp.Leave()
		return nil
	})
}

// groupLead antwortet mit den Angaben für die Mitglieder, samt Schlüssel der Gruppe.
func (w *webServer) groupLead(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(rw, "POST nötig", http.StatusMethodNotAllowed)
		return
	}
	var v struct {
		Members []groupMember `json:"members"`
	}
	if err := decode(r, &v); err != nil {
		fail(rw, http.StatusBadRequest, err)
		return
	}
	host, err := localHost(r)
	if err != nil {
		fail(rw, http.StatusBadRequest, err)
		return
	}
	link, err := w.app.grp.Lead(host, v.Members)
	if err != nil {
		fail(rw, http.StatusBadRequest, err)
		return
	}
	writeJSON(rw, link)
}

// withGroupState beantwortet die Frage der Mitglieder vor der Anmeldung: Ihr Ausweis ist der Schlüssel der Gruppe.
func (w *webServer) withGroupState(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != groupState {
			next.ServeHTTP(rw, r)
			return
		}
		now, ok := w.app.grp.Playing(r.Header.Get(groupHeader))
		if !ok {
			http.Error(rw, "keine Gruppe mit diesem Schlüssel", http.StatusForbidden)
			return
		}
		writeJSON(rw, now)
	})
}
