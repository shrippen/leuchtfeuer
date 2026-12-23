package main

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var generatedPassword = regexp.MustCompile(`einmalig erzeugt: (\S+)`)

func TestInitPassword(t *testing.T) {
	old := hashPassword("vorhanden-123")
	cases := []struct {
		name      string
		cfg       map[string]string
		pw        string // gilt danach; "": das erzeugte aus dem Protokoll
		keepsHash bool
	}{
		{"hash present", map[string]string{"WEB_PASSWORD_HASH": old}, "vorhanden-123", true},
		{"hash and plain", map[string]string{"WEB_PASSWORD_HASH": old, "WEB_PASSWORD": "klartext-123"}, "vorhanden-123", true},
		{"plain converted", map[string]string{"WEB_PASSWORD": "klartext-123"}, "klartext-123", false},
		{"plain too short", map[string]string{"WEB_PASSWORD": "kurz"}, "", false},
		{"none", nil, "", false},
	}
	for _, c := range cases {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		cfg := &shellConfig{path: filepath.Join(t.TempDir(), "config")}
		cfg.Set(c.cfg)

		hash := initPassword(cfg)
		log.SetOutput(os.Stderr)

		pw := c.pw
		m := generatedPassword.FindStringSubmatch(buf.String())
		if (pw == "") != (m != nil) {
			t.Errorf("%s: Protokoll %q", c.name, buf.String())
			continue
		}
		if m != nil {
			pw = m[1]
		}
		if !verifyPassword(pw, hash) || cfg.Get("WEB_PASSWORD_HASH", "") != hash || cfg.Get("WEB_PASSWORD", "") != "" {
			t.Errorf("%s: hash=%q config: hash=%q plain=%q", c.name, hash, cfg.Get("WEB_PASSWORD_HASH", ""), cfg.Get("WEB_PASSWORD", ""))
		}
		if c.keepsHash && hash != old {
			t.Errorf("%s: Hash ersetzt", c.name)
		}
	}
}
