/**
 * Regatta history - Google Apps Script web app (phase 2 of the history side
 * project; see ../README.md and docs/features/regatta-history.md).
 *
 * A separate project from the results web app (../../google-sites/): it reads
 * the same private Drive folder of results-*.json files, builds the history
 * with HistoryBuild.gs (a copy of ../history.js, unchanged), and serves
 * History.html (a copy of ../history.html, unchanged) with the history inside
 * it. It never writes to the results folder.
 *
 * Building reads every results file (about a minute for 100+ regattas), so a
 * visitor never waits for it: rebuild() saves the history to one Drive file
 * the script creates (regatta-history.json, in the deploying account's My
 * Drive), and doGet only reads that file, through a cache. A daily trigger
 * (installNightly) rebuilds it when the results folder has changed; run
 * rebuild() by hand after a regatta to see it sooner.
 *
 * Setup: see README.md in this folder.
 */

// The results folder's ID - the same folder as the results web app:
// drive.google.com/drive/folders/<ID>
var FOLDER_ID = 'PASTE_FOLDER_ID_HERE';

var RESULTS_NAME = /^results-.*\.json$/i; // anything else in the folder is ignored
var HISTORY_FILE_NAME = 'regatta-history.json';
var NIGHTLY_HOUR = 2;                     // the daily check runs between 2 and 3 a.m. (manifest time zone)
var CACHE_KEY = 'hist:v1';
var CACHE_TTL = 21600;                    // 6 h, CacheService's maximum
var CHUNK = 90 * 1024;                    // under CacheService's 100 KB per-value limit

/** Web app entry point: History.html with the history and the view to open. */
function doGet(e) {
  var p = (e && e.parameter) || {};
  var open = { view: p.view || '', boat: p.boat || '', season: p.season || '', school: p.school || '' };
  var data;
  try {
    data = historyText_();
  } catch (err) {
    console.warn('doGet: ' + err.message);
    data = JSON.stringify({ error: 'The history has not been built yet.' });
  }
  return HtmlService.createHtmlOutput(fillPage_(pageSource_(), data, safeJSON_(open)))
    .setTitle('Regatta History')
    .addMetaTag('viewport', 'width=device-width, initial-scale=1')
    .setXFrameOptionsMode(HtmlService.XFrameOptionsMode.ALLOWALL); // lets Google Sites embed it
}

/**
 * Builds the history from every results file in the folder and saves it. Run
 * it from the editor after a regatta, or let installNightly() do it.
 */
function rebuild() {
  var t0 = Date.now();
  var listed = listFolder_(), files = [], unreadable = 0;
  listed.forEach(function (f) {
    try {
      files.push(JSON.parse(DriveApp.getFileById(f.id).getBlob().getDataAsString('UTF-8')));
    } catch (err) {
      unreadable++; // e.g. a file caught mid-sync: skipped, not fatal
      console.warn('Skipping ' + f.name + ': ' + err.message);
    }
  });
  var history = buildHistory(files, new Date().toISOString()); // HistoryBuild.gs
  var text = JSON.stringify(history);
  saveHistory_(text);
  PropertiesService.getScriptProperties().setProperty('signature', signature_(listed));
  var t = history.totals;
  console.log('History built from ' + listed.length + ' file(s) in ' + Math.round((Date.now() - t0) / 1000) + ' s: ' +
              t.regattas + ' regattas, ' + t.schools + ' schools, ' + t.boats + ' boats, ' + t.athletes + ' athletes (seats)' +
              (history.skippedFiles + unreadable ? '; skipped ' + (history.skippedFiles + unreadable) + ' file(s)' : '') + '.');
  return history;
}

/** The daily trigger's target: rebuild only when a results file has changed. */
function rebuildIfChanged() {
  var before = PropertiesService.getScriptProperties().getProperty('signature');
  if (before === signature_(listFolder_())) {
    console.log('No results file has changed since the last build.');
    return;
  }
  rebuild();
}

/** Run once from the editor: authorizes access, builds the history, and logs it. */
function checkSetup() {
  console.log('Results folder "' + DriveApp.getFolderById(folderId_()).getName() + '".');
  var h = rebuild();
  h.seasons.forEach(function (y) {
    console.log('  ' + y.season + ': ' + y.regattas + ' regatta(s), ' + y.races + ' races, ' + y.boats + ' boats');
  });
  console.log('Saved to "' + HISTORY_FILE_NAME + '" in My Drive (file ' +
              PropertiesService.getScriptProperties().getProperty('historyFile') + ').');
}

/** Run once from the editor: checks for changed results every night. removeNightly() undoes it. */
function installNightly() {
  removeNightly();
  ScriptApp.newTrigger('rebuildIfChanged').timeBased().everyDays(1).atHour(NIGHTLY_HOUR).create();
  console.log('Nightly check installed: the history is rebuilt after ' + NIGHTLY_HOUR + ' a.m. when results have changed.');
}

function removeNightly() {
  ScriptApp.getProjectTriggers().forEach(function (t) {
    if (t.getHandlerFunction() === 'rebuildIfChanged') { ScriptApp.deleteTrigger(t); }
  });
}

// --- the page -----------------------------------------------------------------

// The two empty blocks in History.html that the history and the view fill.
var DATA_SLOT = '<script type="application/json" id="history-data"></script>';
var START_SLOT = '<script type="application/json" id="history-start"></script>';

function pageSource_() {
  return HtmlService.createHtmlOutputFromFile('History').getContent();
}

/** The page with its two slots filled. data and start are JSON text. */
function fillPage_(html, data, start) {
  if (html.indexOf(DATA_SLOT) < 0 || html.indexOf(START_SLOT) < 0) {
    throw new Error('History.html is missing its history-data or history-start block: paste ../history.html again.');
  }
  // Split and join, never replace(): a "$" in the data would be read as a pattern.
  return html.split(DATA_SLOT).join(filled_(DATA_SLOT, safeText_(data)))
             .split(START_SLOT).join(filled_(START_SLOT, start));
}

/** An empty <script ...></script> slot with text inside it. */
function filled_(slot, text) {
  var end = slot.length - '</script>'.length;
  return slot.slice(0, end) + text + slot.slice(end);
}

// --- the saved history ------------------------------------------------------

/** The history JSON text: from the cache, else from the saved Drive file. */
function historyText_() {
  var cached = cacheGet_();
  if (cached !== null) { return cached; }
  var id = PropertiesService.getScriptProperties().getProperty('historyFile');
  if (!id) { throw new Error('No history file yet: run rebuild() or checkSetup().'); }
  var text = DriveApp.getFileById(id).getBlob().getDataAsString('UTF-8');
  cachePut_(text);
  return text;
}

/**
 * Writes the history to the script's own Drive file - created on the first
 * build, then updated in place - and caches it. The Drive advanced service
 * does the writing, under the drive.file scope: the script can change only
 * files it created, never the results.
 */
function saveHistory_(text) {
  var props = PropertiesService.getScriptProperties();
  var id = props.getProperty('historyFile');
  var blob = Utilities.newBlob(text, 'application/json', HISTORY_FILE_NAME);
  if (id) {
    try {
      Drive.Files.update({}, id, blob);
    } catch (err) {
      console.warn('Could not update the history file (' + err.message + '); creating a new one.');
      id = null;
    }
  }
  if (!id) {
    id = Drive.Files.create({ name: HISTORY_FILE_NAME, mimeType: 'application/json' }, blob).id;
    props.setProperty('historyFile', id);
  }
  cachePut_(text);
}

/** Stored gzipped and in chunks, so any size fits CacheService's limit. */
function cachePut_(text) {
  var cache = CacheService.getScriptCache();
  var gz = Utilities.base64Encode(Utilities.gzip(Utilities.newBlob(text, 'application/json')).getBytes());
  var put = {}, count = Math.ceil(gz.length / CHUNK);
  for (var c = 0; c < count; c++) { put[CACHE_KEY + ':' + c] = gz.substr(c * CHUNK, CHUNK); }
  put[CACHE_KEY] = String(count);
  try { cache.putAll(put, CACHE_TTL); } catch (err) { console.warn('cache: ' + err.message); }
}

function cacheGet_() {
  var cache = CacheService.getScriptCache();
  var head = cache.get(CACHE_KEY);
  if (head === null) { return null; }
  var n = Number(head), keys = [];
  for (var i = 0; i < n; i++) { keys.push(CACHE_KEY + ':' + i); }
  var parts = cache.getAll(keys), b64 = '';
  for (var j = 0; j < n; j++) {
    if (parts[keys[j]] === undefined) { return null; } // a chunk expired first
    b64 += parts[keys[j]];
  }
  var blob = Utilities.newBlob(Utilities.base64Decode(b64), 'application/x-gzip');
  return Utilities.ungzip(blob).getDataAsString('UTF-8');
}

// --- the results folder -----------------------------------------------------

/** [{id, name, modified}] for every results file in the folder. */
function listFolder_() {
  var folder = folderId_(), out = [], token;
  do {
    var page = Drive.Files.list({
      q: "'" + folder + "' in parents and trashed = false",
      fields: 'nextPageToken, files(id, name, modifiedTime)',
      pageSize: 1000, pageToken: token,
      // A folder in a Shared Drive is invisible to the listing without these.
      supportsAllDrives: true, includeItemsFromAllDrives: true, corpora: 'allDrives'
    });
    (page.files || []).forEach(function (f) {
      if (RESULTS_NAME.test(f.name)) {
        out.push({ id: f.id, name: f.name, modified: new Date(f.modifiedTime).getTime() });
      }
    });
    token = page.nextPageToken;
  } while (token);
  return out;
}

/** What the folder holds, as one string: changes when any results file does. */
function signature_(listed) {
  return listed.map(function (f) { return f.id + ':' + f.modified; }).sort().join(',');
}

function folderId_() {
  if (FOLDER_ID === 'PASTE_FOLDER_ID_HERE') {
    throw new Error('Set FOLDER_ID in Code.gs to the results folder ID.');
  }
  return FOLDER_ID;
}

// --- helpers ------------------------------------------------------------------

/** JSON safe to print inside a <script> block. */
function safeJSON_(v) {
  return safeText_(JSON.stringify(v));
}

function safeText_(json) {
  return json
    .replace(/</g, '\\u003c')
    .replace(/\u2028/g, '\\u2028')
    .replace(/\u2029/g, '\\u2029');
}
