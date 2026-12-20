package store

import "github.com/comagnaw/regattaClock/internal/persona"

// TeamState is one team's canonical race-timing state, derived - never
// stored - from a StartRecord and a RaceResult (race-state-machine.md). The
// same team can independently reach NotStarted/Stopped/StartRecorded from
// the ST side while the FT side reaches TimingInProgress/PendingApproval/
// Saved/Approved; DeriveTeamState folds both into one value so every
// consumer (the FT's own clock, the race tree, the RD tree) reads one
// canonical state instead of re-deriving it.
type TeamState int

const (
	// StateNotStarted - no start time recorded, and no cleared-start history.
	StateNotStarted TeamState = iota

	// StateStopped - ST-side: a start was recorded, then cleared - an
	// on-water halt (the referees stopping the race), not a routine
	// data-entry correction. Inferred from StartRecord.Cleared, not a
	// dedicated field.
	StateStopped

	// StateStartRecorded - the ST has recorded a start time, but the FT has
	// not yet clicked clock Start for this race.
	StateStartRecorded

	// StateTimingInProgress - the FT's clock is running (or stopped but not
	// yet reviewed - see StatePendingApproval) for this race.
	StateTimingInProgress

	// StatePendingApproval - primary team only. The FT clicked Stop and is
	// done collecting times; the race awaits Referee Approval. Unreachable
	// for the secondary team, which has no approval gate to await.
	StatePendingApproval

	// StateSaved - secondary team only. Save and Close has been clicked;
	// this is the secondary team's terminal state. Unreachable for the
	// primary team, whose only commit path is Referee Approval.
	StateSaved

	// StateApproved - primary team only. Referee Approval has been clicked.
	// Unreachable for the secondary team.
	StateApproved

	// StateCancelled - primary team only. The primary finish timer cancelled
	// the race (RaceResult.Cancelled); it takes precedence over every other
	// state, since whatever timing was recorded will not be used.
	StateCancelled
)

// DeriveTeamState computes one team's canonical state from its own
// StartRecord and RaceResult. See race-state-machine.md's "Phase 1" for the
// full per-team milestone ladder this implements.
func DeriveTeamState(start StartRecord, res RaceResult) TeamState {
	switch {
	case res.Cancelled != nil:
		return StateCancelled
	case res.Approved:
		return StateApproved
	case res.WinningTime != "":
		return StateSaved
	case res.StoppedAt != nil:
		return StatePendingApproval
	case res.FirstFinishAt != nil:
		return StateTimingInProgress
	case start.StartedAt != nil:
		return StateStartRecorded
	case len(start.Cleared) > 0:
		return StateStopped
	default:
		return StateNotStarted
	}
}

// DisplayText renders the "Display vocabulary" table from
// race-state-machine.md. team is always the team WHOSE state this is (the
// race's timing team - Primary or Secondary), never the viewer's own team; a
// caller reading primary-team data (e.g. the RD tree) always passes
// persona.TeamPrimary, regardless of its own session team.
func (s TeamState) DisplayText(team persona.Team) string {
	switch s {
	case StateNotStarted:
		return "Pending Start"
	case StateStopped:
		return "Stopped"
	case StateStartRecorded, StateTimingInProgress:
		return "On the Water"
	case StatePendingApproval:
		return "Pending Approval"
	case StateSaved:
		return "Saved"
	case StateApproved:
		return "Official"
	case StateCancelled:
		return "Cancelled"
	default:
		return "Pending Start"
	}
}

// OnTheWater reports whether one team's race is On the Water: a start is
// recorded and the race has not been stopped, saved or approved - the state
// the race trees draw attention to (a cancelled race never is).
func OnTheWater(start StartRecord, res RaceResult) bool {
	if res.Cancelled != nil {
		return false
	}
	switch DeriveTeamState(start, res) {
	case StateStartRecorded, StateTimingInProgress:
		return true
	}
	return false
}

// NotFinished reports whether one team's race has yet to finish: Pending
// Start, Stopped (a cleared start, to be re-rowed) or On the Water - not
// Pending Approval, Saved, Official or Cancelled. It gates the Streamer's
// Show Race, so a race that is over is not put on the stream.
func NotFinished(start StartRecord, res RaceResult) bool {
	switch DeriveTeamState(start, res) {
	case StateNotStarted, StateStopped, StateStartRecorded, StateTimingInProgress:
		return true
	}
	return false
}

// StatusText is the race tree's status for one team's race: the state's
// DisplayText, except that a cancelled race says why ("Cancelled: Weather").
func StatusText(start StartRecord, res RaceResult, team persona.Team) string {
	if res.Cancelled != nil {
		return res.Cancelled.Text()
	}
	return DeriveTeamState(start, res).DisplayText(team)
}

// CanPublish reports whether a race is ready for the public: an approved
// result, or a cancellation (published in place of results). It gates the
// PFT's Publish and Note buttons.
func CanPublish(res RaceResult) bool {
	return HasOfficialResult(res) || res.Cancelled != nil
}

// HasOfficialResult reports whether a race has an approved result to show -
// the gate for a "View Results" button. A cancelled race has none.
func HasOfficialResult(res RaceResult) bool {
	return res.Approved && res.Cancelled == nil
}

// CanTrackWallClock reports whether a race has a recorded start time, the
// gate for a wall-clock display keyed off the same race (e.g. Streamer's
// "run clock" button - a separate, independent gate from CanPublish).
func CanTrackWallClock(start StartRecord) bool {
	return start.StartedAt != nil
}
