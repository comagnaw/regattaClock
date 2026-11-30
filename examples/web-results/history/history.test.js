// Tests for history.js: node --test examples/web-results/history/
'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('fs');
const path = require('path');
const H = require('./history.js');

test('roundOf', () => {
  const cases = {
    'Final': 'final', 'Grand Final': 'final', 'Petite Final': 'petite', 'Petite Row Off': 'petite',
    'Semi Final 2': 'semi', 'Semi Final Heat 1': 'semi', 'Heat 3': 'heat', 'Flight 2': 'flight',
    '': 'other', 'Row Off': 'other'
  };
  for (const [flight, want] of Object.entries(cases)) {
    assert.equal(H.roundOf(flight), want, flight);
  }
});

test('boatCode and laneBoat', () => {
  assert.deepEqual(['8+', '4', '8', '4x', '1', '2', '2x', 'A'].map(H.boatCode), ['8+', '4+', '8+', '4x', '1x', '2x', '2x', '']);
  assert.deepEqual(H.boatCodes('W-1x & M-2x'), ['1x', '2x']);
  assert.equal(H.laneBoat('M-1-4', ''), '4+');
  assert.equal(H.laneBoat('W-1x & M-2x', '2x EXH'), '2x');
  assert.equal(H.laneBoat('W-1x & M-2x', 'A'), '');
});

test('seatsOf and laneSeats', () => {
  assert.deepEqual(['8+', '4+', '4x', '2x', '1x', '4', '8', '2'].map(H.seatsOf), [9, 5, 4, 2, 1, 5, 9, 2]);
  assert.equal(H.laneSeats('M-1-4', ''), 5, 'a bare 4 is coxed');
  assert.equal(H.laneSeats('W-Jr-8+', '8'), 9, 'a seed is not a boat');
  assert.equal(H.laneSeats('W-1x & M-2x', 'W-1x'), 1);
  assert.equal(H.laneSeats('W-1x & M-2x', '2x EXH'), 2);
  assert.equal(H.laneSeats('W-1x & M-2x', 'A'), 0, "unknown: a mixed race and the lane doesn't say");
  assert.equal(H.laneSeats('W-1x & M-2x', 'W-4x'), 0, "a boat that isn't in the race is not trusted");
  assert.equal(H.laneSeats('M-1-4x/2x', ''), 0);
});

// One made-up regatta covering every rule.
function fixture(over) {
  return Object.assign({
    schemaVersion: 1, generator: 'regattaClock', publishedAt: '2025-05-01T12:00:00Z',
    regatta: { name: 'Test Regatta', date: '2025-05-01', season: '2025', regattaKey: 'k1' },
    races: [
      { raceNumber: 1, boatClass: 'M-1-8+', flightInfo: 'Final',
        lanes: {
          1: { school: 'Snoopy', additionalInfo: '', status: '', athletes: 'A. Rower/B. Rower' },
          2: { school: 'Linus', additionalInfo: '', status: '', formerName: 'Old Linus' },
          3: { school: 'Lucy', additionalInfo: '', status: 'SCR' },
          4: { school: 'Pig Pen', additionalInfo: '', status: '' }
        },
        results: [
          { place: '1', lane: '2', school: 'Linus' }, { place: '2', lane: '1', school: 'Snoopy' },
          { place: 'DNS', lane: '4', school: 'Pig Pen' }
        ] },
      { raceNumber: 2, boatClass: 'W-1x & M-2x', flightInfo: 'Flight 1',
        lanes: {
          1: { school: 'Snoopy', additionalInfo: 'W-1x', status: '' },
          2: { school: 'Linus', additionalInfo: '2x', status: 'EXH' },
          3: { school: 'Lucy', additionalInfo: '', status: '' }
        },
        results: [{ place: '1', lane: '1', school: 'Snoopy' }, { place: '', lane: '2', school: 'Linus' },
                  { place: '2', lane: '3', school: 'Lucy' }] },
      { raceNumber: 3, boatClass: 'M-4+', flightInfo: 'Heat 1', cancelled: { reason: 'weather', note: '' },
        lanes: { 1: { school: 'Snoopy', additionalInfo: '', status: '' } }, results: [] },
      { raceNumber: 4, boatClass: 'M-4+', flightInfo: 'Final', status: 'scheduled',
        lanes: { 1: { school: 'Snoopy', additionalInfo: '', status: '' } }, results: [] }
    ]
  }, over);
}

test('buildHistory counts boats, seats, placings and participation', () => {
  const h = H.buildHistory([fixture()], 'now');
  const reg = h.regattas[0];
  // Race 1: Snoopy + Linus raced (Lucy SCR, Pig Pen DNS) = 2 x 9 seats.
  // Race 2: three boats raced, EXH included: 1 + 2 + unknown.
  assert.deepEqual([reg.races, reg.cancelledRaces, reg.boats, reg.athletes, reg.unknownSeats, reg.events, reg.schools],
    [2, 1, 5, 21, 1, 2, 3]);

  const by = Object.fromEntries(h.schools.map((s) => [s.school, s]));
  assert.deepEqual(by.Linus.placings.final, [1, 0, 0]);
  assert.deepEqual(by.Snoopy.placings.final, [0, 1, 0]);
  assert.deepEqual(by.Snoopy.placings.flight, [1, 0, 0]);
  assert.deepEqual(by.Lucy.placings.flight, [0, 1, 0]);
  assert.equal(by.Snoopy.firsts, 1);
  assert.deepEqual(by.Linus.formerNames, ['Old Linus']);
  assert.equal(by['Pig Pen'], undefined, 'a DNS boat did not take part');
  assert.equal(by.Snoopy.athletes, 10);
  assert.deepEqual([by.Snoopy.seasons, by.Snoopy.regattas, by.Snoopy.firstSeason], [1, 1, '2025']);
});

test('buildHistory counts boats and placings by boat class', () => {
  const h = H.buildHistory([fixture()], 'now');
  assert.deepEqual(h.boats, ['1x', '2x', '8+'], 'classes raced, in page order; the unknown boat is left out');
  const by = Object.fromEntries(h.schools.map((s) => [s.school, s]));
  assert.deepEqual(Object.keys(by.Snoopy.byBoat).sort(), ['1x', '8+']);
  assert.deepEqual([by.Snoopy.byBoat['8+'].boats, by.Snoopy.byBoat['8+'].athletes], [1, 9]);
  assert.deepEqual(by.Snoopy.byBoat['8+'].placings.final, [0, 1, 0]);
  assert.deepEqual(by.Snoopy.byBoat['1x'].placings.flight, [1, 0, 0]);
  assert.deepEqual(by.Linus.byBoat['2x'].boats, 1, 'an EXH boat raced');
  assert.equal(by.Lucy.byBoat['2x'], undefined, "Lucy's boat is unknown");
  assert.deepEqual(by.Lucy.placings.flight, [0, 1, 0], 'its placing still counts for the school');
  assert.deepEqual(by.Snoopy.bySeason['2025'].byBoat['1x'].placings.flight, [1, 0, 0]);
});

test('no athlete names in the output', () => {
  const out = JSON.stringify(H.buildHistory([fixture()], 'now'));
  assert.ok(!out.includes('A. Rower'));
  assert.ok(!/"athletes":"/.test(out));
});

test('newest file per regatta, foreign files skipped, cancelled regatta', () => {
  const older = fixture({ publishedAt: '2025-04-01T00:00:00Z' });
  older.races = older.races.slice(0, 1);
  const foreign = Object.assign(fixture(), { generator: 'someone-else' });
  const cancelled = fixture({ regatta: { name: 'Washed Out', date: '2024-05-01', season: '2024', regattaKey: 'k2',
                                         cancelled: { reason: 'weather', note: '' } }, races: [] });
  const h = H.buildHistory([older, fixture(), foreign, cancelled], 'now');
  assert.equal(h.skippedFiles, 1);
  assert.equal(h.regattas.length, 2);
  assert.equal(h.regattas[1].races, 2, 'the newer file wins');
  assert.equal(h.regattas[0].cancelled, 'weather');
});

test('longest run skips seasons with no regattas', () => {
  const all = ['2018', '2019', '2021', '2022'];
  assert.equal(H.longestRun(['2018', '2019', '2021'], all), 3);
  assert.equal(H.longestRun(['2018', '2021', '2022'], all), 2);
});

test('the sample data builds', () => {
  const dir = path.join(__dirname, '..', 'sample-data');
  const files = fs.readdirSync(dir).filter((f) => f.endsWith('.json'))
    .map((f) => JSON.parse(fs.readFileSync(path.join(dir, f), 'utf8')));
  const h = H.buildHistory(files, 'now');
  assert.equal(h.regattas.length, files.length);
  assert.ok(h.totals.boats > 0 && h.totals.athletes > h.totals.boats);
  assert.equal(h.skippedFiles, 0);
});
