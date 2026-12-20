package clock

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/timesync"
)

func tp(t time.Time) *time.Time { return &t }

// openDerivingClock opens a finish-timer clock bound to both the finish log it
// writes and the start log it derives the winning time from.
func openDerivingClock(t *testing.T, s persona.Session, finish *store.FinishLog, start *store.StartLog) *Clock {
	t.Helper()
	app := test.NewTempApp(t)
	clk := NewClock(app, createTestRegattaData(), createTestRaceData()).
		WithFinishLog(s, finish).
		WithStartLog(start)
	clk.OpenRaceClock()
	t.Cleanup(func() { clk.window.Close() })
	return clk
}

func emptyFinish() *store.FinishLog { return &store.FinishLog{Races: map[int]store.RaceResult{}} }
func emptyStart() *store.StartLog   { return &store.StartLog{Races: map[int]store.StartRecord{}} }

func skewDismissButton(c *Clock) *widget.Button {
	for _, o := range c.skewBanner.Objects {
		if b, ok := o.(*widget.Button); ok {
			return b
		}
	}
	return nil
}

func TestDeriveWinningTimeOnStart(t *testing.T) {
	s := pftSession(t)
	finish := emptyFinish()
	start := &store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, StartedAt: tp(time.Now().UTC().Add(-6 * time.Minute))},
	}}
	clk := openDerivingClock(t, s, finish, start)

	clk.buttons.start.OnTapped()

	if clk.derivedWinningTime == common.EmptyString {
		t.Fatal("Start did not derive a winning time")
	}
	if clk.winningTime.Text != clk.derivedWinningTime {
		t.Errorf("field %q != derived %q", clk.winningTime.Text, clk.derivedWinningTime)
	}
	// ~6:00, with a little slack for test execution time.
	if clk.winningTime.Text < "05:59.0" || clk.winningTime.Text > "06:00.9" {
		t.Errorf("derived winning time = %q, want ~06:00.0", clk.winningTime.Text)
	}
	if finish.Races[1].StartedAt == nil {
		t.Error("derive should record the ST side used on the RaceResult, for later audit")
	}
}

func TestDeriveWaitsForStartTime(t *testing.T) {
	s := pftSession(t)
	clk := openDerivingClock(t, s, emptyFinish(), emptyStart())

	clk.buttons.start.OnTapped()

	if !clk.awaitingStart {
		t.Error("clock should be awaiting the ST start time")
	}
	if clk.winningTime.Text != common.EmptyString {
		t.Errorf("winning time = %q, want empty while waiting", clk.winningTime.Text)
	}
	if clk.winningTime.PlaceHolder != common.WaitingForStartTimeText {
		t.Errorf("placeholder = %q, want the waiting text", clk.winningTime.PlaceHolder)
	}
}

func TestDeriveImplausibleSuppressed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start time.Time
	}{
		{"future start (negative)", time.Now().UTC().Add(2 * time.Minute)},
		{"far past start (over 30m)", time.Now().UTC().Add(-40 * time.Minute)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := pftSession(t)
			start := &store.StartLog{Races: map[int]store.StartRecord{
				1: {RaceNumber: 1, StartedAt: tp(tc.start)},
			}}
			clk := openDerivingClock(t, s, emptyFinish(), start)

			clk.buttons.start.OnTapped()

			if clk.winningTime.Text != common.EmptyString {
				t.Errorf("winning time = %q, want empty for an implausible derive", clk.winningTime.Text)
			}
			if clk.derivedWinningTime != common.EmptyString {
				t.Errorf("derivedWinningTime = %q, want empty", clk.derivedWinningTime)
			}
			if clk.awaitingStart {
				t.Error("an implausible start time is not a waiting state")
			}
		})
	}
}

func TestDeriveTinyValueStillFillsWithNote(t *testing.T) {
	s := pftSession(t)
	start := &store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, StartedAt: tp(time.Now().UTC().Add(-5 * time.Second))},
	}}
	clk := openDerivingClock(t, s, emptyFinish(), start)

	clk.buttons.start.OnTapped()

	if clk.winningTime.Text == common.EmptyString {
		t.Error("a small but real elapsed time should still pre-fill")
	}
	if !strings.Contains(clk.winningNote.Text, "seconds apart") {
		t.Errorf("note = %q, want the seconds-apart warning", clk.winningNote.Text)
	}
}

func TestDeriveStaleAndNegativeShowNote(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start time.Time
		want  string
	}{
		{"stale start", time.Now().UTC().Add(-45 * time.Minute), "old"},
		{"future start", time.Now().UTC().Add(2 * time.Minute), "later than the first finish"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := pftSession(t)
			start := &store.StartLog{Races: map[int]store.StartRecord{
				1: {RaceNumber: 1, StartedAt: tp(tc.start)},
			}}
			clk := openDerivingClock(t, s, emptyFinish(), start)

			clk.buttons.start.OnTapped()

			if clk.winningTime.Text != common.EmptyString {
				t.Errorf("winning time = %q, want empty for a suppressed derive", clk.winningTime.Text)
			}
			if !strings.Contains(clk.winningNote.Text, tc.want) {
				t.Errorf("note = %q, want it to contain %q", clk.winningNote.Text, tc.want)
			}
		})
	}
}

func TestDeriveNoteClearedOnManualOverride(t *testing.T) {
	s := pftSession(t)
	start := &store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, StartedAt: tp(time.Now().UTC().Add(-6 * time.Minute))},
	}}
	clk := openDerivingClock(t, s, emptyFinish(), start)
	clk.buttons.start.OnTapped()
	if clk.winningNote.Text == common.EmptyString {
		t.Fatal("precondition: derived note present")
	}

	clk.winningTime.SetText("05:42.3") // referee types their own time

	if clk.winningNote.Text != common.EmptyString {
		t.Error("the derived note should clear once the referee overrides the value")
	}
}

func TestUpdateStartTimeRecomputes(t *testing.T) {
	s := pftSession(t)
	finish := emptyFinish()
	clk := openDerivingClock(t, s, finish, emptyStart())

	clk.buttons.start.OnTapped()
	if !clk.awaitingStart {
		t.Fatal("precondition: should be waiting for the start time")
	}

	clk.UpdateStartTime(&store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, StartedAt: tp(time.Now().UTC().Add(-5 * time.Minute))},
	}})

	if clk.awaitingStart {
		t.Error("still waiting after the start time arrived")
	}
	if clk.winningTime.Text == common.EmptyString {
		t.Error("winning time did not recompute when the start time arrived")
	}
	onDisk, err := store.LoadFinish(s)
	if err != nil {
		t.Fatalf("LoadFinish: %v", err)
	}
	if onDisk.Races[1].StartedAt == nil {
		t.Error("recompute should have persisted the ST side to finish.json")
	}
}

func TestUpdateStartTimeRespectsManualEntry(t *testing.T) {
	s := pftSession(t)
	start := &store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, StartedAt: tp(time.Now().UTC().Add(-6 * time.Minute))},
	}}
	clk := openDerivingClock(t, s, emptyFinish(), start)
	clk.buttons.start.OnTapped()

	// Referee types the official time.
	clk.winningTime.SetText("05:42.3")

	clk.UpdateStartTime(&store.StartLog{Races: map[int]store.StartRecord{
		1: {RaceNumber: 1, StartedAt: tp(time.Now().UTC().Add(-9 * time.Minute))},
	}})

	if clk.winningTime.Text != "05:42.3" {
		t.Errorf("winning time = %q, want the referee's manual entry left untouched", clk.winningTime.Text)
	}
}

func TestSkewBannerShownAndDismissed(t *testing.T) {
	s := pftSession(t)
	finish := emptyFinish()
	finish.Machine = "ft-laptop"
	start := &store.StartLog{Races: map[int]store.StartRecord{
		1: {
			RaceNumber: 1,
			StartedAt:  tp(time.Now().UTC().Add(-6 * time.Minute)),
			Clock:      timesync.ClockRef{Offset: 3 * time.Second},
		},
	}}
	start.Machine = "st-laptop"
	clk := openDerivingClock(t, s, finish, start)

	clk.buttons.start.OnTapped()

	if clk.skewBanner.Hidden {
		t.Fatal("skew banner should be visible when the offsets disagree by > 1s")
	}
	if txt := clk.skewLabel.Text; !strings.Contains(txt, "ft-laptop") || !strings.Contains(txt, "st-laptop") {
		t.Errorf("skew banner %q should name both machines", txt)
	}

	dismiss := skewDismissButton(clk)
	if dismiss == nil {
		t.Fatal("no dismiss button on the skew banner")
	}
	dismiss.OnTapped()
	if !clk.skewBanner.Hidden {
		t.Error("dismiss should hide the banner")
	}

	// A later skew check must not bring a dismissed banner back.
	clk.checkSkew(timesync.ClockRef{Offset: 9 * time.Second}, timesync.ClockRef{})
	if !clk.skewBanner.Hidden {
		t.Error("a dismissed skew banner reappeared")
	}
}

func TestNoSkewBannerWhenOffsetsAgree(t *testing.T) {
	s := pftSession(t)
	start := &store.StartLog{Races: map[int]store.StartRecord{
		1: {
			RaceNumber: 1,
			StartedAt:  tp(time.Now().UTC().Add(-6 * time.Minute)),
			Clock:      timesync.ClockRef{Offset: 200 * time.Millisecond},
		},
	}}
	clk := openDerivingClock(t, s, emptyFinish(), start)

	clk.buttons.start.OnTapped()

	if !clk.skewBanner.Hidden {
		t.Error("skew banner should stay hidden when offsets are within threshold")
	}
}

// TestWinningTimeFrom - the Streamer's read of the first finish: the FT's own
// derivation, ok only when both stamps are set and the value is one the FT
// would pre-fill.
func TestWinningTimeFrom(t *testing.T) {
	start := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := start.Add(d); return &v }
	rec := store.StartRecord{RaceNumber: 1, StartedAt: &start}
	cases := []struct {
		name   string
		rec    store.StartRecord
		res    store.RaceResult
		want   time.Duration
		wantOK bool
	}{
		{"no first finish", rec, store.RaceResult{}, 0, false},
		{"no start", store.StartRecord{}, store.RaceResult{FirstFinishAt: at(7 * time.Minute)}, 0, false},
		{"plausible", rec, store.RaceResult{FirstFinishAt: at(7*time.Minute + 1200*time.Millisecond)}, 7*time.Minute + 1200*time.Millisecond, true},
		{"negative", rec, store.RaceResult{FirstFinishAt: at(-time.Second)}, -time.Second, false},
		{"stale start", rec, store.RaceResult{FirstFinishAt: at(2 * time.Hour)}, 2 * time.Hour, false},
		{"offsets applied", store.StartRecord{StartedAt: &start, Clock: timesync.ClockRef{Offset: time.Second}},
			store.RaceResult{FirstFinishAt: at(7 * time.Minute), FirstFinishClock: timesync.ClockRef{Offset: 3 * time.Second}},
			7*time.Minute + 2*time.Second, true},
	}
	for _, c := range cases {
		got, ok := WinningTimeFrom(c.rec, c.res)
		if ok != c.wantOK || (c.want != 0 && got != c.want) {
			t.Errorf("%s: WinningTimeFrom = %v, %v; want %v, %v", c.name, got, ok, c.want, c.wantOK)
		}
	}
	if got := FormatWinningTime(7*time.Minute + 1200*time.Millisecond); got != "07:01.2" {
		t.Errorf("FormatWinningTime = %q, want 07:01.2", got)
	}
}
