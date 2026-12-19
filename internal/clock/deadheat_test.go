package clock

import (
	"reflect"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// timedFour opens a clock for race (lanes 1-4) with the four boats finished
// in lane order, each with a place, split and time - the state after Stop.
func timedFour(t *testing.T, race reader.RaceData) *Clock {
	t.Helper()
	app := test.NewApp()
	t.Cleanup(app.Quit)

	c := NewClock(app, createTestRegattaData(), race)
	c.OpenRaceClock()
	time.Sleep(50 * time.Millisecond)
	stopClockTicker(t, c)

	for i, split := range []string{"00:00.0", "00:01.5", "00:01.8", "00:04.0"} {
		lane := i + 1
		c.laps[i].oofLaneNum.SetText(laneStr(lane))
		c.laps[i].place.SetText(laneStr(lane))
		c.laps[i].split.SetText(split)
		c.laps[i].calculatedTime.SetText(split)
		c.results.updateFromLapRows(lane, i, c.laps)
	}
	c.renumberPlaces() // applies EXH when the race has one
	return c
}

// places returns lanes 1-4's places from the results table.
func places(c *Clock) []string {
	return []string{c.results.place(1), c.results.place(2), c.results.place(3), c.results.place(4)}
}

func wantPlaces(t *testing.T, c *Clock, want ...string) {
	t.Helper()
	if got := places(c); !reflect.DeepEqual(got, want) {
		t.Errorf("places = %v, want %v", got, want)
	}
	// The lap grid shows the same places as the results table.
	for i, w := range want {
		if got := c.laps.place(i); got != w {
			t.Errorf("lap row %d place = %q, want %q", i, got, w)
		}
	}
}

func TestDeadHeat_TieForSecondSkipsThird(t *testing.T) {
	c := timedFour(t, createTestRaceData())

	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)

	wantPlaces(t, c, "1", "2", "2", "4")
	// The place only: the captured split is kept for the finish timer to edit.
	if got := c.laps.split(2); got != "00:01.8" {
		t.Errorf("tied split = %q, want the captured 00:01.8 left alone", got)
	}
	if got := c.results.split(3); got != "00:01.8" {
		t.Errorf("tied lane's results split = %q, want the captured 00:01.8", got)
	}
}

func TestDeadHeat_TieForFirst(t *testing.T) {
	c := timedFour(t, createTestRaceData())
	c.placeSelectionFunc(1, 2)(common.RaceDeadHeat)
	wantPlaces(t, c, "1", "1", "3", "4")
}

func TestDeadHeat_ThreeWay(t *testing.T) {
	c := timedFour(t, createTestRaceData())
	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)
	c.placeSelectionFunc(3, 4)(common.RaceDeadHeat)
	wantPlaces(t, c, "1", "2", "2", "2")
}

// An exhibition boat between two boats does not stop them tying: it takes no
// place and is skipped when finding the boat above.
func TestDeadHeat_AcrossExhibition(t *testing.T) {
	race := createTestRaceData()
	e := race.Lanes[2]
	e.Status = reader.StatusExhibition
	race.Lanes[2] = e
	c := timedFour(t, race)
	wantPlaces(t, c, "1", common.RaceExhibition, "2", "3")

	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)
	wantPlaces(t, c, "1", common.RaceExhibition, "1", "3")
}

// A DQ of the boat a dead heat tied with dissolves the tie: there is no
// longer a placed boat directly above to share a place with.
func TestDeadHeat_DQAboveDissolvesTie(t *testing.T) {
	c := timedFour(t, createTestRaceData())
	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)

	c.placeSelectionFunc(1, 2)(common.RaceDisqualification)

	wantPlaces(t, c, "1", common.RaceDisqualification, "2", "3")
	if c.laps[2].deadHeat {
		t.Error("the tie with a DQ'd boat should be dissolved")
	}
}

func TestDeadHeat_DQBelowKeepsTie(t *testing.T) {
	c := timedFour(t, createTestRaceData())
	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)

	c.placeSelectionFunc(3, 4)(common.RaceDisqualification)

	wantPlaces(t, c, "1", "2", "2", common.RaceDisqualification)
}

func TestDeadHeat_NextPlaceUndoesTie(t *testing.T) {
	c := timedFour(t, createTestRaceData())
	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)

	c.placeSelectionFunc(2, 3)(nextPlace)

	wantPlaces(t, c, "1", "2", "3", "4")
	if c.laps[2].deadHeat {
		t.Error("Next Place should clear the dead heat")
	}
}

func TestDeadHeat_OptionOfferedOnlyWithPlacedBoatAbove(t *testing.T) {
	c := timedFour(t, createTestRaceData())

	has := func(row, lane int) bool {
		for _, o := range c.placeSelection(row, lane).Options {
			if o == common.RaceDeadHeat {
				return true
			}
		}
		return false
	}
	if has(0, 1) {
		t.Error("the first boat has nobody above to tie with")
	}
	if !has(1, 2) {
		t.Error("the second boat should be offered Dead Heat")
	}

	c.placeSelectionFunc(1, 2)(common.RaceDisqualification)
	if has(2, 3) {
		t.Error("a boat below a DQ'd boat has no placed boat directly above to tie with")
	}

	c.placeSelectionFunc(1, 2)(nextPlace)
	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)
	if got := c.placeSelection(2, 3).Selected; got != common.RaceDeadHeat {
		t.Errorf("a tied boat's Place dialog selects %q, want Dead Heat", got)
	}
}

// The tie is saved with the result and restored when the race is reopened,
// so a later re-placing keeps it.
func TestDeadHeat_SavedAndRestored(t *testing.T) {
	c := timedFour(t, createTestRaceData())
	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)

	rows := c.serializeLapRows()
	if !rows[2].DeadHeat || rows[1].DeadHeat || rows[2].Place != "2" || rows[3].Place != "4" {
		t.Fatalf("saved rows = %+v, want row 2 a dead heat at place 2 and the next boat 4th", rows[:4])
	}

	log := &store.FinishLog{Races: map[int]store.RaceResult{1: {
		RaceNumber: 1, WinningTime: "06:00.0", Rows: rows,
	}}}
	reopened := openBoundClock(t, pftSession(t), log)
	if !reopened.laps[2].deadHeat {
		t.Fatal("reopening the race lost the dead heat")
	}
	reopened.placeSelectionFunc(3, 4)(common.RaceDisqualification)
	wantPlaces(t, reopened, "1", "2", "2", common.RaceDisqualification)
}

// The Referee and View Results grids show the shared place identically.
func TestDeadHeat_ApprovalGridsMatch(t *testing.T) {
	c := timedFour(t, createTestRaceData())
	c.placeSelectionFunc(2, 3)(common.RaceDeadHeat)

	referee := gridRows(t, c.results.asApprovals(c.laps.getOOFLanes(), c.raceData).Container)
	view := gridRows(t, ApprovalGrid(c.raceData, c.serializeLapRows()))
	if !reflect.DeepEqual(referee, view) {
		t.Errorf("View Results differs from Referee Approval:\n referee: %v\n view:    %v", referee, view)
	}
	if referee[1][1] != "2" || referee[2][1] != "2" || referee[3][1] != "4" {
		t.Errorf("referee places = %v, want 2, 2, 4 after the winner", referee)
	}
}
