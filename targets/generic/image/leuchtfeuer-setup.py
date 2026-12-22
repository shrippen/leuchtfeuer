#!/usr/bin/python3
"""Einrichtung des Raspberry-Pi-Abbilds (tools/make-pi-image.sh), ohne Bildschirm und Tastatur.

    Start ─► Netz da? ──ja──► schon eingerichtet? ──ja──► Ende
                │                     │ nein
                │ nein                ▼
                ▼              Seite im Heimnetz (Name, Passwort) ─► get.sh installiert ─► Ende
       eigenes WLAN mit Seite ─► WLAN wählen ─► verbinden ─► von vorn

Das eigene WLAN hat ein Passwort und endet nach WINDOW Sekunden ohne Aufruf; danach sucht das Gerät wieder das bekannte.
Ist Leuchtfeuer schon eingerichtet (neuer Router, Umzug), nimmt die Seite nur ein neues WLAN an, und nur mit dem Passwort
der Weboberfläche. Passwörter stehen nur im Speicher; das des WLANs verwahrt NetworkManager.
"""
import html
import http.server
import json
import os
import re
import subprocess
import sys
import threading
import time
import urllib.parse
import urllib.request

DIR = "/opt/leuchtfeuer"
DONE = "/var/lib/leuchtfeuer-setup/done"
GET = "/usr/lib/leuchtfeuer-setup/get.sh"
WEB = "/usr/share/leuchtfeuer-setup"
SETTINGS = "/boot/firmware/leuchtfeuer.txt"
COUNTRIES = "/usr/share/zoneinfo/iso3166.tab"
PORT = 80
HOTSPOT = "leuchtfeuer-setup"      # Name der Verbindung in NetworkManager
HOTSPOT_IP = "10.42.0.1"           # vergibt NetworkManager für geteilte Verbindungen
DEFAULT_PASSWORD = "leuchtfeuer"
WAIT_NETWORK = 90                  # so lange darf ein bekanntes Netz brauchen
WINDOW = 600
RETRY = 60
SHOW_RESULT = 900                  # so lange bleibt die Seite nach dem Ende stehen
MIN_PASSWORD = 6                   # wie leuchtfeuerd (minPassLen)
MIME = {".css": "text/css", ".js": "text/javascript", ".svg": "image/svg+xml", ".ttf": "font/ttf", ".woff2": "font/woff2"}


def log(msg):
    print(msg, flush=True)


def run(*cmd, stdin=None):
    r = subprocess.run(cmd, input=stdin, capture_output=True, text=True, check=False)
    return r.returncode == 0, r.stdout, r.stderr.strip()


class Network:
    """Das Netz des Geräts über NetworkManager (nmcli)."""

    def online(self):
        return bool(run("ip", "-4", "route", "show", "default")[1].strip())

    def wait(self, seconds):
        end = time.monotonic() + seconds
        while not self.online():
            if time.monotonic() > end:
                return False
            time.sleep(2)
        return True

    def wifi(self):
        """Name der WLAN-Schnittstelle, "" ohne."""
        for line in run("nmcli", "-t", "-f", "DEVICE,TYPE", "device")[1].splitlines():
            dev, _, kind = line.partition(":")
            if kind == "wifi":
                return dev
        return ""

    def scan(self):
        """Namen der WLANs ringsum, stärkstes zuerst. Geht nicht, während das eigene WLAN läuft."""
        out = run("nmcli", "-t", "-f", "SSID", "device", "wifi", "list", "--rescan", "yes")[1]
        names = [re.sub(r"\\(.)", r"\1", n) for n in out.splitlines()]
        return list(dict.fromkeys(n for n in names if n))

    def open_hotspot(self, dev, password):
        run("rfkill", "unblock", "wifi")
        run("nmcli", "radio", "wifi", "on")
        mac = open(f"/sys/class/net/{dev}/address", encoding="ascii").read().strip().replace(":", "").upper()
        name = f"Leuchtfeuer-{mac[-4:]}"
        ok, _, err = run("nmcli", "device", "wifi", "hotspot", "ifname", dev, "con-name", HOTSPOT, "ssid", name, "password", password)
        log(f"Einrichtungs-WLAN {name} offen" if ok else f"Einrichtungs-WLAN: {err}")
        return ok

    def close_hotspot(self):
        run("nmcli", "connection", "delete", HOTSPOT)

    def join(self, dev, ssid, password, country):
        if country:
            run("raspi-config", "nonint", "do_wifi_country", country)
        cmd = ["nmcli", "--wait", "45", "device", "wifi", "connect", ssid, "ifname", dev]
        if password:
            cmd += ["password", password]
        run("nmcli", "device", "wifi", "rescan")
        time.sleep(4)
        ok, _, err = run(*cmd)
        if not ok:   # gibt das falsche Passwort nicht weiter an den nächsten Start
            run("nmcli", "connection", "delete", ssid)
        log(f"WLAN {ssid}: {'verbunden' if ok else err}")
        return ok


class Speaker:
    """Leuchtfeuer auf diesem Gerät: installieren, Passwort setzen und prüfen."""

    def installed(self):
        return os.path.exists(DONE)

    def install(self, name, password):
        """Lädt und installiert mit get.sh; dessen Ausgabe geht ins Journal. Wahr, wenn alles steht."""
        if subprocess.run(["sh", GET, "--name", name], stdin=subprocess.DEVNULL, check=False).returncode != 0:
            return False
        run("systemctl", "stop", "leuchtfeuer.service")
        env = f"LEUCHTFEUER_DIR={DIR}"
        ok, _, err = run("env", env, f"{DIR}/bin/leuchtfeuerd", "-set-password", "-config", f"{DIR}/config", stdin=password + "\n")
        run("systemctl", "start", "leuchtfeuer.service")
        if not ok:
            log(f"Passwort: {err}")
            return False
        os.makedirs(os.path.dirname(DONE), exist_ok=True)
        open(DONE, "w", encoding="ascii").close()
        return True

    def web_port(self):
        m = re.search(r'^WEB_PORT="?(\d+)', open(f"{DIR}/config", encoding="utf-8").read(), re.M) if os.path.exists(f"{DIR}/config") else None
        return int(m.group(1)) if m else 8080

    def check_password(self, password):
        """Fragt die Weboberfläche; die sperrt nach fünf falschen Versuchen."""
        req = urllib.request.Request(f"http://127.0.0.1:{self.web_port()}/api/login", json.dumps({"password": password}).encode(),
                                     {"Content-Type": "application/json"})
        try:
            return urllib.request.urlopen(req, timeout=10).status == 200
        except OSError:
            return False


def bad_speaker(name, password):
    """Fehler als (englisch, deutsch) oder None; der Name landet in einer Shell-Datei (targets/generic/setup.sh)."""
    if len(password) < MIN_PASSWORD or "\n" in password:
        return f"The password needs at least {MIN_PASSWORD} characters.", f"Das Passwort braucht mindestens {MIN_PASSWORD} Zeichen."
    if not name or re.search(r'["\\$`|&\x00-\x1f]', name):
        return 'The name must not be empty or contain " \\ $ ` | &.', 'Der Name darf nicht leer sein und kein " \\ $ ` | & enthalten.'
    return None


def bad_wifi(ssid, key, country):
    if not ssid or ssid.startswith("-") or (key and not 8 <= len(key) <= 64):
        return "Choose a Wi-Fi; its password has 8 to 64 characters.", "Wähle ein WLAN; sein Passwort hat 8 bis 64 Zeichen."
    if not re.fullmatch(r"[A-Z]{2}", country):
        return "Choose your country.", "Wähle dein Land."
    return None


class Setup:
    """Was gerade ansteht; die Seite zeigt es und legt Antworten ab."""

    def __init__(self, net, speaker):
        self.net, self.speaker = net, speaker
        self.phase = "ask"          # ask | join | install | done
        self.wifi_dev = ""          # gesetzt, solange die Seite nach einem WLAN fragt
        self.networks = []
        self.error = ("", "")
        self.answer = {}            # name, password: bis zur Installation; ssid, key, country: bis zum Verbinden
        self.arrived = threading.Event()
        self.touched = time.monotonic()

    def accept(self, form):
        """Prüft die Eingaben. Gibt den Fehler als (englisch, deutsch) zurück oder None."""
        new = not self.speaker.installed()
        password, name = form.get("password", ""), form.get("name", "").strip()
        wifi = {"ssid": form.get("other", "").strip() or form.get("ssid", ""), "key": form.get("key", ""), "country": form.get("country", "")}
        bad = (new and bad_speaker(name, password)) or (self.wifi_dev and bad_wifi(**wifi))
        if bad:
            return bad
        if not new and not self.speaker.check_password(password):
            return "Wrong password.", "Falsches Passwort."
        self.answer = {**wifi, "name": name, "password": password} if new else wifi
        self.phase = "join" if self.wifi_dev else "install"
        self.arrived.set()
        return None

    def ask(self, window=None):
        """Wartet auf Antworten, höchstens window Sekunden nach dem letzten Aufruf der Seite."""
        self.phase, self.touched = "ask", time.monotonic()
        self.arrived.clear()
        while not self.arrived.wait(5):
            if window and time.monotonic() - self.touched > window:
                return False
        return True

    def ask_wifi(self):
        dev = self.net.wifi()
        if not dev:
            time.sleep(RETRY)
            return
        self.networks = self.net.scan()
        if not self.net.open_hotspot(dev, setup_password()):
            time.sleep(RETRY)
            return
        self.wifi_dev = dev
        got = self.ask(WINDOW)
        time.sleep(3 if got else 0)   # die Antwortseite muss noch hinaus
        self.wifi_dev = ""
        self.net.close_hotspot()
        if not got:
            return
        a = self.answer
        ok = self.net.join(dev, a.pop("ssid"), a.pop("key"), a.pop("country"))
        self.error = ("", "") if ok else ("That Wi-Fi did not work. Is the password right?", "Mit diesem WLAN ging es nicht. Stimmt das Passwort?")

    def install(self):
        if "password" not in self.answer:
            self.ask()
        self.phase = "install"
        while not self.speaker.install(self.answer["name"], self.answer["password"]):
            log(f"Installation gescheitert, neuer Versuch in {RETRY} s")
            self.error = ("The installation failed, trying again. Does the speaker have internet access?",
                          "Die Installation ist gescheitert, neuer Versuch. Hat der Lautsprecher Zugang zum Internet?")
            time.sleep(RETRY)
        self.answer, self.error, self.phase = {}, ("", ""), "done"

    def run(self):
        while True:
            if not self.net.wait(WAIT_NETWORK):
                self.ask_wifi()
                continue
            if self.speaker.installed():
                return
            self.install()
            time.sleep(SHOW_RESULT)


def setup_password():
    """Passwort des Einrichtungs-WLANs aus der Datei auf der Startpartition (am PC lesbar und änderbar)."""
    try:
        m = re.search(r"^SETUP_WIFI_PASSWORD=(.{8,63})$", open(SETTINGS, encoding="utf-8").read().replace("\r", ""), re.M)
    except OSError:
        m = None
    return m.group(1).strip() if m else DEFAULT_PASSWORD


# ---- Seite ----

def t(en, de):
    return f'<span lang="en">{en}</span><span lang="de">{de}</span>'


def field(key, label, attrs="", hint=""):
    return f'<div class="field"><label for="{key}">{label}</label><input class="input" id="{key}" name="{key}" {attrs}>{hint and f"<p>{hint}</p>"}</div>'


def select(key, label, options, chosen=""):
    opts = "".join(f'<option value="{html.escape(v)}"{" selected" if v == chosen else ""}>{html.escape(n)}</option>' for v, n in options)
    return f'<div class="field"><label for="{key}">{label}</label><select class="select" id="{key}" name="{key}">{opts}</select></div>'


def countries():
    with open(COUNTRIES, encoding="utf-8") as f:
        rows = [line.rstrip("\n").split("\t") for line in f if not line.startswith("#")]
    return [("", "–")] + sorted(((r[0], r[1]) for r in rows), key=lambda r: r[1])


def form_html(s, language):
    region = re.match(r"[a-z]{2}-([A-Z]{2})", language or "")
    new = not s.speaker.installed()
    parts = []
    if s.wifi_dev:
        parts += [select("ssid", t("Your Wi-Fi", "Dein WLAN"), [("", "–")] + [(n, n) for n in s.networks]),
                  field("other", t("or its name, if it is hidden", "oder sein Name, falls es versteckt ist"), 'autocomplete="off"'),
                  field("key", t("Wi-Fi password", "WLAN-Passwort"), 'type="password" autocomplete="off"'),
                  select("country", t("Country (permitted Wi-Fi channels)", "Land (erlaubte WLAN-Kanäle)"), countries(), region.group(1) if region else "")]
    if new:
        parts += [field("name", t("Name of the speaker", "Name des Lautsprechers"), 'value="Leuchtfeuer" required'),
                  field("password", t("New password for the web interface", "Neues Passwort für die Weboberfläche"),
                        f'type="password" minlength="{MIN_PASSWORD}" autocomplete="new-password" required')]
    else:
        parts.append(field("password", t("Password of the web interface", "Passwort der Weboberfläche"), 'type="password" required'))
    err = f'<p class="login-err" role="alert">{t(*map(html.escape, s.error))}</p>' if s.error[0] else ""
    return (f'<form class="card" method="post" action="/"><h3>{t("Set up the speaker", "Lautsprecher einrichten")}</h3>{err}{"".join(parts)}'
            f'<div class="row"><button class="btn btn-accent" type="submit">{t("Continue", "Weiter")}</button></div></form>')


def progress_html(s, host):
    port = s.speaker.web_port()
    link = f'<a href="http://{html.escape(host)}:{port}/">http://{html.escape(host)}:{port}/</a>'
    body = {
        "join": t(f"The speaker now joins your Wi-Fi, and this one disappears. Connect your phone to your Wi-Fi again and open "
                  f"http://leuchtfeuer.local/ after a minute. If this Wi-Fi comes back, something was wrong.",
                  f"Der Lautsprecher geht jetzt in dein WLAN, dieses hier verschwindet. Verbinde dein Handy wieder mit deinem WLAN und öffne "
                  f"nach einer Minute http://leuchtfeuer.local/. Kommt dieses WLAN zurück, stimmte etwas nicht."),
        "install": t("Leuchtfeuer is being installed. This takes about ten minutes; leave the speaker switched on.",
                     "Leuchtfeuer wird installiert. Das dauert rund zehn Minuten; den Lautsprecher so lange eingeschaltet lassen."),
        "done": t(f"Done. Continue in the web interface: {link}", f"Fertig. Weiter in der Weboberfläche: {link}"),
    }[s.phase]
    err = f'<p class="login-err" role="alert">{t(*map(html.escape, s.error))}</p>' if s.error[0] else ""
    return f'<div class="card"><h3>{t("Set up the speaker", "Lautsprecher einrichten")}</h3><p>{body}</p>{err}</div>'


def page(s, host, language):
    content = form_html(s, language) if s.phase == "ask" else progress_html(s, host)
    refresh = '<meta http-equiv="refresh" content="10">' if s.phase == "install" else ""
    return f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Leuchtfeuer</title>{refresh}
<link rel="stylesheet" href="/kante/shrippen.css"><link rel="stylesheet" href="/kante/fonts.css"><link rel="stylesheet" href="/app.css"><script src="/kante/shrippen.js"></script></head>
<body><nav class="nav brand-on"><div class="nav-inner"><a class="nav-brand" href="/"><img class="brand-logo" src="/favicon.svg" alt="" width="22" height="22"><span>Leuchtfeuer</span></a>
<div class="nav-links"><div class="lang" role="group" aria-label="Language"><button type="button" data-lang="en" aria-pressed="true">EN</button><button type="button" data-lang="de" aria-pressed="false">DE</button></div></div></div></nav>
<main class="login">{content}</main></body></html>"""


class Handler(http.server.BaseHTTPRequestHandler):
    state = None
    timeout = 20

    def log_message(self, *_):
        pass

    def host(self):
        return self.headers.get("Host", "").rsplit(":", 1)[0] or HOTSPOT_IP

    def send(self, code, body, kind="text/html; charset=utf-8", **headers):
        self.send_response(code)
        for k, v in {"Content-Type": kind, "Content-Length": len(body), "Cache-Control": "no-store", **headers}.items():
            self.send_header(k.replace("_", "-"), v)
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        self.state.touched = time.monotonic()
        # Handys fragen nach einer bekannten Adresse, ob es Internet gibt; die Umleitung lässt sie die Seite von selbst öffnen
        if self.state.wifi_dev and self.host() != HOTSPOT_IP:
            return self.send(302, b"", Location=f"http://{HOTSPOT_IP}/")
        path = os.path.normpath(urllib.parse.urlsplit(self.path).path)
        if path == "/":
            return self.send(200, page(self.state, self.host(), self.headers.get("Accept-Language")).encode())
        kind, file = MIME.get(os.path.splitext(path)[1]), WEB + path
        if not kind or not os.path.isfile(file):
            return self.send(404, b"")
        with open(file, "rb") as f:
            return self.send(200, f.read(), kind)

    def do_POST(self):
        self.state.touched = time.monotonic()
        # nur von der eigenen Seite, nicht von einer fremden im selben Browser
        if urllib.parse.urlsplit(self.headers.get("Origin", "")).netloc != self.headers.get("Host"):
            return self.send(403, b"")
        size = int(self.headers.get("Content-Length") or 0)
        if self.state.phase == "ask" and 0 < size <= 4096:
            form = dict(urllib.parse.parse_qsl(self.rfile.read(size).decode("utf-8", "replace")))
            self.state.error = self.state.accept(form) or ("", "")
        return self.send(303, b"", Location="/")


def main():
    speaker, net = Speaker(), Network()
    net.close_hotspot()   # Rest eines Stromausfalls
    if speaker.installed() and net.wait(WAIT_NETWORK):
        return 0
    Handler.state = Setup(net, speaker)
    try:
        server = http.server.ThreadingHTTPServer(("", PORT), Handler)
    except OSError as e:
        log(f"Port {PORT}: {e}")
        return 1
    threading.Thread(target=server.serve_forever, daemon=True).start()
    Handler.state.run()
    return 0


if __name__ == "__main__":
    sys.exit(main())
