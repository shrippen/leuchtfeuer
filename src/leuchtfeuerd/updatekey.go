package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// Prüfschlüssel aus dem installierten Paket (lib/release-key.pub, von scripts/assemble.sh): Installationen ohne
// UPDATE_PUBKEY bekommen ihn angeboten. Er wirkt erst, wenn ihn jemand in der Weboberfläche bestätigt; ein Update
// kann die Datei config nicht ändern (allowedUpdatePath).

const packageKeyFile = "lib/release-key.pub"

// packageKey liefert den mitgelieferten Schlüssel (Base64) und seinen Fingerabdruck; leer = keiner.
func packageKey() (key, fingerprint string) {
	b, err := os.ReadFile(filepath.Join(dataDir, packageKeyFile))
	if err != nil {
		return "", ""
	}
	key = strings.TrimSpace(string(b))
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return "", ""
	}
	sum := sha256.Sum256(raw)
	return key, "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// trustPackageKey übernimmt den mitgelieferten Schlüssel, nur wenn noch keiner gesetzt ist.
func (a *app) trustPackageKey() error {
	if a.cfg.Get("UPDATE_PUBKEY", "") != "" {
		return errText("es ist schon ein UPDATE_PUBKEY gesetzt", "an UPDATE_PUBKEY is already set")
	}
	key, fp := packageKey()
	if key == "" {
		return errText("diese Installation bringt keinen Schlüssel mit", "this installation comes without a key")
	}
	if err := a.cfg.Set(map[string]string{"UPDATE_PUBKEY": key}); err != nil {
		return err
	}
	log.Printf("Prüfschlüssel für Updates bestätigt: %s", fp)
	a.emit("settings", nil)
	return nil
}
