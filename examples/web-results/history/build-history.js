#!/usr/bin/env node
/**
 * Build history.json from a folder of regattaClock web results (prototype).
 *
 * Usage:  node build-history.js RESULTS_DIR [OUT]
 *
 * Reads every results-*.json in RESULTS_DIR (and its subfolders) and writes
 * the history (history.js) to OUT, by default RESULTS_DIR/history.json.
 * Files that don't parse, or aren't regattaClock results, are skipped and
 * listed - never fatal. Node's standard library only.
 */
'use strict';

const fs = require('fs');
const path = require('path');
const { buildHistory } = require('./history.js');

function resultsFiles(dir) {
  const out = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      out.push(...resultsFiles(p));
    } else if (/^results-.*\.json$/i.test(entry.name)) {
      out.push(p);
    }
  }
  return out.sort();
}

function main(argv) {
  if (argv.length < 1) {
    console.error('usage: node build-history.js RESULTS_DIR [OUT]');
    return 2;
  }
  const dir = argv[0];
  const out = argv[1] || path.join(dir, 'history.json');
  const files = [];
  for (const p of resultsFiles(dir)) {
    try {
      files.push(JSON.parse(fs.readFileSync(p, 'utf8')));
    } catch (err) {
      console.error(`skip ${path.basename(p)}: ${err.message}`);
    }
  }
  const history = buildHistory(files, new Date().toISOString());
  fs.writeFileSync(out, JSON.stringify(history) + '\n');
  const t = history.totals;
  console.log(`${out}: ${t.regattas} regattas, ${t.schools} schools, ${t.boats} boats, ` +
              `${t.athletes} athletes (seats; ${t.unknownSeats} boats unknown)` +
              (history.skippedFiles ? `, ${history.skippedFiles} files skipped` : ''));
  return 0;
}

process.exitCode = main(process.argv.slice(2));
