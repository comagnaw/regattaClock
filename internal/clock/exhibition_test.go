package clock

import (
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// An exhibition boat (schedule status EXH) races and keeps its time but takes
// no place: the boats behind it close up (heat-sheet-metadata.md).
func TestClock_ExhibitionBoatTakesNoPlace(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	race := createTestRaceData()
	e := race.Lanes[2]
	e.Status = reader.StatusExhibition
	race.Lanes[2] = e
	clock := NewClock(app, createTestRegattaData(), race)
	clock.OpenRaceClock()
	defer close(clock.clockState.stopChan)
	time.Sleep(50 * time.Millisecond)

	// Four boats timed, in lap order: places 1-4 as the Lap button gives them.
	for i, tm := range []string{"06:00.0", "06:02.0", "06:04.0", "06:06.0"} {
		clock.laps.updateLap(i, []string{"1", "2", "3", "4"}[i], tm, tm, common.EmptyString)
	}
	// Order of finish: lane 1, the exhibition boat (lane 2), lane 3, lane 4.
	for i, lane := range []string{"1", "2", "3", "4"} {
		clock.laps[i].oofLaneNum.SetText(lane)
	}

	for lane, want := range map[int]string{1: "1", 2: common.RaceExhibition, 3: "2", 4: "3"} {
		if got := clock.results.place(lane); got != want {
			t.Errorf("lane %d place = %q, want %q", lane, got, want)
		}
	}
	if clock.results.time(2) != "06:02.0" {
		t.Errorf("exhibition boat's time = %q, want it kept", clock.results.time(2))
	}
	if clock.laps.place(1) != common.RaceExhibition {
		t.Errorf("exhibition lap place = %q", clock.laps.place(1))
	}

	// A placed boat entered in that row instead takes the row's place: the
	// exhibition boat no longer finished second, so lane 5 did.
	clock.laps[1].oofLaneNum.SetText("5")
	if got := clock.results.place(5); got != "2" {
		t.Errorf("lane 5 place = %q, want 2", got)
	}
	if got := clock.results.place(3); got != "3" {
		t.Errorf("lane 3 place = %q, want 3", got)
	}
}

func TestKeepsTime_Exhibition(t *testing.T) {
	if !keepsTime(common.RaceExhibition) {
		t.Error("an exhibition boat must keep its time")
	}
}
