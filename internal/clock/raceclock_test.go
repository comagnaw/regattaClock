package clock

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/timesync"
)

// ntpRef is a start record's clock as a measured start timer writes it.
var ntpRef = timesync.ClockRef{Source: timesync.NTPSourcePrefix + "test"}

// startLogAt is a start.json with race 1 started at t.
func startLogAt(t time.Time) *store.StartLog {
	return &store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, StartedAt: &t, Clock: ntpRef},
	}}
}

// openRaceClock opens a primary finish timer's clock for race 1 bound to the
// given finish.json and start.json mirrors.
func openRaceClock(t *testing.T, fl *store.FinishLog, sl *store.StartLog) *Clock {
	t.Helper()
	app := test.NewTempApp(t)
	c := NewClock(app, createTestRegattaData(), createTestRaceData()).
		WithFinishLog(pftSession(t), fl).
		WithStartLog(sl)
	c.OpenRaceClock()
	t.Cleanup(c.closeWindow)
	return c
}

// near reports whether got is within a second of want.
func near(got, want time.Duration) bool {
	d := got - want
	return d > -time.Second && d < time.Second
}

func assertShowing(t *testing.T, c *Clock, want time.Duration) {
	t.Helper()
	if !c.clockState.displaying() {
		t.Fatal("the display should be counting")
	}
	if got := c.clockState.displayElapsed(); !near(got, want) {
		t.Errorf("display shows %v, want about %v", got, want)
	}
}

func assertIdle(t *testing.T, c *Clock) {
	t.Helper()
	if c.clockState.displaying() {
		t.Error("the display should not be counting")
	}
	if c.clock.Text != common.ZeroTime {
		t.Errorf("display = %q, want %q", c.clock.Text, common.ZeroTime)
	}
}

func TestRaceClock_OpensCountingFromKnownStart(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, startLogAt(time.Now().UTC().Add(-2*time.Minute)))

	assertShowing(t, c, 2*time.Minute)
	if !tickerOn(c) {
		t.Error("a race clock should run the display ticker")
	}
	// The test process has no NTP measurement, so the clock is unverified.
	want := common.RaceClockFromStartCaption + common.RaceClockUnverifiedSuffix
	if c.raceCaption.Text != want {
		t.Errorf("caption = %q, want %q", c.raceCaption.Text, want)
	}
	if c.isNotRunning() == false {
		t.Error("a race clock must not start the split stopwatch")
	}
}

func TestRaceClock_IdleWithoutStart(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, &store.StartLog{})
	assertIdle(t, c)
	if tickerOn(c) {
		t.Error("an idle clock should not run the display ticker")
	}
	if c.raceCaption.Text != common.EmptyString {
		t.Errorf("caption = %q, want empty", c.raceCaption.Text)
	}
}

func TestRaceClock_StartArrivesClearedAndRestored(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, &store.StartLog{})

	started := time.Now().UTC().Add(-90 * time.Second)
	c.UpdateStartTime(startLogAt(started))
	assertShowing(t, c, 90*time.Second)

	cleared := &store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, Cleared: []store.ClearedStart{{StartedAt: started, Clock: ntpRef}}},
	}}
	c.UpdateStartTime(cleared)
	assertIdle(t, c)
	if c.raceCaption.Text != common.RaceClockStartClearedCaption {
		t.Errorf("caption = %q, want the cleared note", c.raceCaption.Text)
	}

	c.UpdateStartTime(startLogAt(started))
	assertShowing(t, c, 90*time.Second)
}

func TestRaceClock_UnusableStarts(t *testing.T) {
	cases := map[string]struct {
		offset time.Duration
		reason string
	}{
		"stale":  {-40 * time.Minute, common.RaceClockStartStaleReason},
		"future": {time.Minute, common.RaceClockStartFutureReason},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := openRaceClock(t, &store.FinishLog{}, startLogAt(time.Now().UTC().Add(tc.offset)))
			assertIdle(t, c)
			if want := fmt.Sprintf(common.RaceClockStartUnusableCaption, tc.reason); c.raceCaption.Text != want {
				t.Errorf("caption = %q, want %q", c.raceCaption.Text, want)
			}
		})
	}
}

func TestRaceClock_SlightlyFutureStartReadsZero(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, startLogAt(time.Now().UTC().Add(2*time.Second)))
	if !c.clockState.displaying() {
		t.Fatal("a start within the skew tolerance should run the race clock")
	}
	if got := formatDisplay(c.clockState.displayElapsed()); got != common.ZeroTime {
		t.Errorf("display before the start = %q, want %q", got, common.ZeroTime)
	}
}

// A different offset on the same start - the start timer's offset re-measured
// and the file rewritten - must not move a running race clock.
func TestRaceClock_SameStartNewOffsetDoesNotJump(t *testing.T) {
	started := time.Now().UTC().Add(-time.Minute)
	c := openRaceClock(t, &store.FinishLog{}, startLogAt(started))
	before := c.clockState.displayBase

	sl := startLogAt(started)
	rec := sl.Races[1]
	rec.Clock.Offset = 3 * time.Second
	sl.Races[1] = rec
	c.UpdateStartTime(sl)

	if !c.clockState.displayBase.Equal(before) {
		t.Error("the race clock moved for the same start")
	}
}

func TestRaceClock_FirstFinishKeepsRaceTime(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, startLogAt(time.Now().UTC().Add(-3*time.Minute)))
	base := c.clockState.displayBase

	c.buttons.start.OnTapped()

	if c.isNotRunning() {
		t.Fatal("First Finish should start the split stopwatch")
	}
	if !c.clockState.displayBase.Equal(base) {
		t.Error("First Finish must not reset the race clock")
	}
	assertShowing(t, c, 3*time.Minute)
	if got := c.clockState.elapsed(); got > time.Second {
		t.Errorf("splits should measure from the first finish, elapsed = %v", got)
	}
	if !strings.HasPrefix(c.raceCaption.Text, common.RaceClockCaption) ||
		strings.HasPrefix(c.raceCaption.Text, common.RaceClockFromStartCaption) {
		t.Errorf("caption after First Finish = %q, want %q", c.raceCaption.Text, common.RaceClockCaption)
	}
	if c.winningTime.Text == common.EmptyString {
		t.Error("the winning time should still be derived from the start")
	}
}

func TestRaceClock_LateStartJumpsToRaceTime(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, &store.StartLog{})

	c.buttons.start.OnTapped()
	assertShowing(t, c, 0)
	if c.raceCaption.Text != common.RaceClockAwaitingStartCaption {
		t.Errorf("caption = %q, want %q", c.raceCaption.Text, common.RaceClockAwaitingStartCaption)
	}

	ff := *c.finishLog.Races[1].FirstFinishAt
	c.UpdateStartTime(startLogAt(ff.Add(-4 * time.Minute)))

	assertShowing(t, c, 4*time.Minute)
	if c.raceMode != raceClockFromStart {
		t.Errorf("mode = %v, want from start", c.raceMode)
	}
	if got := c.clockState.elapsed(); got > time.Second {
		t.Errorf("a late start must not move the split base, elapsed = %v", got)
	}
}

func TestRaceClock_TypedWinningTimeDoesNotMoveDisplay(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, &store.StartLog{})
	c.buttons.start.OnTapped()
	c.buttons.stop.OnTapped()
	c.winningTime.SetText("05:00.0")
	if c.clockState.displaying() {
		t.Error("the display should hold after Stop")
	}
	if c.clockState.displayElapsed() > time.Minute {
		t.Error("a typed winning time must not move the display")
	}
}

func TestRaceClock_StopFreezesDisplay(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, startLogAt(time.Now().UTC().Add(-time.Minute)))
	c.buttons.start.OnTapped()
	c.buttons.stop.OnTapped()

	if c.clockState.displaying() {
		t.Fatal("Stop should stop the display")
	}
	shown := c.clock.Text
	if !strings.HasPrefix(shown, "01:0") {
		t.Errorf("display after Stop = %q, want about a minute of race time", shown)
	}

	c.UpdateStartTime(startLogAt(time.Now().UTC().Add(-5 * time.Minute)))
	if c.clock.Text != shown || c.clockState.displaying() {
		t.Error("a stopped clock's display must hold whatever the start does")
	}
}

func TestRaceClock_StopBeforeFirstFinishLeavesRaceClock(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, startLogAt(time.Now().UTC().Add(-time.Minute)))
	c.buttons.stop.OnTapped()
	assertShowing(t, c, time.Minute)
}

func TestRaceClock_ClearRunsRaceClockAgain(t *testing.T) {
	c := openRaceClock(t, &store.FinishLog{}, startLogAt(time.Now().UTC().Add(-2*time.Minute)))
	c.buttons.start.OnTapped()
	c.buttons.stop.OnTapped()

	c.buttons.clear.OnTapped()

	assertShowing(t, c, 2*time.Minute)
	if c.raceCaption.Text != common.RaceClockFromStartCaption+common.RaceClockUnverifiedSuffix {
		t.Errorf("caption after Clear = %q", c.raceCaption.Text)
	}
}

func TestRaceClock_ApprovedRaceHasNoRaceClock(t *testing.T) {
	ff := time.Now().UTC().Add(-time.Minute)
	fl := &store.FinishLog{Races: map[int]store.RaceResult{1: {
		RaceNumber: 1, FirstFinishAt: &ff, WinningTime: "05:00.0", Approved: true,
		Rows: []store.LapRow{{Lane: 1, Place: "1", Split: common.ZeroTime, Time: "05:00.0"}},
	}}}
	c := openRaceClock(t, fl, startLogAt(ff.Add(-5*time.Minute)))
	if c.clockState.displaying() {
		t.Error("an approved race must not run a race clock")
	}
}

func TestRaceClock_ReopenedInProgressRace(t *testing.T) {
	ff := time.Now().UTC().Add(-time.Minute)
	stopped := ff.Add(30 * time.Second)
	fl := &store.FinishLog{Races: map[int]store.RaceResult{1: {
		RaceNumber: 1, FirstFinishAt: &ff, StoppedAt: &stopped,
	}}}
	c := openRaceClock(t, fl, startLogAt(ff.Add(-3*time.Minute)))

	assertShowing(t, c, 4*time.Minute)
	if !strings.HasPrefix(c.raceCaption.Text, common.RaceClockRecordedCaption) {
		t.Errorf("caption = %q, want the first-finish-recorded note", c.raceCaption.Text)
	}

	// First Finish asks before replacing the recorded one; a second F2 while
	// the question is open does not stack another.
	c.buttons.start.OnTapped()
	c.buttons.start.OnTapped()
	if !c.isNotRunning() {
		t.Fatal("First Finish on a reopened race must ask before timing")
	}
	if !c.confirmingFirstFinish {
		t.Fatal("expected the replace-first-finish confirmation")
	}
	tapDialogButton(t, c, "Yes")

	if c.isNotRunning() {
		t.Fatal("confirming should start timing")
	}
	res := c.finishLog.Races[1]
	if !res.FirstFinishAt.After(ff) {
		t.Error("confirming should replace the recorded first finish")
	}
	if res.StoppedAt != nil {
		t.Error("a new timing run should drop the old Stop")
	}
	assertShowing(t, c, 4*time.Minute)
}

func TestRaceClock_ReopenedRaceDeclineKeepsFirstFinish(t *testing.T) {
	ff := time.Now().UTC().Add(-time.Minute)
	fl := &store.FinishLog{Races: map[int]store.RaceResult{1: {RaceNumber: 1, FirstFinishAt: &ff}}}
	c := openRaceClock(t, fl, &store.StartLog{})

	c.buttons.start.OnTapped()
	tapDialogButton(t, c, "No")

	if !c.isNotRunning() || c.confirmingFirstFinish {
		t.Error("declining should leave the race untimed and allow another First Finish")
	}
	if !c.finishLog.Races[1].FirstFinishAt.Equal(ff) {
		t.Error("declining must keep the recorded first finish")
	}
}

func TestUnverifiedSuffix(t *testing.T) {
	if got := unverifiedSuffix(ntpRef, ntpRef); got != common.EmptyString {
		t.Errorf("two NTP-measured clocks: suffix = %q, want none", got)
	}
	pending := timesync.ClockRef{Source: timesync.SourcePending}
	none := timesync.ClockRef{Source: timesync.SourceNone}
	for _, r := range []timesync.ClockRef{pending, none} {
		if got := unverifiedSuffix(ntpRef, r); got != common.RaceClockUnverifiedSuffix {
			t.Errorf("source %q: suffix = %q, want the unverified note", r.Source, got)
		}
	}
}

func TestCompareHeadlineTime_LastBoatTime(t *testing.T) {
	res := store.RaceResult{Rows: []store.LapRow{
		{Lane: 1, Place: "1", Split: "00:00.0", Time: "06:00.0"},
		{Lane: 2, Place: "2", Split: "00:04.2", Time: "06:04.2"},
		{Lane: 3, Place: "DNF"}, // no time
	}}
	if got := compareHeadlineTime(res); got != "06:04.2" {
		t.Errorf("headline = %q, want the last boat's time", got)
	}
	if got := compareHeadlineTime(store.RaceResult{}); got != common.ZeroTime {
		t.Errorf("headline with no rows = %q, want %q", got, common.ZeroTime)
	}
}

// tapDialogButton taps the button labelled label in the window's top overlay
// (a dialog).
func tapDialogButton(t *testing.T, c *Clock, label string) {
	t.Helper()
	top := c.window.Canvas().Overlays().Top()
	if top == nil {
		t.Fatal("no dialog is open")
	}
	b := findDialogButton(top, label)
	if b == nil {
		t.Fatalf("dialog has no %q button", label)
	}
	test.Tap(b)
}

func findDialogButton(o fyne.CanvasObject, label string) *widget.Button {
	if b, ok := o.(*widget.Button); ok && b.Text == label {
		return b
	}
	var kids []fyne.CanvasObject
	switch v := o.(type) {
	case *fyne.Container:
		kids = v.Objects
	case fyne.Widget:
		kids = test.WidgetRenderer(v).Objects()
	}
	for _, k := range kids {
		if b := findDialogButton(k, label); b != nil {
			return b
		}
	}
	return nil
}
