package store

import (
	"testing"
	"time"

	"github.com/comagnaw/regattaClock/internal/persona"
)

func TestCancellation_Text(t *testing.T) {
	for _, tc := range []struct {
		c    Cancellation
		want string
	}{
		{Cancellation{Reason: CancelWeather}, "Cancelled: Weather"},
		{Cancellation{Reason: CancelWeather, Note: "lightning"}, "Cancelled: Weather (lightning)"},
		{Cancellation{Reason: CancelWater}, "Cancelled: Water / course conditions"},
		{Cancellation{Reason: CancelOther, Note: "Course blocked"}, "Cancelled: Course blocked"},
		{Cancellation{Reason: CancelOther}, "Cancelled: Other"},
		{Cancellation{Reason: "tide"}, "Cancelled: tide"}, // a newer build's reason, shown as stored
	} {
		if got := tc.c.Text(); got != tc.want {
			t.Errorf("%+v.Text() = %q, want %q", tc.c, got, tc.want)
		}
	}
}

func TestCancelled_StateAndGates(t *testing.T) {
	now := time.Now().UTC()
	start := StartRecord{StartedAt: &now}
	timed := RaceResult{FirstFinishAt: &now, StoppedAt: &now, WinningTime: "06:00.0"}
	cancelled := timed
	cancelled.Cancelled = &Cancellation{Reason: CancelWeather}

	if got := DeriveTeamState(start, cancelled); got != StateCancelled {
		t.Errorf("DeriveTeamState() = %v, want StateCancelled over the recorded timing", got)
	}
	if got := StatusText(start, cancelled, persona.TeamPrimary); got != "Cancelled: Weather" {
		t.Errorf("StatusText() = %q", got)
	}
	if got := StatusText(start, timed, persona.TeamPrimary); got != StateSaved.DisplayText(persona.TeamPrimary) {
		t.Errorf("StatusText() of an uncancelled race = %q, want its state's text", got)
	}
	if !CanPublish(cancelled) || HasOfficialResult(cancelled) {
		t.Error("a cancelled race should be publishable, with no official result to view")
	}
	if CanPublish(timed) || HasOfficialResult(timed) {
		t.Error("an unapproved race should be neither publishable nor viewable")
	}
	approved := RaceResult{Approved: true}
	if !CanPublish(approved) || !HasOfficialResult(approved) {
		t.Error("an approved race should be publishable and viewable")
	}
}
