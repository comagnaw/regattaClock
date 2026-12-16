package clock

import (
	"fmt"
	"time"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/timesync"
)

// The race clock: the finish timer's big display counts race time from the
// start timer's captured start, instead of sitting at 00:00.0 until the first
// boat crosses (docs/features/personas/finish-clock-from-start-investigation.md).
//
// It is display only. First Finish (F2) still records the first boat across
// the line, Lap (F4) still records each split as time behind the winner on
// this machine's monotonic clock, and the winning time is still derived from
// the two stored timestamps (deriveWinningTime). Nothing written to
// finish.json depends on the display.
//
//   - Before the first finish, with a usable start: the display counts from
//     the start.
//   - After the first finish: it keeps counting race time. With no usable
//     start it can only count from the first finish, and jumps forward to
//     race time once a start arrives that gives a plausible winning time.
//   - A start the start timer clears or restores is followed, and the
//     caption under the display says why it moved.
//   - Once the race clock's base is set it is computed from a monotonic
//     instant, so a later NTP re-measure or a wall-clock change never moves
//     it; only a different start does.

// raceClockFutureTolerance is how far in the future (after both machines'
// offset corrections) a start may sit and still run a race clock - residual
// skew between two NTP-corrected machines. The display reads 00:00.0 until
// the start is reached (formatDisplay). Further out, the start is treated as
// unusable.
const raceClockFutureTolerance = 5 * time.Second

// raceClockMode is what the display is counting from.
type raceClockMode int

const (
	// raceClockIdle - nothing: 00:00.0 before the first finish.
	raceClockIdle raceClockMode = iota
	// raceClockFromStart - the start timer's start (race time).
	raceClockFromStart
	// raceClockFromFirstFinish - the first finish: no usable start is known.
	raceClockFromFirstFinish
)

// syncRaceClock brings the display in line with the race's start record and
// timing state. Call it on the UI thread whenever either may have changed:
// the window opening, a fresh start.json, First Finish, Clear.
//
// It leaves a stopped clock, or a restored (saved or approved) result, alone:
// that display holds what it showed.
func (c *Clock) syncRaceClock() {
	if !c.canPersist() || c.raceCaption == nil {
		return
	}
	running := c.clockState.running()
	if !running && !c.clockState.isCleared {
		return
	}
	rec, known := c.startRecord(c.raceData.RaceNumber)
	if running {
		c.syncAfterFirstFinish(rec)
		return
	}
	c.syncBeforeFirstFinish(rec, known)
}

// syncBeforeFirstFinish runs, holds or idles the race clock while nobody has
// finished yet in this session.
func (c *Clock) syncBeforeFirstFinish(rec store.StartRecord, known bool) {
	if c.clockState.skipAutoWinningTime || c.raceTeamState() == store.StateApproved {
		// Re-timing an approved race: the recorded start belongs to the race
		// that already happened (initClear).
		c.idleRaceClock(common.EmptyString)
		return
	}
	if rec.StartedAt == nil {
		caption := common.EmptyString
		if known && len(rec.Cleared) > 0 {
			caption = common.RaceClockStartClearedCaption
		}
		c.idleRaceClock(caption)
		return
	}
	if c.raceMode == raceClockFromStart && rec.StartedAt.Equal(c.raceStart) {
		return // already counting from this start
	}

	now := time.Now()
	ref := timesync.Ref()
	elapsed := ref.Corrected(now).Sub(rec.Clock.Corrected(*rec.StartedAt))
	switch {
	case elapsed < -raceClockFutureTolerance:
		c.idleRaceClock(fmt.Sprintf(common.RaceClockStartUnusableCaption, common.RaceClockStartFutureReason))
		return
	case elapsed > maxPlausibleRace:
		c.idleRaceClock(fmt.Sprintf(common.RaceClockStartUnusableCaption, common.RaceClockStartStaleReason))
		return
	}

	// Freeze the correction now: from here the display is a monotonic count
	// from this local instant, immune to a later offset re-measure.
	c.clockState.showFrom(now.Add(-elapsed))
	c.raceMode = raceClockFromStart
	c.raceStart = *rec.StartedAt

	caption := common.RaceClockFromStartCaption
	if _, recorded := c.recordedFirstFinish(); recorded {
		caption = common.RaceClockRecordedCaption
	}
	c.setRaceCaption(caption + unverifiedSuffix(ref, rec.Clock))
	c.ensureTicker()
}

// syncAfterFirstFinish keeps the display on race time after First Finish. With
// a usable start the base is the first finish minus the winning time - the
// same subtraction deriveWinningTime makes from the stored timestamps -
// otherwise the display counts from the first finish.
func (c *Clock) syncAfterFirstFinish(rec store.StartRecord) {
	res := c.finishLog.Races[c.raceData.RaceNumber]
	if rec.StartedAt != nil && res.FirstFinishAt != nil && !c.clockState.skipAutoWinningTime {
		if c.raceMode == raceClockFromStart && rec.StartedAt.Equal(c.raceStart) {
			c.setRaceCaption(common.RaceClockCaption + unverifiedSuffix(res.FirstFinishClock, rec.Clock))
			return // keep counting from the base already set; no jump
		}
		wt := res.FirstFinishClock.Corrected(*res.FirstFinishAt).Sub(rec.Clock.Corrected(*rec.StartedAt))
		if wt > 0 && wt <= maxPlausibleRace {
			c.clockState.showFrom(c.clockState.splitStart().Add(-wt))
			c.raceMode = raceClockFromStart
			c.raceStart = *rec.StartedAt
			c.setRaceCaption(common.RaceClockCaption + unverifiedSuffix(res.FirstFinishClock, rec.Clock))
			c.ensureTicker()
			return
		}
	}

	caption := common.RaceClockFirstFinishCaption
	if rec.StartedAt == nil {
		caption = common.RaceClockAwaitingStartCaption
		if len(rec.Cleared) > 0 && c.raceMode == raceClockFromStart {
			caption = common.RaceClockStartClearedCaption
		}
	}
	c.setRaceCaption(caption)
	if c.raceMode == raceClockFromFirstFinish {
		return
	}
	c.clockState.showFrom(c.clockState.splitStart())
	c.raceMode = raceClockFromFirstFinish
	c.raceStart = time.Time{}
	c.ensureTicker()
}

// idleRaceClock stops a race clock that is counting before the first finish
// and puts the display back to 00:00.0, with caption saying why (or empty).
func (c *Clock) idleRaceClock(caption string) {
	c.setRaceCaption(caption)
	if c.raceMode == raceClockIdle && !c.clockState.displaying() {
		return
	}
	c.clockState.hideDisplay()
	c.raceMode = raceClockIdle
	c.raceStart = time.Time{}
	c.clock.Text = common.ZeroTime
	c.clock.Refresh()
}

// resetRaceClock forgets the race clock's base, for Clear: the next
// syncRaceClock starts from scratch.
func (c *Clock) resetRaceClock() {
	c.raceMode = raceClockIdle
	c.raceStart = time.Time{}
	c.setRaceCaption(common.EmptyString)
}

// setRaceCaption sets the line under the display.
func (c *Clock) setRaceCaption(caption string) {
	if c.raceCaption == nil || c.raceCaption.Text == caption {
		return
	}
	c.raceCaption.SetText(caption)
}

// recordedFirstFinish returns the first finish already recorded in this
// race's finish.json - a race reopened after First Finish but before any
// result was saved.
func (c *Clock) recordedFirstFinish() (time.Time, bool) {
	if !c.canPersist() {
		return time.Time{}, false
	}
	res, ok := c.finishLog.Races[c.raceData.RaceNumber]
	if !ok || res.FirstFinishAt == nil {
		return time.Time{}, false
	}
	return *res.FirstFinishAt, true
}

// unverifiedSuffix marks the caption when either clock's offset was not
// measured by NTP: real skew between the two machines would then go
// unnoticed, and the display would be off by it.
func unverifiedSuffix(a, b timesync.ClockRef) string {
	if a.Measured() && b.Measured() {
		return common.EmptyString
	}
	return common.RaceClockUnverifiedSuffix
}
