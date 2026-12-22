#!/usr/bin/env python3
"""Einrichtung des Raspberry-Pi-Abbilds (targets/generic/image/leuchtfeuer-setup.py) ohne Gerät: Netz und Installation sind
Attrappen, die Seite läuft echt. python3 tests/pi_setup_test.py"""
import importlib.util
import os
import sys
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

    def wait(self, _):
        return self.up

    def wifi(self):
        return "wlan0"

    def scan(self):
        return ["Zuhause", "<Nachbar>"]

    def open_hotspot(self, _, password):
        self.hotspot = password
        return True

    def close_hotspot(self):
        self.hotspot, self.closed = "", self.closed + 1

    def join(self, _, ssid, password, country):
        self.log.append((ssid, password, country, self.hotspot))
        self.up = password == "richtig1"
        return self.up


class Speaker:
    def __init__(self, done=False):
        self.done, self.calls = done, []

    def installed(self):
        return self.done

    def install(self, name, password):
        self.calls.append((name, password))
        self.done = len(self.calls) > 1   # der erste Versuch scheitert
        return self.done

    def web_port(self):
        return 8080

    def check_password(self, password):
        return password == "geheim"


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *_):
        return None


class SetupTest(unittest.TestCase):
    def start(self, net, speaker):
        for k in ("WAIT_NETWORK", "RETRY", "SHOW_RESULT"):
            setattr(pi, k, 0.2)
        pi.WEB, pi.SETTINGS = f"{ROOT}/src/leuchtfeuerd/web", "/nirgends"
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
        self.assertEqual((code, h["Location"]), (302, "http://10.42.0.1/"))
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


if __name__ == "__main__":
    unittest.main()
