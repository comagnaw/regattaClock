# Results Publisher (REP)

**Status (2026-12-22): closed — not a persona.** REP resolved to a native
Primary Finish Timer feature and has shipped as one: the PFT's Publish
button, the results workbook (#126, #127) and, since, configurable
destinations including web JSON (#143, #144). The shipped behavior is
documented in PFT's section of [README.md](../README.md#finish-timer-ft)
and in [publish-destinations.md](../../publish-destinations.md), which are
authoritative. The one piece left, the **RegattaCentral destination**, is
planned and tracked in
[publish-destinations.md](../../publish-destinations.md) (an RC
`Destination`, gated on
[heatsheet-rc-pivot-investigation.md](../heatsheet-rc-pivot-investigation.md)),
not here. This doc is kept in `closed/` for its decision trail only; parts
of it describe designs since replaced (the RD-owned `ResultsDestination`).

**Update (2026-11-21):** destinations become configurable on the PFT
(several at once: the workbook, web JSON for the Google Sites page, and RC
as a placeholder), replacing the RD-owned `ResultsDestination`. The RC
destination described here becomes one implementation of the `Destination`
interface in [../../publish-destinations.md](../../publish-destinations.md).

**Resolution: not a new persona.** REP started as a "new persona" request
(Executive team, Media UI, results-driven) but resolved, after clarifying
the architecture options with the author, to a **native feature added to
the existing Primary Finish Timer (PFT) persona** — a "Publish" button
alongside PFT's existing Referee Approval flow, not a new `persona.Role`,
not a sidecar capability, not a standalone login. This doc records that
resolution and the design that follows from it; there is no new entry to
add to `docs/features/personas/README.md`'s persona table when this is
built — instead, PFT's existing section there gains a line for it.

Kept under `personas/new/` (rather than deleted or moved) for traceability
of the request and the decision trail; referenced from
`docs/features/TODO.md` per `AGENTS.md`'s New personas workflow, even
though the "once implemented, fold into README.md" step now means "extend
PFT's existing entry," not "add a new row."

## Background

Originally assessed as a class of "result-driven publishing personas" in
[future-result-driven-persona.md](../future-result-driven-persona.md)
(recommendation there: defer, keep `finish.json` the single source of
truth). Later referred to as "Register Results" in
[sidecar-personas.md](../sidecar-personas.md) and
[docs/features/TODO.md](../../TODO.md), scoped there as an **automated
push to RegattaCentral only** (a sidecar capability, increment 1). REP as
now described is broader than that narrower "Register Results" sketch — it
covers a spreadsheet destination as well as RC, and resolves to a PFT
feature rather than a sidecar. `sidecar-personas.md` and
`future-result-driven-persona.md` are updated (see their own files) to
point here rather than duplicate this design.

## Decisions made (author, 2026-09-16)

- **Shape:** native PFT feature, not a persona, not a sidecar. Considered
  and rejected: a sidecar capability attachable to any Lead (would have
  formalized `sidecar-personas.md`'s existing `register-results` sketch);
  a Standalone persona with its own login (would have formalized that same
  doc's sketched-but-unbuilt "Publisher" persona). Both remain on the
  table for `social-post`/SOM, which this decision does not resolve.
- **Delivery sequencing:** ship the spreadsheet destination first, add
  RegattaCentral later as a second destination once
  [heatsheet-rc-pivot-investigation.md](../heatsheet-rc-pivot-investigation.md)
  concludes. The feature is not blocked on that investigation; only its RC
  destination option is.
- **Destination configuration:** lives in the new cross-cutting
  [operational-state.md](../operational-state.md) doc, not duplicated
  here — the RD picks the results destination once, at regatta creation,
  and PFT's publish button reads that choice.

## Decisions made (author, 2026-09-26) — implementation

These resolve the open questions left below, as the spreadsheet slice was
built (#126 writer, #127 PFT wiring):

- **Output location is chosen by the PFT and recorded per regatta in
  the PFT's own `finish.json`** (`FinishLog.ResultsDir`). It is not a
  `regattaSchedule.json` field. In the real race-day setup `regattaData`
  is on a private shared drive and results go to a separate
  published/external drive, and each machine mounts that drive at a
  different path, so the RD cannot choose it.
  - **Why `finish.json`:** a new regatta's `finish.json` starts fresh (the
    old one is set aside on a `RegattaKey` mismatch), so a new regatta
    **never inherits the previous regatta's folder**. The PFT must confirm
    one first.
  - **The machine preference** (`PrefResultsDir`) only remembers the
    last-used folder, offered as the default in that confirmation.
  - **On restart**, a folder already saved in `finish.json` is used as-is.
    If it can't be reached, the PFT is told so; it is never silently
    swapped.
  - Every prompt is declinable, since timing never depends on it.
  - `PublishConfig.ResultsDestination` still records the regatta-wide
    destination *kind*.
- **No intermediate on-disk results JSON.** `finish.json` and
  `regattaSchedule.json` stay the only source of truth. `internal/publish`
  derives the publishable view in memory (`BuildView` / `ScheduleView`),
  and each destination renders from that view: the spreadsheet now, RC
  later. This avoids a second copy of results that could drift out of
  sync.
- **The workbook is regenerated whole on every publish** and written
  atomically. It is RegattaClock-owned and not hand-edited. Every
  scheduled race gets a block, and Place/Split/Time are filled for
  published races only. Publishing race N also refreshes every race
  already published: a correction goes out too, and a race that is no
  longer approved keeps its previously published cells.
- **Re-publish tracking lives in the workbook itself**, as a very-hidden
  `_regattaClock` ledger sheet (`race | revision | publishedAt`). There is
  no preference or JSON copy. The record travels with the published file,
  so it survives a PFT machine swap. The button shows Publish, Published,
  or a highlighted Re-publish.
- **A workbook is tied to its regatta.** The ledger records the
  `RegattaKey`, and publishing into another regatta's workbook is refused
  with the file left untouched. The file name also carries the date
  (`<Name> - <Date> Results.xlsx`), because regatta names repeat year to
  year.
- **A workbook RegattaClock did not write is never overwritten.** An
  existing file with the same name but no ledger sheet is refused with an
  explanation.
- **The layout** is the manual Results worksheet in
  `examples/Example Heat Sheets and Results With Macros.xlsm`, written as
  values rather than formulas. It is exported as a reusable definition in
  `internal/publish/spreadsheet` for the sample-regatta generator.

## Does / Does not / Entry / Constraint

- **Does:** Add a per-race **Publish** button to the PFT's existing race
  view (the same tree PFT already sees, not a new RD-style read-only tree —
  since this is now a PFT feature, not a separate read-only persona). The
  button is enabled only when `store.CanPublish(res)`
  (`internal/persona/store/state.go`, race-state-machine.md) is true, the
  same named helper the RD/Awards proposal already gate on. Pressing it
  renders that race's result into the
  configured destination: initially, a new standalone results spreadsheet
  (same format as the current manual "results worksheet," but a dedicated
  file RegattaClock owns and writes, decoupled from the RD's source
  workbook); later, RegattaCentral, once available.
- **Does not:** Publish an unapproved race. Write to the RD's own source
  workbook (the current manual process's destination) — the whole point is
  to stop that copy/paste into a file the RD is also actively using.
  Introduce a new persona, login, or challenge code.
- **Entry:** No new entry point — it's part of the PFT session the
  operator is already in.
- **Constraint:** Only the Primary Finish Timer publishes (not the
  Secondary) — matches the existing pattern where only the primary FT's
  `Approved` result is the official one (`reconciliation.md`); the
  secondary FT's terminal action never sets `Approved: true`.

**Confirmed (2026-09-20): this decision fully resolves the circular-file
concern raised about the RD's read and REP's write ever touching the same
workbook.** No Excel-writing code existed anywhere in the repo at the time
(REP was then unbuilt; it now writes only its own standalone workbook), and
even if it had, `store.ScheduleRace`/`ScheduleEntry`
structurally have no Place/Split/Time fields, and `Schedule.ContentHash()`
— what actually gates the RD's "apply this schedule change?" banner —
never hashes a result cell. This "Does not: write to the RD's own source
workbook" decision, made independently of that analysis, was already the
right one; see
[schedule-data-model.md](../closed/schedule-data-model.md#ingest-source-results-tab-vs-heat-sheet-tab)
for the fuller trail. The one gap that analysis found on the RD's read
side (not REP's write side) — the RD's ingest reading a results-shaped
tab at all — has since shipped (same date): the RD now reads the `Heat
Sheet` worksheet, which carries no result columns.

## Existing-code reuse analysis

- **Approval gating** — `store.CanPublish(res)`
  (`internal/persona/store/state.go`, race-state-machine.md), already what
  `raceProgressStatus` and the Awards proposal both call. Same named check
  here: no new state to invent.
- **PFT's own race view already exists** — this is an addition to
  `internal/clock`/`internal/regatta`'s existing PFT flow, not a new tree
  to build (unlike Awards/Developer, which had to build a read-only tree
  from scratch). The "publish" button most naturally sits near the
  existing Referee Approval control, since it only makes sense once that
  race is approved.
- **Spreadsheet writing** — *(built, #126)*
  `internal/publish/spreadsheet` writes the workbook with the excelize v2
  dependency already in `go.mod` for reading, so no new dependency was
  needed.
- **The exact "same format as the current manual results worksheet" this
  section's own Does bullet commits to** (2026-09-20): before the RD's
  ingest pivoted to the Heat Sheet worksheet
  ([schedule-data-model.md](../closed/schedule-data-model.md#ingest-source-results-tab-vs-heat-sheet-tab)),
  `internal/reader/excel.go` parsed a `Results` worksheet's 5-row-per-race
  block this way — a real workbook's actual layout, not a guess: **row 0**
  (col C = boat class, cols D-I = per-lane school name), **row 1** (col C
  = flight/heat, cols D-I = a per-lane A/B or scratch note), **rows 2-4**
  (cols D-I = Place, Split, Time per lane). That reading code is gone as
  of this pivot (replaced, not kept callable alongside the new Heat Sheet
  path) — but this is the concrete shape a future spreadsheet writer
  should reproduce, since regatta officials already recognize this exact
  layout. Findable in git history at the PR that made this note if the
  original code itself is ever wanted for reference.
- **RegattaCentral destination (later)** — reuses whatever
  `internal/regattacentral` client shape the
  `regattacentral-heatsheet-investigation` branch lands on
  (`Client.Upload`/`CreateRaces`/`AssignLanes`, or whatever it resolves
  to) — not designed further here, since that investigation is still
  open.
- **Not reused, by decision**: `sidecar-personas.md`'s `openSidecar`/
  capability-attachment machinery, and its `{raceNumber: revision}`
  re-publish tracking pattern. The revision-tracking *idea* (detect an
  approved result edited after publish, prompt re-publish) is still
  relevant here even though the sidecar machinery isn't — worth carrying
  forward as a requirement, implemented directly in PFT rather than via
  the sidecar seam.

## High-level implementation plan

1. **Land [operational-state.md](../operational-state.md)'s
   `PublishConfig`** (or at minimum its `ResultsDestination` field) in
   `regattaSchedule.json` — this feature has nothing to read otherwise.
   Can default to `"spreadsheet"` with no RD prompt yet if that survey UI
   isn't ready first; the field existing is what unblocks this feature.
   *(Done, #127: `store.PublishConfig` on `Schedule`, defaulting to
   `"spreadsheet"`; no RD prompt yet.)*
2. **Spreadsheet writer**: build the standalone-results-spreadsheet
   output — same visual/column format as the current results worksheet.
   *(Done, #126 + #127. The output location — originally an open question,
   since the real publish location is a separate OneDrive/SharePoint folder
   a public website reads from — resolved to a folder the PFT confirms and
   records per regatta in its `finish.json`. See "Decisions made (author,
   2026-09-26)" above.)*
3. **Publish button + gating**: add to PFT's existing race view, enabled
   on `RaceResult.Approved`, calls the spreadsheet writer for that race.
   *(Done, #127.)*
4. **Re-publish detection**: track a per-race revision/hash so an
   approved-then-edited result is flagged for re-publish rather than
   silently going stale. *(Done, #127: `publish.Revision` compared against
   the workbook's hidden ledger sheet.)*
5. **RegattaCentral destination** — **deferred** until
   [heatsheet-rc-pivot-investigation.md](../heatsheet-rc-pivot-investigation.md)
   concludes. It adds a second branch in the same publish path, reusing
   whatever client the investigation lands on. The seams are already in
   place:
   - `publishRace` switches on `PublishConfig.Destination()`, and its
     `"regattacentral"` case currently reports "not available yet".
   - The RC writer renders from the same `internal/publish` view.
   - Re-publish tracking needs an RC-side equivalent of the workbook
     ledger.
   - `PublishConfig` also still needs its RD prompt at regatta creation
     ([operational-state.md](../operational-state.md)).
6. **Docs**: *(done for the spreadsheet slice)* PFT's section in
   `docs/features/personas/README.md` and `docs/features/TODO.md` are
   updated. After step 5 lands, fold RC into README.md and delete this
   file, per `AGENTS.md`'s New personas workflow — the same "proposal doc
   → fold into real docs → delete" lifecycle, even though the outcome
   isn't a new persona.

## Dependencies and sequencing

- **Remaining gate (RC destination only)**:
  [heatsheet-rc-pivot-investigation.md](../heatsheet-rc-pivot-investigation.md)
  must conclude first. Nothing else blocks it.
- **Satisfied**: `operational-state.md`'s `ResultsDestination` skeleton
  (#127); the spreadsheet destination (#126, #127).
- **Downstream dependant, now unblocked**: the
  [sample-regattaData generator](../../testing/sample-regatta.md) reads the
  Results layout through the definition the writer exports
  (`internal/publish/spreadsheet`), and emits a sample results workbook
  through `spreadsheet.Write`.
- **No blocker** from the now-moot sidecar-vs-standalone question — that
  design surface in `sidecar-personas.md` remains open for `social-post`/
  SOM, not for this feature.

**When to start the RC slice:** after
`heatsheet-rc-pivot-investigation.md` concludes and its
`internal/regattacentral` client shape is settled.
