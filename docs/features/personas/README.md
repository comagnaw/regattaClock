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
| Executive | `executive` | Regatta Director, Awards (and future non-timing officials — e.g. the result-publishing personas assessed in [future-result-driven-persona.md](future-result-driven-persona.md)) |
| Primary | `primary` | Primary Start Timer + Primary Finish Timer |
| Secondary | `secondary` | Secondary Start Timer + Secondary Finish Timer |

Primary and secondary are independent ST/FT pairings for the same regatta. Timing data is keyed by team.

## Personas

| Persona | ID | Team | Challenge (example) |
|---------|----|------|---------------------|
| Regatta Director | `rd` | Executive | `rc-rd` |
| Awards | `awd` | Executive | `rc-awd` |
| Primary Start Timer | `pst` | Primary | `rc-pst` |
| Secondary Start Timer | `sst` | Secondary | `rc-sst` |
| Primary Finish Timer | `pft` | Primary | `rc-pft` |
| Secondary Finish Timer | `sft` | Secondary | `rc-sft` |

### Regatta Director (RD)

- **Does:** Load / refresh schedule from an **origin** (Excel today; future web API) into `regattaSchedule.json` **only when normalized schedule content actually changes**; establish `regattaData`, keeping what the Heat Sheet says about each race and lane (advancement rule, seeds, exhibition boats, rowers' names) as printed, with a count of each in the import confirmation ([heat-sheet-metadata.md](../heat-sheet-metadata.md)); notice origin fingerprint changes, ignore no-op workbook saves; Apply meaningful updates on confirmation; view live progress; export; read the **primary team's** `start.json` + `finish.json` for the progress tree; open a read-only **View Results** window for any race whose primary-team result is approved (`store.HasOfficialResult`; a cancelled race has none), showing the exact OOF/Place/Split/Time/School/Info grid the Referee Approval window showed — shared with Awards below, see [race-state-machine.md](closed/race-state-machine.md#whats-next-for-not-yet-built-personas).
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

## Startup (high level)

1. On the one picker, press your persona's button and enter its challenge code in the prompt. Personas are grouped into **Timers** (the four timing personas), **Media**, and **Admins** (the `executive` team — Regatta Director and Awards) tabs. Media (Social Media / Streaming / Register Results) and Developer are greyed-out placeholders for personas not built yet. The Director may instead take the "resume as director" shortcut below the tabs when it was the last persona used.
2. Select `regattaData` and confirm title / date / schedule. Choosing "Regatta Director" always lands on Set Regatta Directory / Load Excel File (it does not auto-restore); the Director points at a directory and imports Excel, confirming the parsed metadata before the schedule is written. Only the "resume as director" shortcut reopens the previous regatta directly.
3. **Any persona other than the Regatta Director** (a timer, or Awards): if the schedule's date is already in the past (read in the host's timezone), a second confirmation warns that this is an already-run regatta before the session starts. An empty or unrecognised date skips this check.
4. Show the role-specific race tree.

## Privilege summary

| Action | RD | AWD | ST | FT |
|--------|----|-----|----|----|
| Write schedule (`director/regattaSchedule.json`) | yes | no | no | no |
| Write start times (own team) | no | no | yes | no |
| Write finish results (own team) | no | no | no | yes |
| Read schedule | yes | yes | yes | yes |
| Read start times | primary team | primary team | own | own team |
| Read finish results | primary team | primary team | no* | own team + secondary (primary FT, read-only)** |
| Start Time / Clear / Restore UI | no | no | yes | no |
| Time Race / clock UI | no | no | no | yes |
| Progress-only race tree | yes | yes | — | — |
| View Results (read-only approved-result grid) | yes | yes | no | no |

\*ST does not need finish results for its job.
\**The primary FT mirrors `timing/secondary/finish.json` read-only for the
Compare Secondary window; it never writes it.
