// v0.3: the page under the mouse. Reference, aim and holes; zoom and pan; a placeable overlay card;
// chronograph rows that can be ordered and bound to a hole; deletable pages and targets.
// All numbers come from the server; this file formats, draws and edits the document.

const state = {
  dir: null, doc: null, derived: {}, cfg: null, quantities: [],
  placeId: null, targetId: null, mode: 'none',
  clicks: [], image: null,
  view: { scale: 1, ox: 0, oy: 0 },
  hover: null, drag: null, cardDrag: null,
  showCard: false,
  pendingShot: 0,      // a chronograph row picked for the next hole
  suppressShotClick: false, // a Mapping row just finished being dragged: its click is not a pick
  awaitingPhoto: null, // page id waiting for its photo
};

const el = (id) => document.getElementById(id);

// ids must survive deletion: "P" + count would reuse P1 after P1 is deleted, and the photo
// stored as P1.jpg would be overwritten by the next page.
const newId = (prefix) =>
  prefix + '-' + (crypto.randomUUID ? crypto.randomUUID().slice(0, 8) : Math.random().toString(36).slice(2, 10));
const canvas = el('canvas');
const ctx = canvas.getContext('2d');

// ---------- api ----------

async function api(path, opts) {
  const r = await fetch(path, opts);
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

// The window's colours come from config.json: "dark" or "light".
function applyTheme() {
  const theme = state.cfg && state.cfg.theme === 'light' ? 'light' : 'dark';
  document.documentElement.dataset.theme = theme;
}

async function loadConfig() {
  const res = await api('/api/config');
  state.cfg = res.config;
  state.quantities = res.quantities;
  state.version = res.version;
  applyTheme();
  if (res.version) setHint(`logbook ${res.version} · ready`);
}

// ---------- asking the user ----------
//
// A browser has prompt() and confirm(); a webview has neither — WKWebView answers null and false
// without showing anything — so every question is a dialog in the page and both containers behave
// the same. `askText` resolves to the text or null, `askYes` to true or false.

function askText(title, text, value = '', okLabel = 'OK') {
  return new Promise((resolve) => {
    const dialog = el('ask');
    el('ask-title').textContent = title;
    el('ask-text').textContent = text || '';
    el('ask-text').hidden = !text;
    const input = el('ask-input');
    input.hidden = false;
    input.value = value == null ? '' : String(value);
    el('ask-ok').textContent = okLabel;
    const end = () => { dialog.removeEventListener('close', end); resolve(dialog.returnValue === 'ok' ? input.value : null); };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    input.focus();
    input.select();
  });
}

function askYes(title, text, okLabel = 'OK') {
  return new Promise((resolve) => {
    const dialog = el('ask');
    el('ask-title').textContent = title;
    el('ask-text').textContent = text || '';
    el('ask-text').hidden = !text;
    el('ask-input').hidden = true;
    el('ask-ok').textContent = okLabel;
    const end = () => { dialog.removeEventListener('close', end); resolve(dialog.returnValue === 'ok'); };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    el('ask-ok').focus();
  });
}

// Enter confirms; in a one-field form the browser would pick the first submit button (Cancel).
el('ask-input').addEventListener('keydown', (ev) => {
  if (ev.key === 'Enter') { ev.preventDefault(); el('ask').close('ok'); }
});

// A new entry is a new day: date, range, shooter. The pages come after.
async function newEntry() {
  const dialog = el('new-entry');
  el('new-entry-date').value = new Date().toISOString().slice(0, 10);
  el('new-entry-location').value = '';
  el('new-entry-shooter').value = state.cfg?.shooter || '';
  const answer = await new Promise((resolve) => {
    const end = () => {
      dialog.removeEventListener('close', end);
      resolve(dialog.returnValue === 'create' ? {
        date: el('new-entry-date').value.trim(),
        location: el('new-entry-location').value.trim(),
        shooter: el('new-entry-shooter').value.trim(),
      } : null);
    };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    el('new-entry-location').focus();
  });
  if (!answer) return;
  if (!answer.date || !answer.location || !answer.shooter) {
    setHint('an entry needs a date, a location and a shooter');
    return;
  }
  const res = await api('/api/entry', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(answer),
  });
  await loadEntries();
  await loadEntry(res.dir);
  setHint(`entry ${res.dir} created`);
}

el('btn-new-entry').onclick = () => newEntry().catch(err => setHint('error: ' + err.message));

async function loadEntries() {
  const list = await api('/api/entries');
  const box = el('entries');
  box.innerHTML = '';
  for (const e of list) {
    const li = document.createElement('li');
    li.classList.toggle('selected', e.dir === state.dir);
    li.dataset.dir = e.dir;
    const name = document.createElement('span');
    name.textContent = `${e.date} · ${e.location} · ${e.shooter}`;
    name.onclick = () => loadEntry(e.dir);
    const del = document.createElement('span');
    del.className = 'row-delete';
    del.textContent = '−';
    del.title = 'Delete this entry and everything in it';
    del.onclick = async (ev) => {
      ev.stopPropagation();
      const sure = await askYes('Delete the entry',
        `${e.date} · ${e.location} · ${e.shooter}\n\nThis removes ${e.dir}/ from disk and cannot be undone.`, 'Delete');
      if (!sure) return;
      await api('/api/entry/' + encodeURIComponent(e.dir), { method: 'DELETE' });
      if (state.dir === e.dir) {
        state.dir = null; state.doc = null; state.derived = {}; state.placeId = null; state.targetId = null;
        state.image = null;
      }
      await loadEntries();
      if (!state.dir && list.length) await loadEntry(list.find(x => x.dir !== e.dir)?.dir || '');
      draw(); renderLists(); renderResults();
      setHint('entry deleted');
    };
    li.append(name, del);
    box.appendChild(li);
  }
  if (!state.dir && list.length) await loadEntry(list[0].dir);
}

async function loadEntry(dir) {
  state.dir = dir;
  const res = await api('/api/entry/' + encodeURIComponent(dir));
  state.doc = res.document;
  state.derived = res.derived || {};
  state.entryUnits = res.units || {};
  if (res.quantities) state.quantities = res.quantities;
  state.placeId = state.doc.entry.shotPlaces?.[0]?.id || null;
  state.targetId = state.doc.entry.shotPlaces?.[0]?.targets?.[0]?.id || null;
  el('entry-label').textContent =
    `${state.doc.entry.date} · ${state.doc.entry.location.name} · ${state.doc.entry.shooter}`;
  // the entry list shows which entry is open
  document.querySelectorAll('#entries li').forEach(li => li.classList.toggle('selected', li.dataset.dir === dir));
  resetDirty();
  if (reportTab()) loadReport();
  renderLists(); await loadImage(); fitView(); draw(); renderResults();
}

// The Entry (the name at the top and the open row in the Entry list) turns red when anything is
// changed and stays red until the user saves — File ▸ Save or ⌘S — then goes back to its normal
// white (dark theme) / black (light theme). Opening another entry clears the mark for the new one.
// Typing in a field marks it red immediately, before the field's change handler has written anything.
document.addEventListener('input', (ev) => {
  if (!state.doc) return;
  const t = ev.target;
  if (!t || !['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName)) return;
  if (t.type === 'file') return;
  if (t.closest('dialog, #prefs')) return; // questions and settings are not the entry's data
  setDirty(true);
});
const ENTRY_TITLE = 'Click to rename the entry — the directory follows (date · location · shooter)';

function setDirty(on) {
  const label = el('entry-label');
  if (label) {
    label.classList.toggle('dirty', on);
    label.title = on ? 'Unsaved changes — File ▸ Save (⌘S)' : ENTRY_TITLE;
  }
  document.querySelectorAll('#entries li').forEach(li => li.classList.toggle('dirty', on && li.classList.contains('selected')));
}

function resetDirty() {
  setDirty(false);
}

// save writes the document. `quiet` is for form fields: it must not re-render the cards, or the
// input the user is typing in is replaced and loses focus (and Tab stops working). Every change
// still goes to disk at once, but the red mark stays until an explicit save.
async function save(quiet = false) {
  if (!state.doc) return;
  setDirty(true);
  try {
    const res = await api('/api/entry/' + encodeURIComponent(state.dir), {
      method: 'PUT', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(state.doc),
    });
    state.derived = res.derived || {};
    if (!quiet) renderResults();
  } catch (e) {
    setHint('could not save: ' + e.message);
    throw e;
  }
}

// commitSave is File ▸ Save / ⌘S: a field still being edited is let go of first (its handler writes
// its value), the document is written, and the red mark is cleared.
async function commitSave() {
  commitFocusedField();
  if (!state.doc) return;
  await save();
  setDirty(false);
  setHint('saved ' + state.dir);
}

// ---------- units ----------

const quantity = (id) => state.quantities.find(q => q.id === id);
const unitOf = (id) => {
  const q = quantity(id);
  if (!q) return { factor: 1, offset: 0, decimals: 2, id, label: id };
  return q.choices.find(u => u.id === q.chosen) || q.choices[0];
};

// trim keeps 42.5 as 42.5: a unit change must not turn it into 42.50
const trim = (v, decimals) => {
  const s = Number(v).toFixed(decimals);
  return s.includes('.') ? s.replace(/0+$/, '').replace(/\.$/, '') : s;
};

function fmt(id, base, withLabel = true) {
  const u = unitOf(id);
  const v = base * u.factor + (u.offset || 0);
  const s = v.toFixed(u.decimals);
  return withLabel ? `${s} ${u.id}` : s;
}

function angleText(moa, mil) {
  const u = unitOf('angular');
  const v = u.id === 'mil' ? mil : moa;
  return `${v.toFixed(u.decimals)} ${u.id}`;
}

el('btn-settings').onclick = () => openPreferences();
el('btn-report').onclick = () => openReport();

// ---------- the window ----------

// In the window (main.go) the platform's own panels and menu are available; in a browser they are
// not. One page, two containers: `napi()` is null in the browser and the page keeps its own file
// browser, so `logbook serve` still works for development.
const napi = () => (typeof window !== 'undefined' && window.go?.main?.App) || null;

async function bindWindow() {
  const rt = typeof window !== 'undefined' ? window.runtime : null;
  const api = napi();
  if (!rt || !api || state.windowBound) return;
  state.windowBound = true;
  state.native = api;
  el('btn-settings').hidden = true; // Logbook ▸ Preferences…
  el('btn-report').hidden = true;   // Window ▸ Report
  rt.EventsOn('menu', async (action) => {
    if (action === 'new-entry') { el('btn-new-entry').click(); return; }
    if (action === 'save') {
      await commitSave();
      return;
    }
    if (action === 'preferences') { openPreferences(); return; }
    if (action === 'report') { openReport(); return; }
    if (action === 'save-as') {
      await commitSave(); // the copy is of what is on disk, so write the record first
      try {
        const path = await api.SaveEntryAs(state.dir);
        if (path) setHint('saved a copy: ' + path);
      } catch (err) { setHint('could not save a copy: ' + err.message); }
    }
  });
  rt.EventsOn('config', async () => {
    // config.json was edited in the platform's editor and the menu asked for it to be read again
    await loadConfig();
    renderResults();
    draw();
    setHint('configuration reloaded — units, loads and programs');
  });
  rt.EventsOn('open-entry', async (dir) => {
    try {
      await loadEntries(); // the folder opened may be a different logbook entirely
      if (!dir) { state.doc = null; state.dir = ''; renderLists(); setHint('opened a logbook with no entries yet'); return; }
      await loadEntry(dir);
      setHint('opened ' + dir);
    } catch (err) { setHint('could not open ' + (dir || 'that folder') + ': ' + err.message); }
  });
  try {
    const v = await api.Version();
    if (v) setHint(`logbook ${v} · window`);
  } catch { /* the page still works */ }
}

if (typeof window !== 'undefined') {
  window.addEventListener('wails:ready', bindWindow);
  if (document.readyState !== 'loading') setTimeout(bindWindow, 200);
  else document.addEventListener('DOMContentLoaded', () => setTimeout(bindWindow, 200));
}

// ---------- tabs ----------

// The report used to open with window.open: in the window there is no browser tab to open, and the
// request took the program down. It is a tab in the title bar now, holding the report page itself.
function showView(name) {
  const logbook = name === 'logbook';
  document.querySelector('main').hidden = !logbook;
  el('report-view').hidden = logbook;
  el('btn-print').hidden = logbook || !napi();
  el('tabs').querySelectorAll('.tab').forEach(tab => tab.classList.toggle('active', tab.dataset.tab === name));
}

const reportTab = () => el('tabs').querySelector('[data-tab="report"]');

// The report is rendered into the page itself, not into a frame: printing the window prints the
// document, and a frame would print only the one screenful it shows. Its stylesheet is scoped under
// .doc (the server writes it that way), so it cannot reach the sidebar or the cards.
let reportSeq = 0;
async function loadReport() {
  if (!state.dir) return;
  const seq = ++reportSeq;
  const res = await fetch('/report/' + encodeURIComponent(state.dir), { cache: 'no-store' });
  const text = await res.text();
  if (seq !== reportSeq) return; // a newer entry was asked for meanwhile
  const doc = new DOMParser().parseFromString(text, 'text/html');
  let style = el('report-style');
  if (!style) {
    style = document.createElement('style');
    style.id = 'report-style';
    document.head.appendChild(style);
  }
  style.textContent = doc.querySelector('style')?.textContent || '';
  const pane = el('report-pane');
  pane.innerHTML = '';
  for (const node of doc.body.childNodes) pane.appendChild(document.importNode(node, true));
  pane.scrollTop = 0;
}

function openReport() {
  if (!state.dir) { setHint('open an entry first'); return; }
  let tab = reportTab();
  if (!tab) {
    tab = document.createElement('button');
    tab.className = 'tab';
    tab.dataset.tab = 'report';
    tab.append(document.createTextNode('Report'));
    const close = document.createElement('span');
    close.className = 'tab-close';
    close.textContent = '×';
    close.title = 'Close the report';
    close.onclick = (ev) => { ev.stopPropagation(); closeReport(); };
    tab.append(close);
    tab.onclick = () => showView('report');
    el('tabs').appendChild(tab);
  }
  tab.title = el('entry-label').textContent;
  showView('report');
  loadReport().then(() => setHint('report of ' + el('entry-label').textContent));
}

function closeReport() {
  const tab = reportTab();
  if (tab) tab.remove();
  reportSeq++; // a report still on its way must not land in a closed tab
  el('report-pane').innerHTML = '';
  showView('logbook');
}

el('tab-logbook').onclick = () => showView('logbook');
el('btn-print').onclick = async () => {
  const api = napi();
  if (api?.Print) {
    try { await api.Print(); } catch (err) { setHint('could not print: ' + err.message); }
  } else { window.print(); }
};

// A field commits on blur, and ⌘S can arrive while the cursor is still in it: the menu's Save would
// then write the document as it was *before* the edit, and the redraw would put the old number back.
// Letting go of the field first runs its own handler, which sets the value before anything is saved.
function commitFocusedField() {
  const active = document.activeElement;
  if (!active || active === document.body) return;
  if (!['INPUT', 'TEXTAREA', 'SELECT'].includes(active.tagName)) return;
  if (active.type === 'file') return;
  // The blur normally fires `change`; when the value was put there programmatically (or the
  // webview skips it) it does not, so fire it here if the blur did not.
  let sawChange = false;
  const note = () => { sawChange = true; };
  active.addEventListener('change', note);
  active.blur();
  active.removeEventListener('change', note);
  if (!sawChange) active.dispatchEvent(new Event('change', { bubbles: true }));
}

// ---------- preferences ----------

// The settings screen shows config.json and writes it back. The file is the setting — units, load
// folders, the programs the logbook launches — so the screen edits that file rather than a copy of
// it, and Save is validated on the Go side before anything is written.
// One screen for config.json, built from the same title-and-box rows as the rest of the program and
// grouped by what the values change. The units are the biggest part of the file, so they are a group
// here rather than a second screen that could drift from it. Save writes config.json through the API
// and the page redraws with the new units.
function prefsRow(box, label, control) {
  const row = document.createElement('label');
  row.className = 'unit-row';
  const name = document.createElement('span');
  name.textContent = label;
  row.append(name, control);
  box.appendChild(row);
  return control;
}

function prefsText(box, label, value, set, placeholder = '') {
  const input = document.createElement('input');
  input.type = 'text';
  input.value = value ?? '';
  input.placeholder = placeholder;
  input.onchange = () => set(input.value);
  return prefsRow(box, label, input);
}

function prefsNumber(box, label, value, set, step = 'any') {
  const input = document.createElement('input');
  input.type = 'number';
  input.step = step;
  input.value = value ?? '';
  input.onchange = () => {
    const v = parseFloat(input.value);
    set(Number.isNaN(v) ? null : v);
  };
  return prefsRow(box, label, input);
}

// prefsMeasure is a number with a unit beside it: the value is kept in the base unit (mm) and shown
// in the chosen one, like the reference length in Preferences.
function prefsMeasure(box, label, base, unitId, units, setBase, setUnit, step = 'any') {
  const wrap = document.createElement('div');
  wrap.className = 'prefs-measure';
  const input = document.createElement('input');
  input.type = 'number';
  input.step = step;
  const select = document.createElement('select');
  let unit = units.find((u) => u.id === unitId) || units[0];
  const show = () => {
    input.value = base == null ? '' : trim(base * unit.factor + (unit.offset || 0), unit.decimals);
  };
  for (const u of units) {
    const option = document.createElement('option');
    option.value = u.id;
    option.textContent = u.id;
    if (u.id === unit.id) option.selected = true;
    select.appendChild(option);
  }
  input.onchange = () => {
    const v = parseFloat(input.value);
    setBase(Number.isNaN(v) ? null : (v - (unit.offset || 0)) / unit.factor);
  };
  select.onchange = () => {
    unit = units.find((u) => u.id === select.value) || units[0];
    setUnit(unit.id);
    show();
  };
  show();
  wrap.append(input, select);
  return prefsRow(box, label, wrap);
}

function prefsChoice(box, label, value, options, set) {
  const select = document.createElement('select');
  for (const [id, text] of options) {
    const option = document.createElement('option');
    option.value = id;
    option.textContent = text;
    if (id === value) option.selected = true;
    select.appendChild(option);
  }
  select.onchange = () => set(select.value);
  return prefsRow(box, label, select);
}

// One screen, six pages: Logbook, Units, Load files, Programs, Behaviour and Report, as tabs across
// the top. Each page is a pane of titled rows; Save writes config.json once for whichever page is
// showing (and for the others, which are already filled).
function prefsPane(box, name) {
  const pane = document.createElement('section');
  pane.className = 'prefs-pane';
  pane.dataset.pane = name;
  box.appendChild(pane);
  return pane;
}

function showPrefsTab(name) {
  el('prefs-tabs').querySelectorAll('.tab').forEach((tab) => {
    tab.classList.toggle('active', tab.dataset.prefs === name);
  });
  el('prefs-body').querySelectorAll('.prefs-pane').forEach((pane) => {
    pane.hidden = pane.dataset.pane !== name;
  });
  el('prefs-body').scrollTop = 0;
}

el('prefs-tabs').addEventListener('click', (ev) => {
  const tab = ev.target.closest('.tab');
  if (tab) showPrefsTab(tab.dataset.prefs);
});

function openPreferences(page = 'logbook') {
  const cfg = state.cfg;
  const box = el('prefs-body');
  box.innerHTML = '';

  const logbook = prefsPane(box, 'logbook');
  prefsText(logbook, 'Root', cfg.root, (v) => { cfg.root = v; }, 'the folder that holds the entries');
  prefsText(logbook, 'Shooter', cfg.shooter, (v) => { cfg.shooter = v; }, 'the name a new entry starts with');
  prefsChoice(logbook, 'Theme', cfg.theme === 'light' ? 'light' : 'dark',
    [['dark', 'dark'], ['light', 'light']],
    (v) => { cfg.theme = v; });

  const unitsPane = prefsPane(box, 'units');
  for (const q of state.quantities) {
    prefsChoice(unitsPane, q.label, q.chosen, q.choices.map(c => [c.id, `${c.label} (${c.id})`]), (v) => {
      cfg.units = cfg.units || {};
      cfg.units[q.id] = v;
    });
  }

  const loads = prefsPane(box, 'loads');
  const roots = document.createElement('textarea');
  roots.rows = 3;
  roots.value = (cfg.loads?.roots || []).join('\n');
  roots.placeholder = 'one folder per line; ~ and paths beside the logbook are fine';
  roots.onchange = () => {
    cfg.loads = cfg.loads || {};
    cfg.loads.roots = roots.value.split('\n').map(x => x.trim()).filter(Boolean);
  };
  prefsRow(loads, 'Folders', roots);
  prefsText(loads, 'Extensions', (cfg.loads?.extensions || []).join(' '), (v) => {
    cfg.loads = cfg.loads || {};
    cfg.loads.extensions = v.split(/[\s,]+/).filter(Boolean);
  }, '.csrload .grtload');
  prefsNumber(loads, 'Depth', cfg.loads?.maxDepth, (v) => {
    cfg.loads = cfg.loads || {};
    cfg.loads.maxDepth = v || 0;
  }, '1');

  const programs = prefsPane(box, 'programs');
  prefsText(programs, 'ChamberSim', cfg.apps?.chambersim, (v) => { cfg.apps = cfg.apps || {}; cfg.apps.chambersim = v; });
  prefsText(programs, 'GRT', cfg.apps?.grt, (v) => { cfg.apps = cfg.apps || {}; cfg.apps.grt = v; });
  prefsText(programs, 'QuickLoad', cfg.apps?.quickload, (v) => { cfg.apps = cfg.apps || {}; cfg.apps.quickload = v; });

  const behaviour = prefsPane(box, 'behaviour');
  prefsMeasure(behaviour, 'Reference length', cfg.referenceLength_mm, cfg.referenceLengthUnit === 'in' ? 'in' : 'mm',
    [{ id: 'mm', factor: 1, decimals: 2 }, { id: 'in', factor: 1 / 25.4, decimals: 4 }],
    (v) => { if (v) cfg.referenceLength_mm = v; }, (u) => { cfg.referenceLengthUnit = u; }, '0.001');
  prefsNumber(behaviour, 'Wheel zoom step', cfg.zoomStep, (v) => {
    if (v >= 1.01 && v <= 3) cfg.zoomStep = v;
    else setHint('the zoom step is between 1.01 and 3');
  }, '0.01');
  prefsChoice(behaviour, 'Statistics', cfg.statisticsConvention || 'sample',
    [['sample', 'sample SD (n−1)'], ['population', 'population SD (n)']],
    (v) => { cfg.statisticsConvention = v; });
  prefsChoice(behaviour, 'Group basis', cfg.groupBasis || 'centre',
    [['centre', 'the group’s centre'], ['aim', 'the point of aim']],
    (v) => { cfg.groupBasis = v; });

  const reportPane = prefsPane(box, 'report');
  const report = cfg.report || (cfg.report = { pageSize: 'A4', orientation: 'portrait' });
  prefsChoice(reportPane, 'Page size', report.pageSize || 'A4',
    [['A4', 'A4'], ['A3', 'A3'], ['A5', 'A5'], ['Letter', 'Letter'], ['Legal', 'Legal'], ['Tabloid', 'Tabloid']],
    (v) => { report.pageSize = v; });
  prefsChoice(reportPane, 'Orientation', report.orientation === 'landscape' ? 'landscape' : 'portrait',
    [['portrait', 'portrait'], ['landscape', 'landscape']],
    (v) => { report.orientation = v; });

  showPrefsTab(page);
  el('prefs-error').textContent = '';
  el('prefs').showModal();
}

el('btn-prefs-close').onclick = () => el('prefs').close();
el('btn-prefs-save').onclick = async () => {
  try {
    const res = await api('/api/config', {
      method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(state.cfg),
    });
    state.cfg = res.config;
    state.quantities = res.quantities;
    applyTheme();
    el('prefs-error').textContent = '';
    el('prefs').close();
    renderLists(); renderResults(); draw();
    if (reportTab()) loadReport(); // the paper size and the theme are the report's too
    setHint('preferences saved — config.json');
  } catch (err) { el('prefs-error').textContent = String(err.message || err); }
};

// ---------- moving a dialog around ----------

// A dialog can be moved by its header — and the picture viewer by its picture too: press on it, drag,
// let go. Buttons, fields, tabs and links keep doing what they always did. A dialog opens centred
// again next time it is shown.
function makeMovable(dialog) {
  let drag = null;
  dialog.addEventListener('mousedown', (ev) => {
    if (ev.button !== 0) return;
    if (ev.target.closest('button, input, select, textarea, a, label, .tab')) return;
    if (!ev.target.closest('.prefs-head, #prefs-tabs, h2, img#photo-view-img')) return;
    const r = dialog.getBoundingClientRect();
    dialog.style.position = 'fixed';
    dialog.style.margin = '0';
    dialog.style.left = Math.round(r.left) + 'px';
    dialog.style.top = Math.round(r.top) + 'px';
    drag = { dx: ev.clientX - r.left, dy: ev.clientY - r.top };
    dialog.style.cursor = 'grabbing';
    ev.preventDefault();
  });
  window.addEventListener('mousemove', (ev) => {
    if (!drag) return;
    const w = dialog.offsetWidth;
    const left = Math.min(Math.max(ev.clientX - drag.dx, 60 - w), window.innerWidth - 60);
    const top = Math.min(Math.max(ev.clientY - drag.dy, 0), window.innerHeight - 40);
    dialog.style.left = Math.round(left) + 'px';
    dialog.style.top = Math.round(top) + 'px';
  });
  window.addEventListener('mouseup', () => {
    if (!drag) return;
    drag = null;
    dialog.style.cursor = '';
  });
  dialog.addEventListener('close', () => {
    dialog.style.position = '';
    dialog.style.margin = '';
    dialog.style.left = '';
    dialog.style.top = '';
  });
}

document.querySelectorAll('dialog').forEach(makeMovable);

// ---------- helpers ----------

// A file chosen in the platform's panel is a path; the page cannot read one, so the Go side copies
// it into the entry — the same work it does for an upload, from a different source.
const enc = (value) => encodeURIComponent(value);

async function postPath(url, body) {
  return api(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
}

// The photograph of a target page: the platform's panel in the window, the file input in a browser.
async function pickPagePhoto(place) {
  const native = napi();
  if (!native) {
    state.awaitingPhoto = place.id;
    el('page-photo-file').click();
    return;
  }
  try {
    const path = await native.PickFile('photo');
    if (!path) return;
    const info = await postPath('/api/photo-path/' + enc(state.dir) + '?place=' + enc(place.id), { path });
    place.photo = info.photo;
    place.photoSource = info.source;
    place.photoOriginalName = info.originalName;
    await save();
    await loadImage(); fitView(); draw(); renderLists(); renderResults();
    setHint('photo added to ' + place.label);
  } catch (err) { setHint('could not add the photo: ' + err.message); }
}

const currentPlace = () => state.doc?.entry.shotPlaces?.find(p => p.id === state.placeId) || null;
const currentTarget = () => currentPlace()?.targets?.find(t => t.id === state.targetId) || null;
const view = (place, target) => state.derived?.[place?.id]?.[target?.id] || null;
const datasets = () => state.doc?.entry.datasets || [];
const datasetOf = (t) => datasets().find(d => d.id === t?.dataset) || null;
const datasetFileName = (ds) => ds ? String(ds.file || (ds.files && ds.files[0]) || '').split('/').pop() : '';
const currentDataset = () => datasetOf(currentTarget()) || datasets()[0] || null;
// the shot a hole reads: its own link, else the target's firstShot range; 0 = none (unlinked)
const effectiveShot = (target, im) => {
  if (im.datasetShot === -1) return 0;
  if (im.datasetShot > 0) return im.datasetShot;
  return target && target.firstShot ? target.firstShot + im.n - 1 : 0;
};
const linkedShot = (t, im) => im.datasetShot || (t.firstShot ? t.firstShot + im.n - 1 : 0);
const state_highlight = () => state.highlightShot || 0;

// every message goes to the status bar at the bottom, not next to a button
function setHint(text) {
  const h = el('hint');
  if (!h) return;
  h.textContent = text;
  h.title = text;
}

function renderLists() {
  const places = state.doc?.entry.shotPlaces || [];
  el('places').innerHTML = '';
  for (const p of places) {
    const li = document.createElement('li');
    li.classList.toggle('selected', p.id === state.placeId);
    const name = document.createElement('span');
    const gaps = [];
    if (!p.photo) gaps.push('no photo');
    if (!p.pxPerMm) gaps.push('no scale');
    name.textContent = `${p.label || p.distance_m + ' m'}${gaps.length ? ` (${gaps.join(', ')})` : ''}`;
    li.onclick = async () => {
      state.placeId = p.id; state.targetId = p.targets?.[0]?.id || null;
      state.highlightShot = 0; state.pendingShot = 0;
      renderLists(); await loadImage(); fitView(); draw(); renderResults();
    };
    li.ondblclick = async (ev) => {
      ev.stopPropagation();
      const v = await askText('Page name', 'Shown in the sidebar and the report', p.label, 'Rename');
      if (v) { p.label = v; await save(); renderLists(); }
    };
    const del = document.createElement('span');
    del.className = 'row-delete'; del.textContent = '−'; del.title = 'Delete this page';
    del.onclick = async (ev) => {
      ev.stopPropagation();
      const sure = await askYes('Delete the page',
        `"${p.label}" and its ${p.targets?.length || 0} target(s) go. The photo stays in source_artefacts.`, 'Delete');
      if (!sure) return;
      state.doc.entry.shotPlaces = places.filter(x => x.id !== p.id);
      state.placeId = state.doc.entry.shotPlaces[0]?.id || null;
      state.targetId = state.doc.entry.shotPlaces[0]?.targets?.[0]?.id || null;
      await save(); renderLists(); await loadImage(); fitView(); draw(); renderResults();
    };
    li.append(name, del);
    el('places').appendChild(li);
  }

  const here = currentPlace();
  el('targets-page').textContent = here ? `· ${here.label || here.distance_m + ' m'}` : '';
  el('targets').innerHTML = '';
  for (const t of here?.targets || []) {
    const li = document.createElement('li');
    li.classList.toggle('selected', t.id === state.targetId);
    const name = document.createElement('span');
    const total = t.impacts?.length || 0;
    const counted = (t.impacts || []).filter(i => !i.ignored).length;
    name.textContent = `${t.label} · ${t.caliber || '—'} · ${total} hole${total === 1 ? '' : 's'}` +
      (counted === total ? '' : ` (${counted} counted)`);
    li.onclick = () => {
      state.targetId = t.id; state.highlightShot = 0; state.pendingShot = 0;
      renderLists(); draw(); renderResults();
    };
    li.ondblclick = async (ev) => {
      ev.stopPropagation();
      const v = await askText('Target name', 'Shown in the sidebar, the card and the report', t.label, 'Rename');
      if (v) { t.label = v; await save(); renderLists(); draw(); }
    };
    const del = document.createElement('span');
    del.className = 'row-delete'; del.textContent = '−'; del.title = 'Delete this target';
    del.onclick = async (ev) => {
      ev.stopPropagation();
      const sure = await askYes('Delete the target', `"${t.label}" and its ${t.impacts?.length || 0} hole(s) go.`, 'Delete');
      if (!sure) return;
      const place = currentPlace();
      place.targets = place.targets.filter(x => x.id !== t.id);
      state.targetId = place.targets[0]?.id || null;
      await save(); renderLists(); draw(); renderResults();
    };
    li.append(name, del);
    el('targets').appendChild(li);
  }

  renderPhotos();
  renderChronoFiles();
  renderMapping();
}

// The entry's photo library: every picture imported into photos/, viewable full size.
async function renderPhotos() {
  const list = el('photos');
  if (!state.dir) { list.innerHTML = ''; return; }
  let files = [];
  try { files = await api('/api/photos/' + encodeURIComponent(state.dir)); } catch { /* none */ }
  list.innerHTML = '';
  if (!files.length) { list.innerHTML = '<li class="hint">no photos yet — use +</li>'; return; }
  for (const f of files) {
    const rel = f.path || `photos/${f.name}`; // photos/x.jpg or output_artefacts/y_overlay.png
    const li = document.createElement('li');
    const name = document.createElement('span');
    name.textContent = `${f.name} · ${(f.size / 1024).toFixed(0)} kB`;
    name.title = rel;
    name.onclick = () => showPhoto(rel, f.name);
    li.append(name);
    if (f.folder === 'output_artefacts') {
      const badge = document.createElement('em');
      badge.className = 'badge';
      badge.textContent = 'export';
      badge.title = 'Written by Export to output_artefacts/';
      li.append(badge);
    }
    const del = document.createElement('span');
    del.className = 'row-delete';
    del.textContent = '−';
    del.title = `Delete this picture from ${f.folder}/`;
    del.onclick = async (ev) => {
      ev.stopPropagation();
      if (!(await askYes('Delete the picture', `${rel} is removed from the entry.`, 'Delete'))) return;
      await api(`/api/photos/${encodeURIComponent(state.dir)}?path=${encodeURIComponent(rel)}`, { method: 'DELETE' });
      renderPhotos(); setHint('deleted ' + rel);
    };
    li.append(del);
    list.appendChild(li);
  }
}

el('btn-add-photo').onclick = async () => {
  if (!state.dir) { setHint('open an entry first'); return; }
  const native = napi();
  if (!native) { el('photo-file').click(); return; }
  try {
    const path = await native.PickFile('photo');
    if (!path) return;
    const res = await postPath('/api/photos-path/' + enc(state.dir), { path });
    await renderPhotos();
    setHint('photo imported: ' + res.path);
  } catch (err) { setHint('could not import the photo: ' + err.message); }
};

// The chronograph directory as it is on disk: every file, how many datasets use it, and a way to
// remove it. Importing adds a file; the datasets are derived from the files that are there.
async function renderChronoFiles() {
  const list = el('chrono-files');
  if (!state.dir) { list.innerHTML = ''; return; }
  let files = [];
  try { files = await api('/api/chrono-files/' + encodeURIComponent(state.dir)); } catch { /* none */ }
  list.innerHTML = '';
  if (!files.length) { list.innerHTML = '<li class="hint">no files yet — use +</li>'; return; }
  const t = currentTarget();
  for (const f of files) {
    const li = document.createElement('li');
    // the session this file was imported as; a Garmin session saved as CSV, XLSX and FIT is one
    // session with three files, so clicking any of them picks the same session
    const fileOf = (d) => (d.files && d.files.length ? d.files : [d.file || '']).map(x => String(x).split('/').pop());
    const ds = datasets().find(d => fileOf(d).includes(f.name));
    const primary = !!ds && String(ds.file || '').split('/').pop() === f.name;
    const primaryName = ds ? String(ds.file || (ds.files && ds.files[0]) || '').split('/').pop() : '';
    // exactly one file of the session is the one the targets read: the primary. The other
    // encodings (CSV, FIT of the same session) were never used and are never selected or assigned
    li.classList.toggle('selected', !!ds && t && t.dataset === ds.id && primary);
    li.classList.toggle('alt', !!ds && !primary);
    const name = document.createElement('span');
    const alt = ds && ds.files && ds.files.length > 1 ? (primary ? ` · 1 of ${ds.files.length} files` : '') : '';
    name.textContent = `${f.name}${f.used ? ` · ${f.used} dataset(s)` : ''}${alt}`;
    // the three encodings of one session differ only in the extension, which truncation would hide
    const ext = (f.name.match(/\.([a-z0-9]+)$/i) || [, ''])[1].toLowerCase();
    const badge = document.createElement('em');
    badge.className = 'badge';
    badge.textContent = ext;
    // which page and which targets read this file: the same target number may sit on several pages,
    // so the page is always named, and a page with several targets lists them all
    const usage = (f.targets || []).map((u) => {
      const ns = u.targets || [];
      const which = ns.length === 1 ? `Target ${ns[0]}` : `Targets ${ns.join(', ')}`;
      return `Target page: ${u.page} / ${which}`;
    }).join(' · ');
    name.title = `${f.name} (${(f.size / 1024).toFixed(0)} kB)`
      + (primary
        ? (usage ? ` — read by ${usage}` : ' — no target reads this file yet')
        : ` — another encoding of ${primaryName}; the targets read ${primaryName}`
          + (usage ? ` — ${usage}` : ' — no target reads this session yet'));
    name.onclick = async () => {
      if (!ds) return;
      if (!primary) {
        // the CSV/FIT of a session that was marked with the XLSX were not used: clicking them
        // changes nothing, so no target or mapping record starts pointing at them
        setHint(`${f.name} is another encoding of ${primaryName} — the targets read ${primaryName}`);
        return;
      }
      if (!t) { setHint('pick a target first'); return; }
      if (t.dataset === ds.id) { setHint(`${t.label} already reads ${f.name}`); return; }
      // clicking the file a session is recorded with points the selected target at it. A target
      // that already reads another session asks first: clicking around the list must not silently
      // move its mapping to a different session.
      const from = datasetOf(t);
      const fromName = from ? (from.name || datasetFileName(from) || 'another session') : '';
      if (from && from.id !== ds.id) {
        const ok = await askYes('Change the session this target reads',
          `${t.label} on ${currentPlace()?.label || 'this page'} reads ${fromName}.\nPoint it at ${ds.name || f.name} instead?`,
          'Point it here');
        if (!ok) return;
      }
      t.dataset = ds.id;
      t.firstShot = t.firstShot || 1;
      await save(true); renderLists(); renderResults(); draw();
      setHint(`${t.label} now reads ${ds.name || f.name}${ds.series ? ' · series ' + ds.series : ''}`);
    };
    const del = document.createElement('span');
    del.className = 'row-delete';
    del.textContent = '−';
    del.title = 'Remove this file from chrono/ (the session stays while another file of it remains)';
    del.onclick = async (ev) => {
      ev.stopPropagation();
      const sure = await askYes('Remove the chronograph file',
        `${f.name} leaves chrono/.\nIf it is one of several files of the same session, the session stays.`, 'Remove');
      if (!sure) return;
      const res = await api(`/api/chrono-file/${encodeURIComponent(state.dir)}?name=${encodeURIComponent(f.name)}`,
        { method: 'DELETE' });
      state.doc = res.document; state.derived = res.derived || {};
      renderLists(); renderResults(); setHint('removed ' + f.name);
    };
    li.append(name, badge, del);
    list.appendChild(li);
  }
}

el('btn-add-chrono').onclick = async () => {
  if (!state.dir) { setHint('open an entry first'); return; }
  const native = napi();
  if (!native) { el('chrono-file').click(); return; }
  try {
    const path = await native.PickFile('chrono');
    if (!path) return;
    const res = await postPath('/api/chrono-path/' + enc(state.dir), { path });
    state.doc = res.document; state.derived = res.derived || {};
    renderLists(); renderResults(); draw();
    setHint('imported ' + path.split(/[\\/]/).pop());
  } catch (err) { setHint('could not import the chronograph file: ' + err.message); }
};

// ---------- the little envelope carried while a Mapping row is dragged ----------

// It follows the mouse while a shot from the Mapping list is being dragged onto a hole, so you can
// see you are carrying data to associate. The browser's default ghost is suppressed in dragstart.
let dragEnvelope = null;

function envelopeEl() {
  if (dragEnvelope) return dragEnvelope;
  dragEnvelope = document.createElement('div');
  dragEnvelope.id = 'drag-envelope';
  dragEnvelope.className = 'drag-envelope';
  dragEnvelope.hidden = true;
  dragEnvelope.innerHTML = '<svg viewBox="0 0 24 16" width="22" height="15" aria-hidden="true">'
    + '<rect x="1" y="1" width="22" height="14" rx="2" fill="none" stroke="currentColor" stroke-width="1.6"/>'
    + '<path d="M2 2.5l10 7 10-7" fill="none" stroke="currentColor" stroke-width="1.6"/></svg><span></span>';
  document.body.appendChild(dragEnvelope);
  return dragEnvelope;
}

function showDragEnvelope(text, ev) {
  const env = envelopeEl();
  env.querySelector('span').textContent = text;
  env.hidden = false;
  moveDragEnvelope(ev);
}

function moveDragEnvelope(ev) {
  if (!dragEnvelope || dragEnvelope.hidden) return;
  dragEnvelope.style.left = (ev.clientX + 14) + 'px';
  dragEnvelope.style.top = (ev.clientY + 18) + 'px';
}

function hideDragEnvelope() {
  if (dragEnvelope) dragEnvelope.hidden = true;
}

// ---------- the little card that shows a shot's energy and power factor on hover ----------

// The shot table keeps its compact columns; hovering a shot record shows the figures computed from
// its velocity and the target's bullet mass (or supplied by the chronograph file).
let shotPop = null;

function popEl() {
  if (shotPop) return shotPop;
  shotPop = document.createElement('div');
  shotPop.id = 'shot-pop';
  shotPop.className = 'shot-pop';
  shotPop.hidden = true;
  shotPop.innerHTML = '<div class="shot-pop-head"></div><div class="shot-pop-body"></div>';
  document.body.appendChild(shotPop);
  return shotPop;
}

function showShotPop(tr, sv) {
  const pop = popEl();
  const info = sv || {};
  const head = [
    info.shot ? `shot ${info.shot}` : (info.n ? `hole ${info.n}` : ''),
    info.velocity_mps != null ? fmt('velocity', info.velocity_mps) : '',
    info.time ? info.time : '',
  ].filter(Boolean).join(' · ');
  const bits = [];
  if (info.energy_J != null) bits.push(`energy ${fmt('energy', info.energy_J)}`);
  if (info.powerFactor != null) bits.push(`power factor ${Math.round(info.powerFactor * 10) / 10}`);
  pop.querySelector('.shot-pop-head').textContent = head || 'no shot';
  pop.querySelector('.shot-pop-body').textContent = bits.length
    ? bits.join(' · ')
    : 'no energy / power factor (this shot has no velocity or the target has no bullet mass)';
  pop.hidden = false;
  const r = tr.getBoundingClientRect();
  const pw = pop.offsetWidth, ph = pop.offsetHeight;
  const left = Math.min(Math.max(8, r.left + 6), window.innerWidth - pw - 8);
  let top = r.top - ph - 6;
  if (top < 8) top = r.bottom + 6;
  pop.style.left = Math.round(left) + 'px';
  pop.style.top = Math.round(top) + 'px';
}

function hideShotPop() {
  if (shotPop) shotPop.hidden = true;
}

document.addEventListener('scroll', hideShotPop, true);
window.addEventListener('resize', hideShotPop);

// ---------- mapping: which dataset, in which order, and which shot for which hole ----------

function renderMapping() {
  const t = currentTarget();
  const list = el('shots');
  list.innerHTML = '';
  const ds = currentDataset();
  if (!ds) { list.innerHTML = '<li class="hint">no chronograph imported</li>'; fitSidebar(); return; }

  // Which slice of the session this target takes. One session can hold several strings of shots:
  // target 1 on a page reads 1–5, target 2 the next five.
  const info = document.createElement('li');
  info.className = 'map-control';
  info.style.cursor = 'default';
  const n = t ? (t.impacts?.length || 0) : 0;
  const first = (t && t.firstShot) || 1;
  const last = Math.min(ds.shots.length, first + Math.max(n, 1) - 1);
  // the shots this target's holes actually read: the range, except where a hole was linked to a
  // particular shot (e.g. hole 3 reads shot 15, so 15 is lit and 12 is not)
  const onSession = !!t && t.dataset === ds.id;
  const readShots = onSession
    ? (t.impacts || []).map(im => effectiveShot(t, im)).filter(v => v > 0)
    : [];
  const readSet = new Set(readShots);
  const readSorted = [...new Set(readShots)].sort((a, b) => a - b);
  const contiguous = onSession && n > 0 && readShots.length === n
    && readSorted.length === n && readSorted.every((v, k) => v === first + k);
  // the shot the list should show: the one picked for the next hole, else the last one read
  const currentShotIndex = state.pendingShot > 0
    ? Math.min(ds.shots.length, state.pendingShot) - 1
    : (onSession && readSorted.length
      ? Math.min(ds.shots.length, readSorted[readSorted.length - 1]) - 1
      : Math.max(0, Math.min(ds.shots.length - 1, first + Math.max(n, 1) - 2)));
  // A different target or range re-aligns the list to the first shot it reads — the user should see
  // 3, 4 and 6 from the top, not only the last one. Within the same slice, marking holes only scrolls
  // far enough to keep the shot being read in sight.
  const sliceKey = `${t ? t.id : '-'}|${ds.id}|${first}|${ds.shots.length}`;
  const realign = state.mappingKey !== sliceKey;
  state.mappingKey = sliceKey;
  if (t) {
    const lead = document.createElement('span');
    lead.textContent = `${t.label} reads shots`;
    const from = document.createElement('input');
    from.type = 'number'; from.min = '1'; from.max = String(ds.shots.length); from.step = '1';
    from.value = String(first);
    from.title = 'The first shot of this session the target takes';
    from.onchange = async () => {
      const v = Math.max(1, Math.min(ds.shots.length, parseInt(from.value, 10) || 1));
      t.firstShot = v;
      await save(true); renderMapping(); renderResults(); draw();
      setHint(`${t.label} reads shots ${v}–${Math.min(ds.shots.length, v + Math.max(n, 1) - 1)} of ${ds.shots.length}`);
    };
    const tail = document.createElement('span');
    if (!onSession) {
      tail.textContent = `–${last} of ${ds.shots.length} (this target is not on this session)`;
    } else if (contiguous || n === 0) {
      tail.textContent = `–${last} of ${ds.shots.length}`;
    } else {
      tail.textContent = ` of ${ds.shots.length} · holes read ${readSorted.join(', ')}`;
    }
    info.append(lead, from, tail);
  } else {
    const label = document.createElement('span');
    label.textContent = `${ds.shots.length} shots in this session`;
    info.appendChild(label);
  }
  list.appendChild(info);
  ds.shots.forEach((shot, i) => {
    const li = document.createElement('li');
    li.draggable = false;
    li.dataset.index = String(i);
    li.dataset.shot = String(shot.n);
    li.classList.toggle('selected', state.pendingShot === shot.n);
    // the rows this target's holes read (including shots linked one hole at a time), only when it
    // is on this session — a target not yet pointed at it must not look mapped to its shots
    li.classList.toggle('in-range', onSession && readSet.has(shot.n));
    li.classList.toggle('current', onSession && i === currentShotIndex);
    li.textContent = `${shot.n} · ${fmt('velocity', shot.velocity_mps, false)} ${unitOf('velocity').id}${shot.time ? ' · ' + shot.time : ''}`;
    li.onclick = () => {
      if (state.suppressShotClick) return;
      if (state.mode === 'impact') {
        // marking: the next hole is bound to this shot
        state.pendingShot = state.pendingShot === shot.n ? 0 : shot.n;
        state.highlightShot = state.pendingShot;
      } else {
        // looking: show which hole this reading belongs to
        state.highlightShot = state.highlightShot === shot.n ? 0 : shot.n;
      }
      renderMapping(); draw();
      const n = state.mode === 'impact' ? state.pendingShot : state.highlightShot;
      setHint(n ? (state.mode === 'impact' ? `shot ${shot.n} will be bound to the next hole`
        : `hole for shot ${shot.n} is highlighted`) : '');
    };
    // Press on the row, hold and drag: a little envelope follows the mouse; letting go over a
    // hole on the right links that shot to it, over another Mapping row reorders the session.
    // Mouse events rather than the browser's drag-and-drop, which the macOS webview drops here.
    li.onmousedown = (ev) => {
      if (ev.button !== 0 || state.suppressShotClick) return;
      ev.preventDefault();
      const drag = { from: i, shot, li, startX: ev.clientX, startY: ev.clientY, active: false };
      const clearHints = () => document.querySelectorAll('#impacts tr.drag-over, #shots li.drag-over')
        .forEach((e) => e.classList.remove('drag-over'));
      const onMove = (mv) => {
        if (!drag.active) {
          if (Math.hypot(mv.clientX - drag.startX, mv.clientY - drag.startY) < 5) return;
          drag.active = true;
          document.body.classList.add('shot-dragging');
          showDragEnvelope(`${shot.n} · ${fmt('velocity', shot.velocity_mps, false)} ${unitOf('velocity').id}${shot.time ? ' · ' + shot.time : ''}`, mv);
        }
        moveDragEnvelope(mv);
        clearHints();
        const under = document.elementFromPoint(mv.clientX, mv.clientY);
        const tr = under && under.closest('#impacts tbody tr');
        const row = under && under.closest('#shots li');
        if (tr) tr.classList.add('drag-over');
        else if (row && row !== li) row.classList.add('drag-over');
        // scroll the shot table when the pointer nears its top or bottom edge
        const res = document.querySelector('.results');
        if (res) {
          const r = res.getBoundingClientRect();
          if (mv.clientY < r.top + 36) res.scrollTop -= 16;
          else if (mv.clientY > r.bottom - 36) res.scrollTop += 16;
        }
      };
      const onUp = async (up) => {
        window.removeEventListener('mousemove', onMove);
        window.removeEventListener('mouseup', onUp);
        hideDragEnvelope();
        clearHints();
        document.body.classList.remove('shot-dragging');
        if (!drag.active) return;
        state.suppressShotClick = true;
        setTimeout(() => { state.suppressShotClick = false; }, 60);
        if (up.preventDefault) up.preventDefault();
        const under = document.elementFromPoint(up.clientX, up.clientY);
        const tr = under && under.closest('#impacts tbody tr');
        const row = under && under.closest('#shots li');
        if (row && row !== li) {
          // reorder the session: the shot takes the dropped-on row's place
          const to = Number(row.dataset.index);
          if (!Number.isFinite(to) || to === drag.from) return;
          const [moved] = ds.shots.splice(drag.from, 1);
          ds.shots.splice(to, 0, moved);
          ds.shots.forEach((s, n) => { s.n = n + 1; });
          await save(); renderMapping(); renderResults();
          setHint('chronograph order changed');
          return;
        }
        if (!tr || !t) return;
        const hole = Number(tr.dataset.n);
        const im = (t.impacts || []).find(x => x.n === hole);
        if (!im) return;
        const shotNo = drag.shot.n;
        // one shot, one hole: a shot already read by another hole has to be unlinked there first
        const other = (t.impacts || []).find(x => x.n !== im.n && effectiveShot(t, x) === shotNo);
        if (other) {
          setHint(`shot ${shotNo} already belongs to hole ${other.n} — unlink it in the shot table first`);
          draw();
          return;
        }
        im.datasetShot = shotNo;
        im.time = undefined;
        im.velocity_mps = undefined;
        await save(true); renderLists(); draw(); renderResults();
        setHint(`hole ${im.n} now reads shot ${shotNo} of ${ds.shots.length}`);
      };
      window.addEventListener('mousemove', onMove);
      window.addEventListener('mouseup', onUp);
    };
    list.appendChild(li);
  });
  fitSidebar();
  const row = list.querySelector(`li[data-index="${realign ? Math.max(0, first - 1) : currentShotIndex}"]`);
  if (row) {
    if (realign) {
      const lr = list.getBoundingClientRect(), rr = row.getBoundingClientRect();
      list.scrollTop += rr.top - lr.top; // the slice's first shot at the top of the list
    } else {
      row.scrollIntoView({ block: 'nearest' }); // only when it has left the pane
    }
  }
}

// ---------- canvas: view, drawing ----------

async function loadImage() {
  const place = currentPlace();
  state.image = null;
  if (!place || !place.photo) return;
  const img = new Image();
  img.src = `/media/${encodeURIComponent(state.dir)}/${place.photo}`;
  await new Promise((res) => { img.onload = res; img.onerror = res; });
  state.image = img.naturalWidth ? img : null;
}

function canvasSize() {
  const wrap = el('stage');
  canvas.width = Math.max(10, wrap.clientWidth);
  canvas.height = Math.max(10, wrap.clientHeight);
}

function fitView() {
  canvasSize();
  const img = state.image;
  if (!img) { state.view = { scale: 1, ox: 0, oy: 0 }; return; }
  const scale = Math.min(canvas.width / img.naturalWidth, canvas.height / img.naturalHeight) * 0.98;
  state.view = {
    scale,
    ox: (canvas.width - img.naturalWidth * scale) / 2,
    oy: (canvas.height - img.naturalHeight * scale) / 2,
  };
  updateZoomLabel();
}

function updateZoomLabel() { el('zoom-level').textContent = `${Math.round(state.view.scale * 100)} %`; }

function zoomAt(mx, my, factor) {
  const v = state.view;
  const next = Math.min(8, Math.max(0.1, v.scale * factor));
  const ix = (mx - v.ox) / v.scale, iy = (my - v.oy) / v.scale;
  v.scale = next;
  v.ox = mx - ix * next;
  v.oy = my - iy * next;
  updateZoomLabel(); draw();
}

const toScreen = (p) => ({ x: state.view.ox + p.x * state.view.scale, y: state.view.oy + p.y * state.view.scale });
const toImage = (p) => ({ x: (p.x - state.view.ox) / state.view.scale, y: (p.y - state.view.oy) / state.view.scale });

function draw() {
  const place = currentPlace();
  const img = state.image;
  // the message says what is wrong and what fixes it: no page, no photo, or a photo that is gone
  const empty = el('empty');
  empty.style.display = img ? 'none' : 'grid';
  if (!img) {
    empty.textContent = !place
      ? 'No target page yet — add one, then choose its photo.'
      : place.photo
        ? `The photo this page names (${place.photo.split('/').pop()}) is not in source_artefacts/ — use “Replace…” in the Page card.`
        : 'This target page has no photo yet — use “Add photo…” in the Page card.';
  }
  canvasSize();
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  if (!img) return;

  const v = state.view;
  ctx.drawImage(img, v.ox, v.oy, img.naturalWidth * v.scale, img.naturalHeight * v.scale);

  const pxPerMm = place?.pxPerMm || 0;
  for (const t of place?.targets || []) {
    const selected = t.id === state.targetId;
    drawAim(t, selected);
    drawImpacts(t, pxPerMm, selected);
    drawGroup(t, pxPerMm, selected);
  }
  drawReference(place);
  drawNumbers();
  drawGhost();
  drawRubberBand();
  if (state.showCard) drawCards();
}

// ---------- the targets' numbers ----------
//
// Each target carries its number on the page, the same number the Targets list shows beside it, so a
// sheet of four targets says which is which. It sits beside the aim until the user drags it, and the
// placement is a fraction of the picture — so the page, the export and the report agree.

// copyLoad copies what a shooter repeats for every target on the same day — the rifle and the load —
// and leaves this target's own aim, holes, session and card placements alone.
function copyLoad(to, from) {
  to.gun = from.gun ? JSON.parse(JSON.stringify(from.gun)) : {};
  to.caliber = from.caliber || '';
  to.bulletDiameter_mm = from.bulletDiameter_mm ?? 0;
  if (from.load) to.load = JSON.parse(JSON.stringify(from.load));
  else delete to.load;
}

const numberOf = (t) => (currentPlace()?.targets || []).findIndex(x => x.id === t.id) + 1;

function numberFont() {
  const img = state.image;
  return img ? Math.max(14, img.naturalWidth * 0.011) * state.view.scale : 0;
}

function numberPoint(t) {
  const img = state.image;
  if (!img) return { x: 0, y: 0 };
  if (t.number) return { x: t.number.x * img.naturalWidth, y: t.number.y * img.naturalHeight };
  return { x: t.aim.x + 24, y: t.aim.y - 24 };
}

function drawNumbers() {
  const place = currentPlace(), img = state.image;
  if (!place || !img) return;
  const font = numberFont();
  if (font < 8) return;
  const r = font * 0.95;
  ctx.save();
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.font = `700 ${Math.max(10, font)}px system-ui, sans-serif`;
  (place.targets || []).forEach((t, i) => {
    if (!t.aim || (!t.aim.x && !t.aim.y)) return;
    const p = toScreen(numberPoint(t));
    ctx.beginPath();
    ctx.arc(p.x, p.y, r, 0, Math.PI * 2);
    ctx.fillStyle = 'rgba(24,28,35,.9)';
    ctx.fill();
    const selected = state.numberPick && state.numberPick.target.id === t.id;
    ctx.strokeStyle = selected ? '#3b82f6' : 'rgba(120,132,150,.75)';
    ctx.lineWidth = selected ? 2 : 1;
    // dotted while it is being placed: the ring says "this is picked up, put me down"
    if (selected) ctx.setLineDash([3, 3]);
    ctx.stroke();
    ctx.setLineDash([]);
    ctx.fillStyle = '#ffffff';
    ctx.fillText(String(i + 1), p.x, p.y + 0.5);
  });
  ctx.restore();
}

// numberAt is the target whose number badge is under the pointer, if any.
function numberAt(sp) {
  const place = currentPlace(), img = state.image;
  if (!place || !img) return null;
  const r = Math.max(12, numberFont());
  for (const t of place.targets || []) {
    if (!t.aim || (!t.aim.x && !t.aim.y)) continue;
    const p = toScreen(numberPoint(t));
    if (Math.hypot(sp.x - p.x, sp.y - p.y) <= r) return t;
  }
  return null;
}

// The number is picked up with a click: its ring turns dotted and it follows the pointer until a
// click or Enter puts it down; Escape puts it back where it was.
function selectNumber(t) {
  state.targetId = t.id;
  state.numberPick = { target: t, previous: t.number ? { ...t.number } : null };
  canvas.style.cursor = 'move';
  renderLists(); renderResults(); draw();
  setHint(`moving the number of ${t.label} — click or press Enter to place it, Escape to cancel`);
}

async function placeNumber() {
  const pick = state.numberPick;
  if (!pick) return;
  state.numberPick = null;
  setModeCursor();
  await save();
  draw();
  setHint(`the number of ${pick.target.label} is placed`);
}

function cancelNumber() {
  const pick = state.numberPick;
  if (!pick) return;
  state.numberPick = null;
  if (pick.previous) pick.target.number = pick.previous;
  else delete pick.target.number;
  setModeCursor();
  draw();
  setHint('number placement cancelled');
}

// numberFraction is where the pointer sits, as a fraction of the picture.
function numberFraction(sp) {
  const img = state.image;
  const x = (sp.x - state.view.ox) / state.view.scale;
  const y = (sp.y - state.view.oy) / state.view.scale;
  return {
    x: Math.min(1, Math.max(0, x / img.naturalWidth)),
    y: Math.min(1, Math.max(0, y / img.naturalHeight)),
  };
}

const RING_IN = 6.4;   // a hole that counts
const RING_OUT = 4.4;  // a hole taken out of the group
const RING_HL = 8.0;   // the hole a chronograph reading points at
const GHOST = 0.8;

function drawAim(t, selected) {
  if (!t.aim.x && !t.aim.y) return;
  const p = toScreen(t.aim);
  const len = 12;
  ctx.save();
  ctx.strokeStyle = '#2f6fd0';
  ctx.lineWidth = selected ? 1.6 : 1;
  ctx.beginPath();
  ctx.moveTo(p.x - len, p.y); ctx.lineTo(p.x + len, p.y);
  ctx.moveTo(p.x, p.y - len); ctx.lineTo(p.x, p.y + len);
  ctx.stroke();
  ctx.beginPath(); ctx.arc(p.x, p.y, 5, 0, Math.PI * 2); ctx.stroke();
  ctx.restore();
}

function drawImpacts(t, pxPerMm, selected) {
  for (const im of t.impacts || []) {
    if (!t.aim.x && !t.aim.y) continue;
    const p = toScreen({ x: t.aim.x + im.x_mm * pxPerMm, y: t.aim.y - im.y_mm * pxPerMm });
    const shot = linkedShot(t, im);
    const bound = state.pendingShot && shot === state.pendingShot;
    const highlighted = state_highlight() && shot === state_highlight();
    ctx.save();
    const r = im.ignored ? RING_OUT : highlighted ? RING_HL : RING_IN;
    ctx.strokeStyle = im.ignored ? '#8a94a0' : highlighted ? '#ff3b30' : bound ? '#f0a020' : '#3b82f6';
    ctx.fillStyle = im.ignored ? 'rgba(0,0,0,0)' : highlighted ? 'rgba(255,59,48,.22)'
      : bound ? 'rgba(240,160,32,.22)' : 'rgba(59,130,246,.18)';
    ctx.lineWidth = highlighted || bound || selected ? 1.8 : 1.3;
    ctx.beginPath(); ctx.arc(p.x, p.y, r, 0, Math.PI * 2);
    ctx.fill(); ctx.stroke();
    ctx.fillStyle = im.ignored ? '#8a94a0' : highlighted ? '#ff8a80' : bound ? '#f0c070' : '#9dc1ff';
    ctx.font = '600 10px system-ui, sans-serif';
    ctx.textAlign = 'left'; ctx.textBaseline = 'middle';
    ctx.fillText(String(im.n), p.x + r + 3, p.y);
    ctx.restore();
  }
  const dv = view(currentPlace(), t);
  if (dv && dv.group.count > 0 && pxPerMm > 0) {
    const p = toScreen({ x: t.aim.x + dv.group.poi_x_mm * pxPerMm, y: t.aim.y - dv.group.poi_y_mm * pxPerMm });
    ctx.save(); ctx.fillStyle = '#d1242f';
    ctx.beginPath(); ctx.arc(p.x, p.y, 3.5, 0, Math.PI * 2); ctx.fill(); ctx.restore();
  }
}

function drawGroup(t, pxPerMm, selected) {
  const dv = view(currentPlace(), t);
  if (!dv || dv.group.count < 2 || !pxPerMm) return;
  const c = toScreen({ x: t.aim.x + dv.group.poi_x_mm * pxPerMm, y: t.aim.y - dv.group.poi_y_mm * pxPerMm });
  const r = (dv.group.es_mm / 2) * pxPerMm * state.view.scale;
  ctx.save();
  ctx.strokeStyle = selected ? '#d1242f' : 'rgba(209,36,47,.55)';
  ctx.lineWidth = 1.4;
  ctx.beginPath(); ctx.arc(c.x, c.y, r, 0, Math.PI * 2); ctx.stroke();
  ctx.restore();
}

function drawReference(place) {
  const ref = place?.reference;
  if (!ref?.length_mm) return;
  const a = toScreen(ref.from), b = toScreen(ref.to);
  ctx.save();
  ctx.strokeStyle = '#e0a030'; ctx.lineWidth = 1.2; ctx.setLineDash([6, 4]);
  ctx.beginPath(); ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y); ctx.stroke();
  ctx.restore();
}

function drawRubberBand() {
  if (state.mode !== 'reference' || state.clicks.length !== 1 || !state.hover) return;
  const a = toScreen(state.clicks[0]), b = toScreen(state.hover);
  ctx.save();
  ctx.strokeStyle = '#3b82f6'; ctx.lineWidth = 1.4;
  ctx.beginPath(); ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y); ctx.stroke();
  ctx.beginPath(); ctx.arc(a.x, a.y, 4, 0, Math.PI * 2); ctx.stroke();
  ctx.restore();
}

function drawGhost() {
  if (state.mode !== 'impact' || !state.hover) return;
  const t = currentTarget(), place = currentPlace();
  if (!t || !place?.pxPerMm) return;
  const p = toScreen(state.hover);
  const r = Math.max(3.2, (t.bulletDiameter_mm / 2) * place.pxPerMm * state.view.scale * GHOST);
  ctx.save();
  ctx.strokeStyle = state.pendingShot ? 'rgba(240,160,32,.95)' : 'rgba(59,130,246,.9)';
  ctx.fillStyle = state.pendingShot ? 'rgba(240,160,32,.15)' : 'rgba(59,130,246,.12)';
  ctx.lineWidth = 1.4;
  ctx.beginPath(); ctx.arc(p.x, p.y, r, 0, Math.PI * 2);
  ctx.fill(); ctx.stroke();
  ctx.restore();
}

// ---------- the overlay blocks: the Group box and the Chronograph box, both placeable ----------

// The card is sized in the same fraction of the photograph that the export uses (0.22 of its
// width), and laid out with the same fractions of its own width — the renderer uses these numbers
// too, so the box on screen and the box in the PNG are the same box.
const CARD_W_FRACTION = 0.30;
const cardPadFrac = 0.045, cardTitleFrac = 0.055, cardRowFrac = 0.05, cardStepFrac = 0.078;
const cardHeight = (w, rows) => 2 * cardPadFrac * w + cardTitleFrac * w * 1.3 + rows * cardStepFrac * w;

function panelOf(t, which) {
  if (which === 'chrono') {
    if (!t.panelChrono || (!t.panelChrono.x && !t.panelChrono.y)) {
      const g = t.panel || { x: 0.62, y: 0.06 };
      return { x: g.x, y: Math.min(0.82, g.y + 0.14), scale: 1 };
    }
    return t.panelChrono;
  }
  return t.panel || { x: 0.62, y: 0.06, scale: 1 };
}

function cardRect(which = 'group') {
  const t = currentTarget(), img = state.image;
  if (!t || !img) return null;
  const panel = panelOf(t, which);
  const p = toScreen({ x: (panel.x || 0) * img.naturalWidth, y: (panel.y || 0) * img.naturalHeight });
  const w = Math.max(160, CARD_W_FRACTION * img.naturalWidth * state.view.scale);
  return { x: p.x, y: p.y, w, h: cardHeight(w, 5) };
}

function drawBox(r, title) {
  ctx.save();
  ctx.fillStyle = 'rgba(24,28,35,.86)';
  ctx.strokeStyle = 'rgba(120,132,150,.7)';
  ctx.lineWidth = 1;
  ctx.beginPath();
  if (ctx.roundRect) ctx.roundRect(r.x, r.y, r.w, r.h, 4);
  else ctx.rect(r.x, r.y, r.w, r.h);
  ctx.fill(); ctx.stroke();
  const pad = cardPadFrac * r.w;
  ctx.fillStyle = '#dde3ea';
  ctx.font = `600 ${Math.max(9, cardTitleFrac * r.w)}px system-ui, sans-serif`;
  ctx.textAlign = 'left'; ctx.textBaseline = 'top';
  ctx.fillText(title, r.x + pad, r.y + pad);
  ctx.restore();
}

function drawRows(r, rows) {
  ctx.save();
  const pad = cardPadFrac * r.w;
  ctx.font = `${Math.max(8, cardRowFrac * r.w)}px system-ui, sans-serif`;
  ctx.textAlign = 'left'; ctx.textBaseline = 'top';
  const step = cardStepFrac * r.w;
  const startY = r.y + pad + cardTitleFrac * r.w * 1.3;
  rows.forEach(([k, v], i) => {
    const y = startY + i * step;
    ctx.fillStyle = '#8a94a0'; ctx.fillText(k, r.x + pad, y);
    ctx.fillStyle = '#dde3ea'; ctx.fillText(v, r.x + pad + 0.30 * r.w, y);
  });
  ctx.restore();
}

function drawCards() {
  const t = currentTarget(), place = currentPlace();
  const dv = t ? view(place, t) : null;
  if (!t || !dv) return;

  const rg = cardRect('group');
  if (rg) {
    drawBox(rg, t.label);
    const s = dv.group;
    drawRows(rg, [
      ['Group', `${fmt('length', s.es_mm)} (${angleText(s.group_moa, s.group_mil)})`],
      ['W / H', `${fmt('length', s.width_mm, false)} / ${fmt('length', s.height_mm)}`],
      ['MR', fmt('length', s.mr_mm)],
      ['POI', `${fmt('length', s.poi_x_mm, false)} / ${fmt('length', s.poi_y_mm)}`],
      ['CEP', fmt('length', s.cep_mm)],
    ]);
  }

  const rc = cardRect('chrono');
  if (rc) {
    drawBox(rc, 'Chronograph');
    const ss = dv.session;
    drawRows(rc, [
      ['shots', String(ss.count)],
      ['average', ss.average_mps ? fmt('velocity', ss.average_mps) : '—'],
      ['SD (n−1)', ss.sd_mps ? fmt('velocity', ss.sd_mps) : '—'],
      ['SD (n)', ss.sd_population_mps ? fmt('velocity', ss.sd_population_mps) : '—'],
      ['spread', ss.spread_mps ? fmt('velocity', ss.spread_mps) : '—'],
    ]);
  }
}

// ---------- interaction ----------

function setModeCursor() {
  canvas.style.cursor = state.mode === 'none' ? (state.drag ? 'grabbing' : 'grab') : 'crosshair';
}

function setMode(mode) {
  state.mode = mode;
  state.clicks = [];
  document.querySelectorAll('.mode').forEach(b => b.classList.toggle('active', b.dataset.mode === mode));
  setModeCursor();
  setHint({ none: 'drag to pan, wheel to zoom',
    reference: 'click one end, then the other — the previous reference is cleared',
    aim: 'click the point of aim',
    impact: 'move the circle, then click to place the hole' }[mode] || '');
  draw();
}

canvas.addEventListener('wheel', (ev) => {
  if (!state.image || !el('zoom-enable').checked) return;
  ev.preventDefault();
  const r = canvas.getBoundingClientRect();
  const step = state.cfg.zoomStep || 1.15;
  zoomAt(ev.clientX - r.left, ev.clientY - r.top, ev.deltaY < 0 ? step : 1 / step);
}, { passive: false });

canvas.addEventListener('mousemove', (ev) => {
  const r = canvas.getBoundingClientRect();
  const sp = { x: ev.clientX - r.left, y: ev.clientY - r.top };
  state.hover = toImage(sp);
  if (state.drag) {
    state.view.ox = state.drag.ox + (sp.x - state.drag.from.x);
    state.view.oy = state.drag.oy + (sp.y - state.drag.from.y);
    draw(); return;
  }
  if (state.numberPick) {
    state.numberPick.target.number = numberFraction(sp);
    draw();
    return;
  }
  if (state.cardDrag) {
    const img = state.image;
    const panel = {
      x: Math.min(1, Math.max(0, (sp.x - state.cardDrag.dx - state.view.ox) / state.view.scale / img.naturalWidth)),
      y: Math.min(1, Math.max(0, (sp.y - state.cardDrag.dy - state.view.oy) / state.view.scale / img.naturalHeight)),
      scale: 1,
    };
    if (state.cardDrag.which === 'chrono') state.cardDrag.target.panelChrono = panel;
    else state.cardDrag.target.panel = panel;
    draw(); return;
  }
  if (state.mode === 'reference' || state.mode === 'impact') draw();
});

canvas.addEventListener('mousedown', (ev) => {
  if (!state.image) return;
  const r = canvas.getBoundingClientRect();
  const sp = { x: ev.clientX - r.left, y: ev.clientY - r.top };
  if (state.mode === 'none') {
    // a picked-up number is put down where the press happens; a press on a badge picks it up; one
    // inside a block moves the block; anywhere else pans the page
    if (state.numberPick) {
      state.numberPick.target.number = numberFraction(sp);
      placeNumber();
      return;
    }
    const badge = numberAt(sp);
    if (badge) {
      selectNumber(badge);
      return;
    }
    if (state.showCard) {
      for (const which of ['group', 'chrono']) {
        const card = cardRect(which);
        if (card && sp.x >= card.x && sp.x <= card.x + card.w && sp.y >= card.y && sp.y <= card.y + card.h) {
          state.cardDrag = { target: currentTarget(), which, dx: sp.x - card.x, dy: sp.y - card.y };
          canvas.style.cursor = 'grabbing';
          return;
        }
      }
    }
    state.drag = { from: sp, ox: state.view.ox, oy: state.view.oy };
    setModeCursor();
  }
});

window.addEventListener('mouseup', async () => {
  if (state.cardDrag) { state.cardDrag = null; canvas.style.cursor = 'grab'; await save(); }
  if (state.drag) { state.drag = null; setModeCursor(); }
});

window.addEventListener('keydown', (ev) => {
  if ((ev.metaKey || ev.ctrlKey) && (ev.key === 's' || ev.key === 'S')) {
    ev.preventDefault();
    commitSave().catch((err) => setHint('could not save: ' + err.message));
    return;
  }
  if (ev.key === 'Enter' && state.numberPick) { ev.preventDefault(); placeNumber(); return; }
  if (ev.key === 'Escape' && state.numberPick) { ev.preventDefault(); cancelNumber(); return; }
  if (ev.key === 'Escape' && state.mode !== 'none') { setMode('none'); setHint(''); }
});

canvas.addEventListener('click', async (ev) => {
  const place = currentPlace();
  if (!place || !state.image) return;
  const r = canvas.getBoundingClientRect();
  const p = toImage({ x: ev.clientX - r.left, y: ev.clientY - r.top });

  if (state.mode === 'reference') {
    state.clicks.push(p);
    if (state.clicks.length === 1) { draw(); setHint('now the other end — the line follows the mouse'); return; }
    const [a, b] = state.clicks;
    const len = parseFloat(await askText('Distance between the two points',
      'The known length on the paper, in millimetres', state.cfg.referenceLength_mm || 20, 'Set') || '0');
    state.clicks = [];
    if (!(len > 0)) { draw(); return; }
    place.reference = { from: a, to: b, length_mm: len, preset: 'custom' };
    place.pxPerMm = Math.hypot(b.x - a.x, b.y - a.y) / len;
    await save(); renderLists(); draw(); renderResults();
    setMode('none');
    setHint(`scale ${place.pxPerMm.toFixed(3)} px/mm — look and pan, then set the point of aim`);
    return;
  }

  if (state.mode === 'aim') {
    let t = currentTarget();
    if (!t) { t = newTarget(place); state.targetId = t.id; }
    t.aim = p;
    await save(); renderLists(); draw(); renderResults();
    setMode('none');
    setHint('aim set — look and pan, then mark the holes');
    return;
  }

  if (state.mode === 'impact') {
    const t = currentTarget();
    if (!t || !place.pxPerMm) { setHint('pick a target and set the scale first'); return; }
    if (!t.aim.x && !t.aim.y) { setHint('set the point of aim first'); return; }
    const n = (t.impacts?.length || 0) + 1;
    t.impacts = t.impacts || [];
    const impact = {
      n,
      x_mm: (p.x - t.aim.x) / place.pxPerMm,
      y_mm: -(p.y - t.aim.y) / place.pxPerMm,
    };
    if (state.pendingShot) { impact.datasetShot = state.pendingShot; state.pendingShot = 0; }
    t.impacts.push(impact);
    await save(); renderLists(); draw(); renderMapping(); renderResults();
    setHint(`${n} hole(s)`);
  }
});

document.querySelectorAll('.mode').forEach(b => {
  b.onclick = async () => {
    // entering "set reference" clears the page's previous two points
    if (b.dataset.mode === 'reference') {
      const place = currentPlace();
      if (place && (place.reference?.length_mm || place.pxPerMm)) {
        place.reference = { from: { x: 0, y: 0 }, to: { x: 0, y: 0 }, length_mm: 0 };
        place.pxPerMm = 0;
        await save(); renderLists();
      }
    }
    setMode(b.dataset.mode);
  };
});

el('btn-overlay').onclick = async () => {
  state.showCard = !state.showCard;
  const t = currentTarget();
  if (state.showCard && t && (!t.panelChrono || (!t.panelChrono.x && !t.panelChrono.y))) {
    // give the chronograph block a position of its own now, or it would keep stacking under the
    // group block and appear to move with it
    const g = t.panel || { x: 0.62, y: 0.06 };
    t.panelChrono = { x: g.x, y: Math.min(0.8, g.y + 0.22), scale: 1 };
    await save(true);
  }
  draw();
};

// Export writes the picture, not the data: one PNG per target into output_artefacts/.
el('btn-export').onclick = async () => {
  const place = currentPlace(), t = currentTarget();
  if (!place || !t) { setHint('pick a page and a target first'); return; }
  if (!t.aim || (!t.aim.x && !t.aim.y)) { setHint('set the point of aim on ' + t.label + ' first'); return; }
  if (!t.impacts || t.impacts.length === 0) { setHint('mark the holes on ' + t.label + ' first'); return; }
  if (!place.pxPerMm) { setHint('set the reference scale on this page first'); return; }
  const res = await api('/api/export/' + encodeURIComponent(state.dir), {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    // the export is the overlay: the card goes in whether or not it is being previewed
    body: JSON.stringify({ place: place.id, target: t.id, card: true }),
  });
  state.doc = res.document; state.derived = res.derived || {};
  renderLists(); renderResults();
  setHint('saved ' + res.files.join(', '));
};
el('zoom-in').onclick = () => zoomAt(canvas.width / 2, canvas.height / 2, state.cfg.zoomStep || 1.15);
el('zoom-out').onclick = () => zoomAt(canvas.width / 2, canvas.height / 2, 1 / (state.cfg.zoomStep || 1.15));
el('zoom-fit').onclick = () => { fitView(); draw(); };

// The first shot of the session this target takes: the one after whatever the page's targets
// already read, so target 1 takes 1–5, target 2 takes 6–10, from one session.
function nextShot(place) {
  let end = 0;
  for (const t of place.targets || []) {
    const first = t.firstShot || 1;
    end = Math.max(end, first + Math.max(t.impacts?.length || 0, 1) - 1);
  }
  return end + 1;
}

function newTarget(place) {
  const t = {
    id: newId('T'),
    label: 'Target ' + ((place.targets?.length || 0) + 1),
    aim: { x: 0, y: 0 }, gun: { name: '' }, caliber: '', bulletDiameter_mm: 7.82,
    impacts: [], dataset: datasets()[0]?.id || '', firstShot: nextShot(place),
    panel: { x: 0.62, y: 0.06, scale: 1 },
  };
  place.targets = place.targets || [];
  place.targets.push(t);
  return t;
}

el('btn-add-place').onclick = async () => {
  if (!state.doc) return;
  const dist = parseFloat(await askText('Target distance', 'Metres from the firing point to the paper', '100', 'Create') || '0');
  if (!(dist > 0)) return;
  const place = {
    id: newId('P'),
    label: `${dist} m`, distance_m: dist, photo: '', photoOriginalName: '',
    reference: {}, pxPerMm: 0, targets: [],
  };
  state.doc.entry.shotPlaces = state.doc.entry.shotPlaces || [];
  state.doc.entry.shotPlaces.push(place);
  state.placeId = place.id; state.targetId = null;
  await save(); renderLists(); renderResults();
  // straight into the picker: a page without a photo is a page nobody wanted
  await pickPagePhoto(place);
};

el('btn-add-target').onclick = async () => {
  const place = currentPlace();
  if (!place) { setHint('add a page first'); return; }
  const t = newTarget(place);
  state.targetId = t.id;
  await save(); renderLists(); draw(); renderResults();
};


el('chrono-file').onchange = async (ev) => {
  const f = ev.target.files[0];
  if (!f || !state.dir) return;
  const fd = new FormData(); fd.append('file', f);
  const res = await api('/api/chrono/' + encodeURIComponent(state.dir), { method: 'POST', body: fd });
  state.doc = res.document; state.derived = res.derived || {};
  renderLists(); renderResults(); setHint('imported ' + f.name);
};

// The header's photo button is a plain library: the picture is copied into photos/ and nothing else
// happens. A target page gets its own photo when the page is created.
el('photo-file').onchange = async (ev) => {
  const f = ev.target.files[0];
  if (!f || !state.dir) return;
  const fd = new FormData(); fd.append('file', f);
  const res = await api('/api/photos/' + encodeURIComponent(state.dir), { method: 'POST', body: fd });
  renderPhotos();
  setHint('photo imported: ' + res.path);
};

// the file browser a new target page opens
el('page-photo-file').onchange = async (ev) => {
  const f = ev.target.files[0];
  const place = currentPlace();
  if (!f || !place) return;
  const fd = new FormData(); fd.append('file', f);
  const res = await api(`/api/photo/${encodeURIComponent(state.dir)}?place=${encodeURIComponent(place.id)}`,
    { method: 'POST', body: fd });
  place.photo = res.photo; place.photoSource = res.source; place.photoOriginalName = res.originalName;
  await save(); await loadImage(); fitView(); draw(); renderLists(); renderResults();
  setHint('photo added to ' + place.label);
};

// The load picker: a file browser that starts in the first of loads.roots, so the user can walk to
// the file rather than being shown whatever happened to be found.
async function openLoadPicker(t) {
  if (napi()) {
    // the window has the platform's Open panel; a browser cannot read the path it returns, so the
    // page keeps its own browser there
    try {
      const path = await napi().PickFile('load');
      if (path) await chooseLoad({ path, name: path.split(/[\\/]/).pop() });
    } catch (err) { setHint('could not open the load: ' + err.message); }
    return;
  }
  el('loads').showModal();
  await browseInto('');
}

async function browseInto(path) {
  const list = el('loads-list');
  list.innerHTML = '<li class="hint">reading…</li>';
  let b;
  try { b = await api('/api/browse' + (path ? '?path=' + encodeURIComponent(path) : '')); }
  catch (e) { list.innerHTML = '<li class="hint">' + e.message + '</li>'; return; }

  el('loads-path').textContent = b.path || 'no load folder — set loads.roots in config.json';
  list.innerHTML = '';

  if (b.parent) {
    const up = document.createElement('li');
    up.textContent = '..';
    up.onclick = () => browseInto(b.parent);
    list.appendChild(up);
  }
  for (const d of b.dirs || []) {
    const li = document.createElement('li');
    li.textContent = d + '/';
    li.onclick = () => browseInto(b.path + '/' + d);
    list.appendChild(li);
  }
  for (const f of b.files || []) {
    const li = document.createElement('li');
    li.textContent = (f.source === 'grt' ? 'GRT · ' : 'CSR · ') + f.name;
    li.title = f.path;
    li.onclick = () => chooseLoad(f);
    list.appendChild(li);
  }
  if (!(b.dirs || []).length && !(b.files || []).length) {
    list.innerHTML += '<li class="hint">nothing here</li>';
  }
}

async function chooseLoad(f) {
  const t = currentTarget();
  if (!t) { setHint('pick a target first'); return; }
  try {
    const info = await api('/api/load/read', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: f.path }) });
    t.load = t.load || {};
    t.load.source = info.source;
    t.load.path = info.path;
    if (info.title) t.load.title = info.title;
    if (info.propellant) {
      t.load.propellant = info.propellant;
      delete t.load.powderMake;
      delete t.load.powderModel;
    }
    // what else a ChamberSim load file tells us: coefficients, bullet length and the rest that
    // travels with the record even when the card does not show it
    const take = (key, infoKey = key) => {
      if (info[infoKey] != null && info[infoKey] !== '') t.load[key] = info[infoKey];
      else delete t.load[key];
    };
    take('g1BC'); take('g7BC'); take('bulletLength_mm');
    take('caseVolume_ml'); take('caseLength_mm');
    take('barrelLength_mm'); take('twistLength_mm'); take('seatingDepth_mm');
    take('bulletTail_mm'); take('bulletTailDiaA_mm'); take('bulletTailDiaB_mm');
    take('bulletTailType'); take('bulletUBCS'); take('bulletMaterial');
    take('bulletLot'); take('powderLot');
    if (info.charge_gr != null) t.load.charge_gr = info.charge_gr;
    if (info.projectileMass_gr != null) t.load.projectileMass_gr = info.projectileMass_gr;
    if (info.coal_mm != null) t.load.coal_mm = info.coal_mm;
    if (info.bulletMake) t.load.bulletMake = info.bulletMake;
    if (info.bulletModel) t.load.bulletModel = info.bulletModel;
    if (info.caliber && !t.caliber) t.caliber = info.caliber;
    if (info.gunName) t.gun = { id: t.gun?.id || '', name: info.gunName };
    if (info.bulletDiameter_mm) t.bulletDiameter_mm = info.bulletDiameter_mm;
    await save(true); renderResults(); renderLists();
    el('loads').close();
    setHint(`load read: ${info.title || f.name}`);
  } catch (e) { setHint('could not read: ' + e.message); }
}

// ---------- results ----------

// The folder is named after date, location and shooter. When those change, ask the server what the
// directory would be called (one implementation of the rule, in Go) and offer to rename it.
async function maybeRename() {
  const e = state.doc.entry;
  const body = JSON.stringify({ date: e.date, location: e.location?.name || '', shooter: e.shooter || '' });
  let want = state.dir;
  try {
    const p = await api('/api/entry-rename/' + encodeURIComponent(state.dir) + '?preview=1', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body,
    });
    want = p.dir;
  } catch { await save(true); return; }
  if (want === state.dir) { await save(true); return; }
  const ok = await askYes('Rename the entry folder', `${state.dir}\n→  ${want}`, 'Rename');
  if (!ok) { await save(true); return; }
  const res = await api('/api/entry-rename/' + encodeURIComponent(state.dir), {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body,
  });
  state.dir = res.dir;
  await loadEntries();
  await loadEntry(res.dir);
  setHint('entry renamed to ' + res.dir);
}

// The mapping list takes the room that is left in the sidebar, down to the status bar: unfolding
// a section above it takes rows away, folding one gives them back.
function fitSidebar() {
  const list = el('shots');
  const status = el('status');
  if (!list) return;
  const bottom = (status ? status.getBoundingClientRect().top : window.innerHeight) - 12;
  const top = list.getBoundingClientRect().top;
  list.style.maxHeight = Math.max(90, Math.floor(bottom - top)) + 'px';
}

// Where the entry is on a map: the coordinates if it has them, else the place's name.
function mapsURL(loc) {
  if (!loc) return '';
  if (typeof loc.latitude === 'number' && typeof loc.longitude === 'number') {
    return `https://maps.google.com/?q=${loc.latitude},${loc.longitude}`;
  }
  if (loc.name) return `https://maps.google.com/?q=${encodeURIComponent(loc.name)}`;
  return '';
}

// The title bar shows the entry's name: date · location · shooter. Clicking it asks for the three
// parts, shows the directory they produce, and moves the whole directory with them.
async function openRenameEntry() {
  const e = state.doc?.entry;
  if (!e) { setHint('open an entry first'); return; }
  el('rename-date').value = e.date || '';
  el('rename-location').value = e.location?.name || '';
  el('rename-shooter').value = e.shooter || '';
  await previewRename();
  el('rename-entry').showModal();
}

function renameBody() {
  return JSON.stringify({
    date: el('rename-date').value.trim(),
    location: el('rename-location').value.trim(),
    shooter: el('rename-shooter').value.trim(),
  });
}

async function previewRename() {
  const box = el('rename-preview');
  try {
    const want = await api('/api/entry-rename/' + encodeURIComponent(state.dir) + '?preview=1', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: renameBody(),
    });
    box.textContent = want.dir === state.dir
      ? `directory stays ${state.dir}`
      : `directory: ${state.dir}  →  ${want.dir}`;
  } catch (err) { box.textContent = 'cannot rename: ' + err.message; }
}

for (const id of ['rename-date', 'rename-location', 'rename-shooter']) {
  el(id).oninput = () => previewRename();
}

el('rename-entry').addEventListener('close', async () => {
  if (el('rename-entry').returnValue !== 'save') return;
  try {
    const res = await api('/api/entry-rename/' + encodeURIComponent(state.dir), {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: renameBody(),
    });
    state.dir = res.dir;
    await loadEntries();
    await loadEntry(res.dir);
    setHint('entry renamed to ' + res.dir);
  } catch (err) { setHint('could not rename: ' + err.message); }
});

el('entry-label').onclick = openRenameEntry;
el('entry-label').title = 'Click to rename the entry — the directory follows (date · location · shooter)';

// the day itself: event, shooter, date, place
function renderEntry() {
  const e = state.doc?.entry;
  const box = el('card-entry');
  if (!e) { box.innerHTML = '<h3>Entry</h3>'; return; }
  box.innerHTML = '<h3>Entry</h3>';
  const dl = document.createElement('dl');

  const add = (label, value, onchange, type = 'text', step = 'any') => {
    const dt = document.createElement('dt'); dt.textContent = label;
    const dd = document.createElement('dd');
    const inp = document.createElement('input');
    inp.type = type; inp.step = step; inp.style.width = '100%';
    inp.value = value == null ? '' : value;
    inp.onchange = async () => { await onchange(inp.value === '' ? null : inp.value); await save(true); };
    dd.appendChild(inp);
    dl.append(dt, dd);
  };

  add('date', e.date, async (v) => { e.date = v || e.date; await maybeRename(); });
  add('shooter', e.shooter, async (v) => { e.shooter = v || ''; await maybeRename(); });
  add('location', e.location?.name, async (v) => { e.location = e.location || {}; e.location.name = v || ''; await maybeRename(); });
  // latitude and longitude share one line; the label opens the place on a map
  const lat = e.location?.latitude, lon = e.location?.longitude;
  const dtl = document.createElement('dt');
  const mapLink = document.createElement('a');
  mapLink.href = mapsURL(e.location) || '#';
  mapLink.textContent = 'Lat / long';
  mapLink.title = (lat != null && lon != null)
    ? `Open ${lat}, ${lon} in Google Maps`
    : 'Add a latitude and longitude (or a location), then open it in Google Maps';
  mapLink.onclick = (ev) => {
    ev.preventDefault();
    const url = mapsURL(e.location);
    if (!url) { setHint('add a latitude and longitude, or a location, first'); return; }
    window.open(url, '_blank', 'noopener');
    setHint('opened ' + url);
  };
  dtl.appendChild(mapLink);
  const ddl = document.createElement('dd');
  ddl.className = 'pair';
  const coord = (placeholder, value, set) => {
    const inp = document.createElement('input');
    inp.type = 'number'; inp.step = 'any'; inp.placeholder = placeholder; inp.title = placeholder;
    inp.value = value == null ? '' : value;
    inp.onchange = async () => {
      const v = parseFloat(inp.value);
      e.location = e.location || {};
      set(Number.isNaN(v) ? undefined : v);
      await save(true);
      mapLink.href = mapsURL(e.location) || '#';
    };
    return inp;
  };
  ddl.append(coord('latitude', lat, v => { e.location.latitude = v; }),
             coord('longitude', lon, v => { e.location.longitude = v; }));
  dl.append(dtl, ddl);

  const dt = document.createElement('dt'); dt.textContent = 'note';
  const dd = document.createElement('dd');
  const ta = document.createElement('textarea');
  ta.rows = 3; ta.style.width = '100%'; ta.value = e.note || '';
  ta.onchange = async () => { e.note = ta.value; await save(true); };
  dd.appendChild(ta);
  dl.append(dt, dd);
  box.appendChild(dl);
}

// The picture viewer: a page's photograph, or a picture from photos/.
function showPhoto(path, title, source) {
  const url = `/media/${encodeURIComponent(state.dir)}/` + path.split('/').map(encodeURIComponent).join('/');
  el('photo-view-title').textContent =
    title + (source && source !== path ? `  (stored as ${source.split('/').pop()})` : '');
  el('photo-view-img').src = url;
  el('photo-view').showModal();
}

// the page itself: how far away it was, and the scale every target on it shares
function renderPage() {
  const p = currentPlace();
  const box = el('card-page');
  if (!p) { box.innerHTML = '<h3>Target Page</h3><p class="hint">no page selected</p>'; return; }
  box.innerHTML = '<h3>Target Page · ' + (p.label || '') + '</h3>';
  const dl = document.createElement('dl');

  // distance, in the chosen distance unit, with the unit beside it
  const unitRow = (label, quantity, value, set) => {
    const dt = document.createElement('dt'); dt.textContent = label;
    const dd = document.createElement('dd');
    const q = quantity;
    const u = unitOf(q);
    const inp = document.createElement('input');
    inp.type = 'number'; inp.step = 'any';
    inp.value = value == null ? '' : trim(value * u.factor + (u.offset || 0), u.decimals);
    inp.onchange = async () => {
      const v = parseFloat(inp.value);
      if (!Number.isNaN(v)) { set((v - (u.offset || 0)) / u.factor); await save(true); renderLists(); draw(); }
    };
    const sel = document.createElement('select');
    for (const c of quantityById(q).choices) {
      const o = document.createElement('option');
      o.value = c.id; o.textContent = c.id; if (c.id === u.id) o.selected = true;
      sel.appendChild(o);
    }
    sel.onchange = async () => {
      state.cfg.units[q] = sel.value;
      await api('/api/config', { method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(state.cfg) });
      state.quantities = (await api('/api/config')).quantities;
      renderResults(); draw();
    };
    dd.append(inp, sel);
    dl.append(dt, dd);
  };

  unitRow('distance', 'distance', p.distance_m, (v) => { p.distance_m = v; });
  unitRow('reference', 'length', p.reference?.length_mm, (v) => {
    p.reference = p.reference || { from: { x: 0, y: 0 }, to: { x: 0, y: 0 } };
    p.reference.length_mm = v;
  });

  const dt = document.createElement('dt'); dt.textContent = 'scale';
  const dd = document.createElement('dd');
  dd.textContent = p.pxPerMm ? `${p.pxPerMm.toFixed(3)} px/mm` : 'not set';
  dl.append(dt, dd);

  const dt2 = document.createElement('dt'); dt2.textContent = 'targets';
  const dd2 = document.createElement('dd');
  dd2.textContent = String(p.targets?.length || 0);
  dl.append(dt2, dd2);

  const dt3 = document.createElement('dt'); dt3.textContent = 'photo';
  const dd3 = document.createElement('dd');
  dd3.className = 'photo-row';
  const missing = !!p.photo && !state.image; // the file is named but the picture could not be read
  if (p.photo) {
    const nm = document.createElement('span');
    nm.className = missing ? 'hint missing' : 'hint filelink';
    nm.textContent = (missing ? 'missing: ' : '') + p.photo.split('/').pop();
    nm.title = missing
      ? `${p.photo} is not on disk — choose the picture again`
      : `${p.photo} — click to open` + (p.photoOriginalName ? ` (uploaded as ${p.photoOriginalName})` : '');
    if (!missing) nm.onclick = () => showPhoto(p.photo, p.photo.split('/').pop(), p.photoSource);
    dd3.appendChild(nm);
  }
  // a page always has a way to get its picture: add it, or replace the one it names
  const btn = document.createElement('button');
  btn.className = 'mini';
  btn.textContent = p.photo ? 'Replace…' : 'Add photo…';
  btn.title = 'Choose the photograph this page was shot on';
  btn.onclick = () => pickPagePhoto(p);
  dd3.appendChild(btn);
  dl.append(dt3, dd3);

  box.appendChild(dl);
}

const quantityById = (id) => state.quantities.find(q => q.id === id) || { choices: [] };

// powderParts splits a load's powder into make and model: the split fields if they are there,
// else an old `propellant` string ("Vihtavuori N555" -> Vihtavuori / N555).
function powderParts(L) {
  if (!L) return { make: '', model: '' };
  if (L.powderMake || L.powderModel) return { make: L.powderMake || '', model: L.powderModel || '' };
  const full = (L.propellant || '').trim();
  if (!full) return { make: '', model: '' };
  const i = full.indexOf(' ');
  if (i < 0) return { make: full, model: '' };
  return { make: full.slice(0, i), model: full.slice(i + 1).trim() };
}

// unitForTarget is the unit a target's load is shown in: the target's own choice if it has one (a
// deviation kept in the logbook for that target), else the entry's or config.json's default. So one
// target's calibre can be millimetres and another's inches on the same page.
function unitForTarget(t, quantity) {
  const own = t && t.units ? t.units[quantity] : '';
  if (own) {
    const choice = (quantityById(quantity).choices || []).find((c) => c.id === own);
    if (choice) return choice;
  }
  return unitOf(quantity);
}

// what the selected target was shot with
function renderLoad() {
  const t = currentTarget();
  const box = el('card-load');
  if (!t) { box.innerHTML = '<h3>Load</h3><p class="hint">no target selected</p>'; return; }
  t.load = t.load || { source: 'manual' };
  const L = t.load;
  box.innerHTML = '';
  const heading = document.createElement('h3');
  heading.append(document.createTextNode('Load · ' + t.label));
  const place = currentPlace();
  const ordinal = (place?.targets || []).findIndex(x => x.id === t.id);
  if (ordinal > 0) {
    // the rifle and load are usually the same for every target of a page: copy them instead of
    // typing them again, then edit whatever differs
    const copy = document.createElement('select');
    copy.className = 'copy-load';
    copy.title = 'Copy the rifle and load of another target on this page';
    const none = document.createElement('option');
    none.value = '';
    none.textContent = 'copy #…';
    copy.appendChild(none);
    (place?.targets || []).forEach((other, i) => {
      if (other.id === t.id) return;
      const option = document.createElement('option');
      option.value = other.id;
      option.textContent = `${i + 1} · ${other.label}`;
      copy.appendChild(option);
    });
    copy.onchange = async () => {
      const from = (place?.targets || []).find(x => x.id === copy.value);
      if (!from) return;
      copyLoad(t, from);
      await save();
      renderResults(); renderLists(); draw();
      setHint(`${t.label} now uses the rifle and load of ${from.label} — edit anything that differs`);
    };
    heading.appendChild(copy);
  }
  box.appendChild(heading);
  const dl = document.createElement('dl');

  // Editing any load field means the load is no longer the file it was read from: the source becomes
  // `manual` and stays visible, so the record never claims a provenance it has lost.
  let sourceInput = null;
  const touch = () => {
    if (L.source !== 'manual') {
      L.source = 'manual';
      if (sourceInput) sourceInput.value = 'manual';
    }
  };

  const text = (label, get, set, onEdit = null) => {
    const dt = document.createElement('dt'); dt.textContent = label;
    const dd = document.createElement('dd');
    const inp = document.createElement('input'); inp.type = 'text';
    inp.value = get() ?? '';
    inp.onchange = async () => { set(inp.value || ''); if (onEdit) onEdit(); await save(true); };
    dd.appendChild(inp); dl.append(dt, dd);
    return inp;
  };

  // a number with its own unit picker: the value is stored in SI, shown in the chosen unit. The
  // number fills the row (left edges line up with the text fields) and every unit picker has the
  // same width, at the right.
  const num = (label, quantity, get, set, onEdit = null) => {
    const dt = document.createElement('dt'); dt.textContent = label;
    const dd = document.createElement('dd');
    const u = unitForTarget(t, quantity);
    const inp = document.createElement('input'); inp.type = 'number'; inp.step = 'any';
    const base = get();
    inp.value = base == null ? '' : trim(base * u.factor + (u.offset || 0), u.decimals);
    inp.onchange = async () => {
      const v = parseFloat(inp.value);
      set(Number.isNaN(v) ? null : (v - (u.offset || 0)) / u.factor);
      if (onEdit) onEdit();
      await save(true);
    };
    const sel = document.createElement('select');
    for (const c of quantityById(quantity).choices) {
      const o = document.createElement('option');
      o.value = c.id; o.textContent = c.id; if (c.id === u.id) o.selected = true;
      sel.appendChild(o);
    }
    sel.onchange = async () => {
      // the unit change belongs to this target's load, not to the settings: keep it in the document
      // as a deviation from config.json, and drop it again when it matches the default
      t.units = t.units || {};
      const isDefault = sel.value === unitOf(quantity).id;
      if (isDefault) delete t.units[quantity];
      else t.units[quantity] = sel.value;
      if (!Object.keys(t.units).length) delete t.units;
      await save(true);
      renderLoad();
      setHint(isDefault
        ? `${t.label}: ${quantity} back to the default (${sel.value})`
        : `${t.label}: ${quantity} in ${sel.value}, for this target only`);
    };
    dd.append(inp, sel);
    dl.append(dt, dd);
  };

  text('gun', () => t.gun?.name, (v) => { t.gun = { id: t.gun?.id || '', name: v }; });
  text('caliber', () => t.caliber, (v) => { t.caliber = v; });
  num('bullet dia', 'diameter', () => t.bulletDiameter_mm, (v) => { t.bulletDiameter_mm = v ?? 0; });
  text('bullet make', () => L.bulletMake, (v) => { L.bulletMake = v; }, touch);
  text('bullet model', () => L.bulletModel, (v) => { L.bulletModel = v; }, touch);
  text('bullet lot', () => L.bulletLot, (v) => { L.bulletLot = v; }, touch);
  num('bullet mass', 'mass', () => L.projectileMass_gr, (v) => { L.projectileMass_gr = v; }, touch);
  // ballistic coefficients: two blocks, G1 on the left and G7 on the right of a slash
  {
    const dt = document.createElement('dt'); dt.textContent = 'G1 / G7 BC';
    const dd = document.createElement('dd'); dd.className = 'bc-row';
    const bcInput = (label, get, set) => {
      const inp = document.createElement('input');
      inp.type = 'number'; inp.step = 'any'; inp.title = label;
      const base = get();
      inp.value = base == null ? '' : trim(base, 4);
      inp.onchange = async () => {
        const v = parseFloat(inp.value);
        set(Number.isNaN(v) ? undefined : v);
        touch();
        await save(true);
      };
      return inp;
    };
    const g1 = bcInput('G1 ballistic coefficient', () => L.g1BC, (v) => { L.g1BC = v; });
    const g7 = bcInput('G7 ballistic coefficient', () => L.g7BC, (v) => { L.g7BC = v; });
    const slash = document.createElement('span'); slash.textContent = '/';
    dd.append(g1, slash, g7);
    dl.append(dt, dd);
  }
  num('bullet length', 'length', () => L.bulletLength_mm, (v) => { L.bulletLength_mm = v ?? undefined; }, touch);
  // powder is split into make and model like the bullet, brass and primer; an old record with
  // only `propellant` ("Vihtavuori N555") reads as its first word + the rest and is rewritten as
  // the two fields on the first edit
  text('powder make', () => powderParts(L).make, (v) => {
    const cur = powderParts(L);
    L.powderMake = v; L.powderModel = cur.model; delete L.propellant;
  }, touch);
  text('powder model', () => powderParts(L).model, (v) => {
    const cur = powderParts(L);
    L.powderMake = cur.make; L.powderModel = v; delete L.propellant;
  }, touch);
  text('powder lot', () => L.powderLot, (v) => { L.powderLot = v; }, touch);
  num('charge', 'charge', () => L.charge_gr, (v) => { L.charge_gr = v; }, touch);
  num('COAL', 'coal', () => L.coal_mm, (v) => { L.coal_mm = v ?? undefined; }, touch);
  num('shoulder', 'length', () => L.shoulder_mm, (v) => { L.shoulder_mm = v ?? undefined; }, touch);
  num('headspace/o-drive', 'headspace', () => L.headspace_mm, (v) => { L.headspace_mm = v ?? undefined; }, touch);
  num('neck tension', 'length', () => L.neckTension_mm, (v) => { L.neckTension_mm = v ?? undefined; }, touch);
  text('brass make', () => L.brassMake, (v) => { L.brassMake = v; }, touch);
  text('brass lot', () => L.brassLot, (v) => { L.brassLot = v; }, touch);
  num('brass case volume', 'volume', () => L.caseVolume_ml, (v) => { L.caseVolume_ml = v ?? undefined; }, touch);
  text('primer make', () => L.primerMake, (v) => { L.primerMake = v; }, touch);
  text('primer model', () => L.primerModel, (v) => { L.primerModel = v; }, touch);
  text('primer lot', () => L.primerLot, (v) => { L.primerLot = v; }, touch);
  sourceInput = text('load source', () => L.source, (v) => { L.source = v; });

  const dt = document.createElement('dt'); dt.textContent = 'file';
  const dd = document.createElement('dd'); dd.className = 'file-row';
  const pick = document.createElement('button');
  pick.textContent = 'Load…';
  pick.onclick = () => openLoadPicker(t);
  const open = document.createElement('button');
  open.textContent = 'Open in ChamberSim';
  open.title = L.path ? L.path : 'launches ChamberSim; pick a load file to pass one';
  open.onclick = async () => {
    try {
      const res = await api('/api/open', { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path: L.path || '' }) });
      setHint(res.note || ('ChamberSim opened' + (L.path ? ' — the load stays ' + L.path : '')));
    } catch (e) { setHint('could not open: ' + e.message); }
  };
  dd.append(pick, open);
  dl.append(dt, dd);

  box.appendChild(dl);
}

function renderResults() {
  renderEntry();
  renderPage();
  renderLoad();
  const place = currentPlace();
  const t = currentTarget();
  const dv = place && t ? view(place, t) : null;

  const g = el('card-group');
  if (!dv) {
    g.innerHTML = '<h3>Group</h3><p class="hint">no target selected</p>';
  } else {
    const s = dv.group, ss = dv.session;
    const u = unitOf('atz').id;
    const pick = (axis) => u === 'moa' ? s[`atz_${axis}_moa`] : u === 'mil' ? s[`atz_${axis}_mil`]
      : u === 'in' ? s[`atz_${axis}_in`] : s[`atz_${axis}_cm`];
    const up = pick('up'), right = pick('right');
    g.innerHTML = `<h3>Group · ${t.label}</h3><dl>
      <dt>holes</dt><dd>${s.count}</dd>
      <dt>ES</dt><dd>${fmt('length', s.es_mm)} (${angleText(s.group_moa, s.group_mil)})</dd>
      <dt>W / H</dt><dd>${fmt('length', s.width_mm, false)} / ${fmt('length', s.height_mm)}</dd>
      <dt>mean radius</dt><dd>${fmt('length', s.mr_mm)}</dd>
      <dt>POI</dt><dd>${fmt('length', s.poi_x_mm, false)} / ${fmt('length', s.poi_y_mm)}</dd>
      <dt>ATZ</dt><dd>${up > 0 ? 'U' : 'D'} ${Math.abs(up).toFixed(2)} · ${right > 0 ? 'R' : 'L'} ${Math.abs(right).toFixed(2)} ${u}</dd>
      <dt>CEP</dt><dd>${fmt('length', s.cep_mm)}</dd></dl>`;
    el('card-chrono').innerHTML = `<h3>Chronograph</h3><dl>
      <dt>shots</dt><dd>${ss.count}</dd>
      <dt>average</dt><dd>${ss.average_mps ? fmt('velocity', ss.average_mps) : '—'}</dd>
      <dt>SD (n−1)</dt><dd>${ss.sd_mps ? fmt('velocity', ss.sd_mps) : '—'}</dd>
      <dt>SD (n)</dt><dd>${ss.sd_population_mps ? fmt('velocity', ss.sd_population_mps) : '—'}</dd>
      <dt>spread</dt><dd>${ss.spread_mps ? fmt('velocity', ss.spread_mps) : '—'}</dd></dl>`;
  }
  if (!dv) el('card-chrono').innerHTML = '<h3>Chronograph</h3><p class="hint">—</p>';

  renderConditions();

  hideShotPop();
  const tb = el('impacts').querySelector('tbody');
  tb.innerHTML = '';
  const velUnit = unitOf('velocity');
  for (const im of t?.impacts || []) {
    const sv = dv?.speeds?.find(s => s.n === im.n);
    const tr = document.createElement('tr');
    const linked = (im.datasetShot || 0) > 0;
    const unlinked = im.datasetShot === -1;
    const reads = effectiveShot(t, im);
    // what shot of which chronograph file this hole reads: shown in the cells' tooltips and used
    // to light the matching Mapping row when the mouse is over shot, time or velocity
    const assocFile = datasetFileName(datasetOf(t)) || datasetFileName(currentDataset());
    const assoc = reads
      ? `shot ${reads}${assocFile ? ' of ' + assocFile : ''}`
      : (unlinked ? 'no shot (unlinked)' : 'no shot');
    tr.innerHTML = `<td>${im.n}</td>
      <td class="shotCell ${linked ? 'linked' : unlinked ? 'unlinked' : 'implicit'}"
          title="${linked ? `this hole reads shot ${im.datasetShot} — click to unlink it`
        : unlinked ? 'unlinked: this hole reads no shot — click to read the range again'
          : 'from the target’s first shot — drag a Mapping row here to link one'} (${assoc})">${reads || '–'}</td>
      <td><input class="cell time" value="${sv?.time || ''}" placeholder="07:50:55" title="${assoc}"></td>
      <td><input class="cell velocity" value="${sv?.velocity_mps != null ? fmt('velocity', sv.velocity_mps, false) : ''}"
                 placeholder="${velUnit.id}" title="${assoc}"></td>
      <td>${fmt('length', im.x_mm, false)}</td><td>${fmt('length', im.y_mm)}</td>
      <td class="incl">${im.ignored ? '' : '✓'}</td>
      <td class="row-delete-cell"><span class="row-delete" title="Delete this shot">−</span></td>`;
    tr.dataset.n = String(im.n);
    if (im.ignored) tr.classList.add('excluded');

    // A hole's time and speed can be typed in, or come from the Mapping list: dragging a shot onto
    // the row links the hole to it (and the typed values make way for the session's own).
    const timeCell = tr.querySelector('input.time');
    const velCell = tr.querySelector('input.velocity');
    timeCell.onclick = (ev) => ev.stopPropagation();
    velCell.onclick = (ev) => ev.stopPropagation();
    timeCell.onchange = async () => {
      const value = timeCell.value.trim();
      im.time = value || undefined;
      im.datasetShot = 0; // typed in by hand: it no longer reads the session for this hole
      await save(true); renderLists(); draw(); renderResults();
    };
    velCell.onchange = async () => {
      const v = parseFloat(velCell.value.replace(',', '.'));
      im.velocity_mps = Number.isNaN(v) ? undefined : (v - (velUnit.offset || 0)) / velUnit.factor;
      im.datasetShot = 0;
      await save(true); renderLists(); draw(); renderResults();
    };

    // a shot belongs to one hole only: moving it means unlinking the hole that has it
    tr.querySelector('.shotCell').onclick = async (ev) => {
      ev.stopPropagation();
      if (linked) {
        im.datasetShot = -1;
        im.time = undefined;
        im.velocity_mps = undefined;
        setHint(`hole ${im.n} no longer reads shot ${reads} — its time and velocity are gone`);
      } else if (unlinked) {
        im.datasetShot = 0;
        setHint(`hole ${im.n} reads the target's shots again`);
      } else {
        setHint('this hole reads the target’s range — drag a Mapping row here to link a shot');
        return;
      }
      await save(true); renderLists(); renderResults(); draw();
    };

    // hovering a shot record shows its energy and power factor (calculated from its velocity and
    // the target's bullet mass, or the values the chronograph file itself carries)
    tr.addEventListener('mouseenter', () => showShotPop(tr, sv));
    tr.addEventListener('mouseleave', hideShotPop);

    // over shot, time or velocity: light the record this hole reads in the Mapping list on the left
    const mapRow = () => reads ? el('shots').querySelector(`li[data-shot="${reads}"]`) : null;
    const lightMapping = (on) => {
      const row = mapRow();
      if (row) row.classList.toggle('hover', on);
    };
    for (const cell of [tr.querySelector('.shotCell'), timeCell, velCell]) {
      cell.addEventListener('mouseenter', () => lightMapping(true));
      cell.addEventListener('mouseleave', () => lightMapping(false));
    }

    tr.querySelector('.row-delete').onclick = async (ev) => {
      ev.stopPropagation();
      if (!(await askYes('Delete the shot', `Hole ${im.n} leaves the target.`, 'Delete'))) return;
      t.impacts = (t.impacts || []).filter(x => x.n !== im.n);
      t.impacts.forEach((x, i) => { x.n = i + 1; });
      await save(true); renderLists(); draw(); renderResults();
    };
    // the tick means "counted": clicking it takes the hole out of the group, and the circle on the
    // page goes hollow at the same time
    tr.querySelector('.incl').onclick = async (ev) => {
      ev.stopPropagation();
      im.ignored = !im.ignored;
      await save(true); renderLists(); draw(); renderResults();
    };
    tb.appendChild(tr);
  }
  if (state.showCard) draw();
}

function renderConditions() {
  const cond = state.doc?.entry?.conditions || {};
  const rows = [
    ['temperature', 'temperature_C', 'Temperature'],
    ['pressure', 'airPressure_hpa', 'Air pressure'],
    ['wind', 'wind_mps', 'Wind speed'],
    ['direction', 'windDirection_deg', 'Wind direction'],
    ['direction', 'shootingDirection_deg', 'Shooting dir'],
    ['direction', 'inclination_deg', 'Inclination ±'],
  ];
  const box = el('card-conditions');
  box.innerHTML = '<h3>Conditions</h3>';
  const dl = document.createElement('dl');
  for (const [qid, key, label] of rows) {
    const u = unitOf(qid);
    const dt = document.createElement('dt'); dt.textContent = label;
    const dd = document.createElement('dd');
    const inp = document.createElement('input');
    inp.type = 'number'; inp.step = 'any';
    const base = cond[key];
    inp.value = base == null ? '' : trim(base * u.factor + (u.offset || 0), u.decimals);
    inp.onchange = async () => {
      const val = parseFloat(inp.value);
      if (Number.isNaN(val)) delete cond[key];
      else cond[key] = (val - (u.offset || 0)) / u.factor;
      state.doc.entry.conditions = cond;
      await save(true);
    };
    // the unit picker here is the entry's own: changing it writes the choice into this entry's
    // document, not into config.json, so the record keeps the units it was measured in
    const sel = document.createElement('select');
    for (const c of quantityById(qid).choices) {
      const o = document.createElement('option');
      o.value = c.id; o.textContent = c.id;
      if (c.id === u.id) o.selected = true;
      sel.appendChild(o);
    }
    sel.onchange = async () => {
      state.doc.units = state.doc.units || {};
      state.doc.units[qid] = sel.value;
      const res = await api('/api/entry/' + encodeURIComponent(state.dir), {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(state.doc),
      });
      state.derived = res.derived || {};
      state.entryUnits = res.units || {};
      state.quantities = res.quantities || state.quantities;
      renderResults(); draw();
      setHint(`this entry now shows ${qid} in ${sel.value}`);
    };
    dd.append(inp, sel);
    dl.append(dt, dd);
  }

  // what the wind direction is measured against
  const dt = document.createElement('dt'); dt.textContent = 'Wind ref';
  const dd = document.createElement('dd');
  const sel = document.createElement('select');
  for (const [v, label] of [['compass', 'compass'], ['shooting', 'shooting']]) {
    const o = document.createElement('option');
    o.value = v; o.textContent = label;
    if ((cond.windReference || 'compass') === v) o.selected = true;
    sel.appendChild(o);
  }
  sel.onchange = async () => { cond.windReference = sel.value; state.doc.entry.conditions = cond; await save(true); };
  dd.appendChild(sel);
  dl.append(dt, dd);

  box.appendChild(dl);
}

// ---------- start ----------
document.querySelectorAll('details.fold').forEach(d => d.addEventListener('toggle', () => requestAnimationFrame(fitSidebar)));

(async () => {
  await loadConfig();
  await loadEntries();
  setModeCursor();
})().catch(err => { setHint('error: ' + err.message); console.error(err); });
window.addEventListener('resize', () => { fitView(); draw(); fitSidebar(); });
