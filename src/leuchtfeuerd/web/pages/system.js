'use strict';
// Seite „system“ der Weboberfläche: Aufbau, Bedienung und laufende Aktualisierung; trägt sich unten in PAGES ein.

let tokensList = null, sshKeys = null, newToken = '', logES = null, logLines = [], logSvc = '', logFilter = '', logNames = [];
const DNS_UI = { T, tt, fld };
const DNS_HINTS = {
  cloudflare: ['API token with the permission Zone > DNS > Edit, ideally limited to this zone (My Profile > API Tokens).', 'API-Token mit der Berechtigung Zone > DNS > Bearbeiten, am besten nur für diese Zone (Mein Profil > API-Token).'],
  hetzner: ['API token of the project with the zone, permission read & write (Hetzner Console > project > Security > API tokens).', 'API-Token des Projekts mit der Zone, Berechtigung Lesen & Schreiben (Hetzner Console > Projekt > Sicherheit > API-Token).'],
  desec: ['Token from deSEC (Token management), ideally limited to this domain.', 'Token aus deSEC (Token-Verwaltung), am besten nur für diese Domain.'],
  netcup: ['Customer control panel > Master data > API: customer number, API key and API password. netcup takes up to 15 minutes to publish changes, so the first certificate needs some patience.', 'Kundencontrolpanel > Stammdaten > API: Kundennummer, API-Schlüssel und API-Passwort. netcup veröffentlicht Änderungen erst nach bis zu 15 Minuten, das erste Zertifikat braucht also etwas Geduld.'],
  gandi: ['Personal Access Token from Gandi (Account > Security > Personal Access Tokens) with the permission to manage domain records.', 'Personal Access Token von Gandi (Konto > Sicherheit > Personal Access Tokens) mit der Berechtigung, Domain-Einträge zu verwalten.'],
  porkbun: ['API key and secret API key (Account > API Access); switch on API access for the domain.', 'API-Schlüssel und geheimer API-Schlüssel (Konto > API-Zugang); den API-Zugang für die Domain einschalten.'],
  namecheap: ['API user and API key (Profile > Tools > API Access). The public IP address of your network must be on the API allow list.', 'API-Benutzer und API-Schlüssel (Profil > Tools > API-Zugang). Die öffentliche IP-Adresse deines Netzes muss in der API-Freigabeliste stehen.'],
  acmedns: ['Account from /register on your ACME-DNS server. Set _acme-challenge of your domain by CNAME to <subdomain>.<server domain>; the speaker only changes that one record.', 'Konto von /register auf deinem ACME-DNS-Server. _acme-challenge deiner Domain per CNAME auf <Subdomain>.<Server-Domain> setzen; der Lautsprecher ändert nur diesen einen Eintrag.'],
};
const cnameHint = (d, a) => d && a ? `${T('DNS record at your domain', 'Eintrag bei deiner Domain')}: _acme-challenge.${esc(d.trim())}. CNAME ${esc(a.trim().replace(/\.$/, ''))}.` : '';
const DNS_TOKEN_LABEL = { netcup: ['API key', 'API-Schlüssel'], porkbun: ['API key', 'API-Schlüssel'], namecheap: ['API key', 'API-Schlüssel'], acmedns: ['Password', 'Passwort'] };
const dnsTokenLabel = p => T(...(DNS_TOKEN_LABEL[p] || ['API token', 'API-Token']));
const dnsHint = p => DNS_HINTS[p] ? T(...DNS_HINTS[p]) : '';
function httpsStatusHTML() {
  const h = S.https || {};
  if (!h.mode) return `<p class="mono small">${T('Off: the web interface uses HTTP only.', 'Aus: die Weboberfläche nutzt nur HTTP.')}</p>`;
  if (h.mode === 'on') return `<p class="mono small">${T('On, own certificate.', 'An, eigenes Zertifikat.')}</p>`;
  const until = h.notAfter ? new Date(h.notAfter).toLocaleDateString() : '';
  const ok = h.notAfter ? `<p class="mono small">${T('Let\'s Encrypt certificate for', 'Let\'s-Encrypt-Zertifikat für')} ${esc(h.domain)}${h.issuer ? ' (' + esc(h.issuer) + ')' : ''}, ${T('valid until', 'gültig bis')} ${esc(until)}${h.staging ? ' · ' + T('test certificate', 'Test-Zertifikat') : ''}</p>` : '';
  if (h.state === 'error') return ok + `<div class="callout callout-warn">${T('Let\'s Encrypt failed', 'Let\'s Encrypt gescheitert')}: ${esc(errMsg(h.error))}${h.notAfter ? '' : ' ' + T('- the own certificate is used meanwhile.', '- bis dahin gilt das eigene Zertifikat.')}</div>`;
  if (!h.notAfter) return `<p class="mono small">${T('Fetching the certificate from Let\'s Encrypt …', 'Zertifikat wird bei Let\'s Encrypt abgeholt …')}</p>`;
  return ok;
}
// frisch angelegter Schlüssel mit Kopierknopf (auch Seite Home Assistant)
const newKeyHTML = key => key ? `<div class="callout"><b>${T('New key - shown only now:', 'Neuer Schlüssel - nur jetzt sichtbar:')}</b><div class="log" id="tk-new">${esc(key)}</div><div class="row"><button class="btn btn-outline btn-sm" id="tk-copy">${ico('copy')}${T('Copy', 'Kopieren')}</button></div></div>` : '';
function bindNewKey(key) {
  const cp = $('#tk-copy'); if (cp) cp.onclick = () => { navigator.clipboard ? navigator.clipboard.writeText(key).then(() => toast(tt('Copied', 'Kopiert'), 'ok')) : toast(key); };
}
const deleteKeyQuestion = name => tt(`Delete the key “${name}”? Programs using it lose access.`, `Den Schlüssel „${name}“ löschen? Programme damit verlieren den Zugang.`);
function apiKeysHTML() {
  return `<div class="card" data-tier="yellow"><h3>${T('API keys', 'API-Schlüssel')}${hp('apikey')}</h3>
    <p>${T('For Home Assistant, scripts, other speakers and Prometheus: header "Authorization: Bearer &lt;key&gt;". "read" may only read (status, metrics). Keys cannot manage access. See docs/API.md.', 'Für Home Assistant, Skripte, andere Lautsprecher und Prometheus: Kopfzeile „Authorization: Bearer &lt;Schlüssel&gt;“. „lesen“ darf nur lesen (Status, Metriken). Schlüssel können den Zugang nicht verwalten. Siehe docs/API.md.')}</p>
    ${newKeyHTML(newToken)}
    <div class="list" id="tk-list">${tokensList ? tokensList.map(k => `<div class="item"><div><div class="t">${esc(k.name)} <span class="pill" data-state="${k.scope === 'full' ? 'pending' : 'applied'}">${k.scope === 'full' ? T('full', 'voll') : T('read', 'lesen')}</span></div>
      <div class="s">${T('created', 'angelegt')} ${new Date(k.created).toLocaleDateString()} · ${k.lastUsed && k.lastUsed > '0001-01-02' ? T('last used', 'zuletzt benutzt') + ' ' + new Date(k.lastUsed).toLocaleString() : T('never used', 'nie benutzt')}</div></div>
      <button class="btn btn-outline btn-sm" data-tkdel="${esc(k.id)}" aria-label="${tt('Delete', 'Löschen')}">${ico('trash')}</button></div>`).join('') || `<p class="small">${T('No keys.', 'Keine Schlüssel.')}</p>` : `<p>${T('Loading …', 'Lädt …')}</p>`}</div>
    <div class="row"><label class="sr-only" for="tk-name">${tt('Name of the key', 'Name des Schlüssels')}</label><input class="input" id="tk-name" placeholder="${tt('Name, e.g. Home Assistant', 'Name, z. B. Home Assistant')}" style="flex:1 1 100%">
      ${seg('tk-scope', [['full', 'full', 'voll'], ['read', 'read', 'lesen']], 'full')}
      <button class="btn btn-accent btn-sm" id="tk-add">${ico('key')}${T('Create', 'Anlegen')}</button></div></div>`;
}
function sshKeysHTML() {
  return `<div class="card" data-tier="yellow"><h3>${T('SSH keys', 'SSH-Schlüssel')}</h3>
    <p>${T('Public keys that may log in as root (ed25519, ECDSA or RSA). Active within 30 seconds. The last key stays, so access is never lost.', 'Öffentliche Schlüssel, die sich als root anmelden dürfen (ed25519, ECDSA oder RSA). Gilt binnen 30 Sekunden. Der letzte Schlüssel bleibt, damit der Zugang nie verloren geht.')}</p>
    <div class="list" id="ssh-list">${sshKeys ? sshKeys.map(k => `<div class="item"><div><div class="t">${esc(k.comment || k.type)}</div><div class="s">${esc(k.type)} · ${esc(k.fingerprint)}</div></div>
      <button class="btn btn-outline btn-sm" data-sshdel="${esc(k.fingerprint)}" ${sshKeys.length > 1 ? '' : 'disabled'} aria-label="${tt('Delete', 'Löschen')}">${ico('trash')}</button></div>`).join('') : `<p>${T('Loading …', 'Lädt …')}</p>`}</div>
    <div class="field"><label for="ssh-new">${T('Add public key (one line from .pub)', 'Öffentlichen Schlüssel hinzufügen (eine Zeile aus der .pub)')}</label><textarea class="input mono" id="ssh-new" rows="2" placeholder="ssh-ed25519 AAAA… name@rechner"></textarea></div>
    <div class="row"><button class="btn btn-accent btn-sm" id="ssh-add">${ico('plus')}${T('Add', 'Hinzufügen')}</button></div></div>`;
}
function passwordHTML() {
  return `<div class="card"><h3>${T('Web password', 'Web-Passwort')}</h3>
    <p>${T('At least 6 characters. Stored only as a salted hash. Changing it signs out every browser.', 'Mindestens 6 Zeichen. Wird nur als gesalzener Hash gespeichert. Ein Wechsel meldet alle Browser ab.')}</p>
    <div class="field"><label for="pw">${T('New password', 'Neues Passwort')}</label><input class="input" id="pw" type="password" autocomplete="new-password"></div>
    <div class="row"><button class="btn btn-accent btn-sm" id="pw-save">${ico('save')}${T('Change', 'Ändern')}</button><button class="btn btn-outline btn-sm" id="logout">${T('Sign out', 'Abmelden')}</button></div></div>`;
}
function httpsCardHTML(HS) {
  return `<div class="card" data-tier="cyan" data-nodirty><h3>HTTPS${hp('https')}</h3>
    <div id="hs-st">${httpsStatusHTML()}</div>
    ${seg('hs-mode', [['', 'Off', 'Aus'], ['on', 'Own certificate', 'Eigenes Zertifikat'], ['acme', 'Let\'s Encrypt', 'Let\'s Encrypt']], HS.mode || '')}
    <div id="hs-on" class="stack ${HS.mode ? '' : 'hidden'}">${fld('hs-port', 'HTTPS port', 'HTTPS-Port', HS.port || 443, 'type="number" min="1" max="65535"')}</div>
    <div id="hs-acme" class="stack ${HS.mode === 'acme' ? '' : 'hidden'}">
      ${fld('hs-domain', 'Domain name', 'Domainname', HS.domain || '', 'placeholder="lautsprecher.example.de" autocomplete="off"', 'acmedomain')}
      ${fld('hs-email', 'E-mail for Let\'s Encrypt (optional)', 'E-Mail für Let\'s Encrypt (optional)', HS.email || '', 'type="email" autocomplete="off"')}
      <div class="field"><label for="hs-dns">${T('DNS provider', 'DNS-Anbieter')}</label><select class="select" id="hs-dns"><option value="">${tt('Choose …', 'Wählen …')}</option>${(CFG.dnsProviders || []).map(d => `<option value="${d.id}" ${d.id === HS.dns ? 'selected' : ''}>${esc(d.name)}</option>`).join('')}</select></div>
      <p class="small" id="hs-dns-hint">${dnsHint(HS.dns)}</p>
      ${DNSFields.render(DNS_UI, CFG.dnsProviders, HS, false)}
      <div class="field"><label for="hs-token" id="hs-token-l">${dnsTokenLabel(HS.dns)}</label><input class="input" id="hs-token" type="password" autocomplete="off" placeholder="${HS.tokenSet ? tt('empty = keep', 'leer = behalten') : ''}"></div>
      ${DNSFields.render(DNS_UI, CFG.dnsProviders, HS, true)}
      ${fld('hs-alias', 'Challenge domain (CNAME target, optional)', 'Challenge-Domain (CNAME-Ziel, optional)', HS.alias || '', 'placeholder="lautsprecher.acme.dedyn.io" autocomplete="off"', 'acmealias')}
      <p class="small mono" id="hs-cname">${cnameHint(HS.domain, HS.alias)}</p>
      <div class="row">${sw('hs-staging', HS.staging, 'Test certificate (staging)', 'Test-Zertifikat (Staging)')}${hp('staging')}</div></div>
    <p class="small">${T('Saving restarts the web interface; the page then opens at the new address.', 'Speichern startet die Weboberfläche neu; die Seite öffnet sich danach unter der neuen Adresse.')}</p>
    <div class="row"><button class="btn btn-accent btn-sm" id="hs-save">${ico('save')}${T('Save and restart', 'Speichern und neu starten')}</button></div></div>`;
}
function monitorHTML(sl) {
  return `<div class="card" data-tier="cyan"><h3>${T('Monitoring', 'Überwachung')}</h3>
    <p>${T('Prometheus metrics at /metrics (temperature, Wi-Fi, CPU, services, restarts, audio dropouts, volume …), with a "read" key:', 'Prometheus-Metriken unter /metrics (Temperatur, WLAN, CPU, Dienste, Neustarts, Tonaussetzer, Lautstärke …), mit einem Schlüssel „lesen“:')}</p>
    <div class="log log-code" tabindex="0">scrape_configs:
  - job_name: leuchtfeuer
    authorization: { credentials: lf_… }
    static_configs: [{ targets: ["${esc(location.host)}"] }]</div>
    <p>${T('Send all logs to a syslog server (RFC 5424):', 'Alle Protokolle an einen Syslog-Server schicken (RFC 5424):')}</p>
    ${sw('sl-en', sl.enabled, 'Enabled', 'Aktiv')}
    <div class="alarm">${fld('sl-host', 'Server', 'Server', sl.host || '', 'placeholder="192.168.1.10"')}${fld('sl-port', 'Port', 'Port', sl.port || 514, 'type="number" min="1" max="65535"')}</div>
    ${seg('sl-proto', [['udp', 'UDP', 'UDP'], ['tcp', 'TCP', 'TCP']], sl.proto || 'udp')}
    <div class="row"><button class="btn btn-accent btn-sm" id="sl-save">${ico('save')}${T('Save', 'Speichern')}</button></div></div>`;
}
function liveLogHTML() {
  return `<div class="card" style="margin-top:1.2rem"><h3>${T('Live log', 'Protokoll live')}</h3>
    <div class="row"><select class="select" id="lg-svc" aria-label="${tt('Service', 'Dienst')}" style="max-width:14rem"><option value="">${tt('All services', 'Alle Dienste')}</option>${logNames.map(n => `<option ${n === logSvc ? 'selected' : ''}>${esc(n)}</option>`).join('')}</select>
      <label class="sr-only" for="lg-filter">${tt('Filter', 'Filter')}</label><input class="input" id="lg-filter" placeholder="${tt('Filter', 'Filter')}" value="${esc(logFilter)}" style="flex:1;min-width:8rem">
      <button class="btn btn-outline btn-sm" id="lg-clear">${T('Clear', 'Leeren')}</button></div>
    <div class="log" id="lg-box" style="max-height:28rem">${logBoxHTML()}</div></div>`;
}
function viewSystem() {
  const sl = CFG.settings.syslog || {};
  const HS = CFG.https || {};
  return `<div class="grid">
  ${apiKeysHTML()}
  ${sshKeysHTML()}
  ${passwordHTML()}
  ${httpsCardHTML(HS)}
  ${monitorHTML(sl)}</div>
  ${liveLogHTML()}`;
}
function logBoxHTML() {
  const f = logFilter.toLowerCase();
  return logLines.filter(l => !f || (l.service + ' ' + l.text).toLowerCase().includes(f)).slice(-400).map(l => `<span class="muted">${new Date(l.time).toLocaleTimeString()} ${esc(l.service)}</span> ${esc(l.text)}`).join('\n') || esc(tt('Waiting for log lines …', 'Warte auf Protokollzeilen …'));
}
function startLog() {
  stopLog(); logLines = [];
  if (!window.EventSource) return;
  logES = new EventSource('/api/logs/stream?service=' + encodeURIComponent(logSvc));
  let pending = false;
  logES.addEventListener('line', ev => {
    logLines.push(JSON.parse(ev.data)); if (logLines.length > 1000) logLines.splice(0, logLines.length - 1000);
    if (!pending) { pending = true; requestAnimationFrame(() => { pending = false; const b = $('#lg-box'); if (!b) return; const atEnd = b.scrollTop + b.clientHeight >= b.scrollHeight - 20; b.innerHTML = logBoxHTML(); if (atEnd) b.scrollTop = 1e9; }); }
  });
}
function stopLog() { if (logES) { logES.close(); logES = null; } }
async function loadSystem() {
  try { [tokensList, sshKeys, logNames] = await Promise.all([api('/api/tokens'), api('/api/ssh-keys'), api('/api/logs/names')]); } catch (e) { toast(e.message, 'error'); }
  if (route === 'system' && !inFormFocus()) { const box = $('#lg-box'), keep = box && box.scrollTop; render(CHANGED.OUTSIDE); if (box && $('#lg-box')) $('#lg-box').scrollTop = keep; }
}
function bindSystem() {
  bindSw($('#view')); bindSeg($('#view'));
  if (!tokensList) loadSystem();
  if (!logES) startLog();
  $('#tk-add').onclick = () => act(async () => { const r = await api('/api/tokens', 'POST', { name: $('#tk-name').value, scope: segVal('tk-scope') }); newToken = r.token; await loadSystem(); });
  bindNewKey(newToken);
  $$('[data-tkdel]').forEach(b => b.onclick = () => { if (confirm(deleteKeyQuestion((tokensList.find(k => k.id === b.dataset.tkdel) || {}).name))) act(async () => { await api('/api/tokens/delete', 'POST', { id: b.dataset.tkdel }); newToken = ''; await loadSystem(); }); });
  $('#ssh-add').onclick = () => act(async () => { await api('/api/ssh-keys', 'POST', { key: $('#ssh-new').value }); $('#ssh-new').value = ''; await loadSystem(); }, tt('Key added, active within 30 s', 'Schlüssel eingetragen, gilt binnen 30 s'));
  $$('[data-sshdel]').forEach(b => b.onclick = () => { if (confirm(tt('Remove this SSH key?', 'Diesen SSH-Schlüssel entfernen?'))) act(async () => { await api('/api/ssh-keys/delete', 'POST', { fingerprint: b.dataset.sshdel }); await loadSystem(); }); });
  $('#pw-save').onclick = () => act(async () => { await api('/api/settings/device', 'PUT', { ...CFG.device, webPassword: $('#pw').value }); $('#pw').value = ''; }, tt('Password changed - sign in again', 'Passwort geändert - bitte neu anmelden'));
  $('#hs-mode').addEventListener('change', () => { const m = segVal('hs-mode'); $('#hs-on').classList.toggle('hidden', !m); $('#hs-acme').classList.toggle('hidden', m !== 'acme'); });
  $('#hs-dns').onchange = () => {
    const p = $('#hs-dns').value, ids = DNSFields.fieldsOf(CFG.dnsProviders, p).map(f => f.id); $('#hs-dns-hint').innerHTML = dnsHint(p);
    $$('[data-dnsf]').forEach(e => e.classList.toggle('hidden', !ids.includes(e.dataset.dnsf)));
    $('#hs-token-l').innerHTML = dnsTokenLabel(p);
  };
  const cn = () => { $('#hs-cname').innerHTML = cnameHint($('#hs-domain').value, $('#hs-alias').value); };
  $('#hs-domain').oninput = cn; $('#hs-alias').oninput = cn;
  $('#hs-save').onclick = () => act(async () => {
    const mode = segVal('hs-mode'), port = +$('#hs-port').value || 443, domain = $('#hs-domain').value.trim();
    await api('/api/settings/https', 'PUT', { mode, port, domain, email: $('#hs-email').value.trim(), dns: $('#hs-dns').value, alias: $('#hs-alias').value.trim(), staging: swVal('hs-staging'),
      token: $('#hs-token').value, ...DNSFields.values(CFG.dnsProviders, i => $('#hs-f-' + i).value) });
    const host = mode === 'acme' ? domain : location.hostname;
    const next = mode ? `https://${host}${port === 443 ? '' : ':' + port}/#/system` : `http://${location.hostname}${location.protocol === 'http:' && location.port ? ':' + location.port : ''}/#/system`;
    toast(tt(`Restarting - opening ${next} in 20 s`, `Startet neu - öffne ${next} in 20 s`), 'ok');
    setTimeout(() => { location.href = next; }, 20000);
  });
  $('#logout').onclick = async () => { await fetch('/api/logout', { method: 'POST' }); location.reload(); };
  saver('sl-save', async () => { await api('/api/settings/syslog', 'PUT', { enabled: swVal('sl-en'), host: $('#sl-host').value.trim(), port: +$('#sl-port').value || 514, proto: segVal('sl-proto') }); await loadCfg(); }, tt('Saved', 'Gespeichert'));
  $('#lg-svc').onchange = () => { logSvc = $('#lg-svc').value; startLog(); $('#lg-box').innerHTML = logBoxHTML(); };
  $('#lg-filter').oninput = () => { logFilter = $('#lg-filter').value; $('#lg-box').innerHTML = logBoxHTML(); };
  $('#lg-clear').onclick = () => { logLines = []; $('#lg-box').innerHTML = logBoxHTML(); };
  const b = $('#lg-box'); if (b) b.scrollTop = 1e9;
}

function tickSystem() {
  const h = $('#hs-st'); if (h) { const x = httpsStatusHTML(); if (h.innerHTML !== x) h.innerHTML = x; }
}

// Protokoll-Strom und frisch erzeugtes Token gelten nur, solange die Seite offen ist
function leaveSystem(next) {
  if (next === 'system') return;
  stopLog();
  newToken = '';
}

PAGES.system = { view: viewSystem, bind: bindSystem, tick: tickSystem, leave: leaveSystem };
