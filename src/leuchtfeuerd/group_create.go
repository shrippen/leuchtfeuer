package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Gruppe anlegen: Dieser Lautsprecher fragt alle Beteiligten, bestimmt die Leitung und verteilt die Rollen. Sein Schlüssel
// für die anderen steht unter "Lautsprecher" (peers.go).

// groupPart: ein Beteiligter; peer = nil ist dieser Lautsprecher.
type groupPart struct {
	peer *Peer
	info groupInfo
}

// Create bildet eine Gruppe aus diesem Lautsprecher und den eingetragenen mit diesen Adressen; leader ist die Kennung der
// gewünschten Leitung ("" = von selbst).
func (g *groupHub) Create(urls []string, leader string) error {
	ps, err := g.parts(urls)
	if err != nil {
		return err
	}
	for _, p := range ps {
		if !p.info.CanJoin {
			return missingError(p.info)
		}
	}
	lead, err := pickLeader(ps, leader)
	if err != nil {
		return err
	}
	link, err := g.appoint(ps, lead)
	if err != nil {
		return err
	}

	var failed []error
	for i, p := range ps {
		if i == lead {
			continue
		}
		if err := g.invite(p, link); err != nil {
			failed = append(failed, err)
		}
	}
	if len(failed) == len(ps)-1 {
		g.dismiss(ps[lead])
	}
	if len(failed) > 0 {
		return errText("Nicht alle sind dabei: %v", "Not all have joined: %v", joinErrs(failed))
	}
	return nil
}

// parts fragt alle gleichzeitig nach ihrem Stand.
func (g *groupHub) parts(urls []string) ([]groupPart, error) {
	ps := []groupPart{{info: g.Info()}}
	for _, u := range urls {
		p, err := g.a.peers.find(u)
		if err != nil {
			return nil, err
		}
		ps = append(ps, groupPart{peer: &p})
	}
	errs := make([]error, len(ps))
	var wg sync.WaitGroup
	for i := range ps[1:] {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = g.a.peers.call(*ps[i].peer, "GET", "/api/group", nil, &ps[i].info)
		}(i + 1)
	}
	wg.Wait()

	seen := map[string]bool{}
	for i, p := range ps {
		if errs[i] != nil {
			return nil, errs[i]
		}
		if p.info.ID == "" || seen[p.info.ID] {
			return nil, errText("%s ist doppelt eingetragen oder zu alt für Gruppen", "%s is listed twice or too old for groups", p.info.Name)
		}
		seen[p.info.ID] = true
	}
	return ps, nil
}

// appoint macht einen zur Leitung und liefert, wie die anderen ihn erreichen.
func (g *groupHub) appoint(ps []groupPart, lead int) (groupLink, error) {
	var ms []groupMember
	for i, p := range ps {
		if i != lead {
			ms = append(ms, groupMember{p.info.ID, p.info.Name})
		}
	}
	if err := checkMembers(ms); err != nil {
		return groupLink{}, err
	}
	p := ps[lead].peer
	if p == nil {
		other := ps[1].peer
		host, err := ownAddress(other.URL)
		if err != nil {
			return groupLink{}, err
		}
		return g.Lead(host, ms)
	}
	var link groupLink
	err := g.a.peers.call(*p, "POST", "/api/group/lead", map[string]any{"members": ms}, &link)
	return link, err
}

func (g *groupHub) invite(p groupPart, link groupLink) error {
	if p.peer == nil {
		return g.Join(link)
	}
	return g.a.peers.call(*p.peer, "POST", "/api/group/join", link, nil)
}

func (g *groupHub) dismiss(p groupPart) {
	if p.peer == nil {
		g.Leave()
		return
	}
	logSave("Gruppe", g.a.peers.call(*p.peer, "POST", "/api/group/leave", map[string]any{}, nil))
}

// ownAddress: die eigene Adresse auf dem Weg zu einem anderen Lautsprecher (es fließen keine Daten).
func ownAddress(peerURL string) (string, error) {
	u, err := url.Parse(peerURL)
	if err != nil {
		return "", err
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	c, err := net.Dial("udp4", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return "", errText("eigene Adresse unbekannt: %v", "own address unknown: %v", err)
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

// localHost: die Adresse, unter der eine Anfrage diesen Lautsprecher erreicht hat.
func localHost(r *http.Request) (string, error) {
	a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return "", errText("eigene Adresse unbekannt", "own address unknown")
	}
	host, _, err := net.SplitHostPort(a.String())
	if err != nil {
		return "", err
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.To4() == nil || ip.IsLoopback() {
		return "", errText("Gruppen brauchen eine IPv4-Adresse im Heimnetz (Anfrage kam an %s)", "Groups need an IPv4 address in the home network (request arrived at %s)", host)
	}
	return ip.String(), nil
}

func (w webAddr) url(host string) string {
	scheme, usual := "http", 80
	if w.tls {
		scheme, usual = "https", 443
	}
	if w.port != 0 && w.port != usual {
		host = net.JoinHostPort(host, strconv.Itoa(w.port))
	}
	return scheme + "://" + host
}

// fetchPlaying fragt die Leitung nach ihrem Stand; code ist die HTTP-Antwort (0 = keine).
func fetchPlaying(l groupLink) (now groupPlaying, code int, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", l.URL+groupState, nil)
	if err != nil {
		return now, 0, err
	}
	req.Header.Set(groupHeader, l.Key)
	c := peerClient(l.Fingerprint, nil)
	defer c.CloseIdleConnections()
	resp, err := c.Do(req)
	if err != nil {
		return now, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return now, resp.StatusCode, fmt.Errorf("%s", resp.Status)
	}
	return now, resp.StatusCode, json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&now)
}

func randomKey() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}
