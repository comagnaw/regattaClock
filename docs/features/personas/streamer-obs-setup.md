# Streamer — OBS set-up

How to set up OBS for the Streamer's overlays. Do it once per scene
collection; after that, race day needs no OBS changes beyond switching
scenes. The overlays themselves are described in
[README.md](README.md#streamer-stm) and their design in
[streamer-overlays.md](streamer-overlays.md).

## What the app gives OBS

The Streamer opens four overlay windows when its session starts. Each one is
a broadcast scene's whole layout, drawn on a 1920×1080 green canvas (the OBS
canvas size), with white text kept inside the broadcast safe area.

| Window title | Scene it is for | What it shows |
|---|---|---|
| `Regatta Clock — Race Overlay` | Race scenes (finish line, grandstand, drone) | Running clock and winning time (top right), lane assignments (bottom left), title bar |
| `Regatta Clock — Results Overlay` | Results scene | One race's results table, title bar |
| `Regatta Clock — Intermission Overlay` | Break scenes | Results slideshow, break message, time of day, title bar |
| `Regatta Clock — Title Overlay` | Regatta title scene | Title page: organiser, regatta, date |

The title bar reads `VASRA - VSRC Day 2 Regatta - May 9th, 2026`. Its words,
and the break message's, are typed in the Streamer's **Broadcast** panel, so
OBS has no text sources to edit on race day.

The windows stay open for the whole session. Their close buttons do nothing.
**Never minimise one**: OBS cannot capture a minimised window.

## Before you start

- **Canvas:** Settings → Video → Base (Canvas) Resolution **1920×1080**.
  The overlays are drawn for that size.
- **Start a Streamer session** so the four windows exist. OBS lists only
  windows that are open.
- **Safe areas:** turn on OBS's safe-area guides in the preview:
  **Settings → General → Preview → Draw safe areas (EBU R 95)**. Nothing the app
  draws goes outside the inner (graphics-safe) box. Keep what OBS adds there
  too.

## Add an overlay to a scene

Do this once per overlay. The first scene gets a new source; every other
scene that uses the same overlay adds the **existing** source, so there is
one source to fix if anything changes.

1. In the scene, **Sources → + → Window Capture**. Name it after the
   overlay, e.g. `RegattaClock - Race Overlay`.
2. In its properties:
   - **Window:** `[regattaClock.exe]: Regatta Clock — Race Overlay`
     (or the overlay you are adding).
   - **Capture Method:** **Windows 10 (1903 and up)**. The overlays usually
     sit behind the race tree or each other, and this is the method that
     captures a covered window. With BitBlt they show black.
   - **Capture Cursor:** off.
   - **Window Match Priority:** match title, otherwise find window of same
     type.
3. Right-click the source → **Transform → Fit to screen** (Ctrl+F). The
   source now covers the canvas from (0, 0). Do not crop it, and do not
   resize it by hand: every overlay must have the same scale in **Edit
   Transform**, or the title bar moves when you switch scenes.
4. Right-click the source → **Filters → Effect Filters → + → Chroma Key**.
   Key Color Type **Green**, the other settings at their defaults. If a
   green fringe shows around the text, raise **Similarity** a little.
5. Put the overlay **above** the camera in the scene's source list, and
   the crest above or below it as you like (they do not overlap).

For the next scene, use **Sources → + → Window Capture → Add Existing** and
pick the source you made, then **Fit to screen** if OBS did not keep the
transform.

## Scenes

From the 2026 VASRA scene collection. Each `Main - …` scene is a camera, the
crest and one overlay.

| Main scene | Sources, bottom to top | Replaces |
|---|---|---|
| Regatta Title | Reolink camera, crest, **Title Overlay** | `-- NS - Text - Regatta Title Page` |
| Finish Line, Grandstand, Drone Footage | That camera, crest, **Race Overlay** | `-- NS - Composite - Race` (clock, lanes and title bar) |
| **Results** (new) | A camera (e.g. Reolink), crest, **Results Overlay** | `-- NS - Composite - Results`, which no Main scene used |
| Intermission | Reolink camera, crest, **Intermission Overlay** | `-- NS - Composite - Title Bar`, `-- NS - Current Time` (time.is), the slideshow capture, the **Scheduled Break** and **Weather Delay** text |

The break's reason is now typed in the app, so one **Intermission** scene
serves both kinds of break. Keeping the two old scenes, each with the
Intermission Overlay, works too.

Once every scene is rebuilt, these sources and nested scenes are no longer
used and can be removed:

- Window captures `RegattaClock - Wall Clock`, `RegattaClock - Lane
  Assignments`, `RegattaClock - Results`, and the slideshow's
  `Window Capture`.
- Text sources `Regatta Title`, `Regatta Title 2`, `Scheduled Break`,
  `Weather Delay`, and the browser source `Time.is Clock`.
- Nested scenes `-- NS - Composite - *`, `-- NS - Image - *`,
  `-- NS - Text - *` and `-- NS - Current Time`.

Keep the camera scenes and `-- NS - Logo - VASRA`.

### The crest

The crest is OBS's, not the app's. Today it sits at (1753, 906) and runs
into the canvas corner, outside the safe area. Move it so its right edge is
at **x 1824** or less and its bottom edge at **y 1026** or less: inside the
graphics-safe box, and clear of the title bar and the clock.

## Race day

1. Start the **Streamer** session on the OBS machine. The four overlays
   open behind the race tree, which keeps the keyboard.
2. Open the **Broadcast** panel on the race tree once and check the title:
   - **Organiser** (typed once, remembered for every regatta);
   - **Regatta** and **Date** (from the Heat Sheet unless you change them).
3. **Races:** press **Show Race** while the crews are on the line. The
   clock waits at `00:00.0` and starts itself with the race. **Show Clock**,
   at the right of the Broadcast strip, hides the clock for every race when
   you need to.
4. **Results:** press **Show Results** on an official race and switch OBS
   to the Results scene.
5. **Breaks:** set the **Intermission** reason and **Resuming at** time in
   the Broadcast panel, then switch OBS to the Intermission scene. The
   slideshow is always running and picks up each result as it is approved.
6. **Opening title:** switch OBS to the Regatta Title scene.

## Troubleshooting

| What you see | Why, and what to do |
|---|---|
| An overlay shows black | The capture method is BitBlt or Automatic. Set **Windows 10 (1903 and up)**. |
| An overlay shows nothing | The Streamer session is not running, or OBS lost the window after an app restart. Start the session; if it is still empty, pick the window again in the source's properties. |
| An overlay stopped updating | It was minimised. Restore it; never minimise an overlay. |
| A green edge around the text | Raise the Chroma Key's **Similarity** slightly. |
| The overlay does not fill the canvas | It was not fitted. Right-click → Transform → **Fit to screen**. |
| Everything sits up and to the left (the clock short of the right safe line, the title bar high and off-centre, the lanes too high), or the title bar jumps between scenes | The source is not fitted to the canvas. On a 1920×1080 screen the app opens each overlay smaller (about 1780×1001), so an unfitted source fills only part of the canvas, anchored at the top left, and sources scaled by hand differ from each other. Select each overlay source and **Fit to screen** (Ctrl+F). **Edit Transform** should then show the same scale on every overlay (1.0 at full size, about 1.079 on a 1080p screen). |
| Text looks a little soft | The screen could not fit the overlay at full 1920×1080 size, so it opened smaller and OBS scales it up. A monitor with room for a 1920×1080 window (or a second monitor at 100 % scaling) gives a 1:1 picture. |
