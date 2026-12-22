# Streamer overlays — composite on-air windows

Status: **built.** All four steps are done; the OBS guide is
[streamer-obs-setup.md](streamer-obs-setup.md). Field testing with OBS on
the capture PC is still to come (see the last section). Replaces the Streamer's
separate on-air windows (Wall Clock, Lane Assignments, Results, Results
Slideshow) with full-canvas **overlay windows**, one per kind of broadcast
scene. Today's windows are described in
[README.md](README.md#streamer-stm).

## Why

In the field, OBS does the layout. Every RegattaClock window is its own
Window Capture with its own crop, scale and position. Those are nested into
"Composite" scenes and re-tweaked whenever a window's size changes. The
regatta title, the break message and its resume time are OBS text sources
that someone edits by hand on race day. The time of day comes from a cropped
`time.is` browser source.

With overlays, the app draws each broadcast layout itself, on one window the
size of the OBS canvas. OBS needs **one Window Capture per scene**, placed at
the canvas origin, with no crop and no per-window transform. The text that
changes from one regatta to the next is entered in the Streamer's race tree.

## The OBS set-up it replaces

From the 2026 VASRA scene collection (canvas **1920×1080**). Scenes named
`Main - …` go to air; `-- NS - …` scenes are nested building blocks, and the
`-- NS - Composite - …` scenes are where the layouts come together.

| Main scene | Composite today | Overlay that replaces the app's part |
|---|---|---|
| Regatta Title | Title Page: Reolink camera, crest, 3-line title | **Title** |
| Drone Footage, Grandstand, Finish Line | Race: crest, lanes, clock, title bar | **Race** |
| *(new)* Results | Results: crest, results, title bar — not in any Main scene today | **Results** |
| Intermission – Scheduled Break, Weather Delay | Title Bar (camera, crest, title bar), `time.is`, slideshow, scrolling message | **Intermission** |

Positions on the canvas (top-left corner, scale) of the parts the app draws
today, and of the hand-made text:

| Part | Position | Scale / size |
|---|---|---|
| Wall Clock window | 1405, 23 | 0.574 |
| Lane Assignments window | 12, 703 | 0.723 |
| Results window | 209, 300 (centred) | 1.018 |
| Results Slideshow window | 217, 203 (centred) | 1.0 |
| Title bar text | 543, 1003 | Arial 48 |
| Title page text | 512, 352 | Arial 128, 3 lines, centred |
| Break message | ≈175, 750 | Arial 70, scrolling |
| `time.is` (cropped) | 538, 836 | — |
| VASRA crest image | 1753, 906 | 0.117 |

## What it does

### Four overlay windows

Each is a window with a fixed, unique title (`Regatta Clock — Race Overlay`,
`… — Results Overlay`, `… — Intermission Overlay`, `… — Title Overlay`), so
an OBS Window Capture keeps matching it. The race number never appears in a
title. Each is painted on-air key green (`uitheme.OnAirKey`, `#00B140`)
edge to edge, with white type.

- **Race** — for the race scenes.
  - The clock and the winning-time line, top right.
  - The lane assignments, bottom left, above the title bar.
  - The title bar, bottom centre.
  - Driven by **Show / Clear Race**, as today. With no race on air the
    clock and lanes are blank and the title bar stays.
- **Results** — for a new `Main - Results` scene.
  - One race's results, centred, as the Results window lays them out today.
  - The title bar.
  - Driven by **Show / Clear Results**, as today.
- **Intermission** — for both intermission scenes.
  - The results slideshow, centred near the top.
  - The break message, e.g. `Scheduled Break - Resuming at 13:37`.
  - The time of day, from this machine's NTP-corrected clock
    (`timesync.Ref()`), `15:04:05`. Replaces the `time.is` source.
  - The title bar.
  - The slideshow runs for the whole session (no Start / Stop control),
    picking up each result as it is approved; the message and time of day
    are always drawn.
- **Title** — for the Regatta Title scene: the title page, three centred
  lines.

The crest and the cameras stay in OBS. The crest changes once a season, not
once a race day, and a camera is a different source per scene.

### Titles

Built from three fields:

| Field | Default | Kept |
|---|---|---|
| Organiser | empty; e.g. `VASRA` | across regattas (app preference) |
| Regatta | the Heat Sheet's name as printed, `VSRC Day 2 Regatta` | per regatta |
| Date | the Heat Sheet's date as `May 9th, 2026`; unparseable text as printed | per regatta |

- **Title bar:** the fields joined with `" - "`, skipping an empty one —
  `VASRA - VSRC Day 2 Regatta - May 9th, 2026`.
- **Title page:** the same fields, one per line.

### Intermission message

Two fields:

- **Reason:** `Scheduled Break`, `Weather Delay`, or the STM's own text.
- **Resume time:** 24-hour `HH:MM`, e.g. `13:37`; optional.

The message is the reason, then `- Resuming at 13:37` when a time is set.
It is a single static centred line; it does not scroll. Times on air are
24-hour without a time zone, as in the rest of the app.

### Broadcast panel

A new strip in the Streamer's race-tree header:

- **Title:** Organiser, Regatta and Date entries, prefilled as above, with a
  preview of the title bar.
- **Intermission:** a Reason select-entry and a Resume time entry. An
  invalid time is flagged on the entry and not drawn.
- **Show Clock:** a global check box beside the strip that hides the Race
  Overlay's clock and winning-time line for every race (added after step
  3; not saved, so each session starts with the clock shown).

Every overlay redraws as the fields change; there is no Apply step. The
values are stored in the app's preferences (Organiser for every regatta;
Regatta, Date and the intermission fields keyed by `store.RegattaKey`), so
a restart keeps them. The Streamer still writes **no regatta file**.

### Layout and size

Every part has a box on a 1920×1080 **design canvas**, in canvas pixels,
and a text size in canvas pixels. The window draws the canvas scaled by
`s = window width / 1920`, text sizes included, so the layout looks the
same at any window size.

**Safe areas.** A broadcast can lose the edges of the picture: a TV's
overscan, a player that crops or fills a different aspect, a mobile
player's controls drawn over the bottom. OBS shows the standard guides in
its preview (**Settings → General → Preview → Draw safe areas (EBU R 95)**):

- **Action safe** — 3.5 % in from each edge: 67 px left and right, 38 px
  top and bottom on the 1920×1080 canvas.
- **Graphics safe** — 5 % in from each edge: 96 px left and right, 54 px
  top and bottom, so the box from (96, 54) to (1824, 1026).

**Every overlay part stays inside graphics safe.** Today's layout does not:
the clock reaches x 1897 and y 23, the lanes start at x 12, and the title
bar runs to about y 1060. The boxes below are moved in to fit. A test
checks that every part's box, at its widest content, lies inside graphics
safe. The crest is OBS's, so the OBS guide (step 4) moves it inside too
(today it sits at 1753, 906 and runs to the canvas corner).

Text sizes are the current window sizes times the OBS scale, assuming the
capture PC runs at 100 % display scaling. They are constants, tuned in the
field:

| Part | Box (x, y, anchor) | Text |
|---|---|---|
| Clock | right edge 1824, top 54 | elapsed 69, winning time 25 |
| Lanes | left 96, bottom above the title bar | 32 (title, blank line, 6 rows) |
| Title bar | centred, band 960–1026 | 48 |
| Results | centred, top 300 | rows 44, heading 48, column heads 32 |
| Slideshow | centred, top 203 | as Results: a slide is the same table |
| Break message | centred, top 744 | 70 |
| Time of day | centred, top 850 | 60 |
| Title page | centred, top 352 | 128 |

The lanes box is anchored to the title bar, not to y = 703. With today's
scale, a six-lane race reaches y ≈ 1020 and would run into the title bar.
The results and slideshow tables are centred, and at today's size
(≈ 1500 px wide) already sit inside graphics safe.

**Window size.** Overlays open at a fixed 16:9 size: 1920×1080 physical
pixels when the monitor's work area fits that plus the window frame,
otherwise the largest 16:9 that fits. In OBS, the capture is placed with
**Fit to screen** (one shortcut, no crop), and is exact at 1:1.

**Window state.** The overlays open with the Streamer session and stay open
until it ends: a window that hides or minimises can drop out of an OBS
capture. Their close buttons do nothing. They open behind the race tree, at
the top left of its monitor; the STM can drag them to a second monitor.
(Opening them on a second monitor by themselves waits on the field test.)
OBS's **Windows 10 (1903 and up)**
capture method captures a covered window, which BitBlt does not for an
OpenGL window.

## What it does not do

- Draw a camera, the crest, or anything OBS already composes.
- Switch OBS scenes. The STM switches scenes in OBS; the overlays only hold
  their content. (OBS's WebSocket API could do this later.)
- Scroll the break message.
- Change the published web results' titles.

## Constraints

- One race on the Race overlay at a time; the clock and lanes always show
  the same race.
- Unchanged rules from today: show-race gating (`store.NotFinished`),
  approved results only, holds and the held banner, the switch
  confirmation, dialogs parented to the race tree, the slideshow's single
  reused grid.
- An overlay never resizes once open, so the OBS item never moves.

## Existing-code reuse

- `internal/regatta/streamer.go` — the clock ticker, `renderWinningTime`,
  `laneLines`, the race-tree buttons and their gating, holds and the banner
  carry over. `onAirWindow` becomes the overlay; the per-window sizing
  (`lanesWindowSize`, `clockWindowSize`, `resultsWindowSize`,
  `growOnAirWindow`) goes, replaced by the fixed canvas.
- `streamer_results.go` — `resultsGrid` is reused for Results and the
  slideshow, scaled.
- `streamer_slideshow.go` — the cycle is unchanged; it draws into the
  Intermission overlay instead of its own window.
- `internal/nativewin` — `Stack` and its stacking maths go. Kept: native
  handles and `Raise`'s plumbing; added: the monitor work area (for the
  window size) and send-to-back placement.
- `internal/text` — new factories for the overlay type, sized in canvas
  pixels; existing `OnAir*` factories are retired as their windows go.
- `store.ParseRegattaDate`, `store.RegattaKey`, `timesync.Ref()`.

## Implementation plan

Each step is its own PR from `develop`; the README's Streamer section is
updated in the same PR as the behaviour it describes.

1. **Overlay stage and the Race overlay.** The design-canvas layout (boxes
   and text scaled by `s`), the fixed 16:9 window, the title bar from the
   Heat Sheet's name and date (no panel yet). Show / Clear Race drives it.
   The Wall Clock and Lane Assignments windows are removed. Tests: element
   boxes at 1920×1080 and at a smaller size, every box inside graphics
   safe, lanes never overlapping the title bar for a six-lane race with the
   longest school.
2. **Results and Intermission overlays.** Show / Clear Results and the
   slideshow move in, and the slideshow runs all session (its Start /
   Stop button goes); the time of day is added; the Results and Results
   Slideshow windows and `nativewin.Stack` are removed.
3. **Broadcast panel and the Title overlay.** The title and intermission
   fields, their preferences, the break message, the title page.
4. **OBS guide.** A short guide in `docs/features/personas/` for rebuilding
   the scene collection: one capture per scene, Fit to screen, the chroma
   key, the WGC capture method, the new Results scene, turning on Safe
   Areas in the preview and moving the crest inside graphics safe.

No blockers: none of this depends on another TODO item. Step 1 can start
now; field testing is wanted after step 2 (window size and capture method
on the capture PC) before the sizes are tuned.

## Open for field testing

- Text sizes and positions, from the capture PC at its real display scale,
  checked against OBS's Safe Areas guides.
- Whether a 1920×1080 overlay plus the race tree is workable on the capture
  PC's screen, or the overlays belong on a second monitor.
- That the WGC capture method keys cleanly at 1:1.
