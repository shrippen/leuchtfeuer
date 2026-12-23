package main

import "net/http"

// announceRoutes: Durchsage.
func (w *webServer) announceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/announce", w.announce)
}

// announce antwortet {"ok":true,"failed":[…]}: failed nennt Lautsprecher, die die Durchsage nicht erreicht hat.
func (w *webServer) announce(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(rw, "POST nötig", http.StatusMethodNotAllowed)
		return
	}
	var v announceReq
	if err := decode(r, &v); err != nil {
		fail(rw, 400, err)
		return
	}
	failed, err := w.app.ann.Send(v)
	if err != nil {
		fail(rw, 400, err)
		return
	}
	writeJSON(rw, map[string]any{"ok": true, "failed": failed})
}
