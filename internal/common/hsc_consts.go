package common

// The Heat Sheet Creator's window (internal/regatta/hsc*.go). A proof of
// concept: docs/features/personas/new/heat-sheet-creator.md.
const (
	// Preferences. PrefHSCRegattaID - the RC regatta last downloaded.
	// PrefHSCSchoolsPath - the HSC's school list (schools.json), kept for
	// every regatta. PrefHSCDraftPath - the draft last open, offered to
	// continue at the next start. (HSC.DraftsFolder is no longer used: a
	// regatta's folder is its draft's, one regatta per folder.) PrefHSCSettingsFormat - one regatta's settings and
	// seeds as JSON, keyed by its RC regatta id: written before the draft
	// file, now only read once, into a new draft.
	PrefHSCRegattaID      = "HSC.RegattaID"
	PrefHSCSchoolsPath    = "HSC.SchoolsPath"
	PrefHSCDraftPath      = "HSC.DraftPath"
	PrefHSCSettingsFormat = "HSC.Settings.%s"

	HSCTitle = "Heat Sheet Creator"

	HSCTabRegattaCentral = "1. RegattaCentral"
	HSCTabSeeds          = "2. Entries"
	HSCTabFormat         = "3. Format & Times"
	HSCTabDraft          = "4. Draft"

	// RegattaCentral tab: the draft file.
	HSCRegattaFolderLabel = "Regatta folder"
	HSCRegattaFolderNone  = "None yet: Switch Regatta... above to open a regatta's folder or start a new regatta in one."
	HSCNeedRegattaFolder  = "Choose the regatta's folder first: Switch Regatta... above, then New Regatta...."
	HSCFolderTakenFormat  = "This folder already holds %s, and a folder holds one regatta. To download another, use Switch Regatta... above, then New Regatta... to give it a folder of its own."
	HSCOpenDraftButton    = "Open..."

	// Choosing the regatta: at start-up, and Switch Regatta... in the bar.
	HSCSwitchButton          = "Switch Regatta..."
	HSCStartTitle            = "Choose a Regatta"
	HSCStartContinueTitle    = "Continue with This Regatta?"
	HSCSwitchTitle           = "Switch Regatta"
	HSCSwitchOpenNow         = "Open now"
	HSCStartNone             = "Open a regatta's folder to work on its draft, or start a new regatta in a folder of its own."
	HSCStartContinue         = "Continue"
	HSCStartOpenAnother      = "Open Another Regatta..."
	HSCStartNewRegatta       = "New Regatta..."
	HSCStartCountsFormat     = "%d events, %d entries"
	HSCStartFolderFormat     = "Folder: %s"
	HSCStartVersionFormat    = "Version: %s · %s"
	HSCStartExportedOnce     = "exported once"
	HSCStartExportedFormat   = "exported %d times"
	HSCStartOpenAnotherTitle = "Open a Regatta's Folder"
	HSCStartOpenTitle        = "Open This Regatta?"
	HSCStartEmptyTitle       = "No Regatta Here"
	HSCStartEmptyFormat      = "%s holds no regatta yet. Start a new regatta in it?"
	HSCStartSeveral          = "This folder holds more than one regatta. Choose the one to open. New regattas each get a folder of their own."
	HSCStartNewTitle         = "Choose or Make the New Regatta's Folder"
	HSCStartNewConfirm       = "Use This Folder"
	HSCStartTakenTitle       = "Folder Already Used"
	HSCStartTakenFormat      = "This folder already holds %s. A folder holds one regatta: open it, or choose another folder for the new one."
	HSCStartTakenOpen        = "Open It"
	HSCStartTakenOther       = "Choose Another Folder"
	HSCNoDraft               = "No regatta open: download one on the RegattaCentral tab, or Switch Regatta... to open one."
	HSCBarSep                = " · "
	HSCBarNotBuilt           = "not built yet"
	HSCBarFollows            = "follows your rankings and format"
	HSCBarRebuiltFormat      = "rebuilt %s"
	HSCBarRebuiltSameFormat  = "rebuilt %s, no change"
	HSCBarEdited             = "edited by hand"
	HSCBarKept               = "placement kept"
	HSCDownloadNotApplied    = "The draft has been edited by hand or exported, so this download wasn't applied to it. Bringing RegattaCentral changes into a built draft is the next step of the proof of concept (re-sync)."
	HSCDraftOpenFailedFormat = "The draft couldn't be opened: %v"
	HSCDraftSaveFailedFormat = "The draft couldn't be saved: %v"
	HSCDraftNewerFile        = "This draft was saved by a newer regattaClock. Update regattaClock to open it."
	HSCWhenFormat            = "Jan 2 15:04"

	// RegattaCentral tab: RC.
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
	HSCSignInChecking        = "Checking the sign-in with RegattaCentral..."
	HSCSignInOK              = "RegattaCentral accepted the sign-in."
	HSCSignInFailedFormat    = "RegattaCentral didn't accept the sign-in: %v"
	HSCSignOutConfirmTitle   = "Sign Out"
	HSCSignOutConfirmMessage = "Remove the RegattaCentral sign-in from this computer?"
	HSCRegattaIDLabel        = "Regatta ID"
	HSCRegattaIDPlaceholder  = "e.g. 10051"
	HSCDownloadButton        = "Download from RegattaCentral"
	HSCDownloadingFormat     = "Downloading entries: event %d of %d..."
	HSCDownloadStarting      = "Downloading the regatta..."
	HSCDownloadedFormat      = "%s: %d events, %d entries (%d scratched). Downloaded %s."
	HSCDownloadFailedFormat  = "The download failed: %v"
	// Re-sync: Check RC for changes... and its review.
	HSCCheckRC                = "Check RC for Changes..."
	HSCCheckingRC             = "Checking RegattaCentral for changes..."
	HSCNoChangesFormat        = "No changes in RegattaCentral since the draft's download (%s)."
	HSCChangesTitle           = "Changes in RegattaCentral"
	HSCChangesIntro           = "Untick a change to leave the draft as it is; it shows again next time. Your rankings, marks, write-ins and hand edits stay. In a hand-edited draft, new entries wait in Unplaced on the Draft tab, and scratched ones are left off."
	HSCChangesAccept          = "Accept"
	HSCChangesCancelled       = "No changes taken."
	HSCChangesTakenFormat     = "Took %d of %d changes from RegattaCentral."
	HSCChangeGroupFormat      = "%s (%d)"
	HSCChangeGroupRegatta     = "The regatta"
	HSCChangeGroupEventAdded  = "New events"
	HSCChangeGroupEventGone   = "Events gone"
	HSCChangeGroupAdded       = "New entries"
	HSCChangeGroupWithdrawn   = "Scratched"
	HSCChangeGroupMoved       = "Moved to another event"
	HSCChangeGroupStroke      = "New stroke"
	HSCChangeGroupSchool      = "School renamed"
	HSCChangeGroupBoat        = "New boat letter"
	HSCChangeGroupCrew        = "Crew changed"
	HSCChangeRegattaFormat    = "%s, now %s"
	HSCChangeEventAddedFormat = "%s, %s boats"
	HSCChangeEventGoneFormat  = "%s: its %s boats left off"
	HSCChangeAddedFormat      = "%s (%s), %s"
	HSCChangeWithdrawnFormat  = "%s (%s): scratched in RegattaCentral, left off"
	HSCChangeMovedFormat      = "%s: from %s to %s"
	HSCChangeStrokeFormat     = "%s (%s): %s, now %s"
	HSCChangeSchoolFormat     = "%s: %s, now %s"
	HSCChangeBoatFormat       = "%s (%s): boat %s, now %s"
	HSCChangeCrewFormat       = "%s (%s): rowers changed - hot docks follow"
	HSCNoteFormatChanged      = "Format Changed"
	HSCFormatChangedNewFormat = "%s, %d boats: no race yet - Add After... a race for it, then Re-deal Event..."
	// Confirming the regatta before its entries are downloaded.
	HSCOverviewStarting       = "Looking up the regatta..."
	HSCOverviewTitle          = "Download This Regatta?"
	HSCOverviewIntroFormat    = "RegattaCentral regatta %s is:"
	HSCOverviewConfirm        = "Download"
	HSCOverviewDateFormat     = "Monday, January 2, 2006"
	HSCOverviewDaysFormat     = "%s (%d days)"
	HSCOverviewEventsFormat   = "%d events"
	HSCDownloadCancelled      = "Not downloaded: check the regatta ID and try again."
	HSCDownloadSignInFailed   = "RegattaCentral didn't accept your sign-in. Sign In... again with your API details."
	HSCDownloadRefusedFormat  = "RegattaCentral won't share regatta %s with you (HTTP %d). Check the regatta ID, and that the regatta's organizers have shared it with your RegattaCentral user, %s."
	HSCDownloadNotFoundFormat = "RegattaCentral has no regatta %s. Check the regatta ID: the number in the regatta's RegattaCentral address."
	HSCYourRCUser             = "the one you signed in with"
	HSCNeedRegattaID          = "Enter the regatta's RegattaCentral ID first."
	HSCNeedSignIn             = "Sign in to RegattaCentral first."
	HSCReplayingFormat        = "Testing: RegattaCentral is replayed from %s, not called."
	HSCNothingDownloaded      = "Nothing downloaded yet."

	// Seeds tab.
	HSCSeedsPlacedNote   = "The draft has been edited by hand or exported, so a ranking change prints on the sheet but doesn't move boats. The ? help says how to place an event again."
	HSCSeedsEmpty        = "Download the regatta on the RegattaCentral tab to enter rankings."
	HSCEventTitleFormat  = "%s - %s"
	HSCEventScratchedFmt = "%s - %s, %d scratched"
	HSCOneEntry          = "1 entry"
	HSCEntriesFormat     = "%d entries"
	HSCSchoolHeader      = "School"
	HSCStrokeHeader      = "Stroke"
	HSCSeedHeader        = "Ranking"
	HSCBoatHeader        = "Boat"
	HSCRedraw            = "Redraw..."
	HSCRedrawTitle       = "Redraw Unranked Boats"
	HSCRedrawConfirm     = "Draw the unranked boats again? The draft is built again to place them: your rankings and settings are kept, and changes you made on the Draft tab are lost."
	HSCSeededFormat      = "%s, %d ranked"
	HSCPickEvent         = "Choose an event on the left."
	HSCScratched         = "Scratched in RC"
	HSCExhibitionToggle  = "Exhibition"
	HSCScratchedToggle   = "Scratched"
	HSCSeedInvalid       = "a whole number from 1"
	HSCFindPlaceholder   = "Find a crew: school, stroke or class"
	HSCClassHeader       = "Class"
	HSCOneMatch          = "1 match"
	HSCMatchesFormat     = "%d matches"
	HSCMatchesTitleFmt   = "%s for %q" // "3 matches", the search
	HSCMatchesCappedFmt  = "%d of %d shown for %q - type more to narrow"
	HSCNoMatchesFormat   = "No crew matches %q."

	// Format & Times tab.
	HSCSchoolListLabel     = "School list"
	HSCSchoolListNone      = "None: schools as RegattaCentral has them."
	HSCSchoolListFormat    = "%s"
	HSCSchoolListChoose    = "Choose..."
	HSCSchoolListBadFormat = "That school list can't be read: %v"
	HSCSplitLabel          = "Split big events into"
	HSCFlights             = "Flights"
	HSCHeats               = "Heats"
	HSCHeatsByLevel        = "Heats by level"
	HSCHeatLevelsLabel     = "Levels that race heats"
	HSCHeatLevelsNote      = "Level 1 includes events with no level (W-1x). The other levels race flights."
	HSCHeatLevelsNone      = "Download the regatta to choose its levels."
	HSCPetiteFinals        = "Petite Finals"
	HSCFirstStartLabel     = "First race"
	HSCFirstStartHint      = "08:30"
	HSCCenterLabel         = "Center"
	HSCCenterHint          = "7"
	HSCAccommodationsLabel = "Accommodations"
	HSCHotDockLabel        = "Hot dock"
	HSCRecoveryLabel       = "Recovery"
	HSCRecoveryHint        = "120"
	HSCSmallRaceLabel      = "Small race"
	HSCSmallRaceHint       = "3"
	HSCSmallRaceUnit       = "crews or fewer"
	HSCLayoutLabel         = "Race order"
	HSCLayoutRC            = "RegattaCentral order"
	HSCLayoutSmall         = "Small boats first"
	HSCLayoutLongest       = "Longest events first"
	HSCLayoutHeats         = "Heats first"
	HSCHotDockHint         = "40"
	HSCHullsLabel          = "Shared hulls"
	HSCHullsNone           = "None yet."
	HSCAddHull             = "Add Shared Hull..."
	HSCHullTitle           = "Shared Hull"
	HSCHullFirst           = "Crew"
	HSCHullSecond          = "Shares a hull with"
	HSCHullSame            = "Pick two different crews."
	HSCBreaksLabel         = "Breaks"
	HSCAddBreak            = "Add Break"
	HSCCentersLabel        = "Center changes"
	HSCAddCenter           = "Add Center Change"
	HSCAfterRaceHint       = "after race #"
	HSCMinutesHint         = "minutes"
	HSCRemove              = "Remove"

	// Schedule column down the left of Format & Times, updated as the
	// fields change: a table, one column per fact - heading, value, detail.
	// What the HSC still has to do before there is a schedule shows in the
	// notice strip above the fields, not in the column.
	HSCScheduleNone          = "No schedule yet."
	HSCScheduleNoRegatta     = "Download the regatta on the RegattaCentral tab to see the schedule."
	HSCScheduleNeedSplit     = "Choose flights or heats to see the schedule."
	HSCScheduleRaces         = "Races"
	HSCScheduleFirst         = "1st Race"
	HSCScheduleNeedStart     = "Enter the first race's start under Times to see the race times."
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

	// Draft tab edits (By race): a bar above the running list, acting on the
	// race or crew chosen in it.
	HSCTagRace                  = "RACE"
	HSCTagCrew                  = "CREW"
	HSCEditPickRace             = "click a race's grey block, or drag one to move it"
	HSCEditPickCrew             = "click a crew to choose it, or drag it onto any lane"
	HSCEditLaneFormat           = "Lane %d"
	HSCEditEmptyLaneFormat      = "Lane %d (empty)"
	HSCMoveUpDown               = "Up / Down arrows"
	HSCAddRace                  = "Add After..."
	HSCAddRaceTitle             = "Add Race After..."
	HSCRelabel                  = "Relabel..."
	HSCMergeInto                = "Merge Into..."
	HSCRemoveRace               = "Remove..."
	HSCRedeal                   = "Re-deal Event..."
	HSCMoveBoat                 = "Move / Swap..."
	HSCUnplace                  = "Unplace"
	HSCPlace                    = "Place..."
	HSCSaveButton               = "Save"
	HSCSaveAsButton             = "Save As..."
	HSCSaveAsTitle              = "Save As"
	HSCVersionNameLabel         = "Name"
	HSCSaveAsNote               = "Saves the draft as you see it - rankings, marks, format, times and races - as a version under this name, in the drafts folder, and makes it the open version: Save writes later changes to it."
	HSCVersionNameDefaultFormat = "Version %s"
	HSCCopyWhenFormat           = "Jan 2 15:04"
	HSCVersionExistsTitle       = "Replace the Version?"
	HSCVersionExistsFormat      = "A version named %q is already there. Replace it?"
	HSCSaveChangesTitle         = "Save Changes?"
	HSCSaveChangesFormat        = "Save your changes to %q first? If you don't, they are lost."
	HSCSaveChangesUntitled      = "This draft isn't saved as a version. Save it first? If you don't, its changes are lost."
	HSCDontSaveButton           = "Don't Save"
	HSCOpenTitle                = "Open a Version"
	HSCOpenNote                 = "This regatta's versions, newest first. Open one to work on it; Save writes your changes back to it, Save As... keeps them under a new name."
	HSCOpenNone                 = "No versions saved yet. Save As... saves the draft as one."
	HSCOpenButton               = "Open"
	HSCOpenNowSuffix            = " (open)"
	HSCBrowseButton             = "Browse..."
	HSCBrowseNote               = "Another regatta's draft or version, or a file from elsewhere."
	HSCDeleteVersionButton      = "Delete..."
	HSCDeleteVersionTitle       = "Delete the Version?"
	HSCDeleteVersionFormat      = "Delete %q? Its file is removed from the drafts folder; what you see in the draft isn't changed."
	HSCRebuildUndoFormat        = "Nothing is saved to %q until you Save: to undo, open it again and choose Don't Save."
	HSCUntitled                 = "Untitled"
	HSCBarNotSaved              = "not saved as a version"
	HSCBarUnsaved               = "unsaved changes"
	HSCBarSaved                 = "saved"
	HSCDraftCopyLineFormat      = "%s - saved %s, %s"    // name, when, races
	HSCDragRaceFormat           = "#%d  %s  %s"          // number, class, round
	HSCDragRoundFormat          = "All %s %s (%d races)" // class, round (plural), count
	HSCDragRace                 = "Drag a race"
	HSCRenumberedFormat         = "Renumbered %s: %s." // class, the races
	HSCRenumberedItemFormat     = "#%d is now %s"      // race, round
	HSCDragCrew                 = "Drag a crew"
	HSCMoveTo                   = "Move To..."
	HSCMoveWhatLabel            = "Move"
	HSCMoveToLabel              = "To"
	HSCMoveThisFormat           = "This race only (#%d)"
	HSCMoveGroupFormat          = "All %s %s - %d races: %s" // class, round (plural), count, numbers
	HSCMoveBeforeFormat         = "Before %s"                // a race's title
	HSCMoveToEnd                = "After the last race"
	HSCMoveOrderWarning         = "%s %s would race before %s %s." // class, later round, class, the round feeding it
	HSCFillFromHeats            = "Fill From Heats..."
	HSCFillFromLabel            = "From races"
	HSCFillFromNote             = "Tick the 2 or 3 heats, or 2 semi-finals, this race takes its crews from. Its lanes get the places in the standard pattern, and the ticked races' advance rule is set to match."
	HSCFillNoSources            = "There are no earlier heats or semi-finals. Relabel the races this one follows (Heat 1, Heat 2, ...) first."
	HSCSetPlaceholder           = "Set Placeholder..."
	HSCPlaceholderPlace         = "Place"
	HSCPlaceholderFrom          = "From race"
	HSCPlaceholderNeedsFrom     = "There is no earlier race for this lane's crew to come from."
	HSCClassLabel               = "Class"
	HSCRoundLabel               = "Round"
	HSCRuleLabel                = "Advance rule"
	HSCToRaceLabel              = "To race"
	HSCToLaneLabel              = "Lane"
	HSCMergeIntoLabel           = "Into race #"
	// Merge Into lists races of the chosen race's gender and boat size
	// ("W 1x") first; ticked, every race of its gender ("W"), as men's and
	// women's events are never merged.
	HSCMergeAllGenderFormat = "Show every %s race, not only %s"
	// Merge Into on a race with nothing to merge into.
	HSCMergeNoGenderFormat = "There's no other %s race to merge #%d into. Men's and women's events are never merged."
	HSCMergeNoTargetFormat = "There's no other race to merge #%d into."
	HSCMergeAllRacesFormat = "Show every race, not only %s"
	HSCMergeAllRaces       = "Show every race"
	// Asked before a heat is merged into another race.
	HSCMergeHeatTitle   = "Merge a Heat?"
	HSCMergeHeatFormat  = "#%d is %s %s. Heats are rarely merged. It's usually a Final that merges into another Final or a heat.\n\nMerge #%d's crews into #%d anyway?"
	HSCMergeHeatConfirm = "Merge"
	// What the merge will do, under the race picked: the crews fit, or
	// they are dealt into two races side by side, or that is refused.
	HSCMergeFitsFormat      = "%d crews: they fit in #%d."
	HSCMergeSplitFormat     = "%d crews won't fit in one race. They'll be dealt into #%d and a new race straight after it, %d and %d, as two %s; the event with the most crews keeps the centre lanes."
	HSCMergeFlights         = "flights"
	HSCMergeHeats           = "heats"
	HSCMergeFinalFormat     = " A Final for the whole field, filled from the two heats as Fill From Heats does (Top 3 of each), is added %d minutes after them."
	HSCMergeSplitRoundNote  = "These crews need two races, and only a flight or a straight Final can be split into two."
	HSCMergeSplitPlacesNote = "These crews need two races, and a race of progression placeholders can't be split."
	HSCBoatLabel            = "Crew"
	HSCApply                = "Apply"
	HSCRemoveRaceTitle      = "Remove Race?"
	HSCRemoveRaceFormat     = "Remove race #%d? It must hold no crews."
	HSCRedealTitle          = "Re-deal Event?"
	HSCRedealFormat         = "Place %s's crews again from their rankings? Changes made to that event's lanes are lost; the rest of the draft stays."
	// A race holding more than one event (a merged race) asks which to
	// re-deal; the others' crews stay where they are.
	HSCRedealWhichLabel      = "Event"
	HSCRedealWhichNote       = "This race holds more than one event. Only the event you pick is placed again, with any of its crews waiting to be placed; the other events' crews stay where they are. If there's no lane left, a race of its own is split in two, as Merge Into splits crews that don't fit."
	HSCNoUnplaced            = "No crews are unplaced."
	HSCPlaceNeedsEmpty       = "Choose an empty lane to place a crew in."
	HSCNoneChoice            = "(none)"
	HSCRoundClashFormat      = "%s already has %s (#%d)."
	HSCFinalClashFormat      = "%s already has %s (#%d) - relabel #%d (say Heat 1) if it's now a heat."
	HSCPlaceLabel            = "Place"
	HSCPlaceAfterClassFormat = "After %s's last race (#%d)"
	HSCPlaceAfterChosenFmt   = "After the chosen race (#%d)"
	HSCFillNextFormat        = "Next: Fill From Heats... on #%d to add the 1st / Heat 2 places."
	HSCLaneChoiceFormat      = "%d: %s" // lane, what is in it
	HSCLaneChoiceEmpty       = "(empty)"
	HSCUnplacedItemFormat    = "%s - %s (%s)" // school, rower, event
	HSCNoteUnplaced          = "Unplaced"
	HSCNoteUnplacedDetail    = "Place... to put back"

	// Format & Times when the draft is built.
	HSCFormatPlacedNote = "Edited by hand or exported: changing the format asks first, then lays the races out again."

	// Draft tab.
	HSCGotoRacePlaceholder  = "Go to #"
	HSCFilterAllRaces       = "All races"
	HSCFilterAllSizeFmt     = "All %s"     // "All 1x": every level and gender
	HSCFilterWomenFmt       = "Women's %s" // "Women's 1x": every level
	HSCFilterMenFmt         = "Men's %s"
	HSCDraftFindPlaceholder = "Show races with a crew: school or stroke"
	HSCFilterMoveNote       = "Filtered: Move Up / Down moves a race one place in the full order."
	HSCRaceItemFormat       = "#%d   %s   %s" // number, time, class
	HSCRaceItemSubFormat    = "%s · %s"       // round, boats
	HSCProgressionRefFormat = "%s (%s)"       // "Top 3 to Final (#61)"
	HSCBreakItem            = "Break"
	HSCBreakItemFormat      = "Break   %s - %s"
	HSCBreakMinutesFormat   = "%d min"
	HSCNewButton            = "New..."
	HSCNewTitle             = "Start a New Draft?"
	HSCNewMessage           = "Start a new untitled draft from your rankings, format and times? Every race is laid out again from them; changes made on the Draft tab (moved crews, added or merged races, relabels, placeholders) aren't carried over. The version you have open stays as it was saved."
	HSCNewConfirm           = "New Draft"
	HSCFormatChangeTitle    = "Change the Format?"
	HSCFormatChangeFormat   = "The draft has been edited by hand or exported. Changing to %s builds it again from your rankings and settings, which are kept. Changes you made on the Draft tab (moved crews, added or merged races, relabels, placeholders) are lost."
	HSCFormatPetiteOn       = "Petite Finals"
	HSCFormatPetiteOff      = "no Petite Finals"
	HSCFormatLevelsFormat   = "heats for levels %s"
	HSCFormatLevelsNone     = "no level racing heats"
	HSCRebuildConfirm       = "Rebuild"
	HSCExportButton         = "Export Heat Sheet"
	HSCExportedTitle        = "Heat Sheet Exported"
	HSCExportedFormat       = "Saved %s in %s.\n\nChanges made to it in Excel don't come back into the draft: make them here and export again."
	HSCExportFailedFormat   = "The heat sheet couldn't be exported: %v"
	HSCNoDraftToExport      = "Download a regatta or open a draft first."
	HSCDraftEmpty           = "Download a regatta and choose its format to preview the draft."
	HSCNeedSplit            = "Choose Flights or Heats on the Format & Times tab."
	// The Draft band's warnings, each a chip with how many.
	HSCNoteUnknownSchools = "Not in School List"
	HSCNoteScratched      = "Scratched"
	HSCNoteExhibition     = "Exhibition"
	HSCNoteUnknownSeeds   = "Old Rankings"
	HSCNoteSingleBoat     = "One-Boat Races"
	HSCNoteSmallRaces     = "Small Races"
	HSCNoteEmptyRaces     = "Empty Races"
	HSCNoteMissingRounds  = "Missing Rounds"
	HSCNoteSideBySide     = "Side by Side"
	HSCNoteHotDock        = "Hot Dock"
	HSCNoteRecovery       = "Recovery"
	// The Hot Docks window: every pair of races sharing a rower, cox or
	// hull, tightest first.
	HSCHotDocksButton      = "Hot Docks..."
	HSCHotDocksTitle       = "Hot Docks"
	HSCHotDocksCloseFormat = "Only pairs under %d min apart (twice the hot dock time)"
	HSCHotDocksCountFormat = "%d pairs of races share a rower, cox or hull; %d under the hot dock time (%d min)."
	HSCHotDocksNone        = "No pairs to show."
	HSCHotDocksPairFormat  = "#%d %s - #%d %s · %d min (%d needed) · %s"
	HSCHotDocksByPerson    = "shared rower or cox"
	HSCHotDocksByHull      = "shared hull"
	HSCHotDocksCrewFormat  = "#%d lane %d: %s (%s)"
	// A race's recovery note: the other race, by number, class and round,
	// how far apart they start, and the recovery time in force.
	HSCRecoveryBeforeFormat = "Recovery: #%d %s starts %d min before this race, %d needed"
	HSCRecoveryAfterFormat  = "Recovery: #%d %s starts %d min after this race, %d needed"
	HSCHotDockPairFormat    = "#%d/#%d"
	HSCHotDockWithFormat    = "Hot dock with #%d %s, %d min apart"
	HSCHotDockHullFormat    = "Hot dock (shared hull) with #%d %s, %d min apart"
	HSCNoteBeyond           = "Over 24 Entries"
	HSCNoteUnusedTiming     = "Timing Ignored"
	// The Draft band: a line of facts, then a chip per warning.
	HSCFactExportedFormat = "v%d exported %s"
	HSCFactNotExported    = "not exported yet"
	HSCFactWriteInsFormat = "%d write-in boats"
	HSCFactOneWriteIn     = "1 write-in boat"
	// Write-ins on the Entries tab.
	HSCAddWriteIn            = "Add Write-in..."
	HSCAddWriteInTitle       = "Add a Write-in"
	HSCEditWriteInTitle      = "Edit the Write-in"
	HSCEditWriteIn           = "Edit..."
	HSCDeleteWriteIn         = "Delete..."
	HSCDeleteWriteInTitle    = "Delete the Write-in?"
	HSCDeleteWriteInFormat   = "Delete the write-in for %s? Its lane is left empty."
	HSCWriteInTag            = "Write-in"
	HSCWriteInSchoolHint     = "pick from the school list, or type"
	HSCWriteInStrokeHint     = "I. Surname"
	HSCWriteInBoatHint       = "Shows and prints only when the school has two or more boats in the event."
	HSCWriteInNote           = "For a team that can't enter through RegattaCentral but has committed to racing. It has no crew list, so hot docks aren't checked. If a rower also races elsewhere, add a shared hull on Format & Times."
	HSCNoteWriteIns          = "Write-ins"
	HSCNoteWriteInInRC       = "Write-in in RC?"
	HSCWriteInInRCFormat     = "%s (%s): RegattaCentral now has this school in the event too. If it is the same crew, delete the write-in."
	HSCOneAthlete            = "1 athlete"
	HSCAthletesFormat        = "%d athletes"
	HSCFactOldRankingsFormat = "%d old rankings ignored"
	HSCTimingIgnoredFormat   = "A break or center change after race #%d, which the draft doesn't have: fix it on Format & Times."
	HSCWarningChipFormat     = "%s %d"
	HSCCrewHotDockFormat     = "Hot dock: also races in #%d %s, %d min apart"
	HSCCrewHotDockHullFormat = "Hot dock: shares its hull with a crew in #%d %s, %d min apart"
	HSCNoWarnings            = "No warnings"
	HSCMoreFormat            = "%s +%d more"
	HSCOneRace               = "1 race"
	HSCRacesFormat           = "%d races"
	HSCRaceHeadFormat        = "#%d   %s   %s"
	HSCLaneFormat            = "Lane %d"
	HSCOneBoat               = "1 boat"
	HSCBoatsFormat           = "%d boats"
	HSCHeadNumber            = "#"
	HSCHeadTime              = "Time"
	HSCHeadRace              = "Race"
	HSCNoTime                = "--:--"
	HSCDraftFailedFormat     = "The draft couldn't be built: %v"
	HSCBadMinutesFormat      = "%s: %q isn't a number of minutes."
	HSCBadAfterRaceFormat    = "%s: %q isn't a race number."
)

// HSCSchoolListExtensions - the file-dialog filter for the HSC's school list.
var HSCSchoolListExtensions = []string{".json"}

// HSCDraftExtensions - the file-dialog filter for a draft file
// (".hsc.json"; the dialog filters on the last extension).
var HSCDraftExtensions = []string{".json"}

// HSCHelpItem is one control in a help list: its name as shown, and what it
// is for.
type HSCHelpItem struct {
	Name, What string
}

// HSCHelpSection is a group of controls in a help list.
type HSCHelpSection struct {
	Title, Intro string
	Items        []HSCHelpItem
	// Note closes the section: what holds for all of its items, rather
	// than another item.
	Note string
}

// Section headings and units on the RegattaCentral and Format & Times tabs.
const (
	HSCRCSection       = "RegattaCentral"
	HSCFormatSection   = "Format"
	HSCTimesSection    = "Times"
	HSCMinutesUnit     = "min"
	HSCRCHelpTitle     = "RegattaCentral Tab"
	HSCFormatHelpTitle = "Format & Times Tab"
)

// The RegattaCentral tab's help.
var HSCRCHelp = []HSCHelpSection{
	{Title: HSCRCSection, Items: []HSCHelpItem{
		{HSCSignInButton, "Your RegattaCentral API details. They are saved in this computer's keychain (macOS) or Credential Manager (Windows), so each computer signs in once. Sign Out removes them."},
		{HSCRegattaIDLabel, "The number in the regatta's RegattaCentral address - say 10051."},
		{HSCCheckRC, "Downloads the open regatta again and lists what changed in RegattaCentral since the draft's download - new entries, scratches, moves to another event, new strokes, renamed schools, boat letters, crews, events added or gone - each with a tick box. Accept takes the ticked changes; an unticked one stays as the draft has it and shows again next time. Your rankings, marks, write-ins and hand edits stay. In a hand-edited draft new entries wait in Unplaced on the Draft tab, scratched ones are left off, and an event whose size now needs other races shows on the Format Changed chip. Download on the regatta already open does the same."},
		{HSCDownloadButton, "Reads the regatta's events, entries and crews from RegattaCentral. The first download starts the regatta's draft in its folder. A later one updates a draft that still follows its rankings and format; a draft edited by hand or exported keeps its own."},
	}},
	{Title: HSCRegattaFolderLabel, Items: []HSCHelpItem{
		{"One folder, one regatta", "The open regatta's folder: its draft, its saved versions and the heat sheets exported from it - a OneDrive folder lets another computer open them. Each regatta has a folder of its own, so a download for another regatta is refused here. Switch Regatta... above the tabs opens another regatta's folder or starts a new regatta in a new one."},
	}},
}

// The Format & Times tab's help.
var HSCFormatHelp = []HSCHelpSection{
	{Title: HSCFormatSection, Items: []HSCHelpItem{
		{HSCFlights, "Practice racing: an event too big for one race is split into flights, with no ranking and no races after them. Boats are placed by a random draw."},
		{HSCHeats, "Heats feed Semi Finals and Finals by the progression reference. Ranked boats are seeded by the VASRA tables; unranked boats take the places after them by a random draw. Exhibition boats are seeded last of all, even when ranked."},
		{HSCHeatsByLevel, "Heats for the upper levels and flights for the rest, as some racing organisations run. Tick the levels that race heats under it - 1, 2 and Jr to start with. Level 1 includes events with no level in their class (W-1x). Rankings, Petite Finals and exhibition seeding apply to the heat events only. The ticks are kept with this regatta's draft, not carried to the next regatta."},
		{HSCPetiteFinals, "With heats: a Petite Final for the boats placed after the Final's. An event with a Petite Final races a Grand Final (\"Top 3 to Grand Final, Next 3 to Petite Final\"); an event of six or fewer boats still races a straight Final."},

		{HSCRedraw, "The random draw is kept with the draft, so every rebuild places the boats the same. Redraw draws them again."},
		{HSCSchoolListLabel, "A schools.json that turns RegattaCentral's school names into the names printed on the sheet. Without one, schools are printed as RegattaCentral has them."},
	}},
	{Title: HSCLayoutLabel, Intro: "The choice under Flights / Heats: which races run first.", Items: []HSCHelpItem{
		{HSCLayoutRC, "Every event's first round (heats, flights or a straight final) in RegattaCentral's event order, then the semi-finals, then the finals."},
		{HSCLayoutSmall, "Round by round - every first round, then the semi-finals, then the finals - with the small boats first in each: 1x, then 2x, then 4x and 4+, then 8+, the women's and men's events of a class together. Suits flights: calmer water in the morning for the small boats."},
		{HSCLayoutLongest, "As Small boats first, with the events that race semi-finals (19 to 24 entries) first in each round, so they have time for their semis before their finals. Suits heats."},
		{HSCLayoutHeats, "Every heat before any final: all the heats, small boats to large, then the semi-finals, then every final - an event small enough for one race races its straight final with the other finals. When the last heats can't keep a hot dock, a final takes their slot so the crew gets its time. With flights it is Small boats first."},
	}, Note: "Every order keeps an event's races in a round back to back and off a break (Heat 1 before Heat 2), its Petite Final right before its Grand Final, the recovery time between rounds, and crews racing twice at least the hot-dock time apart - where the regatta allows; the Draft tab's chips show what couldn't be kept. Breaks stay after their race numbers. Move races by hand afterwards as you like; changing the order once the draft is edited asks first."},
	{Title: HSCTimesSection, Items: []HSCHelpItem{
		{HSCFirstStartLabel, "When the first race starts, in 24-hour time (08:30). Leave it blank to leave every race's time blank."},
		{HSCCenterLabel, "Minutes between race starts; 7 if blank."},
		{HSCBreaksLabel, "A break after a race, in minutes: the next race starts that much later."},
		{HSCCentersLabel, "A new center from a race on. It holds to the last race, or until the next center change."},
	}},
	{Title: HSCAccommodationsLabel, Items: []HSCHelpItem{
		{HSCHotDockLabel, "The least time, in minutes, between two races that share a rower, a coxswain or a hull; 40 if blank, time for a hull swap and for rowers hot-seating. Rowers and coxswains in two crews are found from RegattaCentral's crew lists, and the Draft tab warns when their races start closer than this."},
		{HSCRecoveryLabel, "The least time, in minutes, between a round's start and the start of the round it feeds - heats to semi-finals, semi-finals to the final; 120 if blank, the official minimum; collegiate racing can need up to 300. The race order keeps it where it can, and the Draft tab's Recovery chip shows where it doesn't."},
		{HSCSmallRaceLabel, "Races with two crews up to this many are listed by the Draft tab's Small Races chip; 3 if blank, and 1 turns the chip off. The reference sets no minimum field. RDs often merge a small race into another class's race, for competition and a shorter day."},
		{HSCHullsLabel, "Two crews that share a boat, when a coach says so: the Draft tab warns when their races are closer than the hot-dock time."},
	}},
}

// The Entries tab's help: what each column is for, and how to move around.
const HSCEntriesHelpTitle = "Entries Tab"

var HSCEntriesHelp = []HSCHelpSection{
	{Title: "Each crew", Items: []HSCHelpItem{
		{HSCSeedHeader, "The coaches' ranking: 1 is the best. Coaches rank only a school's A boat (or its only boat); leave B, C and later boats blank. Leave it blank for an unranked crew; unranked crews are placed by a random draw (Redraw... on Format & Times draws again). Rankings place boats in heats only: flights aren't ranked, so with Flights chosen the rankings are off, and with Heats by level they are off for an event that races flights."},
		{HSCBoatHeader, "A school's own order of its boats in the event, A its best, from RegattaCentral. Shown only for a school with two or more boats in the event, and printed after its name (\"Lakeside B\"). Only the A boat is ranked; B and later boats are placed by the random draw. Change it only to correct RegattaCentral."},
		{HSCExhibitionToggle, "The crew races but takes no place, and doesn't advance. It still counts toward how many heats the event needs. With heats it is seeded after every other boat, as the lowest in the event, so its ranking is off while it's ticked and the sheet prints only EXH."},
		{HSCScratchedToggle, "The crew keeps its lane on the sheet, printed SCR, and doesn't race."},
		{HSCScratched, "Scratched in RegattaCentral: listed here, but not placed in a race."},
		{HSCAddWriteIn, "For a team that can't enter through RegattaCentral but has committed to racing. Enter its school, stroke and, if the school has more than one boat in the event, a boat letter. It's treated like any other crew. It has no crew list, so it isn't checked for hot docks or counted as athletes. In a hand-edited draft it waits in Unplaced: place it with Place... or Re-deal Event... on the Draft tab. If RegattaCentral later lists the same school in the event, the Draft tab flags it."},
	}},
	{Title: "Rankings and the draft", Items: []HSCHelpItem{
		{"Follows the settings", "Until the draft is edited on the Draft tab or exported, a ranking change lays the event out again at once."},
		{"Edited or exported", "Once the draft is edited or exported, ranking changes print on the sheet but no longer move crews. To place crews again from their rankings, use Re-deal Event... on the Draft tab for one event, or New... above the tabs for all of them."},
		{"Saving", "Every change is kept as you make it. Save above the tabs writes it to the open version."},
	}},
	{Title: "Finding and moving", Items: []HSCHelpItem{
		{"Find", "Shows only the crews whose school, stroke or class has all the words you type, across every event - say a school, when a coach asks."},
		{"Up / Down / Enter", "In a ranking, move to the ranking above or below; Down from Find goes to the first. Tab moves across a row; Space ticks a box."},
	}},
}

// The Draft tab's help: its buttons, grouped as they sit on the tab.
const (
	HSCDraftHelpButton = "What the buttons do"
	HSCDraftHelpTitle  = "Draft Tab Buttons"
)

var HSCDraftHelp = []HSCHelpSection{
	{Title: "The draft", Items: []HSCHelpItem{
		{"Following the settings", "Until you edit the draft here or export it, it is built again whenever the rankings or the format change - the bar above the tabs says \"follows your rankings and format\". Your first edit here, or an export, keeps the placement as it is from then on."},
		{HSCSwitchButton, "Above the tabs: work on another regatta - open another regatta's folder, or start a new regatta in a folder of its own. Each regatta keeps its own folder: its draft, saved versions and exported heat sheets. Nothing is lost by switching: every change is already in the regatta's draft, and opening it again finds it as it was. The same choice opens the HSC at start-up."},
		{HSCSaveButton + " / " + HSCSaveAsButton, "Above the tabs. The bar names the open version and says when it has unsaved changes. Save writes them back to that version; Save As... saves them under a new name and opens it. Open... opens another version, asking first about unsaved changes - Don't Save drops them. Your changes are also kept as you go, so closing the app loses nothing."},
		{HSCNewButton, "Above the tabs: starts a new untitled draft from your rankings, format and times, laying out every race again. Changes made on the Draft tab aren't carried over; the version you had open stays as saved, so open it again to go back. Asks about unsaved changes first. The new draft follows the settings until you edit it."},
		{HSCExportButton, "Above the tabs: writes the next version of the heat sheet (.xlsx) beside the draft, for coaches and the RD. Each export is a new numbered file. After an export the placement is kept: ranking changes no longer move boats."},
		{"Warning chips", "The amber chips on the band above the races - Hot Dock, Recovery, Side by Side, One-Boat Races, Small Races, Empty Races, Missing Rounds, Unplaced, Not in School List, Over 24 Entries, Timing Ignored, and the crews you marked Exhibition or Scratched, to check against what coaches said - each with how many. A chip about races shows only those races (click it again for every race); the others list what they found. The line beside them is information: the latest export, races, boats, athletes. With nothing to look at, it says No warnings."},
		{HSCHotDocksButton, "Beside the ? button: opens a window listing every pair of races that share a rower, coxswain or hull, tightest first, with how far apart they start and the hot dock time (Format & Times). It stays open beside the draft while you move races, and updates after each edit; a pair under the hot dock time is amber, as the Hot Dock chip is. Its tick box keeps the list to pairs under twice the hot dock time; clear it for every pair. Click a pair to select its first race. It names each crew by race, lane, school and stroke - RegattaCentral's crew lists carry no names. Where a race can go is your call: the window doesn't judge a move."},
		{HSCNoteHotDock, "Two races too close together for a rower or coxswain entered in both, or for two crews sharing a hull (Format & Times): the Hot Dock chip shows their races, the race number turns amber, the crews that need it are outlined in red (the boats to move - choosing one names its other race), and the edit bar says which race and how many minutes apart. Move a race, or add a break."},
		{HSCNoteRecovery, "A round starting less than the recovery time (Format & Times) after the round feeding it - heats to semi-finals, semi-finals to the final: the Recovery chip shows their races, and the edit bar says which race and how many minutes apart. Move a race, or add a break."},
		{HSCNoteFormatChanged, "An event whose size changed in RegattaCentral enough to need other races - 6 to 8 boats needs two heats and a Final: the chip shows its races. Choose one and Re-deal Event... gives the event its new races and deals in its boats waiting in Unplaced; every other race stays as it is."},
		{HSCNoteSideBySide, "Two boats of one school in adjacent lanes - crews that practise together - are outlined in amber; the Side by Side chip shows their races. The RD may want them apart: move one by hand. Building the draft already keeps unranked boats apart where it can; ranked boats stay where their ranking puts them."},
		{HSCNoteSmallRaces, "First-round races with two crews up to the Small race size on Format & Times (3 if blank). A small field may be worth merging into another race, for competition and a shorter day: select the race, then Merge Into.... A merged race counts all its crews, so it drops off the list. One-boat races have a chip of their own."},
		{HSCNoteEmptyRaces, "Races with no crew left to race - every crew moved out, or only crews you scratched - often left by merging. Select the race, then Remove.... A Final waiting for its heats' results isn't empty."},
		{HSCNoteMissingRounds, "Heats (or semi-finals) whose advance rule names a round their event doesn't have: a Final you removed, or heats you made by hand. Select one of the races, then Re-deal Event..., which adds the missing rounds."},
		{HSCGotoRacePlaceholder, "Above the # column: type a race number and press Enter to jump to it. A race the filters hide clears them."},
		{"Keyboard", "Click a race or a crew, then use the arrow keys. Up and Down choose the race above or below, skipping breaks, in the same lane. Left and Right choose the lane beside, with the race's grey block to the left of lane 1. Tab and Shift+Tab move through the filters and buttons, and Space presses the one in focus."},
		{HSCFilterAllRaces, "Above the Race column: shows one class, or every race of a boat size - all its levels, or one gender's - handy for seeing which races crews could merge between. The event's heats, semis and finals show together, in running order."},
		{HSCDraftFindPlaceholder, "Above the lanes: shows only the races with a crew whose school or stroke has all the words you type - say a school's races, for a coach. Works with the Race filter."},
	}},
	{Title: "Race", Intro: "Click a race's grey block - its #, Time and Race - to choose the race.", Items: []HSCHelpItem{
		{HSCMoveUpDown, "The arrow buttons move the race one place earlier or later in the day. Breaks stay between the same race numbers. An event's heats (or semi-finals, flights) are renumbered to stay in running order, and the finals' placeholders follow; the edit bar says when."},
		{HSCAddRace, "Adds an empty race - for example a second heat when you split an event, or its Final. Pick another class and it goes after that class's last race unless you choose the chosen race instead. A Final can be added even if the class still has its old straight final: relabel that one (say Heat 1). Then use Fill From Heats... on the new Final."},
		{HSCDragRace, "Press on a race's grey block (#, Time, Race) and move: drop it between two races to move it there. Hold Shift to move all of its event's races in that round, say its four heats. The dragged tile warns if a round would race before the one feeding it. Numbered rounds are renumbered to stay in running order. Esc cancels."},
		{HSCMoveTo, "Moves the race - or all of its event's races in that round, say its four heats, together - to a slot in the day you pick. They keep their order; breaks stay where they are; numbered rounds are renumbered to stay in running order. Warns if a round would race before the round that feeds it."},
		{HSCRelabel, "Changes the race's class, round (Heat 1, Final, ...) and advance rule as printed."},
		{HSCMergeInto, "Moves this race's crews into another race you pick, and removes this one. The list shows races of the same gender and boat size (a W 1x with any other W 1x level), since men's and women's events don't race together. Tick the box under it for every race of that gender, any boat; a men's race is never listed for a women's, or the other way round. Merging a heat away asks first: it's usually a Final that merges, into another Final or a heat. The race you pick keeps its class; the merged-in crews print their own class. When there are more crews than one race holds, they're dealt into the race you pick and a new one straight after it: the event with the most crews keeps the centre lanes, the merged-in crews take the outer ones. With flights that makes Flight 1 and 2; with heats a straight Final becomes Heat 1 and 2, plus a Final the recovery time after them. The note under the race you pick says what will happen."},
		{HSCRemoveRace, "Deletes the race. Only allowed when it holds no crews that would race - move or unplace them first. Crews you scratched go with it; clear a crew's Scratched tick on the Entries tab and it waits in Unplaced to be placed again."},
		{HSCRedeal, "Places the event's crews again by their rankings, leaving the rest of the draft alone, and places its crews waiting to be placed, such as a write-in. Use it after changing rankings or adding a write-in. In a merged race you pick the event: the other events' crews stay put, and a full race is split in two, as Merge Into splits crews that don't fit. It also adds the rounds the event's heats advance to and the draft is missing - a Final you removed, or the Final for heats you made by hand - filled from those heats, the recovery time after them. Semi-finals are added only for the heats the event would have been given; for others, add them by hand."},
		{HSCFillFromHeats, "For a Final or Petite Final you added: fills its lanes with \"1st / Heat 2\" style places from the heats you tick, in the standard lane pattern."},
	}},
	{Title: "Crew", Intro: "Click a crew's cell to choose it; an empty lane offers Place... and Set Placeholder... instead.", Items: []HSCHelpItem{
		{HSCDragCrew, "Press on a crew and move: drop it on any lane to move it there, or on another crew to swap the two. Near the top or bottom of the list it scrolls. Esc, or letting go anywhere else, cancels."},
		{HSCMoveBoat, "Moves the crew to another race and lane. If a crew is already there, the two swap."},
		{HSCUnplace, "Takes the crew out of its race and sets it aside, to place somewhere else later."},
		{HSCPlace, "Puts a set-aside crew into the empty lane you chose."},
		{HSCSetPlaceholder, "Writes one \"place from race\" lane by hand (say 4th from Heat 2), when Fill From Heats doesn't cover it."},
		{HSCExhibitionToggle, "The crew races but takes no place: the sheet prints EXH. Same as on the Entries tab."},
		{HSCScratchedToggle, "The crew isn't racing but keeps its lane: the sheet prints SCR. Same as on the Entries tab."},
	}},
}
