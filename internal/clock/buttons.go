package clock

import (
	"fmt"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

type buttons struct {
	// start - a button that starts the clock, which indicates the first boat of a race has reached the finish line.
	start *widget.Button

	// lap - a button that captures the difference in time from the previous lap time.
	// This captures a split time between two boats crossing the finish line.
	lap *widget.Button

	// stop - a button that stops the clock from running.  This should only be pushed when all boats have crossed the finish line.
	stop *widget.Button

	// clear - a button that clears all of the content captured for a race.  This button is only active when the clock has been stopped.
	clear *widget.Button

	// referee - a button that is activated on capture of winningTime and is used to gain refereee approval of OOF and finish times
	referee *widget.Button

	// save - the secondary FT's "Save and Close" button: a valid winning time
	// enables it; it writes the result unapproved and closes the window. Not
	// placed in the primary FT's panel.
	save *widget.Button

	// close - the primary FT's "Close" button. Disabled until the race is
	// approved (the persist gate), then closes the clock window. Not placed in
	// the secondary FT's panel.
	close *widget.Button

	// compare - the primary FT's "Compare Secondary" toggle: reveals a read-only
	// side-by-side view of the secondary team's result for this race, or hides
	// it. Disabled until the secondary team has a committed result; placed only
	// in the primary FT's panel (compare.go).
	compare *widget.Button
}

// initButtons - initialize buttons object
func (c *Clock) initButtons() {
	c.buttons.referee = c.initReferee()
	c.buttons.save = c.initSave()
	c.buttons.close = c.initClose()
	c.buttons.start = c.initStart()
	c.buttons.lap = c.initLap()
	c.buttons.stop = c.initStop()
	c.buttons.clear = c.initClear()
	c.buttons.compare = c.initCompare()
}

// initCompare - the Compare Secondary toggle, disabled until a valid secondary
// result exists for this race (refreshCompareButton).
func (c *Clock) initCompare() *widget.Button {
	b := widget.NewButton(common.CompareSecondaryButtonText, func() { c.toggleCompareSecondary() })
	b.Disable()
	return b
}

// initStart - initialize start button
func (c *Clock) initStart() *widget.Button {
	return widget.NewButton(
		common.StartButtonText,
		c.startFunc(),
	)
}

// startFunc - function used when the First Finish button (F2) is pushed.
// This marks the first boat crossing the finish line: the split stopwatch uses
// a monotonic time.Now(), while recordFirstFinish captures the corrected
// cross-machine timestamp for finish.json.
//
// A race reopened after a first finish was recorded (and before any result
// was saved) asks first: confirming replaces the recorded first finish with
// this press, so the winning time and the new splits measure from the same
// moment. The press time is taken before the dialog, so the time spent
// confirming does not count.
func (c *Clock) startFunc() func() {
	return func() {
		if !c.isNotRunning() || !c.clockState.isCleared || c.confirmingFirstFinish {
			return
		}
		at := time.Now()
		recorded, ok := c.recordedFirstFinish()
		if !ok {
			c.startTiming(at, false)
			return
		}
		c.confirmingFirstFinish = true
		dialog.ShowConfirm(
			common.ReplaceFirstFinishTitle,
			fmt.Sprintf(common.ReplaceFirstFinishMessageFormat, c.raceData.RaceNumber,
				recorded.Local().Format(common.FirstFinishTimeFormat)),
			func(yes bool) {
				c.confirmingFirstFinish = false
				if yes && c.isNotRunning() && c.clockState.isCleared {
					c.startTiming(at, true)
				}
			},
			c.window,
		)
	}
}

// startTiming starts the split stopwatch at the first finish and records it.
// replace overwrites a first finish already in finish.json.
func (c *Clock) startTiming(at time.Time, replace bool) {
	c.clockState.begin(at)
	c.clockState.isCleared = false
	c.ensureTicker()
	c.laps.firstLap()
	c.refreshContent()
	c.winningTime.Disable()
	c.recordFirstFinish(at, replace)
	c.syncRaceClock()
}

// initLap - initialize lap button
func (c *Clock) initLap() *widget.Button {
	return widget.NewButton(
		common.LapButtonText,
		c.lapFunc(),
	)
}

// lapFunc - function used when lap button is pushed
func (c *Clock) lapFunc() func() {
	return func() {
		if c.clockState.running() && c.lapCount < 6 {
			c.lapCount++
			formatted := c.getElapsedTime()
			place := strconv.Itoa(c.lapCount)
			c.laps.updateLap(
				c.lapCount-1,
				place,
				formatted,
				formatted,
				common.EmptyString,
			)
			c.refreshContent()
		}
	}
}

// initStop - initialize stop button
func (c *Clock) initStop() *widget.Button {
	return widget.NewButton(common.StopButtonText, func() {
		// Freeze the display at the race time shown. A race clock counting
		// before First Finish is not timing anything, so Stop leaves it.
		if c.clockState.running() {
			c.clock.Text = formatDisplay(c.clockState.halt())
			c.clock.Refresh()
		}
		c.refreshContent()
		c.winningTime.Enable()
		c.recordStop()
	})
}

// initClear - initialize clear button. Fully resets this race's in-memory
// timing state, not just the UI, so a fresh Start click always derives a
// fresh winning time rather than reusing a stale FirstFinishAt left over
// from a previous run in this same session. If the race was already
// approved, discarding it requires explicit confirmation first: Clear is
// meant for a mistaken first run before anything is committed, not a
// casual way to flush an official result. The run itself is not removed
// from disk: Clear writes only a ClearedAt stamp on it (recordClear), so the
// Streamer stops showing its winning time, and the run is replaced when the
// operator starts timing again.
func (c *Clock) initClear() *widget.Button {
	return widget.NewButton(common.ClearButtonText, func() {
		if !c.isNotRunning() {
			return
		}
		if c.raceTeamState() == store.StateApproved {
			res := c.finishLog.Races[c.raceData.RaceNumber]
			dialog.ShowConfirm(
				common.ClearApprovedRaceTitle,
				fmt.Sprintf(common.ClearApprovedRaceMessage, c.raceData.RaceNumber, res.WinningTime),
				func(yes bool) {
					if !yes {
						return
					}
					// The ST's recorded start is not a meaningful reference
					// point for a race that already happened - manual entry
					// only for the rest of this session (deriveWinningTime).
					c.clockState.skipAutoWinningTime = true
					c.performClear()
				},
				c.window,
			)
			return
		}
		c.performClear()
	})
}

// performClear resets this race's in-memory timing state and UI to a fresh,
// never-started state. Called directly for a not-yet-approved race, or
// after operator confirmation for an approved one (initClear).
func (c *Clock) performClear() {
	c.clockState.halt()
	c.clockState.isCleared = true
	if c.compareWindow != nil {
		c.compareWindow.Close() // this race is being started over
	}

	n := c.raceData.RaceNumber
	c.recordClear(c.finishLog.Races[n]) // before the reset: the stamp goes on the run being cleared
	c.setRace(n, store.RaceResult{RaceNumber: n})

	c.clock.Text = common.ZeroTime
	c.resetRaceClock()

	c.lapCount = 1

	c.results = initResults(c.raceData)

	c.initWinningTime()

	c.initButtons()

	c.initCommitStatus()

	c.window.SetContent(c.content())

	c.window.Content().Refresh()

	c.syncRaceClock() // a known start runs the race clock again
}

// initStart - initialize referee button.
// Default is that the button is disabled until a winnning time has
// been input by user.
func (c *Clock) initReferee() *widget.Button {
	button := widget.NewButton(
		common.RefereeButtonText,
		c.refereeFunc(),
	)
	button.Disable()
	return button
}

// refereeFunc - function used when referee button is pushed. It opens the
// independent Referee Approval window (referee_window.go).
func (c *Clock) refereeFunc() func() {
	return func() {
		c.showRefereeeApproval(c.raceData.RaceNumber)
	}
}

// refereeApprovalFunc - when the referee approves race results, mark the race
// approved and write finish.json. The clock window stays open so a later
// correction can be re-presented; refreshCommitStatus (from persistFinish) flips
// the status line to "Approved HH:MM:SS" and enables the Close button.
func (c *Clock) refereeApprovalFunc(raceNumber int) func(approve bool) {
	return func(approve bool) {
		if approve {
			c.persistFinish(true)
		}
	}
}

// initSave - initialize the secondary FT's "Save and Close" button. Disabled
// until a valid winning time is entered (via commitButton); on click it writes
// the result unapproved and closes the window. The secondary team never presents
// to a referee, so this is its terminal action (reconciliation.md).
func (c *Clock) initSave() *widget.Button {
	button := widget.NewButton(common.SaveAndCloseButtonText, func() {
		c.persistFinish(false)
		c.closeWindow()
	})
	button.Disable()
	return button
}

// initClose - initialize the primary FT's Close button. Disabled until the race
// is persisted (Approved for the primary FT); refreshCommitStatus enables it.
// It persists nothing - Referee Approval is the only commit.
func (c *Clock) initClose() *widget.Button {
	button := widget.NewButton(common.CloseButtonText, func() {
		c.closeWindow()
	})
	button.Disable()
	return button
}

// initPlace - initialize the place button
func (c *Clock) initPlace(rowNum int) *widget.Button {
	button := widget.NewButton(common.EmptyString, nil)
	button.Importance = widget.MediumImportance
	button.Resize(fyne.NewSize(100, 30)) // Set minimum size
	button.OnTapped = c.placeButtonOnTappedFunc(rowNum)
	return button
}

// placeButtonOnTappedFunc - function used when the place button is pushed
func (c *Clock) placeButtonOnTappedFunc(row int) func() {
	return func() {
		if c.isNotRunning() {
			if laneNum := c.laps.getLaneNum(row); laneNum != badLaneNum {
				dialog.ShowCustom(
					fmt.Sprintf(common.EditPlaceTitle, row+1),
					common.CloseButtonText,
					placeSelectionCell(c.placeSelection(row, laneNum)),
					c.window,
				)
			}
		}
	}
}
