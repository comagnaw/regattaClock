# Finish clock running from the captured start time: investigation

Could the finish timer's Clock window (primary FT or secondary FT) open already running, timed from the start the start timer (PST or SST) captured? If so, the finish timer would no longer have to press **Start** at the finish line. This doc maps how the Clock works today, the workflow paths and corner cases a change would have to cover, the clock-skew and CPU questions, and a recommended shape for the feature.

**Status:** decided and built (2026-12-16). The team chose **Model A**, extended so the display keeps running race time after the first finish. The decisions are below, and the shipped behaviour is in [persona-plan.md](persona-plan.md) §9 item 5. The three findings were fixed first (PR #182). Model B is not planned. The rest of this doc is the investigation as written, kept for the reasoning.

## Decisions (2026-12-16)

- **Model A, not B.** First Finish (F2) still records the first boat; the race clock is display only.
- **Start is relabelled "First Finish (F2)"**, whether or not a race clock is running.
- **The race clock replaces the main display.** A caption underneath says what it counts from: "Race time - from start" before the first finish, "Race time" after.
- **After the first finish the display keeps running race time.** It does not reset to the time behind the winner. Splits stay as before: time since the first finish, on this machine's monotonic clock, so results and the published formats are unchanged. This answers open question 2.
- **No start known at First Finish:** the display counts from the first finish and jumps forward to race time once a start arrives that gives a plausible winning time. A typed winning time never moves it.
- **Start cleared or restored before the first finish:** the display follows it, and the caption says why; no confirmation (question 4).
- **No NTP on either machine:** the race clock still runs, captioned "unverified clock" (question 5).
- **Reopening an unapproved race with a recorded first finish:** the display resumes race time from the start. First Finish asks before replacing the recorded first finish, which fixes finding 3.
- **Compare Secondary headline:** the secondary's last boat's **Time**, which is what the primary's race-time display shows at Stop.
- **CPU:** the display ticker runs only while the display is counting, and repaints only when the shown time changes.

## The question

When a start timer is staffed, the race's start moment is already recorded in that team's `start.json`, normally well before the first boat reaches the finish. The Clock window could therefore show the race's elapsed time the moment it opens, or the moment the start arrives, instead of sitting at `00:00.0` until the finish timer presses Start.

The catch is that **Start is not only "start the clock"**. It is also the moment the first boat crosses the line, and that moment drives the winning time and every split. Any change has to keep capturing the first finish just as reliably.

## How the Clock works today

**Start does two jobs at once** (`startFunc`, `internal/clock/buttons.go:82`):

1. It starts a local stopwatch: `startTime = time.Now()`, which is monotonic, `isRunning = true`.
2. It records the **first boat across the line**:
   - lap row 0 gets place 1, split `00:00.0` and time `00:00.0` (`laps.firstLap`, `laps.go:91`);
   - `recordFirstFinish` (`persist.go:36`) writes `FirstFinishAt` plus the NTP-corrected clock reference to `finish.json`. That is the in-progress RaceResult which locks the start timer's row.

**What the display shows** (`startClockUpdate`, `clock.go:343`):

- Time since the first finish, not since the race start. A 100 ms ticker formats `time.Since(startTime)`; minutes wrap at 60 (`getElapsedTime`, `clock.go:367`).
- Each **Lap** (`buttons.go:105`, at most six rows) stores that elapsed value as the boat's split. Every split is time behind the winner.

**Winning time** (`deriveWinningTime`, `persist.go:111`):

- It is the corrected `FirstFinishAt` minus the corrected start-timer start.
- The value is rejected if it is ≤ 0 or > 30 minutes (`maxPlausibleRace`), and the note warns below 30 seconds.
- If the start hasn't arrived yet, the field shows "waiting for start time…". When the watcher delivers it, `UpdateStartTime` (`persist.go:183`) fills it in.
- A typed winning time is never overwritten.

**Each boat's time** is its split plus the winning time (`adjustTime`, `clock.go:479`).

**How the start reaches the finish timer:** the start timer's `start.json` is watched by `startWatcher` (`internal/regatta/persona_startup.go:575`), which calls `onPeerStartChanged` and then `UpdateStartTime` on every open clock. Each finish timer watches its own team's `start.json`, so PFT pairs with PST and SFT with SST.

- In cloud mode the file is polled every 2 s, on top of the sync vendor's own delay.
- `persona-plan.md` §2.2 already assumes the start may arrive **after** the race has finished.

So the running display is a **stopwatch from the first finish**. Only the winning time combines the two machines' clocks.

## Two ways to build it

### Model A: race-clock preview (display only)

- When a usable start is known and the race isn't being timed yet, the display runs from the start, styled and labelled differently (for example a "from start" caption).
- **Start/F2 keeps its meaning.** It records the first finish, and the display switches to today's stopwatch.
- Splits, times, the winning-time derivation, persistence and the Compare Secondary headline are all unchanged.

What it gives: the finish timer can see the race is under way and roughly how long it has run, and has no "is the clock even going?" moment.

What it doesn't give: Start must still be pressed.

### Model B: race-clock timing (Start becomes optional)

- When a usable start is known, the clock is **running from the start**, and **Lap/F4 captures every crossing, including the first**.
- The first Lap is the first finish: it writes `FirstFinishAt` exactly as Start does today. Splits are measured from that tap on the local monotonic clock, so later splits never depend on cross-machine time.
- The winning time is then known the instant the first boat crosses. It equals today's derived value, because it is the same subtraction.
- **Start stays as the fallback** whenever there is no usable start: no start timer staffed, the start not received yet, or the start rejected as implausible.

This is the model this doc's request describes, and it changes the operator workflow. Recommended path: **ship A first, then B**.

- A is low risk.
- During live testing, A lets the team compare the race-clock reading at F2 with the derived winning time, which shows whether cross-machine accuracy is good enough before B makes it load-bearing.

## Workflow paths and proposed behaviour

| Path | Today | Model A | Model B |
|---|---|---|---|
| No start timer staffed, or no start yet | Opens idle; Start works | Same | Same: Start is the path |
| Start arrives while the window is open, before the first finish | Status line updates | Display starts running from the start | Clock running; Lap captures the first finish |
| Start arrives **after** the first finish (§2.2) | Winning time fills in | Display stays on the stopwatch (no jump) | Same as A: the race was timed by Start |
| PST clears or restarts the race before the first finish | Status line updates | Display stops and returns to idle | Same; any lap rows taken (none expected) need a decision |
| PST restores a cleared start | Status line updates | Display resumes from the restored start (a visible jump) | Same |
| Implausible start (> 30 min old, or in the future because of skew) | Winning time not auto-filled | Display stays idle; the reason shows in the status line | Same: falls back to Start |
| Reopening an in-progress race (first finish recorded, rows not saved yet) | Reopens cleared; the stopwatch restarts on Start while `FirstFinishAt` keeps the first value (a known mismatch) | Show "in progress"; consider running the display from the recorded first finish | Resume timing from `FirstFinishAt`, which fixes the mismatch |
| Approved race reopened | Start disabled | No race clock | No race clock |
| Clear on an approved race (`skipAutoWinningTime`) | Winning time stays manual this session | No race clock this session | Start only, this session |
| Winning time typed by hand | Never overwritten | Unchanged | Unchanged; the race-clock value is only a suggestion |
| DQ, EXH, DNF, DNS | Times kept for DQ/EXH, blanked for DNF/DNS | Unchanged | Unchanged |
| Cancelled race | Time Race disabled | Unchanged | Unchanged |
| Primary vs secondary FT | Each derives from its own team's start | Same pairing | Same pairing; an unstaffed SST means the SFT uses Start |
| Same race opened twice | Possible today (see the findings below) | Must be fixed first | Must be fixed first |

## Clock-skew and time-base risks

The display would become `timesync.Ref().Corrected(time.Now()) − rec.Clock.Corrected(StartedAt)`. That is the formula [new/streamer.md](new/streamer.md) already specifies for the planned Streamer wall clock. Today only the winning time depends on cross-machine time; a race clock would put that dependence on screen.

- **Uncorrected skew is invisible.** If NTP is pending or unreachable on both machines, both offsets are 0, so real skew goes undetected and no banner fires (`checkSkew`, `persist.go:241`). The display would just be wrong by the skew. The `WrittenAt` fallback check in `persona-plan.md` §2.1 has not been built.
- **The offset re-measure steps the display.** `timesync` re-measures every 15 minutes (`DefaultInterval`). Freeze the `ClockRef` when the race clock starts, and compute from a monotonic base after that:
  - `raceStartLocal = now − (corrected(now) − correctedStart)`, captured once;
  - then `time.Since(raceStartLocal)` on every tick.
  This also makes the display immune to sleep/wake and wall-clock changes, as today's stopwatch is.
- **The display wraps at 60 minutes** (`% 60`). Harmless today. A stale start could show a believable wrong time, so the plausibility guard has to come before the display, not only before the winning time.
- **Model B only:** splits stay on the local monotonic clock, measured from the first Lap, so skew affects the winning time exactly as it does today and nothing more.

## CPU

**What it costs today:**

- Every open Clock window runs a 100 ms ticker for **the life of the window**, including while idle. That is ten wake-ups a second that do nothing.
- While running, each tick does one `fyne.Do` plus one `canvas.Text.Refresh()` per window. Nothing pauses for hidden or minimised windows.

**What a race clock adds:** the same per-tick refresh, starting when the start is known instead of at the first finish. For a 2 km race that is typically 6–8 extra minutes per open window. One text object at 10 Hz is small, even on modest Windows laptops, and the ticker is already awake. No measurable impact is expected for one or two open windows.

**Cheap mitigations, worth doing with either model:**

- Refresh only when the shown tenth-of-a-second digit changes. It always does at 10 Hz, so keep the 100 ms ticker but skip the refresh when the text is unchanged, which matters while idle or stopped.
- Stop the ticker while the clock isn't running, and start it on Start or when a race clock begins. That removes the idle wake-ups altogether.
- If several clocks are open at once, use one shared ticker for all of them.

Measure before and after with the OS activity monitor on a Windows test laptop while 2–3 Clock windows are open.

## Findings to fix regardless of this feature

1. **Data race on clock state.** `isRunning` and `startTime` are written on the UI thread and read on the ticker goroutine without synchronisation. `clock_test.go:47-55` works around it. A watcher-driven start would add another shared field, so guard these (an atomic, or a mutex on `clockState`) first.
2. **The same race can open in two Clock windows.** Time Race isn't disabled while that race's clock is open. A second click overwrites `openClocks[n]`. When either window closes, the other is orphaned and stops getting start-time and schedule updates. Fix by focusing the existing window, as Referee Approval and View Results already do.
3. **Reopening an in-progress race restarts the stopwatch, but `FirstFinishAt` keeps the first press.** The winning time and the new splits then measure from different moments. Model B fixes this naturally. Without Model B, at least warn when Start is pressed on a race that already has `FirstFinishAt`.

## Implementation outline (Model A, then B)

- **`internal/clock/clock.go`**
  - Add a `raceClock` state: frozen `ClockRef` and a monotonic race-start base.
  - Make the ticker render the race clock when there's no first finish yet.
  - Fix the data race (finding 1) and add the refresh-on-change and idle-ticker mitigations.
- **`internal/clock/persist.go`**
  - `UpdateStartTime` and rehydrate start or stop the race clock, using a shared plausibility check that `deriveWinningTime` reuses.
  - Model B: `lapFunc` records the first finish on the first tap when the race clock is live.
- **`internal/clock/buttons.go`**
  - Model A: Start switches the display to the stopwatch.
  - Model B: Start's label and role become the fallback, and the Start guard accounts for the race clock.
- **`internal/regatta/start_timing.go` and `timer_races.go`:** no duplicate Clock windows (finding 2).
- **`internal/common`:** the race-clock caption and status text. Any styled label comes from an `internal/text` factory (AGENTS.md).
- **Tests:**
  - start arrives before, during and after the first finish;
  - clear and restore;
  - an implausible start;
  - an offset re-measure doesn't move the display;
  - rehydrate of an in-progress race;
  - no second window;
  - Model B: lap-as-first-finish writes the same `FirstFinishAt` and winning time as Start.
- **Docs:** `race-state-machine.md` (an "On the Water" display), `persona-plan.md` §9 (Finish Timer clock), and the FT entry in `personas/README.md`.

**Ordering:** no blockers. Findings 1 and 2 should land first, and Model A could follow straight after. Model B should wait until A has been through a live test.

## Open questions

1. **Model A only, or A then B?** B removes the Start press but changes a habit the finish timers rely on. Should B be on for every race, or switched on per regatta or per machine (a preference)?
2. **What should the display show after the first finish?** Today's stopwatch (time behind the winner), or keep the race time running? Keeping race time would change what the Compare Secondary headline means (`compare.go:169`).
3. **How should the race clock look?** A different colour or caption so it's never mistaken for the stopwatch? Or a second, smaller line under the main display instead of replacing it?
4. **What happens when a start is cleared or restored mid-display?** Show a jump, or make the finish timer confirm?
5. **Should the race clock be disabled when skew can't be measured** (NTP unavailable on either machine), or shown with a warning?
