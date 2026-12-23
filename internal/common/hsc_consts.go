package common

// The Heat Sheet Creator's window (internal/regatta/hsc*.go). A proof of
// concept: docs/features/personas/new/heat-sheet-creator.md.
const (
	// Preferences. PrefHSCRegattaID - the RC regatta last downloaded.
	// PrefHSCSchoolsPath - the HSC's school list (schools.json), kept for
	// every regatta. PrefHSCSettingsFormat - one regatta's settings and seeds
	// as JSON, keyed by its RC regatta id.
	PrefHSCRegattaID      = "HSC.RegattaID"
	PrefHSCSchoolsPath    = "HSC.SchoolsPath"
	PrefHSCSettingsFormat = "HSC.Settings.%s"

	HSCTitle = "Heat Sheet Creator"

	HSCTabRegattaCentral = "1. RegattaCentral"
	HSCTabSeeds          = "2. Seeds"
	HSCTabFormat         = "3. Format & Times"
	HSCTabDraft          = "4. Draft"

	// RegattaCentral tab.
	HSCSignInButton          = "Sign In..."
	HSCSignOutButton         = "Sign Out"
	HSCSignedInFormat        = "Signed in to RegattaCentral as %s."
	HSCNotSignedIn           = "Not signed in to RegattaCentral."
	HSCStoreUnavailable      = "This computer's credential store can't be reached, so the RegattaCentral sign-in can't be saved: %v"
	HSCSignInTitle           = "Sign In to RegattaCentral"
	HSCSignInSave            = "Sign In"
	HSCClientIDLabel         = "Client ID"
	HSCClientSecretLabel     = "Client secret"
	HSCUsernameLabel         = "Username"
	HSCPasswordLabel         = "Password"
	HSCSignInNote            = "Saved in this computer's keychain (macOS) or Credential Manager (Windows). Each computer signs in once."
	HSCSignInChecking        = "Checking the sign-in with RegattaCentral..."
	HSCSignInOK              = "RegattaCentral accepted the sign-in."
	HSCSignInFailedFormat    = "RegattaCentral didn't accept the sign-in: %v"
	HSCSignOutConfirmTitle   = "Sign Out"
	HSCSignOutConfirmMessage = "Remove the RegattaCentral sign-in from this computer?"
	HSCRegattaIDLabel        = "RegattaCentral regatta ID"
	HSCRegattaIDPlaceholder  = "the number in the regatta's RegattaCentral address"
	HSCDownloadButton        = "Download from RegattaCentral"
	HSCDownloadingFormat     = "Downloading entries: event %d of %d..."
	HSCDownloadStarting      = "Downloading the regatta..."
	HSCDownloadedFormat      = "%s: %d events, %d entries (%d scratched). Downloaded %s."
	HSCDownloadFailedFormat  = "The download failed: %v"
	HSCNeedRegattaID         = "Enter the regatta's RegattaCentral ID first."
	HSCNeedSignIn            = "Sign in to RegattaCentral first."
	HSCNothingDownloaded     = "Nothing downloaded yet."

	// Seeds tab.
	HSCSeedsNote         = "Seeds are the coaches' rankings: 1 is the best. Leave a seed blank for an unranked crew. Seeds are saved for this regatta as you type."
	HSCSeedsEmpty        = "Download the regatta on the RegattaCentral tab to enter seeds."
	HSCEventTitleFormat  = "%s - %s"
	HSCEventScratchedFmt = "%s - %s, %d scratched"
	HSCOneEntry          = "1 entry"
	HSCEntriesFormat     = "%d entries"
	HSCSchoolHeader      = "School"
	HSCStrokeHeader      = "Stroke"
	HSCSeedHeader        = "Seed"
	HSCSeededFormat      = "%s, %d seeded"
	HSCPickEvent         = "Choose an event on the left."
	HSCScratched         = "Scratched"
	HSCSeedInvalid       = "a whole number from 1"

	// Format & Times tab.
	HSCSchoolListLabel     = "School list"
	HSCSchoolListNone      = "No school list chosen: schools are written as RegattaCentral has them."
	HSCSchoolListFormat    = "Using %s"
	HSCSchoolListChoose    = "Choose..."
	HSCSchoolListBadFormat = "That school list can't be read: %v"
	HSCSplitLabel          = "Split an event too big for one race into"
	HSCFlights             = "Flights"
	HSCHeats               = "Heats"
	HSCSplitNote           = "Flights are practice racing with no ranking and nothing after them. Heats feed Semi Finals and Finals by the progression reference."
	HSCPetiteFinals        = "Include Petite Finals"
	HSCFirstStartLabel     = "First race starts"
	HSCFirstStartHint      = "24-hour time, e.g. 08:30"
	HSCCenterLabel         = "Standard center (minutes)"
	HSCCenterHint          = "time between race starts; 7 if blank"
	HSCTimesNote           = "Leave the first start blank to leave every race's time blank. A center change holds from its race to the last race, or until the next center change."
	HSCBreaksLabel         = "Breaks"
	HSCAddBreak            = "Add Break"
	HSCCentersLabel        = "Center changes"
	HSCAddCenter           = "Add Center Change"
	HSCAfterRaceHint       = "after race #"
	HSCMinutesHint         = "minutes"
	HSCRemove              = "Remove"

	// Schedule band pinned at the top of Format & Times, updated as the
	// fields change: a table, one column per fact - heading, value, detail.
	HSCScheduleNoRegatta     = "Download the regatta on the RegattaCentral tab to see the schedule."
	HSCScheduleNeedSplit     = "Choose flights or heats to see the schedule."
	HSCScheduleRaces         = "Races"
	HSCScheduleFirst         = "1st Race"
	HSCScheduleNeedStart     = "enter the first start below"
	HSCScheduleLast          = "Last Race"
	HSCScheduleRaceFormat    = "#%d"
	HSCScheduleBreakFormat   = "Break %d"
	HSCScheduleSpanFormat    = "%s-%s"
	HSCScheduleBreakDetail   = "after #%d, %d min"
	HSCScheduleCenterFormat  = "Center %d"
	HSCScheduleMinutesFormat = "%d min"
	HSCScheduleCenterDetail  = "from #%d on"
	HSCScheduleIgnored       = "Ignored"
	HSCScheduleIgnoredDetail = "no such race"

	// Draft tab.
	HSCWriteButton = "Write Heat Sheet..."
	HSCDraftEmpty  = "Download a regatta and choose its format to preview the draft."
	HSCNeedSplit   = "Choose Flights or Heats on the Format & Times tab."
	// The Draft band: Races, Boats, then a column per note - heading, how
	// many, and which (or what happened to them).
	HSCDraftBoats         = "Boats"
	HSCNoteUnknownSchools = "Not in School List"
	HSCNoteScratched      = "Scratched"
	HSCNoteLeftOff        = "left off"
	HSCNoteEmptyEvents    = "No Entries"
	HSCNoteUnknownSeeds   = "Old Seeds"
	HSCNoteIgnored        = "ignored"
	HSCNoteSingleBoat     = "One-Boat Races"
	HSCNoteBeyond         = "Over 24 Entries"
	HSCNoteUnusedTiming   = "Timing Ignored"
	HSCNotesTitle         = "Notes"
	HSCNoNotes            = "none"
	HSCMoreFormat         = "%s +%d more"
	HSCOneRace            = "1 race"
	HSCRacesFormat        = "%d races"
	HSCEventRacesFormat   = "%s: %s" // "2 races: #5, #41"
	HSCRaceHeadFormat     = "#%d   %s   %s"
	HSCLaneFormat         = "Lane %d"
	HSCOneBoat            = "1 boat"
	HSCBoatsFormat        = "%d boats"
	HSCNoTime             = "--:--"
	HSCSaveTitle          = "Save Heat Sheet"
	HSCFileNameFormat     = "%s Heat Sheet.xlsx"
	HSCSavedTitle         = "Heat Sheet Saved"
	HSCSavedFormat        = "Saved %s: %d races."
	HSCSaveFailedFormat   = "The heat sheet couldn't be saved: %v"
	HSCDraftFailedFormat  = "The draft couldn't be built: %v"
	HSCBadMinutesFormat   = "%s: %q isn't a number of minutes."
	HSCBadAfterRaceFormat = "%s: %q isn't a race number."
)

// HSCSchoolListExtensions - the file-dialog filter for the HSC's school list.
var HSCSchoolListExtensions = []string{".json"}

// HSCHeatSheetExtensions - the file-dialog filter for a written heat sheet.
var HSCHeatSheetExtensions = []string{".xlsx"}
