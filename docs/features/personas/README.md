# Personas

High-level requirements for multi-persona operation of Regatta Clock.

**Related docs in this directory**

- [persona-plan.md](persona-plan.md) — implementation plan
- [operational-state.md](operational-state.md) — the RD's regatta-creation-time choice of schedule-ingest source and results-publish destination, plus social platform selection
- [future-result-driven-persona.md](future-result-driven-persona.md) — assessment: content-publishing personas downstream of results
- [shared-storage-options.md](shared-storage-options.md) — SMB / spare-PC vs cloud sync (open item: the local write-ahead journal is still unbuilt)
- [persona-config-file.md](persona-config-file.md) — optional deployment JSON: host→persona assignment and challenge-code overrides
- [sidecar-personas.md](sidecar-personas.md) — publishing sub-tasks attached to a lead persona (social post, register results); Lead / Standalone / Sidecar classification
- [regattacentral-integration.md](regattacentral-integration.md) — the RegattaCentral v4 API client (`internal/regattacentral`), `internal/secretstore`, and how read (roster) and write (results) plug into existing seams
- [heatsheet-rc-pivot-investigation.md](heatsheet-rc-pivot-investigation.md) — testing the RegattaCentral pivot against one real, completed regatta before it becomes a feature

**[closed/](closed/)** — decision/investigation docs whose central question is fully resolved and built, kept as historical record rather than live planning guidance. See [closed/README.md](closed/README.md) for what's there and why each one closed.

## Goal

Several operators share one `regattaData` directory. Each operator acts as one **persona** on one **team**, with clear privileges over what they may read, write, and see in the UI. Personas are defined in source so new ones can be added later without redesigning the model.

## Timer priority (implementers)

**Collecting times from button clicks is the highest-priority work for Start Timer and Finish Timer personas.** Start Time, Start, Lap, Stop, and related timing controls must respond immediately. The wall-clock capture for a click must not wait on disk I/O, cloud sync, network NTP, log flushes, schedule diffs, or other background work.

Background routines that are not the running race clock (or the direct recording of a timing click) — for example shared-folder watchers, schedule updates, logging, and time-offset measurement — must be designed so they **never block** that primary path. Prefer async queues, best-effort I/O, and deferred UI refresh (`fyne.Do`) over doing heavy work on the click handler. If a background task fails, timing collection continues; the failure is reported without stalling the operator.

## Teams

| Team | Code | Who |
|------|------|-----|
| Executive | `executive` | Regatta Director, Awards, Streamer (and future non-timing officials — e.g. the result-publishing personas assessed in [future-result-driven-persona.md](future-result-driven-persona.md)) |
| Primary | `primary` | Primary Start Timer + Primary Finish Timer |
| Secondary | `secondary` | Secondary Start Timer + Secondary Finish Timer |

Primary and secondary are independent ST/FT pairings for the same regatta. Timing data is keyed by team.

## Personas

| Persona | ID | Team | Challenge (example) |
|---------|----|------|---------------------|
| Regatta Director | `rd` | Executive | `rc-rd` |
| Awards | `awd` | Executive | `rc-awd` |
| Streamer | `stm` | Executive | `rc-stm` |
| Primary Start Timer | `pst` | Primary | `rc-pst` |
| Secondary Start Timer | `sst` | Secondary | `rc-sst` |
| Primary Finish Timer | `pft` | Primary | `rc-pft` |
| Secondary Finish Timer | `sft` | Secondary | `rc-sft` |

### Regatta Director (RD)

- **Does:** Load / refresh schedule from an **origin** (Excel today; future web API) into `regattaSchedule.json` **only when normalized schedule content actually changes**; establish `regattaData`, keeping what the Heat Sheet says about each race and lane (advancement rule, seeds, exhibition boats, rowers' names) as printed, with a count of each in the import confirmation ([heat-sheet-metadata.md](../heat-sheet-metadata.md)); notice origin fingerprint changes, ignore no-op workbook saves; Apply meaningful updates on confirmation; view live progress; read the **primary team's** `start.json` + `finish.json` for the progress tree; open a read-only **View Results** window for any race whose primary-team result is approved (`store.HasOfficialResult`; a cancelled race has none), showing the exact OOF/Place/Split/Time/School/Info grid the Referee Approval window showed — shared with Awards below, see [race-state-machine.md](closed/race-state-machine.md#whats-next-for-not-yet-built-personas).
- **Does not:** Time races; write start times or finish results; silently overwrite the schedule without confirmation while racing is underway.
- **Entry:** A persona on the one startup picker, gated by the `rc-rd` challenge — choosing it opens the Set Regatta Directory / Load Excel File view and never auto-restores. A separate "resume as director" shortcut appears when the last run was the director and reopens that regatta directly. The **Load Regatta Data** menu returns to the same setup view, so the RD can switch regattas without restarting. Excel import confirms the parsed metadata before writing the schedule. **Pushing a Heat Sheet edit:** save the workbook. Within about 10 s a banner over the race tree summarises what changed (races changed, with scratch/restore, lane/class and time counts, plus races added or removed). Its **Apply** writes the change to `regattaData` for every timer; **Dismiss** ignores that change. **Reload Heat Sheet** in the menu does the same on demand. While Excel holds the workbook open (Windows, OneDrive, a shared folder), a separate banner says so, and the change is picked up once it is closed.
- **Constraint:** Timers consume only `regattaSchedule.json`, never the origin. That keeps a future Excel → API pivot inside the RD/reader layer.

### Awards (AWD)

- **Does:** Emulate the RD's read-only, primary-team progress tree (race
  number, restarts, start time, winning time, approval status); open the
  same **View Results** window the RD's row does, for transcribing
  1st/2nd/3rd at the awards table without touching a timing clock.
- **Does not:** Time races; write schedule, start-time, or finish data;
  approve a race; read or reconcile secondary-team data (inherits the RD
  tree's primary-team-only scoping).
- **Entry:** A persona in the **Admins** tab alongside the Regatta
  Director, gated by the `rc-awd` challenge — picks an existing
  `regattaData` folder the same way a timer persona does (it never
  originates or imports a schedule, so it has no director-style setup
  flow).
- **Constraint:** Reads only `regattaSchedule.json` plus the **primary
  team's** `start.json`/`finish.json` — the same data and the same
  primary-only invariant the RD tree already enforces. Awards has no
  write path at all (`Session.WritePath()` returns `""` for it) and never
  calls a `store.Save*` function.

### Streamer (STM)

- **Does:** Run on the machine that also runs OBS for the live stream,
  and feed it **overlays** that OBS captures with Window Capture, one
  per kind of broadcast scene: the **Race Overlay**, the **Results
  Overlay**, the **Intermission Overlay** and the **Title Overlay**
  ([streamer-overlays.md](streamer-overlays.md); OBS set-up in
  [streamer-obs-setup.md](streamer-obs-setup.md)). The
  race tree is the RD's read-only, primary-team progress tree, opened
  wide enough for its columns, with two buttons per race:
  **Show / Clear Race** puts the race's clock and lanes on the Race
  Overlay (any race with boats that is still to
  finish - Pending Start, Stopped or On the Water, `store.NotFinished`,
  so a race that is Pending Approval, Official or Cancelled cannot be put
  on the stream; the race already on air keeps **Clear Race** whatever
  its state; the clock and lanes never show different races), and **Show / Clear Results** puts it on the Results
  Overlay (an approved result, `store.HasOfficialResult`). The button for
  the race an overlay shows is highlighted.
  - **Overlays:** each is a broadcast scene's whole layout on one window
    the shape of the 1920×1080 OBS canvas, painted on-air key green, all
    inside the broadcast **graphics-safe** area (5 % in from each edge).
    Its parts have spots and text sizes on the 1920×1080 canvas, drawn
    scaled to the window: 1:1 in screen pixels when the race tree's
    monitor has room, otherwise the largest 16:9 that fits (all at one
    scale). In OBS each is one Window Capture with **Fit to
    screen**. They open with the session, behind the race tree, and stay
    open: their close buttons do nothing, so OBS never loses one.
    - **Race Overlay** (the race scenes): the clock top right, the lanes
      bottom left, the title bar bottom centre.
    - **Results Overlay** (a results scene): one race's results table,
      centred near the top, and the title bar.
    - **Intermission Overlay** (the break scenes): the results
      slideshow, centred near the top; the **break message** below it,
      `Weather Delay - Resuming at 13:37`; the **time of day**,
      `13:37:05`, this machine's NTP-corrected local time (24-hour); and
      the title bar.
    - **Title Overlay** (the regatta title scene): the **title page**,
      the title's parts one per line, centred - organiser, regatta,
      date. It has no title bar.
  - **Broadcast panel:** a collapsed strip at the top of the race tree,
    headed with the title bar as it reads
    (`Broadcast: VASRA - VSRC Day 2 Regatta - May 9th, 2026`), opening
    onto the words the stream shows that no timing file carries:
    - **Title:** **Organiser** (e.g. `VASRA`; empty until typed, then
      kept for every regatta), **Regatta** and **Date** (the Heat
      Sheet's name and date, `May 9th, 2026`, until typed; kept per
      regatta). A field left empty is left out.
    - **Intermission:** a reason (**Scheduled Break**, **Weather
      Delay**, or the STM's own words; Scheduled Break until changed) and
      an optional **Resuming at** time, 24-hour `13:37`. A time that is
      not one is flagged on the entry and left off the message; with no
      reason there is no message.
    - Every overlay follows as the STM types; there is no Apply. The
      values are kept in the app's preferences (per regatta by
      `store.RegattaKey`), so a restart keeps them; no regatta file is
      written.
    - **Show Clock**, a check box at the strip's right end, always in
      reach: unticked, the Race Overlay hides its running clock and
      winning-time line for every race until it is ticked again. The
      lanes and title bar stay, and the clock keeps running while
      hidden, so it comes back showing the right time. It is not saved:
      every session starts with the clock shown.
  - **Title bar:** the title's parts joined with ` - `,
    `VASRA - VSRC Day 2 Regatta - May 9th, 2026`, along the bottom of the
    Race, Results and Intermission overlays whatever is on air. A title
    too long for the safe width is drawn smaller to fit, as is a title
    page line or break message.
  - **Clock:** a live `MM:SS.m` elapsed time, in the finish
    timer's race-clock type, over a **Winning Time** line;
    the race title is on the lanes below. The STM
    puts the race up before it starts, while the crews are on the line:
    the clock waits at `00:00.0` until the ST's start arrives
    (`store.CanTrackWallClock`), then runs by itself. Elapsed time is
    NTP-corrected: this machine's `timesync.Ref()` against the start
    record's own `ClockRef`. The clock keeps running after the finish, so
    viewers can judge how far back each boat is, while the line under it
    shows `Winning Time 07:01.2` as soon as the FT's First Finish reaches
    `finish.json`: the time the FT pre-fills (`clock.WinningTimeFrom`,
    the same derivation), following a re-time, then the referee's winning
    time once official. It is blank before the first finish, for a
    cancelled race, when the start is too bad to derive from, or once
    the primary FT presses **Clear** to time the race again - Clear
    stamps `ClearedAt` on the run in `finish.json` (the run itself stays
    on disk), and the line comes back with the next First Finish. An
    official result keeps the referee's time through a Clear until a new
    result is approved. Its box is fixed, so the time never shifts.
  - **Titles:** the lanes, the results table and the slideshow
    title a race `#5 09:42 M-1x Heat 1`, the app's one race title
    (see [Race titles](#race-titles)).
  - **Info:** the lanes and the results table show the same
    Info as the published web results (`reader.EntryInfo`): the seed,
    then what tells the boat apart (`Qualifier`: another class than the
    race's, an A/B or other note, the rowers' names), without what is
    shown elsewhere or is the race's own (a scratch or exhibition word,
    the race's own class). Unrecognised text is kept as printed.
  - **Lanes:** laid out like the old lane-image PNGs: the
    race title in the same type as the lanes, indented four spaces past
    the lane numbers, a blank line, then
    `1  School (notes)` in lane order, listed from the top in a six-lane
    box (a race with fewer lanes leaves empty rows at the bottom), which
    sits just above the title bar. The
    brackets hold the lane's status (SCR, EXH) - the overlay has no
    place column - then its Info: `3  Madison (SCR)`, `2  Oakton (B)`,
    `4  Hylton (EXH · M-JR-1x · Smith)`; none for a boat with neither.
    Empty lanes are left out.
  - **Results:** laid out like the web results page, so a regatta
    audience sees one format: Place, Lane, School, Info, Split, Time,
    from `publish.BuildView` with the web page's row rules (finish order
    with EXH, then the other lanes with SCR), with the Info above. The
    table's type is drawn smaller, for the whole session, if the
    schedule's widest race would not fit the safe width.
  - **Results Slideshow:** for a lunch or weather break, on the
    Intermission Overlay. It has no control: it runs for the whole
    session, so the overlay is ready whenever OBS switches to a break
    scene. It cycles every race with an approved, not cancelled,
    primary-team result in schedule order, looping: each slide is laid
    out exactly like the Results Overlay's table and stays up 8 s, with a
    0.5 s blank between slides. The list is re-read at every slide, so a
    result approved during the day joins the cycle in schedule order and
    an un-approved one drops out; the first approved result goes up as
    soon as it is approved, and until then there is no slide. It builds
    one results grid and only changes its text, so a long day adds no
    objects.
  - **What a window shows is the STM's choice.** Only those buttons
    change which race a window shows. Switching to another race asks
    first, once for the clock and lanes together (Cancel leaves them as
    they were). Approval never stops the clock. Clear Race blanks the
    clock and lanes; the title bar stays. The chosen race's data
    stays live: the start arriving starts the clock, a corrected start
    moves it, a cleared start puts it back to `00:00.0` to wait again, a
    schedule change redraws the lanes, a revised approved result redraws
    the results.
  - **Holds:** if the chosen race's lanes or result go away (it leaves
    the schedule, or its result is un-approved) the window keeps what it
    last showed and a banner on the race tree says so, until the STM
    clears or switches that window.
- **Does not:** Write any file — no timing data, schedule or images
  (`Session.WritePath()` is `""`). Show a result before it is approved.
  Draw a dialog in an on-air window: every dialog is parented to the race
  tree, so nothing but the race goes out on the stream. Change an on-air
  window's title.
- **Entry:** **Streamer** on the picker's **Media** tab, gated by the
  `rc-stm` challenge. It picks an existing `regattaData` folder the same
  way Awards and the timers do. The overlays open blank (but for the
  broadcast's titles and break message and the time of day) at the top
  left of the race tree's
  monitor, behind the race tree, which stays in front with the
  keyboard; the STM may drag them elsewhere, such as a second monitor.
  On Linux the window manager places them. **Clear** blanks an overlay's
  race and leaves the rest. The overlays are only closed on Switch
  Persona or when the app quits.
- **Constraint:** OBS finds a window by its title, then its class and
  executable, and every window in the app shares a class and executable,
  so each overlay keeps one fixed, unique title
  (`Regatta Clock — Race Overlay`, `— Results Overlay`,
  `— Intermission Overlay`, `— Title Overlay`) and draws the race
  inside. An overlay's size
  is set when it opens and never changes. All of them use the same
  broadcast chroma-green background (`#00B140`) and white text whatever
  the OS theme, so one OBS Chroma Key filter (green preset) works for
  every window. On Windows, OBS cannot capture a minimized
  window: never minimize one. An overlay behind the race tree (or behind
  another overlay) needs OBS's **Windows 10 (1903 and up)** capture
  method, which captures a covered window. Only the clock's 100 ms tick
  (which repaints the time of day once a second), the slideshow's step
  every 8 s, and a redraw when a watched file changes run
  in the background, so STM does not compete with OBS for the CPU.

### Start Timer (ST)

- **Does:** Load race tree from RD schedule; record start time per race; clear (with confirm) and restore cleared times; write only that team’s start data.
- **Does not:** Open the race clock; see or use **Time Race**.
- **Sees:** Race list, own start times, Clear / Restore when applicable.

### Finish Timer (FT)

- **Does:** Load race tree from RD schedule; see ST start times (live updates); open **Time Race** (one Clock window per race), whose display runs race time from the ST's start once it is known, and **First Finish** (F2) marks the first boat; collect laps / OOF / winning time, including a rare **dead heat** (the Place button's **Dead Heat (tie with boat above)** shares the place, 2, 2, 4; the split is edited by hand); commit the result — the primary FT on Referee Approval, the secondary FT on Save and Close; reopen a race with prior results restored; when schedule changes under a timed race, review lane/school labels without losing results. **Primary FT only:** open a read-only **Compare Secondary** window showing the secondary team's committed result for the race (independent, non-blocking; enabled once the SFT commits a winning time; refreshes live).
- **Does not:** Record or clear start times; see **Start Time**; auto-rewrite `finish.json` when the RD publishes scratches or lane moves (attention + label refresh only); **write the secondary team's `finish.json`** — the primary FT reconciles by editing its **own** `finish.json`.
- **Sees:** Race list, ST start times, own progress (saved / approved), **Time Race**; conflict affordance when schedule diverges from a race already timed.
- **Primary FT:** no standalone Save — **Referee Approval** is the only commit (`Approved: true`) and it leaves the clock open so a correction can be re-approved. The **Close** button is disabled until the race is approved. A status line shows `Pending` → `Approved on <date> by <host>` (RFC 1123 local time).
- **Primary FT — Publish (results publishing):** a per-race **Publish** button beside **Time Race**. It is enabled once the race is approved or cancelled (`store.CanPublish`) and regenerates this regatta's public results in **every enabled destination** ([publish-destinations.md](../publish-destinations.md)). The button reads **Publish**, then **Published** once every destination matches the approved result, then **Re-publish** after the result changes or while any destination lags behind. **Publish** (once enabled) and **Re-publish** are highlighted, the two states where the PFT should click; Published is a plain button. **Published** stays clickable: a click rewrites every destination without changing that race's published revision. It also sends any pending correction for other already-published races, and repairs a file someone edited.
  - **Destinations:** chosen per regatta in **Publish Destinations…** (PFT menu, also on the Configuration screen). The options are:
    - the **Results workbook (Excel)**: `<Name> - <Date> Results.xlsx`, in the manual **Results** worksheet layout; this is the default;
    - **Web results (JSON)**: `results-<season>-<slug>.json`, read by the club's Google Sites results page;
    - **RegattaCentral**, shown as coming soon.

    Each destination is written independently, so one failing (for example a workbook left open in Excel) doesn't stop the others.
  - **Folders:** each destination's folder is confirmed per regatta at session start (declinable, one prompt at a time) or on the first Publish. The destinations and folders are recorded in the PFT's own `finish.json` (`Publish`). A new regatta never inherits the previous one's. This machine's last-used folder for each destination is only offered as the default.
  - **No results copy:** there is no second copy of results data. Each output is rendered from `finish.json` + the schedule, and records what was published, and for which regatta, in its own ledger: the workbook's hidden sheet, and the JSON's per-race `revision`.
  - **Refusals:** it will not overwrite a file it didn't write, one from another regatta, or a past-results archive file.
  - **School list (optional):** chosen in **Publish Destinations** and recorded in `finish.json`. The web results then name each school as the list does and add a renamed school's former name; the workbook and the app keep the Heat Sheet's names. Names not in the list publish as printed and are listed in the app's log ([format](../../examples/web-results/README.md#school-list-optional)).
  - **Cancel Race:** a button beside **Time Race** cancels a race that will not be raced, with a reason: **Weather**, **Water / course conditions**, or **Other** (a note required). It is recorded in `finish.json` (`RaceResult.Cancelled`), every race tree shows "Cancelled: Weather" as the race's state, and **Publish** then publishes it as cancelled with no Referee Approval: the web results' `races[].cancelled`, and a "Cancelled: Weather" line in the workbook. A cancelled race can't be timed. **Un-cancel** (after a confirmation) puts it back as it was, keeping any times recorded before the cancellation; the published cancellation stays until the race is approved and published again. Disabled for an approved race and while the race's clock is open.
  - **Race notes:** a **Note** button beside **Publish**, enabled once the race is approved, adds a short remark about the race ("Restarted after equipment failure in lane 3"). It is saved in `finish.json`, published with the race, and editing it on a published race shows **Re-publish**.
  - **Exhibition boats:** a lane the Heat Sheet marks Exhibition takes the place **EXH** in the order of finish: it keeps its time and split, and the boats behind it close up. The web results show it with no place.
  - **Publish Schedule:** a button under the race tree's title writes every scheduled race, with its entries and no results, to the destinations that take the whole schedule: the web results and the workbook, never RegattaCentral. Parents and coaches can then follow the day on the results page, filtered to their event or school, as results fill in. Every Publish also refreshes the scheduled races. When the RD's schedule changes after it was published, a banner offers a one-click **Refresh Published Schedule**; nothing is republished without that click ([heat-sheet-metadata.md](../heat-sheet-metadata.md#every-scheduled-race-in-the-web-results)).
- **Secondary FT:** no Referee Approval step — **Save and Close** is the terminal action: it writes results unapproved (`Approved: false`) and closes the clock. Its status line shows `Pending` → `Saved on <date> by <host>`. The secondary `finish.json` is a backup data source for the primary FT and reconciliation ([reconciliation.md](closed/reconciliation.md)); the primary FT is the only path to an approved result.

## Shared data constraints

- One shared `regattaData` root (LAN SMB preferred; cloud-synced folder supported — OneDrive or Google Drive, same app mode).
- **One writer per file** — no shared write targets across personas.
- Watch shared timing files and refresh UI when they change.
- In every race tree, a race's **On the Water** status slowly pulses, dimming toward the window (brand blue on dark, muted grey-navy on light), until it is stopped, saved, approved or cancelled ([race-state-machine.md](closed/race-state-machine.md)).
- On restart, hydrate each persona’s view from its already-saved data.
- Do not auto-restore the last session from preferences alone; choose a persona and confirm the regatta each launch. The one exception is the Regatta Director's opt-in "resume" shortcut.

## Race titles

Every window in the app titles a race the same way,
`reader.RaceData.RaceTitle`: `#7 09:42 W-1-4+ Heat 2` - the race number, the
scheduled time, the boat class and the flight, each left out when empty.
That covers the FT's clock banner (`Timing for #7 09:42 W-1-4+ Heat 2`), the
Referee Approval, Compare and View Results windows, and the Streamer's
on-air windows.

- **24-hour time,** as the standard Heat Sheet prints it (`reader.Time24`):
  `09:42 AM` and `9:42` show as `09:42`, `1:15 PM` as `13:15`; text it cannot
  read is shown as printed. The race tree's Time column uses the same form.
- **The race tree** shows `RaceDetail` (`W-1-4+ Heat 2`) beside its own
  number and Time columns.
- **Published results keep their title,** `reader.RaceData.PublishedTitle`:
  `Race 7 - W-1-4+ - Heat 2`, the form every published web file and the
  converted archive carry, so the results page reads alike across them.
  `publish.Revision` fingerprints that title, so the app's new title does not
  move a published race's revision (turning Published to Re-publish).

## Startup (high level)

1. On the one picker, press your persona's button and enter its challenge code in the prompt. Personas are grouped into **Timers** (the four timing personas), **Media** (Streamer) and **Admins** (the Regatta Director and Awards) tabs. Developer, on Admins, is a greyed-out placeholder for a persona not built yet. Publishing results and social posts are Primary Finish Timer destinations, not personas ([publish-destinations.md](../publish-destinations.md)). The Director may instead take the "resume as director" shortcut below the tabs when it was the last persona used.
2. Select `regattaData` and confirm title / date / schedule. Choosing "Regatta Director" always lands on Set Regatta Directory / Load Excel File (it does not auto-restore); the Director points at a directory and imports Excel, confirming the parsed metadata before the schedule is written. Only the "resume as director" shortcut reopens the previous regatta directly.
3. **Any persona other than the Regatta Director** (a timer, Awards or Streamer): if the schedule's date is already in the past (read in the host's timezone), a second confirmation warns that this is an already-run regatta before the session starts. An empty or unrecognised date skips this check.
4. Show the role-specific race tree.

## Privilege summary

| Action | RD | AWD | STM | ST | FT |
|--------|----|-----|-----|----|----|
| Write schedule (`director/regattaSchedule.json`) | yes | no | no | no | no |
| Write start times (own team) | no | no | no | yes | no |
| Write finish results (own team) | no | no | no | no | yes |
| Read schedule | yes | yes | yes | yes | yes |
| Read start times | primary team | primary team | primary team | own | own team |
| Read finish results | primary team | primary team | primary team | no* | own team + secondary (primary FT, read-only)** |
| Start Time / Clear / Restore UI | no | no | no | yes | no |
| Time Race / clock UI | no | no | no | no | yes |
| Progress-only race tree | yes | yes | yes | — | — |
| View Results (read-only approved-result grid) | yes | yes | no | no | no |
| On-air windows (wall clock, lanes, results) | no | no | yes | no | no |

\*ST does not need finish results for its job.
\**The primary FT mirrors `timing/secondary/finish.json` read-only for the
Compare Secondary window; it never writes it.
