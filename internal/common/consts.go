package common

const (
	AppTitle    = "Regatta Clock"
	AppBundleID = "com.github.comagnaw.regattaClock"

	PrefRegattaDir  = "RegattaDir"
	PrefTheme       = "Theme"
	PrefLight       = "Light"
	PrefDark        = "Dark"
	PrefDebug       = "Debug"
	PrefLogging     = "Logging"
	PrefStorageMode = "StorageMode"
	PrefNTPServers  = "NTPServers"

	// PrefBroadcastOrganiser - the Streamer's broadcast organiser ("VASRA"),
	// kept for every regatta. PrefBroadcastFormat - its other broadcast
	// fields, kept per regatta. Args: store.RegattaKey, field.
	PrefBroadcastOrganiser = "BroadcastOrganiser"
	PrefBroadcastFormat    = "Broadcast.%s.%s"

	// PrefLastPersonaID - the persona ID chosen on the previous run. Only used
	// to offer the Regatta Director a "resume" shortcut on the picker; timers
	// always re-pick.
	PrefLastPersonaID = "LastPersonaID"

	// PrefLastRegattaRoot - the resolved regattaData root bound by the last
	// successful Start/Finish/Awards session (set in startSession). Offered as
	// a "load previous regatta" shortcut before the folder browser opens for
	// those personas (persona_startup.go startPersonaDirectory). The Regatta
	// Director has its own separate resume mechanism via PrefRegattaDir /
	// PrefLastPersonaID.
	PrefLastRegattaRoot = "LastRegattaRoot"

	// PrefPersonaConfigFile - absolute path to an optional deployment JSON
	// (internal/personacfg) that pins this host to a persona (skipping the
	// picker) and/or replaces the built-in challenge codes. Chosen on the
	// Configuration screen; blank means the normal persona picker.
	PrefPersonaConfigFile = "PersonaConfigFile"

	// PrefResultsDir - the folder the Primary Finish Timer publishes the
	// results workbook into (internal/regatta publish_results.go). A
	// per-machine path, deliberately not in regattaSchedule.json: the
	// published drive is separate from regattaData and mounts differently on
	// every machine (publish-destinations.md).
	PrefResultsDir = "ResultsDir"

	// StorageModeCloud / StorageModeSMB are the PrefStorageMode values. They
	// must stay equal to watcher.ModeCloud / watcher.ModeSMB (asserted by a test
	// in the watcher package); common stays a leaf and cannot import watcher.
	StorageModeCloud = "cloud"
	StorageModeSMB   = "smb"

	RegattaDataDir = "regattaData"

	// LegacyDataFile - the pre-persona single-blob schedule+results file at
	// regattaData/data.json. Read once by the migration into
	// director/regattaSchedule.json, then renamed aside.
	LegacyDataFile = "data.json"

	// LogsDir - subtree of RegattaDataDir holding per-persona event logs
	// (internal/applog). The persona phases nest this as logs/<team>/<role>-<host>.log;
	// today the single operator writes one flat file here.
	LogsDir = "logs"

	// HeatSheetName - the workbook worksheet the RD imports the schedule
	// from: race number, boat class, flight/heat, and lane assignments -
	// never results (see docs/features/personas/closed/schedule-data-model.md's
	// "Ingest source" section).
	HeatSheetName = "Heat Sheet"

	// ResultsSheetName, ResultsTitleSuffix, ResultsFileSuffix, and the
	// Results*Label constants are the published results workbook's copy -
	// the layout officials already recognize from the manual "Results"
	// worksheet (internal/publish/spreadsheet, publish-destinations.md).
	ResultsSheetName   = "Results"
	ResultsTitleSuffix = " Regatta Results"
	ResultsFileSuffix  = " Results.xlsx"
	ResultsRaceNumHead = "#"
	ResultsTimeHead    = "Time"
	ResultsRaceHead    = "Race"
	ResultsLaneHead    = "Lane %d"
	ResultsPlaceLabel  = "Place"
	ResultsSplitLabel  = "Split"
	ResultsTimeLabel   = "Time"

	EmptyString = ""

	ZeroTime = "00:00.0"

	Padding             = "                                              "
	HiddenFileFormatter = ".%s"
	ClockFormatter      = "%02d:%02d.%d"

	RaceDisqualification = "DQ"
	RaceDidNotFinish     = "DNF"
	RaceDidNotStart      = "DNS"
	// RaceExhibition - the place of an exhibition boat: it races and keeps
	// its time, but takes no place (heat-sheet-metadata.md).
	RaceExhibition = "EXH"
	// RaceScratched - the place shown for a scratched lane in the approval
	// grids and the web results page: no boat raced, so it has no result row.
	RaceScratched = "SCR"
	// RaceDeadHeat - the Place option that ties a boat with the placed boat
	// above it: both share the place, and the boats behind skip it (2, 2, 4).
	RaceDeadHeat = "Dead Heat (tie with boat above)"

	RaceOrderOfFinish = "OOF"
	RacePlace         = "Place"
	RaceSplit         = "Split"
	RaceTime          = "Time"
	RaceSchool        = "School"
	// RaceInfo - the approval grids' Info column: what tells a boat apart
	// from the others in its race (reader.RaceData.Qualifier).
	RaceInfo = "Info"

	// ClockTimingForFormat / ClockResultsZoneLabel - the accent-band headers that
	// split the race clock into its operator-controls zone and its results
	// readout, matching the race tree's column-header band. The Timing band reads
	// as one centred phrase - the regattaClock wordmark then this text - so it
	// doubles as the window's heading. Arg: the race title.
	ClockTimingForFormat  = "timing for %s"
	ClockResultsZoneLabel = "Results"

	// Compare Secondary - the primary finish timer's read-only side-by-side view
	// of the secondary team's committed result for the same race (compare.go).
	// The button toggles the pane; the pane never edits the SFT's data.
	CompareSecondaryButtonText = "Compare Secondary"
	CompareSecondaryHideText   = "Hide Secondary"
	CompareSecondaryBandFormat = "Secondary timer — %s"        // arg: race title
	CompareWindowTitle         = "Compare Secondary - Race %d" // arg: race number
	// CompareSkewNoteFormat - shown in the compare pane when the two timers'
	// machine clocks disagree by more than timesync.SkewWarnThreshold. Args:
	// primary machine, secondary machine, offset delta.
	CompareSkewNoteFormat = "%s and %s clocks differ by %s — the times below may be off by that much. Reconcile with care."

	RefereeButtonText   = "Referee Approval"
	RefereeApproveTitle = "Referee Approval - Race %d"

	EditPlaceTitle = "Edit Place %d"

	SaveSkippedTitle   = "Save Skipped"
	SaveSkippedMessage = "Regatta data could not be saved, so this session will not be restored on the next start.\n\n%s"

	BannerResourceName = "RegattaClockBanner.svg"

	// Regatta Director setup view (internal/regatta regatta.go / config.go). Two
	// steps on one screen, each filling in with a check mark, the parsed regatta
	// details and the chosen path; Start Regatta ungates once both are done. The
	// welcome banner carries the app name, so the steps need no title above them.
	SetupExcelStepText       = "Step 1  —  Load the Excel workbook that holds your regatta schedule."
	SetupExcelDoneText       = "Step 1  —  Regatta schedule loaded  ✓"
	SetupExcelFilePathLabel  = "Loaded from:"
	SetupSaveDirStepText     = "Step 2  —  Choose the folder where regatta data is saved."
	SetupSaveDirDoneText     = "Step 2  —  Save location set  ✓"
	SetupSaveDirPathLabel    = "Regatta data will be saved to:"
	SetupChangeDirButtonText = "Change…"
	SetRegattaDirTitle       = "Set regatta directory"
	SetupNeedSaveDirMessage  = "Choose where regatta data is saved before starting the regatta."

	// ConfirmImportedRegattaMessage - shown to the Regatta Director after an
	// Excel import, before the schedule is written. Deny returns to file
	// selection. Args: name, date, scheduled race count.
	ConfirmImportedRegattaMessage = "%s\n%s\nScheduled races: %d\n\nUse this as the regatta schedule?"
	// ConfirmImportedCapturedFormat - added to the confirmation when the Heat
	// Sheet carried advancement rules, seeds, exhibition boats or rowers' names.
	ConfirmImportedCapturedFormat = "\nAlso read from the Heat Sheet: %d advancement rules, %d seeds, %d exhibition boats, %d lanes with rowers' names."
	// ResumeDirectorFormat - picker shortcut label; arg is the regatta name.
	ResumeDirectorFormat = "Resume as Regatta Director — %s"

	// Reload Heat Sheet + the RegattaKey-mismatch guard (persona-plan.md 3b,
	// "A different regatta is not a schedule change"). internal/regatta
	// schedule_guard.go / loader.go / menu.go.
	ReloadScheduleTitle        = "Reload Heat Sheet"
	NoOriginRecordedMessage    = "No source workbook is recorded for this regatta. Use \"Load Regatta Data\" to pick one."
	ReloadFailedMessage        = "Could not re-read the regatta workbook"
	ExistingScheduleUnreadable = "The schedule already in %s could not be read. Resolve it before importing.\n\n%v"
	DifferentRegattaTitle      = "Different regatta"
	// Args: on-disk name, on-disk date, workbook name, workbook date.
	DifferentRegattaBlockedMessage = "This workbook describes a different regatta:\n\n  on disk:  %s  (%s)\n  workbook: %s  (%s)\n\nThis folder already holds timing data for the regatta on disk. Point the Regatta Director at a fresh regatta folder, or archive this folder's director/ and timing/ data yourself, then import again."
	// Args: on-disk name, on-disk date, workbook name, workbook date, old RegattaKey.
	DifferentRegattaReplaceMessage = "This workbook describes a different regatta:\n\n  on disk:  %s  (%s)\n  workbook: %s  (%s)\n\nNo timing data has been recorded here yet. Replace the schedule? The current one is kept as regattaSchedule.%s.json."

	// Origin-refresh banner (persona-plan.md 3b step 5). The RD polls the source
	// workbook; a change to the schedule *content* (not just the file) raises
	// this. Apply is how the RD pushes a heat sheet edit to regattaData, so the
	// text names it. Arg: a short summary of what changed.
	ApplyButtonText           = "Apply"
	OriginChangedBannerFormat = "The heat sheet has changed: %s. Click Apply to push it to regattaData and every timer, or Dismiss to ignore it."
	OriginUnchangedMessage    = "The heat sheet has not changed the schedule."

	// Shown when the regatta workbook cannot be read because another program -
	// on Windows, almost always Excel with the workbook open - holds it. That
	// can be Excel on this computer or, for a workbook on a network share,
	// on another one, so the text does not assume which.
	// OriginLocked*BannerFormat is the RD-tree banner the origin poll raises
	// (it clears itself once a poll can read the file again);
	// WorkbookLocked*Format is the import / Reload Heat Sheet error. The "By"
	// variants are used when Excel's owner file names who has it open
	// (reader.ExcelLockOwner). Args: the workbook's file name[, the user].
	OriginLockedBannerFormat   = "The regatta workbook %s is open in Excel - on this computer or another one using the same folder - so changes saved there can't be read yet. They will be picked up automatically once it is closed."
	OriginLockedByBannerFormat = "The regatta workbook %s is open in Excel by %s, so changes saved there can't be read yet. They will be picked up automatically once it is closed."
	WorkbookLockedFormat       = "The regatta workbook %s is open in Excel - on this computer or another one using the same folder. Close it there and try again."
	WorkbookLockedByFormat     = "The regatta workbook %s is open in Excel by %s. Close it there and try again."

	NumScheduledRacesTitle = "Scheduled Races: %d"

	// TreeRegattaKey / TreeScheduledRacesKey / TreeDateKey / TreeRoleKey - the
	// race-tree details panel's four "Key:" labels, rendered as their own
	// right-aligned column so the colons line up against a left-aligned value
	// column regardless of how long each key is (treeTitle in races.go).
	TreeRegattaKey        = "Regatta:"
	TreeScheduledRacesKey = "Scheduled Races:"
	TreeDateKey           = "Date:"
	TreeRoleKey           = "Role:"

	WindowTitleFormat = "%s — %s"

	// ClockWindowTitleFormat - the race-clock window's OS title bar before the
	// persona is known. Once it is, the role is appended via WindowTitleFormat.
	// Arg: race number.
	ClockWindowTitleFormat = "Race %d Clock"

	// ResultsWindowTitleFormat - the Director/Awards read-only results window's
	// OS title bar. Arg: race number.
	ResultsWindowTitleFormat = "Race %d Results"

	// Streamer (STM) on-air windows. Each title is fixed for the whole session
	// and unique, because OBS Window Capture finds a window by its title first
	// and every window in the app shares one class and executable. Shown via
	// WindowTitleFormat after AppTitle. Each overlay draws a broadcast
	// scene's whole layout (docs/features/personas/streamer-overlays.md).
	OnAirRaceOverlayTitle         = "Race Overlay"
	OnAirResultsOverlayTitle      = "Results Overlay"
	OnAirIntermissionOverlayTitle = "Intermission Overlay"
	OnAirTitleOverlayTitle        = "Title Overlay"

	// The Streamer's Broadcast panel: the stream's title (organiser, regatta,
	// date) and the intermission's break message. BroadcastPanelTitleFormat
	// heads the collapsed panel with the title bar as it reads. Arg: the
	// title bar.
	BroadcastPanelTitleFormat = "Broadcast: %s"
	// ShowClockLabel - the Streamer's global toggle for the Race Overlay's
	// running clock and winning-time line.
	ShowClockLabel                = "Show Clock"
	BroadcastOrganiserLabel       = "Organiser"
	BroadcastOrganiserPlaceholder = "e.g. VASRA"
	BroadcastRegattaLabel         = "Regatta"
	BroadcastDateLabel            = "Date"
	BreakReasonLabel              = "Intermission"
	BreakResumeLabel              = "Resuming at"
	BreakResumePlaceholder        = "13:37"
	BreakResumeInvalid            = "Use 24-hour HH:MM, e.g. 13:37"
	// BreakResumeLayout - a resume time as typed and shown, 24-hour.
	BreakResumeLayout = "15:04"
	// The intermission reasons offered; the STM may type any other.
	BreakReasonScheduled = "Scheduled Break"
	BreakReasonWeather   = "Weather Delay"
	// OverlayBreakResumeFormat - the break message with a resume time,
	// "Scheduled Break - Resuming at 13:37". Args: reason, time.
	OverlayBreakResumeFormat = "%s - Resuming at %s"

	// InfoSeedFormat - the seed part of the Info a regatta audience sees
	// (reader.EntryInfo: the Streamer's windows and the web results). Arg: seed.
	InfoSeedFormat = "Seed %d"
	// OnAirLane is the results window's Lane column heading.
	OnAirLane = "Lane"

	// OnAirLaneFormat - one lane-assignment line, "1  Robinson". Args: lane,
	// school. OnAirLaneNoteFormat is appended when the lane has a status or
	// Info: "3  Robinson (SCR)", "4  Oakton (EXH · B boat)". Arg: the notes.
	OnAirLaneFormat     = "%d  %s"
	OnAirLaneNoteFormat = " (%s)"
	// OnAirWinningTimeFormat - the line under the Streamer's running wall
	// clock once the first boat is in. Arg: winning time ("07:01.2").
	OnAirWinningTimeFormat = "Winning Time %s"
	// OverlayTitleSeparator joins the overlay title bar's parts: "VSRC Day 2
	// Regatta - May 9th, 2026".
	OverlayTitleSeparator = " - "
	// OverlayDateFormat - the title bar's date, "May 9th, 2026". Args: month
	// name, day, the day's ordinal suffix, year.
	OverlayDateFormat = "%s %d%s, %d"
	// OverlayTimeOfDayLayout - the Intermission Overlay's time of day,
	// 24-hour as everywhere in the app ("13:37:05").
	OverlayTimeOfDayLayout = "15:04:05"

	// Streamer race-tree buttons: Show / Clear Race toggles the Race
	// Overlay's clock and lanes between this race and blank; Show /
	// Clear Results toggles the Results Overlay.
	ShowRaceButtonText     = "Show Race"
	ClearRaceButtonText    = "Clear Race"
	ShowResultsButtonText  = "Show Results"
	ClearResultsButtonText = "Clear Results"

	// OnAirSwitchTitle / OnAirSwitchFormat - confirm before an on-air window
	// changes from one race to another. Args: window name, shown race, new
	// race. OnAirRaceSwitchFormat is the same for the Race Overlay, whose
	// clock and lanes change together. Args: shown race, new race.
	OnAirSwitchTitle        = "Switch On-Air Race?"
	OnAirSwitchFormat       = "%s is showing Race %d. Switch to Race %d?"
	OnAirRaceSwitchFormat   = "The Race Overlay is showing Race %d. Switch the clock and lanes to Race %d?"
	OnAirSwitchConfirmText  = "Switch"
	OnAirResultsHeldFormat  = "Results Overlay: Race %d is no longer approved. The overlay is holding the last approved result until you clear it or switch races."
	OnAirLanesMissingFormat = "Race Overlay: Race %d is no longer on the schedule. The overlay is holding its last lanes until you clear it or switch races."

	ConfigTitle   = "Configuration"
	LoadDataTitle = "Load Regatta Data"
	// VersionTitle is both the menu label and the title of the build-info window.
	VersionTitle = "Version"

	// Race-tree column headers (internal/regatta races.go / timer_races.go),
	// left to right: Num, Scheduled Time, Entries, Event, then the role's
	// action and the Restarts/Start Time/Winning Time/Status cluster.
	ColNum           = "Num"
	ColScheduledTime = "Scheduled Time"
	ColEntries       = "Entries"
	ColEvent         = "Event"
	ColStartTime     = "Start Time"
	ColStatus        = "Status"
	ColRestarts      = "Restarts"
	ColWinningTime   = "Winning Time"

	// Role-aware timer race tree (internal/regatta timer_races.go / start_timing.go).
	StartTimeButtonText      = "Start Time"
	ClearButtonText          = "Clear"
	RestartRaceButtonText    = "Restart Race" // clearBtn once a start already exists - same action, reads as a restart
	RestoreButtonText        = "Restore"
	ClearApprovedRaceTitle   = "Discard the approved result?"
	ClearApprovedRaceMessage = "Race %d was already approved with winning time %s. Clearing it now will discard that approved result so it can be re-timed. This should be rare - are you sure?"
	NoStartTimeText          = "—"
	WaitingForStartText      = "awaiting start"          // FT race-tree Start Time cell before the peer start lands (fits the start-time column)
	StartNotCollectedText    = "no start time"           // FT race-tree Start Time cell once a result is saved/approved and no start was recorded
	WaitingForStartTimeText  = "waiting for start time…" // FT clock winning-time placeholder until the ST start lands
	StartTimeDisplayLayout   = "15:04:05.0"              // wall clock with tenths, as StartRecord.Display
	ClearStartTitle          = "Clear start time"
	ClearStartMessage        = "Clear the recorded start for race %d?"
	RestoreStartTitle        = "Restore start time"
	RestoreStartPlainMessage = "Restore the previously collected start time %s for race %d?"
	RestoreStartMessage      = "Replace the current start time %s with the previously collected %s for race %d?"
	WritesBlockedMessage     = "Recording is blocked because a timing file could not be read at startup. Resolve the file set aside for recovery and restart."

	// Schedule-conflict notices (persona-plan.md 3c). A schedule change that
	// touches a race with timing (or an open clock) never rewrites start.json /
	// finish.json - it only refreshes labels and raises these.
	ScheduleConflictMark = "⚠ " // row-title prefix while a conflict is unacknowledged

	// StaleLaneMapMark / StaleLaneMapLegend (persona-plan.md 3c item 4). A
	// persistent row-title mark on the RD and FT trees when a committed
	// RaceResult's stored LaneMapHash no longer matches the live schedule's -
	// i.e. results were entered against an earlier lane map. Survives a restart.
	StaleLaneMapMark             = "† "
	StaleLaneMapLegend           = "†  results were committed against an earlier lane map — reopen the race to review, then Save"
	ScheduleConflictStartBanner  = "Schedule updated for race %s - lane assignments changed. Recorded start times are unaffected."
	ScheduleConflictFinishBanner = "Schedule changed for race %s (scratch / lane reassignment). Review order of finish and results."
	ClockScheduleNoticeFormat    = "Schedule changed for race %d - lane labels refreshed. Lap times and order of finish are unchanged; review the highlighted lanes."

	// ClockSkewBannerFormat - persona-plan.md 2.1: a persistent, dismissible
	// banner shown on the FT clock when the two machines' measured offsets
	// disagree by more than timesync.SkewWarnThreshold. Args: FT machine, ST
	// machine, offset delta, FT offset, ST offset.
	ClockSkewBannerFormat = "Clock skew: %s and %s clocks differ by %s (offsets %s and %s). Winning times may be off by that much until the machines agree."
	DismissButtonText     = "Dismiss"

	// DirectorSkewBannerFormat - persona-plan.md 2.1 skew banner on the RD tree,
	// comparing the offsets stamped on the primary team's timing-file envelopes.
	// Args: machine A, machine B, offset delta.
	DirectorSkewBannerFormat = "Clock skew: %s and %s differ by %s. Primary-team race times may be off by that much."

	// DirectorStaleBannerFormat - persona-plan.md 9 staleness indicator: no
	// timing file has been written for a while. Arg: age of the freshest write.
	DirectorStaleBannerFormat = "No timing updates in %s. The regatta may have stalled, or a timer's machine is offline."

	// JournalRetryingBannerFormat - persona-plan.md 13 local write-ahead
	// journal: shown on a timer's race tree while journal.Manager is retrying
	// a write the shared regatta folder hasn't accepted yet. Arg: how long the
	// write has been queued.
	JournalRetryingBannerFormat = "Your times are saved on this computer. The shared regatta folder hasn't been reachable for %s — they'll sync automatically once it is."
	RetryNowButtonText          = "Retry Now"

	// Winning-time helper note under the FT clock's Winning Time field
	// (persona-plan.md 2.1). The derived value only pre-fills; the referee's
	// time always overrides. These say where the number came from, or why there
	// is none.
	WinningTimeDerivedNote  = "Auto-filled from the start timer. The referee's official time overrides this."
	WinningTimeWaitingNote  = "Waiting for the start timer to record a start time for this race…"
	WinningTimeTinyNote     = "Auto-filled %s - the start time and first finish are seconds apart. Verify the start timer or enter the referee's time."
	WinningTimeStaleNote    = "Auto winning time skipped: the recorded start time is about %s old. Enter the referee's time."
	WinningTimeNegativeNote = "Auto winning time skipped: the start time is %s later than the first finish (clock skew?). Enter the referee's time."

	// FT clock race-clock caption, under the stopwatch display
	// (finish-clock-from-start-investigation.md). Empty while the display is
	// idle. With a usable start-timer start the display runs race time; with
	// none it can only count from the first finish.
	RaceClockFromStartCaption       = "Race time - from start"
	RaceClockCaption                = "Race time"
	RaceClockFirstFinishCaption     = "Time since first finish"
	RaceClockAwaitingStartCaption   = "Time since first finish - waiting for start time"
	RaceClockRecordedCaption        = "Race time - first finish already recorded"
	RaceClockStartClearedCaption    = "Start time cleared by the start timer"
	RaceClockStartUnusableCaption   = "No race clock: the start time is %s"
	RaceClockStartFutureReason      = "in the future (clock skew?)"
	RaceClockStartStaleReason       = "more than 30 minutes old"
	RaceClockUnverifiedSuffix       = " - unverified clock"
	FirstFinishTimeFormat           = "15:04:05.0"
	ReplaceFirstFinishTitle         = "First Finish Already Recorded"
	ReplaceFirstFinishMessageFormat = "A first finish for race %d was already recorded at %s.\n\nRecord a new first finish from the moment you pressed First Finish? The earlier one is replaced, and the winning time is worked out again."

	// FT clock commit-status line, under the approval panel. Its text is
	// store.TeamState.DisplayText for every state except Saved/Approved,
	// which use these formats instead: "<state> on <time> by <host>". The
	// primary FT's Close button stays disabled until the state leaves
	// Approved's precursors.
	CommitStatusSavedFormat    = "Saved on %s by %s"
	CommitStatusApprovedFormat = "Approved on %s by %s"
	CommitStatusTimeFormat     = "Mon, 02 Jan 2006 15:04:05 MST" // time.RFC1123
	CommitStatusUnknownHost    = "unknown host"

	// Persona picker (internal/regatta persona_startup.go). The Welcome screen
	// groups personas into tabs; pressing a persona's button asks for its
	// challenge code in a small dialog. Media/Developer are disabled placeholders
	// for personas that do not exist yet.
	PersonaPickerPrompt         = "Choose your persona."
	PersonaChallengeTitle       = "Challenge for %s"
	ContinueButtonText          = "Continue"
	ChallengeFieldLabel         = "Challenge code:"
	PersonaTabTimers            = "Timers"
	PersonaTabMedia             = "Media"
	PersonaTabAdmins            = "Admins"
	PersonaPlaceholderNote      = "Greyed-out personas are planned for a future release."
	PersonaSocialMediaLabel     = "Social Media"
	PersonaRegisterResultsLabel = "Register Results"
	PersonaDeveloperLabel       = "Developer"
	SelectRegattaFolderTitle    = "Select the shared regatta folder"
	UseThisFolderText           = "Use This Folder"
	ChallengeMismatchMessage    = "That challenge code does not match the selected persona."
	NotRegattaDataDirMessage    = "Choose the shared regatta folder - the one that contains a regattaData folder (or regattaData itself)."
	ScheduleUnreadableMessage   = "Could not read the regatta schedule in that directory"
	ConfirmRegattaTitle         = "Confirm regatta"
	ConfirmRegattaMessage       = "%s\n%s\nScheduled races: %d\n\nTime this regatta?"

	// Soft-load of the last regattaData folder used by a Start/Finish/Awards
	// persona (PrefLastRegattaRoot, persona_startup.go startPersonaDirectory /
	// confirmPreviousRegatta). Offered before the folder browser opens.
	ConfirmPreviousRegattaTitle   = "Load previous regatta?"
	ConfirmPreviousRegattaMessage = "%s\n%s\nScheduled races: %d\n\nSaved in: %s"
	LoadPreviousRegattaButtonText = "Load Previous Regatta"
	ChooseAnotherFolderButtonText = "Choose a Different Folder"

	// Deployment persona config (internal/personacfg + internal/regatta
	// persona_config.go). An organisation points the app at a JSON file on the
	// Configuration screen; it can pin a host to a persona (skipping the picker)
	// and/or replace the challenge codes. Every load failure is non-fatal - the
	// picker is the fallback - and "Switch Persona" on every menu re-opens it.
	PersonaConfigRowLabel                 = "Persona Config:"
	PersonaConfigChangeButtonText         = "Change Persona Config"
	PersonaConfigLoadFailedFormat         = "The deployment persona config could not be loaded, so the normal persona picker is being used.\n\n%s"
	PersonaConfigLoadedTitle              = "Persona config loaded"
	PersonaConfigLoadedFormat             = "Loaded - %d host assignment(s), %d challenge override(s).\n\nA host assignment applies at the next launch or via Switch Persona."
	PersonaConfigInvalidTitle             = "Persona config not loaded"
	SwitchPersonaMenuLabel                = "Switch Persona..."
	SwitchPersonaConfirmTitle             = "Switch persona?"
	SwitchPersonaConfirmMessage           = "The current session will close and the persona picker will re-open. Open race-clock windows are left as they are."
	AssignedPersonaBannerFormat           = "You are set up as %s on this computer."
	AssignedPersonaSelectFolderButtonText = "Select regatta folder"
	AssignedPersonaSwitchNote             = "Wrong role for this machine? Use the " + AppTitle + " menu -> Switch Persona to choose a different one."

	// Results publishing - the Primary Finish Timer's per-race Publish button
	// and its results folder (internal/regatta publish_results.go,
	// publish-destinations.md).
	PublishButtonText = "Publish"
	// The optional school list (school_list.go).
	SchoolListLabel           = "School list"
	SchoolListIntro           = "Optional. A school list (JSON) names each school one way in the web results, and adds a renamed school's former name. The workbook and this app keep the Heat Sheet's names."
	NoSchoolListText          = "None - school names publish as printed"
	ChooseFileButtonText      = "Choose File"
	SchoolListNotLoadedFormat = "The school list could not be loaded, so the web results were not written: %v"
	// Race notes (race_note.go).
	RaceNoteButtonText         = "Note"
	RaceNoteSetButtonText      = "Note ✓"
	RaceNoteTitleFormat        = "Race %d note"
	RaceNoteLabel              = "Note"
	RaceNotePlaceholder        = "Published with the race's results, e.g. Restarted after equipment failure in lane 3"
	RaceNoteNotRecordedMessage = "The race note could not be recorded. Try again in a moment."
	// Cancelling a race (cancel_race.go). The reason labels match the
	// results pages' wording.
	CancelRaceButtonText         = "Cancel Race"
	UncancelRaceButtonText       = "Un-cancel"
	CancelRaceTitleFormat        = "Cancel race %d"
	CancelRaceIntro              = "A cancelled race is published as cancelled, with the reason, in place of results. Any times already recorded are kept, unpublished, in case it is un-cancelled."
	CancelRaceReasonLabel        = "Reason"
	CancelRaceNoteLabel          = "Note"
	CancelRaceNotePlaceholder    = "Required for Other, e.g. Course blocked by a barge"
	CancelRaceConfirmText        = "Cancel Race"
	KeepRaceButtonText           = "Keep Race"
	UncancelRaceTitleFormat      = "Un-cancel race %d"
	UncancelRaceMessageFormat    = "Race %d is cancelled (%s). Un-cancel it so it can be timed?\n\nThe published results keep showing it as cancelled until it is approved and published again."
	CancelRaceNotRecordedMessage = "The race's cancellation could not be recorded. Try again in a moment."
	CancelledPrefix              = "Cancelled: "
	CancelWeatherLabel           = "Weather"
	CancelWaterLabel             = "Water / course conditions"
	CancelOtherLabel             = "Other"
	// Publish Schedule and its refresh (publish_schedule.go).
	PublishScheduleButtonText          = "Publish Schedule"
	RefreshPublishedScheduleButtonText = "Refresh Published Schedule"
	PublishedScheduleChangedBanner     = "The schedule has changed since it was published. Refresh the published schedule so the results show the current entries."
	PublishedButtonText                = "Published"
	RepublishButtonText                = "Re-publish"
	ChooseFolderButtonText             = "Choose Folder"
	LaterButtonText                    = "Later"
	PublishFailedTitle                 = "Results not published"
	PublishLockedFormat                = "%s could not be written - it may be open in another program (close it and try again), or the folder may be read-only."
	PublishForeignFormat               = "%s already exists and was not written by %s, so it was left untouched. Move or rename it, or choose a different results folder."
	PublishDestinationFormat           = "Publishing to %s is not available yet."
	PublishArchiveFormat               = "%s is a past-results archive file, so it was left untouched. Choose a different results folder (Configuration screen), or move that file."
	PublishOtherRegattaFormat          = "%s belongs to a different regatta, so it was left untouched. Choose a different results folder (Configuration screen), or move that file."

	// Results destination kinds (internal/publish/destinations,
	// publish-destinations.md) and the per-destination folder prompts.
	DestinationSpreadsheetLabel    = "Results workbook (Excel)"
	DestinationWebJSONLabel        = "Web results (JSON)"
	DestinationRegattaCentralLabel = "RegattaCentral"
	ResultsFolderPromptTitleFormat = "Results folder - %s"
	ResultsFolderTitleFormat       = "Select the folder for %s"
	ResultsFolderPromptFormat      = "Choose the folder %s is published to.\nThis is usually a separate drive from the regatta folder.\n\nYou can also set it later on the Configuration screen."
	PublishNoFolderFormat          = "No folder is set for %s, so it was not published."

	// The PFT's Publish Destinations dialog and Configuration summary
	// (internal/regatta publish_settings.go).
	PublishDestinationsTitle             = "Publish Destinations"
	PublishDestinationsButtonText        = "Publish Destinations..."
	PublishDestinationsIntro             = "Choose where this regatta's approved results are published. Publish writes every ticked destination."
	PublishDestinationsPFTOnlyMessage    = "Publish destinations are chosen in a Primary Finish Timer session, on the computer that publishes the results."
	PublishDestinationsNoneMessage       = "Tick at least one destination."
	PublishDestinationsNeedsFolderFormat = "Choose a folder for %s, or untick it."
	PublishSettingsNotRecordedMessage    = "The publish destinations could not be saved to this regatta's finish.json, so they were not changed."
	ComingSoonFormat                     = "%s (coming soon)"
	NoFolderChosenText                   = "No folder chosen"
	PublishSummaryRowLabel               = "Publishing:"
	PublishSummaryLineFormat             = "%s - %s"
	PublishSummaryNotPFT                 = "Set in a Primary Finish Timer session."
	PublishPartialFormat                 = "%s: %s"

	ConfirmResultsFolderFormat      = "Publish the %s for\n%s\n%s\n\nto this folder?\n%s\n\nThis is the last folder used on this computer - possibly for a previous regatta."
	ResultsFolderUnreachableFormat  = "The %s folder saved for this regatta cannot be reached:\n%s\n\nReconnect the drive and restart, or choose a different folder."
	ResultsFolderNotRecordedMessage = "The results folder could not be saved to this regatta's finish.json, so it was not changed."
	PublishLedgerUnreadableNote     = "The existing results file could not be read; published status is unknown until the next publish."

	// Past-regatta gate (internal/regatta date_guard.go). Shown to a timer when
	// the schedule's date is before the host's current local date - the
	// "already-run regatta" mistake. An empty or unparseable date skips it.
	// PastRegattaMessage args: regatta name, regatta date, today.
	PastRegattaTitle         = "Regatta date has passed"
	PastRegattaMessage       = "\"%s\" was scheduled for %s.\nToday is %s.\n\nTiming data is the permanent record for a regatta. Loading it now means recording times against an event that has already run.\n\nLoad it anyway?"
	RegattaDateDisplayLayout = "Monday, January 2, 2006"

	CorruptTimingFileTitle   = "Timing file could not be read"
	CorruptTimingFileMessage = "%s could not be parsed and has been copied aside as %s. Recording is blocked until this is resolved so a day's data is not overwritten.\n\n%s"

	ApproveButtonText       = "Approve"
	CancelButtonText        = "Cancel"
	CloseButtonText         = "Close"
	ExitButtonText          = "Exit"
	LapButtonText           = "Lap (F4)"
	LoadButtonText          = "Load"
	LoadExcelButtonText     = "Load Excel File"
	SetRegattaDirButtonText = "Set Regatta Directory"
	StartRegattaButtonText  = "Start Regatta"
	SaveButtonText          = "Save"
	SaveAndCloseButtonText  = "Save and Close"
	ShowWindowText          = "Show Window"
	StartButtonText         = "First Finish (F2)"
	StopButtonText          = "Stop"
	TimeRaceButtonText      = "Time Race"
	ViewResultsButtonText   = "View Results"
	WinningTimeInputText    = "Winning Time:"
)

// RegattaFileExtensions - spreadsheet extensions the reader can parse, shared by
// the file dialog filter so it cannot drift from what the loader accepts.
var RegattaFileExtensions = []string{".xlsx", ".xlsm"}

// PersonaConfigExtensions - the file-dialog filter for the optional deployment
// persona config picked on the Configuration screen.
var PersonaConfigExtensions = []string{".json"}
