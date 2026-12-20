# Streamer (STM)

A **standalone persona** (Executive team, Media UI). It is not a sidecar
and is not attached to any Lead session. STM runs on its own machine, the
one that also runs OBS Studio for the live YouTube feed. Its job is to
give that stream three live **on-air windows** for OBS to capture: a
**wall clock**, the **lane assignments** for a race, and a race's
**results**. The STM chooses which race each window shows from the race
tree. STM must never do anything that could stall or stutter the OBS
capture.

STM was first named in the SOM request as the persona that would turn a
shared text result into a PNG (see the "Text format / shared package"
decision in [social-media.md](social-media.md)). Before that it was the
unscoped "social-image publisher" in
[future-result-driven-persona.md](../future-result-driven-persona.md),
which STM replaces. On 2026-12-19 the image approach was dropped in
favour of windows (see below), so STM no longer makes images at all.

## Decisions made (author, 2026-09-16)

- **Race-switch behavior:** if "run clock" is pressed for a different
  race while one is already running, STM shows a confirm dialog
  ("Race 5 is still running — switch to Race 8?") before switching.
  Silent switching risks an operator hitting the wrong row while live,
  and a hard block is more friction than a legitimate early switch
  deserves.
- **Wall clock lifecycle: STM-driven, live time.** *(Revised
  2026-12-19. This replaces the original "fully live" decision, which
  auto-stopped the clock when the tracked race was `Approved`.)* Which
  race the clock shows, or whether it is blank, changes **only** on an
  STM action: **run clock**, **clear clock**, or confirming the
  race-switch dialog. No watcher event starts, stops, blanks or switches
  it. Watchers still drive the elapsed time: a start-time correction for
  the tracked race updates the running time live, with no restart. The
  clock keeps running until the STM clears it or switches races.
  `Approved` does not touch it.
- **Results gating: the same `RaceResult.Approved` gate as SOM/REP.**
  STM never puts an unofficial time on the stream. A hybrid (show on
  Approved, plus a manual force-early button) was considered and
  deferred: start with the simple gate, and add a force button only if
  real operation shows a need.
- **No `regattaData/results/` directory.** The materialized results
  cache that
  [future-result-driven-persona.md](../future-result-driven-persona.md)
  reserved stays retired. Nothing built (REP, SOM, now STM) ever needed
  it. Each reads `finish.json` / `regattaSchedule.json` directly through
  `internal/publish`.

## Decisions made (author, 2026-12-19) — on-air windows, no images

**Windows instead of PNGs.** The original plan rendered lane-assignment
and results PNGs into `regattaData/stream/lanes/` and
`regattaData/stream/results/` for OBS to show as Image sources. That is
replaced by two more on-air windows, next to the wall clock, that OBS
captures the same way. The reasons:

- The race tree already holds the schedule and the primary team's
  results in memory, so a window can draw them directly. There is no
  render, encode and disk-write on every change, and no `stream/`
  directory.
- OBS reloads an image file when it changes and can catch one half
  written. A window has no such race.
- One rule covers everything on air: a window, shown or hidden by the
  STM, that shows what the STM selected.
- Each window can sit in its own OBS scene, or two can show at once
  (the clock and the lanes at the start, for example).

As a result, STM writes **no files at all**. The old manual "Create Lane
Images" menu item (Director only) and its `internal/exporter` package
are removed separately in PR #202, since STM was their only planned
successor.

The rules below apply to all three windows: **Wall Clock**, **Lane
Assignments** and **Results**.

- **Opened by the race tree's buttons.** *(Revised 2026-12-19, after
  first use. This replaces "always open for the whole session", which
  buried the race tree behind three windows at startup, and a short-lived
  Show/Hide bar on the race tree.)* STM creates all three windows at
  persona startup, blank and **hidden**, so the race tree stays in front.
  Putting a race on air (Run Clock, Show Lanes, Show Results) opens that
  window if it is not on screen, or refreshes it in place if it is, then
  hands focus back to the race tree. Clearing blanks the window but
  leaves it on screen. The author accepted that a hidden window may drop
  out of an OBS scene and is trying it in operation.
- **The close button hides.** Each window's close button is intercepted
  (Fyne `Window.SetCloseIntercept`) and hides it, keeping the race it
  shows, with no confirm dialog, because a dialog would be drawn inside
  the captured window (see below). The next race-tree button for that
  window brings it back. The windows are only really closed on Switch
  Persona or when the app quits.
- **A fixed, unique title for each.** For example
  `regattaClock — Wall Clock`, `regattaClock — Lane Assignments` and
  `regattaClock — Results`. Titles never change with the race. OBS
  Window Capture finds a window by title first, then by class and
  executable. Every window in the app has the same class and
  executable, so a title that changed could make OBS pick up another
  STM window (or the race tree) after a restart. The race number, title
  and boat class are drawn **inside** each window instead.
- **Content is the STM's selection, and only that.** Each window shows
  either **blank** (background only, no text) or **race N**. Each window
  has its own selection, chosen from its own button on the race tree.
  The three are independent: the clock can track race 8 while Lanes
  shows race 9 and Results shows race 7.
- **The selected race's data stays live.** The STM picks the race. Data
  changes for that race appear without another click:
  - **Wall clock:** start-time corrections update the elapsed time.
  - **Lane assignments:** a schedule change to that race's lanes (a
    re-draw, a scratch, a corrected school) redraws the window.
  - **Results:** a revised, still-approved result (a new `Revision`)
    redraws the window. If the result is **un-approved** while on air,
    the window **holds** the last approved version, and the tree row
    shows a warning in the main window. Blanking on air would be a
    change the STM didn't choose, so the window holds and the STM
    decides whether to clear it.
- **Nothing else is drawn in a captured window.** Every dialog and
  acknowledgement (the race-switch confirm, errors, warnings) is
  parented to the **main race-tree window**, never to an on-air window.
  Fyne draws a dialog inside its parent window, so one parented to an
  on-air window would go out on the stream.
- **A window changes only after its dialog is confirmed.** In the
  race-switch confirm, **Cancel** leaves the window exactly as it was.
  Only **Switch** changes it. **Clear** needs no confirm and blanks the
  window at once.
- **Updates never raise or refocus a window.** Content changes go
  through `fyne.Do` on the existing window and never call `Show()` or
  `RequestFocus()`, and never recreate the window. Only a race-tree
  button opens a window. The same windows last the whole session.
- **Fixed size, fixed look.** Each window is fixed-size
  (`Window.SetFixedSize`), so the OBS crop and scale stay valid. Lanes
  and Results are measured from the schedule (six rows, the longest
  title, school and info) with fixed font sizes. All three windows use
  the same navy background and white text, whatever the OS light/dark
  setting, so switching the computer to dark mode cannot change the
  stream and one chroma key works for every on-air window. OBS can't
  capture transparency, so an overlay needs a solid background that OBS
  can key out.
- **Operator note — do not minimize.** On Windows, OBS cannot capture a
  minimized window: the source goes black or freezes. Covering the
  windows with others is fine with OBS's default Windows 10+ capture
  method, and on macOS. A second monitor is a good home for them.

## Does / Does not / Entry / Constraint

- **Does:**
  - Show a **race tree** modelled on the RD's read-only progress tree
    (title and status per race). The STM window opens wide enough for
    its columns. Each row has three controls, one per
    on-air window: **run clock / clear clock**, **show lanes / clear
    lanes**, and **show results / clear results**. The row currently on
    air in each window is marked.
  - Run a **wall clock** window, in the finish timer's race-clock type
    (bold, proportional), drawn larger. "Run clock" is enabled by
    `store.CanTrackWallClock(start)` (`internal/persona/store/state.go`),
    which means a recorded `StartRecord.StartedAt`. While it runs, the
    window shows the race's metadata above a live `MM:SS.m` elapsed
    time. That time is computed from the start record's own captured
    offset and the live NTP offset of STM's machine (see the reuse
    analysis).
  - Show a **lane assignments** window: the selected race's title
    directly over each lane and school in lane order, listed from the
    top. Empty lanes are left out, and a scratched lane is marked
    scratched rather than shown as racing (the same rules the removed
    lane-image export used). The rows always fill a six-lane box, so a
    race with fewer lanes leaves empty rows at the bottom. The window is
    sized at session start to fit the schedule's longest race title and
    lane line, with a small margin plus spare width for long school
    names, and only grows if a later schedule change needs more room. "Show lanes" is enabled for any race with at
    least one boat.
  - Show a **results** window laid out like the web results page, so a
    regatta audience sees one format: the race title over **Place, Lane,
    School, Info, Split, Time** columns, in the lanes window's type,
    white on navy. Rows follow the web page: the finish order first
    (an exhibition boat placed EXH, a lap with no lane left out), then
    every other entered lane in lane order, a scratched one placed SCR.
    Info is the seed and the printed info, as on the web, but without
    the rowers' names the web page adds: a crew's list would set the
    width of the whole window. The rows always fill a six-lane box, and
    the window is sized to the schedule's widest race with a small
    margin. "Show results" is enabled
    by an approved result (`store.HasOfficialResult`).
- **Does not:**
  - Write any file. STM is read-only over `start.json`, `finish.json`
    and `regattaSchedule.json`, like Awards, Developer and the RD, and
    no longer writes images either.
  - Attach as a sidecar to a Start/Finish Timer or the Director. It is
    its own persona with its own login.
  - Track more than one race per window at a time.
  - Change which race a window shows on any trigger other than an STM
    action.
  - Close an on-air window during a session, change its title, or draw
    a dialog in one.
  - Show a result before `Approved`.
  - Do anything slow on the UI thread that could compete with OBS for
    CPU or GPU (see the constraint below).
- **Entry:** A new persona picker entry (its own `Role`, `Definition`
  and challenge code), the same mechanism as every other persona. It is
  not an add-on to an existing session.
- **Constraint:** STM's machine is assumed to also run OBS. All
  background work (watcher reloads, the clock's ticker) follows the same
  non-blocking rule the codebase already applies to timing captures. It
  never runs on the UI goroutine outside a `fyne.Do` update, and none of
  it is heavy enough to compete with OBS's capture and encode. With the
  PNGs gone, the only steady work is the clock's 100 ms tick and a
  redraw when a watched file changes.

## Existing-code reuse analysis

- **Race tree.** The RD's read-only progress tree
  (`internal/regatta/director_tree.go`: `hydrateDirectorLogs`,
  `refreshDirectorRow`, `teamPathSession`, `directorWatchPaths`, and
  `startWatcher` in `persona_startup.go`) is the direct template, as it
  was for Awards and Developer. STM adds the three per-row on-air
  controls.
- **New `persona.Role` and `Definition`.** Same registry gap Awards hit
  first, and Awards is now the concrete template
  (`internal/persona/persona.go`'s `RoleAwards` / `AwardsDefinition`):
  `RoleStreamer`, `Team: TeamExecutive`, `File: ""`, a challenge code,
  added alongside `DirectorDefinition` and `AwardsDefinition` in
  `All()`.
- **`Session.WritePath()` gap.** Same gap Awards and Developer flagged
  for a read-only, non-director Role. STM never calls `store.Save*`; the
  guard is a safety net only.
- **Lane assignments data.** The window reads the selected
  `store.ScheduleRace`'s entries from the watched schedule. It follows
  the content rules of the removed exporter's `buildRaceText`: the race
  title, then `Lane N - School` in lane order, skipping empty lanes and
  marking `reader.StatusScratched` lanes. `ScheduleRace.LaneMapHash()`
  (`internal/persona/store/schedule.go`) tells STM whether the on-air
  race's lanes actually changed on a schedule reload, so the window
  redraws only when they did.
- **Results data.** *(As built, revised 2026-12-19.)* The window reads
  `publish.BuildView`, the same joined view the web results file is
  written from, and lays its rows out with the web page's own rules
  (`internal/regatta/streamer_results.go`). A first pass reused the
  Referee Approval grid (`clock.ApprovalGrid`); it suits the PFT and
  Awards but not a stream, so it was replaced. `publish.Revision` tells
  STM whether the on-air result changed, so it redraws only on a real
  change.
- **NTP-corrected wall clock.** `internal/timesync.Ref()` already
  measures STM's machine's offset from app startup
  (`internal/regatta/bootstrap.go`'s `timesync.Start`, with no
  persona-specific wiring). `StartRecord.Clock` (the ST's own
  `ClockRef`) is already stored per race in `start.json`. Together:
  `trueNow := timesync.Ref().Corrected(time.Now())` and
  `elapsed := trueNow.Sub(startRecord.Clock.Corrected(*startRecord.StartedAt))`.
  STM writes no new offset-measurement code.
- **Stopwatch loop.** `internal/clock.Clock`'s 100 ms ticker driving a
  `canvas.Text` (`internal/clock/clock.go`) is the template for the wall
  clock, with the same `fyne.Do` update rule and much simpler content.
  One difference: `clock.Clock` creates a new window per race, while
  each STM window is **one window for the whole session**. STM keeps a
  single `fyne.Window` per on-air surface and swaps its content (blank
  or race N). The clock's ticker starts and stops with the tracked race,
  not with the window.
- **Close guard.** Nothing in the codebase uses `SetCloseIntercept` yet,
  so the no-close guard is new. It is a single Fyne call, shared by the
  three windows through one small helper.
- **Text styling.** Race metadata, the elapsed time, and the lane and
  result rows come from `internal/text` factories (AGENTS.md text
  styling), adding large on-air factories there if none fit. On-air
  colours come from `internal/uitheme`.
- **Non-blocking background work.** The existing rule ("timing button
  clicks are the highest-priority path... background routines use async
  queues and best-effort I/O") is all STM's performance constraint
  needs. No new pattern.
- **Watchers.** `internal/watcher` already watches
  `regattaSchedule.json` and a team's `finish.json` / `start.json`
  (`directorWatchPaths`, `startWatcher` in `persona_startup.go`). STM
  watches all three (the schedule for lanes, start for the clock, and
  finish for results and the tree's status) with the same mechanism. No
  new watcher capability is needed, and STM never touches `logs/`.

## High-level implementation plan

1. **Registry.** Add `RoleStreamer`, a `Definition` (`ID: "stm"`,
   `Team: TeamExecutive`, `File: ""`, a challenge code,
   `Label: "Streamer"`) and a picker entry. Coordinate with the Awards
   and Developer registry additions, since all three hit the same
   `WritePath()` gap and the same `All()` shape.
2. **On-air window shell.** One helper that creates a fixed-size,
   fixed-title, close-intercepted window with a blank / race-N content
   slot and an on-air theme. All three windows open from it at persona
   startup. Tests: the close intercept keeps the window open, and the
   title is the same across show, clear and switch.
3. **Race tree.** Build from the RD-tree template: read-only, primary
   team only, with the three per-row on-air controls, an on-air marker
   per window, and the un-approved warning. Every dialog is parented to
   this window.
4. **Wall clock.** Run / clear and the switch confirm (Cancel leaves it
   unchanged). Elapsed time from `timesync.Ref()` and
   `StartRecord.Clock`, start-time corrections applied live, no
   watcher-driven start, stop or blank. Tests: a cancelled switch
   leaves the state unchanged, and an `Approved` flip does not change
   the clock.
5. **Lane assignments.** Show / clear, the switch confirm, content from
   the selected `ScheduleRace`, and a live redraw when that race's
   `LaneMapHash` changes. Tests: scratched and empty lanes, and a
   schedule change to a different race does not redraw.
6. **Results.** Show / clear, the switch confirm, enabled by
   `CanPublish`, content from `publish.BuildView`, a live redraw on a
   new `Revision`, and hold plus a tree warning on un-approval. Tests:
   revision redraw, un-approval hold, and dead heat / SCR / DQ rows.
7. **Docs** (once built): add STM's section to
   `docs/features/personas/README.md`, update `docs/features/TODO.md`,
   and delete this file.

## Dependencies and sequencing

- **No hard blocker.** STM needs only `internal/publish` (Phase 0a,
  built). With images dropped it no longer needs `sidecar-personas.md`'s
  Phase 0b (`RenderResult`), nor Phase 0c (the sidecar lifecycle).
- **Loosely coupled to Awards and Developer.** There is no functional
  dependency, but all three are new Executive-team standalone personas
  hitting the same registry gap (`WritePath()`, `All()` shape). Doing
  them together avoids three near-identical small registry PRs.
- **No blocker** from `sidecar-personas.md`'s open decisions (which
  Leads may host a sidecar, and so on). None of them apply to a
  standalone persona.

**No architectural blockers — can start now.** The `develop` feature
freeze this section used to cite was lifted on 2026-09-19.

## Still open

- **Tracked race's start removed or reset.** *(Built with the proposed
  default; confirm in operation.)* If the ST clears the tracked race's
  `StartedAt` while the clock runs, the window keeps its last elapsed
  value and stops ticking, the race tree shows a warning, and the STM
  decides whether to clear. If a start is recorded again, the clock
  resumes from it. A race that leaves the schedule holds the lanes
  window the same way.
- **Window sizes and look.** The fixed sizes, font sizes and background
  colour of the three windows should suit the stream's overlays (for
  example a solid colour OBS can key out, or one that matches the
  stream's lower-third). Settle these with the stream operator. They
  don't affect the architecture.
