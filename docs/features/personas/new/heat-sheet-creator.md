# Heat Sheet Creator (HSC)

A **standalone persona** (Executive team, Admin UI), not a sidecar to any
other persona. Formalizes the "Heat Sheet Author" persona
[regattacentral-integration.md](../regattacentral-integration.md)'s Phase
C already named and left as a bare seam (`store.Origin{Type:
"heatsheet"}`, the generalized `ScheduleOrigin` interface) without ever
specifying who runs it, what its workflow is, or how it stages relative
to that phase's own still-open items. This doc is that specification.

**This is a genuinely risky, unproven transition** — it touches the RD's
own view of regatta data and depends in part on a live RegattaCentral
write API this project is still reverse-engineering (see
[heatsheet-rc-pivot-investigation.md](../heatsheet-rc-pivot-investigation.md),
currently blocked on an unresolved `HTTP 400` from RC, awaiting RC
support). Per the author, HSC does **not** block implementation of
Developer, Results Publisher, SOM, or Streamer — none of their
own scope depends on it — but its eventual framework (an RC-sourced
schedule origin, RC ids living on the schedule model) is worth keeping
in view for those docs' own later, RC-dependent slices. See "Dependencies
and sequencing" below.

**Investigation (2026-12-22):** what RegattaCentral's read data provides
for a heat sheet, mapped lane by lane against a real regatta, is in
[hsc-rc-data-mapping.md](../hsc-rc-data-mapping.md), from a small and a
large regatta. In short: every first-round lane traces back to an RC entry;
RC has entries and crews but no race plan; seeds are coaches' rankings, an
HSC input that starts blank, not RC's `seed` (a boat letter); every entry
can be named by its stroke; schools match through the HSC's school list once
RC's spellings are added as aliases.

**Proof-of-concept plan (2026-12-22, revised 2026-12-23):** the Excel heat
sheet is a required output, built in the app from the first step. Since
2026-12-23 the **app owns the draft**: the HSC edits it in regattaClock and
saves it to a draft file, and the Excel sheet is exported from it, never
read back. The work happens on the `poc/heat-sheet-creator` branch and
stays off `develop` until it is proven. See "Proof-of-concept plan" below.

## Decisions made (author, 2026-09-16)

- **Shape:** standalone persona, not a sidecar — matches the author's
  explicit instruction and resolves
  [sidecar-personas.md](../sidecar-personas.md)'s own open "whether a
  dedicated Standalone 'Heat Sheet Author' machine is ever wanted"
  question, and
  [regattacentral-integration.md](../regattacentral-integration.md)'s
  matching Phase C open item, the same way.
- **Editing UI: not decided by discussion — decided by a feasibility
  spike.** *Superseded on 2026-12-22: the Excel heat sheet is now a
  required output and the in-app editor an optional later step. See
  "Proof-of-concept plan".* The author floated two shapes — an in-app table/draggable-cell
  authoring UI (Phase C's original sketch, retires Excel) vs. generating
  a formatted Excel Heat Sheet that executives keep editing by hand, with
  HSC reconciling hand-edits back against its RC-sourced record — and
  the choice hinges entirely on whether Fyne can actually deliver a
  usable draggable-cell table, which nobody has tried yet. Rather than
  guess, or find out mid-build, the author wants a small, throwaway Fyne
  mock-up built **first, separately from HSC itself**, specifically so
  HSC's own implementation is never blocked "figuring this out" — see
  "Fyne feasibility spike" below. This doc designs the RC-pull /
  local-storage / indexing / deadline-finalize layer **UI-agnostically**
  regardless of the spike's outcome — either editing UI sits behind it
  unchanged.
- **RC id / UUID indexing: fields directly on the schedule model.**
  Resolves [regattacentral-integration.md](../regattacentral-integration.md)'s
  own open item ("fields on `store.ScheduleRace` / `store.ScheduleEntry`
  vs a sidecar map") — new fields on those two types, not a separate
  index file. See "Existing-code reuse analysis" for what changes.
- **Staged: HSC v1 (read-only), HSC v2 (write-back), HSC v3
  (progressions) — three separate increments.** v3, added after a
  reference document surfaced heat→semi/final progression seeding (see
  "Progressions — heats to semis and finals" below), is **not** folded
  into v1 despite v1's own "continuously update the Heat Sheet, even on
  day of the Regatta" language — it needs live `finish.json` access v1
  never required, so it stays a distinct, later increment. It also does
  **not** depend on the RC write-path investigation the way v2 does
  (progressions never touch RC), so it can be sequenced independently of
  v2 — see "Dependencies and sequencing."
- **Staged: HSC v1 (read-only) then HSC v2 (write-back).** v1 — pulling
  RC's roster/event data, a local working copy, participant/waiver
  filtering, the deadline/finalize workflow, and a Heat Sheet artifact
  the RD can apply — uses only RC's already-working, already-built
  **read** methods (`Client.Bulk`/`Events`/`EventEntries`/… from Phase
  A) and has **zero dependency** on the still-open write-path
  investigation. v2 — pushing HSC's finalized Heat Sheet to RC as
  Races/Lanes — is hard-gated on that investigation concluding. This
  directly answers the author's own framing: "the question is timing of
  its implementation" — v1 can start as soon as the feature freeze
  lifts; v2 cannot start before the investigation does.
- **Post-finalize RC sync: fully manual.** Once HSC finalizes a Heat
  Sheet, no further RC state — including a scratch (SCR) an RC
  organization files during the coaches'-meeting window — flows in
  automatically. Every coaches'-meeting-era change (a lane move, an SCR,
  an Exhibition mark) is a manual HSC-operator edit into the finalized
  copy; RC's own SCR flag becomes something the operator manually checks
  and applies, not something HSC keeps polling for.
- **Progressions write mechanism: HSC proposes, RD applies.** Whenever
  v3 is built, it never writes `regattaSchedule.json` itself — same
  one-writer-per-file posture as v1. It computes a later race's lane
  assignments from an earlier heat's approved result and hands that off
  through the existing origin-apply (Apply/Dismiss) flow, the same seam
  v1's own Heat Sheet artifact already uses, just triggered mid-regatta
  instead of once beforehand.

## Background

RegattaCentral's own "heat sheet" capability
([regattacentral-integration.md](../regattacentral-integration.md), "The
RegattaCentral workflow (V4 Cookbook)") is what this project's real
regattas do **not** use today: the RD builds the lineup by hand in an
`.xlsm`, having copied the roster off regattacentral.com by hand. HSC is
the persona that replaces that manual export/copy/paste, and — per the
author — is the **foundational** persona for originating regatta data at
all: its output is what the RD would turn into `regattaSchedule.json`,
whether that happens through Phase C's `ScheduleOrigin` generalization
directly, or through a generated Excel file flowing through the
existing, completely unchanged Excel-import path. Either way, **HSC
never writes `regattaSchedule.json` itself** — the RD stays the sole
writer of that file (one-writer-per-file, the same invariant every other
persona in this codebase respects); HSC produces an *input* the RD
applies through machinery that already exists.

## Proof-of-concept plan (2026-12-22)

### What changed

- **The Excel heat sheet is a required output.** RC's write path still
  doesn't work, and coaches receive the heat sheet as the spreadsheet. So
  whatever else the HSC does, it must produce the sheet in the standard
  layout.
- **The HSC starts as a generator and reconciler, not an editor.** Its
  first run downloads RC and groups the entries into events in a new
  sheet. The RD then edits that sheet in Excel as today: moving entries,
  merging events, setting lanes and times to meet requests.
- **RC keeps changing during the week** as entries finalize. A later RC
  download has to be checked against the sheet the RD has edited since,
  not against the last download.
- **An in-app drag-and-drop editor becomes optional.** It would edit the
  same sheet, not replace it. The Fyne spike below stays, but moves to
  the last step.

Which workflow the HSC follows inside regattaClock is still open. These
proofs of concept are how we find out, using the RC downloads and real
heat sheets already captured for Polar Bear and Al Urquia (see
[hsc-rc-data-mapping.md](../hsc-rc-data-mapping.md)).

### Revised: the app owns the draft (author, 2026-12-23)

Once step 1 worked, the author decided against using the edited Excel
sheet as the reference for a later RC download. Tracing each boat back to
its RC entry after free editing in Excel (the old step 2) is the riskiest,
most error-prone part of the plan, and it isn't needed if the draft never
leaves the app.

- **The draft lives in the app and in a draft file.** It holds the RC
  download, the HSC's settings and seeds, and the races as placed, each
  boat by its RC entry ID. The HSC edits it in regattaClock, not in Excel.
- **The Excel sheet is output only.** The HSC exports it as numbered
  versions (`... Heat Sheet v3.xlsx`) for coaches and the RD. Changes made
  to an exported sheet in Excel are not read back, and the next export
  replaces them; the export says so.
- **A later RC download is compared with the draft,** entry ID by entry
  ID, so a re-sync is exact.
- **Editing in the app is now on the main path** (step 3), not a last,
  optional step.

Decided with it:

- **Only the HSC edits a draft.** It's one person on one laptop, so the
  draft file needs no lock or merging.
- **Drafts are saved in a folder the HSC chooses,** remembered by the app.
- **Hand-made sheets are never imported.** A draft always starts from an
  RC download.

### Who owns what

Revised 2026-12-23 (until then, the edited sheet owned placement).

- **The draft owns placement:** which race a boat is in, its lane, merged
  events, race order and times. Once the HSC has edited the draft, nothing
  a re-sync does moves a boat without the HSC accepting it.
- **RC owns who is entered:** entries, crews, and withdrawals.
- **The HSC owns the school list and seeds,** both HSC inputs (see the
  mapping doc).
- **The exported sheet owns nothing.** It's a picture of the draft at one
  version.

A re-sync combines the draft and RC. Because the draft keeps every boat's
RC entry ID, it never has to recognise a boat from its school or stroke
name; the stroke name alone couldn't, as it changes with the crew.

### Where the work happens

- **On the `poc/heat-sheet-creator` branch, not `develop`.** The branch was
  cut from `develop` on 2026-12-23. Every HSC pull request targets it, this
  plan included. Nothing from it goes to `develop` until the author decides
  the proof of concept is production ready; merging it is a separate
  discussion at that point.
- **The branch stays current.** `develop` is merged into it from time to
  time (with a merge commit), so the eventual merge back doesn't arrive as
  one large conflict.
- **CI covers it.** `test.yml` on the branch also runs for pull requests
  into `poc/**`.
- **Staff try it from test builds, not releases.** Releases are cut from
  `main`, so the proof of concept never ships in one. Instead,
  `gh workflow run release.yml --ref poc/heat-sheet-creator` builds the
  macOS and Windows installers as run artifacts, without tagging or
  publishing anything, for the RD and HSC operator to try.

### Staff use the app, not a command line

Regatta staff won't run command-line tools or set environment variables,
so the proof of concept is an **HSC window in regattaClock from step 1**
onward, with buttons, file pickers and dialogs.

- **The logic lives in a package** (`internal/hsc`: draft, check, diff),
  covered by unit tests. The window only calls it. A small command-line
  harness may exist to run the logic against captured downloads during
  development; it's never something staff use.
- **RC sign-in needs a screen.** Today the RC client reads its sign-in
  only from environment variables or a secrets file (that's how `rcprobe`
  works). The HSC window needs a sign-in dialog that saves the credentials
  through `internal/secretstore`, so they're entered once. This is part of
  step 1.
  - **They're kept in the computer's own credential store:** the macOS
    Keychain or Windows Credential Manager, through a new `secretstore`
    backend using `github.com/zalando/go-keyring`, as
    [regattacentral-integration.md](../regattacentral-integration.md#internalsecretstore--os-keyring-wrapper)
    planned. It needs no C compiler and adds nothing to the installers.
  - **Each laptop signs in once.** The login never travels with OneDrive
    or `regattaData`, so every machine that runs the HSC signs in on its
    own.
  - **If the credential store can't be reached,** the dialog says so.
    `rcprobe` and development keep the environment-variable and file
    options.
- **The HSC is a persona on the PoC branch:** its own picker entry, so
  trying it doesn't disturb the other personas.

### Steps

Each step answers one question before the next starts, and each adds to
the same HSC window.

1. **Draft: can RC become a usable first sheet?**
   - *Build:* in the HSC window, the operator signs in to RC, picks the
     regatta, and presses **Download from RC**. The entries appear grouped
     by event, named by school and stroke (`I. Surname`), with a seed
     field per entry that starts blank. The operator chooses the school
     list (`schools.json`) once. **Write heat sheet…** saves a sheet in the
     standard layout. A proposed race plan (races, lanes, times, following
     the patterns in the mapping doc) is an option, not the default.
   - *Decided (author, 2026-12-23): the HSC chooses flights or heats.* The
     window asks, for each regatta, whether events too big for one race are
     split into **flights** or **heats**:
     - **Flights** are the usual early-season choice. They give crews
       competitive practice, but produce no seeding or ranking, and there
       are no finals after them.
     - **Heats** feed later rounds (semi-finals and finals). That's where
       seeds matter most, and where progressions (HSC v3) eventually come
       in.

     The draft logic already takes this as `Options.SplitLabel` ("Flight"
     or "Heat"); the window turns it into a required choice rather than a
     default.
   - *Decided (author, 2026-12-23): heats carry their advance rule and
     their later rounds from the first draft.* The advance rule is printed
     on the heat sheet before anyone races, so it belongs in step 1, not
     only in v3 (see "Progressions" below, from the VASRA reference
     [Progressions.pdf](../reference/Progressions.pdf)):

     | Entries | Heats | Each heat advances | Then |
     |---|---|---|---|
     | 7–12 | 2 | Top 3 to Final, Next 3 to Petite Final | — |
     | 13–18 | 3 | Top 2 to Final, Next 2 to Petite Final | — |
     | 19–24 | 4 | Top 3 to Semi Final | 2 semi-finals: Top 3 to Final, Next 3 to Petite Final |

     1. **The advance line.** With heats, each heat's progression row reads
        the table's rule in the agreed wording ("Top 3 to Final, Next 3 to
        Petite Final"). An event of six or fewer boats races a straight
        Final.

        *Decided (author, 2027-01-01): Grand Final.* An event that races a
        Petite Final races a **Grand Final**, not a Final, and its rule says
        so in full: "Top 3 to Grand Final, Next 3 to Petite Final". An event
        with no Petite Final (six or fewer boats, seven boats, or Petite
        Finals off) races a Final, as does the Final Merge Into adds. Fill
        From Heats writes the same wording. A draft edited by hand or
        exported before this keeps its Finals; the HSC relabels them
        (Relabel offers Grand Final). On the exported sheet, column C is 24
        wide (was 16), and a two-part rule is broken after its comma onto two
        lines, on a row twice as tall. The sheet reader joins the two lines
        back into one, so RD, ST, FT and the web results see the rule as one
        line. The history page already files a Grand Final as a final.
     2. **Placeholder later rounds.** The draft adds the Semi Final, Final
        and Petite Final races the table implies, numbered and labelled,
        with no boats yet. Each lane's info row shows where its boat will
        come from, from the reference's lane patterns ("1st Heat 2"), so
        coaches can see it; the reader still counts the lane as empty.
        Timers and the RD's race tree then know every race number before
        a heat runs. Filling those lanes from the heat results stays v3.
        By default the later rounds follow the whole first round, semi-
        finals before finals, as Al Urquia ran them; the RD can move them.
     3. **Petite Finals or not.** The reference marks the Petite Final "only
        applicable during VSRC Regatta", so the HSC is asked, alongside
        flights or heats, whether to include them. Without, each heat's
        rule is only its "Top N" part.
     4. **Events over 24 entries** are beyond the table. The draft still
        splits them into heats of up to six, leaves their advance line
        blank, adds no later rounds, and notes them for the HSC.
   - *Decided (author, 2026-12-23): the HSC sets the race times.* RC can't
     supply them: its `finalRaceTime` and `defaultDuration` fields are
     placeholders in both captured regattas (midnight, and 10 minutes for
     every event). The window asks for:
     - **The first start time.** It's prefilled from RC only when RC holds a
       real time of day.
     - **The standard center:** the time between one race's start and the
       next.
     - **Breaks:** after which race, and for how long. A break's length is
       added to the gap before the next race. There can be more than one.
     - **Center changes:** a new center from a particular race on. It
       holds to the last race, or until the next center change (decided by
       the author 2026-12-23, after a first try applied it to one gap only).

     Every race then gets a printed start time. Without a first start, the
     times stay blank, as in the drafts so far. Because the sheet is plain
     values, a timing change means exporting again; since 2026-12-23 the
     draft is edited in the app, so that's the normal path.
   - *Decided (author, 2026-12-23): the draft is a plain `.xlsx`,* not the
     macro workbook. It's a single `Heat Sheet` worksheet of values, in the
     layout of `examples/Heat Sheet Input Examples.xlsx`, with no formulas
     or macros. The goal is for the HSC's heat sheet to replace the macro
     workbook over time: its formulas and macros were a way to bring order
     to producing the regatta's artifacts, not something to carry forward.
   - *Progress:* the draft logic is built in `internal/hsc`:
     - RC's responses are parsed into events and entries. Event titles
       become boat classes ("W - Jr 1x" becomes "W-Jr-1x") and the stroke
       label becomes "I. Surname".
     - Each event fills one race from the middle lanes out (3, 4, 2, 5, 1,
       6). An event with more boats than lanes is split into flights dealt
       round-robin, so seeds spread across them. Times come from a first
       start and spacing, or are left blank.
     - The draft's notes list what the operator should look at: unknown
       schools, scratched entries, empty events, unused seeds and one-boat
       races.
     - Both captured regattas draft cleanly: every racing entry lands on the
       sheet once and the reader reads it back. The HSC window is next.
     - Heats, advance rules, later rounds and timing are built too:
       `Options.Heats` and `Options.PetiteFinals` follow the reference
       table, and `FirstStart`, `Center`, `Centers` (changes) and `Breaks`
       set the times. As a check, Al Urquia with heats and no Petite Finals
       drafts 74 races (59 first-round, 15 later); the RD ran 72 (54
       first-round after merging small events, 18 finals).
     - The window is built (on the PoC branch only). **Heat Sheet
       Creator** is on the picker's Admins tab (challenge `rc-hsc`), and a
       computer can be pinned to it. It opens straight into its own view,
       with no regattaData folder, in four tabs:
       1. *RegattaCentral:* sign in (kept in the OS credential store), enter
          the regatta ID, download.
       2. *Seeds:* each event's entries with a seed field.
       3. *Format & Times:* the school list, flights or heats (required),
          Petite Finals, first start, standard center, breaks and center
          changes.
       4. *Draft:* a preview of the race list and notes, then **Write Heat
          Sheet…**.

       Settings and seeds are kept per RC regatta ID, so downloading again
       keeps them. Ready for a test build and the HSC operator's first try.
   - *Test:* the app's heat sheet reader opens the draft without errors,
     and every RC entry appears once. Compare with the real Polar Bear and
     Al Urquia sheets. Then the HSC operator tries it from a test build.
   - *Passes if:* the RD would rather start from the draft than from a
     blank sheet, and the operator can produce it without help.
2. **Draft file: can the draft be saved, reopened and exported in
   versions?** *(Replaced 2026-12-23. The old step 2 traced boats through
   an Excel-edited sheet; it isn't needed now the app owns the draft.)*
   - *Build:* a draft file per regatta, in the folder the HSC chose. It
     holds:
     - the RC regatta ID and the last download: events, and per entry its
       RC ID, school as RC has it, stroke name and scratched status;
     - the HSC's settings and seeds, which move here from the app's
       preferences;
     - the races as placed: order, class, round, advance rule, and each
       lane as an RC entry ID or a later-round placeholder;
     - the export history: each version's number, time and file name, and
       the races as they were exported, so a later version can list what
       changed.

     Start times are worked out from the settings, not stored. The file is
     JSON with a format version, saved as the HSC works, like seeds today.
     **Build draft** fills the races from RC the first time only; after
     that, RC changes come in through step 4, never by rebuilding over the
     HSC's edits. **Export heat sheet** writes the next version
     (`<Regatta> Heat Sheet v3.xlsx`) and notes that edits made to it in
     Excel won't come back.
   - *Privacy:* the file holds rower names, as the sheet does, and nothing
     else personal. It stays in the HSC's folder and is never committed.
   - *Test:* round-trip unit tests (save, open, compare, export). In the
     window: close the app, reopen the draft, and find everything as it
     was.
   - *Passes if:* a reopened draft exports exactly the sheet it exported
     before, and every boat still carries its RC entry ID.
   - *Built (2026-12-23, PoC branch):* `hsc.File` with save, open, build
     and versioned export (2a), and the window on it (2b):
     - The RegattaCentral tab has a **drafts folder** and **Open Draft…**
       (since 2027-01-02: each regatta has a folder of its own, chosen at
       start-up or by Switch Regatta..., and the tab only shows it).
       A download goes to the open draft for its regatta, else the
       regatta's draft file in the folder, else a new one, which takes any
       settings the app kept in its preferences before drafts had files.
     - Every change is saved to the file as it's made. The app reopens the
       last draft at start, with no download needed.
     - **Build Draft** fixes the placement. Seeds stay editable after it
       (step 3: the printed seed follows, no crew moves). Changing flights
       or heats, or Petite Finals, on a built draft asks first, then
       rebuilds it (author, 2026-12-26; they were locked before, and
       **Rebuild Draft…** couldn't unlock them). A rebuild, either way,
       keeps the settings (seeds, Exhibition and Scratched, format, times)
       and replaces only the placement, so changes made on the Draft tab
       are lost. Timing still re-times the draft. A new download isn't
       applied to a built draft; that is step 4.
     - **Export Heat Sheet** writes the next version beside the draft. The
       first export builds the draft if it isn't built yet, because a sheet
       that has gone out should fix the placement. The Draft band shows
       whether the draft is built and the latest export.
     - *Changed (author, 2026-12-28): a draft bar and auto-build.* A fresh
       download showed a laid-out draft that then asked to be built, and
       the draft actions were split between two tabs. Now:
       - **The draft is built as soon as it can be** (once flights or
         heats is chosen) and *follows the settings*: a ranking or format
         change builds it again, without asking. The first hand edit on
         the Draft tab, or an export, *keeps* the placement; from then on
         a format change asks first, as before, and a ranking change only
         prints. **Build Draft** and its "Build the Draft?" prompt are
         gone; **Rebuild Draft…** became **New…** on the bar (below), and
         the draft follows the settings again after it. A download is applied to a draft that still follows
         the settings. (`Placement.Auto` and `Placement.Edited`; a draft
         saved before them is kept.)
       - **A draft bar above the tabs** names the regatta and the file,
         and says "Saved 10:42 · follows your rankings and format"
         (· "rebuilt 10:41" when the races came out different), "edited by
         hand" or "placement kept". It holds **Open…**, **Save Copy…** and
         **Export Heat Sheet** on every tab. The RegattaCentral tab keeps
         the drafts folder, sign-in and download; the Draft band drops its
         Draft column.
       - **Versions: Open, Save, Save As** (author, 2026-12-28). A first
         try had versions you could only restore *into* the draft, never
         write back to, with a "Before last restore" version saved for
         you; it read as noise and as backwards. Now it works like any
         document: the bar names the **open version** ("Untitled" until
         first saved) and says "unsaved changes" or "saved". **Save**
         writes the changes back to it (off when there are none);
         **Save As…** saves under a new name and opens that. **Open…**
         lists the regatta's versions with **Open** and **Delete…**, and
         **Browse…** for another regatta's draft or version; with unsaved
         changes it asks first - **Save**, **Don't Save** or **Cancel**.
         **New…** (once Start Over, on the Draft tab) starts an
         **untitled** draft from the rankings, format and times - every
         race laid out again, Draft-tab edits not carried over - after
         asking about unsaved changes; the version that was open stays as
         saved, so a Save can't overwrite it with the fresh layout. A
         settings change on a hand-edited draft (flights or heats, Petite
         Finals, Redraw) still asks and lays it out again in place, in the
         open version. Underneath, the regatta's
         draft file still saves every change at once (it holds the open
         version's name, `File.Open`), so closing the app loses nothing:
         the changes are there, unsaved, next time. "Unsaved" is the
         draft compared with the open version as saved
         (`File.SameWork`: download, settings, races). Opening a version
         brings back everything it holds but the export history, so heat
         sheet numbers carry on.
3. **Editing: can the HSC make every change an RD makes today, in the
   app?** *(Since 2026-12-23 on the main path, not a last option.)*
   - *Build:* edits in the Draft tab's split view, on the saved draft:
     - move a boat to another lane or race, and swap two boats;
     - merge small events into one race, and split a race again. *Decided
       (author, 2026-12-24):* the merged-in event is a child of the race it
       joins, as RDs merge them (one boat left, or to shorten the day): the
       race keeps its class, and each merged-in boat prints its own class
       in its info row ("M-2x", "2 M-2x EXH"), which the app's reader takes
       as that boat's event. The same applies to any boat moved into
       another event's race. *Built (author, 2026-12-31):* the Draft
       tab's **Small Races** chip lists first-round races of two crews up
       to the **Small race** size under Accommodations on Format & Times
       (3 if blank; 1 turns it off), as prompts to merge. Neither VASRA
       reference sets a minimum field. One-boat races keep their own chip,
       and a merged race counts all its crews;
     - reorder races, and add or remove a race;
     - re-deal one event from its current seeds;
     - breaks and center changes, as on Format & Times today.

     *Decided (author, 2026-12-24), on the Entries tab (renamed from
     Seeds):*
     - **Exhibition and Scratched are set per entry,** as toggles beside
       each entry's seed field. They follow the boat wherever it's moved,
       and work before and after the draft is built.
     - **An exhibition boat counts toward heat sizing** (it takes a lane)
       but doesn't advance. The sheet prints "EXH" in its info row,
       which the app reads as EXH, and the app's results keep EXH boats out
       of the places.
     - **A scratched boat keeps its lane** and prints "SCR"; it isn't
       counted as a boat.
     - **Seeds stay editable after the draft is built.** A changed seed
       prints in the boat's info row but moves nothing. **Re-deal Event**
       places one event again from its seeds when that's wanted, leaving
       the rest of the draft alone. In a merged race it asks which event,
       and only that event moves (below).

     Click actions first (choose a boat, then **Move to…** or **Swap
     with…**); drag-and-drop only if the Fyne spike below shows it's worth
     it. Every edit keeps the RC entry IDs, and the draft is checked as it
     changes: no entry placed twice, and every racing entry either placed
     or listed as unplaced.

     *Built (author, 2027-01-01): keyboard.* A click on a race or a crew
     gives the race list the keyboard. Up and Down choose the race above or
     below, skipping breaks, in the same lane. Left and Right choose the
     lane beside, with the race block as the lane left of lane 1. Space on
     the list does nothing, because Fyne's list would choose its own
     highlighted row. Tab and Shift+Tab move through the filters and the
     edit and draft bar buttons in Fyne's focus order, and back to the list.

     *Decided (author, 2026-12-24): the Draft tab has two views,* **By
     event** (races grouped by boat class, as built in step 1) and **By
     race**: the whole draft as one scrolling list in running order, each
     race as printed with its lanes and the break strips between them. In
     both, the events on the left jump to their races (By race marks all
     of the chosen event's races), and **Go to race #** brings any race
     into view. At the final coaches' meeting the RD walks through the day in
     race order, and a request to move a race (a hot dock, below) is made
     there, so 3b starts with the race-order view, then the race edits,
     then the lane edits.
   - *Test:* rebuild a real past regatta (Al Urquia) from its RC download
     until it matches the sheet the RD actually ran, noting anything that
     can't be done in the app.
   - *Passes if:* Al Urquia's real sheet can be reproduced, and the HSC
     finds it no slower than Excel.
   - *Built (2026-12-24, PoC branch):* the edit model and the Entries tab
     (3a), the two Draft views (3b, part 1), and the Draft tab edits (3b).
     In By race, clicking a race card chooses the race and clicking a
     crew's cell chooses that crew; an edit bar acts on the choice:
     - race: **Move Up / Down** (arrow buttons), **Move To…**, **Add Race After…**, **Relabel…**,
       **Merge Into…** (the chosen race into the one named), **Remove Race…** (only without crews), **Re-deal
       Event…**, **Fill From Heats…**;
     - crew: **Move / Swap…** (to a race and lane), **Unplace**,
       **Place…** an unplaced crew in an empty lane, and **Set
       Placeholder…**. Unplaced crews are counted in the Draft band.

     For an event split by hand (author, 2026-12-24): **Fill From Heats…**
     fills the chosen Final or Petite Final with progression placeholders
     from the earlier races the HSC ticks (the event's heats, or its
     semi-finals, start ticked). It uses the same reference patterns
     Build does: 2 heats or 2 semi-finals advance 3 each, 3 heats advance
     2 each, and a Petite Final takes the places after the Final's. The
     ticked races' advance rule is overwritten to match ("Top 3 to Final",
     with ", Next 3 to Petite Final" once a Petite Final is filled too);
     **Relabel…** changes it afterwards. 1 race, or 4 or more, is refused,
     since 4 heats need semi-finals. Filling again replaces the
     placeholders; a crew in the race refuses it. **Set Placeholder…**
     writes one empty lane by hand, a place (1st–6th) from an earlier race,
     for what the patterns don't cover. A placeholder names its race by its
     round as labelled at the time ("Heat 2"), so relabel the heats before
     filling.

     The dialogs offer choices rather than blank fields (author,
     2026-12-26). **Class**, **Round** and **Advance rule** are dropdowns
     that can still be typed in:
     - Class lists the regatta's events.
     - Round suggests the class's next unused numbers ("Heat 3" after Heat
       1 and 2). A number is fixed once picked, since placeholders name
       their race by its round, and a note warns when the round repeats
       one the class already has.
     - Advance rule lists the reference wording Build writes.

     **Move / Swap…** picks its race and lane from dropdowns, each lane
     showing what's in it.

     **Move To…** (author, 2026-12-26) moves the chosen race, or all of
     its event's races in that round (say its four heats), to a slot
     picked from a dropdown: "Before #N …" or after the last race.
     - The races keep their order and are put back together; breaks stay
       at their positions.
     - A note warns, without blocking, if a round would then race before
       the round feeding it.
     - An event's whole set of rounds isn't offered, since its heats,
       semi-finals and finals are spread across the day on purpose.
     - Move To… edits are lost on a rebuild, like other Draft-tab edits.

     *Decided (author, 2026-12-26): hand edits aren't replayed after a
     rebuild, and draft copies are the safety net.*
     - An event-order setting was tried and dropped: events are merged on
       the Draft tab after the build, so the event list isn't known before
       it.
     - Once built, the draft is the source of truth, and **Rebuild** means
       "start over". Only flights or heats and Petite Finals need one. A
       regatta never mixes flights and heats.
     - **Save Copy…** saved the whole draft under a name, as
       `<Regatta> - <name>.hsc.json` beside it; a rebuild offered a copy
       first, and **Draft Copies…** opened one to work in. *Replaced
       2026-12-28* by Open / Save / Save As - see the draft bar change
       above. The files are the same: old copies open as versions.

     For the coaches' meeting (author, 2026-12-26), a coach's "we're
     scratching" or "that's an exhibition" takes one step:
     - **On the Draft tab:** when a crew is chosen, the edit bar's crew row
       has **Exhibition** and **Scratched** check boxes. They write the
       same marks as the Entries tab, and the crew stays chosen.
     - **On the Entries tab:** a **Find** box, "school, stroke or class",
       searches every crew.
       - Every word typed must match (ignoring case) the crew's class, its
         school as the sheet names it or as RC does, or its stroke, so
         "lakeside 2x" finds Lakeside's 2x crews.
       - The events list narrows to the events with a match, and the right
         pane lists the matches with their seed, Exhibition and Scratched
         controls, up to 60.
       - Clearing the box brings back the full list.

     The Entries tab lists an event's crews by school name, then stroke;
     the event itself keeps RC's order, which Build deals unseeded crews
     in. The row being worked on (its seed field focused, or a box ticked)
     is highlighted across the window, so the eye can follow it from the
     school to the controls.

     Keys on the Entries tab: **Up** and **Down** move between the seed
     fields, and **Enter** moves down, as in a spreadsheet; the pane
     scrolls to keep the field in view. **Down** or **Enter** in the Find
     box goes to the first result's seed, and **Up** from the top seed goes
     back to Find. **Tab** steps through a row's seed, Exhibition and
     Scratched, and **Space** ticks a focused box (both Fyne's own).

     An edit on a draft that isn't built offers to build it first. After
     an edit the draft is saved, and the race (and crew) stay chosen and
     in view; breaks and center changes follow the races they sit
     between.
   - *Built (author, 2026-12-31): merging more crews than one race holds.*
     **Merge Into…** now says under the race picked what the merge will do.
     When the crews fit, it's an ordinary merge, as before. When they don't
     (at most twelve, so always two races), it deals them into the race
     picked and a new race straight after it (`hsc.MergeSplit`). The
     author's case: three events of 5, 1 and 2 crews, merged into two races
     of 4.
     - **Balanced:** the two races' crew counts differ by one at most.
     - **The home event** is the one with the most crews in the two races.
       The pair carries its class, and its crews are dealt as Build deals
       an event (ranked, then the draw, in a snake across the two races),
       so they hold the centre lanes.
     - **Merged-in crews take the outer lanes:** 2 and 5, then 1 and 6,
       never 3 or 4 while the home event has crews for them. Each merged-in
       event goes whole into the race with more room, largest first, and
       is split only when neither race has room for it.
     - **Labels are automatic.** With flights, the pair is Flight 1 and
       Flight 2; splitting Flight N makes it N and N+1, and the event's
       later flights move up one. With heats, a straight Final becomes
       Heat 1 and Heat 2, plus one new **Final** for the whole field, as it
       raced in the heats, so merged-in crews can reach it too. It is
       filled as **Fill From Heats…** fills one, by the reference: Top 3
       of each heat (4 + 4 crews make a Final of six), one fewer from a
       heat of three or fewer (4 + 3 make a Final of five, lane 1 empty).
       It goes in the first slot the **Recovery** time after Heat 2, or
       else at the end of the day. (The first build gave the home event a
       Final of its own crews only, five from 4 + 4; corrected after
       testing, 2026-12-31.)
     - **Refused** for a heat, semi or Petite Final (splitting one changes
       the whole progression; Re-deal Event handles that), and for a race
       holding progression placeholders. The note under the picker says
       why, in amber.
     - **Undo** is Merge Into the other way, as for any merge.
     - *Later (author, 2026-12-31):* the race picker lists races of the
       chosen race's boat size (1x with 1x, any gender or level) and an
       **all races** tick box shows the rest, because RDs nearly always
       merge within a boat size. With none of its size, every race shows.
       Merging into a whole event (its races dealt into by the app) was
       considered and left for later; merging into heats raises the open
       question of whether a merged-in crew takes a heat's advancing places.
     - *Later (author, 2026-12-31):* the picker also matches **gender**
       (W 1x with W 1x, never M 1x): a men's and a women's event are not
       merged, and the **all races** tick box shows every race of that
       gender, never the other. Merging a **heat** away asks for confirmation first, since
       it is usually a Final that merges, into another Final or a heat;
       it is allowed, not refused.

     This replaces two of the 2026-12-24 notes: re-dealing *all* of the
     target event's flights with the newcomers, and re-planning an
     overflowing straight Final by the progression reference for the
     combined count. Only the race picked and one new race take part, and
     the two heats feed one Final.

     *Built (author, 2026-12-31): Re-deal Event in a merged race.* It used
     to refuse any event with a race shared with another event, which left
     a write-in for a merged event with no way in but **Place…**. Now:
     - **It asks which event** when the race holds more than one, offering
       first the one with a crew waiting to be placed (a write-in).
     - **The other events' crews stay put.** The chosen event's crews, and
       its waiting ones, are dealt over the lanes left, ranked and then by
       the draw in a snake across its races. In a race carrying its class
       they take the centre first; merged into another event's race, the
       outer lanes (2 and 5, then 1 and 6), as Merge Into places them.
     - **No lane left** (a full merged race and a write-in): when the event
       races in that one race, the race is split in two exactly as Merge
       Into splits crews that don't fit (balanced, flights or heats and a
       Final). With more than one race, Re-deal is refused with a message.

     *Still open:*
     - **Lighter manual tools**, for the cases the app shouldn't guess:
       **Add Race After…** and **Move / Swap…** already let the HSC build a
       race by hand, one crew at a time by typed race and lane. Proposed:
       Move / Swap… with a race dropdown and a lane picker, and **Move Crews
       To…** to send several ticked crews to another race at once, filling
       its empty lanes centre first.
   - *Later (author, 2026-12-24): hot-dock warnings.* A **hot dock** is an
     athlete racing in two events close together, who has to get off one
     boat and into another. Coaches raise these at the final coaches'
     meeting, and the fix is to move a race. The app could flag them
     first: RC's download lists every participant on every entry by
     participant ID (`entryParticipants`), so if the draft keeps those IDs
     (IDs only, no names or birthdates), it can warn when the same athlete
     is in two races less than a set number of minutes apart, for example
     "Race 14 → 16: 2 athletes, 7 min apart". After 3b, or alongside
     re-sync (step 4), which reads the same participant data.
4. **Re-sync: can the HSC bring a new RC download into the draft?**
   - *Build:* **Check RC for changes** downloads RC again and compares it
     with the draft's last download, entry ID by entry ID:
     - new entries go to an **unplaced** list for the HSC to place;
     - entries withdrawn in RC are flagged on their lanes;
     - crew changes update the stroke name;
     - entries RC moved to another event are flagged;
     - new or removed events are listed.

     The HSC reviews the changes and accepts them; nothing moves on its
     own. The accepted download becomes the draft's new reference.
   - *Test:* simulated changes to the captured downloads, as unit tests.
     Then real data: downloading an upcoming regatta once a week shows how
     entries actually change in the weeks before.
   - *Passes if:* the HSC trusts it enough to export from the result.

### Re-sync with RegattaCentral (plan, 2026-12-29)

*Not built yet: a plan for review.* Step 4 above, worked out against what
the draft now holds. Entries keep changing in RegattaCentral after the HSC
has started - late entries, scratches, crew changes - so the HSC needs to
bring a new download into a draft they have already edited, without losing
their work.

**Today.** A download is applied only to a draft that still follows its
settings; it is built again, which is safe, since nothing was edited by
hand. A hand-edited or exported draft keeps its old download, and the
status line says re-sync is the next step.

**The reference.** The draft already keeps the download it was made from
(`File.Regatta`). Re-sync compares a new download with it, **entry by
entry, by RegattaCentral's entry id**, and lists the differences.

| Change in RegattaCentral | In the draft once accepted |
| --- | --- |
| A new entry | Placed if the draft follows its settings; else in **Unplaced**, for the HSC to place |
| An entry scratched or gone | Left off, as any RegattaCentral scratch is: its lane emptied, and it is listed under the draft's scratched entries |
| A new stroke, or a changed crew list | The lane's stroke updated; hot docks use the new crew list |
| A new boat letter, or a renamed school | Printed as RegattaCentral now has it |
| An entry moved to another event | Taken out of its lane and put in **Unplaced** for its new event |
| A new event | Listed; its entries go to Unplaced |
| An event gone | Listed; its entries left off, as scratches |
| An event whose size now calls for other races (6 to 8 boats: a Final becomes two heats and a Final) | Listed as a **format change**; **Re-deal Event...** gives it its new races (below) |
| The regatta's name or dates | Listed, and taken |

What the HSC set stays: rankings, Exhibition and Scratched marks, boat
letters they changed, shared hulls, write-ins, race order and every hand
edit. A write-in RegattaCentral now has too is the existing **Write-in in
RC?** warning.

**On screen.**

- **Check RC for changes...** on the RegattaCentral tab, beside Download,
  for the regatta open. It downloads (no overview to confirm: it is the
  same regatta), then shows **Changes in RegattaCentral**: a line per
  change, grouped as above, with counts, each with a **tick box**, ticked,
  and **Accept** or **Cancel**. "No changes since the last download" when
  there are none.
- **Accept** applies the ticked changes. An unticked one stays as the draft
  has it, and is offered again by the next check. It is an ordinary
  unsaved change: open the version again and choose Don't Save to go back,
  as after New.
- *A withdrawn entry* is shown as a change in the review - "Ridgeway
  (W-1x): scratched in RegattaCentral" - and, once accepted, is left off
  like any RegattaCentral scratch (author, 2026-12-29).
- *A moved entry* goes to Unplaced for its new event on Accept (author,
  2026-12-29).
- *Draft band:* a **Format changed** chip, filtering to the races of each
  event whose size now calls for other races, until it is re-dealt.
- **Download from RegattaCentral** on a draft for the same regatta becomes
  the same check, so there is one way in.

**When an event's size changes.** Late entries or scratches can change
the races an event needs: 6 to 8 boats turns a straight Final into two
heats and a Final; 12 to 13, two heats into three; 18 to 19 adds
semi-finals; with flights, 6 to 7 makes two flights; and fewer boats can
collapse them again. In a draft that follows its settings, Accept lays the
draft out again, so it just happens. In a hand-edited draft:

- Re-sync lists it: "W-1x: 6 to 8 entries, now needs 2 heats and a Final
  (has 1 Final)". The new boats wait in Unplaced, and the **Format
  changed** chip stays until it is fixed.
- **Re-deal Event...** fixes it (author, 2026-12-29: the same button, not
  a new one). When the event's size calls for different races, it replaces
  that event's races with a fresh layout for its new size - heats from the
  rankings and the draw, the Final with its placeholders and advance rules -
  and leaves every other race and hand edit as it is. When the size still
  fits its races, it re-deals within them, as today.
- The new heats take the place of the event's old first race; a new Final
  takes its old Final's place, or, when it had none, goes after the
  event's last heat, keeping the recovery time where it can. Breaks stay
  between the same races, as for any added race. The HSC moves them as they
  like afterwards.
- The event's rankings, marks, write-ins and boat letters carry over; only
  its lanes are dealt again.

**Plan.**

1. *The model:* compare two downloads (`hsc.Changes`), apply them to a
   draft (`File.Resync`), each change accepted or not on its own; Re-deal
   Event re-shaping an event whose size changed; unit tests with simulated
   changes to the captured downloads - added, scratched, gone, crew,
   letter, moved, event added and gone, sizes crossing 6, 12 and 18, and a
   draft with hand edits, write-ins and marks that keeps them.
   *Built (2026-12-29):* `internal/hsc/resync.go` - `File.Changes` and
   `File.Resync` (the draft's download takes only the accepted changes, so
   one left out shows again) - and `reshape.go`: a format change is found
   from the event's **size** since it was laid out (`Placement.Sizes`), not
   from its races' labels, so races the HSC split or relabelled by hand are
   never flagged; `RedealEvent` gives such an event its new races, deals in
   its boats waiting in Unplaced, and keeps breaks between the same races.
2. *The screens:* Check RC for changes..., the review dialog with its
   tick boxes, the Format changed chip, the help.
   *Built (2026-12-29):* **Check RC for Changes...** under Download on the
   RegattaCentral tab - Download on the regatta already open does the same -
   downloads again and shows **Changes in RegattaCentral**, grouped (new
   entries, scratched, moved, new stroke, school renamed, boat letter, crew,
   events added and gone, the regatta), a tick box each; Accept takes the
   ticked ones, and the status says how many. "No changes in RegattaCentral
   since the draft's download" when there are none. The Draft band's
   **Format Changed** chip filters to an event that needs other races, and
   the help on both tabs explains it.
3. *Real data:* the HSC's test - the rebuilt Al Urquia draft, then a new
   download - and downloads of an upcoming regatta once a week to see how
   entries really change.

**Decided (author, 2026-12-29):** a withdrawn entry follows the same
logic as any RegattaCentral scratch, shown as a change in the review; a
moved entry goes to its new event's Unplaced on Accept; a tick box per
change; Re-deal Event handles a change of format.

### Investigation: waiver status (author, 2026-12-23)

**The need.** Before a regatta, the RD has to confirm that every participant
in every entry has signed their waiver. The HSC should know this while it
builds the draft: which entries have an unsigned waiver, and how many,
against the regatta's waiver deadline.

*Decided (author, 2026-12-23): a missing waiver flags the boat.* A boat
with any participant whose waiver isn't signed can't race, so the HSC
flags that entry wherever it appears, until the waiver is signed.

**What we know so far:**

- **The deadline is in the download.** The bulk download's `deadlines[]`
  has a `waiversDue` (epoch milliseconds), next to `lineupsDue` and
  `paymentsDue`.
- **Each entry lists its participants.** `entryParticipants[]` gives every
  person on the entry by `participantId`, with a `type`: rower, coxswain
  or coach in our captures (the schema also has drummer, spare, runner).
  So "every participant in the entry" is known; whether coaches count
  toward the waiver check is a question for the RD.
- **RC's schema has a waiver flag per participant.** `Participant` has an
  optional `governingDetails`, whose `requirements[]` each pair a
  `complianceType` (`waiver`, `photo` or `antiDoping`) with a `compliance`
  true/false. That's the field we'd want.
- **But it's empty in our captures.** `governingDetails` is empty for every
  participant in both downloads (721 in Polar Bear, 1,374 in Al Urquia).
  The Cookbook doesn't mention waivers, and no API endpoint is named for
  them.
- **The participant reads add nothing (tried 2026-12-23).** Every
  organisation links to `regattas/{id}/organizations/{orgId}/participants`
  (`rel` `organization.participants`). It returns only participant IDs,
  each with a `self` link to `regattas/{id}/participants/{participantId}`.
  That read returns the same record as the bulk download, field for field,
  with `governingDetails` still empty. Both reads are in the RC client and
  `rcprobe` now (`org-participants`, `participant`, `participants`).

**To find out, in this order:**

1. **Ask RC staff (next).** The API reads we know of don't carry waiver
   status, so ask RC support:
   - whether a staff account can read each participant's regatta waiver
     status through the API, and from which endpoint;
   - why `governingDetails` (with its `waiver` compliance type) is empty
     for every participant, and what fills it;
   - whether it needs a permission or setting on the regatta or the API
     key that ours lacks;
   - if the API can't, which staff report or export shows waiver status.

   Not yet tried, and worth a capture while waiting: the per-entry lineup
   read ("Entry's Lineup" in the API guide).
2. **Is it governing-body compliance or the regatta's own waiver?**
   `governingDetails` looks like a governing body's record (USRowing
   membership and its waiver). The waiver entrants sign when they register
   for the regatta in RC may be a different thing. Ask the RD which one
   they check, and where they look today (an RC staff screen or report).
3. **If the API can't give it:** consider whether the HSC can load an RC
   staff report (a CSV export) of waiver status instead. That file must be
   read only for the waiver flag and the participant ID; it may carry
   birthdates and contact details, which are never kept.

**What the HSC would get, once there's a source.** Not part of steps 1–4
until the investigation finds the data:

- per entry, a flag that it can't race, with how many of its participants
  have no signed waiver, on the Seeds and Draft tabs and counted in the
  Draft band;
- the regatta's waiver deadline, and a warning once it has passed with
  waivers still missing;
- waiver changes picked up by re-sync (step 4), like crew changes.

Whether a flagged boat is also marked on the exported sheet, and whether
coaches count toward the check, is still to be decided with the RD.

**Privacy.** Only the participant ID, the waiver flag and its type are
kept. The participant data in the same download also carries birthdates
(RC rounds them to January 1), which are never stored or shown.

### Test data and privacy

- RC downloads stay in the git-ignored `internal/regattacentral/testdata/`,
  since they hold birth dates and contact details. Drafts written from
  them contain rower names, which is fine, but they aren't committed
  either.
- Committed tests use small synthetic fixtures. Checks against the real
  downloads run locally, as the mapping analysis did.
- No birth date, email or phone number ever reaches a draft, a report or
  a log line.

### Rankings, boat letters and accommodations (plan, 2026-12-27)

*Not built yet: a plan for review.* Prompted by the RD explaining
RegattaCentral's A / B / C boats, and checked against the reference
[VASRA Rankings and Seedings](../reference/VASRA%20Rankings%20and%20Seedings.pdf).

#### Terms

- **Ranking** - the coaches' ranking of an event's boats across schools,
  1 = the best, from the Coaches Association's ranking committees. The app
  calls this a "seed" today; it is renamed **Ranking** everywhere the HSC
  sees it.
- **Seeding** - placing boats in heats and lanes from their rankings, by
  the reference's tables.
- **Boat** - a school's own order of its boats in an event: **A** is its
  best, then **B**, **C**. Coaches set it at entry and in the accommodations
  they send before the regatta. RegattaCentral carries it in the entry's
  `seed` field (Al Urquia: A 214, B 7, C 3, blank 22). The app drops it
  today; it is restored.

  *Clarified (RD, 2026-12-31):* only a school's **A** boat (or its only
  boat) is ranked by the coaches; B, C and later boats are never ranked
  and take places by the random draw. The app doesn't enforce it - the
  Ranking field stays open for every boat, and the help says to leave B
  and later boats blank. Seeding needs no change: an unranked boat is
  drawn whatever its letter.

#### What the app does today, against the reference

| Case | Reference | App today |
| --- | --- | --- |
| Straight final (one race) | lanes 1-6: 5th, 3rd, 1st, 2nd, 4th, 6th | the same |
| 2, 3 or 4 heats | dealt in a snake: rank 1 to heat 1, 2 to heat 2 (lane 3); then back, 3 to heat 2, 4 to heat 1 (lane 4); and so on | dealt round and round: 3 to heat 1, 4 to heat 2 - wrong from rank 3 on |
| 7 boats in 2 heats | heat 1 has 3 boats, Top 2 advance; heat 2 has 4, Top 3 advance; when 5 or more are ranked, 5th and 6th swap (5th to heat 2 lane 2, 6th or unranked to heat 1 lane 2) | heat 1 has 4 boats, heat 2 has 3, both Top 3; no swap |
| Unranked boats | random draw for their places | RegattaCentral's order |
| Unranked event | random draw | RegattaCentral's order |
| Later rounds | by the progressions, rankings ignored | the same |
| Crews that practise together | the RD may move them so they don't row side by side | nothing |

#### Plan

**A. Ranking and Boat on the Entries tab.** *Built (2026-12-27, PoC
branch).* The letter is worked out each time the draft is made, like a
boat's own event in the Info row, so the draft file's school names stay as
they were; a draft downloaded before this has no letters until it is
downloaded again. The Entries list shows the letter in the Boat column
rather than after the name.

- Rename Seed to **Ranking** in the UI, help and docs. The draft file
  keeps its `seeds` key, so saved drafts still open.
- Read RegattaCentral's letter into each entry. The Entries tab gets a
  **Boat** column (A / B / C) beside Ranking, filled from RegattaCentral
  and editable: a coach's accommodations can re-order a school's boats
  after entry. An edit is saved like a ranking and outlives a fresh
  download.
- Where a school has two or more boats in an event, the letter follows its
  name - "Lakeside Crew B" - in the Entries list, the Draft lanes and the
  exported sheet. A school's only boat shows no letter.

  *Downstream (checked 2026-12-27):* the web results already match
  "Lakeside Crew B" to *Lakeside Crew* - the school list's matcher strips
  a trailing boat letter A-F (one per lane; widened from A-D) for the logo and former name, and publishes
  the name with its letter. The results workbook, the schedule and the
  RD's reader keep the name as printed, and the Finish Timer's school
  list shows the two boats apart; nothing totals results by school. Two
  rules follow:
  - Print exactly the school, a space, then the capital letter. "(B)",
    "-B", or a letter past F would not match on the web results and would
    be listed as unknown schools.
  - Never put the letter in the Info row: it holds the ranking (and a
    later round's source race), and the reader looks there for exhibition
    and scratch markers.

**B. Seeding by the reference.** *Built (2026-12-28, PoC branch):* as
below, in `internal/hsc/seeding.go`, for Build and Re-deal Event alike.
Choices made while building it, for the RD to confirm:

- **Flights aren't ranked** (author, 2026-12-28, question 2): with flights
  every boat is drawn at random, rankings neither place nor print, and the
  Entries tab's ranking fields are off. Rankings apply to heats.
- **Exhibition boats are seeded last** (author, 2026-12-31): with heats, an
  exhibition boat comes after every other boat, even the unranked ones,
  because it races for practice and can't take a place. It doesn't count
  toward the 7-boat swap's five ranked. Among several exhibition boats the
  ranked go first, then the draw. Flights are drawn as before. Its ranking
  is **off** on the Entries tab while Exhibition is ticked (the number is
  kept for when it's cleared) and left out of the event's ranked count, and
  the Draft cell and the sheet print only **EXH** - no ranking - plus the
  boat's own class when it races in another event's race ("M-2x EXH").
- The 7-boat **Final** is the 2-heat pattern (which the progressions
  reference gives for 7 to 12 entries) without the 3rd of heat 1, so
  lane 1 is empty - confirmed by the author, 2026-12-28.
  Seven boats never get a Petite Final: five go to the Final and only
  two are left over.
- The **draw** gives each unranked boat its own place from the draft's
  draw number, so a boat added or scratched leaves the others' order
  alone. A draft is drawn once, when it is opened; **Redraw...** on
  Format & Times draws again (a built draft is rebuilt, after asking).
- **Fill From Heats...** (2026-12-28) fills a Final from two heats of 3 and
  4 boats as Build does, whichever heat is which: Top 2 from the 3-boat
  heat, Top 3 from the 4-boat heat, lane 1 empty. It refuses a Petite
  Final from them. Generalised the same day for any uneven hand split:
  each heat advances one fewer than its boats (at least 1), never more
  than the pattern's 3 (two heats) or 2 (three heats); a short heat takes
  the pattern slot whose missing boat would sit in lane 1, then lane 6,
  and those lanes stay empty. A heat with no boats yet counts as full.
  A Petite Final from a short heat starts after that heat's own Top.

- Deal ranked boats into heats (and flights - see the questions) in the
  snake order, and into lanes 3, 4, 2, 5, 1, 6, matching every table in the
  reference: one race, 2, 3 and 4 heats.
- Seven boats in heats: heat 1 takes 3 boats with Top 2 to the Final,
  heat 2 takes 4 with Top 3; with 5 or more ranked, the 5th / 6th swap.
  The Final keeps the 2-heat layout with lane 1 empty.
- Unranked boats are placed by a random draw. The draw is saved in the
  draft, so rebuilding gives the same sheet; a **Redraw** button on
  Format & Times draws again. An event with no rankings is all drawn.
- Tests transcribe each table of the reference, so a change that breaks
  one shows up.
- Existing drafts keep their placement until rebuilt: the draft owns
  placement.

**C. Crews that practise together.** *Built (2026-12-28, PoC branch).*
"Practising together" is read as the same school (question 4 is still
open: composites, clubs that share water). A Draft band column, **Side by
Side**, lists the races, and the two lanes are outlined in amber; the
chosen crew's outline covers it. Build and Re-deal Event swap unranked
boats apart where they can - only unranked boats, in the draw's order, so
the same draw still gives the same sheet - and a pair the rankings force
stays, noted.

- The reference leaves this to the RD, so the app warns, it does not move
  ranked boats: a first-round race with two boats of one school in
  adjacent lanes is flagged on the Draft tab, for the HSC to move.
- The random draw avoids it for unranked boats where it can, redrawing
  those boats only.

**D. Accommodations, feeding the hot-dock warnings.** *Built (2026-12-28,
PoC branch).* Each entry keeps its rowers' and coxswain's RC participant
ids (coaches aside; ids only, no names). Format & Times has an
**Accommodations** section: the **hot dock** gap (40 minutes until the
HSC sets one - question 5; was 30 until 2027-01-01) and **Shared hulls**, pairs of crews picked from
the regatta's crews. A pair of races closer than the gap that shares a
person or a hull is a hot dock: the Draft band lists the pairs ("#1/#2"),
the race numbers turn amber, and the edit bar names the other race and the
minutes between them. The gap is measured between starts, from the race
times, or from the centers and breaks when the draft has no first start.
At Al Urquia, 76 people are in two or more crews.

- **Double rowing or coxing:** RegattaCentral lists each crew's
  participants by id, so the app finds a person entered in two crews and
  warns when their races are too close.
- **Hull sharing:** not in RegattaCentral. The HSC marks two entries as
  sharing a hull, on the Entries tab; the same spacing warning applies.
- **Hot docking:** the minimum time between two such races, set once for
  the regatta on Format & Times; the warning shows on both races in the
  Draft.

#### Order

A, then B (B depends on A's Ranking rename only for its wording), then C,
then D. A and B are each one PR; C is small; D needs the participant ids
read from the download and a hull-sharing input.

#### Questions for the RD

Answered (author, 2026-12-28):

1. RegattaCentral's A / B / C is final - accommodations don't change it.
   (The Boat column stays editable for a correction.)
2. Flights are not ranked: they are drawn at random.
3. Boat (A / B) doesn't affect placement.
4. "Practising together" is the same school only.
5. 30 minutes is the right default; the HSC can change it.
   *Revised (author, 2027-01-01):* the defaults are now **40 minutes** for
   hot dock, enough for a hull swap and rowers hot-seating, and **120
   minutes** for recovery, the official minimum between rounds. Collegiate
   racing can need up to 5 hours (300), which the HSC types in. A draft
   with the field left blank picks up the new default.
6. Yes, the sheet prints the letter where a school has two or more boats.

7. The 7-boat Final leaves lane 1 empty (author, 2026-12-28). VASRA's
   seeding reference sends Top 2 from heat 1 (3 boats) and Top 3 from
   heat 2 (4 boats), and a heat never advances more than 3. The
   progressions reference's 2-heat Final layout covers 7 to 12 entries; with
   seven, its 3rd of heat 1 doesn't exist, so that lane stays empty rather
   than the finalists shifting:

   | Lane 1 | Lane 2 | Lane 3 | Lane 4 | Lane 5 | Lane 6 |
   | --- | --- | --- | --- | --- | --- |
   | empty | 2nd Heat 2 | 1st Heat 1 | 1st Heat 2 | 2nd Heat 1 | 3rd Heat 2 |

   Fill From Heats applies the same rule to any uneven hand split. Seven
   boats still get no Petite Final (the progressions reference has one at
   VSRC only).

### Race order layouts (plan, 2026-12-29)

*Not built yet: a plan for review.* The author had asked the app not to
decide the race order; with progressions and accommodations now in the
draft, it can offer a sensible starting order that the HSC then moves by
hand as before.

**Today.** Build puts every event's first round in RegattaCentral's event
order, then all semi-finals, then all finals (the order Al Urquia ran).
Nothing weighs boat size, recovery between rounds, or hot docks.

**Four layouts** (author, 2026-12-29), chosen on Format & Times beside
Flights / Heats:

| Layout | First in the day | Suits |
| --- | --- | --- |
| RegattaCentral order | RC's event order - today's behaviour | a regatta planned in RC |
| Small boats first | 1x, then 2x / 2-, then 4x / 4+ / 4-, then 8+ - round by round | flights: calmer water in the morning for the small boats |
| Longest events first | as Small boats first, with the events that race semi-finals first in each round | heats: the big fields have time for semis before finals |
| Heats first | as Small boats first, with every final last - a straight final races with the other finals, not among the heats; a final slips in among the last heats when that keeps a hot dock (author, 2026-12-29) | heats: every heat in the morning, every final after |

**One scheduler, the layout its priority.** The scheduler fills the day
one race slot at a time. Each slot's start time comes from the first race,
center, breaks and center changes, as the draft's times do now. It places
the highest-priority race the rules allow there:

- **Rounds in order:** a heat before its semi-final, a semi-final before
  its final.
- **Petite Final right before its Final** (author, 2026-12-29).
- **An event's races in a round race back to back, with no break between
  them** (author, 2026-12-29: two heats were split by a break). A round's
  races are placed as a block, starting only where they finish before the
  next break.
- **Recovery:** a crew's next round starts at least the recovery time after
  its last - a new setting, **120 minutes** by default, editable on Format &
  Times beside Hot dock. The Petite Final and Final count from the round
  before them.
- **Hot docks:** races that share a rower, a coxswain or a hull start at
  least the hot-dock time apart.
- **Women's and men's events of a class race near each other** (W-1x and
  M-1x, W-Jr-4+ and M-Jr-4+) - a preference, not a rule: their first
  rounds go side by side when nothing else stops it. Under Longest events
  first, a 16-boat W-1x with heats and semis starts early and a 5-boat
  M-1x final may land later, near the women's later rounds (author,
  2026-12-29: expected).

When no race fits a slot, the scheduler places the nearest miss; the Hot
Dock chip on the Draft tab flags what it couldn't keep apart.

**A Recovery warning** (author, 2026-12-29). A hand move can undo what the
scheduler kept, so the Draft band gets a **Recovery** chip, as Hot Dock
has: each round that starts less than the recovery time after the round
feeding it - heats to semi-finals, semi-finals to the final (heats to the
final when there are no semis); a Petite Final counts from the round
before it, as its Final does. The chip filters the race list to those
races, and the race note names the other: "Recovery: #12 W-1x Heat 2
starts 40 min before this race, 60 needed". It is about the race, not a
boat - every crew advancing is affected - so no lane is outlined. With
flights there are no later rounds, so no chip.

*Built (2026-12-29, the scheduler):* `internal/hsc/layout.go`. Both
layouts run **round by round**, as RegattaCentral order does - every first
round, then the semi-finals, then the finals - and order the events within
each round. A first try ran each class's rounds straight on (1x heats, then
1x final, then 2x...); on Al Urquia that left the 8+ finals at the end of
the day with nothing to race between them and their heats - seven
recovery gaps - and Longest events first, lifting every event with heats,
pushed all the single-race events (the 1x finals among them) into the
afternoon. Round by round has neither problem; Longest events first now
lifts only the events with semi-finals. An event's races in a round keep
their label order (Heat 1 before Heat 2). On Al Urquia's download, with
heats: hot docks 7 in RegattaCentral order, 0 with either layout; no
recovery gaps. With flights: 7 hot docks down to 1. The Recovery chip and
race note are on the Draft tab. *Built (2026-12-29, the controls):* a
**Race order** choice in Format & Times' Format column (RegattaCentral
order, Small boats first, Longest events first) and a **Recovery** field
beside Hot dock (120 if blank), with the ? help; a hand-edited draft asks
before a new order lays it out again, as a format change does.

**Breaks stay after race numbers** (author, 2026-12-29): a break after
race #N stays after the Nth race of the day, whatever race that is, so
lunch doesn't move.

**How it fits the draft.** Choosing a layout is a format change: a draft
that follows the settings is laid out again at once; a hand-edited or
exported one asks first, as Flights / Heats does. Lanes are the scheduler's
to leave alone - it orders races, it doesn't place boats - so an
"order only" re-layout that keeps hand-placed lanes is possible later.
Manual moves (Move Up / Down, Move To..., drag) are unchanged.

**Plan.**

1. *The scheduler* in `internal/hsc`: the three priorities, the rules
   above, `Settings.Layout` and `Settings.Recovery`, and tests on small
   made-up regattas (rounds in order, recovery, hot docks kept apart,
   Petite before Final, the W/M preference, breaks after race numbers),
   and the Recovery warning on the Draft band.
   Then checked against Al Urquia's download and its real sheet.
2. *Format & Times:* the layout choice and the Recovery field, the ? help,
   and the rebuild prompt for a hand-edited draft.

### Write-in entries (plan, 2026-12-29)

*Not built yet: a plan for review.* A break-glass step, not the norm: a
team that can't enter through RegattaCentral, but has told the HSC it is
committed to racing, is entered by hand as a **write-in**.

**Decided (author, 2026-12-29):**

- A write-in has a **school** (from the school list, or typed), a
  **stroke** ("I. Surname") and an optional **boat letter** - nothing more.
- It **prints like any other crew** on the heat sheet: no mark.
- It has **no crew list**, so hot docks aren't found for it; a **shared
  hull** on Format & Times is the override when the HSC knows of one.

**The model.**

- **Kept in the draft's settings** (`Settings.WriteIns`), not in the
  RegattaCentral download: a new download replaces the download, and
  settings already carry rankings, marks and hulls through downloads,
  versions, New and Save As.
- **Negative entry ids** (-1, -2, ...): RegattaCentral's are positive, so
  they never collide. Rankings, boat letters, Exhibition and Scratched,
  moves, drags and hulls all key off the id and work unchanged.
- **Joins its event when the draft is built**, so seeding, heat count,
  lanes and the export treat it as any crew.

**Where it needs care.**

1. *A hand-edited draft.* A draft that follows the settings is built again
   and places the write-in. A hand-edited one puts it in **Unplaced** - Place
   or drag it into a lane - rather than rebuilding over the edits. (A small
   slice of re-sync, step 4; the Unplaced list exists.)
2. *No crew list.* No hot docks for it (above), and the athlete count can't
   include it: the facts line adds "+ N write-in boats" so the count isn't
   silently short.
3. *The team enters in RegattaCentral after all.* A later download then
   holds the real entry and the write-in. A **likely match** - the same
   school in the same event - is flagged for the HSC to delete the
   write-in.

**On screen.**

- *Entries tab:* **Add Write-in...** for the event on show (school, stroke,
  boat letter); the row is tagged *Write-in*, with **Edit...** and
  **Delete...**; Ranking, Exhibition and Scratched as for any crew.
- *Draft band:* a **Write-ins N** chip filtering to their races, a reminder
  they aren't in RegattaCentral, warning when one looks entered there too.
- *? help* on Entries: what a write-in is, and that it is break-glass.

**Plan.**

1. *The model:* `Settings.WriteIns`, negative ids, joining the build,
   Unplaced for a hand-edited draft, the likely-match check; tests.
   *Built (2026-12-29):* `internal/hsc/writein.go` - `File.Entries` (the
   download with the write-ins joined to their events, used wherever the
   draft is made, re-dealt or checked), `AddWriteIn`, `EditWriteIn`,
   `RemoveWriteIn` (with its ranking and marks) and `WriteInMatches`.
2. *The screens:* the Entries dialog and row, the Draft chip, the facts
   line note, the help.
   *Built (2026-12-29):* **Add Write-in...** under an event's crews on the
   Entries tab (school picked from the school list - `schools.List.Schools`
   - or typed; stroke; boat letter), the row tagged *Write-in* with
   **Edit...** and **Delete...**; the window shows the download with the
   write-ins joined, so Find, rankings and the shared-hull picker see them.
   On the Draft band, "N write-in boats" on the facts line, a **Write-ins**
   chip filtering to their races, and a **Write-in in RC?** chip listing any
   RegattaCentral now has too. The Entries ? help explains it.

### Heats by level (plan, 2027-01-01)

*Built (2027-01-01, PoC branch).* Some regattas split their events two
ways at once: the **upper** levels race heats (with Petite Finals if the
regatta has them) and every other level races flights. Which levels count
as upper is set by the RD or the racing organisation, and differs between
organisations, so the HSC sets it for each regatta.

#### Terms

- **Level** - the middle part of an event's class: `1` in `W-1-4x`, `Jr`
  in `M-Jr-8+`, `N` in `W-N-4+`. The mock regatta has `1`, `2`, `3`,
  `4`, `5`, `Fr`, `Jr` and `N`.
- **An event with no level** (`W-1x`, `M-2x`) is a **first-level** event:
  it counts as level `1` (author, 2027-01-01).

#### Decisions (author, 2027-01-01)

1. An event with no level is level `1`.
2. The list of heats levels is a **per-regatta** setting, kept in the
   draft. It doesn't carry over to the next regatta or across machines;
   each regatta starts from the default.
3. No per-event override: the level list decides every event.

#### What changes

1. **A third Format choice, Heats by level**, beside Flights and Heats on
   Format & Times. Under it, a **Heats levels** row of tick boxes, one for
   each level in the download, in a fixed order (`1`, `2`, `3`, ... then
   `Fr`, `Jr`, `N` and any others alphabetically). `1` is labelled to say
   it includes events with no level. Default ticks: `1`, `2` and `Jr`. A
   ticked level's events race heats; the rest race flights. The Petite
   Finals tick box applies to the heat events.
2. **Heats or flights per event.** `Settings.Split` gains `SplitByLevel`
   (`"levels"`), and `Settings.HeatLevels` holds the ticked levels. The
   regatta-wide check used in 37 places today (`Split == SplitHeats`,
   `Options.Heats`) becomes a per-event one, `Settings.HeatsFor(class)` /
   `Options.heatsFor(class)`. Flights and Heats answer as today; Heats by
   level answers from the class's level. Every rule that is "heats only"
   today follows the event:
   - rankings place and print only in heat events; the Entries tab's
     Ranking field is off for a flight event, as it is for Flights today;
   - Petite Finals, the 7-boat rule, exhibition-last seeding and the
     Grand Final label only in heat events;
   - Build, Re-deal Event, re-deal in merged races and Merge Into's split
     use the event's own mode. Merge Into follows the race merged into,
     which keeps its class: its split makes Flight 1 and 2 for a flight
     event, and Heat 1 and 2 plus a Final for a heat event;
   - the recovery check and the Recovery chip look only at heat events.
3. **Race orders.** Each order treats a flight event's flights as a first
   round, as it does under Flights today. Heats first puts every first
   round (heats and flights) before any semi-final or final.
4. **Changing the split.** Changing the Format choice or ticking a level
   is a format change. A draft still following the settings is built
   again. A draft edited by hand or exported asks first, as Flights/Heats
   does today; Cancel puts the choice or the tick back, so a kept draft
   never holds races of another mode. Re-sync is unchanged: an event's new
   size is checked against its own mode.
5. **Unchanged:** the exported sheet, the reader, RD / ST / FT and the
   web results. They already take "Flight 2" and "Heat 2" race by race.

#### Existing code it builds on

- `classParts` (`internal/regatta/hsc_logic.go`) splits a class into its
  parts; the level is the middle of each part, so no new parsing.
- `Options.rankings()` and `lastBoats()` already switch on heats; they
  become per event.
- The Format Changed chip and the format-change confirmation
  (`confirmFormat`) already handle a format change on an edited draft.

#### Implementation plan

*Step 1 built (2027-01-01, PoC branch):* `SplitByLevel`, `HeatLevels`
(nil means the defaults; an empty list, kept as such in the file, ticks
none), `Level`, `Levels` and `HeatsFor` in `internal/hsc/levels.go`; Build,
seeding, the ranking print, Re-deal Event, re-deal in merged races, Merge
Into and the race orders follow each event's mode. A flight event's
ranking is neither placed, printed nor reported as unknown.

*Step 2 built (2027-01-01, PoC branch):* Format & Times lists Flights,
Heats and Heats by level, and under Heats by level a **Levels that race
heats** row of tick boxes for the download's levels, with a note that
level 1 includes events with no level. A tick is a format change (asks on
a kept draft; Cancel unticks). Petite Finals is offered with either heats
choice. On Entries, the Ranking field is off for a flight event, and the
event list shows a flight event's entries without a ranked count. Help
for Format & Times and Entries covers it.

1. **Model** (`internal/hsc`): `SplitByLevel`, `HeatLevels`,
   `HeatsFor(class)`, a level parser with the no-level-is-1 rule, and the
   37 call sites moved to the per-event check. Tests: a mixed regatta
   builds heats (and Petite Finals) for `1` / `2` / `Jr` and flights for
   the rest; rankings are ignored in flight events; Re-deal and Merge Into
   follow each event's mode; the Format Changed chip when a level's mode
   changes under an edited draft.
2. **Screens** (`internal/regatta`): the third Format choice and the
   Heats levels tick boxes on Format & Times, the Entries ranking field
   per event, the help for Format & Times and Entries, and the Format
   column's summary line ("Heats by level: 1, 2, Jr").

No blockers: it can start now, as two PRs against `poc/heat-sheet-creator`.

### Choosing the regatta at start-up (plan, 2027-01-02)

*Built (2027-01-02, PoC branch).* The HSC's start-up is flat today: it
reopens the last draft without a word, and the RegattaCentral tab's
**Drafts folder** is a saved preference that only says where the *next*
new draft is made. Changing it doesn't close the open draft or open what
is in the new folder; the HSC has to know to use Open. The expected
pattern is a folder per regatta, and the HSC needs to see which regatta
is loaded and choose another on purpose - as RD and the timers do at
start-up ("Load Previous Regatta" / "Choose a Different Folder" /
"Cancel", with the regatta's name, date, race count and folder).

#### Decisions (author, 2027-01-02)

1. **Strictly one regatta per folder.** The folder is the regatta: its
   draft, its saved versions and its exported heat sheets.
2. **The Drafts folder preference is removed.** The folder is the open
   draft's; nothing else remembers one.
3. **No past-date warning.** RD's date check doesn't apply: rebuilding a
   past regatta is normal HSC work.

#### What changes

1. **A start-up dialog.** When the last draft is still there, the HSC
   opens with **Continue with this regatta?** and a summary of it: name,
   date, events and entries, folder, the open version's name, and whether
   it is edited or exported (and how many times). Buttons:
   - **Continue** - open that draft, as the app does today without asking.
   - **Open Another Regatta...** - a folder browser. A folder with one
     regatta's draft shows the same summary to confirm. A folder with none
     offers to start a new regatta there. A folder from before this change
     holding several regattas' drafts lists them to choose from (opening
     still works; only new downloads are held to one per folder).
   - **New Regatta...** - a folder browser to pick or make the regatta's
     folder (Fyne's browser has a New Folder button). The HSC opens with
     nothing loaded, on the RegattaCentral tab, ready for a Regatta ID.
   - **Cancel** - back to the persona picker.

   With no last draft (first start, or it was moved or deleted) the same
   dialog shows without Continue.
2. **Switch Regatta...** in the draft bar, beside Open..., runs the same
   dialog while working (Cancel just closes it), then swaps everything:
   all four tabs, the bar, the schedule and the chips. It doesn't ask to
   save: every change is already in the regatta's draft file, so opening
   the regatta again finds it as it was (decided while building step 1). Open... is unchanged: versions of *this*
   regatta, and Browse.
3. **One regatta per folder.** A download asks for another folder when the
   folder already holds a different regatta's draft (by RC regatta id).
   The RegattaCentral tab shows the folder as a read-only line; its
   Choose... goes.
4. **An empty state that says what to do.** With no regatta open, the bar
   reads "No regatta open: download one on the RegattaCentral tab, or
   Switch Regatta... to open one."
5. **Replay mode.** New Regatta... starts its browser in the replay
   folder's `drafts`, so a replayed download still never lands among the
   real drafts; the last-draft preference stays apart (`hscKey`).

#### Existing code it builds on

- RD's `confirmPreviousRegatta` (`internal/regatta/persona_startup.go`):
  the three-button custom dialog and its Cancel-returns-to-picker wiring.
- `hsc.RegattaDrafts` and `loadIfExists` read what a folder holds;
  `askSave` covers unsaved changes; `useDraft` already swaps the whole
  view when a draft opens.
- `draftForDownload` picks the draft file for a download; it gains the
  one-regatta-per-folder check.

#### Implementation plan

1. **Start-up dialog and Switch Regatta** (`internal/regatta`): the
   dialog, its folder handling, a way to clear the view to nothing open,
   the bar button, the empty-state text, help and tests.
   *Built (2027-01-02, PoC branch):* `internal/regatta/hsc_startup.go`.
   Each choice puts a fresh view in the window, so nothing of the regatta
   before is left on any tab; the chosen folder becomes the drafts folder
   until step 2 retires that preference.
2. **The folder is the regatta**: drop `PrefHSCDraftsFolder` and the
   RegattaCentral tab's folder chooser, add the one-regatta-per-folder
   check to downloads, and update help and this doc (step 2b's "drafts
   folder" note above).
   *Built (2027-01-02, PoC branch):* the view's `regattaFolder` is the
   open draft's folder, or New Regatta...'s before its first download; the
   RegattaCentral tab shows it as **Regatta folder**, read-only. A
   download for another regatta is refused before it starts when a
   regatta is open or its draft is in the folder (`folderFor`), and
   `draftForDownload` refuses it too (`folderTakenError`); it finds the
   folder's draft by regatta id, so a regatta RC renames keeps its draft.
   A folder that already mixes regattas can still be opened.

No blockers: it can start now, as two PRs against `poc/heat-sheet-creator`.

### Empty races and missing rounds (plan, 2027-01-02)

Two more Draft tab chips, for loose ends hand edits leave behind. Like the
others, they are worked out each time the draft is made and step through
their races.

#### Decisions (author, 2027-01-02)

1. **A race of scratched boats only is empty.** Nothing races in it, so
   Remove Race takes it, scratched boats and all.
2. **Re-deal Event adds the missing rounds.** No new button: selecting a
   heat and using Re-deal Event gives its event the rounds its heats
   advance to, the way Merge Into's overflow adds a Final.

#### What changes

1. **Empty Races chip.** First-round races with no boat left to race:
   every lane empty, or only scratched boats. Later rounds holding only
   placeholders ("1st / Heat 2") are not listed; they have no boats until
   results. Fix: select the race, then Remove Race. One-Boat Races and
   Small Races still start at one and two boats, so no race is on two of
   these chips.
2. **Remove Race takes scratched boats.** It refuses a race with a boat
   that would race, as today, but no longer one whose only boats are
   scratched; they leave the sheet with the race. The draft check
   (`Check`'s "missing") skips them: it already skipped entries RC
   scratched, and now skips those the HSC scratched too (corrected while
   building: the plan had assumed it did). Clearing the scratch of a boat
   whose race is gone puts it in Unplaced, to be placed again
   (`Unscratched`).
3. **Missing Rounds chip.** Races with an advance rule ("Top 3 to Final,
   Next 3 to Petite Final") whose event has no race for a round the rule
   names: Semi Final, Final, Grand Final or Petite Final. It lists the
   feeding races (the heats), as that is where Re-deal Event starts. A
   heat relabelled by hand with no advance rule is not caught: every heat
   the app makes has one. A later round whose feeding heats are gone
   (placeholders only, pointing at nothing) is not covered either; it is
   its own case, for later if it comes up.
4. **Re-deal Event adds what is missing.** After dealing the event's boats
   as today, it adds each round the event's advance rules name and it
   doesn't have:
   - **A Final, Grand Final or Petite Final** fed from two or three heats
     or two semi-finals: added with `AddRace` and filled with
     `FillFromRaces`, the reference's lane patterns, the same path Merge
     Into's overflow takes (`finalAfter`). It goes the recovery time after
     its last feeding race (`recoveryAfter`); a Petite Final goes just
     before its Final. The feeding races' advance rules are rewritten to
     match, as `FillFromRaces` already does.
   - **Semi Finals** (four or more heats): taken from the event's fresh
     layout (`freshEvent`) when its heat count matches the draft's; the
     Final after them is then filled from the semis. When the counts
     differ (heats split or merged by hand), the semis are refused with a
     message to add them by hand: the reference has no pattern for them.
   - Rounds the event already has are left as they are, filled or not,
     as is every other race in the draft. An event whose size changed
     still takes the re-sync path (`reshapeEvent`), which already gives it
     every round.

#### Existing code it builds on

- `File.Draft`'s notes loop (`internal/hsc/file.go`) and the chip list
  (`draftWarnings`, `internal/regatta/hsc_logic.go`): two more lists.
- `RemoveRace` (`internal/hsc/edit.go`).
- `RedealEvent` / `redealMerged` (`internal/hsc/edit.go`,
  `redeal_merged.go`) for the dealing; `finalAfter`, `recoveryAfter`
  (`merge.go`), `FillFromRaces` (`fill.go`) and `freshEvent`
  (`reshape.go`) for the rounds.

#### Implementation plan

1. **Model** (`internal/hsc`): the two note lists, Remove Race for
   scratched boats, and Re-deal Event's missing rounds, with
   tests (an event whose Final was removed; heats split by hand; a
   Petite Final missing beside its Final; semis from four heats;
   refused semis).
   *Built (2027-01-02, PoC branch):* `internal/hsc/rounds.go`. Re-deal
   Event saves the placement first and puts it back when any step fails,
   so a refused semi-final leaves the draft as it was.
2. **Screens** (`internal/regatta`): the two chips, their help, the
   Re-deal Event help's new line, and clearing SCR calling `Unscratched`.
   *Built (2027-01-02, PoC branch):* the **Empty Races** and **Missing
   Rounds** chips sit after Small Races; the Remove... and Re-deal
   Event... help say what they now do; clearing a crew's Scratched tick
   calls `Unscratched`. A refused semi-final shows the model's message, as
   the other edit refusals do.

No blockers: it can start now, as two PRs against `poc/heat-sheet-creator`.

### Hot Docks window (plan, 2027-01-02)

A small window listing every pair of races that share a rower, coxswain
or hull, and how far apart they start. It is for an HSC who used a race
order layout and now moves a few races by hand: with the window open
beside the draft, they can see which races are tied to the one they are
moving, and how much room each link has, before the Hot Dock chip fires.

#### Decisions (author, 2027-01-02)

1. **Every link is listed, with a close filter.** Tightest first; a tick
   box, on by default, keeps it to pairs under twice the hot dock time.
   Clearing it shows the rest.
2. **Hot docks and shared hulls only.** Recovery between rounds is not in
   this window; its chip is unchanged.
3. **No safe-move analysis.** Where a race can safely go is the HSC's
   call. The window shows the links and their gaps; it doesn't work out
   or suggest positions, and Move To is unchanged.

#### What changes

1. **All links, not only the close ones.** The hot dock finder
   (`Options.hotDocks`, `internal/hsc/hotdock.go`) already finds every
   pair of races linked by a shared person (RC crew ids) or a hull
   (`Settings.Hulls`), then drops those at least the hot dock time apart.
   It keeps them instead, as `Draft.Links`, worked out each time the
   draft is made; `Notes.HotDocks` stays the close ones, so the chip,
   race notes and crew notes don't change.
2. **A Hot Docks... button** on the Draft tab opens a separate window,
   not a dialog, so the HSC keeps working in the main window with it
   open, like the results window. One at a time; it refreshes after
   every edit, and closes with the regatta (Switch Regatta...).
3. **One row per linked pair**, tightest first:
   `#12 W-1x Heat 1 - #18 W-2x Final · 45 min (40 needed)`, with the
   crews under it - event, lane, school and stroke - and whether a shared
   rower or cox, or only a shared hull, links them. A pair under the hot
   dock time is amber, as the chip is. Clicking a row selects its first
   race on the Draft tab.
4. **Names stay out.** RC's crew lists give participant ids only, and the
   app keeps no rower names, so a crew is named by lane, school and
   stroke, as on the sheet - not the shared rower.
5. **The hot dock time is never 0**: a blank field uses the 40-minute
   default (`HotDockMinutes`), so the filter always shows. (The plan had
   a 0 case; found while building that there isn't one.)

#### Existing code it builds on

- `Options.hotDocks` and `HotDock` (`internal/hsc/hotdock.go`).
- `hotDockText` / `crewHotDockText` / `raceName`
  (`internal/regatta/hsc_edit.go`) for the wording of a pair.
- The results window (`internal/regatta/results_window.go`) for a second
  window of the app; the Draft tab's selection (`draftRaceNum`,
  `scrollToRace`) for clicking a row.

#### Implementation plan

1. **Model** (`internal/hsc`): `hotDocks` split into every link and the
   close ones; `Draft.Links`; tests (a far pair listed but not noted; a
   person and a hull on one pair; scratched boats not counted).
   *Built (2027-01-02, PoC branch):* `Options.links` finds every pair
   with its exact gap; `hotDocks` keeps those under the hot dock time
   (none when it is 0), and `allLinks` fills `Draft.Links`, for built and
   kept drafts alike.
2. **Screens** (`internal/regatta`): the button, the window, its filter
   and rows, refresh after edits and on Switch Regatta, help, and tests.
   *Built (2027-01-02, PoC branch):* `internal/regatta/hsc_hotdocks.go`.
   **Hot Docks...** sits under the Draft tab's ? button. The window
   refreshes whenever the draft preview does, and `freshHSC` closes it
   when another regatta opens. Each pair is a button - amber under the
   hot dock time - that selects its first race as Go to # does; its
   crews are listed under it as "#12 lane 3: Lakeside Crew, I. Surname
   (W-1x)".

No blockers: it can start now, as two PRs against `poc/heat-sheet-creator`.

## Fyne feasibility spike — draggable table UI

*Since 2026-12-23 this belongs to step 3 of the "Proof-of-concept plan"
(editing in the app): it decides whether drag-and-drop is added to the
click-based edits. It edits the app's draft, not an Excel sheet. The rest
of this section is the original spike design.*

*Started 2026-12-27 (author), in the real Draft tab rather than a
throwaway mock-up, since the click edits exist now; a no-go keeps the
click edits, not Excel. Part 1: drag a crew in By race onto any lane of
any race - a ghost with the school follows the pointer, the lane under it
is outlined, the list scrolls near its edges, and the drop is the same
`MoveBoat` as Move / Swap. Part 2, dragging races, only if part 1 is a go.
Judged by the author on macOS (trackpad) and Windows (mouse): natural
feel, no click / drag mix-ups, controllable scrolling over Al Urquia's 74
races.*

*Part 1 is a go (author, 2026-12-27, tried on Windows) and is kept as a
feature: the ? help's "A crew" section and the edit bar's hint mention it,
and **Esc** cancels a drag. Next, part 2: dragging a race card's heading
into the gap between two cards to move the race (Shift for its whole
round, if Fyne reports the key reliably), with the same warning as Move
To… and the same auto-scroll. An Unplaced strip to drag crews from waits
for re-sync (step 4).*

*Part 2 started 2026-12-27: drag a race card's heading into the gap
between two cards (over a card's top half, before it; its bottom half,
after it; a break strip, after the break). With **Shift** held the drag
takes the event's whole round. The gap is marked with a bar, and the
dragged tile names what moves and warns, like Move To…, when a round
would race before the one feeding it. A click on the heading still
chooses the race; Esc cancels; the drop is `MoveRaces`.*

*The chosen event is marked by a box, not a left stripe (author,
2026-12-27): each run of its adjacent races shares one outline, with
break strips inside the run included, and a race of the event elsewhere
in the day gets its own box. Light on the dark theme, the accent on the
light theme; the chosen crew keeps the yellow.*

*Reorders renumber rounds (author, 2026-12-27). The earlier rule, that a
round's number stays as picked, gives way for moves. After any reorder
(drag, Move To…, the arrows), an event's numbered rounds ("Heat N", "Semi
Final N", "Flight N") that are out of running order get the round's own
numbers back in race order, so Heats 1 and 3 stay 1 and 3. Every
placeholder naming a renumbered race is rewritten to follow it, and the
edit bar says what was renumbered until the next edit. Labels like
"Heat 1A" or "Exhibition Race" are never touched, and Relabel… still sets
any label by hand.*

*The Draft tab looks like the heat sheet (author, 2026-12-27), so viewers
don't have to translate between the draft and the paper.*

- Each race card is the sheet's row: a **#**, **Time**, **Race** block
  (class / round / advance rule, level with the lanes' school / info /
  rower), then the six lanes, under the sheet's headings.
- The race block is light grey with dark text in both themes, the old
  heading band's look, and it is the race's click and drag handle.
- "N boats" is gone.
- By race has no events list on the left; clicking a race chooses its
  event. (By event was later removed - see below.)
- The advance rule is cut short in the narrow Race column, so the edit bar
  shows the chosen race in full ("#14 09:31 W-2x Heat 2 - Top 3 to Final
  (#61)").
- The HSC window opens at least 1280 px wide, which fits a 1440-wide
  laptop.
- On a 75-race draft the list redraws in about 0.47 s (was 0.36) and
  scrolls at about 9 ms a step (was 4), in the test renderer.

*One view, filtered at the headings (author, 2026-12-27).* By event is
gone: the running list is the Draft tab, and filters do what By event did.
They sit in a row just above the headings, each over the column it works
on.

- **Go to #** sits over the # and Time columns. Going to a race the
  filters hide clears them.
- **Race ▾** sits over the Race column. It opens a menu built from the
  draft's own classes: **All races**, then a submenu for each boat size
  the regatta races. Each submenu offers **All 1x** (every level and
  gender, for finding races to merge), then **Women's 1x** / **Men's 1x**
  when the size has both, then each class. Choosing a class shows that
  event's heats, semis and finals together in running order, which is what
  By event showed. A merged race matches any of its classes.
- **The crew search** sits over the lanes. It keeps only the races with a
  crew whose school or stroke has every word typed, for example one
  school's races for its coach, the way the Entries tab's Find works. It
  combines with the Race filter.
- The All boats and All / Women / Men dropdowns at the top are gone, and
  so is the saved view preference.
- An active filter is coloured: the Race button turns amber and the crew
  search gets an amber outline, so the HSC can see the list is narrowed.
- The crews the search finds are drawn in the same amber - school, info
  and stroke - so they stand out among a race's six lanes.
- The Entries tab's Find does the same (author, 2026-12-27): its box is
  outlined in amber while it searches, and in each match the class,
  school or stroke holding a searched word is drawn in amber.
- The crew search waits for a quarter-second pause in typing, and a
  refill redraws the list once. Fyne's Select, ScrollTo and Refresh each
  redraw every card on screen, and the first version did all of them on
  every keystroke (about 195 ms a letter on a 75-race draft in the test
  renderer, enough for a pinwheel on Windows). It is now about 54 ms per
  pause.

*Race pickers open on the chosen race (author, 2026-12-27).* Fyne's
dropdown always opens its list at race 1, so on a big regatta the race
you want - next to race 60, say - was a long scroll away. Move To…, Merge
Into…, Move / Swap… and Set Placeholder… now use a small picker of our
own that opens with the current choice in the middle of the list,
highlighted. Move To… starts on where the races are now.

*The edit bar is two tagged rows (author, 2026-12-27).* The text lines
repeated the race number three times and the school once more, all of it
already shown by the outlined card and cell.

- **RACE #60** leads the race row: ↑ ↓, Move To…, Add After…, Relabel…,
  Merge Into…, Remove…, then past a divider the edits reaching its event
  or other races, Re-deal Event… and Fill From Heats…. The row ends with
  the race's advance rule, which the card's narrow Race column cuts
  short.
- **CREW Lane 3** leads the crew row. A crew's lane offers Move / Swap…,
  Unplace, Exhibition and Scratched; an empty lane (**CREW Lane 3
  (empty)**) offers Place… and Set Placeholder… instead, so nothing that
  doesn't apply sits greyed out.
- With nothing chosen, each tag is followed by a hint: click a race's grey
  block, or click or drag a crew.
- Buttons drop the word their row already says: Add Race After… is **Add
  After…**, Remove Race… is **Remove…**. The help's sections are **Race**
  and **Crew**.

*Adding a race for another event (author, 2026-12-27).* Found splitting
an 8+ straight final into heats from a 4x race:

- The Round list hid Final because the 8+ still had its built straight
  final labelled Final. Final and Petite Final are now always offered, and
  repeating one warns "W-8+ already has Final (#14) - relabel #14 (say
  Heat 1) if it's now a heat." It warns, never blocks, as the HSC may add
  the Final before relabelling the old one.
- Add After… has a **Place** choice when the class picked is another one
  that already races: after that class's last race (the default), or
  after the chosen race. A new 8+ Final no longer lands among the 4x.
- A Final or Petite Final added to an event with heats or semi-finals is
  empty; the edit bar says "Next: Fill From Heats… on #N".
- The edit dialogs grow to fit a warning or a choice that appears while
  they are open.

**Runs separately from HSC itself.** The in-app-authoring
UI option only makes sense if Fyne can actually deliver a usable
table/grid layout with cell-level drag-and-drop (moving an entry from
one lane/race cell to another) at the scale of a real regatta (dozens of
races, six lanes each). Nobody has tried this in Fyne on this project
yet, and finding out mid-build would stall HSC's own implementation on
an open-ended UI-toolkit question — exactly what the author wants to
avoid.

- **What it is:** a small, disposable command, e.g.
  `cmd/hscuimockup/main.go` — its own `main` package, not part of
  `internal/regatta` or any persona, no RC calls, no `regattaData`, no
  persistence. Synthetic/hard-coded rows only. Its only job is layout and
  interaction iteration.
- **A concrete starting point exists**: `fyne.Draggable`
  (`fyne.io/fyne/v2`) —
  `type Draggable interface { Dragged(*DragEvent); DragEnd() }`. Any
  `fyne.CanvasObject` implementing it receives drag callbacks from the
  canvas directly; this is Fyne's own general-purpose mechanism for "an
  item the user drags across the screen," not something the spike has to
  invent from raw mouse events. `widget.Table` itself does not implement
  `Draggable` and has no built-in drag support, so the spike's real
  question is **not** "can Fyne do drag-and-drop at all" (it can, via
  this interface) but "does a `Draggable`-based custom cell widget,
  dropped into a table/grid layout, add up to a usable heat-sheet
  editor" — a layout and interaction-design question, not a raw-capability
  one.
- **What it needs to answer:**
  - Whether a custom cell widget (a small `fyne.CanvasObject`
    implementing `Draggable`, positioned inside a grid/table container)
    gives clean drag-and-drop between lane/race cells, including drop
    targeting (which cell is a valid drop, and how that's signaled) —
    `Draggable` only reports movement and drag-end, so *drop-target
    detection and the actual data swap* are on the spike to design, not
    something Fyne hands over for free.
  - Is the interaction usable by a non-technical operator during a live
    coaches' meeting (clear drag affordance, sane drop targets, no
    accidental drags)?
  - Does it hold up at realistic scale (a few dozen races × six lanes)
    without becoming sluggish or visually cluttered?
  - What's the resulting layout primitive — `widget.Table` hosting
    `Draggable` cells, a hand-rolled grid `fyne.Container`, or something
    else — since that choice shapes how much of HSC's later
    authoring-UI work is "use an existing widget" vs. "build one."
  - Whether the same layout primitive can also carry a race's round
    type + number (see "Progressions" below) and expose creating a
    placeholder race for a not-yet-run Semi-Final/Final slot — a
    lane-drag test alone under-scopes what this UI actually needs to
    do.
- **Explicitly out of scope for the spike:** RegattaCentral data, the
  schedule model, persistence, anything resembling the real HSC
  persona. It is a layout/interaction test only, thrown away or kept
  purely as a reference sketch once the question is answered — not
  grown into HSC's real UI in place.
- **Outcome, either way:**
  - **Go** — Fyne can do it well enough: HSC's in-app-authoring UI work
    can start against a validated approach, informed by whichever
    layout primitive the spike landed on.
  - **No-go** — Fyne can't do it well, or not without disproportionate
    custom-widget work: HSC defaults to the Excel-generate-and-reconcile
    path (see "Decisions made" above) without further UI R&D, and this
    doc's "editing UI" decision updates from "decided by a spike" to
    "resolved: Excel-generate-and-reconcile."
- **Dependencies:** none. The spike touches no RC client, no persona
  registry, no `regattaData`, nothing HSC v1's own data/index layer
  depends on — it can run in parallel with, before, or fully
  independently of that work. Since 2026-12-22 it runs after the
  proof-of-concept steps 1–3, not first. Being new source code, it still
  follows the project's own docs-vs-source workflow — its own branch,
  not a direct commit.

## Progressions — heats to semis and finals (HSC v3, deferred)

**Reference:**
[reference/Progressions.pdf](../reference/Progressions.pdf) (VASRA,
"Standard Progression (Lane Assignment) From Heats to Finals"). Captured
here as a real, concrete requirement; **not** designed in detail or
scheduled in this pass — see the staging decision above. This addresses
the original spec's "the HSC will need to continuously update the Heat
Sheet, even on the day of the Regatta" bullet in a way v1 alone cannot:
v1 is entirely pre-regatta (roster/entries, deadline, finalize); a heat's
actual finish order isn't known until the regatta is under way, so
computing what it feeds into is necessarily a separate, later capability
that reads live `finish.json`.

- **What the reference document establishes:** a deterministic,
  field-size-driven structure — 7–12 entries run 2 heats straight to a
  Final (+ Petite Final for the non-advancers); 13–18 entries run 3
  heats to a Final; 19–24 entries run 4 heats into 2 Semi-Finals, whose
  top 3 finishers advance to the Final (6 boats) and next 3 to the
  Petite Final (6 boats) — boats that reach a Final/Petite Final race 3
  times total. Each transition has a **named seeding pattern**
  (`MiddleOutLow`, `MiddleOutHigh`, `MiddleOutLowAlternatingReverse`)
  mapping "Nth place in Heat X" to a specific lane in the next race, per
  two fixed rules: top finishers go to the inner lanes, and no boat is
  placed adjacent to a boat that was in its own previous heat. The
  Petite Final is explicitly flagged in the source as "only applicable
  during VSRC Regatta" — progression rules may vary by hosting
  organization, so this is not necessarily one universal, hardcoded
  table for every regatta this app serves.
- **What v3 would need to do, at a high level:** watch the primary
  team's `finish.json` for a heat's `RaceResult.Approved` flip, identify
  which later race(s) that heat feeds (a relationship the schedule model
  does not capture today — see below), apply the field-size-appropriate
  named pattern to compute that later race's lane assignments, and
  propose the result through the origin-apply flow (per the write-mechanism
  decision above) rather than writing it directly.
- **What this surfaces as new, unresolved design work** (left for v3's
  own design pass, not resolved here):
  - **A label already exists, but it's the wrong shape.**
    `reader.RaceData.FlightInfo` / `store.ScheduleRace.FlightInfo` is
    already a free-text field carrying exactly this kind of round label
    today — real Excel-sourced values include `"Heat 1"`, `"Semi-Final"`,
    `"Final"` (`internal/reader/regattaData_test.go`). So the gap isn't
    "no field exists"; it's that `FlightInfo` is an unstructured display
    string (good enough for a race title, e.g. `RaceData.RaceTitle()`),
    not a machine-readable **(round type, number)** pair — the author's
    own framing, "each race may be labeled as Heat/Flight with a
    numerical number" — nor does it capture *which later race a given
    race feeds into*. `store.ScheduleRace` needs new, structured
    progression metadata (round type + number, plus a feeds-into link)
    alongside, or replacing, the display-only `FlightInfo` string. It
    isn't obviously the same shape as the RC-id fields v1 adds (a
    progression link is a relationship between two *local* races, not an
    RC identifier).
  - **Placeholder races.** *(Since 2026-12-23 the first draft creates
    these, and prints each heat's advance rule: see step 1 of the
    "Proof-of-concept plan". v3 keeps filling their lanes from results.)*
    Per the author, HSC also needs to
    *pre-create* races for the Semi-Final/Final/Petite-Final slots a
    given entry count implies — empty of lane assignments (those aren't
    known until the feeding heat(s) finish), but real, numbered,
    Heat/Flight-labeled races that exist in the schedule from the start,
    so the full race list is complete before the regatta begins (timers
    and the RD tree need to know a "Final" race number exists even
    before any heat has run). v1 (or whichever increment authors the
    initial Heat Sheet) creates these placeholders from the progression
    table at entry-count time; v3 later fills in their lanes as the
    feeding heats complete, through the same propose/apply mechanism.
  - **This is a hard requirement for both branches of the still-open
    editing-UI decision, not just the in-app path.** Whichever wins —
    Fyne in-app authoring or Excel-generate-and-reconcile — needs to
    let the operator see/set a race's round type + number and its
    placeholder children, and (for the Excel path specifically) v2's
    "post back to RC" step needs to carry that same structure across,
    not just lane draws. Worth folding into the Fyne feasibility spike's
    own scope once it starts (a draggable cell is not the only UI
    surface a heat sheet needs).
  - Which seeding pattern applies is a function of entry count *per
    event*, not global — the same regatta can have some events at 2
    Heats→Final and others at 4 Heats→2 Semis, simultaneously.
  - Whether the Petite-Final-is-organization-specific caveat means the
    pattern table itself needs to be configurable, not hardcoded from
    this one reference document.

## Does / Does not / Entry / Constraint

### HSC v1 (read-only; buildable now)

- **Does:**
  - Pull a regatta's roster, events, and entries from RegattaCentral
    given an RC regatta id, using the already-built read-only
    `internal/regattacentral` client methods (`Bulk`, `Events`,
    `EventEntries`, `EventLanes`, `Organizations`,
    `SearchOrganizations`, `SearchParticipants` — all Phase A, all GET,
    all unaffected by the write-path investigation's open questions).
  - Maintain a **local working copy** of that data, converging toward
    `store.Schedule` shape, with the pulled RC event/entry ids carried
    as new fields directly on `store.ScheduleRace` /
    `store.ScheduleEntry`.
  - **Diff, not auto-apply**: re-pulling RC (operator-triggered, not a
    background poll — the spec describes this as something the HSC
    operator does deliberately in the run-up to the regatta, not
    continuous sync) compares the new snapshot against the heat sheet as
    the RD has since edited it (see "Proof-of-concept plan", step 3), by
    RC id, and surfaces what changed (an entry moved boat class,
    a participant changed, a new registration appeared) for the operator
    to review — never applies silently.
  - **Participant/waiver filtering** — filter the pulled roster by
    participant name, organization, and waiver-signed status, so the HSC
    operator can track down anyone who hasn't signed.
  - **Deadline / finalize workflow**: before the entry deadline, the
    working copy re-syncs against RC on operator request. **Finalize**
    locks the working copy — after this point, nothing further arrives
    from RC automatically (see the fully-manual decision above). The
    day-before coaches'-meeting requests (move a lane, mark SCR, mark
    Exhibition) are then manual edits the HSC operator applies directly
    to the finalized copy, with explicit decorators for Exhibition/SCR
    status on an entry.
  - **Produce a Heat Sheet artifact** from the finalized working copy —
    a `store.Schedule`-shaped file for the RD to apply as a `heatsheet`
    origin, or a generated `.xlsx` for the RD to import through the
    existing Excel path, depending on which editing UI is eventually
    chosen (left open, above). Either way the contract is the same: an
    artifact the RD applies through machinery that already exists, not a
    direct write to `regattaSchedule.json`.
- **Does not (v1):** Write `regattaData/director/regattaSchedule.json`
  directly — the RD remains the sole writer. Push anything to RC — no
  write calls at all in v1. Auto-apply a re-pulled RC change without
  operator review. Poll RC automatically, before or after finalize —
  every RC pull in v1 is operator-initiated.
- **Entry:** New persona picker entry — own `persona.Role`,
  `Definition`, challenge code (Executive team, Admin UI, per the
  author's spec).
- **Constraint:** Every RC call follows the same non-disruption posture
  [regattacentral-integration.md](../regattacentral-integration.md)
  already establishes project-wide — its own goroutine and `context`,
  `fyne.Do` for UI updates, best-effort with a `WARN` line plus a
  non-blocking notice on failure, never a modal, never on a click path.

### HSC v2 (write-back; gated on the investigation)

- **Does:** Push the finalized Heat Sheet's races and lane draws to RC,
  once [heatsheet-rc-pivot-investigation.md](../heatsheet-rc-pivot-investigation.md)
  resolves the actual write-path shape (its current design pass is
  working through nested `events[]→races[]→lanes[]` payloads and
  dedicated race/lane creation endpoints — not settled yet). Reuses the
  same RC id fields v1 already carries on the schedule model. A later
  coaches'-meeting-era manual edit can optionally be re-pushed too, on
  request.
- **Does not:** Push automatically. A live write to a real, public RC
  record is a deliberate, reviewed, operator-confirmed action every
  time — the same posture REP and SOM already take (approve/review
  before anything leaves the machine), not a background sync.

## Existing-code reuse analysis

- **Phase A's read-only client** (`internal/regattacentral`: `Bulk`,
  `Events`, `EventEntries`, `EventLanes`, `Organizations`,
  `SearchOrganizations`, `SearchParticipants`) — v1's entire RC-pull
  layer. Nothing new to build here; these already exist and are
  unaffected by the write-path investigation's open questions.
- **`internal/secretstore` + `personacfg`'s RegattaCentral config
  group** — the credential/config wiring Phase A already built, reused
  as-is; no new secrets model for HSC.
- **`store.Schedule` / `store.ScheduleRace` / `store.ScheduleEntry`**
  (`internal/persona/store/schedule.go`) — the shape HSC's working copy
  converges toward. Per the author's decision, these two types gain new
  RC-id fields directly — the concrete resolution of
  [regattacentral-integration.md](../regattacentral-integration.md)'s
  own open item.
- **`FlightInfo`** (`reader.RaceData.FlightInfo` /
  `store.ScheduleRace.FlightInfo`, sourced from `RawData.getFlightInfo()`
  in `internal/reader/regattaData.go`) — already carries free-text round
  labels (`"Heat 1"`, `"Semi-Final"`, `"Final"`) today, and already flows
  into `RaceData.RaceTitle()`. The right starting point for v3's
  structured round-type + number field, not a green field — whether that
  means replacing `FlightInfo` with a structured type or adding a
  parallel field alongside it (keeping `FlightInfo` as the derived
  display string) is v3's own design question.
- **`reader.NewRegattaData` / `regattaDataFromSchedule`**
  (`internal/regatta/schedule.go`) — the single entry point Phase C
  already identifies for turning a HSC-produced schedule into the
  in-memory `RegattaData` the app renders from. Reused as-is, once a
  `heatsheet` origin is actually wired into the RD's loader — not new
  work HSC introduces.
- **`pollOrigin` / `applyPendingOrigin` / `pendingOrigin` /
  `dismissedContentHash`** (`internal/regatta/origin.go`) — the RD's
  existing detect → load → compare → Apply/Dismiss flow, already reused
  verbatim for the Excel origin's reload story and already flagged by
  Phase C as reusable for a heatsheet origin too. This is exactly the
  seam that lets HSC hand off a new schedule without ever writing
  `regattaSchedule.json` itself.
- **`store.Schedule.ContentHash()`** — usable as-is for HSC's own
  re-pull diffing, the same fingerprinting pattern the RD's
  origin-refresh detector already uses.
- **Non-disruption rules** — already codified project-wide in
  [regattacentral-integration.md](../regattacentral-integration.md)
  ("Non-disruption rules (first outbound HTTP)"): own goroutine/context,
  `fyne.Do`, `WARN` + notice, retry/backoff, never blocks a click. HSC's
  RC-pull work reuses this posture directly — no new discipline to
  invent.
- **New `persona.Role` + `Session.WritePath()` gap** — the same registry
  shape (and the same read-only-persona `WritePath()` gap) Awards,
  Developer, and Streamer already hit — see those docs' own reuse
  analyses. HSC becomes a fourth Executive-team standalone persona
  landing in the same spot; worth sequencing the registry change
  alongside theirs rather than four near-identical small PRs.
- **Confirm-before-action precedent** — SOM's "operator sees and can
  edit before anything goes out" posture and REP's `Approved` gating are
  the direct precedent for v2's "never auto-push" requirement.

## High-level implementation plan

**Step 0, before v1: the proof-of-concept plan** (see above) — the RC
draft, the draft file, editing in the app and re-sync (revised
2026-12-23; the Fyne spike now informs the editing step). v1's steps below are built on whichever workflow those
prototypes prove.

**v1:**

1. **RC-pull layer**: wrap the existing `Bulk`/`Events`/`EventEntries`/
   `EventLanes` calls into a single "load roster for RC regatta ID"
   action, off the click path, best-effort.
2. **Local working-copy model**: add RC-id fields to
   `store.ScheduleRace`/`store.ScheduleEntry`; a persisted HSC-owned
   file, distinct from `regattaSchedule.json`.
3. **Diff/index**: compare a re-pull against the last-indexed copy by RC
   id; surface changes for operator review.
4. **Participant/waiver filter UI.**
5. **Deadline/finalize state machine** plus the manual post-finalize
   edit UI (lane move, SCR, Exhibition decorators).
6. **Heat Sheet artifact output** — exact shape (in-app schedule vs.
   generated Excel) resolved alongside the still-open UI decision; the
   contract itself ("something the RD applies through the existing
   origin-apply flow") holds either way.
7. **Registry**: new `Role`/`Definition`/picker entry.
8. **Docs** (once v1 ships): add HSC's section to
   `docs/features/personas/README.md`; update `docs/features/TODO.md`
   to reflect v1 done / v2 still pending; keep this file until v2 also
   ships, then delete per the standard workflow.

**v2** (once the investigation concludes): a push-back action reusing
whatever `internal/regattacentral` write client that investigation lands
on, gated behind an explicit operator confirm.

## Dependencies and sequencing

- **The proof-of-concept plan has no dependencies** and is the first
  step: it needs only RC downloads already captured with `rcprobe` and
  the HSC's `schools.json`. The Fyne spike is now its last step, run only
  if the Excel workflow falls short.
- **v1: no hard blocker.** Uses only already-built, already-working
  Phase A read methods — GET calls, not the write path the investigation
  is still debugging.
- **v2: hard-gated** on
  [heatsheet-rc-pivot-investigation.md](../heatsheet-rc-pivot-investigation.md)
  concluding — the same gate [publish-destinations.md](../../publish-destinations.md)'s
  RegattaCentral destination and
  [operational-state.md](../operational-state.md)'s schedule-ingest axis
  already carry. All three converge on the same underlying
  `internal/regattacentral` write client once that investigation
  resolves — worth building it once and sharing it, not three times.
- **v3 (progressions): no dependency on the RC investigation** — unlike
  v2, it never calls RegattaCentral; it reads local `finish.json` and
  proposes a local schedule update. Its real blocker is design work, not
  an external gate: the round/progression metadata question flagged
  above needs its own pass before implementation starts, and it can be
  sequenced independently of v1/v2 (before, after, or between them).
- **Does not block** Developer, Results Publisher, SOM, or
  Streamer — none of their own scope depends on HSC landing first;
  `internal/publish`, the schedule model, and `finish.json` are already
  origin-agnostic (every one of those personas/features reads the same
  `regattaSchedule.json` regardless of whether an `excel` or future
  `heatsheet` origin produced it).
- **Does shape scope, not sequencing**, for those docs' own later,
  RC-dependent slices: the PFT's RegattaCentral publish destination
  ([publish-destinations.md](../../publish-destinations.md)) and `operational-state.md`'s ingest-source axis should
  keep HSC's RC-id-on-schedule-model decision in view when their own
  turn comes, so nobody re-invents a second, different indexing scheme
  for the same RC ids.

**No architectural blocker for HSC v1, and the proof-of-concept steps can
start now.** HSC v2 still waits on the RC write-path investigation.
