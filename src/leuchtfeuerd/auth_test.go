package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPasswordHash(t *testing.T) {
	// bekannter Wert (RFC 7914, PBKDF2-HMAC-SHA256, "passwd"/"salt", 1 Runde)
	got := pbkdf2SHA256([]byte("passwd"), []byte("salt"), 1, 16)
	if h := strings.ToLower(string([]byte(func() []byte {
		b := make([]byte, 0)
		for _, c := range got {
			b = append(b, "0123456789abcdef"[c>>4], "0123456789abcdef"[c&15])
		}
		return b
	}()))); h != "55ac046e56e3089fec1691c22544b605" {
		t.Fatalf("PBKDF2 weicht ab: %s", h)
	}
	h := hashPassword("geheim!")
	if strings.Contains(h, "geheim") || !verifyPassword("geheim!", h) || verifyPassword("falsch", h) || verifyPassword("geheim!", "x") {
		t.Fatal("Hash/Prüfung falsch")
	}
	if hashPassword("geheim!") == h {
		t.Fatal("Salz fehlt")
	}
}

func TestStoreAndLogin(t *testing.T) {
	f := t.TempDir() + "/config"
	os.WriteFile(f, []byte("DEVICE_NAME=\"x\"\nWEB_PASSWORD=\"alt123\"\n"), 0o600)
	cfg := &shellConfig{path: f}
	h, err := storePassword(cfg, "pa$$ w\"ort")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f)
	if strings.Contains(string(b), "WEB_PASSWORD=") || strings.Contains(string(b), "pa$$") || cfg.Get("WEB_PASSWORD_HASH", "") != h {
		t.Fatalf("Config falsch: %s", b)
	}
	w := &webServer{login: newLoginState(h)}
	srv := httptest.NewServer(w.auth(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { rw.Write([]byte("geheim")) })))
	defer srv.Close()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if r, _ := c.Get(srv.URL + "/api/status"); r.StatusCode != 401 {
		t.Fatalf("API ohne Sitzung: %d", r.StatusCode)
	}
	if r, _ := c.Get(srv.URL + "/"); r.StatusCode != 302 {
		t.Fatalf("Seite ohne Sitzung: %d", r.StatusCode)
	}
	if r, _ := c.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"password":"pa$$ w\"ort"}`)); r.StatusCode != 200 || len(r.Cookies()) == 0 {
		t.Fatalf("Login: %d", r.StatusCode)
	} else {
		req, _ := http.NewRequest("GET", srv.URL+"/api/status", nil)
		req.AddCookie(r.Cookies()[0])
		if r2, _ := c.Do(req); r2.StatusCode != 200 {
			t.Fatalf("mit Sitzung: %d", r2.StatusCode)
		}
		w.login.setHash(h) // Passwortwechsel beendet Sitzungen
		if r2, _ := c.Do(req); r2.StatusCode != 401 {
			t.Fatalf("Sitzung blieb gültig: %d", r2.StatusCode)
		}
	}
}

// tryLogin meldet sich von ip mit einem falschen (oder dem richtigen) Passwort an und liefert den Status.
func tryLogin(l *loginState, ip, pw string) int {
	r := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"password":"`+pw+`"}`))
	r.RemoteAddr = net.JoinHostPort(ip, "50000")
	rw := httptest.NewRecorder()
	l.login(rw, r)
	return rw.Code
}

// Die Sperre verdoppelt sich mit jedem weiteren Block falscher Versuche, bis zur Obergrenze.
func TestLoginLockGrows(t *testing.T) {
	l := testLogin()
	const ip = "192.168.1.66"
	for _, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute, time.Hour, time.Hour} {
		for i := 0; i < maxFailures; i++ {
			if got := tryLogin(l, ip, "falsch"); got != http.StatusUnauthorized {
				t.Fatalf("Versuch %d vor der Sperre von %v: %d", i+1, want, got)
			}
		}
		f := l.fails[ip]
		if got := time.Until(f.until).Round(time.Minute); got != want {
			t.Fatalf("Sperre %v statt %v", got, want)
		}
		if got := tryLogin(l, ip, "geheim1"); got != http.StatusTooManyRequests {
			t.Fatalf("während der Sperre: %d", got)
		}
		f.until = time.Now() // Sperre abgelaufen
	}
	if got := tryLogin(l, ip, "geheim1"); got != http.StatusOK || l.fails[ip] != nil {
		t.Fatalf("richtig nach der Sperre: %d, gemerkt: %+v", got, l.fails[ip])
	}
}

// Gleichzeitige Versuche zählen, bevor geprüft wird: Sonst ginge ein ganzer Schwung an der Sperre vorbei.
func TestLoginParallelGuesses(t *testing.T) {
	l := testLogin()
	l.wait = func(time.Duration) { time.Sleep(20 * time.Millisecond) }
	var tried atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if tryLogin(l, "192.168.1.66", "falsch") == http.StatusUnauthorized {
				tried.Add(1)
			}
		}()
	}
	wg.Wait()
	if n := tried.Load(); n > maxFailures {
		t.Fatalf("%d Passwörter geprüft statt höchstens %d", n, maxFailures)
	}
}

// Ein Gerät wechselt seine IPv6-Adresse beliebig oft, aber nicht sein Netz.
func TestLoginLockIPv6(t *testing.T) {
	l := testLogin()
	for i := range maxFailures {
		tryLogin(l, fmt.Sprintf("2001:db8:1:2::%d", i+1), "falsch")
	}
	if got := tryLogin(l, "2001:db8:1:2:ffff::9", "falsch"); got != http.StatusTooManyRequests {
		t.Fatalf("neue Adresse im selben Netz: %d", got)
	}
	if got := tryLogin(l, "2001:db8:1:3::1", "falsch"); got != http.StatusUnauthorized {
		t.Fatalf("anderes Netz: %d", got)
	}
}

// Vergessen wird erst nach einem Tag ohne Fehlversuch, sonst begänne die Sperre immer wieder bei einer Minute.
func TestLoginFailuresKept(t *testing.T) {
	l := testLogin()
	l.fails["a"] = &failure{locks: 3, last: time.Now().Add(-23 * time.Hour)}
	l.fails["b"] = &failure{locks: 3, last: time.Now().Add(-25 * time.Hour)}
	l.cleanup()
	if l.fails["a"] == nil || l.fails["b"] != nil {
		t.Fatalf("gemerkt: %v", l.fails)
	}
}

func testLogin() *loginState {
	l := newLoginState(hashPassword("geheim1"))
	l.wait = func(time.Duration) {}
	return l
}

// Eine Anfrage ohne lesbares Passwort ist kein Versuch.
func TestLoginIgnoresGarbage(t *testing.T) {
	l := testLogin()
	for range maxFailures {
		r := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader("x"))
		r.RemoteAddr = "192.168.1.66:50000"
		l.login(httptest.NewRecorder(), r)
	}
	if got := tryLogin(l, "192.168.1.66", "geheim1"); got != http.StatusOK {
		t.Fatalf("nach Unsinn: %d", got)
	}
}
