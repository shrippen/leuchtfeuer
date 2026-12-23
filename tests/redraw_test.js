'use strict';
// Prüft das Nachführen einer gezeichneten Ansicht (web/redraw.js): Elemente bleiben dieselben, damit Tastatur und
// Bildschirmleser ihre Stelle behalten: node tests/redraw_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (cond, msg) => { console.log((cond ? 'ok     ' : 'FEHLER ') + msg); if (!cond) fails++; };

const ctx = { document: {} };
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(path.join(__dirname, '..', 'src', 'leuchtfeuerd', 'web', 'redraw.js'), 'utf8'), ctx);

// So viel DOM, wie das Nachführen braucht
class Node {
  constructor(name, attrs = {}, kids = []) {
    Object.assign(this, { nodeName: name, nodeType: name === '#text' ? 3 : 1, map: { ...attrs }, childNodes: [] });
    this.value = attrs.value || '';
    kids.forEach(k => this.append(k));
  }
  get id() { return this.map.id || ''; }
  get dataset() { return Object.fromEntries(Object.entries(this.map).filter(([k]) => k.startsWith('data-')).map(([k, v]) => [k.slice(5), v])); }
  get attributes() { return Object.entries(this.map).map(([name, value]) => ({ name, value })); }
  hasAttribute(k) { return k in this.map; }
  getAttribute(k) { return k in this.map ? this.map[k] : null; }
  setAttribute(k, v) { this.map[k] = v; }
  removeAttribute(k) { delete this.map[k]; }
  append(n) { n.remove(); n.parent = this; this.childNodes.push(n); }
  remove() { if (this.parent) this.parent.childNodes.splice(this.parent.childNodes.indexOf(this), 1); this.parent = null; }
  replaceWith(n) { n.remove(); n.parent = this.parent; this.parent.childNodes.splice(this.parent.childNodes.indexOf(this), 1, n); this.parent = null; }
}
const text = s => Object.assign(new Node('#text'), { nodeValue: s });
const timer = (id, left) => new Node('DIV', {}, [text(left), new Node('BUTTON', { 'data-tcancel': id }, [text('x')])]);
const card = (...kids) => new Node('DIV', { id: 'c-time' }, kids);

const live = card(timer('t1', '0:09'), timer('t2', '5:00'));
const [first, second] = live.childNodes, button = second.childNodes[1];
ctx.patchKids(live, card(timer('t1', '0:08'), timer('t2', '4:59')));
ok(live.childNodes[0] === first && live.childNodes[1].childNodes[1] === button, 'gleicher Aufbau: Elemente bleiben');
ok(first.childNodes[0].nodeValue === '0:08' && second.childNodes[0].nodeValue === '4:59', 'gleicher Aufbau: Text nachgeführt');

ctx.patchKids(live, card(timer('t2', '4:51')));
ok(live.childNodes.length === 1 && live.childNodes[0].childNodes[1] === button, 'Timer 1 ist weg: der Knopf von Timer 2 bleibt derselbe');
ok(button.dataset.tcancel === 't2', 'der Knopf gehört noch zu Timer 2');

ctx.patchKids(live, card(timer('t2', '4:50'), timer('t3', '1:00')));
ok(live.childNodes.length === 2 && live.childNodes[0].childNodes[1] === button, 'neuer Timer: der alte Knopf bleibt');

const row = new Node('DIV', {}, [new Node('BUTTON', { id: 'mute', 'aria-checked': 'false', disabled: '' }), new Node('INPUT', { id: 'vol', value: '30' })]);
const [mute, vol] = row.childNodes;
vol.value = '45'; // von Hand bewegt
ctx.patchKids(row, new Node('DIV', {}, [new Node('BUTTON', { id: 'mute', 'aria-checked': 'true' }), new Node('INPUT', { id: 'vol', value: '50' })]));
ok(row.childNodes[0] === mute && mute.map['aria-checked'] === 'true' && !('disabled' in mute.map), 'Attribute nachgeführt, alte entfernt');
ok(row.childNodes[1] === vol && vol.value === '50', 'Regler zeigt den neuen Wert');

ctx.patchKids(row, new Node('DIV', {}, [new Node('BUTTON', { id: 'stop' }), new Node('INPUT', { id: 'vol', value: '50' })]));
ok(row.childNodes[0] !== mute && row.childNodes[0].id === 'stop' && row.childNodes[1] === vol, 'andere id: ersetzt, der Nachbar bleibt');
process.exit(fails ? 1 : 0);
