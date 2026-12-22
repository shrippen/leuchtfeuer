package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrustPackageKey(t *testing.T) {
	old := dataDir
	dataDir = t.TempDir()
	t.Cleanup(func() { dataDir = old })
	ta := newTestApp(t, "2026-12-01 12:00:00")
	if err := ta.trustPackageKey(); err == nil {
		t.Fatal("ohne Datei bestätigt")
	}
	const key = "dtQQVKO7sjNFsOkvv/4LPvCdDJ3xEcSXTEJZ/EIu6NE="
	os.MkdirAll(filepath.Join(dataDir, "lib"), 0o755)
	os.WriteFile(filepath.Join(dataDir, packageKeyFile), []byte(key+"\n"), 0o644)
	if s := ta.updateStatus(); s.KeySet || s.OfferKey != key || s.OfferKeyID == "" {
		t.Fatalf("kein Angebot: %+v", s)
	}
	if err := ta.trustPackageKey(); err != nil {
		t.Fatal(err)
	}
	if s := ta.updateStatus(); !s.KeySet || s.OfferKey != "" || ta.cfg.Get("UPDATE_PUBKEY", "") != key {
		t.Fatalf("nicht übernommen: %+v", s)
	}
	ta.cfg.Set(map[string]string{"UPDATE_PUBKEY": "eigener"})
	if err := ta.trustPackageKey(); err == nil || ta.cfg.Get("UPDATE_PUBKEY", "") != "eigener" {
		t.Fatal("vorhandenen Schlüssel ersetzt")
	}
}

// Ein Update-Paket darf die config (und damit UPDATE_PUBKEY) nie ersetzen.
func TestUpdateNeverReplacesConfig(t *testing.T) {
	if allowedUpdatePath("config") || allowedUpdatePath("./config") || !allowedUpdatePath(packageKeyFile) {
		t.Fatal("erlaubte Pfade für Schlüssel und config falsch")
	}
}
