package clock

import (
	"reflect"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// infoRace: two boats from one school told apart by their info, a 1x rower,
// and a seed that is not shown.
func infoRace() reader.RaceData {
	seed := 17
	race := createTestRaceData() // Varsity 8, lanes 1-4
	race.Lanes[1] = reader.RaceEntry{SchoolName: "West Springfield", AdditionalInfo: "W-3-4+"}
	race.Lanes[2] = reader.RaceEntry{SchoolName: "West Springfield"}
	race.Lanes[3] = reader.RaceEntry{SchoolName: "Hylton", AdditionalInfo: "17", Seed: &seed}
	race.Lanes[4] = reader.RaceEntry{SchoolName: "Potomac", Athletes: "Lee"}
	return race
}

// Both approval grids have an Info column, always, holding each lane's
// qualifier - empty where there is none.
func TestApprovalGrid_InfoColumn(t *testing.T) {
	race := infoRace()
	rows := []store.LapRow{
		{Lane: 1, Place: "1", Split: "00:00.0", Time: "06:00.0"},
		{Lane: 2, Place: "2", Split: "00:01.0", Time: "06:01.0"},
		{Lane: 3, Place: "3", Split: "00:02.0", Time: "06:02.0"},
		{Lane: 4, Place: "4", Split: "00:03.0", Time: "06:03.0"},
	}
	grid := ApprovalGrid(race, rows)
	if txt := cellText(grid.Objects[refereeInfoCol]); txt == nil || txt.Text != common.RaceInfo {
		t.Fatalf("header cell %d = %v, want %q", refereeInfoCol, txt, common.RaceInfo)
	}
	var info []string
	for _, r := range gridRows(t, grid) {
		info = append(info, r[refereeInfoCol])
	}
	if want := []string{"W-3-4+", "", "", "Lee"}; !reflect.DeepEqual(info, want) {
		t.Errorf("Info column = %q, want %q", info, want)
	}
}

// The Referee Approval grid and View Results show the same Info cells.
func TestApprovalGrid_InfoMatchesRefereeWindow(t *testing.T) {
	app := test.NewApp()
	t.Cleanup(app.Quit)
	race := infoRace()
	c := NewClock(app, createTestRegattaData(), race)
	c.OpenRaceClock()
	stopClockTicker(t, c)
	for i, tm := range []string{"06:00.0", "06:02.0", "06:04.0", "06:06.0"} {
		c.laps.updateLap(i, []string{"1", "2", "3", "4"}[i], tm, tm, common.EmptyString)
		c.laps[i].oofLaneNum.SetText([]string{"1", "2", "3", "4"}[i])
	}
	referee := gridRows(t, c.results.asApprovals(c.laps.getOOFLanes(), race).Container)
	view := gridRows(t, ApprovalGrid(race, c.serializeLapRows()))
	if !reflect.DeepEqual(referee, view) {
		t.Errorf("View Results differs from Referee Approval:\n referee: %v\n view:    %v", referee, view)
	}
	if referee[0][refereeInfoCol] != "W-3-4+" {
		t.Errorf("referee row 1 info = %q, want W-3-4+", referee[0][refereeInfoCol])
	}
}

func TestFitText(t *testing.T) {
	test.NewTempApp(t)
	style := fyne.TextStyle{Bold: true}
	long := "Saint Cuthbert's Boat Club B"
	full := fyne.MeasureText(long, 48, style).Width
	if got := fitText(long, full+1, 48, style); got != long {
		t.Errorf("text that fits = %q, want unchanged", got)
	}
	got := fitText(long, full/2, 48, style)
	if !strings.HasSuffix(got, "…") || fyne.MeasureText(got, 48, style).Width > full/2 {
		t.Errorf("shortened = %q (%.0f px), want an ellipsis within %.0f px", got, fyne.MeasureText(got, 48, style).Width, full/2)
	}
}

// At the window's opening width every column fits its widest value at the
// design font, and a too-long school name is shortened rather than running
// into Info - then restored when the window is widened.
func TestScalingGridLayout_FitsAtWindowWidth(t *testing.T) {
	test.NewTempApp(t)
	race := infoRace()
	race.Lanes[2] = reader.RaceEntry{SchoolName: "Saint Cuthbert's Boat Club B"}
	grid := ApprovalGrid(race, []store.LapRow{
		{Lane: 2, Place: common.RaceDidNotStart, Split: "01:23.4", Time: "01:23.4"},
	})
	size := fyne.NewSize(ApprovalWinWidth, 400)
	grid.Resize(size)
	grid.Layout.Layout(grid.Objects, size)

	style := fyne.TextStyle{Bold: true}
	for i, o := range grid.Objects {
		txt := cellText(o)
		if txt.TextSize != refereeFontDesign {
			t.Fatalf("font = %v at %v px, want %v", txt.TextSize, ApprovalWinWidth, refereeFontDesign)
		}
		room := o.Size().Width - 2*theme.Padding()
		if w := fyne.MeasureText(txt.Text, txt.TextSize, style).Width; w > room+0.5 {
			t.Errorf("cell %d %q is %.0f px, wider than its %.0f px column", i, txt.Text, w, room)
		}
	}
	school := cellText(grid.Objects[refereeCols+refereeSchoolCol])
	if !strings.HasSuffix(school.Text, "…") {
		t.Errorf("long school = %q, want it shortened with an ellipsis", school.Text)
	}

	wide := fyne.NewSize(4000, 400)
	grid.Resize(wide)
	grid.Layout.Layout(grid.Objects, wide)
	if school.Text != "Saint Cuthbert's Boat Club B" {
		t.Errorf("widened window school = %q, want the full name back", school.Text)
	}
}
