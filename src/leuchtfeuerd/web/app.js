'use strict';
// Rahmen der Weboberfläche: Zeichnen der gewählten Seite, Aktualisierung, Ereignisstrom, Navigation.
// Die Seiten selbst stehen in pages/, Gemeinsames in core.js.

// ---------------------------------------------------------------- Rahmen
function renderTabs() {
  // Die Reiter stehen fest in index.html (Kante setzt dort einen gleitenden Indikator ein): nur Auswahl umschalten.
  const t = $(`#tabs [data-r="${route}"]`);
  if (t && t.getAttribute('aria-selected') !== 'true') t.click(); // Kantes Handler verschiebt den Indikator
  $$('#tabs button').forEach(b => { b.setAttribute('aria-selected', b.dataset.r === route); b.tabIndex = b.dataset.r === (t ? route : TABS[0][0]) ? 0 : -1; }); // Einrichtung: kein Reiter gewählt, der erste bleibt erreichbar
}
function render(changed = CHANGED.HERE) {
  if (!S || !CFG) return;
  renderTabs();
  const page = PAGES[route];
  SAVERS = [];
  renderRestart();
  const view = $('#view'), held = heldFocus(view, changed);
  view.innerHTML = page.view();
  page.bind();
  $('#page-title').innerHTML = pageTitle();
  showSavebar();
  renderBottomNav();
  layoutGrids(); // vor dem Fokus: Das Verteilen hängt die Kacheln um
  holdFocus(view, held);
}
const pageTitle = () => { const t = TABS.find(([r]) => r === route); return t ? T(t[1], t[2]) : T('Setup', 'Einrichtung'); };
// Kopfzeile und die laufende Aktualisierung der offenen Seite
let connShown = '';
function tick() {
  if (!S) return;
  const dev = S.device || {}, link = dev.link;
  const conn = !link ? esc(dev.model || '') : dev.linkOK ? T('connected', 'verbunden') : T(`${link} not reachable`, `${link} nicht erreichbar`);
  if (conn !== connShown) $('#conn').innerHTML = connShown = conn; // role="status": nur eine Änderung ansagen
  $$('#tabs [data-r="buttons"]').forEach(b => b.classList.toggle('hidden', !can('buttons')));
  if (route === 'buttons' && !can('buttons')) location.hash = '#/';
  $('#brand').textContent = S.name;
  document.title = S.name;
  renderUpdateHint();
  if (PAGES[route].tick) PAGES[route].tick();
}
const cfgSigOf = c => JSON.stringify({ ...c, settings: { ...c.settings, timers: 0 } });
const inFormFocus = () => { const e = document.activeElement; return !!e && $('#view').contains(e) && ['INPUT', 'SELECT', 'TEXTAREA'].includes(e.tagName); };
async function loadCfg() { CFG = await api('/api/settings'); cfgSig = cfgSigOf(CFG); dirty = false; }
// Einstellungen, die sich von außen ändern (zweiter Browser, Home Assistant, Datei), live nachführen,
// solange der Nutzer in der Ansicht nichts eingegeben hat
async function pollCfg() {
  const c = await api('/api/settings'), sig = cfgSigOf(c);
  if (sig === cfgSig) return;
  if (route !== 'overview' && (hasDraft() || inFormFocus())) return; // später erneut versuchen
  cfgSig = sig; CFG = c;
  if (route !== 'overview') { draft = {}; render(CHANGED.OUTSIDE); }
}
$('#view').addEventListener('input', e => { if (e.target.id !== 'vol' && e.target.id !== 'vol2') { dirty = true; markDirty(e.target); } });
$('#view').addEventListener('change', e => { if (e.target.id !== 'vol' && e.target.id !== 'vol2') { dirty = true; markDirty(e.target); } });
$('#view').addEventListener('click', e => { const t = e.target.closest('.switch, .seg button, .a-day, .chip[data-set], #r-add, #a-add, #b-add, #bi-add, #rq-add, [data-rsadd], [data-geo], .ring-pick [data-led]'); if (t) markDirty(t); }, true);
// Mit den Änderungen verschwindet die Leiste und mit ihr der Fokus: zurück in das Feld, aus dem er kam
const LEFT = { SAVE: 'save', DISCARD: 'discard' };
let beforeSavebar = {}, byKey = false;
$('#savebar').addEventListener('focusin', e => {
  const from = e.relatedTarget;
  if ($('#view').contains(from)) {
    // Verwerfen kann Einträge zurückbringen: Hinter derselben Nummer steckt dann der Knopf eines anderen
    const back = from.tagName === 'BUTTON' ? CHANGED.OUTSIDE : CHANGED.HERE;
    beforeSavebar = { [LEFT.SAVE]: heldFocus($('#view'), CHANGED.HERE, from), [LEFT.DISCARD]: heldFocus($('#view'), back, from) };
  }
  byKey = e.target.matches(':focus-visible');
});
function leaveSavebar(how) {
  // nur mit der Tastatur: Nach einem Tipp aufs Handy klappte sonst dessen Tastatur auf
  if (!byKey || dirtySavers.size) return;
  holdFocus($('#view'), beforeSavebar[how]);
  if (!$('#view').contains(document.activeElement)) $('#page-title').focus();
  beforeSavebar = {};
}
$('#sb-save').onclick = saveAll;
$('#sb-discard').onclick = discardAll;
async function refresh() { S = await api('/api/status'); tick(); }
// Live-Zustand über Server-Sent Events (/api/events): Status bei jeder Änderung und alle 10 s, "settings" bei geänderten
// Einstellungen. Timer und Schlummertimer zählt die Seite selbst herunter. Fällt der Strom aus, fragt sie alle 5 s ab
// und versucht es später erneut.
let es = null, pollTimer = null;
function connectEvents() {
  if (!window.EventSource) { pollTimer = pollTimer || setInterval(() => refresh().catch(() => {}), 5000); return; }
  es = new EventSource('/api/events');
  es.addEventListener('status', ev => {
    S = JSON.parse(ev.data); tick();
    if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
  });
  es.addEventListener('settings', () => pollCfg().catch(() => {}));
  es.onerror = () => {
    $('#conn').textContent = connShown = '…';
    es.close(); es = null;
    fetch('/api/status').then(r => { if (r.status === 401) location.reload(); }).catch(() => {});
    if (!pollTimer) pollTimer = setInterval(() => refresh().catch(() => {}), 5000);
    setTimeout(connectEvents, 8000);
  };
}
setInterval(() => {
  if (!S) return;
  let ch = false;
  S.timers.forEach(t => { if (t.remaining > 0 && !t.paused) { t.remaining--; ch = true; } });
  if (S.sleepSecs > 1) { S.sleepSecs--; ch = true; }
  if (ch) tick();
}, 1000);
async function start() {
  try { await loadCfg(); await refresh(); } catch (e) { toast(friendly(e.message), 'error'); return; }
  // frische Installation: erst der Einrichtungsassistent
  if (CFG.settings.setupDone === false && !location.hash.startsWith('#/setup')) history.replaceState(null, '', '#/setup');
  onHash(); connectEvents();
}
let lastHash = location.hash;
function onHash(ev) {
  const [r, sub] = (location.hash.replace(/^#\/?/, '') || 'overview').split('/');
  const nr = PAGES[r] ? r : 'overview';
  if (unsaved() && (nr !== route || (sub || '') !== (setSub || '')) && !confirm(tt('There are unsaved changes. Leave without saving?', 'Es gibt ungespeicherte Änderungen. Ohne Speichern verlassen?'))) {
    history.replaceState(null, '', lastHash || '#/'); return;
  }
  lastHash = location.hash;
  dirtySavers.clear(); dropUndo();
  Object.values(PAGES).forEach(p => p.leave && p.leave(nr));
  if (PAGES[nr].enter) PAGES[nr].enter(sub);
  route = nr; draft = {}; dirty = false; render();
  window.scrollTo(0, 0);
  // Der angeklickte Verweis ist mit der alten Seite verschwunden: Bildschirmleser lesen ab der Überschrift weiter
  if (ev && document.activeElement === document.body) $('#page-title').focus();
}
$$('#tabs button').forEach(b => b.addEventListener('click', () => { const h = '#/' + (b.dataset.r === 'overview' ? '' : b.dataset.r); if (location.hash.split('/').slice(0, 2).join('/') !== h) location.hash = h; }));
// Handy: Leiste unten mit den täglichen Seiten, der Rest unter „Mehr“ (Kante .bottom-nav, nur unter 640 px sichtbar)
const NAV_MAIN = [['overview', 'home', 'Overview', 'Übersicht'], ['radio', 'radio', 'Radio', 'Radio'], ['alarms', 'clock', 'Alarms', 'Wecker'], ['settings', 'cog', 'Settings', 'Einstellung']];
function renderBottomNav() {
  const more = TABS.filter(([r]) => !NAV_MAIN.some(n => n[0] === r) && (r !== 'buttons' || can('buttons')));
  $('#bnav').innerHTML = NAV_MAIN.map(([r, ic, en, de]) => `<a href="#/${r === 'overview' ? '' : r}" ${route === r ? 'aria-current="page"' : ''}>${ico(ic)}${T(en, de)}</a>`).join('')
    + `<details class="dropdown"><summary ${more.some(([r]) => r === route) ? 'aria-current="page"' : ''}>${ico('more')}${T('More', 'Mehr')}</summary><ul class="menu">${more.map(([r, en, de]) => `<li><a href="#/${r}" ${route === r ? 'aria-current="page"' : ''}>${T(en, de)}</a></li>`).join('')}</ul></details>`;
  $$('#bnav .menu a').forEach(a => a.addEventListener('click', () => $('#bnav details').removeAttribute('open')));
}
// offene Hilfen schließen, wenn woanders geklickt wird
document.addEventListener('click', e => $$('details.help[open], #bnav details[open]').forEach(d => { if (!d.contains(e.target)) d.removeAttribute('open'); }));
document.addEventListener('keydown', e => {
  if (e.key !== 'Escape') return;
  $$('details.help[open], #bnav details[open]').forEach(d => { d.removeAttribute('open'); if (d.contains(document.activeElement)) $('summary', d).focus(); });
});
// Reiter: Pfeiltasten, Pos1 und Ende wechseln die Seite, Tab springt zum gewählten und dann in den Inhalt
$('#tabs').addEventListener('keydown', e => {
  const tabs = $$('#tabs button').filter(b => !b.classList.contains('hidden')), i = tabs.indexOf(e.target), n = tabs.length;
  const to = { ArrowRight: (i + 1) % n, ArrowLeft: (i + n - 1) % n, Home: 0, End: n - 1 }[e.key];
  if (i < 0 || to === undefined || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
  e.preventDefault();
  tabs[to].focus();
  tabs[to].click();
});
window.addEventListener('hashchange', onHash);
new MutationObserver(() => render()).observe(document.documentElement, { attributes: true, attributeFilter: ['lang'] });
// Kachel-Seiten: jede Kachel in die jeweils kürzeste Spalte. CSS-Spalten balancieren nur die Höhen und lassen eine Spalte
// leer, sobald eine Kachel so hoch ist wie die übrigen zusammen (Briefing, Einstellungen). Spaltenzahl nach Breite (je 300 px).
let laying = false, laidWidth = 0;
function layoutGrids() {
  const view = $('#view'); if (!view) return;
  laying = true;
  const held = document.activeElement;
  laidWidth = view.clientWidth;
  const gap = 1.2 * parseFloat(getComputedStyle(document.documentElement).fontSize);
  $$('.grid:not(.kpis)', view).forEach(g => {
    const fit = Math.max(1, Math.floor((g.clientWidth + gap) / (300 + gap)));
    const items = [];
    [...g.children].forEach(c => c.classList.contains('mrow') ? c.querySelectorAll(':scope > .mcol > *').forEach(x => items.push(x)) : items.push(c));
    const n = Math.min(fit, items.filter(x => !x.classList.contains('wide-card')).length || 1); // nie mehr Spalten als Kacheln
    items.forEach((x, i) => { if (x.dataset.mi === undefined) x.dataset.mi = i; });
    items.sort((a, b) => a.dataset.mi - b.dataset.mi);
    g.replaceChildren();
    g.classList.toggle('mason', n > 1);
    if (n === 1) { g.append(...items); return; }
    let cols = null;
    items.forEach(x => {
      if (x.classList.contains('wide-card')) { cols = null; g.append(x); return; }
      if (!cols) {
        const row = document.createElement('div'); row.className = 'mrow';
        cols = Array.from({ length: n }, () => { const c = document.createElement('div'); c.className = 'mcol'; row.append(c); return c; });
        g.append(row);
      }
      cols.reduce((a, b) => b.offsetHeight < a.offsetHeight ? b : a).append(x);
    });
  });
  laying = false;
  if (held && held !== document.activeElement && view.contains(held)) held.focus({ preventScroll: true });
}
const gridObs = new MutationObserver(() => { if (laying) return; layoutGrids(); gridObs.takeRecords(); });
if ($('#view')) {
  gridObs.observe($('#view'), { childList: true, subtree: true });
  new ResizeObserver(() => { if ($('#view').clientWidth !== laidWidth) requestAnimationFrame(layoutGrids); }).observe($('#view'));
}
start();
