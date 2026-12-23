'use strict';
// Prüft das Nachführen einer gezeichneten Ansicht (web/redraw.js): Elemente bleiben dieselben, damit Tastatur und
// Bildschirmleser ihre Stelle behalten: node tests/redraw_test.js
const fs = require('fs');
const path = require('path');
const vm = require('vm');

let fails = 0;
const ok = (cond, msg) => { console.log((cond ? 'ok     ' : 'FEHLER ') + msg); if (!cond) fails++; };

const doc = { activeElement: null };
const ctx = { document: doc, CSS: { escape: s => s } };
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
  get tagName() { return this.nodeName; }
  get disabled() { return 'disabled' in this.map; }
  get parentElement() { return this.parent || null; }
  // Auswahl wie im Browser, so weit redraw.js sie braucht: "#id", ".klasse", TAG[data-x="y"], mit Komma getrennt
  is(css) {
    return css.split(',').some(s => {
      const [, tag, id, cls, attrs] = /^\s*(\w*)(?:#([\w-]+))?(?:\.([\w-]+))?((?:\[[^\]]+\])*)\s*$/.exec(s);
      return this.nodeType === 1 && (!tag || tag.toUpperCase() === this.nodeName) && (!id || id === this.id) && (!cls || (this.map.class || '').split(' ').includes(cls)) &&
        [...attrs.matchAll(/\[([\w-]+)(?:="([^"]*)")?\]/g)].every(([, k, v]) => k in this.map && (v === undefined || this.map[k] === v));
    });
  }
  querySelectorAll(css) { return this.childNodes.filter(n => n.nodeType === 1).flatMap(n => [...(n.is(css) ? [n] : []), ...n.querySelectorAll(css)]); }
  querySelector(css) { return this.querySelectorAll(css)[0] || null; }
  closest(css) { return this.is(css) ? this : this.parent ? this.parent.closest(css) : null; }
  contains(n) { for (; n; n = n.parent) { if (n === this) return true; } return false; }
  focus() { doc.activeElement = this; }
  hasAttribute(k) { return k in this.map; }
  getAttribute(k) { return k in this.map ? this.map[k] : null; }
  setAttribute(k, v) { this.map[k] = v; }
  removeAttribute(k) { delete this.map[k]; }
  append(n) { this.insertBefore(n, null); }
  insertBefore(n, at) { n.remove(); n.parent = this; this.childNodes.splice(at ? this.childNodes.indexOf(at) : this.childNodes.length, 0, n); }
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

// Der Timer mit dem Fokus ist weg: Der Fokus geht an das, was drumherum geblieben ist, und bleibt dort
const list2 = (...kids) => new Node('DIV', { id: 'c' }, [new Node('BUTTON', { id: 'x' }), new Node('DIV', { class: 'list', id: 'l' }, kids)]);
const box2 = list2(timer('t1', '0:09'), timer('t2', '5:00'));
const patched = to => { const real = ctx.document.createElement; ctx.document.createElement = () => ({ set innerHTML(_) {}, content: to }); ctx.patch(box2, ''); ctx.document.createElement = real; };
box2.querySelector('#l').childNodes[0].childNodes[1].focus();
patched(list2(timer('t2', '4:59')));
ok(doc.activeElement && doc.activeElement.id === 'l', 'abgebrochener Timer: Fokus auf der Liste');
doc.activeElement.setAttribute('tabindex', '-1');
patched(list2(timer('t2', '4:58')));
ok(box2.querySelector('#l').hasAttribute('tabindex'), 'die Liste behält den Fokus beim Nachführen');
doc.activeElement = null;
patched(list2(timer('t2', '4:57')));
ok(!box2.querySelector('#l').hasAttribute('tabindex'), 'ohne Fokus fällt tabindex wieder weg');

const row = new Node('DIV', {}, [new Node('BUTTON', { id: 'mute', 'aria-checked': 'false', disabled: '' }), new Node('INPUT', { id: 'vol', value: '30' })]);
const [mute, vol] = row.childNodes;
vol.value = '45'; // von Hand bewegt
ctx.patchKids(row, new Node('DIV', {}, [new Node('BUTTON', { id: 'mute', 'aria-checked': 'true' }), new Node('INPUT', { id: 'vol', value: '50' })]));
ok(row.childNodes[0] === mute && mute.map['aria-checked'] === 'true' && !('disabled' in mute.map), 'Attribute nachgeführt, alte entfernt');
ok(row.childNodes[1] === vol && vol.value === '50', 'Regler zeigt den neuen Wert');

ctx.patchKids(row, new Node('DIV', {}, [new Node('BUTTON', { id: 'stop' }), new Node('INPUT', { id: 'vol', value: '50' })]));
ok(row.childNodes[0] !== mute && row.childNodes[0].id === 'stop' && row.childNodes[1] === vol, 'andere id: ersetzt, der Nachbar bleibt');

// Ein Knopf darf nie zu einem anderen werden, sonst löst Enter etwas Falsches aus
const button2 = data => new Node('BUTTON', data);
const row2 = (...data) => new Node('DIV', {}, [new Node('DIV', { class: 'row' }, data.map(button2))]);
const cases = [
  ['Kopplung: „Erlauben“ wird nicht „Abbrechen“', [{ 'data-ssp': 'allow' }, { 'data-ssp': 'cancel' }], [{ 'data-ssp': 'cancel' }], 1, 0],
  ['Knopf davor kommt dazu', [{ 'data-sleep': '30' }], [{ 'data-amove': '60', 'data-id': 'a' }, { 'data-sleep': '30' }], 0, 1],
  ['Lieblingssender: der Sender davor ist gelöscht', [{ 'data-fav': 'a' }, { 'data-fav': 'b' }], [{ 'data-fav': 'b' }], 1, 0],
  ['Player: davor und danach kommt einer dazu', [{ 'data-src': 'bt', 'data-slot': 'toggle', 'data-ctl': 'pause' }], [{ 'data-src': 'bt', 'data-slot': 'previous', 'data-ctl': 'previous' }, { 'data-src': 'bt', 'data-slot': 'toggle', 'data-ctl': 'play' }, { 'data-src': 'bt', 'data-slot': 'next', 'data-ctl': 'next' }], 0, 1],
];
for (const [name, from, to, was, is] of cases) {
  const v = row2(...from), before = [...v.childNodes[0].childNodes];
  ctx.patchKids(v, row2(...to));
  const after = v.childNodes[0].childNodes;
  ok(after.length === to.length && to.every((d, i) => Object.entries(d).every(([k, x]) => after[i].map[k] === x)), name + ': Reihenfolge stimmt');
  ok(after[is] === before[was] && before.every((b, i) => i === was || !after.includes(b)), name + ': nur derselbe Knopf bleibt');
}
const box = new Node('DIV', {}, [new Node('P', {}, [text('Radio')]), new Node('DIV', { class: 'row' }, [button2({ id: 'br-go' })])]), briefing = box.childNodes[1].childNodes[0];
ctx.patchKids(box, new Node('DIV', {}, [new Node('DIV', { class: 'callout' }), new Node('DIV', { class: 'row' }, [button2({ id: 'a-stop' })]), new Node('P', {}, [text('Radio')]), new Node('DIV', { class: 'row' }, [button2({ id: 'br-go' })])]));
ok(box.childNodes.length === 4 && box.childNodes[3].childNodes[0] === briefing, 'ein Wecker beginnt zu klingeln: der Knopf darunter bleibt');

// Seite neu aufgebaut: Der Fokus kehrt nur zu dem Knopf zurück, der dasselbe tut, sonst zum Eintrag oder zur Liste
const entry = (i, name, key, off = '') => new Node('DIV', { class: 'item', ...(key ? { 'data-key': key } : {}) }, ['up', 'down', 'del'].map(what => new Node('BUTTON', { ['data-' + what]: String(i), name: what + ' ' + name, ...(what === off ? { disabled: '' } : {}) })));
const page = (...items) => new Node('MAIN', { id: 'view' }, [new Node('DIV', { id: 'list' }, items)]);
const focusAfter = (from, to, button, changed) => {
  from.querySelectorAll('button').find(b => b.map.name === button).focus();
  const held = ctx.heldFocus(from, changed);
  doc.activeElement = null;
  ctx.holdFocus(to, held);
  const e = doc.activeElement;
  return !e ? 'nichts' : e.map.name || (e.map.class ? 'Eintrag' : e.id);
};
const { HERE, OUTSIDE } = vm.runInContext('CHANGED', ctx);
const focusCases = [
  ['Eintrag davor von außen gelöscht, mit Kennung', page(entry(0, 'A', 'a'), entry(1, 'B', 'b')), page(entry(0, 'B', 'b')), 'del B', OUTSIDE, 'del B'],
  ['Eintrag davor von außen gelöscht, nur Nummern', page(entry(0, 'A'), entry(1, 'B'), entry(2, 'C')), page(entry(0, 'B'), entry(1, 'C')), 'del B', OUTSIDE, 'list'],
  ['eigener Eintrag von außen gelöscht', page(entry(0, 'A', 'a'), entry(1, 'B', 'b')), page(entry(0, 'A', 'a')), 'del B', OUTSIDE, 'list'],
  ['selbst verschoben: Fokus folgt', page(entry(0, 'A', 'a'), entry(1, 'B', 'b'), entry(2, 'C', 'c')), page(entry(0, 'A', 'a'), entry(1, 'C', 'c'), entry(2, 'B', 'b')), 'up C', HERE, 'up C'],
  ['ganz unten angekommen: nie „Löschen“', page(entry(0, 'A', 'a'), entry(1, 'B', 'b')), page(entry(0, 'B', 'b'), entry(1, 'A', 'a', 'down')), 'down A', HERE, 'Eintrag'],
  ['Knopf von außen gesperrt: nie „Löschen“', page(entry(0, 'A', 'a')), page(entry(0, 'A', 'a', 'down')), 'down A', OUTSIDE, 'Eintrag'],
  ['nur Nummern, selbst geändert: derselbe Platz', page(entry(0, 'A'), entry(1, 'B')), page(entry(0, 'A'), entry(1, 'B')), 'del B', HERE, 'del B'],
];
for (const [name, from, to, button, changed, want] of focusCases) {
  const got = focusAfter(from, to, button, changed);
  ok(got === want, `${name}: ${got}`);
}

// Zwei Rechner wollen das Mikrofon hören, der Fokus liegt auf „Erlauben“ des ersten. Ist seine Anfrage weg, darf der
// Fokus nicht auf dem zweiten landen: Enter gäbe sonst einem fremden Rechner das Mikrofon frei
const ask = ip => new Node('DIV', { class: 'callout' }, [new Node('P', {}, [text(ip)]), new Node('DIV', { class: 'row' }, [new Node('BUTTON', { 'data-voice-allow': ip }, [text('Erlauben')])])]);
const voice = new Node('DIV', { id: 'c-voice' }, [ask('192.0.2.1'), ask('192.0.2.2')]);
const patchVoice = (...asks) => { const real = ctx.document.createElement; ctx.document.createElement = () => ({ set innerHTML(_) {}, content: new Node('DIV', {}, asks) }); ctx.patch(voice, ''); ctx.document.createElement = real; };
const allow = voice.querySelectorAll('BUTTON')[0];
allow.focus();
patchVoice(ask('192.0.2.1'), ask('192.0.2.2'), ask('192.0.2.3'));
ok(doc.activeElement === allow && allow.dataset['voice-allow'] === '192.0.2.1', 'Mikrofon: „Erlauben“ behält beim Nachführen Fokus und Adresse');
patchVoice(ask('192.0.2.2'), ask('192.0.2.3'));
ok(doc.activeElement !== allow && doc.activeElement.nodeName !== 'BUTTON', 'Mikrofon: Anfrage weg, der Fokus geht an keine andere Freigabe');
process.exit(fails ? 1 : 0);
