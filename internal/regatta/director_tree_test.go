package regatta

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
	"github.com/comagnaw/regattaClock/internal/timesync"
)

func tm(min int) *time.Time { u := time.Now().UTC().Add(time.Duration(min) * time.Minute); return &u }

// directorWithPrimaryLog builds a director bound to a two-race regatta with its
// rows realised, ready for the caller to poke r.teamLogs and refresh. The RD
// tree reads primary-team values only.
func directorWithPrimaryLog(t *testing.T, primary *teamTiming) *Regatta {
	t.Helper()
	r := directorWithRaces(t, []reader.RaceData{
		{RaceNumber: 1, BoatCount: 4, Lanes: map[int]reader.RaceEntry{1: {SchoolName: "A"}}},
		{RaceNumber: 2, BoatCount: 4, Lanes: map[int]reader.RaceEntry{1: {SchoolName: "B"}}},
	})
	r.raceListBody() // realises r.rows
	r.teamLogs = map[persona.Team]*teamTiming{persona.TeamPrimary: primary}
	r.refreshAllRows()
	return r
}

func startLogWith(recs map[int]store.StartRecord) *store.StartLog {
	return &store.StartLog{Races: recs}
}
func finishLogWith(recs map[int]store.RaceResult) *store.FinishLog {
	return &store.FinishLog{Races: recs}
}

func TestDirectorRow_PrimaryValues(t *testing.T) {
	r := directorWithPrimaryLog(t,
		&teamTiming{
			start: startLogWith(map[int]store.StartRecord{
				1: {RaceNumber: 1, StartedAt: tm(-8), Display: "09:00:00.0", Cleared: []store.ClearedStart{{}, {}}},
			}),
			finish: finishLogWith(map[int]store.RaceResult{
				1: {RaceNumber: 1, WinningTime: "06:00.0", Approved: true},
			}),
		},
	)

	row := r.rows[1]
	if row.restarts.Text != "2" {
		t.Errorf("restarts = %q, want 2", row.restarts.Text)
	}
	if row.startTime.Text != "09:00:00.0" {
		t.Errorf("start = %q", row.startTime.Text)
	}
	if row.winTime.Text != "06:00.0" {
		t.Errorf("winning time = %q", row.winTime.Text)
	}
	wantApproved := store.StateApproved.DisplayText(persona.TeamPrimary)
	if row.progress.Text != wantApproved {
		t.Errorf("status = %q, want %q", row.progress.Text, wantApproved)
	}
}

// TestDirectorRow_NoSecondaryFallback - a race only the secondary pair timed
// shows placeholders on the RD tree, not the secondary's values. The PFT
// reconciles those numbers into the primary finish.json (reconciliation.md).
func TestDirectorRow_NoSecondaryFallback(t *testing.T) {
	r := directorWithPrimaryLog(t,
		// primary has race 1 only
		&teamTiming{
			start:  startLogWith(map[int]store.StartRecord{1: {RaceNumber: 1, StartedAt: tm(-5), Display: "10:00:00.0"}}),
			finish: finishLogWith(map[int]store.RaceResult{1: {RaceNumber: 1, WinningTime: "05:00.0"}}),
		},
	)

	if got := r.rows[1].winTime.Text; got != "05:00.0" {
		t.Errorf("race 1 winning time = %q, want the primary value", got)
	}
	if got := r.rows[2].startTime.Text; got != common.NoStartTimeText {
		t.Errorf("race 2 start = %q, want a placeholder", got)
	}
	if got := r.rows[2].winTime.Text; got != common.NoStartTimeText {
		t.Errorf("race 2 winning time = %q, want a placeholder", got)
	}
	wantNotStarted := store.StateNotStarted.DisplayText(persona.TeamPrimary)
	if got := r.rows[2].progress.Text; got != wantNotStarted {
		t.Errorf("race 2 status = %q, want %q", got, wantNotStarted)
	}
}

// TestDirectorRow_OnTheWaterBeforeFinishTimerBegins - the RD's row must
// reflect the canonical team state (race-state-machine.md), not stay blank
// until the finish timer opens its clock: a recorded ST start alone already
// reaches StateStartRecorded, which displays as "On the Water".
func TestDirectorRow_OnTheWaterBeforeFinishTimerBegins(t *testing.T) {
	r := directorWithPrimaryLog(t,
		&teamTiming{start: startLogWith(map[int]store.StartRecord{
			1: {RaceNumber: 1, StartedAt: tm(-2), Display: "09:00:00.0"},
		})},
	)
	wantOnTheWater := store.StateStartRecorded.DisplayText(persona.TeamPrimary)
	if got := r.rows[1].progress.Text; got != wantOnTheWater {
		t.Errorf("status = %q, want %q", got, wantOnTheWater)
	}
}

func TestDirectorRow_InProgressStatus(t *testing.T) {
	r := directorWithPrimaryLog(t,
		&teamTiming{finish: finishLogWith(map[int]store.RaceResult{
			1: {RaceNumber: 1, FirstFinishAt: tm(-1)}, // started, nothing saved
		})},
	)
	wantInProgress := store.StateTimingInProgress.DisplayText(persona.TeamPrimary)
	if got := r.rows[1].progress.Text; got != wantInProgress {
		t.Errorf("in-progress status = %q, want %q", got, wantInProgress)
	}
}

func TestDirectorRow_Placeholders(t *testing.T) {
	r := directorWithPrimaryLog(t, &teamTiming{})
	row := r.rows[1]
	wantNotStarted := store.StateNotStarted.DisplayText(persona.TeamPrimary)
	if row.restarts.Text != common.NoStartTimeText || row.startTime.Text != common.NoStartTimeText ||
		row.winTime.Text != common.NoStartTimeText || row.progress.Text != wantNotStarted {
		t.Errorf("placeholders wrong: %q %q %q %q",
			row.restarts.Text, row.startTime.Text, row.winTime.Text, row.progress.Text)
	}
	if row.scheduledTime.Text != common.NoStartTimeText {
		t.Errorf("scheduled time placeholder = %q, want %q", row.scheduledTime.Text, common.NoStartTimeText)
	}
}

// TestDirectorRow_ScheduledTime - the workbook-sourced scheduled start time
// shows on the RD's row the same way it does on the ST/FT trees.
func TestDirectorRow_ScheduledTime(t *testing.T) {
	r := directorWithRaces(t, []reader.RaceData{
		{RaceNumber: 1, ScheduledTime: "09:00 AM", BoatCount: 4, Lanes: map[int]reader.RaceEntry{1: {SchoolName: "A"}}},
	})
	r.raceListBody()

	// Shown in 24-hour form, as the standard Heat Sheet prints it (reader.Time24).
	if got := r.rows[1].scheduledTime.Text; got != "09:00" {
		t.Errorf("scheduled time = %q, want %q", got, "09:00")
	}
}

// TestDirectorRow_BoatCount - the race's entry count shows on the RD's row
// the same way Scheduled Time does.
func TestDirectorRow_BoatCount(t *testing.T) {
	r := directorWithRaces(t, []reader.RaceData{
		{RaceNumber: 1, BoatCount: 4, Lanes: map[int]reader.RaceEntry{1: {SchoolName: "A"}}},
	})
	r.raceListBody()

	if got := r.rows[1].boatCount.Text; got != "4" {
		t.Errorf("boat count = %q, want %q", got, "4")
	}
}

// TestDirectorRow_ResultsButtonGatedByApproval - the View Results button
// (shared by RoleDirector and RoleAwards) is only enabled once the primary
// team's result is store.CanPublish, not merely "has a winning time" -
// matching awards.md's explicit gating instruction.
func TestDirectorRow_ResultsButtonGatedByApproval(t *testing.T) {
	r := directorWithPrimaryLog(t,
		&teamTiming{finish: finishLogWith(map[int]store.RaceResult{
			1: {RaceNumber: 1, WinningTime: "06:00.0"}, // not yet approved
		})},
	)
	if r.rows[1].resultsBtn == nil || !r.rows[1].resultsBtn.Disabled() {
		t.Error("results button should exist, disabled, before approval")
	}
	if r.rows[2].resultsBtn == nil || !r.rows[2].resultsBtn.Disabled() {
		t.Error("results button for an untimed race should exist, disabled")
	}
}

func TestDirectorRow_ResultsButtonEnabledOnceApproved(t *testing.T) {
	r := directorWithPrimaryLog(t,
		&teamTiming{finish: finishLogWith(map[int]store.RaceResult{
			1: {RaceNumber: 1, WinningTime: "06:00.0", Approved: true},
		})},
	)
	if r.rows[1].resultsBtn.Disabled() {
		t.Error("results button should be enabled once the result is approved")
	}
}

// TestDirectorRow_ResultsButtonRefreshesInPlace - an approval arriving later
// (the primary FT's finish.json updating) must enable the button in place,
// without a full tree rebuild - the same lesson the Entries column's
// staleness fix already established for anything that can change under an
// existing row.
func TestDirectorRow_ResultsButtonRefreshesInPlace(t *testing.T) {
	r := directorWithPrimaryLog(t,
		&teamTiming{finish: finishLogWith(map[int]store.RaceResult{
			1: {RaceNumber: 1, WinningTime: "06:00.0"},
		})},
	)
	row := r.rows[1]
	if !row.resultsBtn.Disabled() {
		t.Fatal("expected disabled before approval")
	}

	r.onDirectorTeamChanged(persona.TeamPrimary, nil, finishLogWith(map[int]store.RaceResult{
		1: {RaceNumber: 1, WinningTime: "06:00.0", Approved: true},
	}))

	if r.rows[1] != row {
		t.Fatal("expected the same row instance (no rebuild), got a different one")
	}
	if row.resultsBtn.Disabled() {
		t.Error("results button should be enabled after the approval update, without a tree rebuild")
	}
}

// TestDirectorHydratesPrimary - the RD mirrors the primary team's timing files
// and ignores the secondary pair's; a secondary-only race stays a placeholder.
func TestDirectorHydratesPrimary(t *testing.T) {
	app := test.NewTempApp(t)
	sch := twoRaceSchedule()
	root := seedRegatta(t, sch)
	key := store.RegattaKey(sch.Name, sch.Date)

	pst := timerSession(t, "pst", root)
	ps := &store.StartLog{Races: map[int]store.StartRecord{1: {RaceNumber: 1, StartedAt: tm(-6), Display: "08:00:00.0"}}}
	ps.RegattaKey = key
	if err := store.SaveStart(pst, ps); err != nil {
		t.Fatal(err)
	}
	sft := timerSession(t, "sft", root)
	sf := &store.FinishLog{Races: map[int]store.RaceResult{2: {RaceNumber: 2, WinningTime: "07:00.0"}}}
	sf.RegattaKey = key
	if err := store.SaveFinish(sft, sf); err != nil {
		t.Fatal(err)
	}

	app.Preferences().SetString(common.PrefRegattaDir, filepath.Dir(root))
	r := NewDirector(app)
	stopWatch(t, r)

	if tt := r.teamLogs[persona.TeamPrimary]; tt == nil || tt.start.Races[1].StartedAt == nil {
		t.Fatal("primary start.json not hydrated")
	}
	if _, ok := r.teamLogs[persona.TeamSecondary]; ok {
		t.Error("the RD tree must not mirror the secondary team")
	}
	if r.rows[1].startTime.Text != "08:00:00.0" {
		t.Errorf("race 1 start = %q", r.rows[1].startTime.Text)
	}
	if r.rows[2].winTime.Text != common.NoStartTimeText {
		t.Errorf("race 2 winning time = %q, want a placeholder (secondary-only race)", r.rows[2].winTime.Text)
	}
}

func TestDirectorTeamChangeRefreshesRow(t *testing.T) {
	r := directorWithPrimaryLog(t, &teamTiming{})
	if r.rows[1].startTime.Text != common.NoStartTimeText {
		t.Fatal("precondition")
	}

	r.onDirectorTeamChanged(persona.TeamPrimary,
		startLogWith(map[int]store.StartRecord{1: {RaceNumber: 1, StartedAt: tm(-2), Display: "11:11:11.1"}}), nil)

	if r.rows[1].startTime.Text != "11:11:11.1" {
		t.Errorf("row not refreshed after a watched team change: %q", r.rows[1].startTime.Text)
	}
}

func bannerVisible(b *dismissibleBanner) bool { return b != nil && !b.root.Hidden }

func bannerDismiss(b *dismissibleBanner) { b.dismiss.OnTapped() }

func envWithOffset(machine string, off time.Duration) store.Envelope {
	return store.Envelope{Machine: machine, Clock: timesync.ClockRef{Offset: off, Source: "ntp:test"}}
}

func TestDirectorSkewBanner(t *testing.T) {
	r := directorWithPrimaryLog(t, &teamTiming{})
	r.directorSkew = newDismissibleBanner()

	ps := &store.StartLog{}
	ps.Envelope = envWithOffset("laptop-a", 0)
	pf := &store.FinishLog{}
	pf.Envelope = envWithOffset("laptop-b", 3*time.Second)
	r.teamLogs[persona.TeamPrimary] = &teamTiming{start: ps, finish: pf}

	r.checkDirectorSkew()
	if !bannerVisible(r.directorSkew) {
		t.Fatal("skew banner should show for a 3s offset gap")
	}
	if txt := r.directorSkew.label.Text; !strings.Contains(txt, "laptop-a") || !strings.Contains(txt, "laptop-b") {
		t.Errorf("skew banner %q should name both machines", txt)
	}

	bannerDismiss(r.directorSkew)
	if bannerVisible(r.directorSkew) {
		t.Error("dismiss should hide the skew banner")
	}
	r.checkDirectorSkew()
	if bannerVisible(r.directorSkew) {
		t.Error("a dismissed skew banner must not reappear")
	}
}

func TestDirectorSkewBannerHiddenWhenAligned(t *testing.T) {
	r := directorWithPrimaryLog(t, &teamTiming{})
	r.directorSkew = newDismissibleBanner()

	ps := &store.StartLog{}
	ps.Envelope = envWithOffset("laptop-a", 100*time.Millisecond)
	pf := &store.FinishLog{}
	pf.Envelope = envWithOffset("laptop-b", 250*time.Millisecond)
	r.teamLogs[persona.TeamPrimary] = &teamTiming{start: ps, finish: pf}

	r.checkDirectorSkew()
	if bannerVisible(r.directorSkew) {
		t.Error("no skew banner when offsets agree within the threshold")
	}
}

func TestDirectorStaleBanner(t *testing.T) {
	r := directorWithPrimaryLog(t, &teamTiming{})
	r.directorStale = newDismissibleBanner()

	old := &store.StartLog{}
	old.Envelope.WrittenAt = time.Now().UTC().Add(-15 * time.Minute)
	r.teamLogs[persona.TeamPrimary] = &teamTiming{start: old}

	r.checkDirectorStale()
	if !bannerVisible(r.directorStale) {
		t.Fatal("stale banner should show when the last write is 15m old")
	}

	fresh := &store.StartLog{}
	fresh.Envelope.WrittenAt = time.Now().UTC()
	r.teamLogs[persona.TeamPrimary].start = fresh
	r.checkDirectorStale()
	if bannerVisible(r.directorStale) {
		t.Error("stale banner should clear once a fresh write lands")
	}
}
