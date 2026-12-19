package regatta

import (
	"testing"

	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
)

// pulsing reports whether row's status is drawn by the pulsing text.
func pulsing(row *raceRow) bool {
	return row.progressPulse.Visible() && !row.progress.Visible()
}

// TestStartTree_OnTheWaterPulses: the ST's own row pulses once its start is
// recorded, and goes back to the plain label when the start is cleared.
func TestStartTree_OnTheWaterPulses(t *testing.T) {
	r, _, _ := startedTimer(t, "pst")
	if pulsing(r.rows[1]) || r.pulse.Running() {
		t.Fatal("a race not yet started should not pulse")
	}

	r.recordStart(1)
	row := r.rows[1]
	if !pulsing(row) || !r.pulse.Running() || r.pulse.Len() != 1 {
		t.Fatalf("pulsing=%v running=%v len=%d, want the On the Water row pulsing", pulsing(row), r.pulse.Running(), r.pulse.Len())
	}
	if row.progressPulse.Text != row.progress.Text || row.progress.Text != store.StateStartRecorded.DisplayText(r.session.Team) {
		t.Errorf("pulse text %q, label %q, want both On the Water", row.progressPulse.Text, row.progress.Text)
	}
	for n, other := range r.rows {
		if n != 1 && pulsing(other) {
			t.Errorf("race %d pulses; only the race on the water should", n)
		}
	}

	r.clearStartConfirmed(1)
	if pulsing(row) || r.pulse.Running() {
		t.Error("clearing the start should stop the row pulsing, and the animation with it")
	}
}

// TestDirectorTree_OnTheWaterPulsesUntilOfficial: the RD tree pulses a race
// from its recorded start through timing, and stops once it is approved.
func TestDirectorTree_OnTheWaterPulsesUntilOfficial(t *testing.T) {
	start := startLogWith(map[int]store.StartRecord{1: {RaceNumber: 1, StartedAt: tm(-5), Display: "09:00:00.0"}})
	r := directorWithPrimaryLog(t, &teamTiming{start: start})
	if !pulsing(r.rows[1]) || pulsing(r.rows[2]) {
		t.Fatalf("race 1 pulsing=%v race 2 pulsing=%v, want only race 1", pulsing(r.rows[1]), pulsing(r.rows[2]))
	}

	r.teamLogs[persona.TeamPrimary].finish = finishLogWith(map[int]store.RaceResult{1: {RaceNumber: 1, FirstFinishAt: tm(-1)}})
	r.refreshAllRows()
	if !pulsing(r.rows[1]) {
		t.Error("a race being timed is still On the Water and should pulse")
	}

	r.teamLogs[persona.TeamPrimary].finish = finishLogWith(map[int]store.RaceResult{1: {
		RaceNumber: 1, FirstFinishAt: tm(-1), WinningTime: "06:00.0", Approved: true,
	}})
	r.refreshAllRows()
	if pulsing(r.rows[1]) || r.pulse.Running() {
		t.Error("an Official race should not pulse, and nothing else is on the water")
	}
}

// A rebuilt race list detaches the old rows from the pulse, so nothing stale
// keeps the animation running; the new row for a race still on the water
// takes its place.
func TestRaceListRebuild_ReplacesPulsingRow(t *testing.T) {
	r, _, _ := startedTimer(t, "pst")
	r.recordStart(1)
	old := r.rows[1]
	if !pulsing(old) {
		t.Fatal("expected the race on the water to pulse")
	}

	r.raceListBody()

	if r.pulse.Len() != 1 || !pulsing(r.rows[1]) || r.rows[1] == old {
		t.Fatalf("after a rebuild: len=%d, new row pulsing=%v, want exactly the new row attached", r.pulse.Len(), pulsing(r.rows[1]))
	}
	r.clearStartConfirmed(1)
	if r.pulse.Running() {
		t.Error("the old row must not keep the animation running once the race leaves the water")
	}
}
