# Regatta history: analytics across published results (side project)

**Status: phase 2 built (2026-11-30): the local prototype, and the same page on Google Sites.** This is not part of the regattaClock app. It's in [`examples/web-results/history/`](../../examples/web-results/history/README.md).

## Why

The web results now hold every regatta since 2011:

- 115 past regattas, converted;
- every regatta the Primary Finish Timer publishes from now on.

That history can answer questions no single results page does:

- which schools win Finals, season by season;
- which schools have taken part longest;
- which boat classes each school races most, and where it places in each (added 2026-11-30);
- how many races, boats and athletes each regatta and season had.

## What it must not do

- **Distract from the app.** regattaClock times races and publishes results. The history only **reads** the published `results-*.json` files and changes nothing in the app, its results format or its results pages. The format is pinned by the contract test (`internal/publish/webjson`), so it's a stable thing to build on.
- **Use athletes' names.** The athlete count is the seats in each boat that raced, worked out from its boat class. `lanes[].athletes` is never read, and the history holds no names.
- **Need a database or paid hosting.** The data is small (about 24,000 boats across 115 regattas), so one precomputed `history.json` file is enough. The tools are free: Node locally, then Apps Script and Google Sites, as for the results page. No NoSQL store and no Azure.

## Definitions

The counting rules are in [the prototype's README](../../examples/web-results/history/README.md#what-it-counts). In short:

- **Boats:** boats that raced. Exhibition, DQ and DNF count; scratched and DNS don't.
- **Athletes:** seats raced (8+ = 9, 4+ = 5, 4x = 4, 2x = 2, 1x = 1; a bare 4 or 8 is coxed).
- **Races:** every race rowed (heats, flights, semi-finals and finals), not scheduled or cancelled. The measure of how busy a regatta or season was.
- **Events are not counted** (dropped 2026-11-30). A season's distinct events can't be added up from its regattas, so the figure confused more than it told; races measure how busy a season was.
- **Boat class:** the boat alone, without gender or level (`1x`, `2x`, `4x`, `4+`, `8+`), so `M-1-8+` and `W-Jr-8+` are both `8+`.
- **Placings:** 1st, 2nd and 3rd by round:
  - Final and Grand Final, the headline;
  - each flight's top 3 (decided 2026-11-30);
  - heats, semi-finals and Petite Finals;
  - "1sts, any race", for anyone who wants the most wins overall.
- **Schools:** as published. The archive already uses one name per school, and live regattas match it when the PFT sets a school list. The history does no name-matching of its own.

## Phase 1: try it locally (built)

`build-history.js` runs over a folder of results files and writes `history.json`, and `history.html` shows it. The page has five views, with a season filter and a school filter:

- **Schools:** sortable; click a school for its record by season and by boat class.
- **Boat classes:**
  - **Mix of classes:** each school's boats in each class, as a share of all its boats. Sort a class to see who races it most.
  - **One class** (for example 1x): its schools ranked by Final placings, with each school's boats and share in that class.
- **Longest participation.**
- **Seasons:** click a season for its counts by regatta.
- **Regattas.**

Over the archive it reports:

- 115 regattas and 111 schools;
- 23,708 boats raced, with seats unknown for 16 boats in races mixing boat sizes;
- 155,821 seats;
- boat classes 1x, 2x, 4x, 4+ and 8+, with 23,692 of the boats classed (all but the 16 unknown).

## Phase 2: on Google Sites (built)

Setup and details: [`examples/web-results/history/google-sites/`](../../examples/web-results/history/google-sites/README.md).

- **A separate Apps Script project.** It's not the results web app, so neither affects the other.
  - `HistoryBuild.gs` and `History.html` are copies of `history.js` and `history.html`, unchanged: one implementation and one page for both phases.
  - `Code.gs` reads the same Drive results folder as [the results page](../../examples/web-results/google-sites/README.md) does, and never writes to it.
- **Rebuilding:** a nightly trigger rebuilds only when a results file was added or changed; `rebuild` can be run by hand after a regatta. The history is saved to the script's own `regatta-history.json` in My Drive, which it can write under the `drive.file` scope; it has read-only access to everything else.
- **The page:** `doGet` fills the page's two `application/json` blocks with the saved history (through a cache) and the view to open (`?view=boats&boat=8%2B&season=2025`), so a visit is one short execution and never waits for a build. It's embedded in Google Sites like the results page.
- **Checked** by `google-sites.test.js`, which runs `Code.gs` and `history.js` together against stand-ins for the Google services, and by rendering the filled page. Not yet run in a real Apps Script project.

## Open questions

- **Which views matter most** once you've used phase 1? For example: a school's record by full event (`W-1-8+` rather than `8+`), boat-class trends by season, or head-to-head between schools.
- **Should a race with no flight count as a Final** when it's the only race of its event at the regatta? There are 279 such races in the archive. Today they count as "Other".
- **Whether to publish it at all,** or keep it as a tool for the organizers.
