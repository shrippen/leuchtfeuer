'use strict';
// Bedienwerkzeug einer QA-Sitzung (qa-session.sh legt es als ./qa in den Arbeitsordner).
// "serve" hält Dienst und Browser, jeder andere Aufruf schickt einen Befehl an ihn. Jede Aktion steht in actions.log.
const fs = require('fs');
const net = require('net');
const path = require('path');
const { spawn } = require('child_process');

const PORT = 8080; // im eigenen Netz-Namensraum immer frei
const DIR = '.sitzung', SOCKET = path.join(DIR, 'socket'), LOG = 'actions.log';
const LOCALE = { de: 'de-DE', en: 'en-US' };
const TIMEZONE = 'Europe/Berlin'; // wie der Lautsprecher der Demo
const SETTLE_MS = 700, START_MS = 20000, NARROW = 640; // unter NARROW ein Handy: Tippen statt Mausklick

const HELP = `shot                     Bild der Seite (shot-<nr>.png)
click <x> <y>            klicken oder tippen; Koordinaten wie im Bild
drag <x1> <y1> <x2> <y2> ziehen
hover <x> <y>            Zeiger darüber halten
scroll <y>               blättern (Pixel, negativ = hoch)
key <Taste>              z. B. Tab, Shift+Tab, Enter, Space, ArrowDown, Escape, Control+a
type <Text>              Text eintippen
back                     zurück im Browser
dialog ok|cancel         Rückfrage des Browsers beantworten
upload <Datei>           Datei für die offene Dateiauswahl
stop                     Sitzung beenden
Mit Bildschirmleser:
tree                     was er auf der Seite findet
find <Text>              Zeilen daraus, die den Text enthalten
press <Rolle> <Name>     Element auslösen, z. B. press button Speichern
text <Rolle> <Name> <Text>  Feld füllen, z. B. text textbox Name Küche
focus                    was gerade den Fokus hat`;

// ---------------------------------------------------------------- Aufruf: ein Befehl an die Sitzung
function send(args) {
  const s = net.connect(SOCKET, () => s.end(JSON.stringify(args)));
  s.on('error', () => { console.error('Die Sitzung läuft nicht.'); process.exit(1); });
  let out = '';
  s.on('data', d => { out += d; });
  s.on('end', () => {
    const r = JSON.parse(out);
    console.log(r.text);
    process.exit(r.ok ? 0 : 1);
  });
}

// ---------------------------------------------------------------- Sitzung
class Session {
  constructor() {
    this.shots = Math.max(0, ...fs.readdirSync('.').map(f => +(/^shot-(\d+)\.png$/.exec(f) || [])[1] || 0)); // nach einem Neustart weiterzählen
    this.dialog = null;
    this.chooser = null;
  }

  async start() {
    const { QA_LANG: lang, QA_SIZE: size, QA_TARGET: target } = process.env;
    const [width, height] = size.split('x').map(Number), phone = width < NARROW;
    this.url = `http://127.0.0.1:${PORT}`;
    this.demo = spawn(path.resolve(DIR, 'leuchtfeuerd'), ['-demo', path.resolve(DIR, 'world.json'), '-listen', `127.0.0.1:${PORT}`], {
      cwd: DIR, env: { PATH: '/nichts', HOME: path.resolve(DIR, 'home'), TMPDIR: path.resolve(DIR, 'tmp'), DEMO_LANG: lang, LEUCHTFEUER_TARGET: target }, stdio: 'ignore',
    });
    await this.waitForDemo();
    this.browser = await require('playwright').chromium.launch({ args: ['--lang=' + LOCALE[lang]], env: { ...process.env, LANGUAGE: lang } }); // auch für Uhrzeit- und Datumsfelder
    this.context = await this.browser.newContext({ viewport: { width, height }, locale: LOCALE[lang], timezoneId: TIMEZONE, isMobile: phone, hasTouch: phone, acceptDownloads: true });
    await this.context.route(u => u.origin !== this.url, r => { log('VORFALL Zugriff nach außen gesperrt: ' + r.request().url()); return r.abort(); });
    this.context.on('page', p => this.watch(p));
    await (await this.context.newPage()).goto(this.url + '/');
    await this.settle();
  }

  async waitForDemo() {
    const end = Date.now() + START_MS;
    while (Date.now() < end) {
      if (await fetch(this.url + '/api/status').then(r => r.ok, () => false)) return;
      await new Promise(r => setTimeout(r, 200));
    }
    throw new Error('Die Demo antwortet nicht.');
  }

  watch(page) {
    this.page = page;
    page.setDefaultTimeout(4000);
    page.on('dialog', d => { this.dialog = d; });
    page.on('filechooser', c => { this.chooser = c; });
    page.on('pageerror', e => log('SKRIPTFEHLER ' + e.message));
    page.on('download', async d => { const f = path.join('downloads', d.suggestedFilename()); await d.saveAs(f); log('Datei gespeichert: ' + f); });
    page.on('close', () => { this.page = this.context.pages()[0]; });
  }

  settle() { return new Promise(r => setTimeout(r, SETTLE_MS)); }

  // was außer dem Bild zu wissen ist
  notes() {
    if (this.dialog) return `\nRückfrage des Browsers: „${this.dialog.message()}“ (dialog ok | dialog cancel)`;
    return this.chooser ? '\nEine Dateiauswahl ist offen (upload <Datei>).' : '';
  }

  async run([cmd, ...a]) {
    if (!Object.hasOwn(COMMANDS, cmd)) return HELP;
    if (this.dialog && !['dialog', 'stop'].includes(cmd)) return this.notes().trim();
    // Eine Rückfrage hält die Seite an, bis sie beantwortet ist: nicht auf das Ende der Aktion warten
    const asked = new Promise(r => { const t = setInterval(() => { if (this.dialog) { clearInterval(t); r(''); } }, 50); setTimeout(() => clearInterval(t), 5000); });
    const text = cmd === 'dialog' ? await COMMANDS.dialog(this, ...a) : await Promise.race([COMMANDS[cmd](this, ...a), asked]);
    if (!['shot', 'tree', 'find', 'ping', 'api', 'stop'].includes(cmd)) await this.settle();
    return (text || 'ok') + this.notes();
  }

  async stop() {
    if (this.browser) await this.browser.close();
    if (this.demo) this.demo.kill();
  }
}

const tree = s => s.page.locator('body').ariaSnapshot();
const byName = (s, role, name) => s.page.getByRole(role, { name }).first();
const COMMANDS = {
  async shot(s) {
    const f = `shot-${String(++s.shots).padStart(3, '0')}.png`;
    await s.page.screenshot({ path: f });
    return f;
  },
  click: (s, x, y) => s.page.viewportSize().width < NARROW ? s.page.touchscreen.tap(+x, +y) : s.page.mouse.click(+x, +y),
  hover: (s, x, y) => s.page.mouse.move(+x, +y),
  async drag(s, x1, y1, x2, y2) {
    await s.page.mouse.move(+x1, +y1);
    await s.page.mouse.down();
    await s.page.mouse.move(+x2, +y2, { steps: 12 });
    await s.page.mouse.up();
  },
  scroll: (s, y) => s.page.evaluate(n => { window.scrollBy(0, n); }, +y),
  key: (s, k) => s.page.keyboard.press(k),
  type: (s, ...words) => s.page.keyboard.type(words.join(' ')),
  back: async s => { await s.page.goBack(); },
  async dialog(s, answer) {
    if (!s.dialog) return 'Es ist keine Rückfrage offen.';
    const d = s.dialog;
    s.dialog = null;
    await (answer === 'ok' ? d.accept() : d.dismiss());
    return '';
  },
  async upload(s, file) {
    if (!s.chooser) return 'Es ist keine Dateiauswahl offen.';
    if (path.relative('.', path.resolve(file)).startsWith('..')) return 'Nur Dateien aus dem Arbeitsordner.';
    await s.chooser.setFiles(path.resolve(file));
    s.chooser = null;
    return '';
  },
  tree,
  find: async (s, ...words) => (await tree(s)).split('\n').filter(l => l.toLowerCase().includes(words.join(' ').toLowerCase())).join('\n') || 'nicht gefunden',
  async press(s, role, ...name) {
    const e = byName(s, role, name.join(' '));
    await e.focus();
    await s.page.keyboard.press(role === 'link' || role === 'button' ? 'Enter' : 'Space');
  },
  text: (s, role, name, ...words) => byName(s, role, name).fill(words.join(' ')),
  focus: s => s.page.evaluate(() => { const e = document.activeElement; return e === document.body ? 'nichts' : `${e.getAttribute('role') || e.tagName.toLowerCase()}: ${e.getAttribute('aria-label') || (e.labels && e.labels[0] ? e.labels[0].innerText : e.innerText) || ''}`; }),
  ping: () => 'läuft',
  api: (s, p) => s.page.request.get(s.url + p).then(r => r.text()), // nur für tests/qa_test.sh
  stop: () => 'Sitzung beendet',
};

function log(line) { fs.appendFileSync(LOG, `${new Date().toISOString().slice(11, 19)} ${line}\n`); }

async function serve() {
  const s = new Session();
  const quit = async code => { await s.stop(); fs.rmSync(SOCKET, { force: true }); process.exit(code); };
  process.on('SIGTERM', () => quit(0));
  try { await s.start(); } catch (e) { console.error(e.message); return quit(1); }

  let last = Promise.resolve(); // ein Befehl nach dem anderen
  net.createServer({ allowHalfOpen: true }, c => {
    let inp = '';
    c.on('error', () => {}); // Der Aufruf wurde abgebrochen, die Sitzung läuft weiter
    c.on('data', d => { inp += d; });
    c.on('end', () => {
      if (!inp) return; // Verbindung ohne Befehl
      last = last.then(async () => {
        const args = JSON.parse(inp);
        let r;
        try { r = { ok: true, text: await s.run(args) }; } catch (e) { r = { ok: false, text: e.message.split('\n')[0] }; }
        if (args.length) log(`${args.join(' ')} → ${args[0] === 'tree' ? 'ok' : r.text.split('\n')[0].slice(0, 160)} (Bild ${s.shots})`);
        c.end(JSON.stringify(r), () => { if (args[0] === 'stop') quit(0); });
      });
    });
  }).listen(SOCKET);
}

const args = process.argv.slice(2);
if (args[0] === 'serve') serve();
else if (!args.length || args[0] === 'help') console.log(HELP);
else send(args);
