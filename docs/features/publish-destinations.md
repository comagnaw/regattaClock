# Publish destinations: Excel, web JSON, and later RegattaCentral and X

**Status (2026-11-22): built** (#143 engine, #144 PFT dialog). How an organization hosts the web results is in [Hosting the web results](#hosting-the-web-results). **Planned (2026-12-22):** social posting to X as a PFT destination, replacing the Social Media (SOM) sidecar — see [Planned: X (social post)](#planned-x-social-post).

Before this, the Primary Finish Timer's (PFT) per-race **Publish** button wrote exactly one thing: the regatta's results workbook (`<Name> - <Date> Results.xlsx`) into a folder the PFT picks, normally an OneDrive-synced one. This doc makes the destination a **per-regatta choice made on the PFT**. The PFT can enable **one or more** destinations, and one Publish click writes every enabled destination.

## Why

- **The OneDrive/Excel path is painful to run,** but the public may still expect the workbook, so it stays as an option rather than being replaced.
- **A public web page works.** A proof of concept served results to the general public from the club's Google Sites website:
  - an Apps Script web app reads `results-*.json` from a **private Google Drive folder**;
  - Google Drive for Desktop on the PFT laptop keeps that folder synced;
  - the app is embedded in a Google Sites page.

  The same JSON serves just as well from any plain web host. Both routes are in [`examples/web-results/`](../../examples/web-results/README.md).
- **RegattaCentral (RC)** is a plausible third destination. Its write path exists only as a CLI on the `regattacentral-heatsheet-investigation` branch, so it isn't a guaranteed delivery. It needs a slot in the design, not an implementation.

## Decisions (author, 2026-11-21)

1. **Several destinations at once.** Publish fans out to every enabled destination. This lets the workbook stay as a fallback while the web page beds in.
2. **The PFT chooses, not the RD.** Every destination so far is a folder that only the PFT laptop has mapped (an OneDrive library, or a Google Drive for Desktop folder). The RD machine usually has neither, so it can't sensibly choose or check them.

   This **supersedes** the RD-owned `ResultsDestination` in [personas/operational-state.md](personas/operational-state.md). That field (`store.PublishConfig` in `regattaSchedule.json`) never had a writer and is removed.
3. **The choice is stored per regatta, in the PFT's `finish.json`,** next to the results folder the PFT already records there (`FinishLog.ResultsDir`).
   - `finish.json` lives in the shared `regattaData`, so a replacement PFT laptop inherits the choice.
   - A new regatta starts clean, the same rule as today's results folder.
4. **Every destination renders the same in-memory view** (`publish.BuildView` / `publish.ScheduleView`) and is never a source of truth. This is the "cache, never authority" rule in [future-result-driven-persona.md](personas/future-result-driven-persona.md).

## Destinations

| Kind ID | Label | Needs a folder | Output | Status |
| --- | --- | --- | --- | --- |
| `spreadsheet` | Results workbook (Excel) | yes | `<Name> - <Date> Results.xlsx`, with the hidden `_regattaClock` ledger sheet | shipped (#126, #127), unchanged |
| `webjson` | Web results (JSON) | yes | `results-<season>-<slug>.json` (schema below) | shipped (#143, #144) |
| `regattacentral` | RegattaCentral | no | RC v4 API upload | registered as **coming soon**, disabled until the RC branch lands |
| `x` | X (social post) | no | one post per race | planned; **coming soon** until the X API investigation is done ([below](#planned-x-social-post)) |

## Design

### Destination interface (`internal/publish`)

`Meta`, `LedgerEntry`, `Ledger` and `Published` (with `CheckRegatta`) move up from `internal/publish/spreadsheet`, because none of them is spreadsheet-specific. `spreadsheet` keeps type aliases, so its callers don't change.

```go
// A Destination renders the publish view into one external form.
type Destination interface {
    Read(dir string, meta Meta) (Published, error)   // prior state + ledger; missing = empty
    Write(dir string, meta Meta, races []PublishableRace, ledger Ledger) error
    FileName(meta Meta) string                       // for prompts and error messages
}

type Kind struct {
    ID          string // "spreadsheet", "webjson", "regattacentral"
    Label       string // from internal/common
    NeedsFolder bool
    Available   bool   // false = shown disabled, "coming soon"
    New         func() Destination
}

var Kinds = []Kind{ /* spreadsheet, webjson, regattacentral */ }
func KindByID(id string) (Kind, bool)
```

This follows two existing patterns: `persona.Registry` (a list of struct literals) and `secretstore.Backend` (one interface, several implementations).

- `dir` is ignored when `NeedsFolder` is false.
- RC's own parameters (base URL, regatta ID) already live in the deployment-level `personacfg`, and its credentials in `secretstore`.

### `webjson`: the format the Google Sites page reads (schemaVersion 1)

The file is `results-<season>-<slug>.json`:

- `season` is the regatta date's year;
- `slug` is the regatta name lower-cased, with runs of non-alphanumerics turned into `-`.

The Apps Script lists `results-*.json` in its folder, so **no `index.json`** is written or maintained.

```json
{
  "schemaVersion": 1,
  "generator": "regattaClock",
  "regatta": { "name": "…", "date": "YYYY-MM-DD", "season": "2026", "regattaKey": "12 hex" },
  "publishedAt": "RFC 3339 UTC",
  "races": [{
    "raceNumber": 1, "title": "Race 1 - W-1x - Final", "scheduledTime": "09:00 AM",
    "boatClass": "W-1x", "flightInfo": "Final", "note": "", "winningTime": "07:03.6",
    "approvedAt": "RFC 3339 UTC", "revision": "16 hex", "publishedAt": "RFC 3339 UTC",
    "lanes":   { "3": { "school": "…", "additionalInfo": "…", "status": "" } },
    "results": [{ "place": "1", "lane": "3", "school": "…", "additionalInfo": "…",
                  "split": "00:00.0", "time": "07:03.6" }]
  }]
}
```

This is the proof-of-concept format plus two fields. **`generator`** marks the file as RegattaClock's, so `Read` can refuse one it didn't write. A per-race **`publishedAt`** is the second. `regatta.date` is ISO when the schedule's date parses, so the page can sort regattas, and is passed through as written otherwise.

**`results`** holds only rows that have a lane: the boats the referee approved, an exhibition boat included. They are in the order the boats crossed the line (the finish timer's lap rows, so normally split order), with a DQ or exhibition boat where it crossed and a DNF or DNS boat in the row the finish timer gave it, usually the last. Referee Approval and View Results list the rows in the same order, followed by any scratched lanes, as the web page does. `place` is `1`–`6`, `DQ`, `DNF`, `DNS` or `EXH`. Boats in a dead heat share a place, and the boats behind skip it (`2`, `2`, `4`). Earlier releases, up to v0.14.0-beta, wrote an exhibition boat's place empty, and imported past-results files still have it that way. The next publish fills it in for a carried-forward race from the lane's `EXH` status. A lap the finish timer captured but never put in a lane, such as an extra **Lap** tap or one of the unused lap rows, is not a result and is left out. The workbook has no lane column for such a row either. An older file that holds such rows is cleaned up by the next publish, because carried-forward races are written back through the same path.

With `publishedAt`, the file carries its own ledger (`revision` + `publishedAt` per race), as the workbook's hidden sheet does. `Read` rebuilds `Published{RegattaKey, Ledger, Rows}` from the file, so re-publish detection and the carry-forward of un-approved races (`mergePublished`) work the same as for Excel.

**Writing:**

- The file is written in place with `filesystem.SaveBytesFileInPlace`, the same as the workbook. Keeping the file's identity keeps its Drive file ID stable, and the Apps Script's cache is keyed on that ID plus the last-modified time.
- A file with a different `regattaKey` is refused (`ErrOtherRegatta`). A `.json` file that isn't a regattaClock results file is refused as foreign. Both match the workbook's guards.

### PFT-owned settings (`finish.json`)

```go
type PublishSettings struct {
    Destinations []string          `json:",omitempty"` // kind IDs, in display order
    Dirs         map[string]string `json:",omitempty"` // kind ID -> folder, for NeedsFolder kinds
}
// FinishLog gains: Publish *PublishSettings `json:",omitempty"`
```

- **Old files keep working.** With no `Publish` block, the destinations are `["spreadsheet"]` and the spreadsheet folder is the legacy `ResultsDir`. Saving writes the new form and clears `ResultsDir`.
- **Per-machine "last used" folders** stay preferences and are only offered as defaults:
  - `PrefResultsDir` for the spreadsheet;
  - `PrefResultsDir + "." + kind` for the others.
- **Saving keeps today's `setResultsDir` guards:** publisher only, refused while writes are blocked, rolled back if the save fails.

### PFT UI

- **"Publish Destinations…" menu item.** It's PFT-only and appears when `isPublisher()` is true.
  - The dialog has one row per kind: a checkbox, the folder, and **Choose…** for kinds that need a folder.
  - RC is disabled with "coming soon".
  - Ticking a folder kind that has no folder yet opens the folder picker.
  - At least one destination must stay enabled.
- **Startup.** The existing folder flow (reachable / unreachable / offer last-used / pick) runs once for each enabled folder kind, in order. Prompts name the destination, for example "Choose the folder for Web results (JSON)…".
- **Configuration screen.** The single results-folder row becomes a read-only summary of the enabled destinations and folders, with a button that opens the same dialog.
- **Strings** live in `internal/common`. Styled text comes from `internal/text` factories (AGENTS.md).

### Publishing and button state

- **Each destination is read, merged and written independently.** A workbook open in Excel (`ErrLocked`) doesn't block the web JSON. Successful destinations record their ledger, and failures are collected into one dialog, worded per destination through the existing `publishErrorMessage` mapping.
- **"Published" means published everywhere.** The PFT keeps a ledger per kind. A race's "published revision" is its revision only when every enabled destination holds that same revision; otherwise it's blank. `derivePublishState` is unchanged: a destination that lags, failed, or was just added shows **Re-publish**, and re-publishing back-fills it.
- **Changing destinations mid-regatta** re-runs the ledger load for the new set.

## Planned: X (social post)

Social posting is a **PFT publish destination**, not a sidecar persona. It
replaces the Social Media (SOM) design, which was a `social-post` sidecar
capability ([closed/social-media.md](personas/closed/social-media.md)), and
with it the sidecar framework that SOM was the last consumer of
([sidecar-personas.md](personas/sidecar-personas.md)).

### Decisions (author, 2026-12-22)

1. **A destination on the PFT.** X is enabled and set up in **Publish
   Destinations…** like the web JSON and RC, and the race's **Publish**
   button posts it. Only the primary FT posts, and only an approved result
   (`store.CanPublish`), as for every destination.
2. **Review before posting, with an off switch.** By default, Publish
   writes the file destinations, then opens a review pop-up holding the
   post's text - `publish.RenderText(pr)` in a monospace, editable box,
   room for a comment or hashtag, and a character count - with **Post**
   and **Skip**. **Skip** leaves X unposted for that race; the files are
   already written. A per-regatta setting turns the review off: the
   standard text is then posted as it is.
3. **Corrections are deliberate (option a).** Once a race is posted, X
   counts as up to date for it. A result revised after posting makes
   **Re-publish** rewrite the files only; X is not posted again. The
   operator is then offered **Post correction**, which opens the review
   pop-up pre-filled with "Correction -" and the revised text; declining
   leaves the original post as the only one. With the review switched off,
   a correction is never posted on its own - the offer still appears.

### How it differs from the file destinations

The file destinations are regenerated whole on every publish, and each
keeps its ledger inside its own file. A post is the opposite: one per race,
public at once, and not something the app can rewrite or read back. So X
needs a second destination shape, which RegattaCentral's per-race upload is
expected to share:

```go
// A Poster sends one race to a service. It is never asked to rewrite what
// it already sent.
type Poster interface {
    Post(ctx context.Context, meta Meta, race PublishableRace, text string) (PostRef, error)
}

type PostRef struct {
    ID       string    // the service's ID for the post (or upload)
    Revision string    // publish.Revision of the result that was posted
    PostedAt time.Time
}
```

- **The ledger lives in the PFT's settings in `finish.json`,** not in a
  file: `PublishSettings` gains `Posts map[string]map[int]PostRef` (kind,
  then race) and `ReviewPosts *bool` (unset = on). `finish.json` is in the
  shared `regattaData`, so a replacement PFT laptop knows what was posted
  and does not post it again.
- **Button state.** "Published means published everywhere" holds, with
  one change for a posted kind: it counts as up to date once the race has
  a `PostRef`, whatever its revision. A race never posted (skipped, or
  the post failed) still lags, so **Re-publish** tries X again - a
  failure (rate limit, no internet) is retried by the operator, never
  silently dropped.
- **Correction offer.** After a Re-publish, if the race's `PostRef`
  carries an older revision than the result now published, the PFT asks
  "Race 7 was posted to X before this change. Post a correction?"
  (**Post correction…** / **Not now**). A correction is a new post; its
  `PostRef` replaces the old one, so the offer is not repeated for the
  same revision.
- **Publish Schedule** leaves X out, as it does every destination that
  does not list the whole schedule.
- **Credentials** go in `secretstore`, never in `finish.json`, as for RC.
- **Off the UI goroutine.** The post runs with the other destinations in
  `publishTargets`; a failure joins the same one dialog, worded per
  destination.

### Before it can be built

- **The X API investigation** - authentication, account tier, cost, rate
  limits - is a prerequisite research step, as
  [heatsheet-rc-pivot-investigation.md](personas/heatsheet-rc-pivot-investigation.md)
  is for RC. Until then the `x` kind is registered as **coming soon**.
- **Post length.** `RenderText` for a six-lane race with long school names
  can run past X's limit for a standard account. The review pop-up shows a
  count and won't post an over-long text; with the review off, the text
  needs a fitting rule (shorter school names, or dropping split times) -
  to settle with the investigation.

## Existing-code reuse

- **Publish view:** `publish.BuildView`, `ScheduleView` and `Revision` (`internal/publish/publish.go`). Every destination renders from these.
- **Carry-forward:** `mergePublished` and `publishResults` (`internal/regatta/publish_results.go`). They become generic over `Destination` instead of calling `spreadsheet` directly.
- **Folder flow:** `ensureResultsDir`, `pickResultsFolder` and `setResultsDir`. They become parameterized by kind.
- **File writes:** `filesystem.SaveBytesFileInPlace`, which keeps file identity for OneDrive, Drive and Excel.
- **RC:** `internal/regattacentral`, `personacfg.RegattaCentral` and `secretstore` for the future RC `Destination`.
- **X:** `publish.RenderText` for the post's text, `secretstore` for its credentials, and the PFT's existing per-destination error dialog.

## Hosting the web results

The app's contract ends at "write `results-*.json` into the PFT's chosen folder". Getting that file in front of the public is the organization's choice. [`examples/web-results/`](../../examples/web-results/README.md) documents the routes, for a volunteer setting one up:

- **Google Sites + Apps Script** ([`google-sites/`](../../examples/web-results/google-sites/README.md)): nothing to host. The script lists the private Drive folder itself.
- **Any plain web host** ([`static/`](../../examples/web-results/static/README.md)): one `index.html`, plus a small `build-index.py` that writes the `index.json` regatta list. A plain web server can't list a folder, so the index is built on the host, never by the app, and can't drift from the files actually there.
  - **Race day:** the recommended relay is a Drive or OneDrive folder that the host pulls from every minute (`rclone copy`, then `build-index.py`). There are no server credentials on the laptop, and it rides out venue internet drop-outs.
  - Direct push and a mounted share are documented as alternatives.
- **Excel workbook:** built in. Share the OneDrive folder or file.
- **RegattaCentral:** coming soon.

[`examples/web-results/sample-data/`](../../examples/web-results/sample-data/) holds samples written by `webjson.Write`, and a `webjson` test reads them back, so the examples can't drift from the format.

## Delivery

Shipped as #143 (the engine: `Destination` interface and registry, `webjson`, `PublishSettings` in `finish.json`, fan-out publish, `store.PublishConfig` removed) and #144 (the PFT's **Publish Destinations…** dialog and the Configuration summary). With nothing configured, behavior is unchanged: workbook only.

The RC destination stays gated on [heatsheet-rc-pivot-investigation.md](personas/heatsheet-rc-pivot-investigation.md) and the RC branch landing. When it lands it implements `publish.Destination` and flips `Available` in `internal/publish/destinations`. This is the only remaining piece of the original Results Publisher (REP) request ([closed/results-publisher.md](personas/closed/results-publisher.md), kept for its decision trail). For that slice:

- **Re-publish tracking needs an RC-side ledger.** The workbook keeps its revisions in a hidden sheet and the web JSON in the file itself. RC needs an equivalent, either from what the RC API returns (a result's last-updated time or ID) or a ledger kept beside the PFT's settings, so `derivePublishState` can tell Published from Re-publish for RC as it does for the others.
- **The same gates as every destination:** only the primary FT publishes (`isPublisher()`), only an approved result (`store.CanPublish`), and RC's credentials stay in `secretstore`, never in `finish.json`.

## Open

- **Excel's future.** Whether the workbook stays enabled by default for new regattas or becomes opt-in once the web page is established. Today's default is unchanged: `spreadsheet` only.
- **Cross-season school search** on the web page (loading every season's file, or a generated index). This is a page feature, independent of the app.
- **X correction offer placement.** The offer is a prompt after a Re-publish. Whether the race row also needs a standing **Post correction** action (for a correction decided later) is left until the destination is built.
- **Season boundaries.** `season` is the calendar year of the regatta date. Revisit if a season ever spans a year boundary.
