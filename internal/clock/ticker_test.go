package clock

import (
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/persona/store"
)

// tickerOn reads the ticker claim under the state lock.
func tickerOn(c *Clock) bool {
	c.clockState.mu.Lock()
	defer c.clockState.mu.Unlock()
	return c.clockState.tickerOn
}

// waitFor polls cond for up to a second.
func waitFor(t *testing.T, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cond()
}

// TestTicker_IdleUntilStartAndExitsOnStop: an open, idle clock has no display
// goroutine; Start launches one, Stop lets it exit, and a second Start after
// Clear launches a fresh one.
func TestTicker_IdleUntilStartAndExitsOnStop(t *testing.T) {
	c := openBoundClock(t, pftSession(t), &store.FinishLog{})

	if tickerOn(c) {
		t.Fatal("an idle clock should not run the display ticker")
	}

	c.buttons.start.OnTapped()
	if !tickerOn(c) {
		t.Fatal("Start should launch the display ticker")
	}

	c.buttons.stop.OnTapped()
	if !waitFor(t, func() bool { return !tickerOn(c) }) {
		t.Fatal("the display ticker should exit once the clock stops")
	}

	c.buttons.clear.OnTapped()
	c.buttons.start.OnTapped()
	if !tickerOn(c) {
		t.Error("Start after Clear should launch a new display ticker")
	}
	c.buttons.stop.OnTapped()
}

// TestTicker_NotStartedAfterWindowClosed: once the window has closed, nothing
// restarts the display goroutine.
func TestTicker_NotStartedAfterWindowClosed(t *testing.T) {
	app := test.NewTempApp(t)
	c := NewClock(app, createTestRegattaData(), createTestRaceData())
	c.clockState.stopTicker()

	c.clockState.begin(time.Now())
	c.ensureTicker()
	if tickerOn(c) {
		t.Error("ensureTicker should be a no-op after the window has closed")
	}
}
