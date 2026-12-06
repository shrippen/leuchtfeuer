package main

import (
	"log"
	"net/http"
)

// backupRoutes: Sicherung und Diagnose.
func (w *webServer) backupRoutes(mux *http.ServeMux) {
	a := w.app
	post := postRoute(mux)
	mux.HandleFunc("/api/backup", func(rw http.ResponseWriter, r *http.Request) {
		sendTarGz(rw, fileName("leuchtfeuer-sicherung", a.cfg.Get("DEVICE_NAME", hw.DefaultName)), writeBackup)
	})
	mux.HandleFunc("/api/diag", func(rw http.ResponseWriter, r *http.Request) {
		sendTarGz(rw, fileName("leuchtfeuer-diagnose", a.cfg.Get("DEVICE_NAME", hw.DefaultName)), w.writeDiag)
	})
	post("/api/restore", func(r *http.Request) error {
		n, err := restoreBackup(http.MaxBytesReader(nil, r.Body, 60<<20))
		if err != nil {
			return err
		}
		log.Printf("Sicherung zurückgespielt (%d Dateien), Dienste starten neu", n)
		restartAllServices()
		return nil
	})
}
