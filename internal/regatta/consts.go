package regatta

import "time"

const (
	// directorStaleThreshold - the RD stale banner appears once the freshest of
	// the four timing files is older than this; directorStaleInterval is how
	// often that age is re-checked (it is a wall-clock condition, not an event).
	directorStaleThreshold = 10 * time.Minute
	directorStaleInterval  = time.Minute

	// originPollInterval - how often the RD re-hashes the source workbook to
	// notice the origin was touched (persona-plan.md 3b step 1). Short enough
	// that the Apply banner is up by the time the RD switches back from Excel;
	// a Heat Sheet is small, and an unchanged hash reads nothing more.
	originPollInterval = 10 * time.Second
)

const (
	// regattaWidth is a touch wider than the pre-persona 800 so a start timer
	// row (title + three buttons + collected time) fits without sideways scroll.
	regattaWidth  = float32(900)
	regattaHeight = float32(600)

	// viewMargin - inset keeping view content off the window edge
	viewMargin = float32(20)

	// raceListMinHeight - floor for the scrolling race list. Deliberately well under
	// regattaHeight: the list shares the window with the title header, so a taller
	// floor would push the content past the window and force it to grow.
	raceListMinHeight = float32(120)

	// Race-tree column widths. The header row and every data row wrap each
	// column in a GridWrap of the matching width, so a bold header label sits
	// directly over its column and the values line up down the list.

	// colInset - horizontal padding fixedCell puts inside every column, so a
	// right-aligned value (e.g. the FT "awaiting start" placeholder) keeps a
	// gap from the column to its left (the Time Race button) rather than
	// bleeding onto it.
	colInset = float32(6)

	// startTimeColWidth - the collected / recorded start-time cell, wide enough
	// for "HH:MM:SS.d" and the FT's "awaiting start" placeholder plus the inset.
	// Shared by ST, FT and RD.
	startTimeColWidth = float32(130)

	// scheduledTimeColWidth - the workbook-sourced scheduled start time, shown
	// to every role. Wider than startTimeColWidth since its header ("Scheduled
	// Time") is the longer string.
	scheduledTimeColWidth = float32(140)

	// raceNumColWidth - the race tree's leading "Num" column, just the race
	// number (RaceDetail() drops it from the title text since it has its own
	// column here).
	raceNumColWidth = float32(60)

	// boatCountColWidth - the race tree's "Entries" column (reader.RaceData.
	// BoatCount), narrow like raceNumColWidth since it's also a short integer.
	boatCountColWidth = float32(60)

	// actionsColWidth - the start timer's Start Time / Clear / Restore button
	// group (three equal cells).
	actionsColWidth = float32(300)

	// statusColWidth - the ST lock note, the FT progress indicator, and the RD
	// approval indicator ("timing in progress" is the widest text).
	statusColWidth = float32(150)

	// winTimeColWidth - the RD's winning-time cell (fits the "Winning Time"
	// header plus the inset).
	winTimeColWidth = float32(120)

	// restartsColWidth - the RD's restart count.
	restartsColWidth = float32(80)

	// timeRaceColWidth - the finish timer's Time Race button (fits the button
	// plus the inset).
	timeRaceColWidth = float32(120)

	// publishColWidth - the primary finish timer's Publish button beside Time
	// Race (fits "Re-publish").
	publishColWidth = float32(120)
	// noteColWidth - the primary finish timer's race Note button, between
	// Time Race and Publish.
	noteColWidth = float32(80)
	// cancelColWidth - the primary finish timer's Cancel Race / Un-cancel
	// button, after Time Race.
	cancelColWidth = float32(110)

	// viewResultsColWidth - the Director/Awards "View Results" button (fits
	// the button plus the inset).
	viewResultsColWidth = float32(140)

	// streamerActionColWidth - the Streamer row's three on-air toggles (Run /
	// Clear Clock, Show / Clear Lanes, Show / Clear Results), equal cells sized
	// for the widest label, "Clear Results".
	streamerActionColWidth = float32(390)

	// Streamer on-air window sizes, fixed so an OBS crop and scale stay valid.
	// The lanes window is measured from the schedule (lanesWindowSize);
	// Results reuses the Referee Approval window's size, since it shows the
	// same grid.
	onAirClockWidth  = float32(900)
	onAirClockHeight = float32(320)

	// onAirMargin - the small margin around an on-air window's content.
	onAirMargin = float32(12)

	// onAirLanesWidthBuffer - spare width on the lanes window beyond the
	// schedule's longest line, so a longer school name added later (or a
	// wider one in another font) still fits without the window growing.
	onAirLanesWidthBuffer = float32(160)

	// onAirResultsWidthBuffer - the results window's spare width. Smaller
	// than the lanes window's: the School column is already as wide as the
	// schedule's longest name, and the window grows if a later one needs
	// more.
	onAirResultsWidthBuffer = float32(40)

	// onAirColGap - the space between two columns of the results table.
	onAirColGap = float32(16)

	// welcomeBannerWidth, welcomeBannerHeight - the wordmark as a prominent
	// centered header on the welcome-family views. ~6.5:1 to match the SVG's
	// viewBox so ImageFillContain leaves no letterbox gap.
	welcomeBannerWidth  = float32(600)
	welcomeBannerHeight = float32(92)

	// treeWordmarkWidth, treeWordmarkHeight - the wordmark on its own full-width
	// centered row above the race-tree metadata grid. Same ~6.5:1 ratio, sized
	// down for a working screen.
	treeWordmarkWidth  = float32(380)
	treeWordmarkHeight = float32(58)

	// treeRuleThickness - the rule under the wordmark, deliberately heavier than
	// widget.NewSeparator()'s 1px hairline so the wordmark, the details panel and
	// the race list read as three distinct zones.
	treeRuleThickness = float32(2)

	// headerBandVPad - vertical breathing room inside the filled column-header
	// band. Horizontal padding stays 0 so the header columns line up exactly
	// with the data rows below.
	headerBandVPad = float32(4)

	// versionWinWidth / versionWinHeight - the build-info window. Small: seven
	// short Key: Value rows, a source link, and a Close button.
	versionWinWidth  = float32(420)
	versionWinHeight = float32(320)
)
