package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const haMaxReply = 1 << 20

// haClient spricht die REST-Schnittstelle von Home Assistant an (Adresse und Token aus HASettings).
type haClient struct {
	http *http.Client
	set  HASettings
}

func newHA(c *http.Client, set HASettings) haClient {
	return haClient{http: c, set: set}
}

// base: die Adresse ohne Schrägstrich am Ende.
func (c haClient) base() string {
	return strings.TrimRight(c.set.URL, "/")
}

// call schickt eine Anfrage mit Token; body nil = ohne Inhalt. Liefert Status und Antwort, prüft sie nicht.
func (c haClient) call(ctx context.Context, method, path string, body any) (*http.Response, []byte, error) {
	var rd io.Reader
	if body != nil {
		j, _ := json.Marshal(body)
		rd = bytes.NewReader(j)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base()+path, rd)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.set.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, haMaxReply))
	return resp, out, nil
}

func (c haClient) post(ctx context.Context, path string, body any) ([]byte, error) {
	if c.set.URL == "" || c.set.Token == "" {
		return nil, errText("Home Assistant: Adresse und Token nötig", "Home Assistant: address and token needed")
	}
	resp, out, err := c.call(ctx, "POST", path, body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Home Assistant %s: %s%s", path, resp.Status, haReason(out))
	}
	return out, nil
}

// haReason liefert die Meldung, die Home Assistant einem Fehler mitgibt ({"message": …}), z. B. zu einer falschen Vorlage.
// Jede andere Antwort bleibt weg: Unter der eingetragenen Adresse kann irgendein Gerät im Heimnetz stehen.
func haReason(page []byte) string {
	var v struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(page, &v) != nil || v.Message == "" {
		return ""
	}
	return ": " + v.Message
}

func (c haClient) template(ctx context.Context, tpl string) (string, error) {
	if strings.TrimSpace(tpl) == "" {
		return "", nil
	}
	out, err := c.post(ctx, "/api/template", map[string]string{"template": tpl})
	return strings.TrimSpace(string(out)), err
}

// version fragt /api/config ab; ein Fehler trägt schon den Hinweis für die Anzeige.
func (c haClient) version(ctx context.Context) (string, error) {
	resp, out, err := c.call(ctx, "GET", "/api/config", nil)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Home Assistant /api/config: %s", resp.Status)
	}
	var cfg struct {
		Version string `json:"version"`
	}
	json.Unmarshal(out, &cfg)
	return cfg.Version, nil
}
