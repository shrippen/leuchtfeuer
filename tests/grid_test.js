'use strict';
// Prüft das Verteilen der Kacheln (web/grid.js): Was richtig steht, wird nicht umgehängt, und die Seite wird dabei nie
// kürzer. Sonst springt sie nach oben, sobald sich darin etwas ändert: node tests/grid_test.js [grid.js]
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (cond, msg) => { console.log((cond ? 'ok     ' : 'FEHLER ') + msg); if (!cond) fails++; };
const GAP = 19.2, WIDTH = 1000; // drei Spalten

// So viel DOM, wie das Verteilen braucht. Jede Kachel hat eine feste Höhe, Zeilen und Spalten ergeben sich daraus.
let lowest = Infinity, moves = 0, view = null;
class El {
  constructor(cls = '', height = 0) { Object.assign(this, { className: cls, own: height, children: [], dataset: {}, style: {}, clientWidth: WIDTH }); }
  get classList() {
    const all = () => this.className.split(' ').filter(Boolean);
    return { contains: c => all().includes(c), toggle: (c, on) => { this.className = [...all().filter(x => x !== c), ...(on ? [c] : [])].join(' '); } };
  }
  get offsetHeight() {
    lowest = Math.min(lowest, view.shown());
    return this.real();
  }
  real() {
    const h = this.children.map(c => c.real());
    if (!h.length) return this.own;
    return this.classList.contains('mrow') ? Math.max(...h) : h.reduce((a, b) => a + b) + GAP * (h.length - 1);
  }
  shown() { return Math.max(this.real(), parseFloat(this.style.minHeight) || 0); }
  append(...kids) { kids.forEach(k => { moves++; if (k.parent) k.parent.children.splice(k.parent.children.indexOf(k), 1); k.parent = this; this.children.push(k); }); }
  replaceChildren() { this.children.forEach(c => { c.parent = null; }); this.children = []; moves++; }
  contains() { return false; }
  querySelectorAll() { return this.children.flatMap(c => c.children); } // nur ":scope > .mcol > *"
}

const grid = new El('grid');
view = new El();
view.append(grid);
const ctx = {
  document: { activeElement: null, documentElement: {}, createElement: () => new El() },
  getComputedStyle: () => ({ fontSize: '16px' }), $: () => view, $$: () => [grid],
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(process.argv[2] || path.join(__dirname, '..', 'src', 'leuchtfeuerd', 'web', 'grid.js'), 'utf8'), ctx);

const tiles = [400, 100, 300, 200, 120, 90].map(h => new El('card', h)), wide = new El('card wide-card', 50);
grid.append(...tiles.slice(0, 4), wide, ...tiles.slice(4));
const columns = row => row.children.map(c => c.children.map(x => tiles.indexOf(x)));

ctx.layoutGrids();
ok(grid.classList.contains('mason') && grid.children.length === 3 && grid.children[1] === wide, 'die breite Kachel trennt zwei Zeilen');
ok(JSON.stringify(columns(grid.children[0])) === '[[0],[1,3],[2]]', 'jede Kachel in der kürzesten Spalte');

moves = 0;
ctx.layoutGrids();
ok(moves === 0, 'nichts geändert: keine Kachel wird umgehängt');

tiles[1].own = 110; // eine Zeile mehr Text, die Verteilung bleibt richtig
ctx.layoutGrids();
ok(moves === 0, 'andere Höhe, gleiche Verteilung: keine Kachel wird umgehängt');

tiles[1].own = 350;
const before = view.real();
lowest = Infinity;
ctx.layoutGrids();
ok(JSON.stringify(columns(grid.children[0])) === '[[0],[1],[2,3]]', 'andere Verteilung: neu verteilt');
ok(lowest >= before, `beim Verteilen wird die Seite nicht kürzer (${Math.round(lowest)} von ${Math.round(before)})`);
ok(!view.style.minHeight, 'die Seite behält keine feste Höhe');

grid.clientWidth = 300;
ctx.layoutGrids();
ok(!grid.classList.contains('mason') && grid.children.length === 7, 'schmal: eine Spalte');
moves = 0;
ctx.layoutGrids();
ok(moves === 0, 'schmal: keine Kachel wird umgehängt');

// Player-Taste oder „Erlauben“ hat den Fokus: Neuzeichnen gibt ihn zurück, ohne die Seite dorthin zu blättern
const player = fs.readFileSync(path.join(__dirname, '../src/leuchtfeuerd/web/player.js'), 'utf8');
let how = 'nicht';
const page = vm.createContext({ $: () => ({ focus: o => { how = o && o.preventScroll ? 'ruhig' : 'springt'; } }) });
vm.runInContext(player.slice(player.indexOf('function holdControl')), page);
page.holdControl('[data-src]');
ok(how === 'ruhig', `Fokus nach dem Neuzeichnen: ${how}`);
process.exit(fails ? 1 : 0);
