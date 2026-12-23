#!/usr/bin/env python3
"""Einrichtung des Raspberry-Pi-Abbilds (targets/generic/image/leuchtfeuer-setup.py) ohne Gerät: Netz und Installation sind
Attrappen, die Seite läuft echt. python3 tests/pi_setup_test.py"""
import importlib.util
import os
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import unittest
import urllib.error
import urllib.parse
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("setup_pi", f"{ROOT}/targets/generic/image/leuchtfeuer-setup.py")
pi = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pi)


class Net:
    """Hat Netz, sobald join mit dem richtigen Passwort kam."""

    def __init__(self, up=False):
        self.up, self.hotspot, self.log, self.closed = up, "", [], 0

    def online(self):
        return self.up

    def wait(self, _):
        return self.up

    def wifi(self):
        return "wlan0"

    def scan(self, _):
        return ["Zuhause", "<Nachbar>"]

    def open_hotspot(self, _, password):
        self.hotspot = password
        return True

    def close_hotspot(self):
        self.hotspot, self.closed = "", self.closed + 1

    def join(self, _, ssid, password, country, hidden):
        self.hidden = hidden
        self.log.append((ssid, password, country, self.hotspot))
        self.up = password == "richtig1"
        return self.up


class Speaker:
    def __init__(self, done=False, fails=1):
        self.done, self.calls, self.fails = done, [], fails

    def installed(self):
        return self.done

    def install(self, name, password):
        self.calls.append((name, password))
        self.done = len(self.calls) > self.fails
        return self.done

    def web_port(self):
        return 8080

    def check_password(self, password):
        return password == "geheim"


class Nmcli:
    """Attrappe für run(): ein Pi, dessen WLAN wie im Abbild ausgeschaltet ist; profiles sind die gespeicherten WLANs."""

    def __init__(self, visible=(), hidden=frozenset(), profiles=()):
        self.found, self.radio, self.polls, self.visible, self.hidden, self.profiles = set(), False, 0, visible, hidden, list(profiles)

    def __call__(self, *cmd, stdin=None):
        line = " ".join(cmd)
        if line == "nmcli radio wifi on":
            self.radio = True
        if "DEVICE,STATE" in line:
            self.polls += 1
            return True, f"lo:connected (externally)\nwlan0:{'disconnected' if self.radio and self.polls > 1 else 'unavailable'}\n", ""
        if "wifi rescan" in line and "ssid" in cmd:
            self.found.add(cmd[-1])
        if "wifi list" in line:
            return True, "".join(n + "\n" for n in self.visible) if self.radio and self.polls > 1 else "", ""
        if line.startswith("nmcli connection"):
            self.edit(*cmd[2:])
        if "wifi connect" in line:
            return self.connect(cmd)
        return True, "", ""

    def edit(self, verb, name, *new):
        """delete <Name> | modify <Name> connection.id <neuer Name>"""
        if verb == "delete":
            self.profiles = [p for p in self.profiles if p != name]
        else:
            self.profiles[self.profiles.index(name)] = new[1]

    def connect(self, cmd):
        ssid, opt = cmd[cmd.index("connect") + 1], dict(zip(cmd[::-1][1::2], cmd[::-1][::2]))
        if ssid not in self.visible and not (ssid in self.hidden & self.found and opt.get("hidden") == "yes"):
            return False, "", f"No network with SSID '{ssid}' found."
        self.profiles.append(opt.get("name", ssid))
        return opt.get("password") == "richtig1", "", "Secrets were required, but not provided."


class NetworkTest(unittest.TestCase):
    def use(self, nmcli):
        for k, v in (("run", nmcli), ("STEP", 0)):
            self.addCleanup(setattr, pi, k, getattr(pi, k, None))
            setattr(pi, k, v)
        return pi.Network()

    def test_scan_switches_wifi_on(self):
        self.assertEqual(self.use(Nmcli(visible=["Zuhause"])).scan("wlan0"), ["Zuhause"])

    def test_join_hidden(self):
        net = self.use(Nmcli(hidden={"Geheim"}))
        self.assertTrue(net.join("wlan0", "Geheim", "richtig1", "DE", True))
        self.assertFalse(net.join("wlan0", "Geheim", "richtig1", "DE", False))

    def test_failed_join_keeps_known_wifi(self):
        nm = Nmcli(profiles=["Zuhause"])
        self.assertFalse(self.use(nm).join("wlan0", "Zuhause", "richtig1", "DE", False))   # Router noch aus
        self.assertEqual(nm.profiles, ["Zuhause"])
        nm.visible = ["Zuhause"]
        self.assertFalse(pi.Network().join("wlan0", "Zuhause", "falsch12", "DE", False))
        self.assertEqual(nm.profiles, ["Zuhause"])
        self.assertTrue(pi.Network().join("wlan0", "Zuhause", "richtig1", "DE", False))
        self.assertEqual(nm.profiles, ["Zuhause", "Zuhause"])


class SpeakerTest(unittest.TestCase):
    def test_password_over_https(self):
        """Mit WEB_TLS leitet der HTTP-Port nur um; die Anmeldung steht hinter dem eigenen Zertifikat."""
        class Login(pi.http.server.BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def do_POST(self):
                good = b'"geheim"' in self.rfile.read(int(self.headers["Content-Length"]))
                self.send_response(200 if good else 401)
                self.end_headers()

        with tempfile.TemporaryDirectory() as d:
            subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-subj", "/CN=test", "-keyout", f"{d}/k", "-out", f"{d}/c"],
                           check=True, capture_output=True)
            server = pi.http.server.ThreadingHTTPServer(("127.0.0.1", 0), Login)
            ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            ctx.load_cert_chain(f"{d}/c", f"{d}/k")
            server.socket = ctx.wrap_socket(server.socket, server_side=True)
            threading.Thread(target=server.serve_forever, daemon=True).start()
            self.addCleanup(server.server_close)
            self.addCleanup(server.shutdown)
            with open(f"{d}/config", "w", encoding="utf-8") as f:
                f.write(f'WEB_PORT="1"\nWEB_TLS="on"\nWEB_TLS_PORT="{server.server_port}"\n')
            self.addCleanup(setattr, pi, "DIR", pi.DIR)
            pi.DIR = d
            self.assertTrue(pi.Speaker().check_password("geheim"))
            self.assertFalse(pi.Speaker().check_password("falsch"))

    def test_setup_password_file(self):
        self.addCleanup(setattr, pi, "SETTINGS", pi.SETTINGS)
        with tempfile.TemporaryDirectory() as d:
            pi.SETTINGS = f"{d}/leuchtfeuer.txt"
            for raw, want in ((b"SETUP_WIFI_PASSWORD=mein wlan 1\r\n", "mein wlan 1"), (b"SETUP_WIFI_PASSWORD=kurz   \n", pi.DEFAULT_PASSWORD),
                              (b"# f\xfcr\nSETUP_WIFI_PASSWORD=geheim123\n", "geheim123"), (b"SETUP_WIFI_PASSWORD=K\xfcche1234\n", pi.DEFAULT_PASSWORD)):
                with open(pi.SETTINGS, "wb") as f:
                    f.write(raw)
                self.assertEqual(pi.setup_password(), want, raw)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_):
        return None


class SetupTest(unittest.TestCase):
    def start(self, net, speaker, hotspot_ip="127.0.0.1"):
        for k in ("WAIT_NETWORK", "RETRY", "SHOW_RESULT"):
            setattr(pi, k, 0.2)
        pi.WEB, pi.SETTINGS = f"{ROOT}/src/leuchtfeuerd/web", "/nirgends"
        self.addCleanup(setattr, pi, "HOTSPOT_IP", pi.HOTSPOT_IP)
        pi.HOTSPOT_IP = hotspot_ip
        self.s = pi.Setup(net, speaker)
        handler = type("H", (pi.Handler,), {"state": self.s})
        self.server = pi.http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
        self.base = f"127.0.0.1:{self.server.server_port}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.addCleanup(self.server.server_close)
        self.addCleanup(self.server.shutdown)
        self.main = threading.Thread(target=self.s.run, daemon=True)
        self.main.start()

    def request(self, path="/", form=None, **headers):
        data = urllib.parse.urlencode(form).encode() if form is not None else None
        headers = {k.capitalize(): v for k, v in headers.items()}
        if form is not None:
            headers.setdefault("Origin", "http://" + headers.get("Host", self.base))
        req = urllib.request.Request(f"http://{self.base}{path}", data, headers)
        try:
            r = urllib.request.build_opener(NoRedirect, urllib.request.ProxyHandler({})).open(req, timeout=5)
        except urllib.error.HTTPError as e:
            r = e
        return r.status, r.read().decode(errors="replace"), r.headers

    def until(self, ok, what):
        end = time.monotonic() + 15
        while not ok():
            self.assertLess(time.monotonic(), end, what)
            time.sleep(0.05)

    def test_wifi_then_install(self):
        net, speaker = Net(), Speaker()
        self.start(net, speaker)
        self.until(lambda: net.hotspot, "eigenes WLAN")
        self.assertEqual(net.hotspot, "leuchtfeuer")
        code, _, h = self.request("/generate_204", host="connectivitycheck.gstatic.com")
        self.assertEqual((code, h["Location"]), (302, "http://127.0.0.1/"))
        own = {"host": pi.HOTSPOT_IP}
        body = self.request(accept_language="de-AT", **own)[1]
        self.assertIn("&lt;Nachbar&gt;", body)
        form = {"ssid": "Zuhause", "key": "falsch12", "country": "AT", "name": "Küche", "password": "geheim"}
        for bad in ({"country": ""}, {"ssid": ""}, {"key": "kurz"}, {"name": "a$(b)"}, {"password": "kurz"}, {"other": "--ask"}):
            self.request(form={**form, **bad}, **own)
            self.assertEqual(self.s.phase, "ask", bad)
        self.request(form=form, **own)
        self.assertIn("http://leuchtfeuer.local/", self.request(**own)[1])
        self.until(lambda: net.log and net.hotspot, "WLAN zurück nach falschem Passwort")
        self.assertEqual(net.log[0], ("Zuhause", "falsch12", "AT", ""))
        self.assertIn("Stimmt das Passwort", self.request(**own)[1])
        self.request(form={**form, "key": "richtig1"}, **own)
        self.until(lambda: self.s.phase == "done" or not self.main.is_alive(), "installiert")
        self.assertEqual(speaker.calls, [("Küche", "geheim")] * 2)
        self.assertNotIn("geheim", repr(self.s.answer))
        self.main.join(5)
        self.assertFalse(self.main.is_alive())

    def test_cable(self):
        speaker = Speaker()
        self.start(Net(up=True), speaker)
        self.assertNotIn('name="ssid"', self.request()[1])
        form = {"name": "Bad", "password": "geheim"}
        self.assertEqual(self.request(form=form, origin="http://fremd.example")[0], 403)
        self.assertEqual(self.request("/../../../../etc/passwd")[0], 404)
        self.assertEqual(self.request("/kante/shrippen.css")[0], 200)
        self.request(form=form)
        self.until(lambda: speaker.done, "installiert")

    def test_new_wifi_needs_password(self):
        net = Net()
        self.start(net, Speaker(done=True))
        self.until(lambda: net.hotspot, "eigenes WLAN")
        own = {"host": pi.HOTSPOT_IP}
        self.assertNotIn('name="name"', self.request(**own)[1])
        form = {"ssid": "Neu", "key": "richtig1", "country": "DE", "password": "geraten"}
        self.request(form=form, **own)
        self.assertEqual(net.log, [])
        self.request(form={**form, "password": "geheim"}, **own)
        self.main.join(15)
        self.assertFalse(self.main.is_alive())
        self.assertEqual(net.log[0][0], "Neu")

    def test_hotspot_closes(self):
        net = Net()
        self.addCleanup(setattr, pi, "WINDOW", pi.WINDOW)
        pi.WINDOW = 1
        self.start(net, Speaker())
        self.until(lambda: net.hotspot, "eigenes WLAN")
        self.until(lambda: net.closed, "WLAN endet ohne Aufruf")
        net.up = True

    def test_cable_while_hotspot_open(self):
        net = Net()
        self.start(net, Speaker(), hotspot_ip="10.42.0.1")   # die Anfrage kommt nicht über das eigene WLAN
        self.until(lambda: net.hotspot, "eigenes WLAN")
        self.assertEqual(self.request(host="leuchtfeuer.local")[0], 200)
        net.up = True
        self.until(lambda: not net.hotspot and self.s.phase == "ask" and not self.s.wifi_dev, "WLAN endet mit Kabel")
        self.assertNotIn('name="ssid"', self.request(host="leuchtfeuer.local")[1])

    def test_wifi_without_internet(self):
        net, speaker = Net(), Speaker(fails=99)
        self.start(net, speaker)
        self.until(lambda: net.hotspot, "eigenes WLAN")
        own = {"host": pi.HOTSPOT_IP}
        form = {"other": "Gast", "key": "richtig1", "country": "DE", "name": "Bad", "password": "geheim"}
        self.request(form=form, **own)
        self.until(lambda: speaker.calls, "Installation")
        self.assertTrue(net.hidden)
        net.up = False   # das eigene WLAN trennt vom Netz
        self.until(lambda: net.hotspot, "Auswahl kommt wieder")
        self.assertIn("Zugang zum Internet", self.request(**own)[1])


if __name__ == "__main__":
    unittest.main()
