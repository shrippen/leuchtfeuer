package main

import (
	"net/http"
)

// backupRoutes: Sicherung und Diagnose.
func (w *webServer) backupRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	mux.HandleFunc("/api/backup", func(rw http.ResponseWriter, r *http.Request) {
		sendTarGz(rw, fileName(prefix(r, "leuchtfeuer-sicherung", "leuchtfeuer-backup"), a.cfg.Get("DEVICE_NAME", hw.DefaultName)), writeBackup)
	})
	mux.HandleFunc("/api/diag", func(rw http.ResponseWriter, r *http.Request) {
		sendTarGz(rw, fileName(prefix(r, "leuchtfeuer-diagnose", "leuchtfeuer-diagnostics"), a.cfg.Get("DEVICE_NAME", hw.DefaultName)), w.writeDiag)
	})
	post("/api/restore", func(r *http.Request) error {
		_, err := restoreBackup(http.MaxBytesReader(nil, r.Body, 60<<20))
		return err
	})
}

// prefix: Anfang des Dateinamens in der Sprache der Oberfläche (?lang=en); ohne Angabe der deutsche wie bisher.
func prefix(r *http.Request, de, en string) string {
	if r.URL.Query().Get("lang") == "en" {
		return en
	}
	return de
}
