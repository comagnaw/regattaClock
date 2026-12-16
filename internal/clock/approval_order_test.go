package clock

import (
	"reflect"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// gridRows returns an approval grid's body as rows of cell text, header
// dropped.
func gridRows(t *testing.T, grid *fyne.Container) [][]string {
	t.Helper()
	var out [][]string
	for i := refereeCols; i < len(grid.Objects); i += refereeCols {
		row := make([]string, 0, refereeCols)
		for _, o := range grid.Objects[i : i+refereeCols] {
			txt := cellText(o)
			if txt == nil {
				t.Fatalf("grid cell %d has no text", i)
			}
			row = append(row, txt.Text)
		}
		out = append(out, row)
	}
	return out
}

func TestApprovalOrder(t *testing.T) {
	places := []string{"1", common.RaceExhibition, "2", common.RaceDisqualification, "3", common.RaceDidNotFinish}
	if got, want := approvalOrder(places), []int{0, 2, 4, 1, 3, 5}; !reflect.DeepEqual(got, want) {
		t.Errorf("approvalOrder = %v, want %v", got, want)
	}
}

// TestApprovalGrid_RefereeOrder: View Results lists places first and the
// exhibition / DQ boats after them, as the Referee Approval window does,
// although the saved rows are in the order the boats crossed the line.
func TestApprovalGrid_RefereeOrder(t *testing.T) {
	race := createTestRaceData() // lanes 1-4: School A-D
	rows := []store.LapRow{      // lap order
		{Lane: 1, Place: "1", Split: "00:00.0", Time: "06:00.0"},
		{Lane: 2, Place: common.RaceExhibition, Split: "00:01.0", Time: "06:01.0"},
		{Lane: 3, Place: "2", Split: "00:02.0", Time: "06:02.0"},
		{Lane: 4, Place: common.RaceDisqualification, Split: "00:03.0", Time: "06:03.0"},
	}
	var lanes []string
	for _, r := range gridRows(t, ApprovalGrid(race, rows)) {
		lanes = append(lanes, r[0])
	}
	if want := []string{"1", "3", "2", "4"}; !reflect.DeepEqual(lanes, want) {
		t.Errorf("grid lane order = %v, want %v (places, then EXH, then DQ)", lanes, want)
	}
}

// TestApprovalGrid_MatchesRefereeWindow locks the two windows together: for
// a race with an exhibition boat and a DQ, the grid the Referee approves
// (asApprovals on the live clock) and the grid View Results later builds
// from what was saved (ApprovalGrid on serializeLapRows) have the same rows,
// cell for cell.
func TestApprovalGrid_MatchesRefereeWindow(t *testing.T) {
	app := test.NewApp()
	t.Cleanup(app.Quit)

	race := createTestRaceData()
	e := race.Lanes[2]
	e.Status = reader.StatusExhibition
	race.Lanes[2] = e
	c := NewClock(app, createTestRegattaData(), race)
	c.OpenRaceClock()
	time.Sleep(50 * time.Millisecond)
	stopClockTicker(t, c)

	// Lap order: lane 1, the exhibition boat (lane 2), lane 3, lane 4.
	for i, tm := range []string{"06:00.0", "06:02.0", "06:04.0", "06:06.0"} {
		c.laps.updateLap(i, []string{"1", "2", "3", "4"}[i], tm, tm, common.EmptyString)
	}
	for i, lane := range []string{"1", "2", "3", "4"} {
		c.laps[i].oofLaneNum.SetText(lane)
	}
	c.placeSelectionFunc(2, 3)(common.RaceDisqualification) // lane 3 DQ'd

	referee := gridRows(t, c.results.asApprovals(c.laps.getOOFLanes()).Container)
	view := gridRows(t, ApprovalGrid(race, c.serializeLapRows()))

	if !reflect.DeepEqual(referee, view) {
		t.Errorf("View Results differs from Referee Approval:\n referee: %v\n view:    %v", referee, view)
	}
	if n := len(referee); n != 4 || referee[2][1] != common.RaceExhibition || referee[3][1] != common.RaceDisqualification {
		t.Errorf("referee rows = %v, want two places then EXH then DQ", referee)
	}
}
