package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Netzverbindung des Dienstes zu Home Assistant, Kalendern, Wetter usw.; Briefing und Einrichtungshilfe teilen sie.
const webTimeout = 10 * time.Second

func newWebClient() *http.Client {
	return &http.Client{Timeout: webTimeout}
}

// get holt eine Adresse (höchstens 8 MB); alles außer 200 ist ein Fehler.
func (a *app) get(ctx context.Context, u string, hdr map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", radioBrowserUA)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", req.URL.Host, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
