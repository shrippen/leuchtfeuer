package main

import (
	"net/http"
)

// updateRoutes: Update.
func (w *webServer) updateRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	mux.HandleFunc("/api/update", func(rw http.ResponseWriter, r *http.Request) {
		info, err := a.checkUpdate()
		if err != nil {
			info.Message = relang(err).Error()
		}
		writeJSON(rw, info)
	})
	post("/api/update/install", func(r *http.Request) error { return a.startUpdate() })
	post("/api/update/upload", func(r *http.Request) error {
		r.Body = http.MaxBytesReader(nil, r.Body, 310<<20)
		return a.uploadUpdate(r)
	})
	post("/api/update/rollback", func(r *http.Request) error { return rollbackUpdate() })
	post("/api/update/dismiss", func(r *http.Request) error { return a.notice.Dismiss() })
	post("/api/update/trust-key", func(r *http.Request) error { return a.trustPackageKey() })
}
