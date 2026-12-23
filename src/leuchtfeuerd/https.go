package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/libdns/acmedns"
	"github.com/libdns/cloudflare"
	"github.com/libdns/desec"
	"github.com/libdns/gandi"
	"github.com/libdns/namecheap"
	"github.com/libdns/porkbun"
	"go.uber.org/zap"
)

// HTTPS der Weboberfläche (WEB_TLS in der config):
//   ""    aus (nur HTTP)
//   "on"  eigenes, selbst signiertes Zertifikat (tls.go); der Browser warnt beim ersten Besuch
//   "acme" Zertifikat von Let's Encrypt über die DNS-Challenge (certmagic, Caddys Zertifikats-Kern). Der Lautsprecher
//         muss dafür nicht aus dem Internet erreichbar sein: certmagic legt einen TXT-Eintrag beim DNS-Anbieter an.
//         Der Name (ACME_DOMAIN) muss im eigenen Netz auf den Lautsprecher zeigen (Router, Pi-hole, eigener DNS).
//         Bis das Zertifikat da ist, und für Aufrufe über die IP-Adresse, gilt das eigene Zertifikat.
// Zugangsdaten des DNS-Anbieters stehen verschlüsselt in der config (secrets.go), nie in der Oberfläche oder im
// Diagnosepaket. Optional CNAME-Umleitung (ACME_DNS_ALIAS): _acme-challenge.<ACME_DOMAIN> zeigt per CNAME auf einen Namen
// in einer anderen Zone, und nur dort wird der TXT-Eintrag gesetzt. Dann braucht das Gerät nur ein Token für diese eine,
// kleine Zone statt für die eigentliche Domain (wichtig bei netcup, dessen API-Schlüssel alle Zonen des Kontos ändern darf).

// dnsField: eine Angabe, die ein Anbieter zusätzlich zum Token (ACME_DNS_TOKEN, immer nötig) braucht. Alle Felder
// einer Zeile sind Pflicht; Prüfung beim Speichern und beim Verbinden und die Felder der Oberfläche kommen von hier.
type dnsField struct {
	Form   string            `json:"id"`     // Name im Formular (httpsSettings, JSON)
	Key    string            `json:"-"`      // Schlüssel in der config
	Secret bool              `json:"secret"` // verschlüsselt gespeichert, leer beim Speichern = behalten
	Bad    error             `json:"-"`      // Fehlertext nach "<Anbieter>: ", wenn leer oder ungültig
	Valid  func(string) bool `json:"-"`      // nil: nicht leer genügt
}

// dnsDef: ein unterstützter Anbieter (Schlüssel ID in ACME_DNS).
type dnsDef struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Fields []dnsField `json:"fields"`
	Need   error      `json:"-"` // Fehlertext beim Verbinden, wenn ein Feld fehlt
}

var (
	fieldNetcupCustomer = dnsField{Form: "netcupCustomer", Key: "ACME_NETCUP_CUSTOMER", Bad: errText("Kundennummer fehlt", "customer number missing")}
	fieldNetcupPassword = dnsField{Form: "netcupPassword", Key: "ACME_NETCUP_PASSWORD", Secret: true, Bad: errText("API-Passwort fehlt", "API password missing")}
	fieldSecret         = dnsField{Form: "secret", Key: "ACME_DNS_SECRET", Secret: true, Bad: errText("geheimer API-Schlüssel fehlt", "secret API key missing")}
	fieldUser           = dnsField{Form: "user", Key: "ACME_DNS_USER", Bad: errText("Benutzer fehlt", "user missing")}
	fieldServer         = dnsField{Form: "server", Key: "ACME_DNS_SERVER", Bad: errText("Server-Adresse muss mit https:// beginnen", "server address must start with https://"), Valid: validHTTPSURL}
	fieldSubdomain      = dnsField{Form: "subdomain", Key: "ACME_DNS_SUBDOMAIN", Bad: errText("Subdomain fehlt oder ungültig", "subdomain missing or invalid"), Valid: validSubdomain}
)

// noFields: leere Liste statt nil, sonst sendet JSON null und die Oberfläche bricht.
var noFields = []dnsField{}

var dnsProviders = []dnsDef{
	{ID: "cloudflare", Name: "Cloudflare", Fields: noFields},
	{ID: "hetzner", Name: "Hetzner (Hetzner Console)", Fields: noFields},
	{ID: "desec", Name: "deSEC", Fields: noFields},
	{ID: "netcup", Name: "netcup", Fields: []dnsField{fieldNetcupCustomer, fieldNetcupPassword},
		Need: errText("netcup braucht Kundennummer, API-Schlüssel und API-Passwort",
			"netcup needs customer number, API key and API password")},
	{ID: "gandi", Name: "Gandi", Fields: noFields},
	{ID: "porkbun", Name: "Porkbun", Fields: []dnsField{fieldSecret},
		Need: errText("Porkbun braucht API-Schlüssel und geheimen API-Schlüssel",
			"Porkbun needs API key and secret API key")},
	{ID: "namecheap", Name: "Namecheap", Fields: []dnsField{fieldUser}, Need: errText("Namecheap braucht den API-Benutzer",
		"Namecheap needs the API user")},
	{ID: "acmedns", Name: "ACME-DNS", Fields: []dnsField{fieldUser, fieldServer, fieldSubdomain},
		Need: errText("ACME-DNS braucht Server, Benutzer, Passwort und Subdomain",
			"ACME-DNS needs server, user, password and subdomain")},
}

func validHTTPSURL(v string) bool {
	u, err := url.Parse(v)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

func validSubdomain(v string) bool {
	return v != "" && !strings.ContainsAny(v, " \"'/")
}

func findDNS(id string) (dnsDef, bool) {
	for _, d := range dnsProviders {
		if d.ID == id {
			return d, true
		}
	}
	return dnsDef{}, false
}

var domainRe = regexp.MustCompile(`^(?i)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// aliasRe: Ziel der CNAME-Umleitung; Namen wie _acme-challenge.x.example.org sind erlaubt.
var aliasRe = regexp.MustCompile(`^(?i)(_?[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

type httpsStatus struct {
	Mode     string `json:"mode"`               // "" | on | acme
	Domain   string `json:"domain,omitempty"`   // ACME_DOMAIN
	State    string `json:"state,omitempty"`    // acme: obtaining | ok | error
	Error    string `json:"error,omitempty"`    // letzter Fehler beim Abholen oder Erneuern
	Issuer   string `json:"issuer,omitempty"`   // Aussteller des Let's-Encrypt-Zertifikats
	NotAfter string `json:"notAfter,omitempty"` // gültig bis (RFC 3339)
	Staging  bool   `json:"staging,omitempty"`  // Test-CA von Let's Encrypt
}

type httpsMgr struct {
	mode, domain string
	staging      bool
	self         tls.Certificate
	magic        *certmagic.Config

	mu       sync.Mutex
	state    string
	err      string
	notAfter time.Time // des Let's-Encrypt-Zertifikats, gemerkt bei cert_obtained / cached_managed_cert
	issuer   string
}

// dnsProvider baut den libdns-Anbieter aus der config.
func dnsProvider(c *shellConfig, dir string) (certmagic.DNSProvider, error) {
	tok, err := configSecret(c, dir, "ACME_DNS_TOKEN")
	if err != nil {
		return nil, err
	}
	def, ok := findDNS(c.Get("ACME_DNS", ""))
	if !ok {
		return nil, errText("DNS-Anbieter %q unbekannt", "unknown DNS provider %q", c.Get("ACME_DNS", ""))
	}

	// Felder des Anbieters lesen, Geheimnisse entschlüsselt
	vals := map[string]string{}
	missing := false
	for _, f := range def.Fields {
		v := c.Get(f.Key, "")
		if f.Secret {
			if v, err = configSecret(c, dir, f.Key); err != nil {
				return nil, err
			}
		}
		vals[f.Form] = v
		missing = missing || v == ""
	}
	if missing {
		return nil, def.Need
	}
	if tok == "" {
		return nil, errText("Zugangsdaten des DNS-Anbieters fehlen", "DNS provider credentials missing")
	}
	return newDNSProvider(def.ID, tok, vals)
}

// newDNSProvider baut den libdns-Anbieter; tok und vals sind geprüft.
func newDNSProvider(id, tok string, vals map[string]string) (certmagic.DNSProvider, error) {
	switch id {
	case "cloudflare":
		return &cloudflare.Provider{APIToken: tok}, nil
	case "hetzner":
		return &hetznerDNS{Token: tok}, nil
	case "desec":
		return &desec.Provider{Token: tok}, nil
	case "netcup":
		return &netcupDNS{Customer: vals["netcupCustomer"], Key: tok, Password: vals["netcupPassword"]}, nil
	case "gandi":
		return &gandi.Provider{BearerToken: tok}, nil
	case "porkbun":
		return &porkbun.Provider{APIKey: tok, APISecretKey: vals["secret"]}, nil
	case "namecheap":
		return &namecheap.Provider{User: vals["user"], APIKey: tok}, nil
	case "acmedns":
		return &acmedns.Provider{ServerURL: vals["server"], Username: vals["user"], Password: tok, Subdomain: vals["subdomain"]}, nil
	}
	return nil, errText("DNS-Anbieter %q ohne Konstruktor", "DNS provider %q has no constructor", id)
}

// newHTTPS liest WEB_TLS; nil, wenn HTTPS aus ist. Fehler beim eigenen Zertifikat schalten HTTPS ab (Aufrufer fällt auf HTTP zurück).
func newHTTPS(c *shellConfig, dir string) (*httpsMgr, error) {
	migrateConfigSecrets(c, dir)
	mode := c.Get("WEB_TLS", "")
	if mode != "on" && mode != "acme" {
		return nil, nil
	}
	self, err := ensureCert(dir, hostName(c))
	if err != nil {
		return nil, err
	}
	m := &httpsMgr{mode: mode, self: self}
	if mode == "on" {
		return m, nil
	}
	m.domain = strings.ToLower(strings.TrimSpace(c.Get("ACME_DOMAIN", "")))
	m.staging = c.Get("ACME_STAGING", "") == "on"
	if err := m.setupACME(c, dir); err != nil {
		// ohne gültige Angaben bleibt es beim eigenen Zertifikat, die Oberfläche zeigt den Fehler
		m.state, m.err = "error", relang(err).Error()
		logf("HTTPS: Let's Encrypt nicht möglich: %v - eigenes Zertifikat", err)
	}
	return m, nil
}

func (m *httpsMgr) setupACME(c *shellConfig, dir string) error {
	if !domainRe.MatchString(m.domain) {
		return errText("Name %q ist kein gültiger Domainname", "name %q is not a valid domain name", m.domain)
	}
	prov, err := dnsProvider(c, dir)
	if err != nil {
		return err
	}
	alias := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.Get("ACME_DNS_ALIAS", "")), "."))
	if alias != "" && !aliasRe.MatchString(alias) {
		return errText("Challenge-Domain %q ungültig", "invalid challenge domain %q", alias)
	}
	// bis alle Nameserver den Challenge-Eintrag kennen; netcup verteilt Änderungen erst nach bis zu 15 Minuten
	timeout := 10 * time.Minute
	if c.Get("ACME_DNS", "") == "netcup" {
		timeout = 30 * time.Minute
	}
	ca := certmagic.LetsEncryptProductionCA
	if m.staging {
		ca = certmagic.LetsEncryptStagingCA
	}
	cache := certmagic.NewCache(certmagic.CacheOptions{GetConfigForCert: func(certmagic.Certificate) (*certmagic.Config, error) { return m.magic, nil }})
	m.magic = certmagic.New(cache, certmagic.Config{
		Storage: &certmagic.FileStorage{Path: filepath.Join(dir, "acme")},
		Logger:  zap.NewNop(),
		OnEvent: m.onEvent,
	})
	m.magic.Issuers = []certmagic.Issuer{certmagic.NewACMEIssuer(m.magic, certmagic.ACMEIssuer{
		CA: ca, Email: strings.TrimSpace(c.Get("ACME_EMAIL", "")), Agreed: true,
		DisableHTTPChallenge: true, DisableTLSALPNChallenge: true,
		DNS01Solver: newNSWaitSolver(prov, alias, timeout),
		Logger:      zap.NewNop(),
	})}
	return nil
}

// Start holt das Zertifikat im Hintergrund und erneuert es rechtzeitig (certmagic-Wartung).
func (m *httpsMgr) Start(ctx context.Context) {
	if m == nil || m.magic == nil {
		return
	}
	m.setState("obtaining", "")
	if err := m.magic.ManageAsync(ctx, []string{m.domain}); err != nil {
		m.setState("error", relang(err).Error())
	}
}

// remember liest das verwaltete Zertifikat (Ablauf, Aussteller) für die Statusanzeige. Nicht aus dem Ereignis heraus
// aufrufen (certmagic hält dann eigene Sperren), sondern nebenläufig.
func (m *httpsMgr) remember() {
	c, err := m.magic.CacheManagedCertificate(context.Background(), m.domain)
	if err != nil || len(c.Certificate.Certificate) == 0 {
		return
	}
	leaf := c.Leaf
	if leaf == nil {
		if leaf, err = x509.ParseCertificate(c.Certificate.Certificate[0]); err != nil {
			return
		}
	}
	m.mu.Lock()
	m.notAfter, m.issuer = leaf.NotAfter, strings.Join(leaf.Issuer.Organization, " ")
	m.mu.Unlock()
}

func (m *httpsMgr) setState(state, err string) {
	m.mu.Lock()
	m.state, m.err = state, err
	m.mu.Unlock()
}

func (m *httpsMgr) onEvent(_ context.Context, event string, data map[string]any) error {
	switch event {
	case "cert_obtaining":
		m.mu.Lock()
		if m.state != "ok" {
			m.state = "obtaining"
		}
		m.mu.Unlock()
	case "cert_obtained", "cached_managed_cert":
		m.setState("ok", "")
		go m.remember()
		if event == "cert_obtained" {
			logf("HTTPS: Zertifikat von Let's Encrypt für %s erhalten", m.domain)
		}
	case "cert_failed":
		msg := errText("unbekannter Fehler", "unknown error").Error()
		if e, ok := data["error"].(error); ok {
			msg = relang(e).Error()
		}
		m.mu.Lock()
		// eine gescheiterte Erneuerung lässt das gültige Zertifikat in Betrieb
		if m.state != "ok" {
			m.state = "error"
		}
		m.err = msg
		m.mu.Unlock()
		logf("HTTPS: Let's Encrypt für %s gescheitert: %s", m.domain, msg)
	}
	return nil
}

// selfFingerprint: Fingerabdruck des eigenen Zertifikats ("" = nur HTTP).
func (m *httpsMgr) selfFingerprint() string {
	if m == nil {
		return ""
	}
	c, err := x509.ParseCertificate(m.self.Certificate[0])
	if err != nil {
		return ""
	}
	return certFP(c)
}

// GetCertificate: für den Let's-Encrypt-Namen dessen Zertifikat, sonst (IP-Adresse, .lan, noch nicht abgeholt) das eigene.
func (m *httpsMgr) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	// ohne Verbindung (nur in Tests denkbar) nicht an certmagic: das greift bei fehlendem Zertifikat auf hello.Conn zu
	if m.magic != nil && hello.Conn != nil && strings.EqualFold(strings.TrimSuffix(hello.ServerName, "."), m.domain) {
		if c, err := m.magic.GetCertificate(hello); err == nil {
			return c, nil
		}
	}
	return &m.self, nil
}

func (m *httpsMgr) TLSConfig() *tls.Config {
	return &tls.Config{GetCertificate: m.GetCertificate, MinVersion: tls.VersionTLS12, NextProtos: []string{"h2", "http/1.1"}}
}

func (m *httpsMgr) Status() httpsStatus {
	if m == nil {
		return httpsStatus{}
	}
	s := httpsStatus{Mode: m.mode, Domain: m.domain, Staging: m.staging}
	if m.mode != "acme" {
		return s
	}
	m.mu.Lock()
	s.State, s.Error, s.Issuer = m.state, m.err, m.issuer
	if !m.notAfter.IsZero() {
		s.NotAfter = m.notAfter.Format(time.RFC3339)
	}
	m.mu.Unlock()
	return s
}

// httpsSettings: Formular der Oberfläche (System > HTTPS); Geheimnisse nur als „gesetzt“.
type httpsSettings struct {
	Mode           string `json:"mode"`
	Port           int    `json:"port"`
	Domain         string `json:"domain"`
	Email          string `json:"email"`
	DNS            string `json:"dns"`
	Alias          string `json:"alias"` // CNAME-Ziel für _acme-challenge (optional)
	Staging        bool   `json:"staging"`
	TokenSet       bool   `json:"tokenSet"`
	NetcupCustomer string `json:"netcupCustomer"`
	NetcupPassSet  bool   `json:"netcupPasswordSet"`
	User           string `json:"user"`      // namecheap: API-Benutzer; acmedns: Benutzername
	Server         string `json:"server"`    // acmedns: Adresse des Servers
	Subdomain      string `json:"subdomain"` // acmedns
	SecretSet      bool   `json:"secretSet"` // porkbun: geheimer API-Schlüssel
	// nur beim Speichern; leer = behalten
	Token          string `json:"token,omitempty"`
	NetcupPassword string `json:"netcupPassword,omitempty"`
	Secret         string `json:"secret,omitempty"`
}

// formValue: Wert des Formularfelds form (dnsField.Form).
func (s httpsSettings) formValue(form string) string {
	switch form {
	case "netcupCustomer":
		return s.NetcupCustomer
	case "netcupPassword":
		return s.NetcupPassword
	case "secret":
		return s.Secret
	case "user":
		return s.User
	case "server":
		return s.Server
	case "subdomain":
		return s.Subdomain
	}
	return ""
}

// formSet: ob das Geheimnis form schon gespeichert ist.
func (s httpsSettings) formSet(form string) bool {
	switch form {
	case "netcupPassword":
		return s.NetcupPassSet
	case "secret":
		return s.SecretSet
	}
	return false
}

func readHTTPSSettings(c *shellConfig) httpsSettings {
	port, _ := strconv.Atoi(c.Get("WEB_TLS_PORT", "443"))
	return httpsSettings{
		Mode: c.Get("WEB_TLS", ""), Port: port, Domain: c.Get("ACME_DOMAIN", ""), Email: c.Get("ACME_EMAIL", ""),
		DNS: c.Get("ACME_DNS", ""), Alias: c.Get("ACME_DNS_ALIAS", ""), Staging: c.Get("ACME_STAGING", "") == "on", TokenSet: c.Get("ACME_DNS_TOKEN", "") != "",
		NetcupCustomer: c.Get("ACME_NETCUP_CUSTOMER", ""), NetcupPassSet: c.Get("ACME_NETCUP_PASSWORD", "") != "",
		User: c.Get("ACME_DNS_USER", ""), Server: c.Get("ACME_DNS_SERVER", ""), Subdomain: c.Get("ACME_DNS_SUBDOMAIN", ""), SecretSet: c.Get("ACME_DNS_SECRET", "") != "",
	}
}

// httpsConfig prüft das Formular und liefert die Schlüssel für die config.
func httpsConfig(v httpsSettings, old httpsSettings) (map[string]string, error) {
	kv := map[string]string{}
	switch v.Mode {
	case "", "off":
		kv["WEB_TLS"] = ""
		return kv, nil
	case "on", "acme":
		kv["WEB_TLS"] = v.Mode
	default:
		return nil, errText("HTTPS-Art %q unbekannt", "unknown HTTPS mode %q", v.Mode)
	}
	if v.Port < 1 || v.Port > 65535 {
		return nil, errText("Port %d ungültig", "invalid port %d", v.Port)
	}
	kv["WEB_TLS_PORT"] = strconv.Itoa(v.Port)
	if v.Mode == "on" {
		return kv, nil
	}
	v.Domain = strings.ToLower(strings.TrimSpace(v.Domain))
	if !domainRe.MatchString(v.Domain) {
		return nil, errText("Name %q ist kein gültiger Domainname (z. B. lautsprecher.example.de)", "name %q is not a valid domain name (e.g. speaker.example.com)", v.Domain)
	}
	def, ok := findDNS(v.DNS)
	if !ok {
		return nil, errText("DNS-Anbieter wählen", "choose a DNS provider")
	}
	if email := strings.TrimSpace(v.Email); email != "" && (!strings.Contains(email, "@") || strings.ContainsAny(email, " \"'")) {
		return nil, errText("E-Mail-Adresse %q ungültig", "invalid email address %q", email)
	}
	if v.Token == "" && !(old.TokenSet && old.DNS == v.DNS) {
		return nil, errText("Zugangsdaten (Token bzw. API-Schlüssel) des DNS-Anbieters fehlen", "DNS provider credentials (token or API key) missing")
	}
	for _, f := range def.Fields {
		val, keep := v.formValue(f.Form), old.DNS == v.DNS && old.formSet(f.Form)
		if !f.Secret {
			val = strings.TrimSpace(val)
			keep = false
		}
		if val == "" && keep {
			continue
		}
		if val == "" || (f.Valid != nil && !f.Valid(val)) {
			return nil, errText("%s: %v", "%s: %v", def.Name, f.Bad)
		}
		kv[f.Key] = val
	}
	alias := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(v.Alias), "."))
	if alias != "" && (!aliasRe.MatchString(alias) || alias == v.Domain || alias == "_acme-challenge."+v.Domain) {
		return nil, errText("Challenge-Domain %q ungültig (das Ziel des CNAME, z. B. lautsprecher.acme.example.org)", "invalid challenge domain %q (the CNAME target, e.g. speaker.acme.example.org)", v.Alias)
	}
	kv["ACME_DNS_ALIAS"] = alias
	kv["ACME_DOMAIN"], kv["ACME_EMAIL"], kv["ACME_DNS"] = v.Domain, strings.TrimSpace(v.Email), v.DNS
	kv["ACME_STAGING"] = map[bool]string{true: "on", false: ""}[v.Staging]
	if v.Token != "" {
		kv["ACME_DNS_TOKEN"] = strings.TrimSpace(v.Token)
	}
	return kv, nil
}
