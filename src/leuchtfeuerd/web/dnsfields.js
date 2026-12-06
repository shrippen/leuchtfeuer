'use strict';
// Felder der DNS-Anbieter für HTTPS (System > HTTPS). Welche Felder ein Anbieter braucht und welche geheim sind,
// liefert der Dienst (GET /api/settings: dnsProviders, Tabelle in https.go); hier nur die Beschriftung und die Auswahl.
// Reine Rechnung ohne Seite, damit sie sich mit node prüfen lässt (tests/dnsfields_test.js).
(function (root) {
  // Feld-Id -> [Beschriftung en, de, Attribute des Eingabefelds]
  const LABELS = {
    netcupCustomer: ['Customer number', 'Kundennummer', 'inputmode="numeric" autocomplete="off"'],
    netcupPassword: ['API password', 'API-Passwort'],
    secret: ['Secret API key', 'Geheimer API-Schlüssel'],
    user: ['User', 'Benutzer', 'autocomplete="off"'],
    server: ['ACME-DNS server', 'ACME-DNS-Server', 'placeholder="https://auth.example.org" autocomplete="off"'],
    subdomain: ['Subdomain', 'Subdomain', 'autocomplete="off"'],
  };

  // Felder des Anbieters p; leer bei unbekanntem Anbieter oder ohne Zusatzfelder.
  const fieldsOf = (list, p) => ((list || []).find(d => d.id === p) || {}).fields || [];

  // Alle Felder aller Anbieter (ohne Doppelte), nur geheime oder nur offene.
  const fieldIds = (list, secret) => [...new Set((list || []).flatMap(d => (d.fields || []).filter(f => !!f.secret === secret).map(f => f.id)))];

  // HTML der Felder (nur geheime oder nur offene) für das Formular; Felder, die der gewählte Anbieter nicht braucht, sind verborgen.
  // ui: { T, tt, fld } der Seite; HS: gespeicherte Einstellung (dns, Werte, <feld>Set).
  function render(ui, list, HS, secret) {
    return fieldIds(list, secret).map(id => {
      const [en, de, extra] = LABELS[id] || [id, id, ''];
      const cls = fieldsOf(list, HS.dns).some(f => f.id === id) ? '' : 'hidden';
      if (secret) {
        return `<div class="field ${cls}" data-dnsf="${id}"><label for="hs-f-${id}">${ui.T(en, de)}</label><input class="input" id="hs-f-${id}" type="password" autocomplete="off" placeholder="${HS[id + 'Set'] ? ui.tt('empty = keep', 'leer = behalten') : ''}"></div>`;
      }
      return `<div class="stack ${cls}" data-dnsf="${id}">${ui.fld('hs-f-' + id, en, de, HS[id] || '', extra)}</div>`;
    }).join('');
  }

  // Werte aller Felder fürs Speichern; read(id) liest das Eingabefeld. Geheimnisse unverändert, die übrigen ohne Leerraum am Rand.
  function values(list, read) {
    const out = {};
    for (const secret of [false, true]) {
      for (const id of fieldIds(list, secret)) {
        out[id] = secret ? read(id) : read(id).trim();
      }
    }
    return out;
  }

  const api = { LABELS, fieldsOf, fieldIds, render, values };
  if (typeof module !== 'undefined' && module.exports) module.exports = api;
  else root.DNSFields = api;
})(typeof window !== 'undefined' ? window : globalThis);
