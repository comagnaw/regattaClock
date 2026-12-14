// Tests for google-sites/Code.gs: node --test examples/web-results/history/*.test.js
//
// Runs Code.gs and history.js together, as Apps Script does (one global
// scope), against small stand-ins for the Google services they call. It
// checks the glue - listing, building, saving, caching and filling the page -
// not Google's services themselves.
'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const vm = require('vm');
const zlib = require('zlib');

const FOLDER = 'folder-1';
const sampleDir = path.join(__dirname, '..', 'sample-data');

function blob(bytes) {
  const buf = Buffer.from(bytes);
  return { getBytes: () => buf, getDataAsString: () => buf.toString('utf8'), buf };
}

// A fresh Apps Script world: Drive holds the sample results plus a stray
// file; the cache, properties and triggers start empty.
function world() {
  const drive = {};
  fs.readdirSync(sampleDir).filter((f) => f.endsWith('.json')).forEach((f, i) => {
    drive['r' + i] = { name: 'results-' + f, parent: FOLDER, modified: '2026-01-0' + (i + 1) + 'T00:00:00Z',
                       text: fs.readFileSync(path.join(sampleDir, f), 'utf8') };
  });
  drive.notes = { name: 'notes.txt', parent: FOLDER, modified: '2026-01-01T00:00:00Z', text: 'hello' };
  const cache = {}, props = {}, triggers = [], logs = [];
  let created = 0;
  const g = {
    console: { log: (m) => logs.push(m), warn: (m) => logs.push('WARN ' + m) },
    JSON, Date, Math, String, Number, Object, Array, Error, Buffer,
    Drive: { Files: {
      list: (q) => ({ files: Object.keys(drive).filter((id) => q.q.includes("'" + drive[id].parent + "'"))
        .map((id) => ({ id, name: drive[id].name, modifiedTime: drive[id].modified })) }),
      create: (meta, b) => { const id = 'h' + (++created); drive[id] = { name: meta.name, parent: 'root', text: b.getDataAsString() }; return { id }; },
      update: (meta, id, b) => { if (!drive[id]) { throw new Error('not found'); } drive[id].text = b.getDataAsString(); return { id }; }
    } },
    DriveApp: {
      getFileById: (id) => { if (!drive[id]) { throw new Error('no file ' + id); } return { getBlob: () => blob(drive[id].text) }; },
      getFolderById: () => ({ getName: () => 'Results' })
    },
    CacheService: { getScriptCache: () => ({
      get: (k) => (k in cache ? cache[k] : null),
      getAll: (ks) => Object.fromEntries(ks.filter((k) => k in cache).map((k) => [k, cache[k]])),
      putAll: (o) => Object.assign(cache, o)
    }) },
    PropertiesService: { getScriptProperties: () => ({
      getProperty: (k) => (k in props ? props[k] : null), setProperty: (k, v) => { props[k] = v; }
    }) },
    Utilities: {
      newBlob: (data) => blob(data),
      gzip: (b) => blob(zlib.gzipSync(b.buf)),
      ungzip: (b) => blob(zlib.gunzipSync(b.buf)),
      base64Encode: (bytes) => Buffer.from(bytes).toString('base64'),
      base64Decode: (s) => Buffer.from(s, 'base64')
    },
    HtmlService: {
      createHtmlOutputFromFile: (name) => ({ getContent: () => fs.readFileSync(path.join(__dirname, 'history.html'), 'utf8') }),
      createHtmlOutput: (html) => { const out = { html }; ['setTitle', 'addMetaTag', 'setXFrameOptionsMode'].forEach((m) => { out[m] = () => out; }); return out; },
      XFrameOptionsMode: { ALLOWALL: 'ALLOWALL' }
    },
    ScriptApp: {
      getProjectTriggers: () => triggers.slice(),
      deleteTrigger: (t) => triggers.splice(triggers.indexOf(t), 1),
      newTrigger: (fn) => { const t = { getHandlerFunction: () => fn }; const b = { timeBased: () => b, everyDays: () => b, atHour: () => b, create: () => { triggers.push(t); return t; } }; return b; }
    }
  };
  vm.createContext(g);
  vm.runInContext(fs.readFileSync(path.join(__dirname, 'history.js'), 'utf8'), g, { filename: 'HistoryBuild.gs' });
  const code = fs.readFileSync(path.join(__dirname, 'google-sites', 'Code.gs'), 'utf8')
    .replace("var FOLDER_ID = 'PASTE_FOLDER_ID_HERE';", "var FOLDER_ID = '" + FOLDER + "';");
  vm.runInContext(code, g, { filename: 'Code.gs' });
  return { g, drive, cache, props, triggers, logs };
}

// The two filled blocks of a served page.
function slots(html) {
  const get = (id) => JSON.parse(new RegExp('<script type="application/json" id="' + id + '">([\\s\\S]*?)</script>').exec(html)[1]);
  return { data: get('history-data'), start: get('history-start') };
}

test('rebuild reads the folder, saves the history and serves it', () => {
  const w = world();
  const h = w.g.rebuild();
  const files = fs.readdirSync(sampleDir).filter((f) => f.endsWith('.json')).length;
  assert.equal(h.totals.regattas, files, 'every results file, and not the stray file');
  const saved = w.drive[w.props.historyFile];
  assert.equal(saved.name, 'regatta-history.json');
  assert.equal(saved.parent, 'root', 'never written into the results folder');

  const page = slots(w.g.doGet({ parameter: { view: 'boats', boat: '8+', season: '2025', school: '</script>' } }).html);
  assert.equal(page.data.totals.boats, h.totals.boats);
  assert.deepEqual(page.start, { view: 'boats', boat: '8+', season: '2025', school: '</script>' });
});

test('doGet reads the saved file when the cache is empty, and says when nothing is built', () => {
  const w = world();
  assert.match(slots(w.g.doGet({}).html).data.error, /not been built/);
  w.g.rebuild();
  Object.keys(w.cache).forEach((k) => delete w.cache[k]);
  assert.ok(slots(w.g.doGet({}).html).data.totals.regattas > 0);
  assert.ok('hist:v1' in w.cache, 'and caches it again');
});

test('rebuildIfChanged rebuilds only when a results file changed; the file is updated in place', () => {
  const w = world();
  w.g.rebuild();
  const id = w.props.historyFile;
  w.logs.length = 0;
  w.g.rebuildIfChanged();
  assert.deepEqual(w.logs, ['No results file has changed since the last build.']);
  w.drive.r0.modified = '2026-02-01T00:00:00Z';
  w.g.rebuildIfChanged();
  assert.match(w.logs[1], /^History built/);
  assert.equal(w.props.historyFile, id);
});

test('installNightly keeps one trigger', () => {
  const w = world();
  w.g.installNightly();
  w.g.installNightly();
  assert.deepEqual(w.triggers.map((t) => t.getHandlerFunction()), ['rebuildIfChanged']);
  w.g.removeNightly();
  assert.equal(w.triggers.length, 0);
});

test('fillPage_ keeps a "$" in the data as it is', () => {
  const w = world();
  const html = w.g.fillPage_(fs.readFileSync(path.join(__dirname, 'history.html'), 'utf8'), '{"x":"$&$1"}', '{}');
  assert.equal(slots(html).data.x, '$&$1');
});
