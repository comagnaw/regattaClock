package clock

import (
	"fmt"
	"strconv"
	"time"

	"fyne.io/fyne/v2/dialog"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/timesync"
)

// maxPlausibleRace bounds the derived winning time. A value that is negative or
// longer than this means the ST start time is bad or stale, so the auto-fill is
// suppressed and manual entry stands (persona-plan.md 2.1).
const maxPlausibleRace = 30 * time.Minute

// minPlausibleRace is the shortest winning time that looks like a real race.
// Below this the value still pre-fills - it is the honest computation - but the
// note warns that the ST start and the first finish were only seconds apart,
// which usually means a back-to-back test rather than a race.
const minPlausibleRace = 30 * time.Second

// recordFirstFinish stamps the FT's clock-Start moment onto finish.json as an
// in-progress RaceResult. This is what engages the Start Timer lock for the
// race (persona-plan.md section 9). A write failure is logged but never blocks
// timing: store.SaveFinish stages the write through a local write-ahead
// journal (persona-plan.md section 13) and only ever returns an error here
// when that local staging write itself fails - a rarer, more serious
// condition than the shared path being unreachable. An unreachable shared
// path never surfaces as an error at all; it becomes a journal.Manager
// Status the operator sees (or will see, once a status banner lands).
//
// at is the First Finish press; replace overwrites a first finish already
// recorded (the operator confirmed it, startFunc).
func (c *Clock) recordFirstFinish(at time.Time, replace bool) {
	if !c.canPersist() {
		return
	}

	// Store the raw local timestamp and the offset separately - never a
	// pre-corrected time - so a bad NTP offset found later can be recomputed
	// away (persona-plan.md 2.1). .UTC() also strips the monotonic reading that
	// would otherwise be lost silently at marshal time.
	ff := at.UTC()
	ref := timesync.Ref()
	n := c.raceData.RaceNumber

	res := c.finishLog.Races[n]
	res.RaceNumber = n
	if res.FirstFinishAt == nil || replace {
		res.FirstFinishAt = &ff
		res.FirstFinishClock = ref
		res.StoppedAt = nil // a new timing run
		res.ClearedAt = nil // the run a Clear retracted is replaced
	}
	res.LaneMapHash = c.currentLaneMapHash()
	res.UpdatedAt = time.Now().UTC()
	c.setRace(n, res)

	// Pre-fill the winning time from the ST start time before the write, so the
	// audited ST side (StartedAt / StartedAtClock) lands in the same finish.json.
	c.deriveWinningTime()

	if err := store.SaveFinish(c.session, c.finishLog); err != nil {
		applog.Error("finish log write failed", "component", "clock", "race", n, "err", err)
		return
	}
	applog.Info("clock started", "component", "clock", "race", n)
	c.refreshCommitStatus()
}

// recordStop stamps StoppedAt on finish.json once the primary FT is done
// collecting times and clicks Stop - the signal other personas can observe
// as "Pending Approval" without seeing the winning time itself early (that's
// still written only at Approval, persistFinish). No-op for the secondary
// team - it has no approval gate to await.
func (c *Clock) recordStop() {
	if !c.canPersist() || !c.isPrimaryFinish() {
		return
	}
	n := c.raceData.RaceNumber

	res := c.finishLog.Races[n]
	res.RaceNumber = n
	stopped := time.Now().UTC()
	res.StoppedAt = &stopped
	c.setRace(n, res)

	if err := store.SaveFinish(c.session, c.finishLog); err != nil {
		applog.Error("finish log write failed", "component", "clock", "race", n, "err", err)
		return
	}
	applog.Info("clock stopped", "component", "clock", "race", n)
	c.refreshCommitStatus()
}

// recordClear stamps ClearedAt on the timing run the primary FT just
// cleared and writes it, so readers of finish.json (the Streamer's winning
// time) learn the race is being timed again. Only the stamp is written: the
// run itself - first finish, laps, winning time - stays on disk until the
// next First Finish press replaces it, so a mistaken Clear loses nothing.
// prev is the race as it was before Clear reset it in memory. A run with no
// first finish has nothing to retract, so nothing is written.
func (c *Clock) recordClear(prev store.RaceResult) {
	if !c.canPersist() || !c.isPrimaryFinish() || prev.FirstFinishAt == nil {
		return
	}
	n := c.raceData.RaceNumber
	cleared := time.Now().UTC()
	prev.RaceNumber = n
	prev.ClearedAt = &cleared
	prev.UpdatedAt = cleared
	c.setRace(n, prev)

	if err := store.SaveFinish(c.session, c.finishLog); err != nil {
		applog.Error("finish log write failed", "component", "clock", "race", n, "err", err)
		return
	}
	applog.Info("timing run cleared", "component", "clock", "race", n)
}

// deriveWinningTime pre-fills winningTime with the finish timer's Start click
// minus the start timer's start time, each shifted by its own machine's measured
// offset (persona-plan.md 2.1). The field stays editable and a referee override
// is never touched. Returns true when it applied (or refreshed) a derived value.
//
//   - No FirstFinishAt: the FT has not started this race; nothing to derive.
//   - No ST start time yet: show the "waiting for start time" placeholder and
//     recompute when UpdateStartTime delivers one (persona-plan.md 2.2).
//   - Negative or implausibly long: the ST time is bad or stale; suppress the
//     auto-fill and leave manual entry.
//   - skipAutoWinningTime: the operator confirmed re-timing a previously
//     approved race (initClear) - the ST's recorded start is not a
//     meaningful reference point for a race that already happened, so the
//     field is left for the referee's own entry for the rest of this
//     session.
func (c *Clock) deriveWinningTime() bool {
	if !c.canPersist() || c.clockState.skipAutoWinningTime {
		return false
	}
	n := c.raceData.RaceNumber
	res, ok := c.finishLog.Races[n]
	if !ok || res.FirstFinishAt == nil {
		return false
	}

	rec, ok := c.startRecord(n)
	if !ok || rec.StartedAt == nil {
		c.awaitStartTime()
		return false
	}

	finish := res.FirstFinishClock.Corrected(*res.FirstFinishAt)
	start := rec.Clock.Corrected(*rec.StartedAt)
	wt := derivedWinningTime(rec, res)

	applog.Info("winning time derived", "component", "clock", "race", n,
		"seconds", wt.Seconds(),
		"first_finish", finish.UTC().Format(time.RFC3339Nano),
		"start", start.UTC().Format(time.RFC3339Nano),
		"ft_offset_ms", res.FirstFinishClock.Offset.Milliseconds(),
		"st_offset_ms", rec.Clock.Offset.Milliseconds())

	c.awaitingStart = false
	c.checkSkew(rec.Clock, res.FirstFinishClock)

	switch {
	case wt <= 0:
		applog.Warn("derived winning time is negative; manual entry stands",
			"component", "clock", "race", n, "seconds", wt.Seconds())
		c.noteWinningTime(fmt.Sprintf(common.WinningTimeNegativeNote, (-wt).Round(time.Millisecond)))
		return false
	case wt > maxPlausibleRace:
		applog.Warn("derived winning time exceeds a plausible race; manual entry stands",
			"component", "clock", "race", n, "seconds", wt.Seconds())
		c.noteWinningTime(fmt.Sprintf(common.WinningTimeStaleNote, wt.Round(time.Minute)))
		return false
	}

	// Record the ST side actually used so the winning time can be audited or
	// recomputed later (store.RaceResult.StartedAt).
	started := *rec.StartedAt
	res.StartedAt = &started
	res.StartedAtClock = rec.Clock
	c.setRace(n, res)

	c.applyDerivedWinningTime(formatTime(wt))
	if wt < minPlausibleRace {
		c.noteWinningTime(fmt.Sprintf(common.WinningTimeTinyNote, wt.Round(100*time.Millisecond)))
	} else {
		c.noteWinningTime(common.WinningTimeDerivedNote)
	}
	return true
}

// derivedWinningTime is the winning time the first finish implies: the FT's
// First Finish press minus the ST's start, each shifted by its own machine's
// measured offset (persona-plan.md 2.1). Both stamps must be set. The one
// formula behind the FT's pre-filled winning time, its race-clock display
// (syncAfterFirstFinish) and the Streamer's on-air winning time
// (WinningTimeFrom), so none of them can disagree.
func derivedWinningTime(rec store.StartRecord, res store.RaceResult) time.Duration {
	return res.FirstFinishClock.Corrected(*res.FirstFinishAt).Sub(rec.Clock.Corrected(*rec.StartedAt))
}

// WinningTimeFrom is the winning time race's first finish implies, for a
// reader of the timing files (the Streamer) rather than the FT itself: ok is
// false until both the start and the first finish are recorded, and for a
// value the FT would not pre-fill either - zero or negative, or longer than
// maxPlausibleRace (a bad or stale start).
func WinningTimeFrom(rec store.StartRecord, res store.RaceResult) (time.Duration, bool) {
	if rec.StartedAt == nil || res.FirstFinishAt == nil {
		return 0, false
	}
	wt := derivedWinningTime(rec, res)
	return wt, wt > 0 && wt <= maxPlausibleRace
}

// FormatWinningTime is a winning time as the FT's Winning Time field writes
// it ("07:01.2").
func FormatWinningTime(d time.Duration) string { return formatTime(d) }

// noteWinningTime sets the helper line under the Winning Time field. An empty
// message clears it; the line's space is reserved either way, so a note never
// resizes the clock window (see winningNoteHeight).
func (c *Clock) noteWinningTime(msg string) {
	if c.winningNote == nil {
		return
	}
	c.winningNote.SetText(msg)
}

// UpdateStartTime replaces the peer start-time mirror and re-derives the winning
// time in place, unless the referee has typed one in. Call on the UI thread when
// the watcher reports a fresh start.json (persona-plan.md 2.2).
func (c *Clock) UpdateStartTime(log *store.StartLog) {
	c.startLog = log
	// The race clock follows the start whatever happens to the winning time
	// below (raceclock.go); after it, so a fresh derivation is on record.
	defer c.syncRaceClock()
	// The status line reads c.startLog too (race-state-machine.md), so a
	// fresh peer start/restart must refresh it even before this FT begins
	// timing - refreshCommitStatus is a no-op if there's no status line to
	// update (a read-only clock, or no finishLog bound at all).
	c.refreshCommitStatus()
	if !c.canPersist() {
		return
	}
	n := c.raceData.RaceNumber
	if res, ok := c.finishLog.Races[n]; !ok || res.FirstFinishAt == nil {
		return // this race is not being timed yet
	}

	// A manual entry is one that differs from what we last auto-filled. Leave it.
	if c.winningTime.Text != common.EmptyString && c.winningTime.Text != c.derivedWinningTime {
		return
	}

	if c.deriveWinningTime() {
		if err := store.SaveFinish(c.session, c.finishLog); err != nil {
			applog.Error("finish log write failed", "component", "clock", "race", n, "err", err)
		}
	}
}

// startRecord returns this race's ST start record from the mirrored start.json.
func (c *Clock) startRecord(n int) (store.StartRecord, bool) {
	if c.startLog == nil || c.startLog.Races == nil {
		return store.StartRecord{}, false
	}
	rec, ok := c.startLog.Races[n]
	return rec, ok
}

// applyDerivedWinningTime fills the field and remembers the value, so a later
// recompute can tell an untouched pre-fill from a referee's manual entry.
func (c *Clock) applyDerivedWinningTime(v string) {
	c.derivedWinningTime = v
	c.winningTime.SetText(v)
}

// awaitStartTime flags the race as waiting on the ST start time and shows the
// placeholder, without disturbing anything the operator may have typed.
func (c *Clock) awaitStartTime() {
	c.awaitingStart = true
	if c.winningTime.Text == common.EmptyString {
		c.winningTime.SetPlaceHolder(common.WaitingForStartTimeText)
		c.winningTime.Refresh()
	}
	c.noteWinningTime(common.WinningTimeWaitingNote)
}

// checkSkew shows the dismissible skew banner when the finish and start
// machines' measured offsets disagree by more than timesync.SkewWarnThreshold -
// every winning time in the regatta is then wrong by roughly that much
// (persona-plan.md 2.1).
func (c *Clock) checkSkew(stClock, ftClock timesync.ClockRef) {
	if c.skewBanner == nil || c.skewDismissed {
		return
	}
	delta := stClock.Offset - ftClock.Offset
	if delta < 0 {
		delta = -delta
	}
	if delta <= timesync.SkewWarnThreshold {
		c.skewBanner.Hide()
		return
	}

	stName := "start timer"
	if c.startLog != nil && c.startLog.Machine != common.EmptyString {
		stName = c.startLog.Machine
	}
	ftName := "finish timer"
	if c.finishLog != nil && c.finishLog.Machine != common.EmptyString {
		ftName = c.finishLog.Machine
	}
	c.skewLabel.SetText(fmt.Sprintf(common.ClockSkewBannerFormat,
		ftName, stName, fmt.Sprintf("%.1fs", delta.Seconds()),
		formatSkew(ftClock.Offset), formatSkew(stClock.Offset)))
	c.skewBanner.Show()
}

// formatSkew renders one machine's offset for the banner as a signed number of
// seconds, so "ahead" and "behind" read at a glance.
func formatSkew(d time.Duration) string {
	return fmt.Sprintf("%+.1fs", d.Seconds())
}

// refreshCommitStatus updates the status line under the approval panel from the
// race's persisted state, and enables the primary FT's Close button once the
// race has left Pending. No-op for a director-opened clock (no status widget).
func (c *Clock) refreshCommitStatus() {
	if c.commitStatus == nil || c.finishLog == nil {
		return
	}
	res := c.finishLog.Races[c.raceData.RaceNumber]
	host := c.finishLog.Machine
	if host == common.EmptyString {
		host = common.CommitStatusUnknownHost
	}
	stampText := func(t time.Time) string { return t.Local().Format(common.CommitStatusTimeFormat) }

	state := c.raceTeamState()
	switch state {
	case store.StateApproved:
		stamp := time.Now()
		if res.ApprovedAt != nil {
			stamp = *res.ApprovedAt
		}
		c.commitStatus.SetText(fmt.Sprintf(common.CommitStatusApprovedFormat, stampText(stamp), host))
		c.buttons.close.Enable()
	case store.StateSaved:
		c.commitStatus.SetText(fmt.Sprintf(common.CommitStatusSavedFormat, stampText(res.UpdatedAt), host))
		c.buttons.close.Enable()
	default:
		c.commitStatus.SetText(state.DisplayText(c.session.Team))
		c.buttons.close.Disable()
	}
}

// persistFinish serializes the current lap rows and winning time into the race's
// RaceResult and writes the whole finish.json. Called from Referee Approval
// (primary FT, approved=true) and Save and Close (secondary FT, approved=false).
// The dialog.ShowError below now fires only for the rarer, more serious case
// of the local journal staging write itself failing (see recordFirstFinish's
// comment) - a shared-path failure is staged, retried, and never reaches this
// error path.
func (c *Clock) persistFinish(approved bool) {
	if !c.canPersist() {
		return
	}
	n := c.raceData.RaceNumber
	now := time.Now().UTC()

	res := c.finishLog.Races[n]
	res.RaceNumber = n
	res.WinningTime = c.winningTime.Text
	res.Rows = c.serializeLapRows()
	res.LaneMapHash = c.currentLaneMapHash()
	res.Approved = approved
	if approved && res.ApprovedAt == nil {
		res.ApprovedAt = &now
	}
	res.UpdatedAt = now
	c.setRace(n, res)

	if err := store.SaveFinish(c.session, c.finishLog); err != nil {
		applog.Error("finish log write failed", "component", "clock", "race", n, "err", err)
		dialog.ShowError(err, c.window)
		return
	}
	applog.Info("race results saved", "component", "clock", "race", n,
		"approved", approved, "winning_time", res.WinningTime)

	c.refreshCommitStatus()

	if c.OnCommit != nil {
		c.OnCommit()
	}
}

func (c *Clock) setRace(n int, res store.RaceResult) {
	if c.finishLog.Races == nil {
		c.finishLog.Races = map[int]store.RaceResult{}
	}
	c.finishLog.Races[n] = res
}

// serializeLapRows turns the six lap widgets into store.LapRow values, a
// one-to-one copy (persona-plan.md section 4) - except that a DNF / DNS row's
// split and time are left blank (keepsTime), so finish.json and everything
// published from it match what the referee approved. The lap widgets
// themselves keep the values, so switching the lane back to Next Place can
// restore its time.
func (c *Clock) serializeLapRows() []store.LapRow {
	rows := make([]store.LapRow, 0, len(c.laps))
	for i := range c.laps {
		lane := 0
		if n := getGoodLaneNum(c.laps.oofLaneNum(i)); n != badLaneNum {
			lane = n
		}
		row := store.LapRow{
			Lane:     lane,
			Place:    c.laps.place(i),
			Split:    c.laps.split(i),
			Time:     c.laps.calculatedTime(i),
			DeadHeat: c.laps[i].deadHeat,
		}
		if c.laps.isNonPlace(i) && !keepsTime(row.Place) {
			row.Split, row.Time = common.EmptyString, common.EmptyString
		}
		rows = append(rows, row)
	}
	return rows
}

// rehydrate restores a saved race into the freshly built widgets: lap rows,
// winning time, and the referee / save button state. An in-progress record
// (Start clicked, nothing saved) has nothing visible to restore.
func (c *Clock) rehydrate() {
	if c.finishLog == nil {
		return
	}
	res, ok := c.finishLog.Races[c.raceData.RaceNumber]
	if !ok {
		// Nothing of this FT's own to restore yet, but the status line should
		// still reflect the canonical team state - a peer ST's recorded start
		// alone already reaches "On the Water" (race-state-machine.md).
		c.refreshCommitStatus()
		return
	}

	restoredRows := 0
	for i, lr := range res.Rows {
		if i >= len(c.laps) {
			break
		}
		oof := ""
		if lr.Lane != 0 {
			oof = strconv.Itoa(lr.Lane)
		}
		c.laps.updateLap(i, lr.Place, lr.Split, lr.Time, oof)
		c.laps[i].deadHeat = lr.DeadHeat
		if lr.Split != "" || lr.Place != "" {
			restoredRows++
		}
	}

	if res.WinningTime != "" {
		c.winningTime.SetText(res.WinningTime)
		c.commitButton().Enable() // Referee Approval for the primary FT, Save and Close for the secondary
	}
	c.refreshCommitStatus() // status line + primary FT's Close button

	if restoredRows > 0 || res.WinningTime != "" {
		c.clockState.isCleared = false
		if restoredRows > c.lapCount {
			c.lapCount = restoredRows
		}
		c.refreshContent()
	}
}
