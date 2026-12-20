// Package publish builds the read-only, publish-ready view of an approved
// race result that every downstream content persona (Results Publisher,
// Social Media, Streamer) renders from - sketched in sidecar-personas.md's
// "Phase 0a". A leaf package: it reads store.Schedule/store.FinishLog and
// reader.RaceData's own title logic, and never writes anything, imports
// Fyne, or imports internal/regatta.
package publish

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/filesystem"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// Row is one lane's finish-order line, joined from RaceResult.Rows (the
// timing data) and ScheduleRace.Lanes (the school/additional-info) by lane
// number. Lane is a display string, not the join key itself - "" when the
// underlying LapRow has no lane assignment (Lane == 0).
type Row struct {
	Place, Lane, School, AdditionalInfo, Split, Time string
	// FormerName is the school's name at the time, set only by WithSchools
	// for a destination that takes a school list.
	FormerName string
}

// PublishableRace is the publish-ready view of one approved race - every
// field reproducible from finish.json + regattaSchedule.json, so it is a
// cache, never an authority (future-result-driven-persona.md). Lanes is the
// schedule's full lane map, not just the lanes Rows mentions: a grid-shaped
// destination (the results spreadsheet) shows every scheduled boat,
// including a scratched lane that never gets a LapRow.
type PublishableRace struct {
	RaceNumber                           int
	Title, RegattaKey, WinningTime       string
	ScheduledTime, BoatClass, FlightInfo string
	// Progression is the Heat Sheet's advancement rule, as printed; Note is
	// the PFT's remark about the race (finish.json).
	Progression, Note string
	// Cancelled is set for a race the PFT cancelled: it has no Rows or
	// WinningTime, and is published as cancelled.
	Cancelled *store.Cancellation
	Lanes     map[int]store.ScheduleEntry
	// FormerNames is lane -> the school's name at the time, set only by
	// WithSchools (renamed schools, when a school list is configured).
	FormerNames                 map[int]string
	Rows                        []Row
	ApprovedAt, SourceUpdatedAt time.Time
	LaneMapHash, Revision       string
}

// BuildView joins every approved or cancelled race in fin against sch
// (store.CanPublish), in ascending race order. A race with no schedule
// entry, or neither approved nor cancelled, is left out entirely - there is
// nothing publish-ready about it yet. A cancelled race carries its
// cancellation and no results, whatever timing finish.json still holds.
func BuildView(sch *store.Schedule, fin *store.FinishLog) []PublishableRace {
	if sch == nil || fin == nil {
		return nil
	}

	schedule := make(map[int]store.ScheduleRace, len(sch.Races))
	for _, race := range sch.Races {
		schedule[race.RaceNumber] = race
	}
	regattaKey := store.RegattaKey(sch.Name, sch.Date)

	var out []PublishableRace
	for n, res := range fin.Races {
		if !store.CanPublish(res) {
			continue
		}
		sr, ok := schedule[n]
		if !ok {
			continue // race removed/renamed since approval - nothing to join against
		}

		var approvedAt time.Time
		if res.ApprovedAt != nil {
			approvedAt = *res.ApprovedAt
		}

		pr := scheduledRace(sr, regattaKey)
		if res.Cancelled != nil {
			c := *res.Cancelled
			pr.Cancelled = &c
			pr.Rows = []Row{}
		} else {
			pr.WinningTime = res.WinningTime
			pr.Rows = joinRows(res.Rows, sr.Lanes)
			pr.ApprovedAt = approvedAt
			pr.LaneMapHash = res.LaneMapHash
		}
		pr.SourceUpdatedAt = res.UpdatedAt
		pr.Note = res.Note
		pr.Revision = Revision(pr)
		out = append(out, pr)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].RaceNumber < out[j].RaceNumber })
	return out
}

// ScheduleView returns every race on sch, in ascending race order, with only
// its schedule fields set - no Rows, no Revision. It is the skeleton a
// grid-shaped destination lays out before filling in the races BuildView
// returns, so an unraced or unapproved race still gets its (empty) place.
func ScheduleView(sch *store.Schedule) []PublishableRace {
	if sch == nil {
		return nil
	}
	regattaKey := store.RegattaKey(sch.Name, sch.Date)
	out := make([]PublishableRace, 0, len(sch.Races))
	for _, sr := range sch.Races {
		out = append(out, scheduledRace(sr, regattaKey))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RaceNumber < out[j].RaceNumber })
	return out
}

// scheduledRace fills the schedule-side fields of a PublishableRace - shared
// by BuildView and ScheduleView so the two never disagree on them.
func scheduledRace(sr store.ScheduleRace, regattaKey string) PublishableRace {
	return PublishableRace{
		RaceNumber:    sr.RaceNumber,
		Title:         raceTitle(sr),
		RegattaKey:    regattaKey,
		ScheduledTime: sr.ScheduledTime,
		BoatClass:     sr.BoatClass,
		FlightInfo:    sr.FlightInfo,
		Progression:   sr.Progression,
		Lanes:         sr.Lanes,
	}
}

// raceTitle is the published title, reader.RaceData.PublishedTitle ("Race N -
// class - flight"): the form every published file and the archive carry, and
// what publish.Revision fingerprints. The app's own windows use RaceTitle.
func raceTitle(sr store.ScheduleRace) string {
	rd := reader.RaceData{RaceNumber: sr.RaceNumber, BoatClass: sr.BoatClass, FlightInfo: sr.FlightInfo}
	return rd.PublishedTitle()
}

// joinRows maps each LapRow to a Row, filling School/AdditionalInfo from the
// schedule's lane map when the lane has an entry there (a row-level join
// miss - e.g. an unassigned Lane == 0, or a lane no longer on the schedule -
// leaves them empty, but the row itself is still included: its place/time
// are still real data).
func joinRows(rows []store.LapRow, lanes map[int]store.ScheduleEntry) []Row {
	out := make([]Row, 0, len(rows))
	for _, lr := range rows {
		row := Row{Place: lr.Place, Split: lr.Split, Time: lr.Time}
		if lr.Lane != 0 {
			row.Lane = strconv.Itoa(lr.Lane)
			if e, ok := lanes[lr.Lane]; ok {
				row.School = e.SchoolName
				row.AdditionalInfo = e.AdditionalInfo
			}
		}
		out = append(out, row)
	}
	return out
}

// Revision hashes only the fields a reader would see - place/lane/school/
// split/time per row (in stable lane order, so out-of-order input rows still hash
// identically), plus winningTime and title, and the race's progression and
// note, its cancellation (reason and note) and each lane's status, seed and
// athletes. An incidental write that
// changes nothing visible (e.g. UpdatedAt alone) must not move it. The later
// fields are hashed only when a race has any, so a race without them keeps
// the revision it had before they were published.
func Revision(pr PublishableRace) string {
	rows := append([]Row(nil), pr.Rows...)
	sort.Slice(rows, func(i, j int) bool { return laneSortKey(rows[i].Lane) < laneSortKey(rows[j].Lane) })

	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%s\x1d", pr.Title, pr.WinningTime)
	for _, row := range rows {
		fmt.Fprintf(&b, "%s\x1e%s\x1e%s\x1e%s\x1e%s\x1d", row.Place, row.Lane, row.School, row.Split, row.Time)
	}
	if extra := revisionExtras(pr); extra != "" {
		b.WriteString("\x1c" + extra)
	}
	if c := pr.Cancelled; c != nil {
		fmt.Fprintf(&b, "\x1bcancelled\x1e%s\x1e%s", c.Reason, c.Note)
	}
	return filesystem.HashBytes([]byte(b.String()))[:16]
}

// revisionExtras is the race's progression and note and each lane's status,
// seed and athletes, in lane order - empty when the race has none of them.
func revisionExtras(pr PublishableRace) string {
	var b strings.Builder
	lanes := make([]int, 0, len(pr.Lanes))
	for lane, e := range pr.Lanes {
		if e.Status != store.StatusOK || e.Seed != nil || e.Athletes != "" {
			lanes = append(lanes, lane)
		}
	}
	if pr.Progression == "" && pr.Note == "" && len(lanes) == 0 {
		return ""
	}
	sort.Ints(lanes)
	fmt.Fprintf(&b, "%s\x1e%s\x1d", pr.Progression, pr.Note)
	for _, lane := range lanes {
		e := pr.Lanes[lane]
		seed := ""
		if e.Seed != nil {
			seed = strconv.Itoa(*e.Seed)
		}
		fmt.Fprintf(&b, "%d\x1e%s\x1e%s\x1e%s\x1d", lane, e.Status, seed, e.Athletes)
	}
	return b.String()
}

// laneSortKey parses a Row's display Lane back to its numeric sort order; a
// blank (unassigned) lane sorts first, matching its "no lane" meaning.
func laneSortKey(lane string) int {
	n, err := strconv.Atoi(lane)
	if err != nil {
		return 0
	}
	return n
}

// RenderText produces the plaintext table every content persona's own
// render (clipboard, file, or the basis for an exporter-rendered image)
// starts from - the "Target artifact" in future-result-driven-persona.md.
func RenderText(r PublishableRace) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s Results\n", r.Title)
	for _, row := range r.Rows {
		school := row.School
		if school == "" {
			school = "—"
		}
		fmt.Fprintf(&b, "%s - %s %s\n", row.Place, school, row.Time)
	}
	return b.String()
}

// IsStale reports whether pr has changed since it was last published, per
// published - the {raceNumber: Revision} map a content persona keeps of what
// it last rendered (race-state-machine.md).
func IsStale(published map[int]string, pr PublishableRace) bool {
	return published[pr.RaceNumber] != Revision(pr)
}
