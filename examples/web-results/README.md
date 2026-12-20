# Publishing regatta results to the public

regattaClock's Primary Finish Timer (PFT) publishes each race once the referee approves it. **Publish Destinations…** (PFT app menu, also on the Configuration screen) chooses where the results go, per regatta. Tick as many as you like; one **Publish** click writes them all.

| Destination | What the public sees | What you need | Effort |
| --- | --- | --- | --- |
| **Results workbook (Excel)** | An `.xlsx` results sheet, shared by link | An OneDrive (or other) folder you can share | None: built in |
| **Web results (JSON) on Google Sites** | A results page on your Google Sites website | A Google account and a Google Sites site | About an hour, once. See [`google-sites/`](google-sites/README.md) |
| **Web results (JSON) on your own web host** | The same results page, on your own site | Any web server (Apache, nginx, shared hosting) | About an hour, once. See [`static/`](static/README.md) |
| **RegattaCentral** | Results on RegattaCentral | — | Coming soon: not available yet |

The two web options use the **same page and the same files**. Choose by where your website already lives. Both can run from one PFT folder at the same time.

**Audience size matters for Google Sites.** Google allows only 30 of the script's executions at once, so a large regatta's audience reloading after popular races can hit that limit. See the [worked example and mitigations](google-sites/README.md#capacity-and-rate-limits-a-risk-for-large-regattas). A plain web host has no such limit.

## What the PFT writes

With **Web results (JSON)** ticked, every Publish rewrites one file per regatta in the folder the PFT chose:

```text
results-<season>-<regatta-name>.json      e.g. results-2026-spring-sprints.json
```

- The season is the regatta date's year.
- The file is rewritten in place, so its name, and its identity in a synced folder, never change during a regatta.
- It holds every race published so far. A race is only published once approved, and if the referee later reopens it, the file keeps its last published result until it is approved and published again.

The [`sample-data/`](sample-data/) folder has three real examples, written by the app itself, covering two seasons and the scratched, DQ and DNF cases.

## The file format (schemaVersion 1)

Anything that can read JSON can show these results. Readers **must ignore fields they don't know**, so the format can grow without breaking existing pages.

| Field | Meaning |
| --- | --- |
| `schemaVersion` | `1`. A higher number means a format this page may not understand. |
| `generator` | Always `"regattaClock"`. Tools skip files without it. |
| `source`, `sourceFile` | Optional. Only in files converted from past results: `source` is `import:xlsx`, `import:pdf-workbench` or `import:pdf-grid`, and `sourceFile` names the original file. The app's own files have neither. The app never overwrites a file whose `source` starts with `import:`. |
| `regatta.name`, `regatta.date`, `regatta.season` | The regatta. `date` is `YYYY-MM-DD` when the schedule's date could be read, otherwise as written. |
| `regatta.regattaKey` | A stable ID for this regatta, which tells same-named regattas in different years apart. |
| `publishedAt` | When the latest race in this file was published (UTC, RFC 3339). Before any race is published (only the schedule so far), when the schedule was published. |
| `races[]` | One entry per race, in race order: every published race, and every other race on the schedule that has entries, marked with `status`. |
| `races[].status` | Optional. `scheduled` for a race listed with its lanes and entries before it has results: empty `results` and `winningTime`, and no `revision` or `publishedAt`. Left out once the race is published. The page shows it as "Scheduled", with its entries, and counts official races ("10 of 47 races official"). |
| `races[].raceNumber`, `title`, `scheduledTime`, `boatClass`, `flightInfo` | The race, as on the heat sheet. |
| `boatClass` (form) | One event code, e.g. `M-1-8+`, `W-Jr-4x`, `M-N-4+`. A coxed four or eight always carries its `+`. A race for one gender and one boat that mixes classes joins them with `/`, in the order 1, 2, 3, 4, 5, Jr, Fr, N, LT: `M-2/Jr-4+`, `W-3/4-8+`. A race that mixes genders or boats (to compress the schedule) lists each event in full, joined with ` & `, women first, then by boat 1x, 2x, 4x, 4+, 8+: `W-1x & M-1x`, `M-1x & M-2x`. Imported past results follow this form; the app writes the heat sheet's event. |
| `races[].winningTime` | The winner's time. |
| `races[].approvedAt`, `races[].publishedAt` | When the referee approved it, and when it was published (UTC). |
| `races[].revision` | Changes whenever anything visible in the race changes. |
| `races[].cancelled` | Optional. `{reason, note}` for a race that was cancelled: `reason` is `weather`, `water` (water / course conditions) or `other` (then `note` says why). Its `results` are empty; its `lanes` still list the boats entered. The PFT writes it when it cancels a race (**Cancel Race**). |
| `regatta.cancelled` | Optional. The same shape for a regatta cancelled outright. Its `races` list is empty. |
| `races[].progression` | Optional. A heat's advancement rule, e.g. `Top 3 to Final` or `Top 2 to Final, Next 2 to Petite Final`. Imported past results use one wording: the first rule is `Top N to <round>` and each later one `Next N to <round>` (the places just behind), with `N` a plain number and the round `Final`, `Semi Final`, `Petite Final` or `Grand Final`. The app writes the Heat Sheet's wording as printed (`3 to Semi Finals`). The page shows it after the race title. |
| `races[].note` | Optional. A remark about the whole race, e.g. `No splits recorded. Only order of finish and winning time.` The page shows it under the race title. The PFT adds it with a race's **Note** button; imported past results carry it too. |
| `races[].lanes` | Lane number → `{school, additionalInfo, status}`, plus the optional `seed`, `athletes`, `formerName` and `info`. `status` is `"SCR"` for a scratched boat, `"EXH"` for an exhibition boat, otherwise empty. |
| `seed` (in lanes) | Optional. The entry's seed from the Heat Sheet, a number. The page shows it in the Info column (`Seed 8`). |
| `athletes` (in lanes) | Optional. The rowers' names as the Heat Sheet prints them, e.g. `Smith/Jones` in a double. The page shows them in the Info column. |
| `info` (in lanes) | Optional. The Info column ready to show, as regattaClock 0.20 and later publish it: the seed, then what tells the boat apart (another class than the race's, an A/B or other note, the rowers' names), without the race's own class or a scratch or exhibition word - e.g. `Seed 3 · B boat · Smith`. Written even when empty. The page shows it as is; for an older file without it, the page builds Info from `seed`, `additionalInfo` and `athletes`. |
| `races[].results[]` | Finish order: `{place, lane, school, additionalInfo, split, time}`. `place` is `1`–`6`, or `DQ`, `DNF`, `DNS` or `EXH` (an exhibition boat, which keeps its time and split). Boats in a dead heat share a place, and the next place is skipped (`2`, `2`, `4`). Files written by regattaClock up to v0.14.0-beta, and imported past results, leave an exhibition boat's `place` empty; the lane's `status` is `"EXH"` either way. Results also carry the optional `formerName`. |
| `additionalInfo` (in lanes and results) | Free text about that entry, often empty: usually the coxswain's or sculler's name as the heat sheet prints it. See [What `additionalInfo` holds](#what-additionalinfo-holds) for the forms used. |
| `formerName` (in lanes and results) | Optional. The name a school rowed under at the time, when it has since been renamed. `school` is always the current name, so one school's results line up across the years. The page shows `ACHS (formerly T.C. Williams)`, and the school filter matches either name. Imported past results carry it. The app writes it only when the PFT has chosen a [school list](#school-list-optional); otherwise `school` is the Heat Sheet's name. |

### School list (optional)

A school list lets the web results name each school one way, whatever the
Heat Sheet printed, and add a renamed school's `formerName`. The PFT chooses
the file in **Publish Destinations**. Without one, `school` is the name the
Heat Sheet printed. Only the web results use it: the results workbook and the
app itself keep the Heat Sheet's names.

It is a JSON file in the same shape as the past-results archive's list:

```json
{
  "schools": {
    "ACHS": ["TC Williams", "TCW"],
    "Washington-Liberty": ["W-L", "Wash-Lee"]
  },
  "renamed": {
    "ACHS": [{ "name": "T.C. Williams", "until": "2021-07-01" }]
  }
}
```

- `schools`: each school's name, and the other spellings it appears under.
  Matching ignores case, periods, apostrophes, hyphens and extra spaces, and a
  trailing boat letter stays on the entry (`TCW B` → `ACHS B`).
- `renamed`: a school's earlier names, each with `until`, the first day of the
  new name. A regatta before that date shows the earlier name as `formerName`.
- Keys starting with `_` are comments.

A name the list doesn't have publishes as printed and is listed in the app's
log, so whoever keeps the list can add it.

### What `additionalInfo` holds

It is text for people to read, not a field to compute with. The app writes the heat sheet's info for each entry. Imported past results use the forms below, and several can appear together, separated by spaces: `B C. Devany`, `M-4-8 C. Mollencop`, `Lightweight Exhibition`.

| Form | Meaning |
| --- | --- |
| A name, e.g. `C. Devany` | The coxswain, or the sculler in a single. The most common value. |
| `A`, `B`, `C`, `D` | A school's 1st, 2nd, 3rd or 4th boat in the same event. |
| `Exhibition` | Rowed for exhibition. It has no place, and the others are placed without it. It may still have a time and a split. |
| An event code, e.g. `M-4-8`, `W-Jr-2x`, `1x` | The boat belongs to a different event from the race's: a school's 4th-string eight in a novice race, or a single in a doubles race. In a combined race placed by group, it names the group. |
| `Lightweight`, `Freshman` | A lightweight or freshman boat in a race that isn't one of those events. |
| `W`, `M`, `LW` | In a race mixing men and women, the boat's gender (`LW`: lightweight women). Each gender is placed separately. |
| `1st`, `2nd`, `3rd`, … | Printed by some sheets in place of `A`, `B`, `C`: which of a school's boats it is (`3rd D. Jones`: the school's 3rd eight). |
| `Heat 1`, `Heat 2`, … | In a final: the heat the boat came from. |
| Other short words, e.g. `LTW`, `JR`, `late to start` | Printed tags and remarks kept as they appear. |

## Getting the file from the PFT laptop to the website

The PFT only ever writes to a folder on the laptop. **For Google Sites,** that folder is a Google Drive for Desktop folder and there is nothing more to do. **For your own web host,** see [Race day in `static/README.md`](static/README.md#race-day-getting-results-from-the-pft-laptop-to-the-web-host). The recommended route is a Drive or OneDrive folder that the host pulls from every minute, which keeps working through venue internet drop-outs.

## Building your own page

[`static/index.html`](static/index.html) is a complete, framework-free reference, one file with no build step. A React, Vue or any other front end needs only two requests:

1. `index.json`: the list of regattas, written by [`static/build-index.py`](static/build-index.py): `{schemaVersion, generatedAt, regattas: [{season, name, date, regattaKey, file, publishedAt, cancelled?}]}`.
2. The chosen regatta's `file`, in the format above.

Fetch both without caching (for example `cache: "no-store"`), so a reload shows a race published a moment ago.
