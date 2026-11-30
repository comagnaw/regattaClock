/**
 * Regatta history - the one implementation (prototype).
 *
 * buildHistory(files) turns parsed web results files (results-*.json,
 * schemaVersion 1, as regattaClock publishes them) into one history object:
 * per school, per season and per regatta counts, and 1st/2nd/3rd placings by
 * round and by boat class. It reads only the published files and never an athlete's name: the
 * athlete count is the seats in each boat that raced, from its boat class.
 *
 * Plain functions with no Node or browser APIs, so the same file runs in Node
 * (build-history.js, history.test.js) and, later, unchanged in Apps Script.
 * See README.md and docs/features/regatta-history.md.
 */

var HISTORY_SCHEMA_VERSION = 1;
var RESULTS_GENERATOR = 'regattaClock';
var RESULTS_SCHEMA_VERSION = 1;

// Round categories, in the order the page shows them.
var ROUNDS = ['final', 'flight', 'heat', 'semi', 'petite', 'other'];

/**
 * roundOf maps a race's flight to its round category. Order matters:
 * "Petite Final" is not a final, and "Semi Final Heat 1" is a semi-final.
 */
function roundOf(flightInfo) {
  var f = String(flightInfo || '').toLowerCase();
  if (/petite/.test(f)) { return 'petite'; }
  if (/semi/.test(f)) { return 'semi'; }
  if (/final/.test(f)) { return 'final'; }
  if (/^heat/.test(f)) { return 'heat'; }
  if (/^flight/.test(f)) { return 'flight'; }
  return 'other';
}

// Boat classes in the order the page shows them; any other class follows.
var BOAT_ORDER = ['1x', '2x', '4x', '4+', '8+'];

/**
 * boatCode is one boat code written the same way: "4x", "4+", "8+". A bare
 * 4 or 8 is a coxed boat, as Heat Sheets print it ("M-1-4"); a bare 1 or 2
 * is a sculling boat. '' when code names no boat.
 */
function boatCode(code) {
  var m = /^(\d)([x+-]?)$/.exec(String(code || '').trim());
  if (!m) { return ''; }
  var type = m[2] || (m[1] === '4' || m[1] === '8' ? '+' : 'x');
  return m[1] + type;
}

/**
 * seatsOf is the number of athletes in one boat code: the rowers ("4" in
 * "4x"), plus one for a coxswain ("+"). 0 when code names no boat.
 */
function seatsOf(code) {
  var c = boatCode(code);
  if (!c) { return 0; }
  return Number(c.charAt(0)) + (c.charAt(1) === '+' ? 1 : 0);
}

/**
 * boatCodes lists the distinct boat classes an event names: one for
 * "M-1-4+", two for "W-1x & M-2x" or "M-1-4x/2x". The boat is the last
 * "-"-separated part of each event; "/" between boats lists several.
 */
function boatCodes(event) {
  var codes = [];
  String(event || '').split(/\s*&\s*/).forEach(function (part) {
    var dash = part.lastIndexOf('-');
    var boats = (dash >= 0 ? part.slice(dash + 1) : part).split('/');
    boats.forEach(function (b) {
      var c = boatCode(b);
      if (c && codes.indexOf(c) < 0) { codes.push(c); }
    });
  });
  return codes;
}

// A boat code written with its type ("2x", "4+", as in "W-Jr-2x" or
// "2x EXH") - never a bare number, which in an entry's info is a seed.
var INFO_BOAT = /(?:^|[\s\-.])(\d)([xX+])(?=$|[\s,)])/g;

/**
 * laneBoat is the boat class of one entry: the race's event when it names
 * one boat class; in a race mixing classes ("W-1x & M-2x"), the boat the
 * entry's info names, if it is one of the race's classes. '' when unknown.
 * Only a boat code is taken from the info - nothing else in it is used or
 * kept.
 */
function laneBoat(raceEvent, additionalInfo) {
  var codes = boatCodes(raceEvent);
  if (codes.length === 1) { return codes[0]; }
  var info = String(additionalInfo || ''), found = [], m;
  INFO_BOAT.lastIndex = 0;
  while ((m = INFO_BOAT.exec(info)) !== null) {
    var c = boatCode(m[1] + m[2].toLowerCase());
    if (found.indexOf(c) < 0) { found.push(c); }
  }
  if (found.length === 1 && (codes.length === 0 || codes.indexOf(found[0]) >= 0)) { return found[0]; }
  return '';
}

/** laneSeats is the athletes in one entry's boat; 0 when unknown. */
function laneSeats(raceEvent, additionalInfo) {
  return seatsOf(laneBoat(raceEvent, additionalInfo));
}

/** acceptFile reports whether data is a results file this code reads. */
function acceptFile(data) {
  return !!data && data.generator === RESULTS_GENERATOR &&
    typeof data.schemaVersion === 'number' && data.schemaVersion <= RESULTS_SCHEMA_VERSION &&
    !!data.regatta && Array.isArray(data.races);
}

/**
 * newestPerRegatta keeps one file per regattaKey - the most recently
 * published - as the results page's regatta list does.
 */
function newestPerRegatta(files) {
  var byKey = {};
  files.forEach(function (f) {
    var key = f.regatta.regattaKey || (f.regatta.season + '|' + f.regatta.name);
    var seen = byKey[key];
    if (!seen || String(f.publishedAt || '') > String(seen.publishedAt || '')) { byKey[key] = f; }
  });
  return Object.keys(byKey).map(function (k) { return byKey[k]; });
}

function emptyPlacings() {
  var p = {};
  ROUNDS.forEach(function (r) { p[r] = [0, 0, 0]; });
  return p;
}

function counts() {
  return { regattas: 0, races: 0, cancelledRaces: 0, boats: 0, athletes: 0, unknownSeats: 0,
           events: {}, schools: {} };
}

function finishCounts(c) {
  c.events = Object.keys(c.events).length;
  c.schools = Object.keys(c.schools).length;
  return c;
}

/**
 * longestRun is the longest run of seasons attended without missing one,
 * counting only seasons that had regattas (allSeasons): a year with none -
 * 2020 - doesn't break a run.
 */
function longestRun(attended, allSeasons) {
  var best = 0, run = 0;
  allSeasons.forEach(function (y) {
    run = attended.indexOf(y) >= 0 ? run + 1 : 0;
    if (run > best) { best = run; }
  });
  return best;
}

/**
 * buildHistory is the whole history from a list of parsed results files.
 * Files this code doesn't read are skipped (see acceptFile); generatedAt is
 * passed in so a build is reproducible.
 */
function buildHistory(files, generatedAt) {
  var regattas = [], seasons = {}, schools = {}, seenBoats = {};
  var skipped = 0;

  var accepted = files.filter(function (f) {
    if (acceptFile(f)) { return true; }
    skipped++;
    return false;
  });

  newestPerRegatta(accepted).forEach(function (file) {
    var g = file.regatta, season = String(g.season || '');
    var rc = counts();
    rc.season = season; rc.date = g.date || ''; rc.name = g.name || ''; rc.regattaKey = g.regattaKey || '';
    if (!seasons[season]) { seasons[season] = counts(); seasons[season].season = season; }
    var sc = seasons[season];
    sc.regattas++;
    if (g.cancelled) {
      rc.cancelled = g.cancelled.reason || 'cancelled';
      regattas.push(finishCounts(rc));
      return;
    }
    var attendedHere = {};

    file.races.forEach(function (race) {
      if (race.status === 'scheduled') { return; }
      if (race.cancelled) { rc.cancelledRaces++; sc.cancelledRaces++; return; }
      rc.races++; sc.races++;
      rc.events[race.boatClass] = true; sc.events[race.boatClass] = true;

      var dns = {};
      (race.results || []).forEach(function (res) { if (res.place === 'DNS') { dns[res.lane] = true; } });

      var boatOfLane = {};
      Object.keys(race.lanes || {}).forEach(function (laneNo) {
        var lane = race.lanes[laneNo];
        var boat = laneBoat(race.boatClass, lane.additionalInfo);
        boatOfLane[laneNo] = boat;
        if (lane.status === 'SCR' || dns[laneNo]) { return; }
        var school = lane.school || '';
        var seats = seatsOf(boat);
        [rc, sc].forEach(function (c) {
          c.boats++;
          c.athletes += seats;
          if (!seats) { c.unknownSeats++; }
          if (school) { c.schools[school] = true; }
        });
        if (!school) { return; }
        var s = schoolRecord(schools, school);
        if (lane.formerName && s.formerNames.indexOf(lane.formerName) < 0) { s.formerNames.push(lane.formerName); }
        var ss = schoolSeason(s, season);
        s.boats++; ss.boats++;
        s.athletes += seats; ss.athletes += seats;
        if (boat) {
          [byBoat(s, boat), byBoat(ss, boat)].forEach(function (b) { b.boats++; b.athletes += seats; });
          seenBoats[boat] = true;
        }
        attendedHere[school] = true;
      });

      var round = roundOf(race.flightInfo);
      (race.results || []).forEach(function (res) {
        var place = Number(res.place);
        if (!(place >= 1 && place <= 3) || !res.school) { return; }
        var s = schoolRecord(schools, res.school);
        var ss = schoolSeason(s, season);
        s.placings[round][place - 1]++;
        ss.placings[round][place - 1]++;
        var boat = boatOfLane[res.lane] || laneBoat(race.boatClass, '');
        if (boat) {
          byBoat(s, boat).placings[round][place - 1]++;
          byBoat(ss, boat).placings[round][place - 1]++;
        }
      });
    });

    Object.keys(attendedHere).forEach(function (school) {
      var s = schools[school];
      s.regattas++;
      schoolSeason(s, season).regattas++;
    });
    regattas.push(finishCounts(rc));
  });

  var allSeasons = Object.keys(seasons).filter(function (y) { return seasons[y].races > 0; }).sort();
  var schoolList = Object.keys(schools).map(function (name) {
    var s = schools[name];
    var attended = Object.keys(s.bySeason).filter(function (y) { return s.bySeason[y].boats > 0; }).sort();
    s.seasons = attended.length;
    s.firstSeason = attended[0] || '';
    s.lastSeason = attended[attended.length - 1] || '';
    s.longestRun = longestRun(attended, allSeasons);
    s.firsts = ROUNDS.reduce(function (n, r) { return n + s.placings[r][0]; }, 0);
    s.formerNames.sort();
    return s;
  }).sort(function (a, b) { return a.school < b.school ? -1 : a.school > b.school ? 1 : 0; });

  regattas.sort(function (a, b) {
    return a.date < b.date ? -1 : a.date > b.date ? 1 : a.name < b.name ? -1 : a.name > b.name ? 1 : 0;
  });
  var seasonList = Object.keys(seasons).sort().map(function (y) { return finishCounts(seasons[y]); });

  return {
    schemaVersion: HISTORY_SCHEMA_VERSION,
    generatedAt: generatedAt || '',
    rounds: ROUNDS,
    boats: boatList(seenBoats),
    skippedFiles: skipped,
    totals: {
      regattas: regattas.length,
      boats: sum(seasonList, 'boats'),
      athletes: sum(seasonList, 'athletes'),
      unknownSeats: sum(seasonList, 'unknownSeats'),
      schools: schoolList.length
    },
    seasons: seasonList,
    regattas: regattas,
    schools: schoolList
  };
}

function schoolRecord(schools, name) {
  if (!schools[name]) {
    schools[name] = { school: name, formerNames: [], regattas: 0, boats: 0, athletes: 0,
                      placings: emptyPlacings(), byBoat: {}, bySeason: {} };
  }
  return schools[name];
}

function schoolSeason(s, season) {
  if (!s.bySeason[season]) {
    s.bySeason[season] = { regattas: 0, boats: 0, athletes: 0, placings: emptyPlacings(), byBoat: {} };
  }
  return s.bySeason[season];
}

// byBoat is a school's (or a school-season's) record in one boat class.
function byBoat(rec, boat) {
  if (!rec.byBoat[boat]) { rec.byBoat[boat] = { boats: 0, athletes: 0, placings: emptyPlacings() }; }
  return rec.byBoat[boat];
}

// boatList is the boat classes raced, in BOAT_ORDER, then any others sorted.
function boatList(seen) {
  var known = BOAT_ORDER.filter(function (b) { return seen[b]; });
  return known.concat(Object.keys(seen).filter(function (b) { return known.indexOf(b) < 0; }).sort());
}

function sum(rows, field) {
  return rows.reduce(function (n, r) { return n + r[field]; }, 0);
}

// Node (build-history.js, the tests); Apps Script has no `module`.
if (typeof module !== 'undefined' && module.exports) {
  module.exports = {
    buildHistory: buildHistory, roundOf: roundOf, boatCode: boatCode, seatsOf: seatsOf, boatCodes: boatCodes,
    laneBoat: laneBoat, laneSeats: laneSeats, acceptFile: acceptFile, longestRun: longestRun, ROUNDS: ROUNDS
  };
}
