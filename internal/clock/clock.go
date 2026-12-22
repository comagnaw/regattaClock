package clock

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/text"
)

// Clock - represents the data used to track the time for a particular race
type Clock struct {

	// clock - the visual digital clock used to time the race
	clock *canvas.Text

	// laps - slice of OOF, Place, Split, Time as fyne widgets
	laps

	// lapCount - used to track progression of race as lap button is pushed
	lapCount int

	// results - bottom table which reflects lane info from raceData and finishing times from laps
	results

	// winningTime - entry field used to collect the final time of the first boat that crosses the finish line
	winningTime *widget.Entry

	// buttons - object which holds various buttons used for clock
	buttons

	// clockState - object used to track progress of clock usage for timing the race
	clockState *clockState

	// RegattaData - data for all races in the scheduled regatta
	RegattaData *reader.RegattaData

	// raceData - data that reflects information about one particular race
	raceData reader.RaceData

	// window - reference to the fyne.Window object that makes up the race clock
	window fyne.Window

	// App - reference to the fyne.App object that is running
	App fyne.App

	// session / finishLog - set by WithFinishLog for a finish timer. When both
	// are present the clock persists to finish.json: an in-progress RaceResult
	// on Start, the full RaceResult on Save / Referee Approval. Nil for a
	// director-opened clock, which does not write.
	session   persona.Session
	finishLog *store.FinishLog

	// startLog - the start timer's start.json, mirrored read-only, set by
	// WithStartLog. The winning time is derived from the ST start time for this
	// race; UpdateStartTime replaces this when the watcher delivers a fresh one.
	startLog *store.StartLog

	// secondaryFinish - the SECONDARY team's finish.json, mirrored read-only for
	// the primary finish timer's Compare Secondary view (compare.go). Set by
	// WithSecondaryFinish; UpdateSecondaryFinish replaces it when the watcher
	// delivers a fresh one. nil for every non-PFT clock. Never written.
	secondaryFinish *store.FinishLog

	// compareWindow - the independent, non-blocking Compare Secondary window
	// while it is open; nil otherwise. Guards against a second one, refreshed in
	// place on a live secondary update, and closed on clock teardown.
	compareWindow fyne.Window

	// derivedWinningTime - the value last auto-filled into winningTime from the
	// ST start time. A referee edit makes winningTime.Text differ from this, and
	// a reactive recompute then leaves the manual value alone (persona-plan.md
	// 2.1: the manual entry is an always-available override).
	derivedWinningTime string

	// raceCaption - the line under the display saying what it counts from
	// (raceclock.go). Built once in NewClock so Clear's content rebuild keeps it.
	raceCaption *widget.Label

	// raceMode / raceStart - what the display counts from, and the start
	// timer's StartedAt behind it when that is the start (raceclock.go).
	raceMode  raceClockMode
	raceStart time.Time

	// confirmingFirstFinish - the replace-first-finish confirmation is open,
	// so a second F2 does not stack another one.
	confirmingFirstFinish bool

	// awaitingStart - Start was clicked with no ST start time for this race yet;
	// the winning time recomputes when one arrives (persona-plan.md 2.2).
	awaitingStart bool

	// winningNote - helper line under the Winning Time field saying where the
	// pre-filled value came from, or why there is none (persona-plan.md 2.1).
	winningNote *widget.Label

	// skew banner (persona-plan.md 2.1) - shown when the two machines' offsets
	// disagree by more than timesync.SkewWarnThreshold. Dismissible; once
	// dismissed it stays hidden for the life of the window.
	skewBanner    *fyne.Container
	skewLabel     *widget.Label
	skewDismissed bool

	// schedule-conflict refresh (persona-plan.md 3c). When the watched
	// schedule changes while this clock is open, UpdateSchedule refreshes the
	// lane labels without touching lap rows / OOF / winning time, highlights the
	// lanes that moved, and shows the notice banner.
	raceTitle      *canvas.Text
	resultsTable   *widget.Table
	changedLanes   map[int]bool
	scheduleBanner *fyne.Container
	scheduleLabel  *widget.Label

	// commitStatus - line under the approval panel: Pending until the race is
	// persisted, then "Saved HH:MM:SS" (secondary FT) or "Approved HH:MM:SS"
	// (primary FT). Nil for a director-opened clock.
	commitStatus *widget.Label

	// refereeWindow - the independent Referee Approval window while it is open;
	// nil otherwise. Guards against opening a second one and lets the clock close
	// it on teardown (referee_window.go).
	refereeWindow fyne.Window

	// clockClosed - set when the clock window's own close handler runs, so the
	// referee window's close handler knows not to restore or re-raise a clock
	// that is going away.
	clockClosed bool

	// AfterClose - optional callback fired once when the clock window closes,
	// so a finish timer's race tree can pick up saved results.
	AfterClose func()

	// OnCommit - optional callback fired every time persistFinish successfully
	// writes finish.json, so a finish timer's own race tree row can refresh
	// live while the clock window stays open (e.g. primary FT Referee Approval,
	// which deliberately leaves the window open for a later correction).
	OnCommit func()

	// closeOnce makes closeWindow idempotent, so a Save and Close tap (which
	// closes the window itself) followed by the parent tearing the window down
	// does not drive the fyne close path twice.
	closeOnce sync.Once
}

// closeWindow closes the clock window at most once. Use it for every
// programmatic close (Save and Close, the primary FT's Close button) so a
// later teardown is a no-op rather than a double close.
func (c *Clock) closeWindow() {
	c.closeOnce.Do(func() { c.window.Close() })
}

// raceTeamState reports this clock's race's canonical team state
// (store.TeamState), derived from the in-memory finish.json/start.json
// mirrors (race-state-machine.md). A missing finishLog or an unrecorded
// race both fall through to store.StateNotStarted via the zero-value
// RaceResult/StartRecord DeriveTeamState receives.
func (c *Clock) raceTeamState() store.TeamState {
	if c.finishLog == nil {
		return store.StateNotStarted
	}
	res := c.finishLog.Races[c.raceData.RaceNumber]
	start, _ := c.startRecord(c.raceData.RaceNumber)
	return store.DeriveTeamState(start, res)
}

// clockState - object used to determine progress of the clock usage for timing the race.
//
// Two time bases are kept apart. startTime is the split stopwatch: the
// first-finish moment every Lap split is measured from, on this machine's
// monotonic clock. displayBase is what the big display counts from: the
// race start when the start timer's start is usable (raceclock.go), else the
// first finish. Splits never depend on displayBase.
//
// isRunning, startTime, displayOn, displayBase and tickerOn are shared with
// the display goroutine (startClockUpdate), so they are guarded by mu and read
// or written only through the methods below. The remaining fields are touched
// only on the UI thread.
type clockState struct {

	// mu guards isRunning, startTime, displayOn, displayBase and tickerOn.
	mu sync.Mutex

	// isRunning the start button has been pushed, the clock time is progressing and the stop button has not been pushed
	isRunning bool

	// startTime the timestamp collected when the start button is selected and used as basis for collecting lap times
	startTime time.Time

	// displayOn - the big display is counting up from displayBase: from the
	// race start before the first finish (a race clock), and until Stop.
	displayOn bool

	// displayBase - the local, monotonic instant the display counts from.
	displayBase time.Time

	// tickerOn - a startClockUpdate goroutine is live. It runs only while the
	// display is counting, so an idle or stopped window does not wake every
	// 100ms.
	tickerOn bool

	// isCleared the clear button has been pushed and the clock should return to common.ZeroTime
	isCleared bool

	// stopChan go channel used to signal stoppage of the clock
	stopChan chan struct{}

	// stopOnce guards stopChan so the ticker can be stopped more than once (the
	// window close handler, and tests) without a double-close panic.
	stopOnce sync.Once

	// skipAutoWinningTime is set only when the operator confirmed discarding
	// an already-approved result to re-time the race (initClear). The Start
	// Timer's recorded start is not a meaningful reference point for a race
	// that already happened, so deriveWinningTime leaves the field for
	// manual entry for the rest of this clock session rather than
	// auto-filling from stale/irrelevant timing data.
	skipAutoWinningTime bool
}

// stopTicker signals the 100ms update goroutine to exit for good: the window
// is closing. Idempotent.
func (s *clockState) stopTicker() {
	s.stopOnce.Do(func() { close(s.stopChan) })
}

// closed reports whether stopTicker has run.
func (s *clockState) closed() bool {
	select {
	case <-s.stopChan:
		return true
	default:
		return false
	}
}

// running reports whether the clock is running.
func (s *clockState) running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isRunning
}

// begin starts the split stopwatch from at, the first finish. A display
// already counting (a race clock) carries on from its base; otherwise the
// display counts from the first finish too.
func (s *clockState) begin(at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.startTime = at
	s.isRunning = true
	if !s.displayOn {
		s.displayBase = at
		s.displayOn = true
	}
}

// halt stops the clock and the display and returns the display's final
// elapsed time, 0 if it was not counting. The start time is kept.
func (s *clockState) halt() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	var shown time.Duration
	if s.displayOn {
		shown = time.Since(s.displayBase)
	}
	s.isRunning = false
	s.displayOn = false
	return shown
}

// splitStart is the split stopwatch's base, the first-finish instant.
func (s *clockState) splitStart() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startTime
}

// showFrom makes the display count from base.
func (s *clockState) showFrom(base time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.displayBase = base
	s.displayOn = true
}

// hideDisplay stops the display counting; the split stopwatch is untouched.
func (s *clockState) hideDisplay() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.displayOn = false
}

// displaying reports whether the display is counting.
func (s *clockState) displaying() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.displayOn
}

// displayElapsed is the time the display shows now.
func (s *clockState) displayElapsed() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.displayBase)
}

// elapsed is the time since the clock's start time.
func (s *clockState) elapsed() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.startTime)
}

// claimTicker reports whether the caller should start a display goroutine:
// true at most once until that goroutine releases it (tickRunning).
func (s *clockState) claimTicker() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tickerOn {
		return false
	}
	s.tickerOn = true
	return true
}

// tickRunning is the display goroutine's per-tick check. While the display
// counts it returns the elapsed time and true; once it has stopped it releases
// the ticker claim and returns false, in the same critical section, so a
// concurrent begin + claimTicker either sees the claim still held (and this
// goroutine keeps going) or released (and starts a new one).
func (s *clockState) tickRunning() (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.displayOn {
		s.tickerOn = false
		return 0, false
	}
	return time.Since(s.displayBase), true
}

// releaseTicker drops the ticker claim when the goroutine exits on stopChan.
func (s *clockState) releaseTicker() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickerOn = false
}

// NewClock - generates Clock object
func NewClock(parent fyne.App, regattaData *reader.RegattaData, race reader.RaceData) *Clock {

	raceClock := &Clock{
		clock:       text.Header1(common.ZeroTime),
		raceCaption: text.NoteCenter(common.EmptyString),
		laps:        make([]lapRow, 6),
		lapCount:    1,
		results:     initResults(race),

		clockState: &clockState{
			isRunning: false,
			isCleared: true,
			stopChan:  make(chan struct{}),
		},
		RegattaData: regattaData,
		raceData:    race,
		window:      parent.NewWindow(fmt.Sprintf(common.ClockWindowTitleFormat, race.RaceNumber)),
		App:         parent,
	}

	raceClock.initButtons()
	raceClock.initWinningTime()
	raceClock.initCommitStatus()

	return raceClock
}

// WithFinishLog binds this clock to a finish timer's session and in-memory
// finish.json mirror, turning on persistence and rehydration. Returns the clock
// for chaining. A clock without it (director) neither writes nor rehydrates.
func (c *Clock) WithFinishLog(session persona.Session, log *store.FinishLog) *Clock {
	c.session = session
	c.finishLog = log
	return c
}

// WithStartLog binds the start timer's start.json mirror, the source of the
// derived winning time. Safe to pass an empty log; safe to omit entirely for a
// director-opened clock, which does not derive.
func (c *Clock) WithStartLog(log *store.StartLog) *Clock {
	c.startLog = log
	return c
}

// WithSecondaryFinish binds the SECONDARY team's finish.json mirror for the
// primary finish timer's read-only Compare Secondary view. Safe to pass nil or
// an empty log; omit entirely for any non-PFT clock. The clock never writes it.
func (c *Clock) WithSecondaryFinish(log *store.FinishLog) *Clock {
	c.secondaryFinish = log
	return c
}

// UpdateSecondaryFinish replaces the secondary-team mirror when the watcher
// delivers a fresh finish.json, refreshing the Compare Secondary button and, if
// the compare window is open, its contents. Call on the UI thread.
func (c *Clock) UpdateSecondaryFinish(log *store.FinishLog) {
	c.secondaryFinish = log
	c.refreshCompareButton()
	if c.compareWindow == nil {
		return
	}
	if res, ok := c.comparableSecondaryResult(c.raceData.RaceNumber); ok {
		c.compareWindow.SetContent(c.compareBody(res))
	} else {
		c.compareWindow.Close() // the secondary result went away or lost its winning time
	}
}

// applyWindowTitle puts the race number and, once the persona is bound, the
// operator's role in the window's OS title bar - the same "<what> — <role>"
// shape the main window uses (regatta.go). A director-opened clock has no
// persona label and keeps the plain "Race N Clock".
func (c *Clock) applyWindowTitle() {
	title := fmt.Sprintf(common.ClockWindowTitleFormat, c.raceData.RaceNumber)
	if c.session.Label != common.EmptyString {
		title = fmt.Sprintf(common.WindowTitleFormat, title, c.session.Label)
	}
	c.window.SetTitle(title)
}

// isPrimaryFinish reports whether this clock belongs to the Primary Finish
// Timer - the only persona that reviews the secondary team's data.
func (c *Clock) isPrimaryFinish() bool {
	return c.session.Role == persona.RoleFinish && c.session.Team == persona.TeamPrimary
}

// canPersist reports whether this clock should read from and write to
// finish.json.
func (c *Clock) canPersist() bool {
	return c.finishLog != nil && c.session.Role == persona.RoleFinish
}

// isSecondaryFinish reports whether this clock belongs to the Secondary Finish
// Timer. Its results are a backup data source for the primary FT and for
// reconciliation, never presented to a referee, so it has no Referee Approval
// step: Save is the terminal action and it writes RaceResult.Approved = false
// (docs/features/personas/closed/reconciliation.md).
func (c *Clock) isSecondaryFinish() bool {
	return c.session.Role == persona.RoleFinish && c.session.Team == persona.TeamSecondary
}

// commitButton is the button a valid winning time enables: Referee Approval for
// the primary FT (which then gates Save), or Save directly for the secondary FT.
func (c *Clock) commitButton() *widget.Button {
	if c.isSecondaryFinish() {
		return c.buttons.save
	}
	return c.buttons.referee
}

// OpenRaceClock - opens the Clock app so that a race can be timed
func (c *Clock) OpenRaceClock() {

	c.applyWindowTitle()
	c.window.SetContent(c.content())
	c.window.Resize(fyne.NewSize(clockWidth, clockHeight))

	// Lap widgets exist only after content() runs, so a saved race is restored
	// here rather than in NewClock.
	c.rehydrate()

	// Set up keyboard handler for this window
	c.window.Canvas().SetOnTypedKey(c.setupKeyboardHandler())

	// With the start timer's start already known, the display opens counting
	// race time (raceclock.go); syncRaceClock starts its ticker.
	c.syncRaceClock()

	// Set up window close handler to clean up the goroutine
	c.window.SetOnClosed(func() {
		c.clockClosed = true
		if c.refereeWindow != nil {
			c.refereeWindow.Close()
		}
		if c.compareWindow != nil {
			c.compareWindow.Close()
		}
		c.clockState.stopTicker()
		if c.AfterClose != nil {
			c.AfterClose()
		}
	})

	c.window.Show()
}

// ensureTicker starts the display goroutine if the display is counting and
// none is live. Call it whenever the display starts counting. A no-op once
// the window has closed.
func (c *Clock) ensureTicker() {
	if !c.clockState.displaying() || c.clockState.closed() || !c.clockState.claimTicker() {
		return
	}
	go c.startClockUpdate()
}

// Focus shows the clock window and brings it to the front - Time Race on a
// race whose clock is already open.
func (c *Clock) Focus() {
	c.window.Show()
	c.window.RequestFocus()
}

// startClockUpdate - go routine which displays the running clock. It exits
// when the display stops (ensureTicker starts the next one) or the window
// closes, and repaints only when the shown text changes.
func (c *Clock) startClockUpdate() {
	ticker := time.NewTicker(100 * time.Millisecond) // Update every 0.1 seconds
	defer ticker.Stop()

	last := common.EmptyString
	for {
		select {
		case <-ticker.C:
			elapsed, ok := c.clockState.tickRunning()
			if !ok {
				return
			}
			formatted := formatDisplay(elapsed)
			if formatted == last {
				continue
			}
			last = formatted
			// Use fyne.Do to update UI on the main thread
			fyne.Do(func() {
				// A tick queued just before Stop or a re-base must not
				// overwrite the value set there.
				if c.clock != nil && c.clockState.displaying() {
					c.clock.Text = formatted
					c.clock.Refresh()
				}
			})
		case <-c.clockState.stopChan:
			c.clockState.releaseTicker()
			return
		}
	}
}

// getElapsedTime - format of clock as elapsed time from when the clock was started
func (c *Clock) getElapsedTime() string {
	return formatTime(c.clockState.elapsed())
}

// isNotRunning - returns true if clockState.isRunning is false
func (c *Clock) isNotRunning() bool {
	return !c.clockState.running()
}

// hasWinningTime - return bool based on if winningTime is empty string
func (c *Clock) hasWinningTime() bool {
	return c.winningTime.Text != common.EmptyString
}

// refreshContent - repaints the laps and results
func (c *Clock) refreshContent() {

	// Calculate time adjustments if winning time is set
	var timeAdjustment time.Duration
	if c.hasWinningTime() {
		timeAdjustment, _ = parseTime(c.winningTime.Text)
	}

	for row := range c.laps {

		if !c.laps.emptySplit(row) {
			c.adjustTime(row, timeAdjustment)
		}

		if c.isNotRunning() {
			c.laps[row].oofLaneNum.Enable()
			c.laps[row].split.OnChanged = c.splitEntryOnChangedFunc(row, timeAdjustment)
		} else {
			c.laps[row].oofLaneNum.Disable()
		}
	}

}

// splitEntryOnChangeFunc - function used to when split is updated by user. This will update
// the calculatedTime in laps, time and splits in results.
func (c *Clock) splitEntryOnChangedFunc(row int, timeAdjustment time.Duration) func(newSplit string) {
	return func(newSplit string) {
		if c.isNotRunning() {
			if laneNum := c.laps.getLaneNum(row); laneNum != badLaneNum {
				c.adjustTime(row, timeAdjustment)
				c.window.Content().Refresh()
			}
		}
	}
}

// renumberPlaces - the one rule for every lane's place, applied after any
// change to the order of finish or to a place. Walking the lap rows in the
// order the boats crossed the line:
//   - an exhibition boat (schedule status EXH) takes no place: it reads EXH;
//   - a DQ / DNF / DNS boat keeps its status and takes no place;
//   - a dead-heat row shares the place of the placed boat directly above it
//     (only EXH rows may sit between them);
//   - every other placed boat's place is one more than the number of placed
//     boats above it, so a tie skips places: 2, 2, 4.
//
// A dead heat whose boat above is no longer placed (it was DQ'd, say) is
// dissolved. Rows with no lane, or a lane with no place yet, are left alone.
func (c *Clock) renumberPlaces() {
	placed, last := 0, 0
	prevPlaced := false // the nearest non-EXH laned row above holds a place
	for i := range c.laps {
		lRow := &c.laps[i]
		laneNum := getGoodLaneNum(lRow.oofLaneNum.Text)
		if laneNum == badLaneNum {
			continue
		}
		if c.isExhibition(laneNum) {
			c.results.updatePlace(laneNum, common.RaceExhibition)
			lRow.place.Text = common.RaceExhibition
			lRow.deadHeat = false
			continue
		}
		// A lane that was an exhibition boat's row before the order of
		// finish changed is placed again.
		if !c.results.isNextPlace(laneNum) && !c.results.isPlace(laneNum) && c.results.place(laneNum) != common.RaceExhibition {
			lRow.deadHeat = false // DQ / DNF / DNS, or no place yet
			prevPlaced = false
			continue
		}
		placed++
		if lRow.deadHeat && !prevPlaced {
			lRow.deadHeat = false
		}
		place := placed
		if lRow.deadHeat {
			place = last
		}
		c.results.updatePlace(laneNum, strconv.Itoa(place))
		lRow.place.Text = strconv.Itoa(place)
		last, prevPlaced = place, true
	}
}

// deadHeatAbove returns the row index of the placed boat a dead heat on row
// would tie with - the nearest laned row above that is not an exhibition
// boat - and whether it holds a place. False when row has no such boat
// above, so the Dead Heat option is not offered.
func (c *Clock) deadHeatAbove(row int) (int, bool) {
	for i := row - 1; i >= 0; i-- {
		lane := c.laps.getLaneNum(i)
		if lane == badLaneNum {
			continue
		}
		if c.isExhibition(lane) {
			continue
		}
		return i, c.results.isNextPlace(lane) || c.results.isPlace(lane)
	}
	return 0, false
}

// isExhibition reports whether the schedule marks lane as an exhibition boat.
func (c *Clock) isExhibition(lane int) bool {
	return c.raceData.Lanes[lane].Status == reader.StatusExhibition
}

// hasDeadHeat reports whether any lap row is tied with the boat above it, so
// the order of finish is re-placed as lanes are entered.
func (c *Clock) hasDeadHeat() bool {
	for _, l := range c.laps {
		if l.deadHeat {
			return true
		}
	}
	return false
}

// hasExhibition reports whether the race has an exhibition boat, so the
// order of finish is re-placed as lanes are entered.
func (c *Clock) hasExhibition() bool {
	for _, e := range c.raceData.Lanes {
		if e.Status == reader.StatusExhibition {
			return true
		}
	}
	return false
}

// adjustPlaceForDQ - using old place number from DQ'd lane, decrease the place for other non-DQ'd lanes
func (c *Clock) adjustPlaceForDQ(oldPlaceNum int) {
	for _, lRow := range c.laps {
		if laneNum := getGoodLaneNum(lRow.oofLaneNum.Text); laneNum != badLaneNum {
			if currentPlaceNum := getGoodPlaceNum(c.results.place(laneNum)); currentPlaceNum != badLaneNum {
				if currentPlaceNum > oldPlaceNum {
					newPlaceNum := strconv.Itoa(currentPlaceNum - 1)
					c.results.updatePlace(laneNum, newPlaceNum)
					lRow.place.Text = newPlaceNum
				}
			}
		}
	}
}

// adjustTime - with provided row and timeAdjustment, add split and timeAdjustment and
// update laps calculatedTime and results time fields.
func (c *Clock) adjustTime(row int, timeAdjustment time.Duration) {
	if splitTime, err := parseTime(c.laps.split(row)); err == nil {

		adjustedTime := formatTime(splitTime + timeAdjustment)

		c.laps.setCalculatedTime(row, adjustedTime)

		if laneNum := c.laps.getLaneNum(row); laneNum != badLaneNum {
			c.results.updateFromLapRows(laneNum, row, c.laps)
		}
	}
}

// parseTime - parses a time string in format "00:00.0" and converts to time.Duration
func parseTime(timeStr string) (time.Duration, error) {
	if timeStr == common.EmptyString {
		return 0, nil
	}

	// Try parsing as "00:00.0" format first
	parts := strings.Split(timeStr, ":")
	if len(parts) == 2 {
		minutes, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, fmt.Errorf("invalid minutes")
		}

		secondsParts := strings.Split(parts[1], ".")
		if len(secondsParts) != 2 {
			return 0, fmt.Errorf("invalid seconds format")
		}

		seconds, err := strconv.Atoi(secondsParts[0])
		if err != nil {
			return 0, fmt.Errorf("invalid seconds")
		}

		tenths, err := strconv.Atoi(secondsParts[1])
		if err != nil {
			return 0, fmt.Errorf("invalid tenths")
		}

		return time.Duration(minutes)*time.Minute +
			time.Duration(seconds)*time.Second +
			time.Duration(tenths)*100*time.Millisecond, nil
	}

	return 0, fmt.Errorf("invalid time format")
}

// FormatElapsed is formatDisplay for other packages: an elapsed race time as
// the race clock shows it ("MM:SS.m", a negative duration reading 00:00.0).
// The Streamer overlay clock uses it so the stream and the finish line read alike.
func FormatElapsed(d time.Duration) string { return formatDisplay(d) }

// formatDisplay formats the display's elapsed time. A race clock can sit a
// moment before its start when the two machines' clocks disagree slightly;
// it reads 00:00.0 until the start is reached.
func formatDisplay(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return formatTime(d)
}

// formatTime - formats a time.Duration to "00:00.0"
func formatTime(d time.Duration) string {
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60
	tenths := int(d.Milliseconds()/100) % 10
	return fmt.Sprintf(common.ClockFormatter, minutes, seconds, tenths)
}
