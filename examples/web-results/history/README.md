# Regatta history (prototype)

A season-by-season view across every regatta in the web results:

- each school's 1st, 2nd and 3rd places by round;
- each school's mix of boat classes (1x to 8+), and its placings in each;
- the schools that have taken part longest;
- races, boats and athletes per regatta and per season.

**It's a prototype and a side project, not part of regattaClock.**

- It only reads the `results-*.json` files the app publishes (the [web results format](../README.md#the-file-format-schemaversion-1)).
- It changes nothing in the app or its results pages.
- It never uses an athlete's name.

The plan, and why it's built this way: [docs/features/regatta-history.md](../../../docs/features/regatta-history.md).

| File | What it is |
| --- | --- |
| `history.js` | The one implementation. Plain functions with no Node or browser APIs, so the same file can later run in Apps Script. |
| `build-history.js` | Reads a folder of results files and writes `history.json`. |
| `history.html` | One self-contained page that shows `history.json`. |
| `history.test.js`, `google-sites.test.js` | Tests: `node --test examples/web-results/history/*.test.js` |
| [`google-sites/`](google-sites/README.md) | The same page on Google Sites, as its own Apps Script web app. |

## Try it locally

You need Node.js (18 or newer) and Python 3, for the local web server.

```sh
cd examples/web-results/history
node build-history.js ../sample-data history.json   # or the folder of your results files
python3 -m http.server 8000
```

Then open <http://localhost:8000/history.html>. A tab can be linked directly, for example `history.html#seasons`, or one boat class: `history.html#boats/8+`.

`build-history.js` reads subfolders too, and skips:

- files that don't parse;
- files that aren't regattaClock results;
- files in a newer format.

When a regatta has two files, the newest wins. `history.json` is ignored by git: it's built from real results, and this repository is public.

To put it on your Google Sites website, see [`google-sites/`](google-sites/README.md).

## What it counts

- **Boats:** every boat that raced, so not scratched (`SCR`) and not DNS. Exhibition, DQ and DNF boats raced, so they count. Scheduled and cancelled races don't count, and cancelled races are shown on their own.
- **Athletes:** the seats in each boat that raced, from its boat class.
  - The number of rowers, plus one for a coxswain (`+`). A bare `4` or `8` is coxed.
  - So 8+ = 9, 4+ = 5, 4x = 4, 2x = 2, 1x = 1.
  - In a race mixing boat sizes (`W-1x & M-2x`), the boat is read from the entry's info when it names one (`2x`). Otherwise its seats are unknown and counted as such.
  - It's seats, not different people: someone who rows twice counts twice.
- **Races:** every race rowed, so heats, flights, semi-finals and finals each count; scheduled and cancelled races don't. The main measure of how busy a regatta or season was.
- **Boat class:** the boat itself, without gender or level: `1x`, `2x`, `4x`, `4+`, `8+`.
  - `M-1-8+` and `W-Jr-8+` are both `8+`. A bare `4` or `8` is coxed; a bare `1` or `2` is sculled.
  - In a mixed race it's read from the entry's info, as for athletes. A boat whose class is unknown still counts for its school, just not under any class.
  - A school's **share** of a class is its boats in that class out of all its boats raced.
- **Rounds**, from the race's flight:
  - **Final:** Final and Grand Final.
  - **Flight:** each flight's top 3 counts.
  - **Heat**, **Semi-final** and **Petite Final**.
  - **Other:** no flight given, row-offs, and anything else.
- **Placings:** places 1, 2 and 3 in each round. "1sts, any race" adds up every round.
- **Schools:** as published.
  - The past-results archive already uses one name per school.
  - For new regattas, set the PFT's optional **school list** ([format](../README.md#school-list-optional)) so names line up across years.
  - A renamed school's former name is listed under it.
- **Seasons and longest run:** a season counts when a school raced at least one boat. A run of seasons isn't broken by a year with no regattas at all, such as 2020.
