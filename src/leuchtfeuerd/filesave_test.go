package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// configBackup: eine Sicherung, die nur config enthält.
func configBackup(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("DEVICE_NAME=\"x\"\n")
	if err := tw.WriteHeader(&tar.Header{Name: "config", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	tw.Write(body)
	tw.Close()
	gz.Close()
	return &buf
}

// savers: jede Datei des Dienstes, die nur der Administrator lesen darf, mit dem Weg, der sie schreibt.
func savers(t *testing.T, dir string) map[string]func() error {
	ta := newTestApp(t, "2026-10-01 20:00:00")
	at := func(name string) string { return filepath.Join(dir, name) }
	return map[string]func() error{
		"settings.json": func() error {
			return (&store{path: at("settings.json"), S: defaultSettings()}).Update(func(*Settings) {})
		},
		"config": func() error {
			return (&shellConfig{path: at("config")}).Set(map[string]string{"WEB_PASSWORD": "geheim"})
		},
		"tokens.json":     func() error { return (&tokenStore{path: at("tokens.json")}).saveLocked() },
		"secret.key":      func() error { _, err := deviceKey(dir, true); return err },
		"authorized_keys": func() error { return writeKeyLines([]string{testKey1}) },
		"notice.json":     func() error { return (&updateNotice{path: at("notice.json")}).change(func(*noticeCache) {}) },
		"sessions.json": func() error {
			l := newLoginState("")
			l.path = at("sessions.json")
			l.sessions["a"] = time.Now()
			l.saveLocked()
			return nil
		},
		"volume.json": func() error { newSoftVolume(ta.app, at("volume.json")).apply(); return nil },
	}
}

func tempDataDir(t *testing.T) string {
	t.Helper()
	old, oldSvc := dataDir, servicesDir
	dataDir, servicesDir = t.TempDir(), t.TempDir() // Zurückspielen startet die Dienste neu: hier gibt es keine
	t.Cleanup(func() { dataDir, servicesDir = old, oldSvc })
	return dataDir
}

func wantPrivate(t *testing.T, dir, name string) {
	t.Helper()
	fi, err := os.Stat(filepath.Join(dir, name))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("%s: %v %v, erwartet -rw-------", name, fi, err)
	}
}

// Dateien mit Geheimnissen liest nur der Administrator; keine Zwischendatei bleibt liegen.
func TestSavedFilesPrivate(t *testing.T) {
	dir := tempDataDir(t)
	files := savers(t, dir)
	for name, save := range files {
		if err := save(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		wantPrivate(t, dir, name)
	}
	if left, _ := os.ReadDir(dir); len(left) != len(files) {
		t.Errorf("Dateien im Ordner: %v", left)
	}

	if _, err := restoreBackup(configBackup(t)); err != nil {
		t.Fatal(err)
	}
	wantPrivate(t, dir, "config")
}

// Lässt sich nicht speichern, erfährt es der Aufrufer oder das Protokoll.
func TestSaveErrorsShown(t *testing.T) {
	dir := tempDataDir(t)
	for name, save := range savers(t, dir) {
		// Ein Ordner anstelle der Datei: Umbenennen scheitert, auch als root.
		if err := os.MkdirAll(filepath.Join(dir, name, "voll"), 0o700); err != nil {
			t.Fatal(err)
		}
		var logged bytes.Buffer
		log.SetOutput(&logged)
		err := save()
		log.SetOutput(os.Stderr)
		if err == nil && !strings.Contains(logged.String(), "speichern") {
			t.Errorf("%s: Fehler verschwiegen", name)
		}
	}
}
