package main

import (
	"context"
	"errors"
	"strings"
	"time"
)

var errCalURL = errors.New("keine http(s)-Adresse")

// loadCalendar lädt eine iCal-Datei. "webcal://" ist https; andere Adressen als http(s) lehnt es ab (errCalURL).
func (b *briefing) loadCalendar(ctx context.Context, u string, loc *time.Location) ([]icsEvent, error) {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "webcal://") {
		u = "https://" + strings.TrimPrefix(u, "webcal://")
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return nil, errCalURL
	}
	body, err := b.get(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	return parseICS(string(body), loc)
}
