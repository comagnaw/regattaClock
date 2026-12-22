# regattaClock

![GitHub Release](https://img.shields.io/github/v/release/comagnaw/regattaClock) ![GitHub License](https://img.shields.io/github/license/comagnaw/regattaClock) ![Go version](https://img.shields.io/github/go-mod/go-version/comagnaw/regattaClock)

<!-- markdownlint-disable MD033 -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="internal/assets/images/RegattaClockBanner.svg">
  <img alt="Regatta Clock" src="internal/assets/images/RegattaClockBanner-onlight.svg" width="520">
</picture>
<!-- markdownlint-enable MD033 -->

**regattaClock** is an open-source application for collecting and publishing race
times at rowing regattas run by organizations with limited timing infrastructure.
It is written in Go and uses the [fyne.io](https://fyne.io/) toolkit for its user
interface. The project is in alpha: time collection works; results publishing is a
work in progress.

## Why regattaClock exists

Some rowing organizations do not have a cohesive system for capturing start and
finish times across the race course. regattaClock is built for that environment.
It is run at the finish line: operators record when each boat crosses, the referee
provides the official winning time, and the application back-calculates every
boat's time and produces a result that officials can review, approve, and publish.

## How a regatta is run

Several operators share one regatta folder — on a local network share or a
cloud-synced folder — and each runs regattaClock as a single **persona**:

![Race tree](docs/img/race-tree.png)

- **Regatta Director** — sets up the shared regatta folder, imports and owns the
  race schedule, and watches the primary team's live progress. Does not time
  races.
- **Start Timer** — records each race's start time. Runs as a primary operator
  plus an independent **secondary** operator as a backup.
- **Finish Timer** — runs the finish-line clock and enters the referee's winning
  time and the order-of-finish. The **primary** Finish Timer's result becomes the
  official result on **Referee Approval**; the **secondary** Finish Timer keeps an
  unapproved backup. The primary Finish Timer can open a read-only **Compare
  Secondary** window showing the secondary team's result for the same race side
  by side, and reconcile any difference into its own result.
- **Awards** — a read-only viewer for the awards table: the same primary-team
  progress tree the Regatta Director sees, with a **View Results** button per
  race (once approved) opening the exact result grid the referee saw, for
  transcribing places without touching a timing clock or the schedule.
- **Streamer** — for the machine running OBS for a live stream: the same
  read-only progress tree, with buttons on each race that put it on air
  in full-screen overlays OBS captures, one per broadcast scene, each
  laid out inside the broadcast safe area under the regatta's title: a
  **race overlay** with the race clock and the race's **lane
  assignments** (the clock waits at zero and starts itself with the
  race), a **results overlay** with its approved results in the web
  results layout, an **intermission overlay** with the break message,
  the time of day and a **results slideshow** that cycles every approved
  result, and a **title overlay** for the opening title page. The title
  and break message are typed in a **Broadcast** panel on the race tree,
  so no OBS text source needs editing on race day. All are white on
  broadcast chroma green, so one chroma key works for every overlay. It
  writes no regatta file.

Every persona reads the one shared schedule and writes only its own file, so the
teams never overwrite each other's work. Additional personas — for social media
and results publishing — are planned.

## The finish-line clock

The Finish Timer opens a race clock and selects **First Finish** (F2) when the
first boat crosses the line, **Lap** (F4) as each remaining boat crosses, and
**Stop** once the course is clear — capturing a split for every boat. Once the
Start Timer has recorded the race's start time, the clock's display runs race
time from that start, so the Finish Timer can see the race is under way before
any boat arrives. regattaClock combines the start time with the **First Finish**
click to pre-fill an initial **winning time** (the elapsed time of the
first-place boat); the operator overwrites this with the referee's **official**
time when it is given. regattaClock then calculates every boat's finish time from
the winning time and the splits. The operator enters the **order-of-finish**, one
lane number per place. Every captured detail — the splits, the winning time, and
the order-of-finish — stays editable by the Finish Timer after the clock has
stopped, so the results can be corrected against feedback from the course before
the race is reviewed, approved, and published as an official result. In the rare
**dead heat**, the operator sets the lower boat's place to **Dead Heat (tie with
boat above)**: the two boats share the place, and the boats behind skip it
(2, 2, 4). The captured split is left as it is, for the operator to edit by hand.

The primary Finish Timer can also open **Compare Secondary** — an independent,
read-only window rendering the secondary team's committed result for the same
race in the same layout, so the two can be checked side by side and any
difference re-keyed into the primary result.

![Finish-line clock](docs/img/finish-line-clock.gif)

## The race schedule

The schedule input today is an Excel workbook (`.xlsx`, or macro-enabled `.xlsm`),
because the organization regattaClock was first built for organizes its race
information in spreadsheets; a structured or API-based input may come later.
regattaClock reads the worksheet named **Heat Sheet**, or the first worksheet if
the workbook has no sheet by that name, and derives the regatta title, date, and
each race's boat class, flight/heat, and lane assignments from its layout — never
a results-shaped worksheet, which mixes in result columns the RD's ingest has no
business reading. The Regatta Director imports the workbook once into the shared
folder; timers then read the shared schedule, never the workbook itself.

![Example schedule](docs/img/example-schedule.png)

Sample workbooks for both supported formats — `.xlsx` and macro-enabled `.xlsm`
— are in [examples/](examples/).

## Downloading and verifying

Builds are attached to each [GitHub release](https://github.com/comagnaw/regattaClock/releases):

- **macOS** — `regattaClock-<version>-macos-universal.dmg` (Intel + Apple
  Silicon). Not yet notarized, so Gatekeeper needs a one-time
  System Settings → Privacy & Security → **Open Anyway**.
- **Windows** — `regattaClock-<version>-windows-amd64-portable.zip` (unzip and
  run) or `regattaClock-<version>-windows-setup.exe` (per-user installer, Start
  Menu entry, uninstaller). Not yet code-signed, so SmartScreen shows a
  "Windows protected your PC" warning — **More info → Run anyway**. **amd64
  only** — there is no native ARM64 build. On an ARM-based Windows machine
  (e.g. Surface Pro X, Surface Pro 9 5G/11 with Snapdragon), this runs only
  under Windows' x64 emulation, which is untested with this app.

`regattaClock -v` prints the running build's version, commit, and build date.

Every release also carries a `SHA256SUMS` file and a GitHub build-provenance
attestation. Verify a download before running it:

```sh
# macOS / Linux
shasum -a 256 -c SHA256SUMS

# any platform, with the GitHub CLI
gh attestation verify <file> --repo comagnaw/regattaClock
```

```powershell
# Windows
(Get-FileHash .\regattaClock-<version>-windows-amd64-portable.zip -Algorithm SHA256).Hash
```

## Getting started

![Persona picker](docs/img/persona-picker.png)

1. Each operator opens regattaClock pointed at the shared regatta folder — a
   local network share or a cloud-synced folder (OneDrive, Google Drive).
2. Choose your persona from the picker and enter its **challenge**, a short access
   code. The challenge is either regattaClock's built-in default or a value your
   organization has configured — **confirm it with the Regatta Director or a
   regatta executive before your first session.**
3. Alternatively, an organization can assign a specific computer to a persona by
   hostname. That machine skips the picker and the challenge entirely.
4. The Regatta Director selects the shared folder and imports the schedule; the
   timers confirm the regatta and open their race view. A timer is warned first if
   the regatta's date has already passed.

## Configuration

![Configuration screen](docs/img/configuration.png)

The Configuration screen covers:

- the shared regatta folder;
- storage mode: local network share or cloud-synced folder;
- an optional persona config file (see below);
- logging and debug output;
- time-sync (NTP) servers;
- light or dark theme.

### Persona config file

An organization can point regattaClock at a single JSON file that pre-assigns
personas and/or sets its own challenge codes. Configuring every operator's machine
to use the same file keeps roles and codes consistent across the regatta — it is
recommended but not required. Without it, operators simply pick a persona and
enter its default challenge each launch.

```json
{
  "hosts": {
    "start-tent-pc": "pst",
    "finish-tower": "pft",
    "director-laptop": "rd"
  },
  "challenges": {
    "pst": "spring-start",
    "pft": "spring-finish",
    "rd": "spring-director"
  }
}
```

- **`hosts`** maps a computer's hostname to a persona ID (`pst`, `sst`, `pft`,
  `sft`, `rd`, `awd`). When the running machine matches, it skips the picker
  and the challenge entirely and goes straight to that persona.
- **`challenges`** replaces the built-in challenge code for a persona, so the
  picker accepts your organization's code instead.

Both sections are optional. If the file is missing or invalid, regattaClock falls
back to the normal persona picker. Full details are in
[docs/features/personas/persona-config-file.md](docs/features/personas/persona-config-file.md).

## Troubleshooting

**The app freezes right after entering a persona's challenge code, before the
folder picker appears (Windows).** This is almost always a stale or
disconnected mapped network drive on that machine — the folder picker builds
its list of drives before it shows, and Windows can hang for a long time (or
indefinitely) checking a mapped drive letter that is no longer reachable.
Disconnect or remove any mapped network drives that are not currently
connected (Windows Explorer → This PC, or `net use <drive>: /delete` at a
command prompt), then try again. This is a Windows/Fyne folder-dialog
behavior, not specific to a particular regattaData location.

## Documentation

Design notes live under [docs/features/](docs/features/); the multi-persona model
is in [docs/features/personas/](docs/features/personas/). See
[CONTRIBUTING.md](CONTRIBUTING.md) to build and run from source, and
[AGENTS.md](AGENTS.md) for AI-agent guidance.
