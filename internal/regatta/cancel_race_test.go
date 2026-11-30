package regatta

import (
	"testing"
	"time"

	"github.com/comagnaw/regattaClock/internal/clock"
	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/publish/destinations"
)

var weather = &store.Cancellation{Reason: store.CancelWeather, At: time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC)}

func TestCancelRace_PublishedThenCarriedForward(t *testing.T) {
	kinds := []string{store.DestinationSpreadsheet, store.DestinationWebJSON}
	r, _ := startedMultiPublisher(t, kinds...)
	row := r.rows[2] // saved, not approved
	if row.cancelBtn == nil || row.cancelBtn.Disabled() || row.cancelBtn.Text != common.CancelRaceButtonText {
		t.Fatal("Cancel Race missing or disabled on an unapproved race")
	}
	if !r.rows[1].cancelBtn.Disabled() {
		t.Error("Cancel Race enabled on an approved race")
	}

	if !r.setRaceCancelled(2, weather) {
		t.Fatal("setRaceCancelled() not recorded")
	}
	saved, err := store.LoadFinish(r.session)
	if err != nil || saved.Races[2].Cancelled == nil || saved.Races[2].WinningTime != "05:00.0" {
		t.Fatalf("finish.json race 2 = %+v, %v; want cancelled with its timing kept", saved.Races[2], err)
	}
	if row.progress.Text != "Cancelled: Weather" {
		t.Errorf("status = %q", row.progress.Text)
	}
	if row.cancelBtn.Text != common.UncancelRaceButtonText || row.cancelBtn.Disabled() {
		t.Errorf("cancel button = %q (disabled %v), want Un-cancel", row.cancelBtn.Text, row.cancelBtn.Disabled())
	}
	if !row.timeBtn.Disabled() {
		t.Error("Time Race enabled on a cancelled race")
	}
	if row.publishBtn.Disabled() || row.publishBtn.Text != common.PublishButtonText {
		t.Errorf("publish button = %q (disabled %v), want Publish", row.publishBtn.Text, row.publishBtn.Disabled())
	}

	publishAndWait(t, r, 2)
	for _, kind := range kinds {
		k, _ := destinations.ByID(kind)
		pub, err := k.New().Read(r.resultsPath(kind))
		if err != nil {
			t.Fatal(err)
		}
		if c, ok := pub.Cancelled[2]; !ok || c.Reason != store.CancelWeather || len(pub.Rows[2]) != 0 {
			t.Errorf("%s: race 2 cancelled = %+v, rows %v", kind, pub.Cancelled, pub.Rows[2])
		}
	}
	if row.publishBtn.Text != common.PublishedButtonText {
		t.Errorf("publish button = %q after publishing, want Published", row.publishBtn.Text)
	}

	// Un-cancel: the race is timeable again, and the published cancellation
	// stays until it is approved and published again.
	if !r.setRaceCancelled(2, nil) {
		t.Fatal("un-cancel not recorded")
	}
	if row.timeBtn.Disabled() || row.progress.Text == "Cancelled: Weather" || row.cancelBtn.Text != common.CancelRaceButtonText {
		t.Errorf("after un-cancel: time disabled %v, status %q, button %q", row.timeBtn.Disabled(), row.progress.Text, row.cancelBtn.Text)
	}
	if got := r.finishLog.Races[2]; got.Cancelled != nil || got.WinningTime != "05:00.0" {
		t.Errorf("race 2 after un-cancel = %+v, want its timing back", got)
	}
	publishAndWait(t, r, 1)
	for _, kind := range kinds {
		k, _ := destinations.ByID(kind)
		pub, _ := k.New().Read(r.resultsPath(kind))
		if _, ok := pub.Cancelled[2]; !ok {
			t.Errorf("%s: un-cancelled race 2's published cancellation was dropped", kind)
		}
		if len(pub.Rows[1]) != 2 {
			t.Errorf("%s: race 1 rows = %v", kind, pub.Rows[1])
		}
	}
}

func TestCancelRace_UncancelRemovesAnEmptyEntry(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationWebJSON)
	delete(r.finishLog.Races, 2) // nothing recorded for race 2
	if !r.setRaceCancelled(2, weather) || r.finishLog.Races[2].Cancelled == nil {
		t.Fatal("cancel not recorded")
	}
	if !r.raceLockedByFinish(2) {
		t.Error("a cancelled race should lock the start timer out")
	}
	if !r.setRaceCancelled(2, nil) {
		t.Fatal("un-cancel not recorded")
	}
	if _, ok := r.finishLog.Races[2]; ok {
		t.Error("un-cancel left an empty entry, which keeps the start timer locked out")
	}
	saved, _ := store.LoadFinish(r.session)
	if _, ok := saved.Races[2]; ok {
		t.Error("finish.json still has race 2")
	}
}

func TestCancelRace_DisabledWhileClockOpenOrWritesBlocked(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationWebJSON)
	r.openClocks = map[int]*clock.Clock{2: nil}
	r.refreshRow(2)
	if !r.rows[2].cancelBtn.Disabled() {
		t.Error("Cancel Race enabled while the race's clock is open")
	}
	delete(r.openClocks, 2)
	r.writesBlocked = true
	r.refreshRow(2)
	if !r.rows[2].cancelBtn.Disabled() {
		t.Error("Cancel Race enabled while writes are blocked")
	}
	if r.setRaceCancelled(2, weather) {
		t.Error("setRaceCancelled() recorded while writes are blocked")
	}
	if r.finishLog.Races[2].Cancelled != nil {
		t.Error("cancellation left in memory after a refused write")
	}
}

func TestCancelRace_OnlyThePrimaryFinishTimer(t *testing.T) {
	for _, id := range []string{"sft", "pst"} {
		r := startedPublisher(t, id)
		if r.rows[1].cancelBtn != nil {
			t.Errorf("%s row has a Cancel Race button", id)
		}
		if r.setRaceCancelled(1, weather) {
			t.Errorf("%s recorded a cancellation", id)
		}
	}
}

func TestCancelReady(t *testing.T) {
	for _, tc := range []struct {
		reason, note string
		want         bool
	}{
		{"", "", false},
		{store.CancelWeather, "", true},
		{store.CancelWater, "", true},
		{store.CancelOther, "  ", false},
		{store.CancelOther, "Course blocked", true},
	} {
		if got := cancelReady(tc.reason, tc.note); got != tc.want {
			t.Errorf("cancelReady(%q, %q) = %v, want %v", tc.reason, tc.note, got, tc.want)
		}
	}
}
