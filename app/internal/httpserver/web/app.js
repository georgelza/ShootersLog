// v0.3: the page under the mouse. Reference, aim and holes; zoom and pan; a placeable overlay card;
// chronograph rows that can be ordered and bound to a hole; deletable pages and targets.
// All numbers come from the server; this file formats, draws and edits the document.

const state = {
  dir: null, doc: null, derived: {}, cfg: null, quantities: [],
  logFile: '', // the active logs/logbook_<datetime>.log path, from /api/config
  placeId: null, targetId: null, mode: 'none',
  clicks: [], image: null,
  view: { scale: 1, ox: 0, oy: 0 },
  hover: null, drag: null, cardDrag: null,
  pendingShot: 0,      // a chronograph row picked for the next hole
  pendingShotDataset: '', // the session that picked chronograph row came from
  suppressShotClick: false, // a Chronograph Mappings row just finished being dragged: its click is not a pick
  mappingDs: {},       // target id -> session whose shots the Mappings list shows (not persisted)
  awaitingPhoto: null, // page id waiting for its photo
  awaitingVisual: null, // steel target id waiting for its visualization picture
  propellants: [],     // active propellant library (ChamberSim JSON or GRT SQLite), read from disk
  propellantSource: '',
  projectiles: [],     // active projectile library (ChamberSim JSON, GRT XML or GRT SQLite), read from disk
  projectileSource: '',
  calibers: [],        // active caliber library (ChamberSim JSON, GRT XML or GRT SQLite), for bore/groove names
  caliberSource: '',
  rifles: [],          // the rifle library (rifles.json next to config.json/index.json)
  rifleId: null,       // the rifle selected in the Rifles dialog
  rifleTab: 'rifle',
  rifleDirty: new Set(), // rifles edited in the dialog but not yet saved
  riflePhotoMode: 'primary', // whether the hidden photo picker is for the primary photo or an extra
  reportFormat: 'pdf',       // last File ▸ Save / Save As… report format chosen in this window
  listDrag: null,            // a page or target row being dragged up/down in the sidebar
  suppressListClickUntil: 0, // a drag just ended: the click that follows must not select the row
  weatherDevice: 'kestrel',  // selected environmental device: kestrel | calypso | vortex
  weatherFiles: [],          // logs in this entry's <device>/ folder
  weatherName: '',           // the log whose readings are shown in Conditions
  weatherLog: null,          // parsed readings of weatherName
  weatherMeta: {},           // "<device>/<file>" -> make/model/version override chosen at upload
  weatherPendingMeta: null,  // upload dialog values waiting for the browser file input
};

const el = (id) => document.getElementById(id);

// the environmental meter sources: Kestrel (LiNK CSV), Calypso Mini All-in-One (Anemotracker
// CSV) and VORTEX ACE Ballistic Weather Meter (GeoBallistics CSV). The key is also the entry's
// sub-folder for that device's logs.
const WEATHER_DEVICES = [
  ['kestrel', 'Kestrel'],
  ['calypso', 'Calypso Mini All-in-One'],
  ['vortex', 'VORTEX ACE Ballistic Weather Meter'],
];
const weatherDeviceName = (id) => (WEATHER_DEVICES.find(([k]) => k === id) || [id, id])[1];

// ids must survive deletion: "P" + count would reuse P1 after P1 is deleted, and the photo
// stored as P1.jpg would be overwritten by the next page.
const newId = (prefix) =>
  prefix + '-' + (crypto.randomUUID ? crypto.randomUUID().slice(0, 8) : Math.random().toString(36).slice(2, 10));
const canvas = el('canvas');
const ctx = canvas.getContext('2d');

// ---------- api ----------

// uiLog sends a page-side interaction event to the interaction log (logs/logbook_<datetime>.log).
// The server filters by the active level, so this is cheap and silent when the level excludes it.
function uiLog(level, message) {
  try {
    fetch('/api/log', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ level, message: String(message ?? '').slice(0, 4000) }),
    }).catch(() => {});
  } catch {}
}

async function api(path, opts) {
  const method = (opts && opts.method) || 'GET';
  let r;
  try {
    r = await fetch(path, opts);
  } catch (err) {
    uiLog('error', `api ${method} ${path} failed: ${err.message || err}`);
    throw err;
  }
  if (!r.ok) {
    const text = await r.text();
    uiLog('error', `api ${method} ${path} -> ${r.status}: ${String(text).slice(0, 500)}`);
    throw new Error(text);
  }
  return r.json();
}

// Trace the raw clicks and field changes at the most detailed level; user-visible results are
// logged through setHint (info) and API failures as errors.
document.addEventListener('click', (ev) => {
  const t = ev.target && ev.target.closest ? ev.target.closest('button, a, select, input[type="button"], input[type="checkbox"]') : null;
  if (!t) return;
  const text = (t.textContent || '').trim().slice(0, 80);
  const desc = t.id ? `#${t.id}` : (t.title || text || t.tagName.toLowerCase());
  uiLog('trace', `click ${t.tagName.toLowerCase()} ${desc}${text && text !== desc ? ` "${text}"` : ''}`);
}, true);
document.addEventListener('change', (ev) => {
  const t = ev.target;
  if (!t || !['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName)) return;
  if (t.type === 'file' || t.type === 'password') return;
  const val = t.type === 'checkbox' ? (t.checked ? 'checked' : 'unchecked') : String(t.value ?? '').slice(0, 120);
  uiLog('trace', `change ${t.tagName.toLowerCase()}${t.id ? '#' + t.id : ''} = ${val}`);
}, true);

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
  state.logFile = res.logFile || '';
  applyTheme();
  if (el('zoom-enable')) el('zoom-enable').checked = !!state.cfg.wheelZoom;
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

// askPageKind asks whether the new target page is paper (photo + geometry) or a steel/plate page.
function askPageKind() {
  return new Promise((resolve) => {
    const dialog = el('page-kind');
    const end = () => {
      dialog.removeEventListener('close', end);
      resolve(dialog.returnValue === 'steel' ? 'steel' : dialog.returnValue === 'paper' ? 'paper' : null);
    };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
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

// showMessage is a one-button information popup (used for import/validation errors).
function showMessage(title, text) {
  return new Promise((resolve) => {
    const dialog = el('ask');
    const cancel = dialog.querySelector('button[value="cancel"]');
    el('ask-title').textContent = title;
    el('ask-text').textContent = text || '';
    el('ask-text').hidden = false;
    el('ask-input').hidden = true;
    if (cancel) cancel.hidden = true;
    el('ask-ok').textContent = 'OK';
    const end = () => { dialog.removeEventListener('close', end); if (cancel) cancel.hidden = false; resolve(); };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    el('ask-ok').focus();
  });
}

// askCartridgeAction is the three-way choice when a rifle/caliber switch lands on another
// cartridge: keep the load fields and switch, clear the load and switch, or cancel. Keeping is
// the default (and focused) so an unrecognised caliber never silently wipes entered data.
function askCartridgeAction(title, text) {
  return new Promise((resolve) => {
    const dialog = el('cartridge-change');
    el('cartridge-change-title').textContent = title;
    el('cartridge-change-text').textContent = text || '';
    const keep = el('cartridge-change-keep');
    const clear = el('cartridge-change-clear');
    keep.classList.add('primary');
    clear.classList.remove('primary');
    const end = () => {
      dialog.removeEventListener('close', end);
      const v = dialog.returnValue;
      resolve(v === 'clear' || v === 'keep' ? v : 'cancel');
    };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    keep.focus();
  });
}

// askLoadRifleConflict asks what to do when a load file's cartridge differs from the linked
// rifle: keep the rifle (cancel the import), switch to a matching rifle profile, or unlink.
function askLoadRifleConflict(fileCaliber, rifle, fileGunName, match) {
  return new Promise((resolve) => {
    const dialog = el('load-rifle-conflict');
    const parts = [`The load file is ${fileCaliber}${fileGunName ? ` (${fileGunName})` : ''}, but the linked rifle is ${rifle.name || 'this rifle'}${rifle.caliber ? ` (${rifle.caliber})` : ''}.`];
    if (match) parts.push(`Choose Switch rifle to link ${match.name || 'the matching rifle'} (${match.caliber}) and import; Unlink rifle keeps the file's values without a rifle link; Keep rifle cancels the import.`);
    else parts.push(`No rifle profile matches ${fileCaliber}. Unlink rifle imports the file's values without a rifle link; Keep rifle cancels the import.`);
    el('load-rifle-text').textContent = parts.join(' ');
    const sw = el('load-rifle-switch');
    sw.hidden = !match;
    sw.textContent = match ? `Switch to ${match.name || 'matching rifle'}` : 'Switch rifle';
    const end = () => {
      dialog.removeEventListener('close', end);
      const v = dialog.returnValue;
      if (v === 'unlink' || (v === 'switch' && match)) resolve(v === 'switch' ? { action: 'switch', rifle: match } : { action: 'unlink' });
      else resolve({ action: 'keep' });
    };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    el('load-rifle-keep').focus();
  });
}

// askImportConflict asks for a new shooter/location when the canonical entry folder already exists.
function askImportConflict(info) {
  return new Promise((resolve) => {
    const dialog = el('import-conflict');
    el('import-conflict-text').textContent =
      `An entry folder "${info.dir}" already exists. Change the shooter or location so this imported entry gets its own folder.`;
    el('import-conflict-shooter').value = info.shooter || '';
    el('import-conflict-location').value = info.location || '';
    const end = () => {
      dialog.removeEventListener('close', end);
      resolve(dialog.returnValue === 'save' ? {
        shooter: el('import-conflict-shooter').value.trim(),
        location: el('import-conflict-location').value.trim(),
      } : null);
    };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    for (const inp of dialog.querySelectorAll('input')) {
      inp.onkeydown = (ev) => {
        if (ev.key === 'Enter') { ev.preventDefault(); el('import-conflict-save').click(); }
      };
    }
    dialog.showModal();
    el('import-conflict-shooter').focus();
  });
}

// Enter confirms; in a one-field form the browser would pick the first submit button (Cancel).
el('ask-input').addEventListener('keydown', (ev) => {
  if (ev.key === 'Enter') { ev.preventDefault(); el('ask').close('ok'); }
});

// A new entry is a new day: date, range, shooter. The pages come after.
async function newEntry() {
  const dialog = el('new-entry');
  const now = new Date();
  const today = `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;
  const dateInput = el('new-entry-date');
  dateInput.placeholder = datePref();
  dateInput.value = fmtDate(today);
  el('new-entry-location').value = '';
  el('new-entry-shooter').value = state.cfg?.shooter || '';
  const showHints = hintsEnabled();
  el('new-entry-date-hint').textContent = `The day of this shoot, in the ${datePref()} format.`;
  for (const id of ['new-entry-date-hint', 'new-entry-location-hint', 'new-entry-shooter-hint', 'new-entry-guide']) {
    el(id).hidden = !showHints;
  }
  const answer = await new Promise((resolve) => {
    const end = () => {
      dialog.removeEventListener('close', end);
      resolve(dialog.returnValue === 'create' ? {
        date: dateInput.value.trim(),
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
  const isoDate = parseDateValue(answer.date);
  if (!isoDate) {
    setHint(`date should look like ${datePref()}`);
    await showMessage('Invalid date', `Enter the date as ${datePref()}, for example ${fmtDate(today)}.`);
    return;
  }
  answer.date = isoDate;
  const res = await api('/api/entry', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(answer),
  });
  await loadEntries();
  await loadEntry(res.dir);
  if (hintsEnabled()) {
    setHint(`entry ${res.dir} created — next: click + beside Target Page (build your Rifle first via File ▸ Rifles… if needed), then define the load on the right Load card or copy from…`);
  } else {
    setHint(`entry ${res.dir} created`);
  }
}

el('btn-new-entry').onclick = () => newEntry().catch(err => setHint('error: ' + err.message));

async function loadEntries() {
  const list = (await api('/api/entries')) || [];
  const box = el('entries');
  box.innerHTML = '';
  for (const e of list) {
    const li = document.createElement('li');
    li.classList.toggle('selected', e.dir === state.dir);
    li.dataset.dir = e.dir;
    const name = document.createElement('span');
    name.textContent = `${fmtDate(e.date)} · ${e.location} · ${e.shooter}`;
    name.onclick = () => loadEntry(e.dir);
    li.oncontextmenu = async (ev) => {
      ev.preventDefault();
      if (state.dir !== e.dir) await loadEntry(e.dir);
      await openRenameEntry();
    };
    const del = document.createElement('span');
    del.className = 'row-delete';
    del.textContent = '−';
    del.title = 'Delete this entry and everything in it';
    del.onclick = async (ev) => {
      ev.stopPropagation();
      const sure = await askYes('Delete the entry',
        `${fmtDate(e.date)} · ${e.location} · ${e.shooter}\n\nThis removes ${e.dir}/ from disk and cannot be undone.`, 'Delete');
      if (!sure) return;
      await api('/api/entry/' + encodeURIComponent(e.dir), { method: 'DELETE' });
      if (state.dir === e.dir) {
        state.dir = null; state.doc = null; state.derived = {}; state.placeId = null; state.targetId = null;
        state.image = null;
      }
      await loadEntries();
      draw(); renderLists(); renderResults();
      setHint('entry deleted');
    };
    li.append(name, del);
    box.appendChild(li);
  }
  updateSectionTitles();
  // no entry is opened automatically on startup: the user picks one from the list (this also
  // makes the + buttons testable with no entry or no target page yet)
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
  state.mappingDs = {};
  state.weatherFiles = []; state.weatherName = ''; state.weatherLog = null;
  const srcDevice = state.doc.entry.conditions?.weatherSource?.device;
  if (WEATHER_DEVICES.some(([id]) => id === srcDevice)) state.weatherDevice = srcDevice;
  await loadWeatherFiles();
  updateEntryLabel();
  // the entry list shows which entry is open
  document.querySelectorAll('#entries li').forEach(li => li.classList.toggle('selected', li.dataset.dir === dir));
  resetDirty();
  const steelChanged = syncSteelTargets();
  const fillChanged = syncAllPowderFill();
  if (steelChanged || fillChanged) { await save(true); resetDirty(); }
  if (reportTab()) loadReport();
  renderLists(); await loadImage(); fitView(); draw(); renderResults();
  updateSectionTitles();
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
  // questions, settings and the view controls (the wheel-zoom tick box, mode buttons) are not the
  // entry's data: toggling them must not mark the entry changed or reach logbook.json
  if (t.closest('dialog, #prefs, .toolbar')) return;
  setDirty(true);
});
const ENTRY_TITLE = 'Right-click to rename the entry — the directory follows (date · location · shooter)';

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

function updateEntryLabel() {
  if (!state.doc) return;
  const e = state.doc.entry;
  el('entry-label').textContent = `${fmtDate(e.date)} · ${e.location.name} · ${e.shooter}`;
}

function updatePageLabel() {
  const label = el('page-label');
  if (!label) return;
  const p = currentPlace();
  label.textContent = p ? (p.label || `${p.distance_m} m`) : 'no target page';
  label.title = p ? 'Right-click to rename the target page' : 'no target page selected';
}

// pluralize the sidebar fold headings by what they hold: the top fold is the Target Page (paper or
// steel at a distance); beneath a paper Target Page are its Targets on Page, beneath a steel one its
// Plates.
function updateSectionTitles() {
  const set = (id, n, one, many) => { const e = el(id); if (e) e.textContent = n > 1 ? many : one; };
  set('entries-title', el('entries')?.children.length || 0, 'Entry', 'Entries');
  set('places-title', state.doc?.entry?.shotPlaces?.length || 0, 'Target Page', 'Target Pages');
  const steel = isSteelPlace(currentPlace());
  set('targets-title', currentPlace()?.targets?.length || 0, steel ? 'Plate' : 'Target on Page', steel ? 'Plates' : 'Targets on Page');
  const addTarget = el('btn-add-target');
  if (addTarget) addTarget.title = steel ? 'Add a plate' : 'Add a target on this page';
}

// save writes the document. `quiet` is for form fields: it must not re-render the cards, or the
// input the user is typing in is replaced and loses focus (and Tab stops working). Every change
// still goes to disk at once, but the red mark stays until an explicit save.
let saveQueue = Promise.resolve();

async function save(quiet = false) {
  if (!state.doc) return;
  syncAllPowderFill();
  setDirty(true);
  const dir = state.dir;
  const body = JSON.stringify(state.doc);
  const run = async () => {
    const res = await api('/api/entry/' + encodeURIComponent(dir), {
      method: 'PUT', headers: { 'Content-Type': 'application/json' }, body,
    });
    state.derived = res.derived || {};
    if (res.document) {
      // keep the server's record timestamps on the open document (created_at is never lost on a save)
      if (res.document.created_at) state.doc.created_at = res.document.created_at;
      if (res.document.modified_at) state.doc.modified_at = res.document.modified_at;
    }
    if (!quiet) renderResults();
    return res;
  };
  const next = saveQueue.then(run, run);
  saveQueue = next.catch(() => {});
  try {
    await next;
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

// Date and time as Settings chooses to show them: dd/mm/yyyy or mm/dd/yyyy, and 24h or 12h.
const pad2 = (n) => String(n).padStart(2, '0');
const datePref = () => (state.cfg?.dateFormat === 'mm/dd/yyyy' ? 'mm/dd/yyyy' : 'dd/mm/yyyy');
const timePref = () => (state.cfg?.timeFormat === '12h' ? '12h' : '24h');
const hintsEnabled = () => state.cfg?.hints !== false;

function fmtDate(v) {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(v || '');
  if (!m) return v || '';
  return datePref() === 'mm/dd/yyyy' ? `${m[2]}/${m[3]}/${m[1]}` : `${m[3]}/${m[2]}/${m[1]}`;
}

function parseDateValue(value) {
  const s = String(value || '').trim();
  let mt = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  let y, m, d;
  if (mt) { y = +mt[1]; m = +mt[2]; d = +mt[3]; }
  else {
    mt = /^(\d{1,2})[/.\-](\d{1,2})[/.\-](\d{4})$/.exec(s);
    if (!mt) return null;
    if (datePref() === 'mm/dd/yyyy') { m = +mt[1]; d = +mt[2]; } else { d = +mt[1]; m = +mt[2]; }
    y = +mt[3];
  }
  if (m < 1 || m > 12 || d < 1 || d > 31) return null;
  const dt = new Date(y, m - 1, d);
  if (dt.getFullYear() !== y || dt.getMonth() !== m - 1 || dt.getDate() !== d) return null;
  return `${y}-${pad2(m)}-${pad2(d)}`;
}

function fmtTime(v) {
  if (!v) return '';
  const s = String(v).trim();
  const m = /^(\d{1,2}):(\d{2})(?::(\d{2}))?/.exec(s);
  if (!m) return s;
  const h = parseInt(m[1], 10);
  const sec = m[3] ? ':' + m[3] : '';
  if (timePref() === '12h') {
    const ap = h >= 12 ? 'PM' : 'AM';
    const h12 = (h % 12) || 12;
    return `${h12}:${m[2]}${sec} ${ap}`;
  }
  return `${pad2(h)}:${m[2]}${sec}`;
}

function parseClock(value) {
  const s = String(value || '').trim();
  if (!s) return null;
  let mt = /^(\d{1,2}):(\d{2})(?::(\d{2}))?\s*(am|pm)?$/i.exec(s);
  if (!mt) return null;
  let h = parseInt(mt[1], 10);
  const m = parseInt(mt[2], 10);
  const sec = mt[3] ? parseInt(mt[3], 10) : 0;
  if (mt[4]) {
    const ap = mt[4].toLowerCase();
    if (h < 1 || h > 12) return null;
    if (ap === 'am') h = h === 12 ? 0 : h;
    else h = h === 12 ? 12 : h + 12;
  }
  if (h < 0 || h > 23 || m < 0 || m > 59 || sec < 0 || sec > 59) return null;
  return `${pad2(h)}:${pad2(m)}:${pad2(sec)}`;
}

function fmtStamp(v) {
  if (!v) return '—';
  const d = new Date(v);
  if (isNaN(d.getTime())) return v;
  const iso = `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
  const t = `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
  return `${fmtDate(iso)} ${fmtTime(t)}`;
}

function angleText(moa, mil) {
  const u = unitOf('angular');
  const v = u.id === 'mil' ? mil : moa;
  return `${v.toFixed(u.decimals)} ${u.id}`;
}

el('btn-settings').onclick = () => openSettings();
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
  el('btn-settings').hidden = true; // ShootersLog ▸ Settings…
  el('btn-report').hidden = true;   // Window ▸ Report
  el('btn-rifles').hidden = true;   // File ▸ Rifles…
  rt.EventsOn('menu', async (action) => {
    uiLog('debug', 'menu ' + action);
    if (action === 'new-entry') { el('btn-new-entry').click(); return; }
    if (action === 'save') {
      if (el('rifles-dialog').open) { await saveRiflesDialog(); return; }
      if (reportActive()) { await saveReport(false); return; }
      await commitSave();
      return;
    }
    if (action === 'preferences') { openSettings(); return; }
    if (action === 'rifles') { openRiflesDialog(); return; }
    if (action === 'report') { openReport(); return; }
    if (action === 'export-entry') { await exportEntryReport(); return; }
    if (action === 'export-rifle') { await exportRifleReport(); return; }
    if (action === 'export-load') { await exportLoad(); return; }
    if (action === 'export-overlay') { await exportOverlay(); return; }
    if (action === 'getting-started') { await openWelcome(); return; }
    if (action === 'about') { openAbout(); return; }
    if (action === 'import-entries') { await importEntries(); return; }
    if (action === 'import-rifle') { await importRifles(); return; }
    if (action === 'import-load') { await importLoadFromMenu(); return; }
    if (action === 'open-chambersim') { await openLoadInProgram('chambersim'); return; }
    if (action === 'open-grt') { await openLoadInProgram('grt'); return; }
    if (action === 'open-gmp') { await openLoadInProgram('gmp'); return; }
    if (action === 'open-quickload') { await openLoadInProgram('quickload'); return; }
    if (action === 'print') { await printCurrent(); return; }
    if (action === 'save-as') {
      if (el('rifles-dialog').open) { await saveRifleReportAs(); return; }
      if (reportActive()) { await saveReport(true); return; }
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
    await loadLoadLibraries();
    renderResults();
    draw();
    setHint('configuration reloaded — units, loads and programs');
  });
  rt.EventsOn('open-entry', async (dir) => {
    try {
      await loadLoadLibraries();
      await loadRifles(); // the rifle library lives beside the logbook's config/index files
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

// openExternal opens a web link in the browser chosen in Settings ▸ Behaviour ▸ Browser app (or
// the platform default when blank) through the window's native OpenURL; in the browser/devserver
// it falls back to a new tab. Returns false when the native open failed (a hint is shown).
async function openExternal(url) {
  const api = napi();
  if (api?.OpenURL) {
    try {
      await api.OpenURL(url);
      return true;
    } catch (err) {
      setHint('could not open link: ' + (err?.message || err));
      return false;
    }
  }
  window.open(url, '_blank', 'noopener');
  return true;
}

function openAbout() {
  const dlg = el('about-dialog');
  const ver = el('about-version');
  if (ver) ver.textContent = state.version || '';
  dlg.querySelectorAll('a').forEach((a) => {
    a.onclick = (ev) => { ev.preventDefault(); openExternal(a.getAttribute('href')); };
  });
  dlg.showModal();
}

// Markdown for the bootstrap Getting Started screen: headings, paragraphs, nested ordered and
// unordered lists, **bold** and `code`. Every character is escaped before tags are added, so the
// document cannot inject HTML.
function renderGettingStarted(text) {
  const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const inline = (s) => esc(s)
    .replace(/`([^`]+)`/g, '<code>$1</code>')
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
  const lines = String(text || '').replace(/\r\n?/g, '\n').split('\n');
  const stack = [];
  let html = '', para = [], liOpen = false;
  const flushPara = () => { if (para.length) { html += '<p>' + inline(para.join(' ')) + '</p>'; para = []; } };
  const closeLists = () => {
    if (liOpen) { html += '</li>'; liOpen = false; }
    while (stack.length) { const l = stack.pop(); html += '</' + l.tag + '>'; }
  };
  for (const raw of lines) {
    const line = raw.replace(/\s+$/, '');
    if (!line.trim()) { flushPara(); closeLists(); continue; }
    let m = /^(#{1,3})\s+(.*)$/.exec(line);
    if (m) {
      flushPara(); closeLists();
      const level = m[1].length;
      html += `<h${level}>${inline(m[2])}</h${level}>`;
      continue;
    }
    m = /^(\s*)([-*]|\d+\.)\s+(.*)$/.exec(line);
    if (m) {
      flushPara();
      const indent = m[1].replace(/\t/g, '  ').length;
      const tag = /\d/.test(m[2]) ? 'ol' : 'ul';
      while (stack.length && stack[stack.length - 1].indent > indent) {
        if (liOpen) { html += '</li>'; liOpen = false; }
        const l = stack.pop(); html += '</' + l.tag + '>';
      }
      if (stack.length && stack[stack.length - 1].indent === indent) {
        if (liOpen) { html += '</li>'; liOpen = false; }
        if (stack[stack.length - 1].tag !== tag) {
          const l = stack.pop(); html += '</' + l.tag + '>';
        }
      }
      if (!stack.length || stack[stack.length - 1].indent < indent) {
        stack.push({ indent, tag });
        html += '<' + tag + '>';
      }
      html += '<li>' + inline(m[3]);
      liOpen = true;
      continue;
    }
    if (stack.length) html += ' ' + inline(line.trim());
    else para.push(line.trim());
  }
  flushPara(); closeLists();
  return html;
}

// The first-run Getting Started guide: shown once when config.json has no welcomeSeen flag yet;
// its text is read from Getting_started.md in the logbook root at request time (not embedded in the
// binary). Closing it writes welcomeSeen: true so it is not shown again on the next start; the page
// theme chooses white-on-black or black-on-white.
async function openWelcome() {
  const dlg = el('welcome-dialog');
  if (!dlg || dlg.open) return;
  const body = el('welcome-body');
  try {
    const res = await fetch('/api/getting-started', { cache: 'no-store' });
    if (!res.ok) throw new Error((await res.text()).trim() || `HTTP ${res.status}`);
    body.innerHTML = renderGettingStarted(await res.text());
  } catch (err) {
    body.innerHTML = '';
    const p = document.createElement('p');
    p.textContent = 'Could not read Getting_started.md: ' + (err?.message || err);
    body.appendChild(p);
  }
  dlg.showModal();
}

async function markWelcomeSeen() {
  if (!state.cfg || state.cfg.welcomeSeen) return;
  state.cfg.welcomeSeen = true;
  try {
    const res = await api('/api/config', {
      method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(state.cfg),
    });
    if (res.config) state.cfg = res.config;
  } catch (err) { setHint('could not remember the welcome message: ' + err.message); }
}

el('welcome-dialog').addEventListener('close', () => {
  if (!state.cfg || state.cfg.welcomeSeen) return;
  markWelcomeSeen();
});

// Tools ▸ Import Entries…: pick one or more entry data packs (native multi-select on macOS),
// validate each, and prompt for a new shooter/location if its canonical folder name is taken.
async function importEntries() {
  const native = napi();
  if (!native || typeof native.PickEntryDirs !== 'function') {
    setHint('import is only available in the desktop window');
    return;
  }
  let paths = [];
  try { paths = await native.PickEntryDirs() || []; } catch (err) {
    await showMessage('Import failed', String(err.message || err));
    return;
  }
  if (!paths.length) return;
  const imported = [];
  for (const path of paths) {
    let edits = {};
    for (;;) {
      let res;
      try {
        res = await api('/api/entry-import', {
          method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ path, ...edits }),
        });
      } catch (err) {
        await showMessage('Import failed', `${path}\n\n${err.message || err}`);
        break;
      }
      if (res.ok) { imported.push(res.dir); break; }
      if (res.kind === 'conflict') {
        const edit = await askImportConflict(res);
        if (!edit) break;
        edits = { ...edits, shooter: edit.shooter, location: edit.location };
        continue;
      }
      const detail = (res.field ? `${res.field}: ` : '') + (res.error || 'unknown error');
      await showMessage('Import failed', `${path}\n\n${detail}`);
      break;
    }
  }
  if (imported.length) {
    await loadEntries();
    await loadEntry(imported[0]);
    setHint(`imported ${imported.length} entr${imported.length === 1 ? 'y' : 'ies'}: ${imported.join(', ')}`);
  } else {
    setHint('nothing imported');
  }
}

// Tools ▸ Import Rifle…: import one or more rifle data packs (folders with rifle.json + photos/).
async function importRifles() {
  const native = napi();
  if (!native || typeof native.PickFolders !== 'function') {
    setHint('import is only available in the desktop window');
    return;
  }
  let paths = [];
  try { paths = await native.PickFolders() || []; } catch (err) {
    await showMessage('Rifle import failed', String(err.message || err));
    return;
  }
  if (!paths.length) return;
  const imported = [];
  for (const path of paths) {
    let res;
    try {
      res = await api('/api/rifle-import', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path }),
      });
    } catch (err) {
      await showMessage('Rifle import failed', `${path}\n\n${err.message || err}`);
      continue;
    }
    if (res.ok) imported.push(res.dir);
    else await showMessage('Rifle import failed', `${path}\n\n${(res.field ? res.field + ': ' : '') + (res.error || 'unknown error')}`);
  }
  if (imported.length) {
    await loadRifles();
    renderResults();
    if (el('rifles-dialog').open) renderRiflesDialog();
    setHint(`imported rifle${imported.length === 1 ? '' : 's'}: ${imported.join(', ')}`);
  } else {
    setHint('nothing imported');
  }
}

// ---------- tabs ----------

// The report used to open with window.open: in the window there is no browser tab to open, and the
// request took the program down. It is a tab in the title bar now, holding the report page itself.
function showView(name) {
  document.body.classList.remove('printing-rifle');
  const logbook = name === 'logbook';
  document.querySelector('main').hidden = !logbook;
  el('report-view').hidden = logbook;
  el('tabs').querySelectorAll('.tab').forEach(tab => tab.classList.toggle('active', tab.dataset.tab === name));
}

const reportTab = () => el('tabs').querySelector('[data-tab="report"]');
const reportActive = () => {
  const tab = reportTab();
  return !!tab && tab.classList.contains('active');
};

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

// printReport prints the entry report through the platform's native print dialog (which offers
// Save as PDF); in a browser it falls back to the browser's own print dialog. File ▸ Print… reaches
// it through printCurrent below.
async function printReport() {
  document.body.classList.remove('printing-rifle');
  const api = napi();
  if (api?.Print) {
    try { await api.Print(); } catch (err) { setHint('could not print: ' + err.message); }
  } else { window.print(); }
}

// printCurrent is File ▸ Print…: the rifle dialog's report when it is open, otherwise the entry
// report when its tab is the active view.
async function printCurrent() {
  if (el('rifles-dialog').open) {
    const r = rifleBy(state.rifleId);
    if (!r) { setHint('no rifle selected to print'); return; }
    await printRifleReport(r);
    return;
  }
  if (reportActive()) { await printReport(); return; }
  setHint('open the report or a rifle report to print');
}

// chooseFormat shows the format dialog (used by report save/export and overlay export) and
// resolves to the selected value, or null if cancelled.
const REPORT_FORMATS = [
  { value: 'pdf', label: 'PDF document (*.pdf)' },
  { value: 'rtf', label: 'Rich Text Format (*.rtf)' },
  { value: 'docx', label: 'Word document (*.docx)' },
];

function chooseFormat(title, hint, formats, current) {
  const dialog = el('save-report');
  const select = el('save-report-format');
  el('save-report-title').textContent = title || 'Save report';
  el('save-report-hint').textContent = hint || '';
  select.innerHTML = '';
  for (const f of formats) {
    const opt = document.createElement('option');
    opt.value = f.value;
    opt.textContent = f.label;
    select.appendChild(opt);
  }
  select.value = formats.some(f => f.value === current) ? current : (formats[0]?.value || 'pdf');
  return new Promise((resolve) => {
    const end = () => {
      dialog.removeEventListener('close', end);
      if (dialog.returnValue !== 'save') { resolve(null); return; }
      resolve(select.value);
    };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    select.focus();
  });
}

function chooseReportFormat(title, hint) {
  return chooseFormat(title, hint, REPORT_FORMATS, state.reportFormat || 'pdf');
}

// saveReport is File ▸ Save (choosePath false), File ▸ Save As… and Tools ▸ Export… (choosePath
// true) in the Report tab: the entry report goes to PDF, RTF or Word .docx.
async function saveReport(choosePath) {
  const native = napi();
  if (!native?.SaveReport) { setHint('saving a report is only available in the desktop window'); return; }
  if (!state.dir) { setHint('open an entry first'); return; }
  const format = await chooseReportFormat(choosePath ? 'Save report as' : 'Save report',
    choosePath
      ? 'Choose the format, then where to save the report (starting in data/report/).'
      : 'Choose the format; File ▸ Save writes it into data/report/ (use File ▸ Save As… to choose a place).');
  if (!format) return;
  state.reportFormat = format;
  // Tools ▸ Export can be used from the entry view even when the Report tab has never been loaded;
  // the PDF prints the report view through the print stylesheet, so it needs the report HTML there.
  if (format === 'pdf' && !el('report-pane').children.length) {
    try { await loadReport(); } catch (err) { setHint('could not load the report: ' + err.message); return; }
  }
  try {
    const path = await native.SaveReport(state.dir, format, !!choosePath);
    if (path) setHint('saved report: ' + path);
  } catch (err) { setHint('could not save report: ' + err.message); }
}

// exportEntryReport is Tools ▸ Export ▸ Entry…: the open entry's report, asking for the format
// (PDF, RTF, Word) and where to save it, starting in data/report/.
async function exportEntryReport() {
  if (!state.dir) { setHint('open an entry first'); return; }
  await saveReport(true);
}

// pickRifleForExport shows the rifle library as a list and resolves to the chosen rifle's id.
function pickRifleForExport() {
  const dialog = el('export-rifle-dialog');
  const list = el('export-rifle-list');
  const ok = el('export-rifle-ok');
  list.innerHTML = '';
  ok.disabled = true;
  let selected = '';
  const rifles = (state.rifles || []).slice().sort((a, b) =>
    (a.name || '').localeCompare(b.name || '') || (a.caliber || '').localeCompare(b.caliber || ''));
  if (!rifles.length) {
    const li = document.createElement('li');
    li.className = 'hint';
    li.textContent = 'no rifles in the library';
    list.appendChild(li);
  } else {
    for (const r of rifles) {
      const li = document.createElement('li');
      li.dataset.id = r.id;
      const name = document.createElement('span');
      name.textContent = r.name || r.id;
      const cal = document.createElement('span');
      cal.className = 'note';
      cal.textContent = r.caliber || '';
      li.append(name, cal);
      const choose = () => {
        selected = r.id;
        list.querySelectorAll('li').forEach(x => x.classList.toggle('selected', x === li));
        ok.disabled = false;
      };
      li.onclick = choose;
      li.ondblclick = () => { choose(); dialog.close('export'); };
      if (r.id === state.rifleId) { choose(); }
      list.appendChild(li);
    }
  }
  return new Promise((resolve) => {
    const end = () => {
      dialog.removeEventListener('close', end);
      resolve(dialog.returnValue === 'export' && selected ? selected : null);
    };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    if (selected) ok.focus();
  });
}

// exportRifleReport is Tools ▸ Export ▸ Rifle…: choose a rifle from the library, then the format
// (PDF, RTF, Word) and where to save the rifle report, starting in data/report/.
async function exportRifleReport() {
  try { await loadRifles(); } catch { /* keep what the page has */ }
  if (!state.rifles.length) { setHint('no rifles to export'); return; }
  const id = await pickRifleForExport();
  if (!id) return;
  const r = rifleBy(id);
  if (r) await saveRifleReportAs(r);
}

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
function prefsRow(box, label, control, hintText = '') {
  const row = document.createElement('label');
  row.className = 'unit-row';
  const name = document.createElement('span');
  if (hintText) {
    name.className = 'with-hint';
    name.append(document.createTextNode(label), hintButton(hintText, `About ${label}`));
  } else {
    name.textContent = label;
  }
  row.append(name, control);
  box.appendChild(row);
  return control;
}

function prefsText(box, label, value, set, placeholder = '', hintText = '') {
  const input = document.createElement('input');
  input.type = 'text';
  input.value = value ?? '';
  input.placeholder = placeholder;
  input.onchange = () => set(input.value);
  return prefsRow(box, label, input, hintText);
}

// prefsPath is a text field with a Browse… button. In the window it opens the platform's folder or
// file panel (the chosen absolute path is kept as-is); in a browser or for relative/~ paths the
// field still accepts typed text.
function prefsPath(box, label, value, set, kind, placeholder = '', hintText = '', fallbackStart = '') {
  const wrap = document.createElement('div');
  wrap.className = 'prefs-path';
  const input = document.createElement('input');
  input.type = 'text';
  input.value = value ?? '';
  input.placeholder = placeholder;
  input.onchange = () => set(input.value);
  const commit = (v) => { input.value = v; set(v); };
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'prefs-browse';
  btn.textContent = 'Browse…';
  btn.title = kind === 'folder' ? 'Choose a folder'
    : kind === 'program' ? 'Choose a program, script or .app bundle'
    : kind === 'sqlite' ? 'Choose a SQLite database file' : 'Choose a file';
  btn.onclick = async () => {
    const native = napi();
    if (native && typeof native.PickPath === 'function') {
      try {
        const start = input.value || fallbackStart || '';
        const chosen = await native.PickPath(kind, start);
        if (chosen) commit(chosen);
      } catch (err) { setHint('could not choose a path: ' + (err?.message || err)); }
      return;
    }
    if (kind === 'folder' && native && typeof native.PickFolders === 'function') {
      try {
        const paths = await native.PickFolders();
        if (paths && paths.length) commit(paths[0]);
      } catch (err) { setHint('could not choose a folder: ' + (err?.message || err)); }
      return;
    }
    setHint('browsing is only available in the desktop window — type the path');
  };
  wrap.append(input, btn);
  return prefsRow(box, label, wrap, hintText);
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
// in the chosen one, like the reference length in Settings.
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

// prefsCheck is a row with the label on the left and its tick box on the right.
function prefsCheck(box, label, checked, set) {
  const input = document.createElement('input');
  input.type = 'checkbox';
  input.checked = !!checked;
  input.onchange = () => set(input.checked);
  const row = document.createElement('label');
  row.className = 'unit-row prefs-check';
  const span = document.createElement('span');
  span.textContent = label;
  row.append(span, input);
  box.appendChild(row);
  return input;
}

// prefsHeading is a section heading inside a preferences pane, with an optional clickable (i).
function prefsHeading(box, label, hintText = '') {
  const h = document.createElement('h3');
  h.className = 'prefs-section-head';
  h.textContent = label;
  if (hintText) h.appendChild(hintButton(hintText, `About ${label}`));
  box.appendChild(h);
  return h;
}

// One screen, seven pages: Logbook, Units, Load files, Programs, Behaviour, Overlay and Report, as
// tabs across the top. Each page is a pane of titled rows; Save writes config.json once for whichever
// page is showing (and for the others, which are already filled).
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

// prefsBaseline is the saved config.json as it was when Settings opened (or last saved): Close
// reverts state.cfg to it when there are unsaved edits, or simply closes when everything is saved.
let prefsBaseline = null;
// the Weather device versions form: the selected device and a commit function run by Save so a
// typed make/model/version is not lost when Save refreshes the Settings body.
let prefsWeatherDraft = null;
let prefsWdDevice = 'kestrel';
// true between the first keystroke in a Settings text field and the change/blur that commits it
// into cfg, so the Close button turns into Revert immediately as the user types.
let prefsInputDirty = false;
// the Weather device versions fields edit a draft list (committed on Save/Add), so their typed
// text keeps the button on Revert after blur until it is saved, added or reverted.
let prefsWeatherTextDirty = false;

function openSettings(page = 'logbook', keepBaseline = false) {
  if (!keepBaseline) prefsBaseline = JSON.parse(JSON.stringify(state.cfg));
  const cfg = state.cfg;
  const box = el('prefs-body');
  box.innerHTML = '';
  uiLog('info', 'settings opened');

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
  }, '.csrload .grtload .dat .slload');
  prefsNumber(loads, 'Depth', cfg.loads?.maxDepth, (v) => {
    cfg.loads = cfg.loads || {};
    cfg.loads.maxDepth = v || 0;
  }, '1');

  const programs = prefsPane(box, 'programs');
  const apps = cfg.apps || (cfg.apps = {});
  const programCfg = (key) => {
    let p = apps[key];
    if (!p || typeof p !== 'object') p = apps[key] = { home: '', binary: '' };
    if (p.home == null) p.home = '';
    if (p.binary == null) p.binary = '';
    return p;
  };
  const filled = (v) => String(v ?? '').trim() !== '';

  // Programs is split into subtabs so each program's scope and data folders sit together without
  // running out of vertical space; User Config chooses which data sources are active.
  const programTabs = document.createElement('div');
  programTabs.className = 'prefs-subtabs tabs';
  programTabs.id = 'programs-tabs';
  programs.appendChild(programTabs);
  const programPanes = {};
  const addProgramTab = (key, title) => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'tab';
    btn.dataset.prog = key;
    btn.append(document.createTextNode(title));
    const tick = document.createElement('span');
    tick.className = 'tab-tick';
    tick.textContent = '✓';
    tick.hidden = true;
    btn.appendChild(tick);
    programTabs.appendChild(btn);
    const pane = document.createElement('section');
    pane.className = 'prefs-subpane';
    pane.dataset.prog = key;
    pane.hidden = true;
    programs.appendChild(pane);
    programPanes[key] = pane;
    return pane;
  };
  const showProgramTab = (key) => {
    programTabs.querySelectorAll('.tab').forEach((b) => b.classList.toggle('active', b.dataset.prog === key));
    programs.querySelectorAll(':scope > .prefs-subpane').forEach((p) => { p.hidden = p.dataset.prog !== key; });
    el('prefs-body').scrollTop = 0;
  };
  programTabs.addEventListener('click', (ev) => {
    const tab = ev.target.closest('.tab');
    if (tab) showProgramTab(tab.dataset.prog);
  });

  const ds = cfg.dataSources || (cfg.dataSources = {});
  if (!ds.projectiles) ds.projectiles = 'auto';
  if (!ds.calibers) ds.calibers = 'auto';
  if (!ds.propellants) ds.propellants = 'auto';

  const programRows = (pane, key, title, hint, binHint, homeHint = 'base folder searched for data files; the program may live elsewhere') => {
    prefsHeading(pane, title, hint);
    const p = programCfg(key);
    prefsPath(pane, 'Home folder', p.home, (v) => { p.home = v; }, 'folder', homeHint);
    prefsPath(pane, 'Program / binary', p.binary, (v) => { p.binary = v; }, 'program', binHint);
  };

  const chamberPane = addProgramTab('chambersim', 'ChamberSim');
  programRows(chamberPane, 'chambersim', 'ChamberSim',
    'The base folder under which ChamberSim\'s data files live (auto-crawled for projectiles, calibers and propellants — JSON or XML) and its program: a macOS .app bundle, executable or shell script. The program may be outside the base folder; browse to its full path here and keep the base folder as Home. Used for Open in ChamberSim.',
    'ChamberSimReloaded.app, chambersim-reloaded or a script');
  prefsPath(chamberPane, 'ChamberSim data folder', ds.chambersim, (v) => { ds.chambersim = v; }, 'folder', '',
    'blank = crawl the ChamberSim base for projectiles/calibers/propellants (JSON or XML)',
    programCfg('chambersim').binary || programCfg('chambersim').home);

  const grtPane = addProgramTab('grt', 'GRT');
  programRows(grtPane, 'grt', 'GRT',
    'The base folder under which GRT\'s data files live (auto-crawled for projectiles/calibers XML or JSON and the SQLite database) and its program, which may be a .exe, binary or script outside that folder. Used for Open in GRT.',
    'GordonsReloadingTool.exe, GordonsReloadingTool or a script');
  prefsPath(grtPane, 'GRT projectiles folder', ds.grtProjectiles, (v) => { ds.grtProjectiles = v; }, 'folder', '',
    'blank = crawl the GRT base for projectiles (XML or JSON)',
    programCfg('grt').binary || programCfg('grt').home);
  prefsPath(grtPane, 'GRT plain SQLite database', ds.grtSQLite, (v) => { ds.grtSQLite = v; }, 'sqlite', '',
    'blank = live DB while GRT runs, else GordonsReloadingTool.plain.db under the GRT base',
    programCfg('grt').binary || programCfg('grt').home);

  const gmpPane = addProgramTab('gmp', 'GMP');
  programRows(gmpPane, 'gmp', 'GMP',
    'GMP (GRT Multi Platform) is the cross-platform GRT companion and uses the same .grtload load files as GRT. Home folder is GMP\'s base folder and Program / binary is the GMP executable, macOS .app bundle (e.g. GRTMultiPlatform.app) or script (the program may live outside Home). Used for Tools ▸ Open ▸ GMP, which opens the current .grtload load in GMP, and as a load-data source (its Database folder holds GRT-format caliber/projectile/propellant XML files).',
    'GRTMultiPlatform.app, GRTMultiPlatform, GMP or a script',
    'GMP base folder — the program may live elsewhere');
  prefsPath(gmpPane, 'GMP data folder', ds.gmpData, (v) => { ds.gmpData = v; }, 'folder', '',
    'blank = GMP user Database + program Database; point at GRTMultiPlatform.app/Contents/MacOS/Database or a GMP data folder',
    programCfg('gmp').binary || programCfg('gmp').home);

  const qlPane = addProgramTab('quickload', 'QuickLoad');
  programRows(qlPane, 'quickload', 'QuickLoad',
    'QuickLOAD is a Windows program, usually installed in C:\\Program Files (x86)\\QuickLOAD (older versions: C:\\Program Files\\QuickLOAD). That folder holds QLOADFW.EXE, QLOADFW.INI and the manual (ql_eng.pdf); put it in Home folder and QLOADFW.EXE (or its full path) in Program / binary. Shared QuickLOAD data on modern Windows lives in C:\\Users\\Public\\Documents\\QuickLOAD\\data (bullets *.bul, powders *.pro, calibers *.vol); older versions keep the data under the program folder. Saved loads are .dat files where Save put them (often the QuickLOAD folder, a Load data folder or the Public Documents QuickLOAD folder); QLOADFW.INI names the last load (labfil) and recent ones (recent0-8). Used for Open in QuickLoad.',
    'QLOADFW.EXE or a script',
    'C:\\Program Files (x86)\\QuickLOAD or the QuickLOAD data folder');

  const userPane = addProgramTab('userconfig', 'User Config');
  const sourceOptions = [
    ['auto', 'Auto (ChamberSim, then GRT, then GMP)'],
    ['chambersim', 'ChamberSim'],
    ['grt', 'GRT'],
    ['gmp', 'GMP (GRT Multi Platform)'],
    ['none', 'Manual only'],
  ];
  prefsHeading(userPane, 'Load data sources',
    'Choose the active source for each library; only that source is read, so the same bullet does not appear twice. Auto uses ChamberSim when data is readable, then GRT, then GMP. Blank paths are found by crawling each program\'s Home folder (and nearby ancestors): projectiles/calibers/propellants folders holding JSON or XML, and GRT SQLite databases wherever they sit under the base. For GRT, the live GordonsReloadingTool.db is tried when GRT is running, then GordonsReloadingTool.plain.db, then the projectiles/calibers folders. For GMP, the XML files (caliber/projectile/propellant) are read from the edited Database in the GMP user folder first, then the shipped GRTMultiPlatform.app/Contents/MacOS/Database (or Database next to the program on Windows/Linux), plus the user\'s own entries in the GRTMultiPlatform user folder (or UserData next to a portable GMP). If nothing is readable the Load card fields stay manual entry boxes.');
  prefsChoice(userPane, 'Projectiles source', ds.projectiles, sourceOptions, (v) => { ds.projectiles = v; refreshProgramTicks(); });
  prefsChoice(userPane, 'Calibers source', ds.calibers, sourceOptions, (v) => { ds.calibers = v; refreshProgramTicks(); });
  prefsChoice(userPane, 'Propellants source', ds.propellants, sourceOptions, (v) => { ds.propellants = v; refreshProgramTicks(); });

  // a tick beside a program tab shows it has something configured: Home + binary for Open in…,
  // or a data path for the data sources.
  const programHasData = (key) => {
    if (key === 'chambersim') return filled(ds.chambersim);
    if (key === 'grt') return filled(ds.grtProjectiles) || filled(ds.grtSQLite);
    if (key === 'gmp') return filled(ds.gmpData);
    return false;
  };
  const programReady = (key) => {
    const p = programCfg(key);
    return filled(p.home) && filled(p.binary);
  };
  function refreshProgramTicks() {
    for (const key of ['chambersim', 'grt', 'gmp', 'quickload']) {
      const btn = programTabs.querySelector(`button[data-prog="${key}"]`);
      const tick = btn?.querySelector('.tab-tick');
      if (!tick) continue;
      const ready = programReady(key);
      const data = programHasData(key);
      tick.hidden = !(ready || data);
      btn.title = ready && data ? 'Program and data path configured'
        : ready ? 'Program configured'
        : data ? 'Data path configured'
        : 'Not configured';
    }
  }
  programs.addEventListener('change', refreshProgramTicks);
  programs.addEventListener('input', refreshProgramTicks);
  refreshProgramTicks();
  showProgramTab('chambersim');

  const behaviour = prefsPane(box, 'behaviour');
  prefsMeasure(behaviour, 'Reference length', cfg.referenceLength_mm, cfg.referenceLengthUnit === 'in' ? 'in' : 'mm',
    [{ id: 'mm', factor: 1, decimals: 2 }, { id: 'in', factor: 1 / 25.4, decimals: 4 }],
    (v) => { if (v) cfg.referenceLength_mm = v; }, (u) => { cfg.referenceLengthUnit = u; }, '0.001');
  prefsNumber(behaviour, 'Wheel zoom step', cfg.zoomStep, (v) => {
    if (v >= 1.01 && v <= 3) cfg.zoomStep = v;
    else setHint('the zoom step is between 1.01 and 3');
  }, '0.01');
  prefsCheck(behaviour, 'Wheel zoom by default', !!cfg.wheelZoom, (v) => { cfg.wheelZoom = v; });
  prefsChoice(behaviour, 'Statistics', cfg.statisticsConvention || 'sample',
    [['sample', 'sample SD (n−1)'], ['population', 'population SD (n)']],
    (v) => { cfg.statisticsConvention = v; });
  prefsChoice(behaviour, 'Group basis', cfg.groupBasis || 'centre',
    [['centre', 'the group’s centre'], ['aim', 'the point of aim']],
    (v) => { cfg.groupBasis = v; });
  prefsCheck(behaviour, 'Show hints', cfg.hints !== false, (v) => { cfg.hints = v; });
  prefsChoice(behaviour, 'Entry order', cfg.entrySort || 'date_desc',
    [['date_desc', 'Date — newest first'],
     ['date_asc', 'Date — oldest first'],
     ['location_asc_date_desc', 'Location A–Z, then date newest first'],
     ['location_asc_date_asc', 'Location A–Z, then date oldest first'],
     ['location_desc_date_desc', 'Location Z–A, then date newest first'],
     ['location_desc_date_asc', 'Location Z–A, then date oldest first']],
    (v) => { cfg.entrySort = v; });
  prefsChoice(behaviour, 'Date format', cfg.dateFormat === 'mm/dd/yyyy' ? 'mm/dd/yyyy' : 'dd/mm/yyyy',
    [['dd/mm/yyyy', 'dd/mm/yyyy'], ['mm/dd/yyyy', 'mm/dd/yyyy']],
    (v) => { cfg.dateFormat = v; });
  prefsChoice(behaviour, 'Time format', cfg.timeFormat === '12h' ? '12h' : '24h',
    [['24h', '24h'], ['12h', '12h']],
    (v) => { cfg.timeFormat = v; });
  prefsText(behaviour, 'Browser app', cfg.browser || '', (v) => { cfg.browser = String(v || '').trim(); },
    'blank = system default',
    'The browser application used when you click a web link — the Entry Lat / long Google Maps link and the About links. On macOS give the app name or .app path (e.g. Safari, Google Chrome, /Applications/Google Chrome.app); on Windows/Linux an executable name or path (e.g. chrome, firefox). Blank uses the platform default browser.');
  prefsChoice(behaviour, 'Log level', cfg.logLevel || 'info',
    [['error', 'error — errors only'], ['info', 'info — errors + user actions'],
     ['debug', 'debug — + diagnostic detail'], ['trace', 'trace — + clicks and field changes']],
    (v) => { cfg.logLevel = v; });
  const logNote = document.createElement('p');
  logNote.className = 'hint prefs-intro';
  logNote.textContent = `Interaction log: ${state.logFile || 'logs/logbook_<datetime>.log'} — a new file is created each time the program opens; a changed level applies immediately on Save.`;
  behaviour.appendChild(logNote);

  // Weather device model/version history: each change has the date it took effect, so applying a
  // device reading records the version in effect on the entry/reading date in logbook.json.
  cfg.weatherDevices = cfg.weatherDevices || {};
  for (const [key] of WEATHER_DEVICES) {
    if (!Array.isArray(cfg.weatherDevices[key])) cfg.weatherDevices[key] = [];
  }
  prefsHeading(behaviour, 'Weather device versions');
  const wdIntro = document.createElement('p');
  wdIntro.className = 'hint prefs-intro';
  wdIntro.textContent = 'Record each environmental meter model and version and the date it took effect. When you apply a log reading, the version in effect on the entry/reading date is stored with the entry in logbook.json. Use the same change date again to update that version.';
  behaviour.appendChild(wdIntro);
  let wdDevice = WEATHER_DEVICES.some(([id]) => id === prefsWdDevice) ? prefsWdDevice : 'kestrel';
  const wdSorted = (device) => [...(cfg.weatherDevices[device] || [])]
    .sort((a, b) => String(a.date || '').localeCompare(String(b.date || '')));
  const wdInput = (label, placeholder = '') => {
    const inp = document.createElement('input');
    inp.type = 'text'; inp.placeholder = placeholder; inp.autocomplete = 'off';
    prefsRow(behaviour, label, inp);
    return inp;
  };
  const wdModel = wdInput('Make / model', 'e.g. Kestrel 5700 Elite, Mini All-in-One, ACE');
  const wdVersion = wdInput('Version', 'e.g. firmware / app version');
  const wdDate = wdInput('Change date', datePref());
  const fillWdInputs = () => {
    const items = wdSorted(wdDevice);
    const last = items[items.length - 1];
    wdModel.value = last?.model || '';
    wdVersion.value = last?.version || '';
    wdDate.value = last?.date ? fmtDate(last.date) : fmtDate(new Date().toISOString().slice(0, 10));
    prefsWeatherTextDirty = false;
  };
  fillWdInputs();
  for (const inp of [wdModel, wdVersion, wdDate]) {
    inp.addEventListener('input', () => {
      prefsWeatherTextDirty = true;
      syncPrefsDirtyState();
    });
  }
  const wdDeviceRow = prefsChoice(behaviour, 'Device', wdDevice, WEATHER_DEVICES, (v) => {
    wdDevice = v; prefsWdDevice = v; fillWdInputs(); renderWdList();
  });
  wdDeviceRow.id = 'prefs-wd-device';
  const wdAdd = document.createElement('button');
  wdAdd.type = 'button';
  wdAdd.textContent = 'Add / update version';
  wdAdd.title = 'Record this model and version from the change date (same date replaces that version)';
  prefsRow(behaviour, 'Version history', wdAdd);
  const wdList = document.createElement('div');
  wdList.className = 'prefs-wd-list';
  behaviour.appendChild(wdList);
  function renderWdList() {
    wdList.innerHTML = '';
    const items = [...(cfg.weatherDevices[wdDevice] || [])]
      .sort((a, b) => String(a.date || '').localeCompare(String(b.date || '')));
    if (!items.length) {
      const p = document.createElement('p');
      p.className = 'hint';
      p.textContent = `No versions recorded for ${weatherDeviceName(wdDevice)} yet — add the model, version and change date above.`;
      wdList.appendChild(p);
      return;
    }
    for (const item of items) {
      const row = document.createElement('div');
      row.className = 'unit-row';
      const text = document.createElement('span');
      text.textContent = `${fmtDate(item.date) || item.date} · ${item.model || '—'}${item.version ? ' · ' + item.version : ''}`;
      const del = document.createElement('button');
      del.type = 'button'; del.className = 'mini'; del.textContent = '−';
      del.title = 'Remove this version history entry';
      del.onclick = () => {
        cfg.weatherDevices[wdDevice] = (cfg.weatherDevices[wdDevice] || []).filter(x => x !== item);
        renderWdList();
      };
      row.append(text, del);
      wdList.appendChild(row);
    }
  }
  renderWdList();
  // commitWdDraft writes the current make/model/version/change date into the history list when
  // they differ from the saved row; Save calls it too, so typing a value and clicking Save keeps it.
  const commitWdDraft = () => {
    const err = el('prefs-error');
    const model = wdModel.value.trim();
    const version = wdVersion.value.trim();
    if (!model && !version) {
      if (err) err.textContent = '';
      return true;
    }
    const iso = parseDateValue(wdDate.value);
    if (!iso) {
      if (err) err.textContent = `Change date should look like ${datePref()}`;
      return false;
    }
    const list = cfg.weatherDevices[wdDevice] || (cfg.weatherDevices[wdDevice] = []);
    const existing = list.find(x => x.date === iso);
    if (existing && existing.model === model && existing.version === version) {
      if (err) err.textContent = '';
      prefsWeatherTextDirty = false;
      return true;
    }
    if (existing) { existing.model = model; existing.version = version; }
    else list.push({ date: iso, model, version });
    list.sort((a, b) => String(a.date || '').localeCompare(String(b.date || '')));
    if (err) err.textContent = '';
    prefsWeatherTextDirty = false;
    return true;
  };
  prefsWeatherDraft = commitWdDraft;
  wdAdd.onclick = () => {
    if (!commitWdDraft()) return;
    renderWdList();
    setHint(`weather device version recorded for ${weatherDeviceName(wdDevice)} — Save writes config.json`);
  };

  const overlayPane = prefsPane(box, 'overlay');
  const ov = cfg.overlay || (cfg.overlay = {});
  if (!Array.isArray(ov.group)) ov.group = [...OVERLAY_DEFAULT_IDS.group];
  if (!Array.isArray(ov.chrono)) ov.chrono = [...OVERLAY_DEFAULT_IDS.chrono];
  const ovIntro = document.createElement('p');
  ovIntro.className = 'hint prefs-intro';
  ovIntro.textContent = 'These are the default values shown in the two overlay boxes. Right-click a '
    + 'Group or Chronograph box on the right — or the overlay box on the page — to override them for '
    + 'one target; the override is saved in that entry’s logbook.json.';
  overlayPane.appendChild(ovIntro);
  prefsHeading(overlayPane, 'Group', OVERLAY_HINTS.group);
  for (const d of OVERLAY_GROUP_ROWS) {
    prefsCheck(overlayPane, d.label, ov.group.includes(d.id), (on) => {
      const set = new Set(ov.group);
      if (on) set.add(d.id); else set.delete(d.id);
      ov.group = OVERLAY_GROUP_ROWS.map(r => r.id).filter(id => set.has(id));
    });
  }
  prefsHeading(overlayPane, 'Chronograph', OVERLAY_HINTS.chronograph);
  for (const d of OVERLAY_CHRONO_ROWS) {
    prefsCheck(overlayPane, d.label, ov.chrono.includes(d.id), (on) => {
      const set = new Set(ov.chrono);
      if (on) set.add(d.id); else set.delete(d.id);
      ov.chrono = OVERLAY_CHRONO_ROWS.map(r => r.id).filter(id => set.has(id));
    });
  }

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
  if (!el('prefs').open) el('prefs').showModal();
  syncPrefsDirtyState();
}

// The Settings button reads Close while everything is saved and changes to Revert the moment there
// are unsaved edits: Revert restores the last saved settings and stays in the dialog; Close only
// closes when there is nothing unsaved (after Save or no edits).
function prefsIsDirty() {
  if (prefsInputDirty || prefsWeatherTextDirty) return true;
  if (!prefsBaseline) return false;
  try { return JSON.stringify(state.cfg) !== JSON.stringify(prefsBaseline); } catch { return false; }
}
function syncPrefsDirtyState() {
  const btn = el('btn-prefs-close');
  if (!btn) return;
  const dirty = prefsIsDirty();
  btn.textContent = dirty ? 'Revert' : 'Close';
  btn.title = dirty ? 'Discard unsaved settings and restore the saved values' : 'Close Settings';
  btn.classList.toggle('revert', dirty);
}
el('prefs-body').addEventListener('input', () => {
  prefsInputDirty = true;
  syncPrefsDirtyState();
});
el('prefs-body').addEventListener('change', () => setTimeout(() => {
  prefsInputDirty = false;
  syncPrefsDirtyState();
}, 0));
el('prefs-body').addEventListener('click', () => setTimeout(() => syncPrefsDirtyState(), 0));

el('btn-prefs-close').onclick = () => {
  if (!prefsIsDirty()) { el('prefs').close(); return; }
  const activePage = el('prefs-tabs').querySelector('.tab.active')?.dataset.prefs || 'logbook';
  const scroll = el('prefs-body').scrollTop;
  prefsInputDirty = false;
  prefsWeatherTextDirty = false;
  state.cfg = JSON.parse(JSON.stringify(prefsBaseline));
  openSettings(activePage, true);
  el('prefs-body').scrollTop = scroll;
  syncPrefsDirtyState();
  setHint('settings reverted — unsaved changes discarded');
};
el('prefs').addEventListener('cancel', (ev) => {
  if (!prefsIsDirty()) return;
  ev.preventDefault();
  syncPrefsDirtyState();
  setHint('settings have unsaved changes — click Revert to discard them or Save, then Close');
});
el('prefs').addEventListener('close', () => {
  prefsWeatherDraft = null;
  prefsBaseline = null;
  prefsInputDirty = false;
  prefsWeatherTextDirty = false;
});
el('btn-prefs-save').onclick = async () => {
  try {
    // a make/model/version typed in the Weather device versions form is part of the save
    if (prefsWeatherDraft && !prefsWeatherDraft()) return;
    const activePage = el('prefs-tabs').querySelector('.tab.active')?.dataset.prefs || 'logbook';
    const res = await api('/api/config', {
      method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(state.cfg),
    });
    state.cfg = res.config;
    state.logFile = res.logFile || state.logFile;
    state.quantities = res.quantities;
    if (el('zoom-enable')) el('zoom-enable').checked = !!state.cfg.wheelZoom;
    await loadLoadLibraries();
    applyTheme();
    el('prefs-error').textContent = '';
    prefsInputDirty = false;
    prefsWeatherTextDirty = false;
    prefsBaseline = JSON.parse(JSON.stringify(state.cfg));
    await loadEntries();
    updateEntryLabel();
    renderLists(); renderResults(); draw();
    if (reportTab()) loadReport(); // the paper size and the theme are the report's too
    // Save keeps the Settings dialog open on the current tab with the saved values; the button
    // is Close again because there is nothing unsaved.
    const scroll = el('prefs-body').scrollTop;
    openSettings(activePage, true);
    el('prefs-body').scrollTop = scroll;
    syncPrefsDirtyState();
    setHint('settings saved — config.json');
  } catch (err) {
    el('prefs-error').textContent = String(err.message || err);
    syncPrefsDirtyState();
  }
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
    setHint(hintsEnabled()
      ? `${place.label}: photo added — set the Reference length on the page, then click + beside Targets on Page to add targets and their loads`
      : 'photo added to ' + place.label);
  } catch (err) { setHint('could not add the photo: ' + err.message); }
}

// A steel plate's visualization picture: the platform's panel in the window, the file input in a
// browser; stored in the entry's photos/ folder like the entry's picture library.
async function pickPlateVisual(t) {
  if (!t || !isSteelPlace(currentPlace())) return;
  const native = napi();
  if (!native) {
    state.awaitingVisual = t.id;
    el('steel-visual-file').click();
    return;
  }
  try {
    const path = await native.PickFile('photo');
    if (!path) return;
    const info = await postPath('/api/steel-visual-path/' + enc(state.dir) + '?target=' + enc(t.id), { path });
    t.visual = info.visual;
    await save(); await loadImage(); fitView(); draw(); renderLists(); renderResults();
    setHint('visual added to ' + t.label);
  } catch (err) { setHint('could not add the visual: ' + err.message); }
}

const currentPlace = () => state.doc?.entry.shotPlaces?.find(p => p.id === state.placeId) || null;
const currentTarget = () => currentPlace()?.targets?.find(t => t.id === state.targetId) || null;
const isSteelPlace = (place) => place?.kind === 'steel';
const view = (place, target) => state.derived?.[place?.id]?.[target?.id] || null;
const datasets = () => state.doc?.entry?.datasets || [];
const datasetOf = (t) => datasets().find(d => d.id === t?.dataset) || null;
const datasetFileName = (ds) => ds ? String(ds.file || (ds.files && ds.files[0]) || '').split('/').pop() : '';
// frame the Chronograph Files line of the session a hovered shot record came from, so a reading
// in a file other than the one selected in the sidebar is obvious
function highlightChronoFile(datasetId, on) {
  const list = el('chrono-files');
  if (!list) return;
  for (const li of list.querySelectorAll('li[data-dataset-id]')) {
    li.classList.toggle('file-hover', !!on && !!datasetId && li.dataset.datasetId === String(datasetId));
  }
}
// a hole/steel row's own session when mapped from a file, else the target's default session
const impactDatasetId = (t, im) => String(im?.dataset || t?.dataset || '');
// the session whose shots the Chronograph Mappings list shows for this target/plate: the file
// most recently clicked for it, else its default/linked session. Not stored on the target.
function activeDatasetFor(t) {
  if (!t) return null;
  const chosen = state.mappingDs?.[t.id];
  if (chosen) {
    const ds = datasets().find(d => d.id === chosen);
    if (ds) return ds;
  }
  if (t.dataset) {
    const ds = datasetOf(t);
    if (ds) return ds;
  }
  for (const im of t.impacts || []) {
    if (im.dataset) {
      const ds = datasets().find(d => d.id === im.dataset);
      if (ds) return ds;
    }
  }
  return null;
}
const currentDataset = () => activeDatasetFor(currentTarget()) || datasets()[0] || null;
// the shot a hole reads: its own link, else the target's firstShot range; 0 = none (unlinked)
const effectiveShot = (target, im) => {
  if (im.datasetShot === -1) return 0;
  if (im.datasetShot > 0) return im.datasetShot;
  return target && target.firstShot ? target.firstShot + im.n - 1 : 0;
};
const linkedShot = (t, im) => im.datasetShot || (t.firstShot ? t.firstShot + im.n - 1 : 0);
const state_highlight = () => state.highlightShot || 0;

// A chronograph shot record belongs to one target/plate/hole only within its session. These
// helpers collect the records already assigned elsewhere in the entry (each impact's own dataset
// or its target default; targets on other sessions are independent) and the numbers a target
// reads with a given first shot.
function shotOwnersMap(datasetId, exceptTarget = null) {
  const owners = new Map();
  if (!datasetId) return owners;
  const want = String(datasetId);
  for (const place of state.doc?.entry?.shotPlaces || []) {
    for (const target of place.targets || []) {
      if (!target) continue;
      if (exceptTarget && target.id === exceptTarget.id) continue;
      for (const im of target.impacts || []) {
        if (String(impactDatasetId(target, im)) !== want) continue;
        const n = effectiveShot(target, im);
        if (n > 0 && !owners.has(n)) owners.set(n, { target, place, impact: im });
      }
    }
  }
  return owners;
}
function shotOwnerLabel(owner) {
  const tgt = owner?.target?.label || 'another target';
  const page = owner?.place?.label ? ` (${owner.place.label})` : '';
  return tgt + page;
}
function targetReadShots(target, firstOverride = null, datasetId = null) {
  const first = firstOverride == null ? target?.firstShot : firstOverride;
  const out = [];
  for (const im of target?.impacts || []) {
    if (datasetId != null && String(impactDatasetId(target, im)) !== String(datasetId)) continue;
    let n = 0;
    if (im.datasetShot === -1) n = 0;
    else if (im.datasetShot > 0) n = im.datasetShot;
    else if (first > 0) n = first + im.n - 1;
    if (n > 0) out.push({ n, im });
  }
  return out;
}
function firstShotConflict(target, datasetId, first) {
  const read = targetReadShots(target, first, datasetId);
  const seen = new Map();
  for (const { n, im } of read) {
    if (seen.has(n)) return `shot ${n} would be read by hole ${seen.get(n)} and hole ${im.n} — unlink one of them first`;
    seen.set(n, im.n);
  }
  const others = shotOwnersMap(datasetId, target);
  for (const { n } of read) {
    if (others.has(n)) return `shot ${n} is already assigned to ${shotOwnerLabel(others.get(n))} — choose another first shot`;
  }
  return '';
}

// setSteelSelectedShots replaces a steel target's rows for one session from the shot numbers the
// user ticked in the Chronograph Mappings list, preserving rows from other sessions and the
// hit/ignored flags of shots that stay selected.
function setSteelSelectedShots(t, dsId, selected) {
  const wanted = new Set(selected);
  const ds = datasets().find(d => d.id === dsId) || null;
  const prev = new Map();
  const others = [];
  for (const im of t.impacts || []) {
    if (String(impactDatasetId(t, im)) !== String(dsId)) { others.push(im); continue; }
    const n = effectiveShot(t, im);
    if (n > 0) prev.set(n, im);
  }
  const order = [];
  if (ds) {
    for (const s of ds.shots || []) if (wanted.has(s.n)) order.push(s.n);
  } else {
    for (const n of selected) if (!order.includes(n)) order.push(n);
  }
  const fresh = order.map((shotNo) => {
    const old = prev.get(shotNo);
    const row = { n: 0, x_mm: 0, y_mm: 0, dataset: dsId, datasetShot: shotNo };
    if (old && old.hit) row.hit = true;
    if (old && old.ignored) row.ignored = true;
    return row;
  });
  t.impacts = [...others, ...fresh];
  t.impacts.forEach((im, i) => { im.n = i + 1; });
}

// syncSteelTargets drops steel/mapped references whose session or shots no longer exist (for
// example after a chronograph file is removed or replaced). It never adds shots on its own.
function syncSteelTargets() {
  let changed = false;
  const byId = new Map(datasets().map(d => [d.id, d]));
  for (const place of state.doc?.entry?.shotPlaces || []) {
    for (const target of place.targets || []) {
      if (target.dataset && !byId.has(target.dataset)) {
        delete target.dataset;
        changed = true;
      }
      if (!isSteelPlace(place)) {
        // an explicit link from a deleted session becomes unlinked; implicit range stays
        for (const im of target.impacts || []) {
          if (im.dataset && !byId.has(im.dataset)) {
            delete im.dataset;
            if (im.datasetShot > 0) im.datasetShot = -1;
            changed = true;
          }
        }
        continue;
      }
      const kept = [];
      for (const im of target.impacts || []) {
        if (im.datasetShot === -1) { kept.push(im); continue; }
        const ds = byId.get(impactDatasetId(target, im));
        const n = effectiveShot(target, im);
        const ok = !!ds && n > 0 && (ds.shots || []).some(s => s.n === n);
        if (!ok) {
          // session/shot disappeared: keep the hit/miss row but unlink its chronograph record
          im.datasetShot = -1;
          delete im.dataset;
          im.time = undefined;
          im.velocity_mps = undefined;
          changed = true;
          kept.push(im);
          continue;
        }
        if (!im.dataset) { im.dataset = ds.id; changed = true; }
        if (!(im.datasetShot > 0)) { im.datasetShot = n; changed = true; }
        kept.push(im);
      }
      if (kept.length !== (target.impacts || []).length) {
        kept.forEach((im, i) => { im.n = i + 1; });
        target.impacts = kept;
      }
      // steel plates are no longer tied to one default session: every impact names its own
      if (target.dataset) { delete target.dataset; changed = true; }
    }
  }
  return changed;
}

// every message goes to the status bar at the bottom, not next to a button
function setHint(text) {
  const h = el('hint');
  if (!h) return;
  h.textContent = text;
  h.title = text;
  if (text) uiLog('info', text);
}

function renderLists() {
  const places = state.doc?.entry.shotPlaces || [];
  el('places').innerHTML = '';
  for (const p of places) {
    const li = document.createElement('li');
    li.classList.toggle('selected', p.id === state.placeId);
    li.dataset.id = p.id;
    li.addEventListener('mousedown', (ev) => beginListDrag(ev, 'places', p.id));
    const name = document.createElement('span');
    if (isSteelPlace(p)) {
      name.textContent = `${p.label || p.distance_m + ' m'} · steel`;
    } else {
      const gaps = [];
      if (!p.photo) gaps.push('no photo');
      if (!p.pxPerMm) gaps.push('no scale');
      name.textContent = `${p.label || p.distance_m + ' m'}${gaps.length ? ` (${gaps.join(', ')})` : ''}`;
    }
    li.onclick = async () => {
      if (Date.now() < (state.suppressListClickUntil || 0)) return;
      state.placeId = p.id; state.targetId = p.targets?.[0]?.id || null;
      state.highlightShot = 0; state.pendingShot = 0; state.pendingShotDataset = '';
      renderLists(); await loadImage(); fitView(); draw(); renderResults();
    };
    li.ondblclick = async (ev) => {
      ev.stopPropagation();
      await renamePlace(p);
    };
    li.oncontextmenu = (ev) => {
      ev.preventDefault();
      renamePlace(p);
    };
    const del = document.createElement('span');
    del.className = 'row-delete'; del.textContent = '−'; del.title = 'Delete this page';
    del.onclick = async (ev) => {
      ev.stopPropagation();
      const sure = await askYes('Delete the page',
        isSteelPlace(p)
          ? `"${p.label}" and its ${p.targets?.length || 0} plate(s)/target(s) go.`
          : `"${p.label}" and its ${p.targets?.length || 0} target(s) go. The photo stays in source_artefacts.`, 'Delete');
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
  const steelPage = isSteelPlace(here);
  updatePageLabel();
  updateSectionTitles();
  el('targets-page').textContent = here ? `· ${here.label || here.distance_m + ' m'}` : '';
  el('targets').innerHTML = '';
  const targets = here?.targets || [];
  targets.forEach((t, idx) => {
    const li = document.createElement('li');
    li.classList.toggle('selected', t.id === state.targetId);
    li.dataset.id = t.id;
    li.addEventListener('mousedown', (ev) => beginListDrag(ev, 'targets', t.id));
    const name = document.createElement('span');
    if (steelPage) {
      const counted = (t.impacts || []).filter(i => !i.ignored);
      const hits = counted.filter(i => i.hit).length;
      name.textContent = `${t.label} · ${t.caliber || '—'} · ${hits}/${counted.length} hits`;
    } else {
      const total = t.impacts?.length || 0;
      const counted = (t.impacts || []).filter(i => !i.ignored).length;
      name.textContent = `${t.label} · ${t.caliber || '—'} · ${total} hole${total === 1 ? '' : 's'}` +
        (counted === total ? '' : ` (${counted} counted)`);
    }
    li.onclick = async () => {
      if (Date.now() < (state.suppressListClickUntil || 0)) return;
      state.targetId = t.id; state.highlightShot = 0; state.pendingShot = 0; state.pendingShotDataset = '';
      if (steelPage) { await loadImage(); fitView(); }
      renderLists(); draw(); renderResults();
    };
    li.ondblclick = async (ev) => {
      ev.stopPropagation();
      const v = await askText('Target name', 'Shown in the sidebar, the card and the report', t.label, 'Rename');
      if (v) { t.label = v; await save(); renderLists(); draw(); }
    };
    const num = document.createElement('button');
    num.type = 'button';
    num.className = 'mini number-toggle' + (t.hideNumber ? '' : ' active');
    num.textContent = '№';
    num.title = t.hideNumber ? 'Show this target’s number on the page' : 'Remove this target’s number from the page';
    num.setAttribute('aria-label', num.title);
    num.onclick = async (ev) => {
      ev.stopPropagation();
      if (state.numberPick?.target.id === t.id) { state.numberPick = null; setModeCursor(); }
      if (t.hideNumber) delete t.hideNumber; else t.hideNumber = true;
      await save(true); renderLists(); draw(); renderResults();
      setHint(t.hideNumber ? `${t.label}: number hidden` : `${t.label}: number shown`);
    };
    const del = document.createElement('span');
    del.className = 'row-delete'; del.textContent = '−';
    del.title = steelPage ? 'Delete this plate' : 'Delete this target';
    del.onclick = async (ev) => {
      ev.stopPropagation();
      const n = t.impacts?.length || 0;
      const sure = await askYes(steelPage ? 'Delete the plate' : 'Delete the target',
        steelPage
          ? `"${t.label}" and its ${n} shot${n === 1 ? '' : 's'} go.`
          : `"${t.label}" and its ${n} hole${n === 1 ? '' : 's'} go.`, 'Delete');
      if (!sure) return;
      const place = currentPlace();
      place.targets = place.targets.filter(x => x.id !== t.id);
      state.targetId = place.targets[0]?.id || null;
      await save();
      if (steelPage) { await loadImage(); fitView(); }
      renderLists(); draw(); renderResults();
    };
    if (steelPage) li.append(name, del);
    else li.append(name, num, del);
    el('targets').appendChild(li);
  });

  renderPhotos();
  renderChronoFiles();
  renderMapping();
}

// The entry's photo library: every picture imported into photos/, viewable full size.
async function renderPhotos() {
  const list = el('photos');
  if (!state.dir) { list.innerHTML = ''; fitSidebar(); return; }
  let files = [];
  try { files = await api('/api/photos/' + encodeURIComponent(state.dir)); } catch { /* none */ }
  list.innerHTML = '';
  if (!files.length) { list.innerHTML = '<li class="hint">no photos yet — use +</li>'; fitSidebar(); return; }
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
  fitSidebar();
}

el('btn-add-photo').onclick = async () => {
  if (!state.dir) {
    await showMessage('No entry yet', 'Add or open an entry first, then import photos into it.');
    return;
  }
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
  const setTitle = (n) => {
    const title = el('chrono-title');
    if (title) title.textContent = n === 1 ? 'Chronograph File' : 'Chronograph Files';
  };
  if (!state.dir) { list.innerHTML = ''; setTitle(0); fitSidebar(); return; }
  let files = [];
  try { files = await api('/api/chrono-files/' + encodeURIComponent(state.dir)); } catch { /* none */ }
  setTitle(files.length);
  list.innerHTML = '';
  if (!files.length) { list.innerHTML = '<li class="hint">no files yet — use +</li>'; fitSidebar(); return; }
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
    const activeDs = t ? activeDatasetFor(t) : null;
    li.classList.toggle('selected', !!ds && !!activeDs && activeDs.id === ds.id && primary);
    li.classList.toggle('alt', !!ds && !primary);
    if (ds && primary) li.dataset.datasetId = ds.id;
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
      return `Target: ${u.page} / ${which}`;
    }).join(' · ');
    name.title = `${f.name} (${(f.size / 1024).toFixed(0)} kB)`
      + (primary
        ? (usage ? ` — read by ${usage}` : ' — no target reads this file yet')
        : ` — another encoding of ${primaryName}; the targets read ${primaryName}`
          + (usage ? ` — ${usage}` : ' — no target reads this session yet'));
    name.onclick = async () => {
      if (state.suppressShotClick) return;
      if (!ds) return;
      if (!primary) {
        // the CSV/FIT of a session that was marked with the XLSX were not used: clicking them
        // changes nothing, so no target or mapping record starts pointing at them
        setHint(`${f.name} is another encoding of ${primaryName} — the targets read ${primaryName}`);
        return;
      }
      if (!t) { setHint('pick a target first'); return; }
      // clicking a file selects which session's shots the Chronograph Mappings list shows for
      // the current target/plate; it never clears or rewrites what is already assigned.
      state.mappingDs = state.mappingDs || {};
      state.mappingDs[t.id] = ds.id;
      state.pendingShot = 0; state.pendingShotDataset = ''; state.highlightShot = 0;
      // force the Mappings list to re-align to the first selected record on the next render
      state.mappingKey = '';
      let changed = false;
      if (!isSteelPlace(currentPlace()) && !(t.impacts || []).length && t.dataset !== ds.id) {
        // an empty paper target uses the first chosen file as its default firstShot session
        t.dataset = ds.id;
        t.firstShot = t.firstShot || 1;
        changed = true;
      }
      if (changed) await save(true);
      renderLists(); renderResults(); draw();
      setHint(isSteelPlace(currentPlace())
        ? `${t.label}: showing ${ds.name || f.name} in Chronograph Mappings — tick the shots for this plate`
        : `${t.label}: showing ${ds.name || f.name} in Chronograph Mappings — drag a shot onto a hole to link it`);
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
      if (syncSteelTargets()) await save(true);
      renderLists(); renderResults(); setHint('removed ' + f.name);
    };
    // Drag a Chronograph File row onto the shots table (right) to map its records 1:1 in order
    // onto the target's shot rows. Same mouse-event drag and envelope as a Chronograph Mappings
    // record; the table is the drop zone and the mapping is all-or-nothing.
    li.onmousedown = (ev) => {
      if (ev.button !== 0 || state.suppressShotClick) return;
      if (ev.target.closest('.row-delete')) return;
      const targetNow = currentTarget();
      const fileDatasets = datasets().filter(d => fileOf(d).includes(f.name));
      const dropDs = (targetNow && fileDatasets.find(d => activeDatasetFor(targetNow)?.id === d.id)) || fileDatasets[0] || null;
      const count = dropDs ? (dropDs.shots || []).length : 0;
      ev.preventDefault();
      const drag = { startX: ev.clientX, startY: ev.clientY, active: false };
      const clearHints = () => document.querySelectorAll('#impacts tr.drag-over, #impacts.drag-over')
        .forEach((e) => e.classList.remove('drag-over'));
      const onMove = (mv) => {
        if (!drag.active) {
          if (Math.hypot(mv.clientX - drag.startX, mv.clientY - drag.startY) < 5) return;
          drag.active = true;
          document.body.classList.add('shot-dragging');
          showDragEnvelope(`${f.name} · ${count} record${count === 1 ? '' : 's'}`, mv);
        }
        moveDragEnvelope(mv);
        clearHints();
        const under = document.elementFromPoint(mv.clientX, mv.clientY);
        const tbl = under && under.closest('#impacts');
        if (tbl) tbl.classList.add('drag-over');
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
        if (!(under && under.closest('#impacts'))) return;
        await mapChronoFileToShots(currentTarget(), f, dropDs);
      };
      window.addEventListener('mousemove', onMove);
      window.addEventListener('mouseup', onUp);
    };
    li.append(name, badge, del);
    list.appendChild(li);
  }
  fitSidebar();
}

// mapChronoFileToShots links a dropped file's first available chronograph records to the
// target's shots table rows in order: the first free record -> row 1, the next -> row 2, ...
// Records already assigned to another target/plate using the same session are skipped, so a
// 10-record file dropped on 5 rows maps 5 records, starting at the first free one (if shots 1
// and 2 belong elsewhere, rows 1–5 get shots 3–7). At least as many free records as rows are
// needed, otherwise nothing changes.
async function mapChronoFileToShots(t, f, ds) {
  if (!t) { setHint('pick a target first'); return; }
  const place = currentPlace();
  const rows = t.impacts || [];
  if (!ds) {
    setHint(`${f.name} has no imported chronograph session`);
    return;
  }
  if (!rows.length) {
    setHint(`${t.label} has no shot rows to map ${f.name} onto`);
    return;
  }
  const records = ds.shots || [];
  const owners = shotOwnersMap(ds.id, t);
  const available = records.filter(rec => !owners.has(rec.n));
  if (available.length < rows.length) {
    const locked = records.length - available.length;
    if (locked > 0) {
      setHint(`${f.name}: only ${available.length} available record${available.length === 1 ? '' : 's'} of ${records.length} (${locked} already assigned elsewhere) for ${rows.length} shot${rows.length === 1 ? '' : 's'} in ${t.label} — need at least ${rows.length}`);
    } else {
      setHint(`${f.name}: ${records.length} chronograph record${records.length === 1 ? '' : 's'} for ${rows.length} shot${rows.length === 1 ? '' : 's'} in ${t.label} — need at least ${rows.length} record${rows.length === 1 ? '' : 's'}`);
    }
    return;
  }
  const chosen = available.slice(0, rows.length);
  rows.forEach((im, i) => {
    im.dataset = ds.id;
    im.datasetShot = chosen[i].n;
    im.time = undefined;
    im.velocity_mps = undefined;
  });
  // this target now reads the dropped file, from the first chosen record in the first table row
  state.mappingDs = state.mappingDs || {};
  state.mappingDs[t.id] = ds.id;
  if (!isSteelPlace(place)) {
    t.dataset = ds.id;
    t.firstShot = 1;
  }
  state.pendingShot = 0; state.pendingShotDataset = ''; state.highlightShot = 0;
  state.mappingKey = '';
  await save(true); renderLists(); renderResults(); draw();
  setHint(`${t.label}: ${chosen.length} record${chosen.length === 1 ? '' : 's'} from ${f.name} (shots ${chosen.map(r => r.n).join(', ')}) mapped in order to rows 1–${rows.length}`);
}

async function finishChronoImports(imported, errors) {
  if (syncSteelTargets()) await save(true);
  renderLists(); renderResults(); draw();
  if (imported) {
    setHint(`imported ${imported} chronograph file${imported === 1 ? '' : 's'}${errors.length ? ` — ${errors.length} failed` : ''}`);
  }
  if (errors.length) {
    await showMessage('Some chronograph files could not be imported', errors.join('\n'));
  }
}

async function importChronoPaths(paths) {
  let imported = 0;
  const errors = [];
  for (const path of paths) {
    const name = String(path).split(/[\\/]/).pop();
    try {
      const res = await postPath('/api/chrono-path/' + encodeURIComponent(state.dir), { path });
      state.doc = res.document; state.derived = res.derived || {};
      imported++;
    } catch (err) {
      errors.push(`${name}: ${err.message}`);
    }
  }
  await finishChronoImports(imported, errors);
}

async function importChronoBrowserFiles(fileList) {
  let imported = 0;
  const errors = [];
  for (const f of [...(fileList || [])]) {
    try {
      const fd = new FormData(); fd.append('file', f);
      const res = await api('/api/chrono/' + encodeURIComponent(state.dir), { method: 'POST', body: fd });
      state.doc = res.document; state.derived = res.derived || {};
      imported++;
    } catch (err) {
      errors.push(`${f.name}: ${err.message}`);
    }
  }
  await finishChronoImports(imported, errors);
}

el('btn-add-chrono').onclick = async () => {
  if (!state.dir) {
    await showMessage('No entry yet', 'Add or open an entry first, then import chronograph files.');
    return;
  }
  const native = napi();
  if (!native) { el('chrono-file').click(); return; }
  try {
    // the platform's multiple-file panel lets the user navigate to a folder and pick several
    // chronograph files at once (e.g. the CSV, XLSX and FIT encodings of one session)
    let paths = [];
    if (typeof native.PickFiles === 'function') paths = await native.PickFiles('chrono') || [];
    else {
      const path = await native.PickFile('chrono');
      if (path) paths = [path];
    }
    if (!Array.isArray(paths) || !paths.length) return;
    await importChronoPaths(paths);
  } catch (err) { setHint('could not import the chronograph file: ' + err.message); }
};

// ---------- the little envelope carried while a Chronograph Mappings row is dragged ----------

// It follows the mouse while a shot from the Chronograph Mappings list is being dragged onto a hole, so you can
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

// overlayCardToggle is the tick box beside Group/Chronograph: ticked shows that overlay box on
// this target's page (and pins it at its stored position; drag on the page moves it).
function overlayCardToggle(t, which) {
  const cb = document.createElement('input');
  cb.type = 'checkbox';
  cb.checked = overlayShown(t, which);
  cb.title = `Show the ${which === 'group' ? 'Group' : 'Chronograph'} overlay on this target`;
  cb.setAttribute('aria-label', cb.title);
  cb.onchange = async (ev) => {
    ev.stopPropagation();
    t.overlayShow = t.overlayShow || {};
    t.overlayShow[which] = cb.checked;
    await save(true);
    renderResults(); draw();
    setHint(`${t.label}: ${which === 'group' ? 'Group' : 'Chronograph'} overlay ${cb.checked ? 'shown' : 'hidden'}`);
  };
  return cb;
}

// ---------- choosing which values a target's overlay box shows (right-click the box) ----------

let overlayEdit = null;

function openOverlayChooser(which) {
  const t = currentTarget(), place = currentPlace();
  if (!t) { setHint('pick a target first'); return; }
  const defs = overlayRowDefs(which);
  const chosen = new Set(overlaySelectedIds(t, which));
  overlayEdit = { target: t, which };
  el('overlay-chooser-title').textContent = `${which === 'group' ? 'Group' : 'Chronograph'} overlay values`;
  el('overlay-chooser-hint').textContent = `${place?.label || ''} · ${t.label} — choose what this `
    + `target’s overlay box shows.`;
  const box = el('overlay-chooser-rows');
  box.innerHTML = '';
  for (const d of defs) {
    const row = document.createElement('label');
    row.className = 'overlay-choose-row';
    const input = document.createElement('input');
    input.type = 'checkbox'; input.value = d.id; input.checked = chosen.has(d.id);
    const text = document.createElement('span');
    text.textContent = d.label;
    row.append(input, text);
    box.appendChild(row);
  }
  hideHint();
  el('overlay-chooser').showModal();
}

function closeOverlayChooser() {
  const d = el('overlay-chooser');
  if (d && d.open) d.close();
  overlayEdit = null;
}

el('overlay-chooser-cancel').onclick = () => closeOverlayChooser();

el('overlay-chooser-reset').onclick = async () => {
  const edit = overlayEdit;
  if (!edit) return;
  const t = edit.target, which = edit.which;
  if (t.overlay) {
    delete t.overlay[which];
    if (!Object.keys(t.overlay).length) delete t.overlay;
  }
  closeOverlayChooser();
  await save(true); renderResults(); draw();
  setHint(`${t.label}: ${which === 'group' ? 'Group' : 'Chronograph'} overlay back to the Settings default`);
};

el('overlay-chooser-save').onclick = async () => {
  const edit = overlayEdit;
  if (!edit) return;
  const t = edit.target, which = edit.which;
  const checked = new Set([...el('overlay-chooser-rows').querySelectorAll('input[type=checkbox]')]
    .filter(i => i.checked).map(i => i.value));
  // keep the canonical display order, so the file stays readable
  t.overlay = t.overlay || {};
  t.overlay[which] = overlayRowDefs(which).map(d => d.id).filter(id => checked.has(id));
  closeOverlayChooser();
  await save(true); renderResults(); draw();
  setHint(`${t.label}: ${which === 'group' ? 'Group' : 'Chronograph'} overlay saved in logbook.json`);
};

// right-click the Group and Chronograph boxes in the results panel
// clicking a right-hand card heading collapses/expands it (the arrow matches the sidebar folds);
// controls inside a heading (weather button, overlay ticks, info buttons, copy # select) keep
// working without collapsing the card.
document.querySelector('.cards')?.addEventListener('click', (ev) => {
  const h = ev.target.closest('.card > h3');
  if (!h) return;
  if (ev.target.closest('button, input, select, a, textarea, label')) return;
  h.parentElement.classList.toggle('collapsed');
  if (h.parentElement.id === 'card-entry') applyEntryCardHeading(h.parentElement);
  ev.preventDefault();
});

for (const [id, which] of [['card-group', 'group'], ['card-chrono', 'chrono']]) {
  el(id).addEventListener('contextmenu', (ev) => {
    ev.preventDefault();
    openOverlayChooser(which);
  });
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
    info.time ? fmtTime(info.time) : '',
  ].filter(Boolean).join(' · ');
  // three lines in the hover card: energy, power factor, speed at target. Each value is shown in
  // the unit chosen for that quantity (energy J / ft·lb, velocity fps / m/s / ...).
  const energyLine = info.energy_J != null ? `energy ${fmt('energy', info.energy_J)}` : 'energy —';
  const pfLine = info.powerFactor != null ? `power factor ${Math.round(info.powerFactor * 10) / 10}` : 'power factor —';
  let targetLine;
  if (info.targetVelocity_mps != null) {
    targetLine = `speed at target ${fmt('velocity', info.targetVelocity_mps)}${info.bcModel ? ` (${info.bcModel})` : ''}`;
  } else if (info.velocity_mps != null) {
    targetLine = 'speed at target — (needs G1 or G7 BC)';
  } else {
    targetLine = 'speed at target —';
  }
  const secs = (v) => v == null ? '—' : `${Number(v).toFixed(Number(v) >= 10 ? 2 : 3)} s`;
  const areaDist = currentPlace()?.distance_m;
  const lines = [energyLine, pfLine, targetLine];
  // time of flight over the target page's distance (drag-integrated when a BC is present,
  // otherwise the muzzle velocity at constant speed)
  if (info.timeToTarget_s != null) {
    lines.push(`time of flight ${secs(info.timeToTarget_s)}`
      + (areaDist > 0 ? ` over ${fmt('distance', areaDist)}` : ''));
  } else if (info.velocity_mps != null) {
    lines.push('time of flight — (needs a page distance)');
  }
  // the supersonic → transonic boundary: where and when the bullet's speed falls to Mach 1
  if (info.supersonicDistance_m != null) {
    if (info.supersonicDistance_m > 0) {
      lines.push(`s-t-s (Mach 1) ${fmt('distance', info.supersonicDistance_m)}`
        + (info.supersonicTime_s != null ? ` (${secs(info.supersonicTime_s)})` : ''));
    } else {
      lines.push('s-t-s at the muzzle (already transonic)');
    }
  } else if (info.velocity_mps != null) {
    lines.push('s-t-s — (needs G1 or G7 BC)');
  }
  if (info.spinRpm != null) lines.push(`spin ${Math.round(info.spinRpm).toLocaleString('en-US')} rpm`);
  pop.querySelector('.shot-pop-head').textContent = head || 'no shot';
  const body = pop.querySelector('.shot-pop-body');
  body.innerHTML = '';
  for (const line of lines) {
    const row = document.createElement('div');
    row.textContent = line;
    body.appendChild(row);
  }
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

function steelBindingConflict(t, dsId, shotNo, exceptImpact = null) {
  const own = (t.impacts || []).find(x => (!exceptImpact || x.n !== exceptImpact.n)
    && String(impactDatasetId(t, x)) === String(dsId) && effectiveShot(t, x) === shotNo);
  if (own) return `shot ${shotNo} already belongs to row ${own.n} — unlink it in the shot table first`;
  const owner = shotOwnersMap(dsId, t).get(shotNo);
  if (owner) return `shot ${shotNo} is already assigned to ${shotOwnerLabel(owner)} — free it there first`;
  return '';
}

function renderSteelMapping(t, ds, list, prevScroll = 0) {
  const selected = new Set((t.impacts || [])
    .filter(im => String(impactDatasetId(t, im)) === String(ds.id))
    .map(im => effectiveShot(t, im)).filter(n => n > 0));
  const ownersByOthers = shotOwnersMap(ds.id, t);
  const picked = [...selected].sort((a, b) => a - b);
  const sliceKey = `steel|${t.id}|${ds.id}`;
  const realign = state.mappingKey !== sliceKey;
  state.mappingKey = sliceKey;
  const info = document.createElement('li');
  info.className = 'map-control';
  info.style.cursor = 'default';
  info.title = `Chronograph session: ${ds.name || datasetFileName(ds) || ds.id}`;
  const lead = document.createElement('span');
  lead.textContent = `${t.label} picks shots`;
  const tail = document.createElement('span');
  tail.textContent = picked.length ? `selected: ${picked.join(', ')}` : 'none selected — click or drag shots below';
  info.append(lead, tail);
  list.appendChild(info);
  ds.shots.forEach((shot, i) => {
    const li = document.createElement('li');
    li.draggable = false;
    li.dataset.index = String(i);
    li.dataset.shot = String(shot.n);
    const on = selected.has(shot.n);
    const owner = ownersByOthers.get(shot.n);
    const blocked = !!owner && !on;
    li.classList.add('steel-shot');
    li.classList.toggle('in-range', on);
    li.classList.toggle('used-elsewhere', blocked);
    if (owner) {
      const what = blocked
        ? `Shot ${shot.n} is already assigned to ${shotOwnerLabel(owner)} — untick it there first`
        : `Shot ${shot.n} is also assigned to ${shotOwnerLabel(owner)} — untick it on one of these targets`;
      li.title = what;
    }
    const text = document.createElement('span');
    text.textContent = `${shot.n} · ${fmt('velocity', shot.velocity_mps, false)} ${unitOf('velocity').id}${shot.time ? ' · ' + fmtTime(shot.time) : ''}` + (owner ? ` · locked: ${shotOwnerLabel(owner)}` : '');
    const box = document.createElement('span');
    box.className = 'map-check';
    box.textContent = on ? '☑' : '☐';
    box.title = blocked
      ? `Already on ${shotOwnerLabel(owner)} — untick it there first`
      : `Click anywhere on this record row to ${on ? 'untick' : 'tick'} it for this plate (or drag it to the shot table)`;
    li.append(text, box);
    li.onclick = async () => {
      if (state.suppressShotClick) return;
      if (blocked) {
        setHint(`shot ${shot.n} is already assigned to ${shotOwnerLabel(owner)} — untick it there first`);
        return;
      }
      const next = new Set(selected);
      if (on) next.delete(shot.n); else next.add(shot.n);
      setSteelSelectedShots(t, ds.id, [...next]);
      // redraw the list immediately so an unticked row is available again before the save round-trip
      renderMapping();
      await save(true); renderLists(); renderResults(); draw();
      setHint(`${t.label}: shot ${shot.n} ${on ? 'removed' : 'selected'} — ${(t.impacts || []).length} selected`);
    };
    li.onmousedown = (ev) => {
      if (blocked) return;
      if (ev.button !== 0 || state.suppressShotClick) return;
      ev.preventDefault();
      const drag = { from: i, shot, li, startX: ev.clientX, startY: ev.clientY, active: false };
      const clearHints = () => {
        document.querySelectorAll('#impacts tr.drag-over, #impacts.drag-over, #shots li.drag-over')
          .forEach((e) => e.classList.remove('drag-over'));
      };
      const onMove = (mv) => {
        if (!drag.active) {
          if (Math.hypot(mv.clientX - drag.startX, mv.clientY - drag.startY) < 5) return;
          drag.active = true;
          document.body.classList.add('shot-dragging');
          showDragEnvelope(`${shot.n} · ${fmt('velocity', shot.velocity_mps, false)} ${unitOf('velocity').id}${shot.time ? ' · ' + fmtTime(shot.time) : ''}`, mv);
        }
        moveDragEnvelope(mv);
        clearHints();
        const under = document.elementFromPoint(mv.clientX, mv.clientY);
        const tr = under && under.closest('#impacts tbody tr');
        const tbl = under && under.closest('#impacts');
        const row = under && under.closest('#shots li');
        if (tr) tr.classList.add('drag-over');
        else if (tbl) tbl.classList.add('drag-over');
        else if (row && row !== li) row.classList.add('drag-over');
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
        const row = under && under.closest('#shots li');
        if (row && row !== li) {
          const to = Number(row.dataset.index);
          if (!Number.isFinite(to) || to === drag.from) return;
          const [moved] = ds.shots.splice(drag.from, 1);
          ds.shots.splice(to, 0, moved);
          ds.shots.forEach((s, n) => { s.n = n + 1; });
          await save(); renderMapping(); renderResults();
          setHint('chronograph order changed');
          return;
        }
        const shotNo = drag.shot.n;
        const tr = under && under.closest('#impacts tbody tr');
        if (tr) {
          const n = Number(tr.dataset.n);
          const im = (t.impacts || []).find(x => x.n === n);
          if (!im) return;
          if (im.datasetShot === shotNo && String(impactDatasetId(t, im)) === String(ds.id)) {
            setHint(`shot ${shotNo} is already on row ${im.n} of ${t.label}`);
            return;
          }
          const conflict = steelBindingConflict(t, ds.id, shotNo, im);
          if (conflict) { setHint(conflict); draw(); return; }
          im.dataset = ds.id;
          im.datasetShot = shotNo;
          im.time = undefined;
          im.velocity_mps = undefined;
          setHint(`shot ${shotNo} linked to row ${im.n} of ${t.label}`);
        } else if (under && under.closest('#impacts')) {
          const conflict = steelBindingConflict(t, ds.id, shotNo, null);
          if (conflict) { setHint(conflict); draw(); return; }
          t.impacts = t.impacts || [];
          t.impacts.push({ n: t.impacts.length + 1, x_mm: 0, y_mm: 0, dataset: ds.id, datasetShot: shotNo });
          setHint(`shot ${shotNo} added to ${t.label}`);
        } else {
          return;
        }
        await save(true); renderLists(); renderResults(); draw();
      };
      window.addEventListener('mousemove', onMove);
      window.addEventListener('mouseup', onUp);
    };
    list.appendChild(li);
  });
  // Scroll to the record rows selected for this plate when the plate/file changes; keep the
  // current scroll position while ticking/unticking rows on the same view.
  if (realign) {
    const row = picked.length
      ? list.querySelector(`li.steel-shot[data-shot="${picked[0]}"]`)
      : null;
    if (row) {
      const lr = list.getBoundingClientRect(), rr = row.getBoundingClientRect();
      list.scrollTop += rr.top - lr.top;
    } else {
      list.scrollTop = 0;
    }
  } else {
    list.scrollTop = prevScroll;
  }
}

function renderMapping() {
  const t = currentTarget();
  const list = el('shots');
  const prevScroll = list.scrollTop;
  list.innerHTML = '';
  const place = currentPlace();
  if (isSteelPlace(place)) {
    if (!t) { list.innerHTML = '<li class="hint">add a plate to pick its shots</li>'; fitSidebar(); return; }
    if (!datasets().length) { list.innerHTML = '<li class="hint">no chronograph imported — add shots to the plate with the + on the Steel card or above the shot table</li>'; fitSidebar(); return; }
    const ds = activeDatasetFor(t);
    if (!ds) { list.innerHTML = '<li class="hint">click a Chronograph File on the left for this plate — or add shots with the + on the Steel card or above the shot table</li>'; fitSidebar(); return; }
    renderSteelMapping(t, ds, list, prevScroll);
    fitSidebar();
    return;
  }
  const ds = activeDatasetFor(t) || (t ? null : (datasets()[0] || null));
  if (!ds) {
    list.innerHTML = datasets().length
      ? '<li class="hint">click a Chronograph File on the left to show its shots here</li>'
      : '<li class="hint">no chronograph imported</li>';
    fitSidebar();
    return;
  }
  const ownersByOthers = t ? shotOwnersMap(ds.id, t) : new Map();
  const defaultDs = t ? datasetOf(t) : null;
  const isDefaultSession = !!defaultDs && String(defaultDs.id) === String(ds.id);

  // Which slice of the default session this target takes, plus any holes explicitly linked to
  // this file (a target can read records from several chronograph files).
  const info = document.createElement('li');
  info.className = 'map-control';
  info.style.cursor = 'default';
  info.title = `Chronograph session: ${ds.name || datasetFileName(ds) || ds.id}`;
  const n = t ? (t.impacts?.length || 0) : 0;
  const first = (t && t.firstShot) || 1;
  const last = Math.min(ds.shots.length, first + Math.max(n, 1) - 1);
  const readShots = t
    ? (t.impacts || [])
      .filter(im => String(impactDatasetId(t, im)) === String(ds.id))
      .map(im => effectiveShot(t, im)).filter(v => v > 0)
    : [];
  const readSet = new Set(readShots);
  const readSorted = [...new Set(readShots)].sort((a, b) => a - b);
  const contiguous = isDefaultSession && n > 0 && readShots.length === n
    && readSorted.length === n && readSorted.every((v, k) => v === first + k);
  // the shot the list should show: the one picked for the next hole, else the last one read
  const pendingHere = state.pendingShot > 0 && String(state.pendingShotDataset || '') === String(ds.id);
  const currentShotIndex = pendingHere
    ? Math.min(ds.shots.length, state.pendingShot) - 1
    : (readSorted.length
      ? Math.min(ds.shots.length, readSorted[readSorted.length - 1]) - 1
      : (isDefaultSession ? Math.max(0, Math.min(ds.shots.length - 1, first + Math.max(n, 1) - 2)) : -1));
  // A different target or range re-aligns the list to the first shot it reads — the user should see
  // 3, 4 and 6 from the top, not only the last one. Within the same slice, marking holes only scrolls
  // far enough to keep the shot being read in sight.
  const sliceKey = `${t ? t.id : '-'}|${ds.id}|${first}|${ds.shots.length}`;
  const realign = state.mappingKey !== sliceKey;
  state.mappingKey = sliceKey;
  if (t) {
    const lead = document.createElement('span');
    lead.textContent = `${t.label} reads shots`;
    const tail = document.createElement('span');
    if (isDefaultSession) {
      const from = document.createElement('input');
      from.type = 'number'; from.min = '1'; from.max = String(ds.shots.length); from.step = '1';
      from.value = String(first);
      from.title = 'The first shot of this session the target takes';
      from.onchange = async () => {
        const v = Math.max(1, Math.min(ds.shots.length, parseInt(from.value, 10) || 1));
        const conflict = firstShotConflict(t, ds.id, v);
        if (conflict) {
          setHint(conflict);
          from.value = String(t.firstShot || 1);
          return;
        }
        t.firstShot = v;
        await save(true); renderLists(); renderMapping(); renderResults(); draw();
        setHint(`${t.label} reads shots ${v}–${Math.min(ds.shots.length, v + Math.max(n, 1) - 1)} of ${ds.shots.length}`);
      };
      if (contiguous || n === 0) {
        tail.textContent = `–${last} of ${ds.shots.length}`;
      } else {
        tail.textContent = ` of ${ds.shots.length} · holes read ${readSorted.join(', ')}`;
      }
      info.append(lead, from, tail);
    } else {
      tail.textContent = readSorted.length
        ? ` from ${ds.name || datasetFileName(ds) || 'this file'}: ${readSorted.join(', ')}`
        : ` — no holes linked to ${ds.name || datasetFileName(ds) || 'this file'} (drag a row onto a hole, or pick a shot below)`;
      info.append(lead, tail);
    }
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
    const owner = ownersByOthers.get(shot.n);
    const usedElsewhere = !!owner;
    li.classList.toggle('selected', pendingHere && state.pendingShot === shot.n);
    // rows this target's holes read from this file (implicit range or explicit link)
    li.classList.toggle('in-range', readSet.has(shot.n));
    li.classList.toggle('current', !!t && currentShotIndex >= 0 && i === currentShotIndex);
    li.classList.toggle('used-elsewhere', usedElsewhere);
    if (usedElsewhere) li.title = `Shot ${shot.n} is already assigned to ${shotOwnerLabel(owner)} — free it there first`;
    li.textContent = `${shot.n} · ${fmt('velocity', shot.velocity_mps, false)} ${unitOf('velocity').id}${shot.time ? ' · ' + fmtTime(shot.time) : ''}` + (usedElsewhere ? ` · locked: ${shotOwnerLabel(owner)}` : '');
    li.onclick = () => {
      if (state.suppressShotClick) return;
      if (usedElsewhere) {
        setHint(`shot ${shot.n} is already assigned to ${shotOwnerLabel(owner)} — free it there first`);
        return;
      }
      if (state.mode === 'impact') {
        const own = t ? (t.impacts || []).find(im => String(impactDatasetId(t, im)) === String(ds.id) && effectiveShot(t, im) === shot.n) : null;
        if (own) {
          setHint(`shot ${shot.n} already belongs to hole ${own.n} — unlink it in the shot table first`);
          return;
        }
        // marking: the next hole is bound to this shot of this file
        if (pendingHere && state.pendingShot === shot.n) {
          state.pendingShot = 0; state.pendingShotDataset = '';
        } else {
          state.pendingShot = shot.n; state.pendingShotDataset = ds.id;
        }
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
    // hole on the right links that shot to it, over another Chronograph Mappings row reorders the session.
    // Mouse events rather than the browser's drag-and-drop, which the macOS webview drops here.
    li.onmousedown = (ev) => {
      if (usedElsewhere) return;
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
          showDragEnvelope(`${shot.n} · ${fmt('velocity', shot.velocity_mps, false)} ${unitOf('velocity').id}${shot.time ? ' · ' + fmtTime(shot.time) : ''}`, mv);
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
        // one shot, one hole: a shot already read by another hole (from this file, here or on
        // another target/plate) has to be freed there first
        const other = (t.impacts || []).find(x => x.n !== im.n
          && String(impactDatasetId(t, x)) === String(ds.id) && effectiveShot(t, x) === shotNo);
        if (other) {
          setHint(`shot ${shotNo} already belongs to hole ${other.n} — unlink it in the shot table first`);
          draw();
          return;
        }
        const ownerOther = shotOwnersMap(ds.id, t).get(shotNo);
        if (ownerOther) {
          setHint(`shot ${shotNo} is already assigned to ${shotOwnerLabel(ownerOther)} — free it there first`);
          draw();
          return;
        }
        im.dataset = ds.id;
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
  // When the target/file/range changes, scroll to the first shot the target reads; otherwise
  // only nudge the list if the current shot has left the pane.
  const targetIndex = realign
    ? (readSorted.length
      ? Math.min(ds.shots.length, readSorted[0]) - 1
      : (isDefaultSession ? Math.max(0, Math.min(ds.shots.length - 1, first - 1)) : 0))
    : currentShotIndex;
  const row = targetIndex >= 0 ? list.querySelector(`li[data-index="${targetIndex}"]`) : null;
  if (row) {
    if (realign) {
      const lr = list.getBoundingClientRect(), rr = row.getBoundingClientRect();
      list.scrollTop += rr.top - lr.top; // the target's first selected shot at the top of the list
    } else {
      row.scrollIntoView({ block: 'nearest' }); // only when it has left the pane
    }
  } else if (realign) {
    list.scrollTop = 0;
  }
}

// ---------- canvas: view, drawing ----------

async function loadImage() {
  const place = currentPlace();
  state.image = null;
  if (!place) return;
  let src = '';
  if (isSteelPlace(place)) {
    const plate = currentTarget();
    if (!plate?.visual) return;
    src = `/media/${encodeURIComponent(state.dir)}/` + plate.visual.split('/').map(encodeURIComponent).join('/') + `?t=${Date.now()}`;
  } else {
    if (!place.photo) return;
    src = `/media/${encodeURIComponent(state.dir)}/${place.photo}?t=${Date.now()}`;
  }
  const img = new Image();
  img.src = src;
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
  const steel = isSteelPlace(place);
  const toolbar = document.querySelector('.stage .toolbar');
  if (toolbar) toolbar.style.display = steel ? 'none' : '';
  const img = state.image;
  const empty = el('empty');
  if (steel) {
    const plates = place.targets?.length || 0;
    let shots = 0, hits = 0;
    for (const t of place.targets || []) {
      for (const im of t.impacts || []) {
        if (im.ignored) continue;
        shots++;
        if (im.hit) hits++;
      }
    }
    canvas.style.display = img ? '' : 'none';
    empty.style.display = img ? 'none' : 'grid';
    if (img) {
      canvasSize();
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      const v = state.view;
      ctx.drawImage(img, v.ox, v.oy, img.naturalWidth * v.scale, img.naturalHeight * v.scale);
      return;
    }
    let msg = `Steel target · ${place.label || place.distance_m + ' m'}`
      + (plates ? ` · ${plates} plate${plates === 1 ? '' : 's'} · ${hits}/${shots} hits`
        : ' — add a plate with + next to Plates');
    msg += currentTarget()?.visual ? ' — the visual picture could not be read' : ' — add a visual photo for this plate in the Steel card';
    empty.textContent = msg;
    canvasSize();
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    return;
  }
  canvas.style.display = '';
  // the message says what is wrong and what fixes it: no page, no photo, or a photo that is gone
  empty.style.display = img ? 'none' : 'grid';
  if (!img) {
    empty.textContent = !place
      ? 'No Target Page yet — add one, then choose its photo.'
      : place.photo
        ? `The photo this Target Page names (${place.photo.split('/').pop()}) is not in source_artefacts/ — use “Replace…” in the Target Page card.`
        : 'This Target Page has no photo yet — use “Add photo…” in the Target Page card.';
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
  drawGhost();
  drawRubberBand();
  drawCards();
  drawNumbers(); // numbers stay visible above overlay cards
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
  if (from.units) to.units = JSON.parse(JSON.stringify(from.units));
  else delete to.units;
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
    if (t.hideNumber || !t.aim || (!t.aim.x && !t.aim.y)) return;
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
    if (t.hideNumber || !t.aim || (!t.aim.x && !t.aim.y)) continue;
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
    const bound = !!state.pendingShot && shot === state.pendingShot
      && (!state.pendingShotDataset || String(state.pendingShotDataset) === String(impactDatasetId(t, im)));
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

// The rows the two overlay cards can show. Their ids are the keys stored in config.json
// (overlay.group / overlay.chrono) and in a target's logbook.json override (target.overlay).
const OVERLAY_GROUP_ROWS = [
  { id: 'holes', label: 'shots' },
  { id: 'es', label: 'ES' },
  { id: 'wh', label: 'W / H' },
  { id: 'mr', label: 'MR' },
  { id: 'poi', label: 'POI' },
  { id: 'atz', label: 'ATZ' },
  { id: 'cep', label: 'CEP' },
];
const OVERLAY_CHRONO_ROWS = [
  { id: 'shots', label: 'shots' },
  { id: 'average', label: 'average' },
  { id: 'sd', label: 'sd (n−1)' },
  { id: 'sdPop', label: 'sd (n)' },
  { id: 'spread', label: 'spread' },
  { id: 'tof', label: 'tof' },
  { id: 'supersonic', label: 's-t-s' },
  { id: 'spin', label: 'spin' },
];
// keep in step with config.go's defaultOverlayGroup/defaultOverlayChrono: the rows shown when the
// settings file does not say (the new holes/ATZ and flight rows are opt-in)
const OVERLAY_DEFAULT_IDS = {
  group: ['es', 'wh', 'mr', 'poi', 'cep'],
  chrono: ['shots', 'average', 'sd', 'sdPop', 'spread'],
};
const overlayRowDefs = (which) => which === 'group' ? OVERLAY_GROUP_ROWS : OVERLAY_CHRONO_ROWS;

// overlaySelectedIds resolves the rows one target's overlay card shows: its own override from
// logbook.json when present (an empty list is a real choice), else config.json's default.
function overlaySelectedIds(t, which) {
  if (t && t.overlay && Array.isArray(t.overlay[which])) return t.overlay[which];
  const fromCfg = state.cfg?.overlay?.[which];
  return Array.isArray(fromCfg) ? fromCfg : (OVERLAY_DEFAULT_IDS[which] || []);
}

function overlayRowsFor(which, t) {
  const chosen = new Set(overlaySelectedIds(t, which));
  return overlayRowDefs(which).filter(d => chosen.has(d.id));
}

// overlayShown says whether a target's overlay box is displayed; an older record without
// overlayShow keeps both boxes shown.
function overlayShown(t, which) {
  if (t && t.overlayShow && typeof t.overlayShow[which] === 'boolean') return t.overlayShow[which];
  return true;
}

function atzText(s) {
  const u = unitOf('atz').id;
  const pick = (axis) => u === 'moa' ? s[`atz_${axis}_moa`] : u === 'mil' ? s[`atz_${axis}_mil`]
    : u === 'in' ? s[`atz_${axis}_in`] : s[`atz_${axis}_cm`];
  const up = pick('up'), right = pick('right');
  return `${up > 0 ? 'U' : 'D'} ${Math.abs(up).toFixed(2)} · ${right > 0 ? 'R' : 'L'} ${Math.abs(right).toFixed(2)} ${u}`;
}

function groupOverlayValue(id, s) {
  switch (id) {
    case 'holes': return String(s.count);
    case 'es': return `${fmt('length', s.es_mm)} (${angleText(s.group_moa, s.group_mil)})`;
    case 'wh': return `${fmt('length', s.width_mm, false)} / ${fmt('length', s.height_mm)}`;
    case 'mr': return fmt('length', s.mr_mm);
    case 'poi': return `${fmt('length', s.poi_x_mm, false)} / ${fmt('length', s.poi_y_mm)}`;
    case 'atz': return atzText(s);
    case 'cep': return fmt('length', s.cep_mm);
  }
  return '';
}

function fmtSecs(v) {
  return v == null ? '—' : `${Number(v).toFixed(Number(v) >= 10 ? 2 : 3)} s`;
}

function shotAverage(speeds, key) {
  const vals = (speeds || []).map(s => s[key]).filter(v => v != null && Number.isFinite(Number(v)));
  return vals.length ? vals.reduce((a, b) => a + b, 0) / vals.length : null;
}

function chronoExtrasFor(dv) {
  return {
    tt: shotAverage(dv?.speeds, 'timeToTarget_s'),
    supD: shotAverage(dv?.speeds, 'supersonicDistance_m'),
    supT: shotAverage(dv?.speeds, 'supersonicTime_s'),
    rpm: shotAverage(dv?.speeds, 'spinRpm'),
  };
}

function chronoOverlayValue(id, ss, extras) {
  switch (id) {
    case 'shots': return String(ss.count);
    case 'average': return ss.average_mps ? fmt('velocity', ss.average_mps) : '—';
    case 'sd': return ss.sd_mps ? fmt('velocity', ss.sd_mps) : '—';
    case 'sdPop': return ss.sd_population_mps ? fmt('velocity', ss.sd_population_mps) : '—';
    case 'spread': return ss.spread_mps ? fmt('velocity', ss.spread_mps) : '—';
    case 'tof': return extras.tt != null ? fmtSecs(extras.tt) : '—';
    case 'supersonic': return extras.supD != null
      ? `${fmt('distance', extras.supD)}${extras.supT != null ? ` (${fmtSecs(extras.supT)})` : ''}` : '—';
    case 'spin': return extras.rpm != null ? `${Math.round(extras.rpm).toLocaleString('en-US')} rpm` : '—';
  }
  return '';
}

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
  if (!t || !img || !overlayShown(t, which)) return null;
  const panel = panelOf(t, which);
  const p = toScreen({ x: (panel.x || 0) * img.naturalWidth, y: (panel.y || 0) * img.naturalHeight });
  const w = Math.max(160, CARD_W_FRACTION * img.naturalWidth * state.view.scale);
  return { x: p.x, y: p.y, w, h: cardHeight(w, overlayRowsFor(which, t).length) };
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
  let maxLabel = 0;
  for (const [k] of rows) maxLabel = Math.max(maxLabel, ctx.measureText(k).width);
  let valueOffset = 0.30;
  if (rows.length) {
    const needed = (maxLabel + pad * 1.2) / r.w;
    if (needed > valueOffset) valueOffset = Math.min(0.62, needed);
  }
  rows.forEach(([k, v], i) => {
    const y = startY + i * step;
    ctx.fillStyle = '#8a94a0'; ctx.fillText(k, r.x + pad, y);
    ctx.fillStyle = '#dde3ea'; ctx.fillText(v, r.x + pad + valueOffset * r.w, y);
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
    drawRows(rg, overlayRowsFor('group', t).map(d => [d.label, groupOverlayValue(d.id, dv.group)]));
  }

  const rc = cardRect('chrono');
  if (rc) {
    drawBox(rc, 'Chronograph');
    const extras = chronoExtrasFor(dv);
    drawRows(rc, overlayRowsFor('chrono', t).map(d => [d.label, chronoOverlayValue(d.id, dv.session, extras)]));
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
  if (ev.button !== 0 || !state.image) return;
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
    for (const which of ['group', 'chrono']) {
      const card = cardRect(which);
      if (card && sp.x >= card.x && sp.x <= card.x + card.w && sp.y >= card.y && sp.y <= card.y + card.h) {
        state.cardDrag = { target: currentTarget(), which, dx: sp.x - card.x, dy: sp.y - card.y };
        canvas.style.cursor = 'grabbing';
        return;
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

// right-click an overlay box on the page to choose what this target's box shows
canvas.addEventListener('contextmenu', (ev) => {
  if (!state.image) return;
  const r = canvas.getBoundingClientRect();
  const sp = { x: ev.clientX - r.left, y: ev.clientY - r.top };
  for (const which of ['group', 'chrono']) {
    const card = cardRect(which);
    if (card && sp.x >= card.x && sp.x <= card.x + card.w && sp.y >= card.y && sp.y <= card.y + card.h) {
      ev.preventDefault();
      openOverlayChooser(which);
      return;
    }
  }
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
    const dsId = String((state.pendingShot ? state.pendingShotDataset : '') || t.dataset || '');
    const shotNo = state.pendingShot || (t.firstShot ? t.firstShot + n - 1 : 0);
    if (dsId && shotNo > 0) {
      const own = (t.impacts || []).find(im => String(impactDatasetId(t, im)) === dsId && effectiveShot(t, im) === shotNo);
      if (own) {
        setHint(`shot ${shotNo} already belongs to hole ${own.n} — unlink it in the shot table first`);
        state.pendingShot = 0; state.pendingShotDataset = '';
        renderMapping(); draw();
        return;
      }
      const owner = shotOwnersMap(dsId, t).get(shotNo);
      if (owner) {
        setHint(`shot ${shotNo} is already assigned to ${shotOwnerLabel(owner)} — free it there first`);
        state.pendingShot = 0; state.pendingShotDataset = '';
        renderMapping(); draw();
        return;
      }
    }
    t.impacts = t.impacts || [];
    const impact = {
      n,
      x_mm: (p.x - t.aim.x) / place.pxPerMm,
      y_mm: -(p.y - t.aim.y) / place.pxPerMm,
    };
    if (dsId) impact.dataset = dsId;
    if (state.pendingShot) {
      impact.dataset = state.pendingShotDataset || dsId;
      impact.datasetShot = state.pendingShot;
      state.pendingShot = 0;
      state.pendingShotDataset = '';
    }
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

// exportOverlay is Tools ▸ Export ▸ Overlay: it writes the selected target's overlay PNG into the
// entry's output_artefacts/ folder and records the picture under Photos with an export badge.
async function exportOverlay() {
  const place = currentPlace(), t = currentTarget();
  if (!state.dir || !place || !t) {
    await showMessage('Export overlay', 'Select a Target Page and one of its Targets on Page or Plates first.');
    return;
  }
  if (isSteelPlace(place)) {
    await showMessage('Export overlay', 'Steel targets have no overlay picture to export.');
    return;
  }
  if (!t.aim || (!t.aim.x && !t.aim.y)) {
    await showMessage('Export overlay', `Set the point of aim on ${t.label} first.`);
    return;
  }
  if (!t.impacts || t.impacts.length === 0) {
    await showMessage('Export overlay', `Mark the holes on ${t.label} first.`);
    return;
  }
  if (!place.pxPerMm) {
    await showMessage('Export overlay', 'Set the reference scale on this page first.');
    return;
  }
  try {
    const res = await api('/api/export/' + encodeURIComponent(state.dir), {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ place: place.id, target: t.id, card: true }),
    });
    state.doc = res.document; state.derived = res.derived || {};
    renderLists(); renderResults();
    setHint('saved ' + res.files.join(', '));
  } catch (err) {
    await showMessage('Export overlay', 'Could not export the overlay:\n' + (err.message || err));
  }
}

// Rotate the page's photograph 90° left; the server turns the stored points with the picture.
el('btn-rotate-left').onclick = async () => {
  const place = currentPlace(), label = place?.label || 'page';
  if (!state.dir || !place || !place.photo) { setHint('pick a target with a photo first'); return; }
  try {
    const res = await api('/api/place-rotate/' + encodeURIComponent(state.dir), {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ place: place.id, direction: 'left' }),
    });
    state.doc = res.document; state.derived = res.derived || {};
    await loadImage(); fitView(); draw(); renderLists(); renderResults();
    setHint(`rotated ${label} 90° left`);
  } catch (e) { setHint('could not rotate the photo: ' + e.message); }
};

// the wheel tick box is a preference: its default lives in config.json (Behaviour ▸ Wheel zoom by
// default), and ticking it here updates config.json — never logbook.json.
el('zoom-enable').onchange = async () => {
  if (!state.cfg) return;
  state.cfg.wheelZoom = el('zoom-enable').checked;
  try {
    const res = await api('/api/config', { method: 'PUT', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(state.cfg) });
    if (res.config) state.cfg = res.config;
    if (res.quantities) state.quantities = res.quantities;
  } catch (e) { setHint('could not save the wheel-zoom setting: ' + e.message); }
};

el('zoom-in').onclick = () => zoomAt(canvas.width / 2, canvas.height / 2, state.cfg.zoomStep || 1.15);
el('zoom-out').onclick = () => zoomAt(canvas.width / 2, canvas.height / 2, 1 / (state.cfg.zoomStep || 1.15));
el('zoom-fit').onclick = () => { fitView(); draw(); };

// The first shot of the session this target takes: the one after whatever the page's targets
// already read, so target 1 takes 1–5, target 2 takes 6–10, from one session.
function nextShot(datasetId) {
  let end = 0;
  const want = String(datasetId || '');
  if (!want) return 1;
  for (const place of state.doc?.entry?.shotPlaces || []) {
    for (const t of place.targets || []) {
      for (const im of t.impacts || []) {
        if (String(impactDatasetId(t, im)) !== want) continue;
        const n = effectiveShot(t, im);
        if (n > end) end = n;
      }
      if (String(t.dataset || '') === want && t.firstShot) {
        end = Math.max(end, t.firstShot + Math.max(t.impacts?.length || 0, 1) - 1);
      }
    }
  }
  return end + 1;
}

function newTarget(place) {
  const steel = isSteelPlace(place);
  const ds = steel ? null : (datasets()[0] || null);
  const t = {
    id: newId('T'),
    label: steel ? `Plate ${(place.targets?.length || 0) + 1}` : `Target ${(place.targets?.length || 0) + 1}`,
    aim: { x: 0, y: 0 }, gun: { name: '' }, caliber: '', bulletDiameter_mm: 0,
    impacts: [], dataset: ds?.id || '', firstShot: steel ? 1 : nextShot(ds?.id || ''),
    panel: { x: 0.62, y: 0.06, scale: 1 },
  };
  place.targets = place.targets || [];
  place.targets.push(t);
  return t;
}

// askTargetDistance asks for the new page's distance in metres, re-asking after an error instead
// of silently closing when the text is not a positive number.
async function askTargetDistance(kind) {
  let value = '100';
  for (;;) {
    const input = await askText('Target distance',
      kind === 'steel' ? 'Metres from the firing point to the steel plate' : 'Metres from the firing point to the paper',
      value, 'Create');
    if (input == null) return null;
    const raw = String(input).trim();
    const dist = Number(raw);
    if (raw !== '' && Number.isFinite(dist) && dist > 0) return dist;
    await showMessage('Invalid distance',
      `${raw ? `"${raw}"` : 'A blank value'} is not a positive number. Enter the distance in metres, for example 100.`);
    value = raw || '100';
  }
}

// askTargetLabel asks for the new target page's name after the distance and before the photo
// picker. The default is <target number> - <distance> - <free comment>, with the comment to be
// typed after the final dash; an unchanged trailing dash is trimmed.
async function askTargetLabel(kind, dist, number) {
  const def = `${number} - ${dist} m - `;
  for (;;) {
    const input = await askText(kind === 'steel' ? 'Target label' : 'Target page label',
      kind === 'steel'
        ? 'Name this target: <target number> - <distance> - <free comment>'
        : 'Name this target page: <target number> - <distance> - <free comment>',
      def, 'Continue');
    if (input == null) return null;
    const raw = String(input).trim();
    const label = raw.replace(/\s*-\s*$/, '').trim();
    if (label) return label;
    await showMessage('Invalid label', 'Give this target a label, for example 1 - 100 m - practice.');
  }
}

el('btn-add-place').onclick = async () => {
  if (!state.doc) {
    await showMessage('No entry yet', 'Add an entry first (use the + next to Entry), then add a Target Page.');
    return;
  }
  const kind = await askPageKind();
  if (!kind) return;
  const dist = await askTargetDistance(kind);
  if (dist == null) return;
  const number = (state.doc.entry.shotPlaces?.length || 0) + 1;
  const label = await askTargetLabel(kind, dist, number);
  if (label == null) return;
  const place = {
    id: newId('P'),
    label, distance_m: dist, kind, photo: '', photoOriginalName: '',
    reference: {}, pxPerMm: 0, targets: [],
  };
  state.doc.entry.shotPlaces = state.doc.entry.shotPlaces || [];
  state.doc.entry.shotPlaces.push(place);
  state.placeId = place.id; state.targetId = null;
  // a steel target starts with its first plate ready; paper opens its photo picker below
  if (kind === 'steel') {
    const plate = newTarget(place);
    state.targetId = plate.id;
  }
  await save(); renderLists(); renderResults(); draw();
  // paper starts with its photo; steel's visual is optional per plate in the Steel card
  if (kind === 'paper') {
    await pickPagePhoto(place);
  } else if (hintsEnabled()) {
    setHint('target created — select the rifle in the right Load card and define its load (or use copy from…)');
  }
};

el('btn-add-target').onclick = async () => {
  if (!state.doc) {
    await showMessage('No entry yet', 'Add an entry first (use the + next to Entry), then add a Target Page.');
    return;
  }
  const place = currentPlace();
  if (!place) {
    await showMessage('No target page yet', 'Add a Target Page first (use the + next to Target Page), then add a Target on Page or Plate.');
    return;
  }
  const t = newTarget(place);
  state.targetId = t.id;
  await save();
  if (isSteelPlace(place)) { await loadImage(); fitView(); }
  renderLists(); draw(); renderResults();
  if (hintsEnabled()) setHint(`${t.label} added — define its load on the right Load card, or use copy from…`);
};



el('chrono-file').onchange = async (ev) => {
  const files = [...(ev.target.files || [])];
  ev.target.value = '';
  if (!files.length || !state.dir) return;
  await importChronoBrowserFiles(files);
};

// the environmental log upload in a browser/devserver: the window uses PickFile('kestrel') instead
el('kestrel-file').onchange = async (ev) => {
  const f = ev.target.files?.[0];
  ev.target.value = '';
  if (!f || !state.dir) return;
  const meta = state.weatherPendingMeta || null;
  state.weatherPendingMeta = null;
  const device = meta?.device || state.weatherDevice;
  const fd = new FormData();
  fd.append('file', f);
  fd.append('device', device);
  try {
    const res = await api('/api/kestrel/' + encodeURIComponent(state.dir), { method: 'POST', body: fd });
    await afterWeatherImport(res, meta);
  } catch (err) { setHint('could not import the environmental log: ' + err.message); }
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

// the browser's fallback for a steel target's visualization picture
el('steel-visual-file').onchange = async (ev) => {
  const f = ev.target.files[0];
  const allTargets = (state.doc?.entry?.shotPlaces || []).flatMap(p => p.targets || []);
  const t = allTargets.find(x => x.id === state.awaitingVisual) || currentTarget();
  ev.target.value = '';
  state.awaitingVisual = null;
  if (!f || !t) return;
  try {
    const fd = new FormData(); fd.append('file', f);
    const res = await api(`/api/steel-visual/${encodeURIComponent(state.dir)}?target=${encodeURIComponent(t.id)}`,
      { method: 'POST', body: fd });
    t.visual = res.visual;
    await save(); await loadImage(); fitView(); draw(); renderLists(); renderResults();
    setHint('visual added to ' + t.label);
  } catch (err) { setHint('could not add the visual: ' + err.message); }
};

// Tools ▸ Open ▸ ChamberSim / GRT / GMP / QuickLoad: open the selected target's load file in that program,
// or launch the program when no load file is set.
async function openLoadInProgram(role) {
  const L = currentTarget()?.load;
  const label = ({ grt: 'GRT', gmp: 'GMP', quickload: 'QuickLoad', chambersim: 'ChamberSim' })[role] || role;
  // .slload belongs to ShootersLog; just launch the external program when that is the current load
  const path = L?.path && !/\.slload$/i.test(L.path) ? L.path : '';
  try {
    const res = await api('/api/open', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path, dir: state.dir || '', source: role }) });
    setHint(res.note || (`${label} opened` + (path ? ' — the load stays ' + path : '')));
  } catch (e) { setHint('could not open ' + label + ': ' + e.message); }
}

// Tools ▸ Import ▸ Load…: opens the same load file picker as the Load card for the selected target.
async function importLoadFromMenu() {
  const t = currentTarget();
  if (!t) { setHint('pick a target or plate first'); return; }
  await openLoadPicker(t);
}

// exportLoad saves the selected target's Load card as a reusable .slload definition: the native
// save panel in the window, or the logbook's loads/ library in the browser/devserver.
async function exportLoad(target = null) {
  const t = target || currentTarget();
  const place = currentPlace();
  if (!state.dir || !place || !t) { setHint('pick a target or plate first'); return; }
  commitFocusedField();
  try { await save(true); } catch { return; }
  const native = napi();
  if (native && typeof native.SaveLoad === 'function') {
    try {
      const path = await native.SaveLoad(state.dir, place.id, t.id);
      if (path) setHint('saved load: ' + path);
    } catch (err) { await showMessage('Save load', 'Could not save the load:\n' + (err.message || err)); }
    return;
  }
  try {
    const res = await api('/api/load/export/' + encodeURIComponent(state.dir), {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ place: place.id, target: t.id }),
    });
    setHint('saved load: ' + res.path);
  } catch (err) { await showMessage('Save load', 'Could not save the load:\n' + (err.message || err)); }
}

// openLoadSourceFile shows the target's stored load file in the platform's file manager — Finder
// (selecting the file) on macOS, File Explorer (selecting it) on Windows — or, in the browser
// development server, opens the in-page load browser at the file.
async function openLoadSourceFile(t) {
  const rel = t?.load?.path;
  if (!rel || !state.dir) return;
  const native = napi();
  if (native && typeof native.RevealLoad === 'function') {
    try { await native.RevealLoad(state.dir, rel); return; }
    catch (err) { setHint('could not show the load file: ' + (err?.message || err)); return; }
  }
  try {
    const res = await api('/api/load/path/' + encodeURIComponent(state.dir) + '?path=' + encodeURIComponent(rel));
    const full = res.path || rel;
    const cut = Math.max(full.lastIndexOf('/'), full.lastIndexOf('\\'));
    const dir = cut > 0 ? full.slice(0, cut) : full;
    const name = cut >= 0 ? full.slice(cut + 1) : full;
    el('loads').showModal();
    await browseInto(dir, name);
  } catch (err) { setHint('could not open the load file browser: ' + err.message); }
}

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

async function browseInto(path, highlight = '') {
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
  let marked = null;
  for (const f of b.files || []) {
    const li = document.createElement('li');
    const tag = f.source === 'grt' ? 'GRT · ' : f.source === 'quickload' ? 'QL · ' : f.source === 'slload' ? 'SL · ' : 'CSR · ';
    li.textContent = tag + f.name;
    li.title = f.path;
    li.onclick = () => chooseLoad(f);
    if (highlight && String(f.name).toLowerCase() === String(highlight).toLowerCase()) {
      li.classList.add('selected');
      marked = li;
    }
    list.appendChild(li);
  }
  if (marked) marked.scrollIntoView({ block: 'center' });
  if (!(b.dirs || []).length && !(b.files || []).length) {
    list.innerHTML += '<li class="hint">nothing here</li>';
  }
}

async function chooseLoad(f) {
  const t = currentTarget();
  if (!t) { setHint('pick a target first'); return; }
  try {
    // If a rifle is linked, check the file's cartridge first so a different cartridge can be
    // handled before copying the file: keep the rifle (cancel), unlink the rifle, or switch to a
    // rifle profile matching the file.
    const linked = t.gun?.id ? rifleBy(t.gun.id) : null;
    let loadRifleAction = null;
    let matchedRifle = null;
    if (linked) {
      let preview = null;
      try {
        preview = await api('/api/load/read', { method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ path: f.path }) });
      } catch { preview = null; }
      if (preview?.caliber && linked.caliber && caliberKey(preview.caliber) !== caliberKey(linked.caliber)) {
        matchedRifle = matchingRifleForLoad(preview.caliber, preview.gunName);
        const choice = await askLoadRifleConflict(canonicalCaliberName(preview.caliber), linked, preview.gunName, matchedRifle);
        if (choice.action === 'keep') {
          setHint(`load import cancelled — kept rifle ${linked.name || ''}`);
          return;
        }
        loadRifleAction = choice.action;
        if (choice.rifle) matchedRifle = choice.rifle;
      }
    }
    // the program copies the chosen file into the entry first (loads/<page>/<target>/<file>) and
    // reads the local copy, so the original version stays with the record
    const info = await api('/api/load/import/' + encodeURIComponent(state.dir), { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: f.path, place: currentPlace()?.id || '', target: t.id }) });
    if (info.source === 'slload' && info.load) {
      // our own definition carries the complete Load card, so replace the target's load wholesale
      const loaded = JSON.parse(JSON.stringify(info.load));
      loaded.source = 'slload';
      loaded.path = info.path;
      if (info.title) loaded.title = info.title;
      t.load = loaded;
    } else {
      t.load = t.load || {};
      t.load.source = info.source;
      t.load.path = info.path;
      if (info.title) t.load.title = info.title;
      if (info.powder) {
        // the propellant block snapshot (bulk density pcd, material density pc, Qex, burn model)
        t.load.powder = info.powder;
        if (info.powder.mname) t.load.powderMake = info.powder.mname;
        if (info.powder.pname) t.load.powderModel = info.powder.pname;
        delete t.load.propellant;
      } else if (info.propellant) {
        t.load.propellant = info.propellant;
        delete t.load.powderMake;
        delete t.load.powderModel;
        delete t.load.powder;
      } else {
        delete t.load.powder;
      }
      // what else a ChamberSim/GRT load file tells us: coefficients, bullet length and the rest
      // that travels with the record even when the card does not show it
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
    }
    if (info.caliber) t.caliber = canonicalCaliberName(info.caliber);
    if (loadRifleAction === 'switch' && matchedRifle) {
      t.gun = { id: matchedRifle.id, name: matchedRifle.name || '' };
      // barrel length/twist come from the file when it carries them; otherwise the switched rifle
      if (matchedRifle.barrelLength_mm != null && t.load.barrelLength_mm == null) t.load.barrelLength_mm = matchedRifle.barrelLength_mm;
      if (matchedRifle.twistRate_mm != null && t.load.twistLength_mm == null) t.load.twistLength_mm = matchedRifle.twistRate_mm;
    } else if (loadRifleAction === 'unlink') {
      t.gun = { name: info.gunName || info.rifle?.name || '' };
    } else if (info.gunName || info.rifle?.name) {
      if (t.gun?.id) {
        // same cartridge: keep the target's linked rifle — a load fits more than one rifle
      } else if (info.gunId && rifleBy(info.gunId)) {
        const r = rifleBy(info.gunId);
        const sameCaliber = !info.caliber || !r.caliber || caliberKey(info.caliber) === caliberKey(r.caliber);
        t.gun = sameCaliber ? { id: r.id, name: r.name || info.gunName || '' }
          : { name: info.gunName || info.rifle?.name || '' };
      } else {
        t.gun = { name: info.gunName || info.rifle?.name || '' };
      }
    }
    if (info.source === 'slload') {
      const activeRifle = (loadRifleAction === 'switch' && matchedRifle) ? matchedRifle
        : (t.gun?.id ? rifleBy(t.gun.id) : null);
      const rInfo = activeRifle || info.rifle || null;
      if (rInfo) {
        const bl = rInfo.barrelLength_mm;
        const tw = rInfo.twistRate_mm != null ? rInfo.twistRate_mm : rInfo.twistLength_mm;
        if (bl != null) t.load.barrelLength_mm = bl; else delete t.load.barrelLength_mm;
        if (tw != null) t.load.twistLength_mm = tw; else delete t.load.twistLength_mm;
      }
    } else if (info.rifle) {
      if (t.load.barrelLength_mm == null && info.rifle.barrelLength_mm != null) t.load.barrelLength_mm = info.rifle.barrelLength_mm;
      if (t.load.twistLength_mm == null && info.rifle.twistLength_mm != null) t.load.twistLength_mm = info.rifle.twistLength_mm;
    }
    if (info.bulletDiameter_mm) t.bulletDiameter_mm = info.bulletDiameter_mm;
    else if (loadRifleAction === 'switch' && matchedRifle && Number(matchedRifle.bulletDiameter_mm) > 0) {
      t.bulletDiameter_mm = matchedRifle.bulletDiameter_mm;
    } else if (info.caliber) {
      const c = caliberForTarget({ caliber: info.caliber });
      const dia = c ? caliberBulletDiameterMm(c) : 0;
      if (dia > 0) t.bulletDiameter_mm = dia;
    }
    await save(true); renderResults(); renderLists();
    el('loads').close();
    setHint(`load imported: ${info.path || f.name}`);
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

// beginListDrag lets a page or target row be dragged up/down in its sidebar list. The data order
// changes live while dragging; the order is saved when the mouse is released. A click without a
// drag still selects the row (the click that follows a drag is suppressed).
function beginListDrag(ev, kind, id) {
  if (ev.button !== 0) return;
  if (ev.target.closest('button, .row-delete, input')) return;
  const list = el(kind);
  const startY = ev.clientY;
  let started = false, reordered = false;
  const items = () => kind === 'places' ? state.doc?.entry?.shotPlaces : currentPlace()?.targets;
  const onMove = (moveEv) => {
    if (!started) {
      if (Math.abs(moveEv.clientY - startY) < 5) return;
      started = true;
      state.listDrag = { kind, id };
      document.body.classList.add('list-reordering');
    }
    const arr = items();
    if (!Array.isArray(arr)) return;
    const from = arr.findIndex(x => x.id === id);
    if (from < 0) return;
    const rows = [...list.querySelectorAll(':scope > li')];
    if (!rows.length) return;
    // insertion position in the current list, from the row midpoints
    let insertAt = 0;
    for (let i = 0; i < rows.length; i++) {
      const r = rows[i].getBoundingClientRect();
      if (moveEv.clientY > r.top + r.height / 2) insertAt = i + 1;
    }
    let to = insertAt > from ? insertAt - 1 : insertAt;
    to = Math.max(0, Math.min(arr.length - 1, to));
    if (to === from) return;
    const [item] = arr.splice(from, 1);
    arr.splice(to, 0, item);
    reordered = true;
    renderLists();
    const row = list.querySelector(`li[data-id="${CSS.escape(id)}"]`);
    if (row) row.classList.add('dragging');
  };
  const onUp = async () => {
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
    if (!started) return;
    document.body.classList.remove('list-reordering');
    state.listDrag = null;
    state.suppressListClickUntil = Date.now() + 250;
    if (reordered) {
      await save(true);
      renderResults();
      draw();
      setHint(`${kind === 'places' ? 'Page' : 'Target'} order saved`);
    }
    renderLists();
  };
  window.addEventListener('mousemove', onMove);
  window.addEventListener('mouseup', onUp);
}

// The sidebar's open sections share the panel height (water-filling): each list keeps its
// natural height until the available height is gone; small lists stay whole and the taller ones
// split the remainder evenly, scrolling only when their rows still do not fit. Collapsing a view
// hands its space to the others; expanding one takes space back and adds scroll bars as needed.
function fitSidebar() {
  const panel = document.querySelector('aside.panel');
  if (!panel) return;
  const folds = [...panel.querySelectorAll(':scope > details.fold')];
  if (!folds.length) return;
  const items = [];
  const scrolls = new Map();
  for (const fold of folds) {
    const list = fold.querySelector(':scope > ul, :scope > ol');
    if (!list) continue;
    scrolls.set(list, list.scrollTop);
    list.style.maxHeight = '';
    if (fold.open) items.push({ fold, list });
  }
  const cs = getComputedStyle(panel);
  const inner = panel.clientHeight - (parseFloat(cs.paddingTop) || 0) - (parseFloat(cs.paddingBottom) || 0);
  const gap = parseFloat(cs.rowGap) || parseFloat(cs.gap) || 0;
  let fixed = gap * Math.max(0, folds.length - 1);
  for (const fold of folds) {
    const summary = fold.querySelector(':scope > summary');
    if (summary) fixed += summary.getBoundingClientRect().height;
  }
  const avail = Math.max(0, inner - fixed);
  const desired = items.map((it) => ({ ...it, desired: it.list.scrollHeight }));
  const sorted = [...desired].sort((a, b) => a.desired - b.desired);
  let remaining = avail;
  for (let i = 0; i < sorted.length; i++) {
    const rest = sorted.length - i;
    if (sorted[i].desired <= remaining / rest) {
      sorted[i].height = sorted[i].desired;
      remaining -= sorted[i].desired;
    } else {
      const cap = remaining / rest;
      for (let j = i; j < sorted.length; j++) sorted[j].height = cap;
      remaining = 0;
      break;
    }
  }
  for (const it of desired) {
    const h = Number.isFinite(it.height) ? it.height : it.desired;
    it.list.style.maxHeight = h <= 0 ? '0px' : Math.max(24, Math.floor(h)) + 'px';
  }
  // clearing max-height above clamps scrollTop to 0; put each list back where it was
  for (const [list, top] of scrolls) if (top > 0) list.scrollTop = top;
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

// Rename a target: its label is what the sidebar, the title bar and the report show.
async function renamePlace(p) {
  if (!p) return;
  const v = await askText('Target name', 'Shown in the sidebar, the title bar and the report', p.label, 'Rename');
  if (v == null) return;
  p.label = v.trim();
  await save(true); renderLists(); renderResults();
  setHint(`target renamed to ${p.label || `${p.distance_m} m`}`);
}

// The title bar shows the entry's name: date · location · shooter. Right-clicking it asks for the
// three parts, shows the directory they produce, and moves the whole directory with them.
async function openRenameEntry() {
  const e = state.doc?.entry;
  if (!e) { setHint('open an entry first'); return; }
  const dateInput = el('rename-date');
  dateInput.placeholder = datePref();
  dateInput.value = fmtDate(e.date);
  el('rename-location').value = e.location?.name || '';
  el('rename-shooter').value = e.shooter || '';
  await previewRename();
  el('rename-entry').showModal();
}

function renameBody(isoDate = parseDateValue(el('rename-date').value)) {
  return JSON.stringify({
    date: isoDate || '',
    location: el('rename-location').value.trim(),
    shooter: el('rename-shooter').value.trim(),
  });
}

async function previewRename() {
  const box = el('rename-preview');
  const isoDate = parseDateValue(el('rename-date').value);
  if (!isoDate) {
    box.textContent = `date should look like ${datePref()}`;
    return;
  }
  try {
    const want = await api('/api/entry-rename/' + encodeURIComponent(state.dir) + '?preview=1', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: renameBody(isoDate),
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
  const isoDate = parseDateValue(el('rename-date').value);
  if (!isoDate) {
    setHint(`date should look like ${datePref()}`);
    await showMessage('Invalid date', `Enter the date as ${datePref()}.`);
    return;
  }
  try {
    const res = await api('/api/entry-rename/' + encodeURIComponent(state.dir), {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: renameBody(isoDate),
    });
    state.dir = res.dir;
    await loadEntries();
    await loadEntry(res.dir);
    setHint('entry renamed to ' + res.dir);
  } catch (err) { setHint('could not rename: ' + err.message); }
});

el('entry-label').oncontextmenu = (ev) => { ev.preventDefault(); openRenameEntry(); };
el('entry-label').title = ENTRY_TITLE;
el('page-label').oncontextmenu = (ev) => { ev.preventDefault(); renamePlace(currentPlace()); };

// applyEntryCardHeading keeps the Entry card heading as "Entry" while open, and shows the entry's
// name from the left sidebar (date · location · shooter) when the card is collapsed.
function applyEntryCardHeading(box = el('card-entry'), e = state.doc?.entry) {
  if (!box) return;
  const h = box.querySelector('h3');
  if (!h) return;
  h.textContent = e && box.classList.contains('collapsed')
    ? `Entry: ${fmtDate(e.date)} · ${e.location?.name || ''} · ${e.shooter || ''}`
    : 'Entry';
}

// the day itself: event, shooter, date, place
function renderEntry() {
  const e = state.doc?.entry;
  const box = el('card-entry');
  if (!e) { box.innerHTML = '<h3>Entry</h3>'; applyEntryCardHeading(box); return; }
  box.innerHTML = '<h3>Entry</h3>';
  applyEntryCardHeading(box, e);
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

  {
    const dt = document.createElement('dt'); dt.textContent = 'date';
    const dd = document.createElement('dd');
    const inp = document.createElement('input'); inp.type = 'text'; inp.style.width = '100%';
    inp.value = fmtDate(e.date);
    inp.onchange = async () => {
      const iso = parseDateValue(inp.value);
      if (!iso) { setHint(`date should look like ${datePref()}`); inp.value = fmtDate(e.date); return; }
      e.date = iso; await maybeRename(); await save(true); inp.value = fmtDate(e.date); updateEntryLabel();
    };
    dd.appendChild(inp); dl.append(dt, dd);
  }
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
  mapLink.onclick = async (ev) => {
    ev.preventDefault();
    const url = mapsURL(e.location);
    if (!url) { setHint('add a latitude and longitude, or a location, first'); return; }
    if (await openExternal(url)) setHint('opened ' + url);
  };
  dtl.appendChild(mapLink);
  const ddl = document.createElement('dd');
  ddl.className = 'pair';
  let altitudeInput = null;
  // lookupElevation sources the height above sea level from the coordinates through the server's
  // elevation lookup (Open-Meteo); called by the altitude lookup button and automatically when
  // both coordinates are entered while altitude is still blank.
  async function lookupElevation(auto = false) {
    const alat = e.location?.latitude, alon = e.location?.longitude;
    if (typeof alat !== 'number' || typeof alon !== 'number' || !Number.isFinite(alat) || !Number.isFinite(alon)) {
      if (!auto) setHint('enter a latitude and longitude first');
      return;
    }
    try {
      const res = await api(`/api/elevation?lat=${encodeURIComponent(alat)}&lon=${encodeURIComponent(alon)}`);
      if (res.elevation_m == null || !Number.isFinite(Number(res.elevation_m))) throw new Error('no elevation returned');
      e.location = e.location || {};
      e.location.altitude_m = Number(res.elevation_m);
      const u = unitOf('altitude');
      if (altitudeInput) altitudeInput.value = trim(e.location.altitude_m * u.factor + (u.offset || 0), u.decimals);
      await save(true);
      setHint(`altitude ${fmt('altitude', e.location.altitude_m)} for ${alat}, ${alon}`);
    } catch (err) {
      setHint('could not look up elevation: ' + (err?.message || err));
    }
  }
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
      mapLink.title = (typeof e.location.latitude === 'number' && typeof e.location.longitude === 'number')
        ? `Open ${e.location.latitude}, ${e.location.longitude} in Google Maps`
        : 'Add a latitude and longitude (or a location), then open it in Google Maps';
      if (e.location.altitude_m == null
        && typeof e.location.latitude === 'number' && typeof e.location.longitude === 'number') {
        await lookupElevation(true);
      }
    };
    return inp;
  };
  ddl.append(coord('latitude', lat, v => { e.location.latitude = v; }),
             coord('longitude', lon, v => { e.location.longitude = v; }));
  dl.append(dtl, ddl);

  // altitude above sea level: stored in metres in location.altitude_m; the unit picker changes
  // only how this entry shows it. lookup fills it from the coordinates.
  {
    const dt = document.createElement('dt'); dt.textContent = 'altitude';
    const dd = document.createElement('dd'); dd.className = 'pair';
    const u = unitOf('altitude');
    const inp = document.createElement('input');
    inp.type = 'number'; inp.step = 'any'; inp.placeholder = 'altitude';
    inp.title = 'Height above sea level';
    const base = e.location?.altitude_m;
    inp.value = base == null ? '' : trim(base * u.factor + (u.offset || 0), u.decimals);
    inp.onchange = async () => {
      const v = parseFloat(inp.value);
      e.location = e.location || {};
      if (Number.isNaN(v)) delete e.location.altitude_m;
      else e.location.altitude_m = (v - (u.offset || 0)) / u.factor;
      await save(true);
    };
    altitudeInput = inp;
    const sel = document.createElement('select');
    sel.title = 'Show and enter height above sea level in metres or feet';
    for (const c of quantityById('altitude').choices) {
      const o = document.createElement('option');
      o.value = c.id; o.textContent = c.id;
      if (c.id === u.id) o.selected = true;
      sel.appendChild(o);
    }
    sel.onchange = async () => {
      state.doc.units = state.doc.units || {};
      state.doc.units.altitude = sel.value;
      const res = await api('/api/entry/' + encodeURIComponent(state.dir), {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(state.doc),
      });
      state.derived = res.derived || {};
      state.entryUnits = res.units || {};
      state.quantities = res.quantities || state.quantities;
      renderResults(); draw();
      setHint(`this entry now shows altitude in ${sel.value}`);
    };
    const look = document.createElement('button');
    look.type = 'button'; look.className = 'mini'; look.textContent = 'lookup';
    look.title = 'Look up height above sea level for the latitude and longitude';
    look.onclick = () => lookupElevation(false);
    dd.append(inp, sel, look);
    dl.append(dt, dd);
  }

  const dt = document.createElement('dt'); dt.textContent = 'note';
  const dd = document.createElement('dd');
  const ta = document.createElement('textarea');
  ta.rows = 3; ta.style.width = '100%'; ta.value = e.note || '';
  ta.onchange = async () => { e.note = ta.value; await save(true); };
  dd.appendChild(ta);
  dl.append(dt, dd);
  box.appendChild(dl);
}

// the picture viewer: a target's photograph, a plate's visual picture, or a picture from photos/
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
  if (!p) { box.innerHTML = '<h3>Target Page</h3><p class="hint">no target page selected</p>'; return; }
  const steel = isSteelPlace(p);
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
  if (steel) {
    const dt = document.createElement('dt'); dt.textContent = 'kind';
    const dd = document.createElement('dd'); dd.textContent = 'steel / plate';
    dl.append(dt, dd);
  } else {
    unitRow('reference', 'length', p.reference?.length_mm, (v) => {
      p.reference = p.reference || { from: { x: 0, y: 0 }, to: { x: 0, y: 0 } };
      p.reference.length_mm = v;
    });

    const dt = document.createElement('dt'); dt.textContent = 'scale';
    const dd = document.createElement('dd');
    dd.textContent = p.pxPerMm ? `${p.pxPerMm.toFixed(3)} px/mm` : 'not set';
    dl.append(dt, dd);
  }

  const dt2 = document.createElement('dt'); dt2.textContent = steel ? 'plates' : 'targets on page';
  const dd2 = document.createElement('dd');
  dd2.textContent = String(p.targets?.length || 0);
  dl.append(dt2, dd2);

  if (!steel) {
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
  }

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

// unitForTarget is the unit a target's load field is shown in: the target's own choice for that
// field if it has one (a deviation kept in the logbook for that target), else the entry's or
// config.json's default. So one field's unit does not drag another field of the same quantity with
// it, and one target's calibre can be millimetres while another's is inches.
function unitForTarget(t, quantity, field = quantity) {
  const own = t && t.units
    ? (t.units[field] || (quantity === 'length' && field !== quantity ? t.units[quantity] : ''))
    : '';
  if (own) {
    const choice = (quantityById(quantity).choices || []).find((c) => c.id === own);
    if (choice) return choice;
  }
  return unitOf(quantity);
}

// migrateTargetUnits moves an old shared `length` override onto each length field that used to
// share it, so from here on changing one field's unit changes only that field.
const LENGTH_FIELDS = ['shoulder', 'neckTension', 'bulletLength'];
function migrateTargetUnits(t) {
  if (!t || !t.units) return;
  if (t.units.length) {
    for (const f of LENGTH_FIELDS) if (!t.units[f]) t.units[f] = t.units.length;
    delete t.units.length;
  }
}

// tangentOgiveVolumeMm3 is the volume (mm³) of the first depth mm of a tangent ogive whose
// base radius is R and whole nose length is nose. It is the same profile ChamberSim uses in its
// physical model (nose volume ≈ 0.54 · its cylinder), minus any meplat.
function tangentOgiveVolumeMm3(depth, R, nose) {
  if (!(depth > 0 && R > 0 && nose > 0)) return 0;
  const s = Math.min(depth, nose);
  const rho = (R * R + nose * nose) / (2 * R);
  const x = Math.max(-1, Math.min(1, s / rho));
  const root = Math.sqrt(Math.max(rho * rho - s * s, 0));
  const integral = (rho * rho + (R - rho) * (R - rho)) * s - s * s * s / 3
    + 2 * (R - rho) * (0.5 * s * root + 0.5 * rho * rho * Math.asin(x));
  return Math.PI * integral;
}

// fallbackCaseLength and fallbackBulletLength let a target borrow geometry from another target in
// the same entry: case length is a property of the cartridge/brass (same caliber), and bullet length
// can be borrowed from the same bullet make/model/mass. The tooltip names the source target.
function sameCaliber(a, b) {
  const ca = String(a?.caliber || '').trim().toLowerCase();
  const cb = String(b?.caliber || '').trim().toLowerCase();
  return !!ca && ca === cb;
}

function otherTargetsFirstSamePage(t) {
  const out = [];
  const seen = new Set([t?.id]);
  const place = currentPlace();
  for (const x of place?.targets || []) if (!seen.has(x.id)) { out.push(x); seen.add(x.id); }
  for (const p of state.doc?.entry?.shotPlaces || []) {
    for (const x of p.targets || []) if (!seen.has(x.id)) { out.push(x); seen.add(x.id); }
  }
  return out;
}

// sameBrass requires the same brass make and a matching case volume: different brass brands (or
// internal dimensions) must not lend each other case geometry.
function sameBrass(a, b) {
  const la = a?.load || {}, lb = b?.load || {};
  const norm = (x) => String(x || '').trim().toLowerCase();
  const ma = norm(la.brassMake), mb = norm(lb.brassMake);
  if (!ma || ma !== mb) return false;
  const va = Number(la.caseVolume_ml), vb = Number(lb.caseVolume_ml);
  if (!(va > 0) || !(vb > 0)) return false;
  const tol = Math.max(0.05, Math.max(va, vb) * 0.01); // 1 % (or 0.05 mL) for rounded entries
  return Math.abs(va - vb) <= tol;
}

// sameBullet requires the same bullet make, model and weight; if both targets carry a bullet
// length, the lengths must agree too (one missing is what the borrow fills in).
function sameBullet(a, b) {
  const la = a?.load || {}, lb = b?.load || {};
  const norm = (x) => String(x || '').trim().toLowerCase();
  const makeA = norm(la.bulletMake), makeB = norm(lb.bulletMake);
  const modelA = norm(la.bulletModel), modelB = norm(lb.bulletModel);
  if (!makeA || makeA !== makeB) return false;
  if (!modelA || modelA !== modelB) return false;
  const ma = Number(la.projectileMass_gr), mb = Number(lb.projectileMass_gr);
  if (!(ma > 0) || !(mb > 0) || Math.abs(ma - mb) > 0.5) return false;
  const lena = Number(la.bulletLength_mm), lenb = Number(lb.bulletLength_mm);
  if (lena > 0 && lenb > 0 && Math.abs(lena - lenb) > 0.25) return false;
  return true;
}

function fallbackCaseLength(t) {
  for (const x of otherTargetsFirstSamePage(t)) {
    if (!sameCaliber(t, x) || !sameBrass(t, x) || !sameBullet(t, x)) continue;
    const v = Number(x.load?.caseLength_mm);
    if (v > 0) return { value: v, source: x.label || 'another target' };
  }
  return { value: 0, source: '' };
}

function fallbackBulletLength(t) {
  for (const x of otherTargetsFirstSamePage(t)) {
    if (!sameCaliber(t, x) || !sameBrass(t, x) || !sameBullet(t, x)) continue;
    const v = Number(x.load?.bulletLength_mm);
    if (v > 0) return { value: v, source: x.label || 'another target' };
  }
  return { value: 0, source: '' };
}

// powderFillData computes how full the brass case is for the current load:
//   powder volume (mL) = charge_gr · 64.79891 / pcd_kg_m3
//   available volume (mL) = caseVolume_ml − bullet volume seated inside the case (mL)
//   fill % = powder volume / available volume × 100
// Seating depth is case length + bullet length − COAL (or the load file's gdepth when COAL is
// absent). The bullet volume inside the case is its boat tail / hollow base, its cylindrical
// shank and — when the ogive comparator reading (CBTO, the Load card's "ogive") lets us locate
// where the ogive starts on the bullet — any ogive that reaches down into the case. A deeply
// seated bullet therefore displaces less than a full-diameter cylinder.
function powderFillData(t, L) {
  if (!L) return null;
  const parts = powderParts(L);
  const rec = (L.powder && L.powder.pcd > 0) ? L.powder : powderLibraryRecord(parts.make, parts.model);
  const pcd = rec && rec.pcd > 0 ? Number(rec.pcd) : 0;
  const charge = Number(L.charge_gr);
  const caseMl = Number(L.caseVolume_ml);
  if (!(pcd > 0 && charge > 0 && caseMl > 0)) {
    return { missing: !(pcd > 0) ? 'pcd' : 'inputs', pcd, rec };
  }
  const powderVolMl = charge * 64.79891 / pcd;
  const diam = t && t.bulletDiameter_mm > 0 ? Number(t.bulletDiameter_mm) : 0;
  const num = (v) => (v != null && Number.isFinite(Number(v)) && Number(v) > 0 ? Number(v) : 0);
  let caseLen = num(L.caseLength_mm), caseLenFrom = '';
  if (!(caseLen > 0)) {
    const fb = fallbackCaseLength(t);
    if (fb.value > 0) { caseLen = fb.value; caseLenFrom = fb.source; }
  }
  let bulletLen = num(L.bulletLength_mm), bulletLenFrom = '';
  if (!(bulletLen > 0)) {
    const fb = fallbackBulletLength(t);
    if (fb.value > 0) { bulletLen = fb.value; bulletLenFrom = fb.source; }
  }
  const coal = num(L.coal_mm);
  const ogive = num(L.headspace_mm); // CBTO: cartridge base to comparator contact on the ogive, mm

  // how far the bullet's base sits inside the case
  let seat = 0, seatSource = '';
  if (caseLen > 0 && bulletLen > 0 && coal > 0) {
    seat = caseLen + bulletLen - coal;
    seatSource = 'case length + bullet length − COAL';
  } else if (num(L.seatingDepth_mm) > 0) {
    seat = num(L.seatingDepth_mm);
    seatSource = 'seating depth (gdepth)';
  }
  if (seat <= 0 || diam <= 0) {
    const needs = [];
    if (!(num(L.seatingDepth_mm) > 0)) {
      if (!(caseLen > 0)) needs.push('brass case length');
      if (!(bulletLen > 0)) needs.push('bullet length');
      if (!(coal > 0)) needs.push('COAL');
    }
    if (!(diam > 0)) needs.push('bullet diameter');
    if (!needs.length) needs.push('valid COAL / seating depth');
    return { missingGeometry: true, needs, caseLenFrom, bulletLenFrom, pcd, rec };
  }
  if (bulletLen > 0) seat = Math.min(seat, bulletLen);

  // where the full-diameter shank ends and the ogive begins, measured from the bullet's base
  let ogiveStart = 0, ogiveKnown = false;
  if (ogive > 0) {
    if (bulletLen > 0 && coal > 0) {
      const tipToOgive = coal - ogive; // distance from bullet tip down to the comparator contact
      if (tipToOgive > 0 && tipToOgive < bulletLen) {
        ogiveStart = bulletLen - tipToOgive;
        ogiveKnown = true;
      }
    } else if (caseLen > 0 && seat > 0) {
      const baseToOgive = ogive - (caseLen - seat);
      if (baseToOgive > 0 && baseToOgive < bulletLen) {
        ogiveStart = baseToOgive;
        ogiveKnown = true;
      }
    }
  }

  let bulletVolMl = 0;
  let geometry = false;
  let ogiveInside = 0;
  if (seat > 0 && diam > 0) {
    geometry = true;
    const R = diam / 2;
    const fullArea = Math.PI * R * R; // mm²
    const tailH = num(L.bulletTail_mm);
    const tailType = Number(L.bulletTailType || 0);
    const diaA = num(L.bulletTailDiaA_mm) || diam;
    const diaB = num(L.bulletTailDiaB_mm) || diam;
    let pos = 0, remaining = seat;
    // base: boat tail (a missing frustum) or hollow base (a cavity that adds volume)
    if ((tailType === 1 || tailType === 2) && tailH > 0 && remaining > 0) {
      const h = Math.min(remaining, tailH);
      const topD = diaB + (diaA - diaB) * (h / tailH);
      const frustum = Math.PI * h * (diaB * diaB + diaB * topD + topD * topD) / 12; // mm³
      if (tailType === 2) bulletVolMl += frustum / 1000;
      else bulletVolMl += (fullArea * h - frustum) / 1000;
      pos += h; remaining -= h;
    }
    // full-diameter shank, up to the ogive if its start is known
    let shankEnd = pos + remaining;
    if (ogiveKnown && ogiveStart >= pos) shankEnd = Math.min(shankEnd, ogiveStart);
    if (shankEnd > pos) {
      const h = shankEnd - pos;
      bulletVolMl += fullArea * h / 1000;
      pos = shankEnd; remaining -= h;
    }
    // any ogive / nose that reaches into the case
    if (remaining > 0) {
      if (ogiveKnown) {
        const noseLen = Math.max(bulletLen - Math.max(ogiveStart, pos), 0);
        if (noseLen > 0) {
          const d = Math.min(remaining, noseLen);
          bulletVolMl += tangentOgiveVolumeMm3(d, R, noseLen) / 1000;
          ogiveInside = d;
        } else {
          bulletVolMl += fullArea * remaining / 1000;
        }
      } else {
        bulletVolMl += fullArea * remaining / 1000;
      }
    }
  }
  const availableMl = caseMl - bulletVolMl;
  if (availableMl <= 0) return {
    pct: null, powderVolMl, availableMl, bulletVolMl, seat, seatSource, geometry,
    ogive, ogiveStart, ogiveKnown, ogiveInside, pcd, rec, caseMl, caseLenFrom, bulletLenFrom,
  };
  const pct = powderVolMl / availableMl * 100;
  return {
    pct, powderVolMl, availableMl, bulletVolMl, seat, seatSource, geometry,
    ogive, ogiveStart, ogiveKnown, ogiveInside, pcd, rec, caseMl, charge, caseLenFrom, bulletLenFrom,
    compressed: pct > 100,
  };
}

// syncPowderFillValue keeps the derived powder fill percentage in load.powderFill_percent so an
// exported logbook.json keeps the value the Load card shows; it is deleted when the calculation
// cannot be made from the current inputs. Stored rounded to two decimals like the card shows.
function syncPowderFillValue(t) {
  const L = t?.load;
  if (!L) return false;
  const f = powderFillData(t, L);
  let pct = null;
  if (f && !f.missing && !f.missingGeometry && f.pct != null && Number.isFinite(f.pct)) {
    pct = Math.round(f.pct * 100) / 100;
  }
  const prev = L.powderFill_percent;
  if (pct == null) {
    if (prev === undefined) return false;
    delete L.powderFill_percent;
    return true;
  }
  if (typeof prev === 'number' && Math.abs(prev - pct) < 1e-9) return false;
  L.powderFill_percent = pct;
  return true;
}

function syncAllPowderFill() {
  let changed = false;
  for (const place of state.doc?.entry?.shotPlaces || []) {
    for (const t of place.targets || []) {
      if (syncPowderFillValue(t)) changed = true;
    }
  }
  return changed;
}

// fillVolumeChoice is the unit the powder fill's free/over amount is shown in: ml or gr (grains of
// water), defaulting to the Settings ▸ Units choice for powder fill; the dropdown's choice is
// stored on the target as units.fillVolume.
function fillVolumeChoice(t) {
  const choices = quantityById('fillVolume').choices || [];
  const own = t?.units?.fillVolume;
  const base = unitOf('fillVolume')?.id;
  const id = own === 'gr' || own === 'ml' ? own : (base === 'gr' ? 'gr' : 'ml');
  return choices.find(c => c.id === id) || { id: 'ml', factor: 1, decimals: 2 };
}

function refreshPowderFill(t = currentTarget()) {
  const cell = document.getElementById('load-fill');
  if (!cell || !t) return;
  const textEl = document.getElementById('load-fill-text') || cell;
  const unit = fillVolumeChoice(t);
  const L = t.load;
  const f = powderFillData(t, L);
  if (!f) {
    textEl.textContent = '—';
    cell.classList.remove('compressed');
    cell.title = '';
    return;
  }
  if (f.missing === 'pcd') {
    textEl.textContent = '— (pick a powder with bulk density)';
    cell.classList.remove('compressed');
    cell.title = 'Select a powder from the propellant library or load a file that carries pcd (bulk density).';
    return;
  }
  if (f.missing === 'inputs') {
    textEl.textContent = '— (needs powder charge and brass case volume)';
    cell.classList.remove('compressed');
    cell.title = 'Enter the powder charge and the brass case volume to estimate powder fill.';
    return;
  }
  if (f.missingGeometry) {
    textEl.textContent = `— (needs ${f.needs.join(', ')})`;
    cell.classList.remove('compressed');
    cell.title = `Powder fill needs ${f.needs.join(', ')}. Enter them in the Load card, or load a load file; another target with the same caliber/bullet can also supply them.`;
    return;
  }
  if (f.pct == null) {
    textEl.textContent = '— (no space for powder after the seated bullet)';
    cell.classList.add('compressed');
    cell.title = `case ${f.caseMl.toFixed(2)} mL − bullet ${f.bulletVolMl.toFixed(2)} mL = ${f.availableMl.toFixed(2)} mL`;
    return;
  }
  const freeMl = f.availableMl - f.powderVolMl;
  const compressed = f.pct > 100;
  cell.classList.toggle('compressed', compressed);
  const amount = (Math.abs(freeMl) * unit.factor).toFixed(unit.decimals);
  textEl.textContent = `${f.pct.toFixed(2)}% · ${amount} ${unit.id}${compressed ? ' (C)' : ' free'}`;
  let title = `powder ${f.powderVolMl.toFixed(2)} mL (${f.charge} gr, bulk density ${f.pcd} kg/m³) of `
    + `${f.availableMl.toFixed(2)} mL available (case ${f.caseMl.toFixed(2)} mL − bullet ${f.bulletVolMl.toFixed(2)} mL`;
  if (f.geometry) {
    title += `, seated ${f.seat.toFixed(2)} mm${f.seatSource ? ` from ${f.seatSource}` : ''}`;
    if (f.ogiveKnown) {
      title += `; ogive starts ${f.ogiveStart.toFixed(2)} mm from the bullet base (CBTO ${f.ogive.toFixed(2)} mm)`;
      title += f.ogiveInside > 0 ? `, ${f.ogiveInside.toFixed(2)} mm inside the case` : ', not reached by the case';
    } else if (f.ogive > 0) {
      title += `; ogive reading ${f.ogive.toFixed(2)} mm not used without bullet length + COAL + case length`;
    }
  } else {
    title += ', no bullet geometry — bullet volume not subtracted; enter brass case length (with bullet length and COAL) or load a load file to include it)';
  }
  if (f.caseLenFrom) title += ` · case length borrowed from ${f.caseLenFrom}`;
  if (f.bulletLenFrom) title += ` · bullet length borrowed from ${f.bulletLenFrom}`;
  cell.title = title + (f.rec && f.rec.source ? ` · ${f.rec.source}` : '');
}

// what the selected target was shot with
function renderLoad() {
  const t = currentTarget();
  const box = el('card-load');
  if (!t) { box.innerHTML = '<h3>Load</h3><p class="hint">no target on page selected</p>'; return; }
  t.load = t.load || { source: 'manual' };
  const L = t.load;
  box.innerHTML = '';
  const heading = document.createElement('h3');
  heading.append(document.createTextNode('Load · ' + t.label));
  // The rifle and load usually repeat across targets and across targets/pages of the same day:
  // copy them (and the target's unit overrides) instead of typing them again, then edit what differs.
  const pages = state.doc?.entry?.shotPlaces || [];
  const pageIndex = pages.findIndex(p => p.id === currentPlace()?.id);
  const sources = [];
  const groups = [];
  for (let i = 0; i <= pageIndex; i++) {
    const p = pages[i];
    const group = [];
    (p.targets || []).forEach((other, j) => {
      if (other.id === t.id) return;
      const entry = { other, page: p };
      group.push(entry);
      sources.push(entry);
    });
    if (group.length) groups.push({ label: p.label || `${p.distance_m ?? ''} m`, group });
  }
  if (sources.length) {
    const copy = document.createElement('select');
    copy.className = 'copy-load';
    copy.title = 'Copy the rifle and load of another target on this or a previous target';
    const none = document.createElement('option');
    none.value = '';
    none.textContent = 'copy from…';
    copy.appendChild(none);
    for (const grp of groups) {
      const optgroup = document.createElement('optgroup');
      optgroup.label = grp.label;
      grp.group.forEach(({ other }, j) => {
        const option = document.createElement('option');
        option.value = other.id;
        option.textContent = `${j + 1} · ${other.label}`;
        optgroup.appendChild(option);
      });
      copy.appendChild(optgroup);
    }
    copy.onchange = async () => {
      const src = sources.find(s => s.other.id === copy.value);
      if (!src) return;
      copyLoad(t, src.other);
      await save();
      renderResults(); renderLists(); draw();
      setHint(`${t.label} now uses the rifle and load of ${src.other.label} (${src.page.label || src.page.distance_m + ' m'}) — edit anything that differs`);
    };
    heading.appendChild(copy);
  }
  box.appendChild(heading);
  const dl = document.createElement('dl');

  // Editing any load field means the load is no longer the file it was read from: the source becomes
  // `manual` and stays visible, so the record never claims a provenance it has lost.
  let sourceLabel = null;
  const sourceDisplay = () => {
    const path = String(L.path || '');
    const extMatch = /\.(csrload|grtload|dat|slload)$/i.exec(path);
    const src = String(L.source || 'manual').toLowerCase();
    if (extMatch && src !== 'manual' && src !== 'other') {
      return { text: '.' + extMatch[1].toLowerCase(), link: true };
    }
    return { text: L.source || 'manual', link: false };
  };
  const paintSourceLabel = () => {
    if (!sourceLabel) return;
    const disp = sourceDisplay();
    const tag = disp.link ? 'a' : 'span';
    if (sourceLabel.tagName.toLowerCase() !== tag) {
      const next = document.createElement(tag);
      sourceLabel.replaceWith(next);
      sourceLabel = next;
    }
    sourceLabel.className = disp.link ? 'load-source-link' : 'load-source-text';
    sourceLabel.textContent = disp.text;
    if (disp.link) {
      sourceLabel.href = '#';
      sourceLabel.title = `${L.path} — open the load file browser at this file`;
      sourceLabel.onclick = (ev) => { ev.preventDefault(); openLoadSourceFile(t); };
    } else {
      sourceLabel.removeAttribute('href');
      sourceLabel.title = '';
      sourceLabel.onclick = null;
    }
  };
  const touch = () => {
    if (L.source !== 'manual' || L.path) {
      L.source = 'manual';
      delete L.path; // an edited load is no longer the file it came from: manual, no link
      paintSourceLabel();
    }
  };

  const text = (label, get, set, onEdit = null, rerender = false) => {
    const dt = document.createElement('dt'); dt.textContent = label;
    const dd = document.createElement('dd');
    const inp = document.createElement('input'); inp.type = 'text';
    inp.value = get() ?? '';
    inp.onchange = async () => {
      set(inp.value || '');
      if (onEdit) onEdit();
      await save(true);
      refreshPowderFill(t);
      if (rerender) renderLoad();
    };
    dd.appendChild(inp); dl.append(dt, dd);
    return inp;
  };

  // a number with its own unit picker: the value is stored in SI, shown in the chosen unit. The
  // number fills the row (left edges line up with the text fields) and every unit picker has the
  // same width, at the right. `field` identifies the field for its own unit override.
  migrateTargetUnits(t);
  const num = (label, quantity, get, set, onEdit = null, field = quantity, hintText = null, rerender = false) => {
    const dt = document.createElement('dt');
    const span = document.createElement('span'); span.textContent = label;
    if (hintText) {
      span.classList.add('with-hint');
      const info = document.createElement('button');
      info.type = 'button'; info.className = 'info-btn'; info.textContent = 'i';
      info.title = 'More information';
      info.setAttribute('aria-label', `About ${label}`);
      info.onclick = (ev) => { ev.preventDefault(); ev.stopPropagation(); toggleHint(info, hintText); };
      span.appendChild(info);
    }
    dt.appendChild(span);
    const dd = document.createElement('dd');
    const u = unitForTarget(t, quantity, field);
    const inp = document.createElement('input'); inp.type = 'number'; inp.step = 'any';
    const base = get();
    inp.value = base == null ? '' : trim(base * u.factor + (u.offset || 0), u.decimals);
    inp.onchange = async () => {
      const v = parseFloat(inp.value);
      set(Number.isNaN(v) ? null : (v - (u.offset || 0)) / u.factor);
      if (onEdit) onEdit();
      await save(true);
      refreshPowderFill(t);
      if (rerender) renderLoad();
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
      if (isDefault) delete t.units[field];
      else t.units[field] = sel.value;
      if (field !== quantity) delete t.units[quantity]; // drop an old shared key
      if (!Object.keys(t.units).length) delete t.units;
      await save(true);
      renderLoad();
      setHint(isDefault
        ? `${t.label}: ${label} back to the default (${sel.value})`
        : `${t.label}: ${label} in ${sel.value}, for this target only`);
    };
    dd.append(inp, sel);
    dl.append(dt, dd);
  };

  // the rifle picker: choosing a profile copies its basics into this entry (the user can still
  // edit caliber / bullet diameter below, and the entry keeps its own copied values)
  {
    const linked = t.gun?.id ? rifleBy(t.gun.id) : null;
    const dt = document.createElement('dt');
    if (linked) {
      // the rifle label itself opens the linked rifle profile in the Rifles dialog
      const a = document.createElement('a'); a.className = 'gun-link'; a.href = '#';
      a.textContent = 'rifle';
      a.title = `Open ${linked.name || 'this rifle'} in the Rifles dialog`;
      a.onclick = async (ev) => { ev.preventDefault(); await openRiflesDialog(linked.id); };
      dt.appendChild(a);
    } else {
      dt.textContent = 'rifle';
    }
    const dd = document.createElement('dd'); dd.className = 'rifle-row';
    const sel = document.createElement('select'); sel.className = 'rifle-select';
    const none = document.createElement('option'); none.value = ''; none.textContent = '— choose rifle —';
    sel.appendChild(none);
    const rs = [...(state.rifles || [])].sort((a, b) => (a.name || '').localeCompare(b.name || ''));
    for (const r of rs) {
      const o = document.createElement('option'); o.value = r.id;
      o.textContent = (r.name || 'Unnamed rifle') + (r.caliber ? ' · ' + r.caliber : '');
      if (t.gun?.id === r.id) o.selected = true;
      sel.appendChild(o);
    }
    const manage = document.createElement('option'); manage.value = '__manage__'; manage.textContent = 'Manage rifles…';
    sel.appendChild(manage);
    sel.onchange = async () => {
      if (sel.value === '__manage__') { openRiflesDialog(t.gun?.id || ''); return; }
      const r = rifleBy(sel.value);
      if (!r) { sel.value = t.gun?.id || ''; return; }
      const oldCaliber = String(t.caliber || '').trim();
      const newCaliber = String(r.caliber || '').trim();
      const action = await cartridgeSwitchAction(t, oldCaliber, newCaliber, 'rifle');
      if (action === 'cancel') { renderLoad(); return; }
      const clearLoad = action === 'clear';
      const cartridgeChanged = !!oldCaliber && !!newCaliber
        && caliberKey(oldCaliber) !== caliberKey(newCaliber);
      t.gun = { id: r.id, name: r.name || '' };
      if (newCaliber) t.caliber = canonicalCaliberName(newCaliber);
      if (clearLoad) {
        // the load fields below belong to the old cartridge: start fresh, then copy the new
        // rifle's own values below
        t.load = { source: 'manual' };
      } else {
        t.load = t.load || { source: 'manual' };
      }
      if (clearLoad) {
        if (r.bulletDiameter_mm != null && Number(r.bulletDiameter_mm) > 0) {
          t.bulletDiameter_mm = r.bulletDiameter_mm;
        } else {
          const c = caliberForTarget({ caliber: r.caliber || t.caliber });
          const dia = c ? caliberBulletDiameterMm(c) : 0;
          t.bulletDiameter_mm = dia;
        }
      } else {
        // selecting the rifle fills its bullet diameter (or the cartridge's library diameter)
        // even when the load fields are preserved as an explicit override
        if (r.bulletDiameter_mm != null && Number(r.bulletDiameter_mm) > 0) {
          t.bulletDiameter_mm = r.bulletDiameter_mm;
        } else {
          const c = caliberForTarget({ caliber: r.caliber || t.caliber });
          const dia = c ? caliberBulletDiameterMm(c) : 0;
          if (dia > 0) t.bulletDiameter_mm = dia;
        }
      }
      // barrel length and twist belong to the rifle, never carry the old rifle's values over
      delete t.load.barrelLength_mm;
      delete t.load.twistLength_mm;
      if (r.barrelLength_mm != null) t.load.barrelLength_mm = r.barrelLength_mm;
      if (r.twistRate_mm != null) t.load.twistLength_mm = r.twistRate_mm;
      await save(true); renderResults(); draw();
      setHint(cartridgeChanged
        ? `${t.label}: rifle ${r.name || ''} copied; load fields ${clearLoad ? 'cleared' : 'kept'} (${canonicalCaliberName(oldCaliber)} → ${canonicalCaliberName(newCaliber)})`
        : `${t.label}: rifle ${r.name || ''} copied into the entry`);
    };
    dd.appendChild(sel);
    if (linked) {
      const open = document.createElement('button'); open.type = 'button'; open.className = 'rifle-open';
      open.textContent = '↗'; open.title = `Open ${linked.name || 'this rifle'} in the Rifles dialog`;
      open.setAttribute('aria-label', 'Open linked rifle profile');
      open.onclick = async () => { await openRiflesDialog(linked.id); };
      const unlink = document.createElement('button'); unlink.type = 'button'; unlink.className = 'rifle-unlink';
      unlink.textContent = '×';
      unlink.title = 'Remove the rifle link (the copied caliber, diameter and load stay in this target)';
      unlink.setAttribute('aria-label', 'Unlink this rifle');
      unlink.onclick = async () => {
        t.gun = { name: linked.name || '' };
        await save(true); renderResults(); draw();
        setHint(`${t.label}: ${linked.name || 'rifle'} unlinked — values kept`);
      };
      dd.append(open, unlink);
    }
    dl.append(dt, dd);
  }
  // an unlinked gun name (e.g. from a load file) stays as plain text; a linked rifle is already
  // shown in the rifle row above, so there is no separate gun row for it
  if (!t.gun?.id && t.gun?.name) {
    const dt = document.createElement('dt'); dt.textContent = 'gun';
    const dd = document.createElement('dd'); dd.className = 'gun-row'; dd.textContent = t.gun.name;
    dl.append(dt, dd);
  }
  // Caliber is a dropdown from the active caliber library (ChamberSim, GRT or none) when the
  // library has records; choosing one fills the bullet diameter (6.5 Creedmoor -> 6.71 mm) and
  // re-filters the bullet options. Without a readable library it stays a manual text field.
  if ((state.calibers || []).length) {
    const dt = document.createElement('dt'); dt.textContent = 'caliber';
    const dd = document.createElement('dd');
    const calSel = document.createElement('select'); calSel.className = 'caliber-select';
    calSel.title = `caliber library: ${state.caliberSource || 'loaded'}`;
    const ph = document.createElement('option'); ph.value = ''; ph.textContent = '— choose caliber —';
    calSel.appendChild(ph);
    const cur = String(t.caliber || '').trim();
    const curRec = caliberForTarget({ caliber: cur });
    const curName = curRec ? String(curRec.cipname || cur).trim() : cur;
    const names = [...new Set((state.calibers || []).map(c => c.cipname).filter(Boolean))]
      .sort((a, b) => String(a).localeCompare(String(b)));
    if (curName && !names.includes(curName)) {
      const o = document.createElement('option'); o.value = curName; o.textContent = curName + ' (current)';
      o.selected = true; calSel.appendChild(o);
    }
    for (const name of names) {
      const o = document.createElement('option'); o.value = name; o.textContent = name;
      if (name === curName) o.selected = true;
      calSel.appendChild(o);
    }
    const custom = document.createElement('option'); custom.value = '__custom__'; custom.textContent = 'Custom…';
    calSel.appendChild(custom);
    calSel.onchange = async () => {
      if (calSel.value === '__custom__') {
        const v = await askText('Caliber', 'Type the cartridge designation', cur, 'Use');
        if (v && v.trim()) await changeLoadCaliber(t, v.trim());
        else renderLoad();
        return;
      }
      await changeLoadCaliber(t, calSel.value);
    };
    dd.appendChild(calSel); dl.append(dt, dd);
  } else {
    // no linked load-data application: caliber is a plain manual field and nothing follows it
    text('caliber', () => t.caliber, (v) => { t.caliber = v; });
  }
  // bullet make/model/mass: dropdowns from the active projectile library when it has records
  // (ChamberSim JSON, GRT/GMP XML or GRT SQLite); otherwise plain manual entries.
  if (!bulletLibrary().length) {
    text('bullet make', () => L.bulletMake, (v) => { L.bulletMake = v; }, touch);
    num('bullet diameter', 'diameter',
      () => Number(t.bulletDiameter_mm) > 0 ? t.bulletDiameter_mm : null,
      (v) => { t.bulletDiameter_mm = Number(v) > 0 ? v : 0; });
    text('bullet model', () => L.bulletModel, (v) => { L.bulletModel = v; }, touch);
    num('bullet mass', 'mass', () => L.projectileMass_gr, (v) => {
      if (v == null || !(Number(v) > 0)) delete L.projectileMass_gr;
      else L.projectileMass_gr = v;
    }, touch);
  } else {
    const bMake = String(L.bulletMake || '');
    const bModel = String(L.bulletModel || '');
    const bMass = L.projectileMass_gr != null && Number.isFinite(Number(L.projectileMass_gr)) && Number(L.projectileMass_gr) > 0
      ? Number(L.projectileMass_gr) : 0;
    const diameters = bulletDiameterCandidates(t);
    const bulletTitle = `projectile library: ${state.projectileSource || 'loaded'}`;
    const mu = unitForTarget(t, 'mass');
    const massLabel = (gr) => `${trim(gr * mu.factor + (mu.offset || 0), mu.decimals)} ${mu.id}`;
    const addRow = (label, ...controls) => {
      const dt = document.createElement('dt'); dt.textContent = label;
      const dd = document.createElement('dd');
      for (const c of controls) dd.appendChild(c);
      dl.append(dt, dd);
    };
    // applyBulletRecord copies the chosen library bullet into the load and the target's bullet
    // geometry; values the record does not carry are cleared so a previous bullet's numbers do
    // not linger beside the new one.
    const applyBulletRecord = (rec) => {
      if (!rec) return;
      L.bulletMake = rec.mname || L.bulletMake;
      L.bulletModel = rec.pname || L.bulletModel;
      if (rec.gmass != null && Number(rec.gmass) > 0) L.projectileMass_gr = Number(rec.gmass);
      else delete L.projectileMass_gr;
      if (rec.glen != null && Number(rec.glen) > 0) L.bulletLength_mm = Number(rec.glen);
      else delete L.bulletLength_mm;
      if (rec.g1bc != null && Number(rec.g1bc) > 0) L.g1BC = Number(rec.g1bc);
      else delete L.g1BC;
      if (rec.g7bc != null && Number(rec.g7bc) > 0) L.g7BC = Number(rec.g7bc);
      else delete L.g7BC;
      if (rec.gdia != null && Number(rec.gdia) > 0) t.bulletDiameter_mm = Number(rec.gdia);
      if (rec.gtailh != null && Number(rec.gtailh) > 0) L.bulletTail_mm = Number(rec.gtailh);
      else delete L.bulletTail_mm;
      if (rec.gtaildiaA != null && Number(rec.gtaildiaA) > 0) L.bulletTailDiaA_mm = Number(rec.gtaildiaA);
      else delete L.bulletTailDiaA_mm;
      if (rec.gtaildiaB != null && Number(rec.gtaildiaB) > 0) L.bulletTailDiaB_mm = Number(rec.gtaildiaB);
      else delete L.bulletTailDiaB_mm;
      if (rec.gtailtype != null) L.bulletTailType = Number(rec.gtailtype);
      else delete L.bulletTailType;
      if (rec.gmaterial) L.bulletMaterial = rec.gmaterial;
      else delete L.bulletMaterial;
    };

    // bullet make: manufacturers in the projectile library; a current off-library value stays
    // selectable and Custom… still allows free text.
    const makeSel = document.createElement('select'); makeSel.className = 'bullet-select';
    makeSel.title = bulletTitle;
    const mkPlaceholder = document.createElement('option'); mkPlaceholder.value = ''; mkPlaceholder.textContent = '— choose make —';
    makeSel.appendChild(mkPlaceholder);
    const makes = bulletLibraryMakes();
    if (bMake && !makes.includes(bMake)) {
      const o = document.createElement('option'); o.value = bMake; o.textContent = bMake + ' (current)';
      o.selected = true;
      makeSel.appendChild(o);
    }
    for (const mk of makes) {
      const o = document.createElement('option'); o.value = mk; o.textContent = mk;
      if (mk === bMake) o.selected = true;
      makeSel.appendChild(o);
    }
    const mkCustom = document.createElement('option'); mkCustom.value = '__custom__'; mkCustom.textContent = 'Custom…';
    makeSel.appendChild(mkCustom);
    makeSel.onchange = async () => {
      if (makeSel.value === '__custom__') {
        const v = await askText('Bullet make', 'Type the bullet manufacturer', bMake, 'Use');
        if (v && v.trim()) {
          const next = v.trim();
          if (next.toLowerCase() !== bMake.toLowerCase()) { L.bulletModel = ''; delete L.projectileMass_gr; }
          L.bulletMake = next;
          touch(); await save(true); renderLoad();
        } else renderLoad();
        return;
      }
      const next = makeSel.value;
      if (next.toLowerCase() !== bMake.toLowerCase()) { L.bulletModel = ''; delete L.projectileMass_gr; }
      L.bulletMake = next;
      touch(); await save(true); renderLoad();
    };
    addRow('bullet make', makeSel);
    num('bullet diameter', 'diameter',
      () => Number(t.bulletDiameter_mm) > 0 ? t.bulletDiameter_mm : null,
      (v) => { t.bulletDiameter_mm = Number(v) > 0 ? v : 0; }, null, 'diameter', null, true);

    // bullet model: product names for the chosen manufacturer, filtered to the selected bullet
    // diameter (and its cartridge groove diameter when the typed value is the bore diameter);
    // each option shows the bullet's calibre designation and weight in the target's mass unit
    const models = bMake ? bulletLibraryModels(bMake, diameters) : [];
    const modelLabel = (md) => {
      const records = bMake ? bulletLibraryForMake(bMake, diameters)
        .filter(p => String(p.pname || '').toLowerCase() === String(md || '').toLowerCase()) : [];
      const calibers = [...new Set(records.map(p => String(p.caliber || '').trim()).filter(Boolean))];
      const weights = bMake ? bulletLibraryMasses(bMake, md, diameters) : [];
      const bits = [md];
      if (calibers.length) bits.push(calibers.join(' / '));
      if (weights.length) bits.push(weights.map(massLabel).join(' / '));
      return bits.join(' · ');
    };
    const modelSel = document.createElement('select'); modelSel.className = 'bullet-select';
    const du = unitForTarget(t, 'diameter');
    const diaText = (mm) => `${trim(mm * du.factor + (du.offset || 0), du.decimals)} ${du.id}`;
    modelSel.title = bulletTitle + (diameters.length
      ? ` · filtered by bullet diameter ${diameters.map(diaText).join(' → ')}` : '');
    const mdPlaceholder = document.createElement('option'); mdPlaceholder.value = '';
    mdPlaceholder.textContent = !bMake ? '— choose make first —'
      : (models.length ? '— choose model —' : '— none for this diameter —');
    modelSel.appendChild(mdPlaceholder);
    if (bModel && !models.includes(bModel)) {
      const o = document.createElement('option'); o.value = bModel;
      const currentBits = [bModel];
      if (t.caliber) currentBits.push(String(t.caliber).trim());
      if (bMass > 0) currentBits.push(massLabel(bMass));
      o.textContent = `${currentBits.join(' · ')} (current)`;
      o.selected = true;
      modelSel.appendChild(o);
    }
    for (const md of models) {
      const o = document.createElement('option'); o.value = md; o.textContent = modelLabel(md);
      if (md === bModel) o.selected = true;
      modelSel.appendChild(o);
    }
    const mdCustom = document.createElement('option'); mdCustom.value = '__custom__'; mdCustom.textContent = 'Custom…';
    modelSel.appendChild(mdCustom);
    modelSel.disabled = !bMake && !models.length;
    modelSel.onchange = async () => {
      if (modelSel.value === '__custom__') {
        const v = await askText('Bullet model', 'Type the bullet model', bModel, 'Use');
        if (v && v.trim()) {
          const next = v.trim();
          if (next.toLowerCase() !== bModel.toLowerCase()) delete L.projectileMass_gr;
          L.bulletModel = next;
          touch(); await save(true); renderLoad();
        } else renderLoad();
        return;
      }
      const next = modelSel.value;
      if (!next) { L.bulletModel = ''; delete L.projectileMass_gr; touch(); await save(true); renderLoad(); return; }
      const rec = bulletLibraryRecord(bMake, next, null, diameters);
      if (rec) {
        applyBulletRecord(rec);
        touch(); await save(true); renderLoad();
        setHint(`${rec.mname || bMake} ${rec.pname || next} imported from the projectile library`);
      } else {
        // several record weights share this name (or it is an off-library name): let the mass
        // picker choose the weight before the record is applied
        L.bulletModel = next;
        delete L.projectileMass_gr;
        touch(); await save(true); renderLoad();
      }
    };
    addRow('bullet model', modelSel);

    // bullet mass: weights the library has for this make/model, shown in the target's mass unit
    const masses = bMake && bModel ? bulletLibraryMasses(bMake, bModel, diameters) : [];
    const massSel = document.createElement('select'); massSel.className = 'bullet-select';
    massSel.title = bulletTitle;
    const msPlaceholder = document.createElement('option'); msPlaceholder.value = '';
    msPlaceholder.textContent = !bModel ? '— choose model first —' : (masses.length ? '— no mass —' : 'choose Custom…');
    massSel.appendChild(msPlaceholder);
    let matchedMass = false;
    for (const mass of masses) {
      const o = document.createElement('option'); o.value = String(mass); o.textContent = massLabel(mass);
      if (bMass > 0 && Math.abs(mass - bMass) < 0.05) { o.selected = true; matchedMass = true; }
      massSel.appendChild(o);
    }
    if (bMass > 0 && !matchedMass) {
      const o = document.createElement('option'); o.value = String(bMass); o.textContent = massLabel(bMass) + ' (current)';
      o.selected = true;
      massSel.appendChild(o);
    }
    const msCustom = document.createElement('option'); msCustom.value = '__custom__'; msCustom.textContent = 'Custom…';
    massSel.appendChild(msCustom);
    massSel.disabled = !bModel && !masses.length;
    massSel.onchange = async () => {
      if (massSel.value === '__custom__') {
        const u = unitForTarget(t, 'mass');
        const cur = bMass > 0 ? trim(bMass * u.factor + (u.offset || 0), u.decimals) : '';
        const v = await askText('Bullet mass', `Type the bullet mass in ${u.id} (0 or blank clears it)`, cur, 'Use');
        const raw = v == null ? '' : String(v).trim();
        const n = raw === '' ? 0 : parseFloat(raw);
        if (raw === '' || (Number.isFinite(n) && n === 0)) {
          delete L.projectileMass_gr;
          touch(); await save(true);
        } else if (Number.isFinite(n) && n > 0) {
          L.projectileMass_gr = (n - (u.offset || 0)) / u.factor;
          touch(); await save(true);
        }
        renderLoad();
        return;
      }
      if (massSel.value === '') {
        delete L.projectileMass_gr;
        touch(); await save(true); renderLoad();
        return;
      }
      const mass = parseFloat(massSel.value);
      if (!(mass > 0)) { renderLoad(); return; }
      const rec = bulletLibraryRecord(bMake, bModel, mass, diameters);
      if (rec) applyBulletRecord(rec); else L.projectileMass_gr = mass;
      touch(); await save(true); renderLoad();
      if (rec) setHint(`${rec.mname || bMake} ${rec.pname || bModel}: ${massLabel(Number(rec.gmass))} imported from the projectile library`);
    };
    const unitSel = document.createElement('select');
    unitSel.title = 'Show and enter bullet mass in grains (gr) or grams (g) for this target';
    for (const c of quantityById('mass').choices) {
      const o = document.createElement('option'); o.value = c.id; o.textContent = c.id;
      if (c.id === mu.id) o.selected = true;
      unitSel.appendChild(o);
    }
    unitSel.onchange = async () => {
      t.units = t.units || {};
      const isDefault = unitSel.value === unitOf('mass').id;
      if (isDefault) delete t.units.mass; else t.units.mass = unitSel.value;
      if (!Object.keys(t.units).length) delete t.units;
      await save(true);
      renderLoad();
    };
    addRow('bullet mass', massSel, unitSel);
  }
  // ballistic coefficients: two blocks, G1 on the left and G7 on the right of a slash
  {
    const dt = document.createElement('dt');
    const span = document.createElement('span'); span.textContent = 'bullet G1/G7 BC';
    span.classList.add('with-hint');
    const info = document.createElement('button');
    info.type = 'button'; info.className = 'info-btn'; info.textContent = 'i';
    info.title = 'More information';
    info.setAttribute('aria-label', 'About bullet G1/G7 BC');
    info.onclick = (ev) => { ev.preventDefault(); ev.stopPropagation(); toggleHint(info, LOAD_HINTS.bc); };
    span.appendChild(info);
    dt.appendChild(span);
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
  num('bullet length', 'length', () => L.bulletLength_mm, (v) => { L.bulletLength_mm = v ?? undefined; }, touch, 'bulletLength');
  text('bullet lot', () => L.bulletLot, (v) => { L.bulletLot = v; }, touch);
  // powder make/model: dropdowns from the active propellant library when it has records
  // (ChamberSim JSON or GRT SQLite), snapshotting the chosen record into load.powder; otherwise
  // the original text fields. A current value not in the library stays selectable, and Custom…
  // still allows free text.
  if (!powderLibrary().length) {
    text('powder make', () => powderParts(L).make, (v) => {
      const cur = powderParts(L);
      L.powderMake = v; L.powderModel = cur.model; delete L.propellant; delete L.powder;
      touch();
    });
    text('powder model', () => powderParts(L).model, (v) => {
      const cur = powderParts(L);
      L.powderMake = cur.make; L.powderModel = v; delete L.propellant; delete L.powder;
      touch();
    });
  } else {
    const parts = powderParts(L);
    const makeSel = document.createElement('select'); makeSel.className = 'powder-select';
    makeSel.title = `propellant library: ${state.propellantSource || 'loaded'}`;
    const mkPlaceholder = document.createElement('option'); mkPlaceholder.value = ''; mkPlaceholder.textContent = '— choose make —';
    makeSel.appendChild(mkPlaceholder);
    const makes = powderLibraryMakes();
    if (parts.make && !makes.includes(parts.make)) {
      const o = document.createElement('option'); o.value = parts.make; o.textContent = parts.make + ' (current)';
      o.selected = true;
      makeSel.appendChild(o);
    }
    for (const mk of makes) {
      const o = document.createElement('option'); o.value = mk; o.textContent = mk;
      if (mk === parts.make) o.selected = true; makeSel.appendChild(o);
    }
    const mkCustom = document.createElement('option'); mkCustom.value = '__custom__'; mkCustom.textContent = 'Custom…';
    makeSel.appendChild(mkCustom);
    makeSel.onchange = async () => {
      if (makeSel.value === '__custom__') {
        const v = await askText('Powder make', 'Type the powder manufacturer', parts.make, 'Use');
        if (v && v.trim()) { L.powderMake = v.trim(); L.powderModel = ''; delete L.propellant; delete L.powder; touch(); await save(true); }
        renderLoad(); return;
      }
      L.powderMake = makeSel.value; L.powderModel = ''; delete L.propellant; delete L.powder;
      touch(); await save(true); renderLoad();
    };

    const modelSel = document.createElement('select'); modelSel.className = 'powder-select';
    modelSel.title = `propellant library: ${state.propellantSource || 'loaded'}`;
    const mdPlaceholder = document.createElement('option'); mdPlaceholder.value = '';
    mdPlaceholder.textContent = parts.make ? '— choose model —' : '— choose make first —';
    modelSel.appendChild(mdPlaceholder);
    const models = parts.make ? powderLibraryModels(parts.make) : [];
    if (parts.model && !models.includes(parts.model)) {
      const o = document.createElement('option'); o.value = parts.model; o.textContent = parts.model + ' (current)';
      o.selected = true;
      modelSel.appendChild(o);
    }
    for (const md of models) {
      const o = document.createElement('option'); o.value = md; o.textContent = md;
      if (md === parts.model) o.selected = true; modelSel.appendChild(o);
    }
    const mdCustom = document.createElement('option'); mdCustom.value = '__custom__'; mdCustom.textContent = 'Custom…';
    modelSel.appendChild(mdCustom);
    modelSel.disabled = !parts.make && !models.length;
    modelSel.onchange = async () => {
      if (modelSel.value === '__custom__') {
        const v = await askText('Powder model', 'Type the powder model', parts.model, 'Use');
        if (v && v.trim()) { L.powderMake = parts.make; L.powderModel = v.trim(); delete L.propellant; delete L.powder; touch(); await save(true); }
        renderLoad(); return;
      }
      const rec = powderLibraryRecord(parts.make, modelSel.value);
      L.powderMake = rec && rec.mname ? rec.mname : parts.make;
      L.powderModel = rec && rec.pname ? rec.pname : modelSel.value;
      delete L.propellant;
      if (rec) L.powder = { ...rec, source: rec.source || 'propellant library' }; else delete L.powder;
      touch(); await save(true); renderLoad();
      if (rec) setHint(`${L.powderModel}: powder data imported from the propellant library${rec.pcd ? ` · bulk density ${rec.pcd} kg/m³` : ''}`);
    };

    const addRow = (label, control) => {
      const dt = document.createElement('dt'); dt.textContent = label;
      const dd = document.createElement('dd'); dd.appendChild(control);
      dl.append(dt, dd);
    };
    addRow('powder make', makeSel);
    addRow('powder model', modelSel);
  }
  num('powder charge', 'charge', () => L.charge_gr, (v) => { L.charge_gr = v; }, touch);
  text('powder lot', () => L.powderLot, (v) => { L.powderLot = v; }, touch);
  num('COAL', 'coal', () => L.coal_mm, (v) => { L.coal_mm = v ?? undefined; }, touch, 'coal', LOAD_HINTS.coal);
  num('ogive', 'headspace', () => L.headspace_mm, (v) => { L.headspace_mm = v ?? undefined; }, touch, 'headspace', LOAD_HINTS.ogive);
  num('case headspace', 'length', () => L.shoulder_mm, (v) => { L.shoulder_mm = v ?? undefined; }, touch, 'shoulder', LOAD_HINTS.caseHeadspace);
  num('neck tension', 'length', () => L.neckTension_mm, (v) => { L.neckTension_mm = v ?? undefined; }, touch, 'neckTension', LOAD_HINTS.neckTension);
  num('neck wall thickness', 'headspace', () => L.neckWallThickness_mm, (v) => { L.neckWallThickness_mm = v ?? undefined; }, touch, 'neckWall', LOAD_HINTS.neckWall);
  text('brass make', () => L.brassMake, (v) => { L.brassMake = v; }, touch);
  num('brass case length', 'length', () => L.caseLength_mm, (v) => { L.caseLength_mm = v ?? undefined; }, touch, 'caseLength');
  num('brass case volume', 'volume', () => L.caseVolume_ml, (v) => { L.caseVolume_ml = v ?? undefined; }, touch);
  text('brass lot', () => L.brassLot, (v) => { L.brassLot = v; }, touch);
  text('primer make', () => L.primerMake, (v) => { L.primerMake = v; }, touch);
  text('primer model', () => L.primerModel, (v) => { L.primerModel = v; }, touch);
  text('primer lot', () => L.primerLot, (v) => { L.primerLot = v; }, touch);

  // the powder fill value, directly above load source / the Load… buttons. It is filled once the
  // list is attached below (refreshPowderFill looks the cell up by id).
  {
    const dt = document.createElement('dt');
    const span = document.createElement('span');
    span.className = 'with-hint'; span.textContent = 'powder fill';
    span.appendChild(hintButton(LOAD_HINTS.powderFill, 'About powder fill'));
    dt.appendChild(span);
    const dd = document.createElement('dd'); dd.id = 'load-fill'; dd.className = 'fill-value';
    const value = document.createElement('span');
    value.id = 'load-fill-text'; value.className = 'fill-text';
    const unitSel = document.createElement('select');
    unitSel.id = 'load-fill-unit'; unitSel.className = 'fill-unit';
    unitSel.title = 'Show the free/over amount in millilitres (ml) or grains of water (gr)';
    for (const c of quantityById('fillVolume').choices) {
      const o = document.createElement('option');
      o.value = c.id; o.textContent = c.id;
      if (c.id === fillVolumeChoice(t).id) o.selected = true;
      unitSel.appendChild(o);
    }
    unitSel.onchange = async () => {
      // keep the chosen unit explicitly: the default follows the case-volume unit, so deleting
      // the override when 'ml' was picked would fall back to 'gr' on a gr case-volume target
      t.units = t.units || {};
      t.units.fillVolume = unitSel.value === 'gr' ? 'gr' : 'ml';
      await save(true);
      refreshPowderFill(t);
    };
    dd.append(value, unitSel);
    dl.append(dt, dd);
  }

  // load source: original file types show as a .csrload/.grtload/.dat/.slload link that opens the load
  // file browser at the stored file; anything edited is manual with no link
  {
    const dt = document.createElement('dt'); dt.textContent = 'load source';
    const dd = document.createElement('dd');
    sourceLabel = document.createElement('span');
    dd.appendChild(sourceLabel);
    paintSourceLabel();
    dl.append(dt, dd);
  }

  box.appendChild(dl);
  refreshPowderFill(t);
}

// addUnlinkedSteelShot appends a shot row to a steel plate without a chronograph record: the row
// can be marked HIT or MISS now and a chronograph record can be dragged onto it later to link one.
async function addUnlinkedSteelShot(t) {
  const place = currentPlace();
  if (!place || !isSteelPlace(place) || !t) return;
  t.impacts = t.impacts || [];
  const next = t.impacts.reduce((m, im) => Math.max(m, Number(im.n) || 0), 0) + 1;
  t.impacts.push({ n: next, x_mm: 0, y_mm: 0, datasetShot: -1 });
  await save(true); renderLists(); renderResults(); draw();
  setHint(`${t.label}: shot ${next} added without a chronograph record — set HIT or MISS`);
}

// the + above the steel shot table does the same as the + in the Steel card heading
el('btn-add-steel-shot').onclick = () => addUnlinkedSteelShot(currentTarget());

function renderResults() {
  highlightChronoFile('', false);
  renderEntry();
  renderPage();
  renderLoad();
  const place = currentPlace();
  const t = currentTarget();
  const dv = place && t ? view(place, t) : null;

  const g = el('card-group');
  const steel = isSteelPlace(place);
  if (!dv) {
    g.innerHTML = steel ? '<h3>Steel</h3><p class="hint">no plate selected</p>' : '<h3>Group</h3><p class="hint">no target on page selected</p>';
    el('card-chrono').innerHTML = '<h3>Chronograph</h3><p class="hint">—</p>';
  } else if (steel) {
    const counted = (t.impacts || []).filter(im => !im.ignored);
    const hits = counted.filter(im => im.hit).length;
    const misses = counted.length - hits;
    const pct = counted.length ? Math.round(hits * 100 / counted.length) + '%' : '—';
    g.innerHTML = '<h3></h3>';
    const steelHead = g.querySelector('h3');
    steelHead.textContent = `Steel · ${t.label}`;
    const addShot = document.createElement('button');
    addShot.type = 'button'; addShot.className = 'mini steel-add-shot'; addShot.textContent = '+';
    addShot.title = 'Add a shot to this plate without a chronograph record';
    addShot.setAttribute('aria-label', `Add a shot to ${t.label}`);
    addShot.onclick = () => addUnlinkedSteelShot(t);
    steelHead.appendChild(addShot);
    const dl = document.createElement('dl');
    const addRow = (label, value) => {
      const dt = document.createElement('dt'); dt.textContent = label;
      const dd = document.createElement('dd'); dd.textContent = value;
      dl.append(dt, dd);
    };
    addRow('shots', String(counted.length));
    addRow('hits', String(hits));
    addRow('misses', String(misses));
    addRow('hit %', pct);
    // this plate's visualization picture: click the name to view, + to add/replace, − to remove
    const dtv = document.createElement('dt'); dtv.textContent = 'visual';
    const ddv = document.createElement('dd'); ddv.className = 'photo-row';
    if (t.visual) {
      const name = t.visual.split('/').pop();
      const nm = document.createElement('span');
      nm.className = 'hint filelink';
      nm.textContent = name;
      nm.title = `${t.visual} — click to open`;
      nm.onclick = () => showPhoto(t.visual, name);
      ddv.appendChild(nm);
    }
    const plus = document.createElement('button');
    plus.type = 'button'; plus.className = 'mini'; plus.textContent = '+';
    plus.title = t.visual ? 'Replace this plate\'s visualization photo' : 'Add a visualization photo for this plate';
    plus.onclick = () => pickPlateVisual(t);
    ddv.appendChild(plus);
    if (t.visual) {
      const minus = document.createElement('button');
      minus.type = 'button'; minus.className = 'mini'; minus.textContent = '−';
      minus.title = 'Remove this plate\'s visualization photo';
      minus.onclick = async () => {
        if (!(await askYes('Remove the visual', `The visualization picture for "${t.label}" is deleted from the entry's photos/.`, 'Remove'))) return;
        try {
          await api(`/api/steel-visual/${encodeURIComponent(state.dir)}?path=${encodeURIComponent(t.visual)}`, { method: 'DELETE' });
          delete t.visual;
          await save(); await loadImage(); fitView(); draw(); renderLists(); renderResults();
          setHint(`${t.label}: visual removed`);
        } catch (err) { setHint('could not remove the visual: ' + err.message); }
      };
      ddv.appendChild(minus);
    }
    dl.append(dtv, ddv);
    g.appendChild(dl);
    const pickHint = document.createElement('p');
    pickHint.className = 'hint';
    pickHint.textContent = activeDatasetFor(t)
      ? 'Pick shots for this plate in the Chronograph Mappings list (left); click another Chronograph File to switch files. No chrono? Use the + on this Steel card or above the shot table to add shots.'
      : 'Click a Chronograph File on the left for this plate, then pick its shots in the Chronograph Mappings list — or add shots without chrono data with the + on this Steel card or above the shot table.';
    g.appendChild(pickHint);
    const extras = chronoExtrasFor(dv);
    const chronoRows = overlayRowsFor('chrono', t)
      .map(d => `<dt>${d.label}</dt><dd>${chronoOverlayValue(d.id, dv.session, extras)}</dd>`).join('');
    el('card-chrono').innerHTML = `<h3>Chronograph</h3>`
      + (chronoRows ? `<dl>${chronoRows}</dl>` : '<p class="hint">no values selected</p>');
  } else {
    // the right-hand Group and Chronograph cards show the values the right-click tick boxes
    // select for this target — the same rows as the overlay boxes on the page
    const groupRows = overlayRowsFor('group', t)
      .map(d => `<dt>${d.label}</dt><dd>${groupOverlayValue(d.id, dv.group)}</dd>`).join('');
    g.innerHTML = `<h3>Group · ${t.label}</h3>`
      + (groupRows ? `<dl>${groupRows}</dl>` : '<p class="hint">no values selected — right-click to choose</p>');
    const extras = chronoExtrasFor(dv);
    const chronoRows = overlayRowsFor('chrono', t)
      .map(d => `<dt>${d.label}</dt><dd>${chronoOverlayValue(d.id, dv.session, extras)}</dd>`).join('');
    el('card-chrono').innerHTML = `<h3>Chronograph</h3>`
      + (chronoRows ? `<dl>${chronoRows}</dl>` : '<p class="hint">no values selected — right-click to choose</p>');
  }

  // (i) on the two headings explains the values; right-clicking the box overrides the overlay
  // selection for this target (steel has no overlay/canvas, just the summary and chrono cards)
  const addCardHeaderTools = (head, tgt, which, hintText) => {
    if (!head || !tgt) return;
    const tick = overlayCardToggle(tgt, which);
    head.insertBefore(tick, head.firstChild);
    head.appendChild(hintButton(hintText, `About ${which === 'group' ? 'Group' : 'Chronograph'} values`));
    head.title = `Right-click to choose which values this target\'s ${which === 'group' ? 'Group' : 'Chronograph'} overlay shows`;
  };
  if (t && !steel) {
    addCardHeaderTools(g.querySelector('h3'), t, 'group', OVERLAY_HINTS.group);
    addCardHeaderTools(el('card-chrono').querySelector('h3'), t, 'chrono', OVERLAY_HINTS.chronograph);
  }

  renderConditions();

  hideShotPop();
  const steelTools = el('impacts-tools');
  if (steelTools) steelTools.hidden = !steel;
  const addSteelShot = el('btn-add-steel-shot');
  if (addSteelShot) addSteelShot.disabled = !t;
  const thead = el('impacts').querySelector('thead');
  thead.innerHTML = steel
    ? '<tr><th title="chronograph shot number — click to unlink a row">shot</th><th>time</th><th title="from the chronograph">velocity</th><th title="Hit or miss on this steel plate">hit</th><th title="Exclude this shot from the statistics">counted</th><th title="Delete this shot">del</th></tr>'
    : '<tr><th>#</th><th title="the chronograph shot this hole reads — click a linked one to unlink it">shot</th><th>time</th><th title="typed in, or dragged over from the Chronograph Mappings list">velocity</th><th>x</th><th>y</th><th>ign</th><th title="Delete this shot">del</th></tr>';
  thead.title = steel
    ? 'Drop a Chronograph Mappings record on these headings to add a new row; drop it on an existing row to replace that row\'s record. Use the + on the Steel card or above the shot table to add a shot without a chronograph record.'
    : 'Drop a Chronograph Mappings record on a hole row to link that shot';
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
    // to light the matching Chronograph Mappings row when the mouse is over shot, time or velocity
    const imDs = datasets().find(d => d.id === impactDatasetId(t, im)) || null;
    const assocFile = datasetFileName(imDs) || datasetFileName(datasetOf(t));
    const assoc = reads
      ? `shot ${reads}${assocFile ? ' of ' + assocFile : ''}`
      : (unlinked ? 'no shot (unlinked)' : 'no shot');
    if (steel) {
      const shotTitle = linked
        ? `shot ${im.datasetShot} — click to unlink it from this plate`
        : (unlinked ? 'no chronograph shot — drag a Chronograph Mappings row here to link one'
          : 'drag a Chronograph Mappings row here to link one');
      tr.innerHTML = `<td class="shotCell ${linked ? 'linked' : unlinked ? 'unlinked' : 'implicit'}"
          title="${shotTitle} (${assoc})">${reads || '–'}</td>
        <td>${sv?.time ? fmtTime(sv.time) : ''}</td>
        <td>${sv?.velocity_mps != null ? fmt('velocity', sv.velocity_mps, false) : ''}</td>
        <td><button type="button" class="hit-toggle ${im.hit ? 'hit' : 'miss'}" title="click to toggle hit / miss">${im.hit ? 'HIT' : 'MISS'}</button></td>
        <td class="incl">${im.ignored ? '' : '✓'}</td>
        <td class="row-delete-cell"><span class="row-delete" title="Delete this shot">−</span></td>`;
      tr.dataset.n = String(im.n);
      tr.classList.add('reorderable');
      if (im.ignored) tr.classList.add('excluded');
      // hovering a steel shot record lights the chronograph record it reads in Chronograph Mappings (left),
      // the same highlight the paper table gives over its shot/time/velocity cells
      const mapRow = () => reads ? el('shots').querySelector(`li[data-shot="${reads}"]`) : null;
      const lightMapping = (on) => {
        const row = mapRow();
        if (row) row.classList.toggle('hover', on);
      };
      tr.addEventListener('mouseenter', () => {
        showShotPop(tr, sv);
        lightMapping(true);
        highlightChronoFile(reads ? String(imDs?.id || '') : '', true);
      });
      tr.addEventListener('mouseleave', () => {
        hideShotPop();
        lightMapping(false);
        highlightChronoFile('', false);
      });
      tr.querySelector('.shotCell').onclick = async (ev) => {
        ev.stopPropagation();
        if (linked) {
          im.datasetShot = -1;
          delete im.dataset;
          im.time = undefined;
          im.velocity_mps = undefined;
          setHint(`row ${im.n} of ${t.label} unlinked from shot ${reads}`);
          await save(true); renderLists(); renderResults(); draw();
        } else {
          setHint('drag a Chronograph Mappings row onto this row to link a shot');
        }
      };
      tr.querySelector('.hit-toggle').onclick = async (ev) => {
        ev.stopPropagation();
        im.hit = !im.hit;
        await save(true); renderLists(); renderResults(); draw();
      };
      tr.querySelector('.incl').onclick = async (ev) => {
        ev.stopPropagation();
        im.ignored = !im.ignored;
        await save(true); renderLists(); renderResults(); draw();
      };
      tr.querySelector('.row-delete').onclick = async (ev) => {
        ev.stopPropagation();
        if (!(await askYes('Delete the shot', `${t.label}: row ${im.n} leaves the plate.`, 'Delete'))) return;
        t.impacts = (t.impacts || []).filter(x => x.n !== im.n);
        t.impacts.forEach((x, i) => { x.n = i + 1; });
        await save(true); renderLists(); renderResults(); draw();
      };
      // steel shot rows can be dragged up/down to reorder the hits as they were recorded
      tr.addEventListener('mousedown', (ev) => {
        if (ev.button !== 0 || ev.target.closest('button, .shotCell, .incl, .row-delete-cell, .row-delete')) return;
        const startY = ev.clientY;
        let active = false;
        const clear = () => document.querySelectorAll('#impacts tbody tr').forEach(r => r.classList.remove('drag-over'));
        const onMove = (mv) => {
          if (!active) {
            if (Math.abs(mv.clientY - startY) < 5) return;
            active = true;
            tr.classList.add('row-dragging');
            document.body.classList.add('row-reordering');
          }
          clear();
          const under = document.elementFromPoint(mv.clientX, mv.clientY);
          const row = under && under.closest('#impacts tbody tr');
          if (row && row !== tr) row.classList.add('drag-over');
        };
        const onUp = async (up) => {
          window.removeEventListener('mousemove', onMove);
          window.removeEventListener('mouseup', onUp);
          clear();
          tr.classList.remove('row-dragging');
          document.body.classList.remove('row-reordering');
          if (!active) return;
          if (up.preventDefault) up.preventDefault();
          const under = document.elementFromPoint(up.clientX, up.clientY);
          const row = under && under.closest('#impacts tbody tr');
          if (!row || row === tr) return;
          const toN = Number(row.dataset.n);
          const from = (t.impacts || []).findIndex(x => x.n === im.n);
          if (from < 0) return;
          const after = up.clientY > row.getBoundingClientRect().top + row.getBoundingClientRect().height / 2;
          const [moved] = t.impacts.splice(from, 1);
          const targetIdx = t.impacts.findIndex(x => x.n === toN);
          if (targetIdx < 0) { t.impacts.splice(from, 0, moved); return; }
          const at = after ? targetIdx + 1 : targetIdx;
          t.impacts.splice(at, 0, moved);
          t.impacts.forEach((x, i) => { x.n = i + 1; });
          await save(true); renderLists(); renderResults(); draw();
          setHint(`${t.label}: row moved to ${at + 1}`);
        };
        window.addEventListener('mousemove', onMove);
        window.addEventListener('mouseup', onUp);
      });
      tb.appendChild(tr);
      continue;
    }
    tr.innerHTML = `<td>${im.n}</td>
      <td class="shotCell ${linked ? 'linked' : unlinked ? 'unlinked' : 'implicit'}"
          title="${linked ? `this hole reads shot ${im.datasetShot} — click to unlink it`
        : unlinked ? 'unlinked: this hole reads no shot — click to read the range again'
          : 'from the target’s first shot — drag a Chronograph Mappings row here to link one'} (${assoc})">${reads || '–'}</td>
      <td><input class="cell time" value="${sv?.time ? fmtTime(sv.time) : ''}" placeholder="${timePref() === '12h' ? '7:50:55 AM' : '07:50:55'}" title="${assoc}"></td>
      <td><input class="cell velocity" value="${sv?.velocity_mps != null ? fmt('velocity', sv.velocity_mps, false) : ''}"
                 placeholder="${velUnit.id}" title="${assoc}"></td>
      <td>${fmt('length', im.x_mm, false)}</td><td>${fmt('length', im.y_mm)}</td>
      <td class="incl">${im.ignored ? '' : '✓'}</td>
      <td class="row-delete-cell"><span class="row-delete" title="Delete this shot">−</span></td>`;
    tr.dataset.n = String(im.n);
    if (im.ignored) tr.classList.add('excluded');

    // A hole's time and speed can be typed in, or come from the Chronograph Mappings list: dragging a shot onto
    // the row links the hole to it (and the typed values make way for the session's own).
    const timeCell = tr.querySelector('input.time');
    const velCell = tr.querySelector('input.velocity');
    timeCell.onclick = (ev) => ev.stopPropagation();
    velCell.onclick = (ev) => ev.stopPropagation();
    timeCell.onchange = async () => {
      const value = timeCell.value.trim();
      let parsed;
      if (value) {
        parsed = parseClock(value);
        if (!parsed) {
          setHint(timePref() === '12h' ? 'time should look like 7:50:55 AM' : 'time should look like 07:50:55');
          timeCell.value = sv?.time ? fmtTime(sv.time) : '';
          return;
        }
      }
      im.time = parsed;
      delete im.dataset;
      im.datasetShot = -1; // typed in by hand: it no longer reads the session for this hole
      await save(true); renderLists(); draw(); renderResults();
    };
    velCell.onchange = async () => {
      const v = parseFloat(velCell.value.replace(',', '.'));
      im.velocity_mps = Number.isNaN(v) ? undefined : (v - (velUnit.offset || 0)) / velUnit.factor;
      delete im.dataset;
      im.datasetShot = -1;
      await save(true); renderLists(); draw(); renderResults();
    };

    // a shot belongs to one hole only: moving it means unlinking the hole that has it
    tr.querySelector('.shotCell').onclick = async (ev) => {
      ev.stopPropagation();
      if (linked) {
        im.datasetShot = -1;
        delete im.dataset;
        im.time = undefined;
        im.velocity_mps = undefined;
        setHint(`hole ${im.n} no longer reads shot ${reads} — its time and velocity are gone`);
      } else if (unlinked) {
        const implicit = t.firstShot ? t.firstShot + im.n - 1 : 0;
        const defaultDs = String(t.dataset || '');
        if (defaultDs && implicit > 0) {
          const owner = shotOwnersMap(defaultDs, t).get(implicit);
          if (owner) {
            setHint(`shot ${implicit} is already assigned to ${shotOwnerLabel(owner)} — leave this hole unlinked or link a free shot`);
            return;
          }
          const own = (t.impacts || []).find(x => x.n !== im.n
            && String(impactDatasetId(t, x)) === defaultDs && effectiveShot(t, x) === implicit);
          if (own) {
            setHint(`shot ${implicit} already belongs to hole ${own.n} — leave this hole unlinked or link a free shot`);
            return;
          }
        }
        if (defaultDs) im.dataset = defaultDs; else delete im.dataset;
        im.datasetShot = 0;
        setHint(`hole ${im.n} reads the target's shots again`);
      } else {
        setHint('this hole reads the target’s range — drag a Chronograph Mappings row here to link a shot');
        return;
      }
      await save(true); renderLists(); renderResults(); draw();
    };

    // hovering a shot record shows its energy and power factor (calculated from its velocity and
    // the target's bullet mass, or the values the chronograph file itself carries)
    tr.addEventListener('mouseenter', () => {
      showShotPop(tr, sv);
      highlightChronoFile(reads ? String(imDs?.id || '') : '', true);
    });
    tr.addEventListener('mouseleave', () => {
      hideShotPop();
      highlightChronoFile('', false);
    });

    // over shot, time or velocity: light the record this hole reads in the Chronograph Mappings list on the left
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
  if (t && (overlayShown(t, 'group') || overlayShown(t, 'chrono'))) draw();
}

// ---------- environmental device logs kept in this entry's <device>/ folder ----------

// weatherDeviceVersionAt returns the model/version from Settings whose change date is the latest
// on or before date (yyyy-mm-dd); null when none has been recorded yet.
function weatherDeviceVersionAt(device, date) {
  const list = state.cfg?.weatherDevices?.[device];
  if (!Array.isArray(list) || !date) return null;
  let best = null;
  for (const v of list) {
    if (!v || !v.date) continue;
    if (v.date <= date && (!best || v.date > best.date)) best = v;
  }
  return best;
}

async function loadWeatherFiles() {
  if (!state.dir) { state.weatherFiles = []; state.weatherName = ''; state.weatherLog = null; return; }
  const dev = state.weatherDevice;
  try {
    const res = await api(`/api/kestrel-files/${encodeURIComponent(state.dir)}?device=${encodeURIComponent(dev)}`);
    state.weatherFiles = Array.isArray(res.files) ? res.files : [];
  } catch { state.weatherFiles = []; }
  const names = state.weatherFiles.map(f => f.name);
  if (state.weatherName && !names.includes(state.weatherName)) { state.weatherName = ''; state.weatherLog = null; }
  if (!state.weatherName && names.length) state.weatherName = names[0];
  if (state.weatherName) await loadWeatherLog(state.weatherName);
  else state.weatherLog = null;
}

async function loadWeatherLog(name) {
  if (!name) { state.weatherName = ''; state.weatherLog = null; return; }
  const dev = state.weatherDevice;
  try {
    const res = await api(`/api/kestrel/${encodeURIComponent(state.dir)}?name=${encodeURIComponent(name)}&device=${encodeURIComponent(dev)}`);
    state.weatherName = name;
    state.weatherLog = res.log || null;
  } catch (err) {
    state.weatherLog = null;
    setHint('could not read environmental log: ' + err.message);
  }
}

function weatherReadingLabel(r) {
  const bits = [];
  const stamp = `${r.date ? r.date + ' ' : ''}${String(r.time || '').slice(0, 5)}`.trim();
  if (stamp) bits.push(stamp);
  if (r.temperature_C != null) bits.push(fmt('temperature', r.temperature_C));
  if (r.humidity_percent != null) bits.push(trim(r.humidity_percent, 1) + ' %');
  if (r.airPressure_hpa != null) bits.push(fmt('pressure', r.airPressure_hpa));
  if (r.wind_mps != null) bits.push(fmt('wind', r.wind_mps));
  return bits.join(' · ') || 'reading';
}

// The first chronograph shot time recorded in the entry, or '' when there is none.
function firstChronoShotTime() {
  for (const ds of state.doc?.entry?.datasets || []) {
    for (const shot of ds.shots || []) {
      if (shot.time) return String(shot.time);
    }
  }
  return '';
}

// nearestWeatherIndex picks the reading closest to the entry date and the first shot time (or
// 12:00 when there are no chrono shots), so the right timestamp starts selected.
function nearestWeatherIndex(readings) {
  const entryDate = state.doc?.entry?.date || '';
  const time = firstChronoShotTime() || '12:00:00';
  const target = Date.parse(`${entryDate}T${time}`);
  let best = 0, bestDiff = Infinity;
  readings.forEach((r, i) => {
    const ts = Date.parse(`${r.date || entryDate}T${r.time}`);
    if (!Number.isFinite(ts)) return;
    const diff = Number.isFinite(target) ? Math.abs(ts - target) : i;
    if (diff < bestDiff) { best = i; bestDiff = diff; }
  });
  return best;
}

async function applyWeatherReading(r) {
  const e = state.doc?.entry;
  if (!e || !r) return;
  const device = state.weatherDevice;
  const when = r.date || e.date || '';
  const key = `${device}/${state.weatherName}`;
  const meta = state.weatherMeta?.[key] || null;
  const v = meta && (meta.model || meta.version) ? meta : weatherDeviceVersionAt(device, when);
  e.conditions = e.conditions || {};
  const c = e.conditions;
  if (r.temperature_C != null) c.temperature_C = r.temperature_C;
  if (r.airPressure_hpa != null) c.airPressure_hpa = r.airPressure_hpa;
  if (r.humidity_percent != null) c.humidity_percent = r.humidity_percent;
  if (r.wind_mps != null) c.wind_mps = r.wind_mps;
  if (r.wind_direction_deg != null) {
    c.windDirection_deg = r.wind_direction_deg;
    c.windReference = 'compass';
  }
  if (r.altitude_m != null && e.location && e.location.altitude_m == null) e.location.altitude_m = r.altitude_m;
  // record which meter and model/version produced this reading in the entry file
  const ws = {
    device,
    file: `${device}/${state.weatherName}`,
    readingTime: `${r.date || e.date || ''}T${r.time || ''}`,
  };
  if (v && v.model) ws.model = v.model;
  if (v && v.version) ws.version = v.version;
  if (v && v.date) ws.versionDate = v.date;
  c.weatherSource = ws;
  await save(true);
  renderResults();
  const ver = [v?.model, v?.version].filter(Boolean).join(' ');
  setHint(`${weatherDeviceName(device)} reading ${weatherReadingLabel(r)} applied to Conditions${ver ? ' · ' + ver : ''}`);
}

async function afterWeatherImport(res, meta) {
  const device = res.device || state.weatherDevice || 'kestrel';
  state.weatherDevice = device;
  state.weatherName = res.name || '';
  state.weatherLog = res.log || null;
  if (meta && (meta.model || meta.version)) {
    state.weatherMeta[`${device}/${state.weatherName}`] = {
      model: meta.model || '',
      version: meta.version || '',
      date: meta.date || state.doc?.entry?.date || '',
    };
  }
  try {
    const list = await api(`/api/kestrel-files/${encodeURIComponent(state.dir)}?device=${encodeURIComponent(device)}`);
    state.weatherFiles = Array.isArray(list.files) ? list.files : [];
  } catch { /* keep what we have */ }
  renderResults();
  const n = (res.log?.readings || []).length;
  setHint(`${weatherDeviceName(device)} log ${res.name} imported (${n} reading${n === 1 ? '' : 's'}) into ${device}/`);
}

// askWeatherUpload asks for the device and, optionally, the make/model/version at upload time;
// blank fields mean "use the version in effect in Settings for the entry date".
function askWeatherUpload() {
  return new Promise((resolve) => {
    const dialog = el('weather-upload');
    const devSel = el('weather-upload-device');
    const modelInput = el('weather-upload-model');
    const versionInput = el('weather-upload-version');
    const note = el('weather-upload-default');
    devSel.innerHTML = '';
    for (const [id, label] of WEATHER_DEVICES) {
      const o = document.createElement('option');
      o.value = id; o.textContent = label;
      devSel.appendChild(o);
    }
    devSel.value = WEATHER_DEVICES.some(([id]) => id === state.weatherDevice) ? state.weatherDevice : 'kestrel';
    modelInput.value = '';
    versionInput.value = '';
    const entryDate = state.doc?.entry?.date || '';
    const refresh = () => {
      const dev = devSel.value;
      const dv = weatherDeviceVersionAt(dev, entryDate);
      const def = dv ? [dv.model, dv.version].filter(Boolean).join(' ') : '';
      note.textContent = `Blank make/model or version uses Settings ▸ Behaviour ▸ Weather device versions for ${entryDate ? fmtDate(entryDate) : 'the entry date'}: ${def || 'not recorded yet'}${dv?.date ? ` (from ${fmtDate(dv.date)})` : ''}.`;
      modelInput.placeholder = dv?.model || 'e.g. Kestrel 5700 Elite, Mini All-in-One, ACE';
      versionInput.placeholder = dv?.version || 'e.g. firmware / app version';
    };
    devSel.onchange = refresh;
    refresh();
    const end = () => {
      dialog.removeEventListener('close', end);
      if (dialog.returnValue !== 'ok') { resolve(null); return; }
      resolve({
        device: devSel.value,
        model: modelInput.value.trim(),
        version: versionInput.value.trim(),
        date: entryDate,
      });
    };
    dialog.returnValue = '';
    dialog.addEventListener('close', end);
    dialog.showModal();
    modelInput.focus();
  });
}

async function pickWeatherFile() {
  if (!state.dir) {
    await showMessage('No entry yet', 'Add or open an entry first, then import an environmental log.');
    return;
  }
  const meta = await askWeatherUpload();
  if (!meta) return;
  const native = napi();
  if (!native) {
    state.weatherPendingMeta = meta;
    el('kestrel-file').click();
    return;
  }
  try {
    const path = await native.PickFile('kestrel');
    if (!path) return;
    const res = await postPath('/api/kestrel-path/' + encodeURIComponent(state.dir), { path, device: meta.device });
    await afterWeatherImport(res, meta);
  } catch (err) { setHint('could not import the environmental log: ' + err.message); }
}

async function deleteWeatherFile(name) {
  if (!name) return;
  const device = state.weatherDevice;
  if (!(await askYes('Remove the environmental log', `${name} leaves ${device}/ in this entry.`, 'Remove'))) return;
  try {
    const res = await api(`/api/kestrel-file/${encodeURIComponent(state.dir)}?name=${encodeURIComponent(name)}&device=${encodeURIComponent(device)}`, { method: 'DELETE' });
    state.weatherFiles = Array.isArray(res.files) ? res.files : [];
    delete state.weatherMeta[`${device}/${name}`];
    if (state.weatherName === name) { state.weatherName = ''; state.weatherLog = null; }
    await loadWeatherFiles();
    renderResults();
    setHint('removed environmental log ' + name);
  } catch (err) { setHint('could not remove the environmental log: ' + err.message); }
}

function renderConditions() {
  const cond = state.doc?.entry?.conditions || {};
  const rows = [
    ['temperature', 'temperature_C', 'Temperature'],
    ['pressure', 'airPressure_hpa', 'Air pressure'],
    [null, 'humidity_percent', 'Humidity'],
    ['wind', 'wind_mps', 'Wind speed'],
    ['direction', 'windDirection_deg', 'Wind direction'],
    ['direction', 'shootingDirection_deg', 'Shooting dir'],
    ['direction', 'inclination_deg', 'Inclination ±'],
  ];
  // the public weather lookup: fills the entry Conditions from Open-Meteo for the entry date and
  // coordinates, at the hour nearest the first chronograph shot time (or 12:00 when there is none)
  const weatherLookup = async () => {
    const e = state.doc?.entry;
    const lat = e?.location?.latitude, lon = e?.location?.longitude;
    if (typeof lat !== 'number' || typeof lon !== 'number' || !Number.isFinite(lat) || !Number.isFinite(lon)) {
      setHint('enter a latitude and longitude on the Entry card first');
      return;
    }
    if (!e.date) { setHint('the entry has no date'); return; }
    let at = '';
    for (const ds of e.datasets || []) {
      for (const shot of ds.shots || []) {
        if (shot.time) { at = String(shot.time).slice(0, 5); break; }
      }
      if (at) break;
    }
    try {
      const res = await api(`/api/weather?lat=${encodeURIComponent(lat)}&lon=${encodeURIComponent(lon)}&date=${encodeURIComponent(e.date)}${at ? `&time=${encodeURIComponent(at)}` : ''}`);
      e.conditions = e.conditions || {};
      const c = e.conditions;
      if (res.temperature_C != null) c.temperature_C = res.temperature_C;
      if (res.airPressure_hpa != null) c.airPressure_hpa = res.airPressure_hpa;
      if (res.humidity_percent != null) c.humidity_percent = res.humidity_percent;
      if (res.wind_mps != null) c.wind_mps = res.wind_mps;
      if (res.wind_direction_deg != null) {
        c.windDirection_deg = res.wind_direction_deg;
        c.windReference = 'compass';
      }
      if (res.elevation_m != null && e.location && e.location.altitude_m == null) {
        e.location.altitude_m = res.elevation_m;
      }
      await save(true);
      renderResults();
      const when = res.time ? ` at ${String(res.time).slice(11, 16)}` : '';
      setHint(`weather${when} for ${e.date} from ${res.source || 'Open-Meteo'} filled into Conditions`);
    } catch (err) {
      setHint('could not look up weather: ' + (err?.message || err));
    }
  };
  const box = el('card-conditions');
  box.innerHTML = '';
  const head = document.createElement('h3');
  head.textContent = 'Conditions';
  const weatherBtn = document.createElement('button');
  weatherBtn.type = 'button'; weatherBtn.className = 'mini';
  weatherBtn.id = 'btn-conditions-weather';
  weatherBtn.textContent = 'get weather';
  weatherBtn.style.marginLeft = 'auto';
  weatherBtn.title = 'Look up temperature, humidity, pressure and wind for the entry\'s date and latitude/longitude (Open-Meteo historical weather)';
  weatherBtn.onclick = () => weatherLookup();
  head.appendChild(weatherBtn);
  box.appendChild(head);
  const dl = document.createElement('dl');
  for (const [qid, key, label] of rows) {
    const u = qid ? unitOf(qid) : { id: '%', factor: 1, offset: 0, decimals: 2 };
    const dt = document.createElement('dt'); dt.textContent = label;
    const dd = document.createElement('dd');
    const inp = document.createElement('input');
    inp.type = 'number'; inp.step = 'any';
    const base = cond[key];
    if (qid) {
      inp.value = base == null ? '' : trim(base * u.factor + (u.offset || 0), u.decimals);
    } else {
      inp.min = '0'; inp.max = '100'; inp.placeholder = '0–100'; inp.title = 'Relative humidity %';
      inp.value = base == null ? '' : trim(base, 2);
    }
    inp.onchange = async () => {
      const val = parseFloat(inp.value);
      if (!qid) {
        if (Number.isNaN(val)) delete cond[key];
        else if (val < 0 || val > 100) {
          setHint('humidity should be between 0 and 100 %');
          inp.value = base == null ? '' : trim(base, 2);
          return;
        } else cond[key] = val;
        state.doc.entry.conditions = cond;
        await save(true);
        return;
      }
      if (Number.isNaN(val)) delete cond[key];
      else cond[key] = (val - (u.offset || 0)) / u.factor;
      state.doc.entry.conditions = cond;
      await save(true);
    };
    if (!qid) {
      const pct = document.createElement('span');
      pct.textContent = '%';
      pct.className = 'hint';
      dd.append(inp, pct);
      dl.append(dt, dd);
      continue;
    }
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

  // Environmental device logs stored with the entry (<device>/<file>): choose the device and
  // file, upload/remove it, and apply one of its timestamped readings to this entry's Conditions.
  {
    const dtDev = document.createElement('dt'); dtDev.textContent = 'device';
    const ddDev = document.createElement('dd');
    const devSel = document.createElement('select');
    devSel.id = 'weather-device';
    devSel.title = 'Environmental meter source';
    devSel.style.flex = '1';
    for (const [id, label] of WEATHER_DEVICES) {
      const o = document.createElement('option');
      o.value = id; o.textContent = label;
      if (id === state.weatherDevice) o.selected = true;
      devSel.appendChild(o);
    }
    devSel.onchange = async () => {
      state.weatherDevice = devSel.value;
      state.weatherName = ''; state.weatherLog = null;
      await loadWeatherFiles();
      renderConditions();
    };
    ddDev.append(devSel);
    dl.append(dtDev, ddDev);

    const dt = document.createElement('dt'); dt.textContent = 'Environmental';
    const dd = document.createElement('dd');
    const fileSel = document.createElement('select');
    fileSel.title = `Environmental logs in this entry's ${state.weatherDevice}/ folder`;
    fileSel.style.flex = '1';
    const none = document.createElement('option');
    none.value = ''; none.textContent = '— no file —';
    fileSel.appendChild(none);
    for (const f of state.weatherFiles || []) {
      const o = document.createElement('option');
      o.value = f.name; o.textContent = f.name;
      if (f.name === state.weatherName) o.selected = true;
      fileSel.appendChild(o);
    }
    fileSel.onchange = async () => {
      state.weatherName = fileSel.value;
      state.weatherLog = null;
      if (state.weatherName) await loadWeatherLog(state.weatherName);
      renderConditions();
    };
    const addBtn = document.createElement('button');
    addBtn.type = 'button'; addBtn.className = 'mini'; addBtn.textContent = '+';
    addBtn.id = 'btn-add-kestrel';
    addBtn.title = "Import an environmental log (Kestrel LiNK, Calypso Anemotracker or VORTEX/GeoBallistics CSV) into this entry";
    addBtn.onclick = () => pickWeatherFile();
    const delBtn = document.createElement('button');
    delBtn.type = 'button'; delBtn.className = 'mini'; delBtn.textContent = '−';
    delBtn.id = 'btn-del-kestrel';
    delBtn.title = `Remove the selected log from ${state.weatherDevice}/`;
    delBtn.disabled = !state.weatherName;
    delBtn.onclick = () => { if (state.weatherName) deleteWeatherFile(state.weatherName); };
    dd.append(fileSel, addBtn, delBtn);
    dl.append(dt, dd);

    const log = state.weatherLog;
    if (log && Array.isArray(log.readings) && log.readings.length) {
      const dt2 = document.createElement('dt'); dt2.textContent = 'reading';
      const dd2 = document.createElement('dd');
      const rsel = document.createElement('select');
      rsel.id = 'kestrel-reading';
      rsel.title = 'Choose the log reading to apply to Conditions (the one nearest the first shot time is preselected)';
      rsel.style.flex = '1';
      log.readings.forEach((r, i) => {
        const o = document.createElement('option');
        o.value = String(i);
        o.textContent = weatherReadingLabel(r);
        rsel.appendChild(o);
      });
      rsel.value = String(nearestWeatherIndex(log.readings));
      const apply = document.createElement('button');
      apply.type = 'button'; apply.className = 'mini'; apply.textContent = 'apply';
      apply.id = 'btn-apply-kestrel';
      apply.title = "Apply the selected reading to this entry's Conditions";
      apply.onclick = () => applyWeatherReading(log.readings[Number(rsel.value)]);
      dd2.append(rsel, apply);
      dl.append(dt2, dd2);
    }
  }

  box.appendChild(dl);
}

// ---------- the rifle library (rifles.json beside config.json and index.json) ----------

const rifleBy = (id) => (state.rifles || []).find(r => r.id === id) || null;

// riflePhotoURL builds the URL for a photo stored in the rifle's own photos/ folder.
function riflePhotoURL(r, rel) {
  const dir = r?.dir || '';
  const name = String(rel || '').split('/').pop();
  return `/rifle-photo/${encodeURIComponent(dir)}/${encodeURIComponent(name)}?t=${Date.now()}`;
}

async function loadRifles() {
  try { state.rifles = await api('/api/rifles'); } catch { state.rifles = []; }
  if (!Array.isArray(state.rifles)) state.rifles = [];
}

// loadPropellants reads the active propellant library (ChamberSim JSON or GRT SQLite). No
// readable library just leaves the powder fields as manual text.
async function loadPropellants() {
  try {
    const res = await api('/api/propellants');
    state.propellants = Array.isArray(res.propellants) ? res.propellants : [];
    state.propellantSource = res.source || '';
  } catch { state.propellants = []; state.propellantSource = ''; }
}

// loadProjectiles reads the active projectile library (ChamberSim JSON, GRT/GMP XML or
// GRT SQLite). No readable library just leaves the bullet fields as manual entries.
async function loadProjectiles() {
  try {
    const res = await api('/api/projectiles');
    state.projectiles = Array.isArray(res.projectiles) ? res.projectiles : [];
    state.projectileSource = res.source || '';
  } catch { state.projectiles = []; state.projectileSource = ''; }
}

// loadCalibers reads the active caliber library (ChamberSim JSON, GRT XML or GRT SQLite) so a
// cartridge name (6.5 Creedmoor) can be related to its bullet groove diameter (6.71 mm) when its
// bore diameter (6.5 mm) is typed.
async function loadCalibers() {
  try {
    const res = await api('/api/calibers');
    state.calibers = Array.isArray(res.calibers) ? res.calibers : [];
    state.caliberSource = res.source || '';
  } catch { state.calibers = []; state.caliberSource = ''; }
}

async function loadLoadLibraries() {
  await Promise.all([loadPropellants(), loadProjectiles(), loadCalibers()]);
}

const powderLibrary = () => state.propellants || [];
const powderLibraryMakes = () => [...new Set(powderLibrary().map(p => p.mname).filter(Boolean))]
  .sort((a, b) => String(a).localeCompare(String(b)));
const powderLibraryModels = (make) => [...new Set(powderLibrary()
  .filter(p => String(p.mname || '').toLowerCase() === String(make || '').toLowerCase())
  .map(p => p.pname).filter(Boolean))].sort((a, b) => String(a).localeCompare(String(b)));
function powderLibraryRecord(make, model) {
  const m = String(make || '').toLowerCase(), n = String(model || '').toLowerCase();
  return powderLibrary().find(p => String(p.mname || '').toLowerCase() === m && String(p.pname || '').toLowerCase() === n) || null;
}

const bulletLibrary = () => state.projectiles || [];
// The catalog's gdia is a bullet groove diameter (6.71 mm for .264), while the target's bullet
// diameter may be the cartridge's bore diameter as printed (6.5 mm for 6.5 Creedmoor). Resolve
// that through ChamberSim's caliber library so the same bullet family still matches.
const BULLET_DIAMETER_TOL = 0.013;
const normalizeCaliberName = (s) => String(s || '').toLowerCase().replace(/[\s.\-_/]+/g, '');
// abbreviations/typos the ChamberSim/GRT caliber names do not carry as altname
const CALIBER_ALIASES = {
  '65cm': '65creedmoor', '65creedmore': '65creedmoor', '65creedmoore': '65creedmoor',
  '6cm': '6mmcreedmoor', '6mmcm': '6mmcreedmoor',
  '6mmcreedmore': '6mmcreedmoor', '6mmcreedmoore': '6mmcreedmoor',
};
function caliberForTarget(t) {
  let want = normalizeCaliberName(t?.caliber);
  if (!want) return null;
  want = CALIBER_ALIASES[want] || want;
  for (const c of state.calibers || []) {
    const names = [c.cipname, ...String(c.altname || '').split(/[,;]/)].map(normalizeCaliberName).filter(Boolean);
    if (names.includes(want)) return c;
  }
  return null;
}
// caliberKey compares two cartridge designations: resolve through the caliber library / aliases
// first so "6.5 CM" and "6.5 Creedmoor" compare equal.
function caliberKey(name) {
  const c = caliberForTarget({ caliber: name });
  if (c) return normalizeCaliberName(c.cipname);
  const n = normalizeCaliberName(name);
  return CALIBER_ALIASES[n] || n;
}
// targetLoadHasValues says whether a target's load carries anything entered or imported beyond
// the rifle's own barrel/twist and the source tag (used to decide whether a rifle change with a
// different caliber has load fields to clear).
function targetLoadHasValues(t) {
  const L = t?.load;
  if (!L) return false;
  const rifleOnly = new Set(['source', 'barrelLength_mm', 'twistLength_mm']);
  return Object.entries(L).some(([k, v]) => {
    if (rifleOnly.has(k)) return false;
    if (v == null || v === '' || v === false) return false;
    if (typeof v === 'number' && v === 0) return false;
    if (Array.isArray(v)) return v.length > 0;
    if (typeof v === 'object') return Object.keys(v).length > 0;
    return true;
  });
}
function canonicalCaliberName(name) {
  const raw = String(name || '').trim();
  const c = caliberForTarget({ caliber: raw });
  return c ? String(c.cipname || raw).trim() : raw;
}
// cartridgeSwitchAction decides what changing a target's cartridge (by rifle or by caliber)
// means for the existing load fields: "same" keeps them without question; "clear" says there is
// nothing to lose (or the caller should reset); an actual different cartridge with load data
// asks the three-way Keep/Clear/Cancel question, defaulting to keeping for custom/unrecognised
// calibers so nothing is wiped silently.
async function cartridgeSwitchAction(t, oldName, newName, kind) {
  const oldTrim = String(oldName || '').trim();
  const newTrim = String(newName || '').trim();
  if (!oldTrim || !newTrim) return 'keep';
  const oldKey = caliberKey(oldTrim), newKey = caliberKey(newTrim);
  if (oldKey && newKey && oldKey === newKey) return 'same';
  if (!targetLoadHasValues(t)) return 'clear';
  const oldRec = caliberForTarget({ caliber: oldTrim });
  const newRec = caliberForTarget({ caliber: newTrim });
  const oldLabel = oldRec ? String(oldRec.cipname || oldTrim) : oldTrim;
  const newLabel = newRec ? String(newRec.cipname || newTrim) : newTrim;
  const bothKnown = !!(oldRec && newRec);
  const which = kind === 'rifle' ? 'selected rifle' : 'selected caliber';
  let title, text;
  if (bothKnown) {
    title = kind === 'rifle' ? 'Rifle caliber differs' : 'Caliber differs';
    const diaOld = caliberBulletDiameterMm(oldRec), diaNew = caliberBulletDiameterMm(newRec);
    const shareNote = diaOld > 0 && diaNew > 0 && Math.abs(diaOld - diaNew) <= 0.05
      ? ' These cartridges only share a bullet diameter; their cases, volumes and charges are different.'
      : ' Their cases, volumes and charges are different.';
    text = `This target's load is for ${oldLabel}; the ${which} is ${newLabel}.${shareNote}`;
  } else {
    title = 'Caliber not recognised';
    text = `This target's caliber "${oldLabel}" is custom or not in the caliber library; the ${which} is ${newLabel}. Keeping the load fields is the safe default.`;
  }
  return askCartridgeAction(title, text);
}
// matchingRifleForLoad finds the rifle profile matching a load file's cartridge (preferring the
// file's gun name when several profiles share a caliber).
function matchingRifleForLoad(caliber, gunName) {
  const key = caliberKey(caliber);
  if (!key) return null;
  const matches = (state.rifles || []).filter(r => r.caliber && caliberKey(r.caliber) === key)
    .sort((a, b) => String(a.name || '').localeCompare(String(b.name || '')));
  if (!matches.length) return null;
  const want = String(gunName || '').trim().toLowerCase();
  if (want) {
    const byName = matches.find(r => String(r.name || '').trim().toLowerCase() === want);
    if (byName) return byName;
  }
  return matches.length === 1 ? matches[0] : null;
}
// changeLoadCaliber applies a Load-card caliber selection: canonicalizes the name, unlinks a
// rifle of another cartridge, clears or keeps the load fields per the chosen action, and fills
// the bullet diameter from the caliber library when the cartridge is known.
async function changeLoadCaliber(t, newName) {
  const oldName = String(t.caliber || '').trim();
  const newTrim = String(newName || '').trim();
  const action = await cartridgeSwitchAction(t, oldName, newTrim, 'caliber');
  if (action === 'cancel') { renderLoad(); return; }
  const rec = caliberForTarget({ caliber: newTrim });
  const stored = rec ? String(rec.cipname || newTrim).trim() : newTrim;
  const linked = t.gun?.id ? rifleBy(t.gun.id) : null;
  if (linked && stored && linked.caliber && caliberKey(linked.caliber) !== caliberKey(stored)) {
    t.gun = { name: linked.name || '' };
    if (t.load) { delete t.load.barrelLength_mm; delete t.load.twistLength_mm; }
  }
  t.caliber = stored;
  if (action === 'clear') {
    t.load = { source: 'manual' };
    if (rec) {
      const dia = caliberBulletDiameterMm(rec);
      t.bulletDiameter_mm = dia > 0 ? dia : 0;
    }
  } else if (rec) {
    // choosing a library caliber always fills the bullet diameter from the cartridge
    const dia = caliberBulletDiameterMm(rec);
    if (dia > 0) t.bulletDiameter_mm = dia;
  }
  await save(true);
  renderResults(); draw();
  setHint(`${t.label}: caliber ${stored || 'cleared'}`);
}
// caliberBulletDiameterMm is the bullet diameter for a cartridge: its groove diameter c_Z, or
// the CIP bullet diameter G1 for records without c_Z (e.g. 6 mm Creedmoor = 6.17 mm).
function caliberBulletDiameterMm(c) {
  const z = Number(c?.c_Z);
  if (z > 0) return z;
  const g1 = Number(c?.G1);
  return g1 > 0 ? g1 : 0;
}
// bulletDiameterCandidates lists the catalog diameters to match. The target's own bullet diameter
// drives first; a bore value is completed with the cartridge's groove diameter. When the target
// has no diameter yet, the selected rifle's stored diameter drives it, else the target caliber's
// library diameter. With none of those, the list is empty and every model of the make is offered.
function bulletDiameterCandidates(t) {
  const out = [];
  const add = (v) => {
    const n = Number(v);
    if (n > 0 && Number.isFinite(n) && !out.some(x => Math.abs(x - n) <= BULLET_DIAMETER_TOL)) out.push(n);
  };
  const d = Number(t?.bulletDiameter_mm);
  const c = caliberForTarget(t);
  const groove = c ? caliberBulletDiameterMm(c) : 0;
  const rifle = t?.gun?.id ? rifleBy(t.gun.id) : null;
  const rifleDia = Number(rifle?.bulletDiameter_mm);
  if (d > 0) {
    add(d);
    if (c && groove > 0) {
      const bore = Number(c.c_F);
      if (bore > 0 && Math.abs(bore - d) <= BULLET_DIAMETER_TOL) add(groove);
    }
  } else if (rifleDia > 0) {
    add(rifleDia);
  } else if (groove > 0) {
    add(groove);
  }
  return out;
}
function bulletMatchesDiameter(p, diameters) {
  const list = (Array.isArray(diameters) ? diameters : [diameters])
    .map(Number).filter((v) => Number.isFinite(v) && v > 0);
  if (!list.length) return true;
  const g = Number(p?.gdia);
  return g > 0 && list.some(d => Math.abs(g - d) <= BULLET_DIAMETER_TOL);
}
const bulletLibraryForMake = (make, diameters = []) => {
  const m = String(make || '').toLowerCase();
  if (!m) return [];
  return bulletLibrary().filter(p => String(p.mname || '').toLowerCase() === m
    && bulletMatchesDiameter(p, diameters));
};
const bulletLibraryMakes = () => [...new Set(bulletLibrary().map(p => p.mname).filter(Boolean))]
  .sort((a, b) => String(a).localeCompare(String(b)));
const bulletLibraryModels = (make, diameters = []) => [...new Set(bulletLibraryForMake(make, diameters)
  .map(p => p.pname).filter(Boolean))].sort((a, b) => String(a).localeCompare(String(b)));
const bulletLibraryMasses = (make, model, diameters = []) => [...new Set(bulletLibraryForMake(make, diameters)
  .filter(p => String(p.pname || '').toLowerCase() === String(model || '').toLowerCase())
  .map(p => Number(p.gmass)).filter((v) => v > 0))].sort((a, b) => a - b);
function bulletLibraryRecord(make, model, mass = null, diameters = []) {
  const n = String(model || '').toLowerCase();
  const matches = bulletLibraryForMake(make, diameters)
    .filter(p => String(p.pname || '').toLowerCase() === n);
  if (mass == null) return matches.length === 1 ? matches[0] : null;
  const want = Number(mass);
  return matches.find((p) => Math.abs(Number(p.gmass) - want) < 0.05) || null;
}

// configUnit is the unit Settings sets as the default for a quantity (the rifle library is not
// tied to one entry, so it uses config.json's defaults, with each rifle's own override on top).
function configUnit(quantity) {
  const q = quantityById(quantity);
  const choices = q.choices || [];
  const chosen = state.cfg?.units?.[quantity];
  return choices.find(c => c.id === chosen) || choices[0] || { factor: 1, offset: 0, decimals: 2, id: quantity };
}

// rifleUnit resolves one measured field's unit: the rifle's own override for that field, else the
// settings default. An old quantity-level override ('length', 'diameter') is migrated onto the
// fields that shared it, so changing barrel length later no longer drags twist rate with it.
const RIFLE_UNIT_FIELDS = {
  length: ['barrelLength_mm', 'twistRate_mm', 'scopeHeight_mm'],
  diameter: ['bulletDiameter_mm'],
};
function migrateRifleUnits(r) {
  if (!r || !r.units) return;
  for (const [quantity, fields] of Object.entries(RIFLE_UNIT_FIELDS)) {
    if (!r.units[quantity]) continue;
    for (const f of fields) if (!r.units[f]) r.units[f] = r.units[quantity];
    delete r.units[quantity];
  }
}
function rifleUnit(r, quantity, field = quantity) {
  const q = quantityById(quantity);
  const choices = q.choices || [];
  const own = r?.units?.[field] || (field !== quantity ? r?.units?.[quantity] : '');
  return (own && choices.find(c => c.id === own)) || configUnit(quantity);
}

// Clickable hints: the little (i) beside a field label opens a popover next to it. Add more by
// putting an entry in this map and passing its key to the row/num/text/sel helper.
const RIFLE_HINTS = {
  scopeHeight_mm: "A 39 mm (1.54 in) mount height means the centerline of your scope sits 39 mm (1.54 in) above the top of the Picatinny rail. Your actual sight height above bore (center of the bore to center of the scope) depends on your rifle's rail-to-bore distance:",
  scopeUnits: `How MOA Works

• Definition: One MOA is 1/60th of a degree (21,600 MOA in a full circle).
• Size at distance: It is ~1.047 inches (often rounded to 1 inch for rough estimates) at 100 yards, and ~2.9 cm at 100 meters. At 500 yards, 1 MOA equals roughly 5 inches.
• Turret clicks: Most MOA scopes click in 1/4 MOA increments (~0.26 inches at 100 yards, or ~0.7 cm at 100 meters), giving slightly finer clicks than standard MRAD turrets.
• Best fit: Traditional hunting, imperial units (yards and inches), and shooters whose gear and notes are already set up in MOA.

How MRAD Works

• Definition: Short for milliradian (often called "mils"), 1 MRAD is 1/1,000th of a radian and runs on a base-10 decimal system.
• Size at distance: It is 10 cm at 100 meters (1 meter at 1,000 meters), and ~3.6 inches at 100 yards.
• Turret clicks: Most MRAD scopes click in 0.1 MRAD increments—which equals 1 cm at 100 meters (or ~0.36 inches at 100 yards).
• Best fit: Metric environments, precision and long-range shooting, quick mental math, and holding over or calling corrections with a spotter.

Both are angular units: 1 MRAD is about 3.44 MOA, so the choice changes the turret numbers, not the shot.`,
  scopeMountCant_moa: `Scope mount cant refers to either an intentional downward tilt (MOA/MIL cant) built into a base or mount for long-range elevation, or an unintentional side-to-side tilt of the rifle/scope that shifts shots left or right. 
Intentional Cant (MOA / MRAD Mounts & Rails)

• How it works: A canted mount or rail angles the front of the scope slightly downward toward the barrel.
• Why use it: It frees up internal scope elevation travel so you can dial further for bullet drop at longer distances without bottoming out your turrets.
• Common values: 0 MOA is flat/level, while 20 MOA (roughly ~6 MRAD) is a popular step up for medium- to long-range shooting; higher cants (30–40+ MOA) are used for extreme distances.
• Watch-out: Make sure your scope still has enough downward adjustment left to zero comfortably at your closer ranges (like 100 m or yards). `,
};

// Hints for Load card fields (clickable i beside the label)
// OVERLAY_HINTS explains the two overlay cards' values — shown from the (i) next to the Group and
// Chronograph sections in Settings ▸ Overlay and the right-hand cards themselves.
const OVERLAY_HINTS = {
  group: `The Group overlay box shows the statistics of the shots counted on this target:

• shots: the number of shots (holes) counted on this target.
• ES (extreme spread): the largest centre-to-centre distance between two counted holes, and the same group size as an angle at the target distance (MOA or mil).
• W / H (width / height): the group's horizontal width and vertical height.
• MR (mean radius): the average distance of each counted hole from the group's centre.
• POI (point of impact): the group centre's position relative to the point of aim (x right/left, y high/low).
• ATZ (adjustment to zero): the direction and amount to dial (up/down and right/left) in the chosen ATZ unit.
• CEP (circular error probable): the radius around the group centre that would contain half the holes — a 50 % hit-radius estimate.

Right click to select/deselect which fields to include in the overlay box`,
  chronograph: `The Chronograph overlay box shows the speed statistics of the shots this target uses:

• shots: how many shot speeds are counted on this target.
• average: the mean of those speeds (average velocity).
• sd (n−1) (sample standard deviation): the spread around the average using n − 1; the usual chronograph SD.
• sd (n) (population standard deviation): the same spread treating the shots as the whole population (divide by n).
• spread (extreme spread): the fastest shot minus the slowest shot.
• tof (time to target): average flight time over the target's distance.
• s-t-s (supersonic→transonic): average distance and time from the muzzle to Mach 1.
• spin (muzzle RPM): average muzzle spin in revolutions per minute.

Right click to select/deselect which fields to include in the overlay box`,
};

const LOAD_HINTS = {
  powderFill: `Powder fill estimates how full the brass case is:

• Required: powder bulk density (pcd — from the propellant library or a load file), powder charge, and brass case volume (the case capacity to the mouth).
• For the space left under the seated bullet: brass case length, bullet length and COAL are needed to work out the seating depth (or a .csrload's gdepth can supply the seating depth directly).
• Optional: bullet tail dimensions refine the boat-tail/hollow-base volume, and the ogive (CBTO) reading refines any nose section that reaches into the case.

Formula: powder volume (mL) = charge_gr × 64.79891 / pcd; available volume (mL) = brass case volume − bullet volume seated inside the case; fill % = powder volume / available volume × 100. Over 100% is shown in red as (C) — compressed. Without case length/bullet length/COAL (or a load file's seating depth), the bullet volume is not subtracted and the percentage is of the full brass case volume.`,
  neckWall: `When turning neck brass, the primary measurement is the neck wall thickness (also called case neck thickness or wall thickness)—how thick the brass wall is around the case neck.
Reloaders also track a couple of related measurements around it:
• Loaded neck diameter (or over-bullet measurement / OBM): The outside diameter of the neck with a bullet seated inside. You can estimate wall thickness from it with (loaded neck OD − bullet diameter) ÷ 2.
• Neck clearance: The gap between the loaded case neck and the inside of the chamber neck (often checked alongside wall thickness so you don't over-cut or end up tight in the chamber).
For the actual wall measurement, people typically use a ball micrometer (or tube/ball-anvil micrometer) at multiple spots around the neck to catch high/low variation.`,
  neckTension: `Neck tension is the grip (interference fit) a rifle cartridge case neck puts on a bullet—created when the inside diameter of the sized brass neck is slightly smaller than the bullet's diameter—and a mandrel is a precision pin pushed into the neck to set that final inside diameter consistently. 
What Neck Tension Actually Does

• How it's measured: Most precision reloaders aim for roughly 0.001" to 0.003" of interference fit (for example, a .308" bullet in a neck sized to about .306"–.307" internally).
• Tension vs. seating force: Brass spring-back and surface friction create the clamping force that holds the bullet. Actual seating force also depends on brass work-hardening, annealing, and neck lubrication.
• Why consistency matters: Uneven grip can change how uniformly a bullet releases at ignition, showing up as wider velocity spreads (ES/SD) and vertical dispersion at distance. `,
  ogive: `On a bullet, the ogive is the curved front section running from the straight cylindrical body (shank) up to the tip—and in reloading, "ogive measurement" usually means measuring from the base of the case or bullet to a repeatable point on that curve (most commonly Cartridge Base to Ogive, or CBTO) rather than to the tip
How the Ogive Is Measured

• Cartridge Base to Ogive (CBTO): Measured from the flat head of the cartridge case to the spot where a bullet comparator insert contacts the ogive.
• Shoulder to Ogive (STO): An alternative reference using the case shoulder instead of the base, giving essentially the same seating consistency.
Why Ogive Measurement Matters

• Beats tip-to-base inconsistency: Bullet tips and hollow-point meplats vary even within the same box, so Cartridge Overall Length (COAL) is not reliable/consistent and bounces around while CBTO stays far more uniform and thus a more reliable measure point.
• The CBTO also defines bullet jump and engraving: The ogive dictates where the bullet meets the rifling lands; seating closer to or touching the lands affects pressure spikes, chambering, and group sizes.`,
  caseHeadspace: `In metallic cartridge reloading, shoulder measurement (usually referred to as case headspace or base-to-shoulder length) is the distance from the flat base of a bottleneck rifle cartridge to a specific point—called the datum line—on its angled shoulder.
Controlling this measurement—a process known as shoulder bumping—is critical for safe chambering, accuracy, and maximizing brass life.
Why It Matters

When you fire a bottleneck rifle cartridge, high pressure expands the brass outward and forward until it fits the exact dimensions of your rifle's chamber ("fire-forming"). Before you can reload and fire that brass again, you must resize it so it fits smoothly back into the chamber.
• Too little shoulder bump (Case too long). The bolt will be stiff or impossible to close, risking a dangerous out-of-battery firing or damaging your rifle's locking lugs.
• Too much shoulder bump (Case too short). Over-sizing pushes the shoulder too far back. When fired again, the brass stretches excessively to bridge the gap in the chamber, which rapidly causes case head separation (the brass splits in half) and ruins accuracy.
• The "Goldilocks" Zone. Pushing the shoulder back just enough to allow effortless chambering while keeping the brass snug against the chamber walls.`,
  bc: `A ballistic coefficient (BC) measures how well a bullet resists air drag in flight, an higher BC means less velocity loss (it slips through the air easier), resulting less speed loss and less drop, less wind drift, and more retained energy downrange.
G1 and G7 are simply two different reference-projectile drag models (old and new) used to calculate that BC, with G7 matching more modern designed long-range boat-tail bullets better and G1 serving as the older traditional baseline (especially for flat-base or stubby projectiles).

How G1 and G7 Differ

• G1 reference model: Based on an older, short-nosed, flat-base projectile (roughly resembling a stubby/round-nose design). It has been the industry default for decades, so boxes often list it—and it tends to produce higher numbers.
• G7 reference model: Based on a sleeker, long boat-tail projectile with a pointed ogive. Because its shape is closer to modern match/long-range rifle bullets, its BC stays much more consistent across a wide velocity band.
• Why the numbers don't match: A G7 BC is numerically lower than a G1 BC for the exact same bullet because they are scaled against different reference shapes—not because the bullet is "worse"`,
  coal: `COAL stands for Cartridge Overall Length (also commonly called COL), the total length of a loaded round measured from the base of the cartridge case to the tip of the bullet

In reloading, it's a baseline spec used to check magazine fit, follow load data, and keep seating depth in a safe range.

Why COAL Matters
• Feeding & magazine fit: For rounds that are too long can fail to reliably feed from a magazine or action.
• Chamber pressure & safety: Seating deeper decreases internal case volume, which can increase pressures; seating long against the barrel's rifling (the lands) creates immediate engraving resistance that can also increase pressure.
• Load-data reference: Manuals list a published COAL for a specific bullet make/models and charge weights so you have a starting point for seating depth.`,
};

let hintPop = null;
let hintOwner = null;
let hintShownAt = 0;

function hintEl() {
  if (!hintPop) {
    hintPop = document.createElement('div');
    hintPop.id = 'hint-pop';
    hintPop.className = 'hint-pop';
    hintPop.hidden = true;
  }
  // inside the modal dialog when one is open (so it sits above the dialog's top layer), else body
  const dlg = document.querySelector('dialog[open]');
  const host = dlg || document.body;
  if (hintPop.parentElement !== host) host.appendChild(hintPop);
  return hintPop;
}

// hintButton makes the clickable (i) beside a heading or field label: clicking it shows `text`
// in the hint popover.
function hintButton(text, ariaLabel = 'More information') {
  const b = document.createElement('button');
  b.type = 'button'; b.className = 'info-btn'; b.textContent = 'i';
  b.title = 'More information';
  b.setAttribute('aria-label', ariaLabel);
  b.onclick = (ev) => { ev.preventDefault(); ev.stopPropagation(); toggleHint(b, text); };
  return b;
}

function hideHint() {
  if (hintPop) hintPop.hidden = true;
  if (hintOwner) hintOwner.classList.remove('active');
  hintOwner = null;
}

function toggleHint(btn, text) {
  const pop = hintEl();
  if (hintOwner === btn && !pop.hidden) { hideHint(); return; }
  hideHint();
  hintOwner = btn;
  hintShownAt = performance.now();
  btn.classList.add('active');
  pop.textContent = text;
  pop.hidden = false;
  const r = btn.getBoundingClientRect();
  const pw = pop.offsetWidth, ph = pop.offsetHeight;
  const left = Math.min(Math.max(8, r.left - 8), window.innerWidth - pw - 8);
  let top = r.bottom + 8;
  if (top + ph > window.innerHeight - 8) top = r.top - ph - 8;
  if (top < 8) top = 8;
  pop.style.left = Math.round(left) + 'px';
  pop.style.top = Math.round(top) + 'px';
}

document.addEventListener('click', (ev) => {
  if (!hintPop || hintPop.hidden) return;
  if (ev.target.closest('.info-btn') || ev.target.closest('#hint-pop')) return;
  hideHint();
});
document.addEventListener('keydown', (ev) => { if (ev.key === 'Escape') hideHint(); });
document.addEventListener('scroll', () => {
  if (performance.now() - hintShownAt < 150) return; // ignore an auto-scroll from the click itself
  hideHint();
}, true);

const RIFLE_TABS = [['rifle', 'Rifle'], ['action', 'Barrel & Action'], ['sights', 'Trigger, Sights & Muzzle'], ['registration', 'Registration'], ['photos', 'Photos'], ['report', 'Report']];

function markRifleDirty(r) {
  state.rifleDirty.add(r.id);
  const li = [...el('rifles-list').querySelectorAll('li')].find(x => x.dataset.id === r.id);
  if (li) li.classList.add('dirty');
}

function renderRifleList() {
  const box = el('rifles-list');
  if (!box) return;
  box.innerHTML = '';
  const sorted = [...state.rifles].sort((a, b) => (a.name || '').localeCompare(b.name || ''));
  if (!sorted.length) { box.innerHTML = '<li class="hint">no rifles yet — use +</li>'; return; }
  for (const r of sorted) {
    const li = document.createElement('li');
    li.dataset.id = r.id;
    li.classList.toggle('selected', r.id === state.rifleId);
    li.classList.toggle('dirty', state.rifleDirty.has(r.id));
    const name = document.createElement('span'); name.className = 'rname';
    name.textContent = r.name || '(unnamed rifle)';
    name.title = [r.caliber, r.created_at ? 'created ' + fmtStamp(r.created_at) : ''].filter(Boolean).join(' · ');
    name.onclick = () => { state.rifleId = r.id; renderRiflesDialog(); };
    li.appendChild(name);
    box.appendChild(li);
  }
}

function renderRifleForm() {
  const box = el('rifle-form');
  if (!box) return;
  hideHint();
  box.innerHTML = '';
  const r = rifleBy(state.rifleId);
  if (!r) { box.innerHTML = '<p class="hint">no rifle selected — use + to add one</p>'; return; }
  const mark = () => markRifleDirty(r);

  const tabs = document.createElement('nav'); tabs.className = 'tabs rifle-tabs';
  for (const [id, label] of RIFLE_TABS) {
    const b = document.createElement('button');
    b.className = 'tab' + (state.rifleTab === id ? ' active' : '');
    b.textContent = label;
    b.onclick = () => { state.rifleTab = id; renderRifleForm(); };
    tabs.appendChild(b);
  }
  box.appendChild(tabs);

  const panes = {};
  for (const [id] of RIFLE_TABS) {
    const p = document.createElement('section');
    p.className = 'rifle-pane'; p.dataset.pane = id; p.hidden = state.rifleTab !== id;
    box.appendChild(p); panes[id] = p;
  }

  const row = (pane, label, control, hintKey = null) => {
    const l = document.createElement('label'); l.className = 'unit-row';
    const s = document.createElement('span');
    s.textContent = label;
    if (hintKey && RIFLE_HINTS[hintKey]) {
      s.classList.add('with-hint');
      const info = document.createElement('button');
      info.type = 'button'; info.className = 'info-btn'; info.textContent = 'i';
      info.title = 'More information';
      info.setAttribute('aria-label', `About ${label}`);
      info.onclick = (ev) => { ev.preventDefault(); ev.stopPropagation(); toggleHint(info, RIFLE_HINTS[hintKey]); };
      s.appendChild(info);
    }
    l.append(s, control); pane.appendChild(l);
    return control;
  };
  const text = (pane, label, key, placeholder = '', type = 'text', hintKey = null) => {
    const inp = document.createElement('input');
    inp.type = type; inp.value = r[key] ?? ''; inp.placeholder = placeholder;
    if (type === 'date' && !inp.value && r[key]) inp.value = r[key];
    inp.oninput = () => { r[key] = inp.value; mark(); };
    row(pane, label, inp, hintKey);
  };
  const intNum = (pane, label, key, placeholder = '', hintKey = null) => {
    const inp = document.createElement('input');
    inp.type = 'number'; inp.step = '1'; inp.value = r[key] == null ? '' : String(r[key]); inp.placeholder = placeholder;
    inp.oninput = () => {
      const v = parseInt(inp.value, 10);
      if (Number.isNaN(v)) delete r[key]; else r[key] = v;
      mark();
    };
    row(pane, label, inp, hintKey);
  };
  const sel = (pane, label, key, options, def = '', hintKey = null) => {
    const s = document.createElement('select');
    for (const [v, textVal] of options) {
      const o = document.createElement('option'); o.value = v; o.textContent = textVal; s.appendChild(o);
    }
    s.value = r[key] || def;
    s.onchange = () => { r[key] = s.value; mark(); };
    row(pane, label, s, hintKey);
  };
  // a measurement: shown in the settings' default unit, with a dropdown to override it for this rifle
  migrateRifleUnits(r);
  const num = (pane, label, key, quantity, step = 'any', hintKey = null) => {
    const wrap = document.createElement('div'); wrap.className = 'rifle-measure';
    const u = rifleUnit(r, quantity, key);
    const inp = document.createElement('input'); inp.type = 'number'; inp.step = step;
    if (key === 'bulletDiameter_mm') inp.id = 'rifle-bullet-diameter';
    const base = r[key];
    inp.value = base == null ? '' : trim(base * u.factor + (u.offset || 0), u.decimals);
    inp.oninput = () => {
      const v = parseFloat(inp.value);
      if (Number.isNaN(v)) delete r[key]; else r[key] = (v - (u.offset || 0)) / u.factor;
      mark();
    };
    const unitSel = document.createElement('select');
    for (const c of quantityById(quantity).choices) {
      const o = document.createElement('option'); o.value = c.id; o.textContent = c.id;
      if (c.id === u.id) o.selected = true;
      unitSel.appendChild(o);
    }
    unitSel.title = 'How this value is shown for this rifle (default comes from Settings ▸ Units)';
    unitSel.onchange = () => {
      r.units = r.units || {};
      const isDefault = unitSel.value === configUnit(quantity).id;
      if (isDefault) delete r.units[key];
      else r.units[key] = unitSel.value;
      if (key !== quantity) delete r.units[quantity]; // drop an old shared key
      if (!Object.keys(r.units).length) delete r.units;
      mark(); renderRifleForm();
    };
    wrap.append(inp, unitSel);
    row(pane, label, wrap, hintKey);
  };

  const numFixed = (pane, label, key, unitText, placeholder = '', hintKey = null) => {
    // a plain number with a fixed unit beside it (no unit picker)
    const wrap = document.createElement('div'); wrap.className = 'rifle-measure';
    const inp = document.createElement('input'); inp.type = 'number'; inp.step = 'any'; inp.placeholder = placeholder;
    inp.value = r[key] == null ? '' : trim(r[key], 2);
    inp.oninput = () => {
      const v = parseFloat(inp.value);
      if (Number.isNaN(v)) delete r[key]; else r[key] = v;
      mark();
    };
    const unit = document.createElement('span'); unit.className = 'rifle-fixed-unit'; unit.textContent = unitText;
    wrap.append(inp, unit);
    row(pane, label, wrap, hintKey);
  };

  // ---- Rifle tab: primary photo preview (photos are managed in the Photos tab) + identity
  const rifle = panes.rifle;
  {
    const photoRow = document.createElement('div'); photoRow.className = 'rifle-photo-row';
    photoRow.title = 'Primary photo — manage and choose the favourite in the Photos tab';
    photoRow.style.cursor = 'pointer';
    photoRow.onclick = () => { state.rifleTab = 'photos'; renderRifleForm(); };
    if (r.photo) {
      const img = document.createElement('img');
      img.alt = 'Primary rifle photo';
      img.src = riflePhotoURL(r, r.photo);
      photoRow.appendChild(img);
      const cap = document.createElement('span'); cap.className = 'hint'; cap.textContent = 'primary photo';
      photoRow.appendChild(cap);
    } else {
      const hint = document.createElement('span'); hint.className = 'hint'; hint.textContent = 'no primary photo — add one in the Photos tab';
      photoRow.appendChild(hint);
    }
    rifle.appendChild(photoRow);
  }
  text(rifle, 'name', 'name', 'e.g. Emirates 300 PRC');
  text(rifle, 'make', 'make');
  text(rifle, 'model', 'model');
  if ((state.calibers || []).length) {
    // caliber is a dropdown from the active caliber library when it has records; picking one
    // also fills the rifle's bullet diameter when the library knows it
    const l = document.createElement('label'); l.className = 'unit-row';
    const s = document.createElement('span'); s.textContent = 'caliber';
    const calSel = document.createElement('select');
    const ph = document.createElement('option'); ph.value = ''; ph.textContent = '— choose caliber —';
    calSel.appendChild(ph);
    const cur = String(r.caliber || '').trim();
    const names = [...new Set((state.calibers || []).map(c => c.cipname).filter(Boolean))]
      .sort((a, b) => String(a).localeCompare(String(b)));
    const lower = cur.toLowerCase();
    if (cur && !names.some(n => n.toLowerCase() === lower)) {
      const o = document.createElement('option'); o.value = cur; o.textContent = cur + ' (current)';
      o.selected = true; calSel.appendChild(o);
    }
    for (const name of names) {
      const o = document.createElement('option'); o.value = name; o.textContent = name;
      if (name.toLowerCase() === lower) o.selected = true;
      calSel.appendChild(o);
    }
    const custom = document.createElement('option'); custom.value = '__custom__'; custom.textContent = 'Custom…';
    calSel.appendChild(custom);
    const updateRifleDiameter = () => {
      const inp = el('rifle-bullet-diameter');
      if (!inp) return;
      const u = rifleUnit(r, 'diameter', 'bulletDiameter_mm');
      inp.value = r.bulletDiameter_mm == null ? '' : trim(r.bulletDiameter_mm * u.factor + (u.offset || 0), u.decimals);
    };
    // update the bullet diameter field in place: rebuilding the whole form while the native
    // select was still open left the dialog controls stretched to the right in WebKit
    const setCaliber = (name, rerender = false) => {
      const trimmed = String(name || '').trim();
      const c = caliberForTarget({ caliber: trimmed });
      r.caliber = c ? String(c.cipname || trimmed).trim() : trimmed;
      const dia = c ? caliberBulletDiameterMm(c) : 0;
      if (dia > 0) r.bulletDiameter_mm = dia;
      mark();
      if (rerender) renderRifleForm(); else updateRifleDiameter();
    };
    calSel.onchange = async () => {
      if (calSel.value === '__custom__') {
        const v = await askText('Rifle caliber', 'Type the cartridge designation', cur, 'Use');
        if (v && v.trim()) setCaliber(v.trim(), true); else renderRifleForm();
        return;
      }
      if (!calSel.value) { r.caliber = ''; mark(); return; }
      setCaliber(calSel.value);
    };
    l.append(s, calSel); rifle.appendChild(l);
  } else {
    text(rifle, 'caliber', 'caliber', 'e.g. 300 PRC');
  }
  num(rifle, 'bullet diameter', 'bulletDiameter_mm', 'diameter');
  {
    // zero range: a number and a m/yd picker (stored in metres, remembered in the chosen unit)
    const wrap = document.createElement('div'); wrap.className = 'rifle-measure';
    const inp = document.createElement('input'); inp.type = 'number'; inp.step = 'any'; inp.placeholder = 'e.g. 100';
    const unitSel = document.createElement('select');
    for (const [v, t] of [['m', 'm'], ['yd', 'yd']]) {
      const o = document.createElement('option'); o.value = v; o.textContent = t; unitSel.appendChild(o);
    }
    let zu = r.zeroRangeUnit === 'yd' ? 'yd' : 'm';
    const factor = () => (zu === 'yd' ? 1 / 0.9144 : 1);
    unitSel.value = zu;
    inp.value = r.zeroRange_m == null ? '' : trim(r.zeroRange_m * factor(), 2);
    inp.oninput = () => {
      const v = parseFloat(inp.value);
      if (Number.isNaN(v)) delete r.zeroRange_m; else r.zeroRange_m = v / factor();
      mark();
    };
    unitSel.onchange = () => {
      zu = unitSel.value === 'yd' ? 'yd' : 'm';
      r.zeroRangeUnit = zu;
      if (r.zeroRange_m != null) inp.value = trim(r.zeroRange_m * factor(), 2);
      mark();
    };
    wrap.append(inp, unitSel);
    row(rifle, 'zero range', wrap);
  }
  text(rifle, 'chassis make', 'chassisMake');
  text(rifle, 'chassis model', 'chassisModel');

  // ---- Barrel & Action tab: action, picatinny rail and barrel
  const action = panes.action;
  text(action, 'action make', 'actionMake');
  text(action, 'action model', 'actionModel');
  text(action, 'picatinny rail make', 'picatinnyRailMake');
  numFixed(action, 'picatinny angle', 'picatinnyAngle_moa', 'MOA', 'e.g. 20');
  text(action, 'barrel make', 'barrelMake');
  num(action, 'barrel length', 'barrelLength_mm', 'length');
  intNum(action, 'barrel grooves', 'barrelGrooves', 'e.g. 6');
  sel(action, 'barrel twist direction', 'barrelTwistDirection', [['', '—'], ['right', 'right'], ['left', 'left']]);
  num(action, 'barrel twist rate', 'twistRate_mm', 'length');
  text(action, 'barrel contour', 'barrelContour', 'e.g. heavy palma');

  // ---- Photos tab: all rifle photos; the star overlays a thumbnail to make it the primary
  const photos = panes.photos;
  {
    const hint = document.createElement('p'); hint.className = 'hint';
    hint.textContent = 'All photos of this rifle. Click the star on a photo to make it the primary shown on the Rifle tab.';
    photos.appendChild(hint);
    const add = document.createElement('button'); add.textContent = 'Add photo…';
    add.onclick = () => uploadRiflePhoto('extra');
    photos.appendChild(add);
    const grid = document.createElement('div'); grid.className = 'rifle-photo-grid';
    const extras = Array.isArray(r.photos) ? [...r.photos] : [];
    const all = [];
    if (r.photo) all.push({ path: r.photo, primary: true });
    for (const p of extras) if (p !== r.photo) all.push({ path: p, primary: false });
    if (!all.length) {
      const empty = document.createElement('p'); empty.className = 'hint'; empty.textContent = 'no photos yet — use Add photo…';
      grid.appendChild(empty);
    }
    for (const item of all) {
      const card = document.createElement('div'); card.className = 'rifle-photo-card' + (item.primary ? ' primary' : '');
      const thumb = document.createElement('div'); thumb.className = 'photo-thumb';
      const img = document.createElement('img'); img.alt = item.path;
      img.src = riflePhotoURL(r, item.path);
      const star = document.createElement('button'); star.type = 'button';
      star.className = 'photo-star' + (item.primary ? ' active' : '');
      star.textContent = item.primary ? '★' : '☆';
      star.title = item.primary ? 'Primary photo (shown on the Rifle tab and printed report)' : 'Make this the primary photo';
      star.setAttribute('aria-label', item.primary ? 'Primary photo' : 'Make this the primary photo');
      star.onclick = (ev) => {
        ev.stopPropagation();
        if (item.primary) { setHint('this is already the primary photo'); return; }
        setPrimaryRiflePhoto(item.path);
      };
      const rm = document.createElement('span'); rm.className = 'row-delete photo-remove'; rm.textContent = '−';
      rm.title = 'Remove this photo from the rifle';
      rm.onclick = (ev) => { ev.stopPropagation(); removeRiflePhoto(item.path); };
      thumb.append(img, star, rm);
      card.appendChild(thumb);
      grid.appendChild(card);
    }
    photos.appendChild(grid);
  }

  // ---- Trigger, sights & muzzle tab
  const sights = panes.sights;
  text(sights, 'trigger make', 'triggerMake');
  text(sights, 'trigger model', 'triggerModel');
  text(sights, 'trigger weight', 'triggerWeight', 'e.g. 2.5 lb');
  text(sights, 'scope make', 'scopeMake');
  text(sights, 'scope model', 'scopeModel');
  text(sights, 'scope reticle', 'scopeReticle');
  num(sights, 'scope tube diam', 'scopeTubeDiam_mm', 'diameter');
  num(sights, 'scope sight height', 'scopeHeight_mm', 'length', 'any', 'scopeHeight_mm');
  sel(sights, 'scope units', 'scopeUnits', [['moa', 'moa'], ['mrad', 'mrad']], 'moa', 'scopeUnits');
  text(sights, 'scope mount make', 'scopeMountMake');
  text(sights, 'scope mount model', 'scopeMountModel');
  num(sights, 'scope mount height', 'scopeMountHeight_mm', 'length');
  num(sights, 'scope mount tube diam', 'scopeMountTubeDiam_mm', 'diameter');
  numFixed(sights, 'scope mount cant', 'scopeMountCant_moa', 'MOA', 'e.g. 20', 'scopeMountCant_moa');
  text(sights, 'suppressor make', 'suppressorMake');
  text(sights, 'suppressor model', 'suppressorModel');
  text(sights, 'brake make', 'brakeMake');
  text(sights, 'brake model', 'brakeModel');

  // ---- Registration & notes tab
  const reg = panes.registration;
  text(reg, 'barrel serial number', 'barrelSerialNumber');
  text(reg, 'action serial number', 'actionSerialNumber');
  text(reg, 'gun license number', 'gunLicenseNumber');
  {
    // a date field: shown in the chosen date format and accepted back in it (or ISO)
    const dateRow = (label, key) => {
      const inp = document.createElement('input');
      inp.type = 'text';
      inp.placeholder = datePref();
      inp.value = r[key] ? fmtDate(r[key]) : '';
      inp.onchange = () => {
        const v = inp.value.trim();
        if (!v) { delete r[key]; mark(); return; }
        const iso = parseDateValue(v);
        if (!iso) {
          setHint(`date should look like ${datePref()}`);
          inp.value = r[key] ? fmtDate(r[key]) : '';
          return;
        }
        r[key] = iso;
        mark();
        inp.value = fmtDate(iso);
      };
      row(reg, label, inp);
    };
    dateRow('gun license issue date', 'gunLicenseIssueDate');
    dateRow('gun license expiry date', 'gunLicenseExpiryDate');
  }
  {
    const l = document.createElement('label'); l.className = 'unit-row';
    const s = document.createElement('span'); s.textContent = 'created';
    const ro = document.createElement('input'); ro.type = 'text'; ro.readOnly = true;
    ro.value = r.created_at ? fmtStamp(r.created_at) : '—';
    ro.title = r.created_at || '';
    l.append(s, ro); reg.appendChild(l);
    const l2 = document.createElement('label'); l2.className = 'unit-row';
    const s2 = document.createElement('span'); s2.textContent = 'modified';
    const ro2 = document.createElement('input'); ro2.type = 'text'; ro2.readOnly = true;
    ro2.value = r.modified_at ? fmtStamp(r.modified_at) : '—';
    ro2.title = r.modified_at || '';
    l2.append(s2, ro2); reg.appendChild(l2);
  }
  text(reg, 'notes', 'notes', '');

  // ---- Report tab: the cached shoot history for this rifle, and dedicated print
  const rp = panes.report;
  {
    const actions = document.createElement('div'); actions.className = 'rifle-report-actions';
    const upd = document.createElement('button'); upd.textContent = 'Update';
    upd.title = 'Scan index.json and each logbook.json, adding entries not yet reflected here';
    upd.onclick = () => recountRifle(false);
    const rst = document.createElement('button'); rst.textContent = 'Count (reset)';
    rst.title = 'Clear the cached rows and scan every entry again';
    rst.onclick = () => recountRifle(true);
    const prn = document.createElement('button'); prn.textContent = 'Print rifle report'; prn.className = 'primary';
    prn.title = 'Print this rifle\'s information and its shoot history';
    prn.onclick = () => printRifleReport(r);
    actions.append(upd, rst, prn);
    rp.appendChild(actions);

    const summary = document.createElement('div'); summary.className = 'rifle-report-summary';
    const rows = Array.isArray(r.shotUsage) ? r.shotUsage : [];
    const total = rows.reduce((n, u) => n + (u.shots || 0), 0);
    summary.textContent = `shots ${r.shotCount != null ? r.shotCount : total} of ${rows.length} entr${rows.length === 1 ? 'y' : 'ies'}`
      + (r.shotCountUpdatedAt ? ` · updated ${fmtStamp(r.shotCountUpdatedAt)}` : ' · not counted yet');
    rp.appendChild(summary);

    const table = document.createElement('table'); table.className = 'rifle-usage';
    table.innerHTML = '<thead><tr><th>date</th><th>location</th><th>shots</th></tr></thead>';
    const tbody = document.createElement('tbody');
    if (!rows.length) {
      const tr = document.createElement('tr');
      const td = document.createElement('td'); td.colSpan = 3; td.className = 'hint';
      td.style.textAlign = 'left'; td.textContent = 'no entries counted yet — press Update';
      tr.appendChild(td); tbody.appendChild(tr);
    } else {
      for (const u of [...rows].sort((a, b) => (b.date || '').localeCompare(a.date || '') || (b.dir || '').localeCompare(a.dir || ''))) {
        const tr = document.createElement('tr');
        tr.title = u.dir || '';
        const d = document.createElement('td'); d.textContent = fmtDate(u.date);
        const l = document.createElement('td'); l.textContent = u.location || '';
        const sh = document.createElement('td'); sh.textContent = String(u.shots || 0);
        tr.append(d, l, sh); tbody.appendChild(tr);
      }
    }
    table.appendChild(tbody);
    const tfoot = document.createElement('tfoot');
    const tot = document.createElement('tr');
    const totL = document.createElement('td'); totL.colSpan = 2; totL.textContent = 'Total shots';
    const totV = document.createElement('td'); totV.textContent = String(total);
    tot.append(totL, totV); tfoot.appendChild(tot); table.appendChild(tfoot);
    rp.appendChild(table);
  }
}

async function recountRifle(reset) {
  const r = rifleBy(state.rifleId);
  if (!r) return;
  if (reset) {
    const sure = await askYes('Reset and recount all entries',
      'The cached entries for this rifle are cleared and every entry in the logbook is scanned again.', 'Count');
    if (!sure) return;
  }
  if (state.rifleDirty.size > 0) await saveRiflesDialog();
  try {
    const res = await api('/api/rifle-count/' + encodeURIComponent(r.id), {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ reset: !!reset }),
    });
    state.rifles = res.rifles || res;
    state.rifleTab = 'report';
    renderRiflesDialog();
    setHint(reset ? 'rifle shot count reset and recounted' : 'rifle shot count updated');
  } catch (err) { setHint('could not count shots: ' + err.message); }
}

const escHtml = (v) => String(v ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

function rifleValueText(r, key, quantity) {
  const base = r[key];
  if (base == null) return '';
  const u = rifleUnit(r, quantity, key);
  return `${trim(base * u.factor + (u.offset || 0), u.decimals)} ${u.id}`;
}

// rifleReportHTML builds the rifle's information and its cached shoot history as the report
// fragment used by print/PDF, RTF and Word export. photoSrc is a served URL or an embedded data URI.
function rifleReportHTML(r, photoSrc) {
  const num = (key, quantity) => rifleValueText(r, key, quantity);
  const addRows = [];
  const add = (label, v) => { if (v !== undefined && v !== null && String(v).trim() !== '') addRows.push([label, String(v)]); };
  add('name', r.name);
  add('make', r.make);
  add('model', r.model);
  add('caliber', r.caliber);
  add('bullet diameter', num('bulletDiameter_mm', 'diameter'));
  if (r.zeroRange_m != null) {
    const zu = r.zeroRangeUnit === 'yd' ? 'yd' : 'm';
    const zf = zu === 'yd' ? 1 / 0.9144 : 1;
    add('zero range', `${trim(r.zeroRange_m * zf, 2)} ${zu}`);
  }
  add('action make', r.actionMake);
  add('action model', r.actionModel);
  add('picatinny rail make', r.picatinnyRailMake);
  add('picatinny angle', r.picatinnyAngle_moa != null ? `${trim(r.picatinnyAngle_moa, 2)} MOA` : '');
  add('action serial number', r.actionSerialNumber);
  add('barrel make', r.barrelMake);
  add('barrel length', num('barrelLength_mm', 'length'));
  add('barrel grooves', r.barrelGrooves != null ? r.barrelGrooves : '');
  add('barrel twist direction', r.barrelTwistDirection);
  add('barrel twist rate', num('twistRate_mm', 'length'));
  add('barrel contour', r.barrelContour);
  add('barrel serial number', r.barrelSerialNumber);
  add('chassis make', r.chassisMake);
  add('chassis model', r.chassisModel);
  add('trigger make', r.triggerMake);
  add('trigger model', r.triggerModel);
  add('trigger weight', r.triggerWeight);
  add('scope make', r.scopeMake);
  add('scope model', r.scopeModel);
  add('scope reticle', r.scopeReticle);
  add('scope tube diam', num('scopeTubeDiam_mm', 'diameter'));
  add('scope sight height', num('scopeHeight_mm', 'length'));
  add('scope units', r.scopeUnits);
  add('scope mount make', r.scopeMountMake);
  add('scope mount model', r.scopeMountModel);
  add('scope mount height', num('scopeMountHeight_mm', 'length'));
  add('scope mount tube diam', num('scopeMountTubeDiam_mm', 'diameter'));
  add('scope mount cant', r.scopeMountCant_moa != null ? `${trim(r.scopeMountCant_moa, 2)} MOA` : '');
  add('suppressor make', r.suppressorMake);
  add('suppressor model', r.suppressorModel);
  add('brake make', r.brakeMake);
  add('brake model', r.brakeModel);
  add('gun license number', r.gunLicenseNumber);
  add('gun license issue date', r.gunLicenseIssueDate ? fmtDate(r.gunLicenseIssueDate) : '');
  add('gun license expiry date', r.gunLicenseExpiryDate ? fmtDate(r.gunLicenseExpiryDate) : '');
  add('created', r.created_at ? fmtStamp(r.created_at) : '');
  add('modified', r.modified_at ? fmtStamp(r.modified_at) : '');
  add('notes', r.notes);

  const rows = Array.isArray(r.shotUsage) ? [...r.shotUsage] : [];
  // newest entry at the top, oldest at the bottom
  rows.sort((a, b) => (b.date || '').localeCompare(a.date || '') || (b.dir || '').localeCompare(a.dir || ''));
  const total = rows.reduce((n, u) => n + (u.shots || 0), 0);
  const photo = r.photo && photoSrc
    ? `<img class="rdoc-photo" alt="rifle photo" src="${escHtml(photoSrc)}">`
    : '';
  const infoHtml = addRows.map(([k, v]) => `<tr><td class="l">${escHtml(k)}</td><td class="l">${escHtml(v)}</td></tr>`).join('');
  const usageHtml = rows.length
    ? rows.map((u) => `<tr><td class="l">${escHtml(fmtDate(u.date))}</td><td class="l">${escHtml(u.location || '')}</td><td>${u.shots || 0}</td></tr>`).join('')
    : '<tr><td class="l" colspan="3">no entries counted yet</td></tr>';
  return `<h1>ShootersLog</h1><div class="rdoc-sub">Rifle report — ${escHtml(r.name || 'unnamed rifle')}</div>`
    + `<div class="rdoc-summary"><b>Total shots: ${total}</b> · <b>Entries: ${rows.length}</b></div>`
    + photo
    + `<h2>Rifle</h2><table>${infoHtml}</table>`
    + `<h2>Shoot history</h2><table><thead><tr><th class="l">date</th><th class="l">location</th><th>shots</th></tr></thead>`
    + `<tbody>${usageHtml}</tbody></table>`
    + `<div class="rdoc-note">${r.shotCountUpdatedAt ? 'counts updated ' + escHtml(fmtStamp(r.shotCountUpdatedAt)) : 'counts not counted yet'}</div>`;
}

// rifleReportPhoto returns the rifle photo as a data URI so the print/PDF, RTF and Word exports all
// carry it; if the photo cannot be read the served URL is used as a fallback.
async function rifleReportPhoto(r) {
  if (!r.photo) return '';
  const url = riflePhotoURL(r, r.photo);
  try {
    const res = await fetch(url, { cache: 'no-store' });
    if (res.ok) {
      const blob = await res.blob();
      return await new Promise((resolve, reject) => {
        const fr = new FileReader();
        fr.onload = () => resolve(String(fr.result));
        fr.onerror = () => reject(fr.error);
        fr.readAsDataURL(blob);
      });
    }
  } catch { /* fall back to the served URL */ }
  return url;
}

// applyRiflePrintPaper sets the printed paper and orientation from Settings ▸ Report.
function applyRiflePrintPaper() {
  let st = document.getElementById('rifle-print-style');
  if (!st) { st = document.createElement('style'); st.id = 'rifle-print-style'; document.head.appendChild(st); }
  const rep = state.cfg?.report || {};
  const pageSize = rep.pageSize || 'A4';
  const orientation = rep.orientation === 'landscape' ? 'landscape' : 'portrait';
  st.textContent = `@page { size: ${pageSize} ${orientation}; margin: 12mm; }`;
}

// buildRifleReport renders the hidden print sheet and returns the HTML fragment with its photo
// embedded. Print/PDF uses the sheet; RTF/Word converts the fragment.
async function buildRifleReport(r) {
  const photoSrc = await rifleReportPhoto(r);
  const html = rifleReportHTML(r, photoSrc);
  const pane = el('rifle-print-pane');
  if (pane) pane.innerHTML = html;
  applyRiflePrintPaper();
  if (r.photo && photoSrc) {
    await new Promise((resolve) => {
      const img = new Image(); img.onload = resolve; img.onerror = resolve; img.src = photoSrc;
      setTimeout(resolve, 800);
    });
  }
  return html;
}

async function printRifleReport(r) {
  if (!el('rifle-print-pane')) return;
  await buildRifleReport(r);
  document.body.classList.add('printing-rifle');
  const native = napi();
  try {
    if (native?.Print) await native.Print();
    else window.print();
  } catch (err) { setHint('could not print: ' + err.message); }
  finally { document.body.classList.remove('printing-rifle'); }
}

// saveRifleReportAs is File ▸ Save As… in the Rifles dialog and Tools ▸ Export ▸ Rifle…: the rifle
// report is saved as PDF, RTF or Word where the user chooses, starting in data/report.
async function saveRifleReportAs(r = rifleBy(state.rifleId)) {
  const native = napi();
  if (!native?.SaveRifleReport) { setHint('saving a rifle report is only available in the desktop window'); return; }
  if (!r) { setHint('no rifle selected to save'); return; }
  const format = await chooseReportFormat('Save rifle report',
    'Choose the format, then where to save the rifle report (starting in data/report/).');
  if (!format) return;
  state.reportFormat = format;
  try {
    const html = await buildRifleReport(r);
    const doc = `<!DOCTYPE html><html><body>${html}</body></html>`;
    const base = 'Rifle_' + (r.name || r.id || 'report') + (r.caliber ? '_' + r.caliber : '');
    if (format === 'pdf') document.body.classList.add('printing-rifle');
    let path = '';
    try {
      path = await native.SaveRifleReport(doc, base, format, true);
    } finally {
      document.body.classList.remove('printing-rifle');
    }
    if (path) setHint('saved rifle report: ' + path);
  } catch (err) { setHint('could not save rifle report: ' + err.message); }
}

function renderRiflesDialog() {
  renderRifleList();
  renderRifleForm();
}

async function openRiflesDialog(selectId = '') {
  const dlg = el('rifles-dialog');
  if (!dlg) return;
  if (!dlg.open) {
    await loadRifles();
    state.rifleDirty = new Set();
    if (selectId && rifleBy(selectId)) state.rifleId = selectId;
    else if (!rifleBy(state.rifleId)) state.rifleId = (state.rifles[0] || {}).id || null;
    state.rifleTab = 'rifle';
    dlg.showModal();
  } else if (selectId && rifleBy(selectId)) {
    state.rifleId = selectId;
  }
  renderRiflesDialog();
}

async function requestCloseRifles() {
  if (state.rifleDirty.size > 0) {
    const ok = await askYes('Discard unsaved rifle changes',
      `${state.rifleDirty.size} rifle(s) have changes that were not saved.`, 'Discard');
    if (!ok) return;
  }
  el('rifles-dialog').close();
}

async function saveRiflesDialog() {
  const hint = el('rifle-hint');
  const ids = state.rifleDirty.size ? [...state.rifleDirty] : (state.rifleId ? [state.rifleId] : []);
  if (!ids.length) { hint.textContent = 'no rifle selected'; return; }
  try {
    let list = null;
    for (const id of ids) {
      const r = rifleBy(id);
      if (!r) continue;
      list = await api('/api/rifles/' + encodeURIComponent(r.id), {
        method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(r),
      });
    }
    if (list) state.rifles = list;
    state.rifleDirty.clear();
    hint.textContent = 'saved';
    renderRiflesDialog();
    renderResults();
    setHint('rifle saved');
  } catch (err) {
    hint.textContent = 'could not save: ' + err.message;
  }
}

async function deleteSelectedRifle() {
  const r = rifleBy(state.rifleId);
  if (!r) { el('rifle-hint').textContent = 'no rifle selected'; return; }
  const sure = await askYes('Delete the rifle',
    `"${r.name || 'This rifle'}" and its photos leave the rifle library. Targets that used it keep the values already copied into their entries.`, 'Delete');
  if (!sure) return;
  try {
    const list = await api('/api/rifles/' + encodeURIComponent(r.id), { method: 'DELETE' });
    state.rifles = list;
    state.rifleDirty.delete(r.id);
    if (state.rifleId === r.id) state.rifleId = (state.rifles[0] || {}).id || null;
    renderRiflesDialog();
    renderResults();
    el('rifle-hint').textContent = 'deleted';
    setHint('rifle deleted');
  } catch (err) { el('rifle-hint').textContent = 'could not delete: ' + err.message; }
}

el('rifle-new').onclick = () => {
  const now = new Date().toISOString();
  const r = { id: newId('R'), name: 'New rifle', created_at: now, modified_at: now };
  state.rifles.push(r);
  state.rifleDirty.add(r.id);
  state.rifleId = r.id;
  state.rifleTab = 'rifle';
  el('rifle-hint').textContent = '';
  renderRiflesDialog();
};
el('rifle-del').onclick = () => deleteSelectedRifle();
el('rifle-save').onclick = () => saveRiflesDialog();
el('rifle-close').onclick = () => requestCloseRifles();
// the little tab in the bottom-right corner resizes the dialog
{
  const dlg = el('rifles-dialog');
  const handle = el('rifles-resize');
  let rz = null;
  const onMove = (ev) => {
    if (!rz) return;
    const r = dlg.getBoundingClientRect();
    const maxW = Math.max(640, window.innerWidth - r.left - 12);
    const maxH = Math.max(420, window.innerHeight - r.top - 12);
    const w = Math.max(640, Math.min(maxW, rz.w + ev.clientX - rz.sx));
    const h = Math.max(420, Math.min(maxH, rz.h + ev.clientY - rz.sy));
    dlg.style.width = Math.round(w) + 'px';
    dlg.style.height = Math.round(h) + 'px';
    dlg.style.maxHeight = 'none';
    dlg.style.maxWidth = 'none';
  };
  const onUp = () => {
    rz = null;
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
  };
  handle.addEventListener('mousedown', (ev) => {
    if (ev.button !== 0) return;
    ev.preventDefault();
    ev.stopPropagation();
    const r = dlg.getBoundingClientRect();
    rz = { sx: ev.clientX, sy: ev.clientY, w: r.width, h: r.height };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  });
}
el('btn-rifles').onclick = () => openRiflesDialog();
el('rifles-dialog').addEventListener('cancel', (ev) => { ev.preventDefault(); requestCloseRifles(); });
el('rifles-dialog').addEventListener('close', async () => {
  hideHint();
  state.rifleDirty = new Set();
  await loadRifles();
  renderResults();
});
async function uploadRiflePhoto(mode) {
  const r = rifleBy(state.rifleId);
  if (!r) return;
  const native = napi();
  if (native) {
    try {
      let paths = [];
      if (mode === 'extra' && typeof native.PickFiles === 'function') {
        paths = await native.PickFiles('photo') || [];
      } else {
        const path = await native.PickFile('photo');
        if (path) paths = [path];
      }
      if (mode !== 'extra') paths = paths.slice(0, 1);
      if (!paths.length) return;
      const photos = [];
      const errors = [];
      for (const path of paths) {
        try {
          const res = await api('/api/rifle-photo-path', {
            method: 'POST', headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ path, id: r.id, name: r.name, caliber: r.caliber, dir: r.dir || '' }),
          });
          if (res.dir) r.dir = res.dir;
          if (!photos.includes(res.photo)) photos.push(res.photo);
        } catch (err) {
          errors.push(`${String(path).split(/[\\/]/).pop()}: ${err.message}`);
        }
      }
      if (photos.length) applyRiflePhotos(mode, photos);
      if (errors.length) await showMessage('Could not add rifle photo', errors.join('\n\n'));
    } catch (err) { setHint('could not upload rifle photo: ' + err.message); }
  } else {
    state.riflePhotoMode = mode;
    el('rifle-photo-file').multiple = mode === 'extra';
    el('rifle-photo-file').click();
  }
}

function applyRiflePhotos(mode, photos) {
  const r = rifleBy(state.rifleId);
  if (!r || !photos || !photos.length) return;
  let added = 0;
  if (mode === 'extra') {
    const list = Array.isArray(r.photos) ? [...r.photos] : [];
    for (const p of photos) {
      if (!p || p === r.photo || list.includes(p)) continue;
      if (!r.photo) { r.photo = p; added++; continue; }
      list.push(p);
      added++;
    }
    if (list.length) r.photos = list; else delete r.photos;
  } else {
    const p = photos[0];
    if (p && r.photo !== p) { r.photo = p; added = 1; }
  }
  if (!added) {
    setHint('already attached: ' + photos[0]);
    return;
  }
  markRifleDirty(r);
  renderRifleForm();
  if (mode === 'extra') {
    setHint(photos.length === 1 ? 'rifle photo: ' + photos[0] : `rifle photos: added ${added}`);
  } else {
    setHint('rifle photo: ' + r.photo);
  }
}

function setPrimaryRiflePhoto(photo) {
  const r = rifleBy(state.rifleId);
  if (!r || r.photo === photo) return;
  const list = Array.isArray(r.photos) ? [...r.photos] : [];
  const idx = list.indexOf(photo);
  if (idx >= 0) list.splice(idx, 1);
  if (r.photo) list.unshift(r.photo);
  r.photo = photo;
  if (list.length) r.photos = list; else delete r.photos;
  markRifleDirty(r);
  renderRifleForm();
  setHint('primary photo set: ' + photo);
}

function removeRiflePhoto(photo) {
  const r = rifleBy(state.rifleId);
  if (!r) return;
  const list = Array.isArray(r.photos) ? [...r.photos] : [];
  if (r.photo === photo) {
    // removing the primary promotes the first remaining photo, if there is one
    if (list.length) {
      r.photo = list.shift();
      if (list.length) r.photos = list; else delete r.photos;
    } else {
      delete r.photo;
    }
  } else {
    const idx = list.indexOf(photo);
    if (idx >= 0) list.splice(idx, 1);
    if (list.length) r.photos = list; else delete r.photos;
  }
  markRifleDirty(r);
  renderRifleForm();
}

el('rifle-photo-file').onchange = async (ev) => {
  const files = [...(ev.target.files || [])];
  if (!files.length) return;
  const r = rifleBy(state.rifleId);
  if (!r) return;
  const mode = state.riflePhotoMode || 'primary';
  const use = mode === 'extra' ? files : files.slice(0, 1);
  try {
    const photos = [];
    const errors = [];
    for (const file of use) {
      try {
        const fd = new FormData();
        fd.append('file', file);
        const q = `?id=${encodeURIComponent(r.id || '')}&name=${encodeURIComponent(r.name || '')}&caliber=${encodeURIComponent(r.caliber || '')}&dir=${encodeURIComponent(r.dir || '')}`;
        const res = await api('/api/rifle-photo' + q, { method: 'POST', body: fd });
        if (res.dir) r.dir = res.dir;
        if (!photos.includes(res.photo)) photos.push(res.photo);
      } catch (err) {
        errors.push(`${file.name}: ${err.message}`);
      }
    }
    if (photos.length) applyRiflePhotos(mode, photos);
    if (errors.length) await showMessage('Could not add rifle photo', errors.join('\n\n'));
  } catch (err) { setHint('could not upload rifle photo: ' + err.message); }
  ev.target.value = '';
  state.riflePhotoMode = 'primary';
};

// ---------- resizing the left and right panels ----------
// The two dividers beside the sidebars drag horizontally; the widths are remembered in the
// window's localStorage (a view preference, not logbook data).
function layoutWidth(side) {
  const v = parseFloat(getComputedStyle(document.documentElement).getPropertyValue(side === 'left' ? '--left-w' : '--right-w'));
  return Number.isFinite(v) ? v : (side === 'left' ? 260 : 429);
}

function restoreLayout() {
  try {
    const saved = JSON.parse(localStorage.getItem('shooterslog.layout') || 'null');
    if (saved && Number.isFinite(saved.left)) document.documentElement.style.setProperty('--left-w', `${saved.left}px`);
    if (saved && Number.isFinite(saved.right)) document.documentElement.style.setProperty('--right-w', `${saved.right}px`);
  } catch { /* storage unavailable: defaults apply */ }
}

function setupResizer(id, side) {
  const handle = el(id);
  if (!handle) return;
  let startX = 0, startW = 0, otherW = 0;
  const onMove = (ev) => {
    const min = side === 'left' ? 170 : 260;
    const max = Math.max(min, window.innerWidth - otherW - 300);
    const delta = side === 'left' ? ev.clientX - startX : startX - ev.clientX;
    const w = Math.round(Math.min(max, Math.max(min, startW + delta)));
    document.documentElement.style.setProperty(side === 'left' ? '--left-w' : '--right-w', `${w}px`);
    draw();
  };
  const onUp = () => {
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
    document.body.classList.remove('col-resizing');
    try {
      localStorage.setItem('shooterslog.layout', JSON.stringify({
        left: layoutWidth('left'), right: layoutWidth('right'),
      }));
    } catch { /* storage unavailable */ }
    fitSidebar();
    draw();
  };
  handle.addEventListener('mousedown', (ev) => {
    if (ev.button !== 0) return;
    ev.preventDefault();
    const panel = side === 'left'
      ? document.querySelector('main > aside.panel')
      : document.querySelector('main > section.results');
    const other = side === 'left'
      ? document.querySelector('main > section.results')
      : document.querySelector('main > aside.panel');
    if (!panel) return;
    startX = ev.clientX;
    startW = panel.getBoundingClientRect().width;
    otherW = other ? other.getBoundingClientRect().width : (side === 'left' ? 429 : 260);
    document.body.classList.add('col-resizing');
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
  });
}

// ---------- start ----------
restoreLayout();
setupResizer('resizer-left', 'left');
setupResizer('resizer-right', 'right');
document.querySelectorAll('details.fold').forEach(d => d.addEventListener('toggle', () => requestAnimationFrame(fitSidebar)));

(async () => {
  await loadConfig();
  await loadLoadLibraries();
  await loadRifles();
  await loadEntries();
  if (!state.dir) { renderLists(); renderResults(); draw(); }
  setModeCursor();
  if (!state.cfg?.welcomeSeen) await openWelcome();
})().catch(err => { setHint('error: ' + err.message); console.error(err); });
window.addEventListener('resize', () => { fitView(); draw(); fitSidebar(); });
