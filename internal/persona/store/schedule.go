package store

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"github.com/comagnaw/regattaClock/internal/applog"
	"github.com/comagnaw/regattaClock/internal/filesystem"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/reader"
)

// Schedule is the slim race program the director owns and every persona reads.
// It carries regatta metadata and lane assignments only - no places, splits,
// times, or approval flags. Those belong to the finish timer in finish.json
// (schedule-data-model.md).
type Schedule struct {
	Name   string
	Date   string
	Origin Origin
	Races  []ScheduleRace
}

// Origin describes where the schedule was ingested from, for the director's
// reload-detection (persona-plan.md section 3b). It mirrors reader.SourceInfo
// without coupling store to reader.
type Origin struct {
	Type string // "excel"
	URI  string // source path or identifier
	Hash string // origin fingerprint at the last accepted load
}

// ScheduleRace is one race's schedule row.
type ScheduleRace struct {
	RaceNumber    int
	ScheduledTime string
	BoatClass     string
	FlightInfo    string
	BoatCount     int
	Lanes         map[int]ScheduleEntry // lane number (1-6) -> entry
	// Progression is the advancement rule as the Heat Sheet prints it ("3 to
	// Semi Finals"); empty when none (docs/features/heat-sheet-metadata.md).
	Progression string `json:",omitempty"`
}

// ScheduleEntry is one lane's schedule assignment.
type ScheduleEntry struct {
	SchoolName     string
	AdditionalInfo string
	Status         ScheduleEntryStatus
	// The data in the Heat Sheet's info and third rows, as printed
	// (reader.RaceEntry.parseInfo); AdditionalInfo keeps the full info text.
	Seed       *int   `json:",omitempty"`
	Athletes   string `json:",omitempty"`
	SourceHeat string `json:",omitempty"`
	EntryEvent string `json:",omitempty"`
}

// Info is the entry's Info for a regatta audience in a race of class
// raceClass - reader.EntryInfo: the seed, then the printed info without the
// noise and the race's own class, then the rowers' names. Used by the
// Streamer's on-air windows and the published web results; display only.
func (e ScheduleEntry) Info(raceClass string) string {
	return reader.EntryInfo(raceClass, reader.RaceEntry{
		SchoolName: e.SchoolName, AdditionalInfo: e.AdditionalInfo, Seed: e.Seed, Athletes: e.Athletes,
	})
}

// ScheduleEntryStatus is a lane's status at schedule time - not a finish-time
// result (DNF/DNS/DQ/NJ/REL live in finish.json's domain, per this package's
// "one attribute, one writer" principle - schedule-data-model.md). A small,
// store-owned vocabulary, not a reuse of internal/regattacentral.LaneStatus:
// that enum models RegattaCentral's own post-race ResultStatusType and is a
// separate concern to reconcile later. Scratched and Exhibition are wired
// up; an exhibition boat races but takes no place.
type ScheduleEntryStatus string

const (
	StatusOK         ScheduleEntryStatus = ""
	StatusScratched  ScheduleEntryStatus = "SCR"
	StatusExhibition ScheduleEntryStatus = "EXH"
)

// ScheduleFromRegattaData projects a freshly imported RegattaData onto the slim
// schedule that is persisted: regatta metadata, lane assignments, class and
// flight only. Places, splits, times, approval flags, and the raw Excel grid
// are dropped - the finish timer owns those in finish.json
// (schedule-data-model.md).
//
// It lives here rather than in internal/regatta so every producer of a
// schedule - the RD's import and the sample-regatta generator
// (docs/features/testing/sample-regatta.md) - projects it identically.
func ScheduleFromRegattaData(rd *reader.RegattaData) *Schedule {
	sch := &Schedule{
		Name: rd.Name,
		Date: rd.Date,
		Origin: Origin{
			Type: rd.Type,
			URI:  rd.URI,
			Hash: rd.Hash,
		},
		Races: make([]ScheduleRace, 0, len(rd.Races)),
	}

	for _, race := range rd.Races {
		out := ScheduleRace{
			RaceNumber:    race.RaceNumber,
			ScheduledTime: race.ScheduledTime,
			BoatClass:     race.BoatClass,
			FlightInfo:    race.FlightInfo,
			BoatCount:     race.BoatCount,
			Lanes:         make(map[int]ScheduleEntry, len(race.Lanes)),
			Progression:   race.Progression,
		}
		for lane, entry := range race.Lanes {
			out.Lanes[lane] = ScheduleEntry{
				SchoolName:     entry.SchoolName,
				AdditionalInfo: entry.AdditionalInfo,
				Status:         ScheduleEntryStatus(entry.Status),
				Seed:           entry.Seed,
				Athletes:       entry.Athletes,
				SourceHeat:     entry.SourceHeat,
				EntryEvent:     entry.EntryEvent,
			}
		}
		sch.Races = append(sch.Races, out)
	}
	return sch
}

// Key returns the RegattaKey for this schedule.
func (s *Schedule) Key() string { return RegattaKey(s.Name, s.Date) }

// ContentHash is a canonical fingerprint of the schedule's meaningful payload -
// name, date, and every race's number, scheduled time, class, flight, boat
// count, advancement rule, ordered lane assignments and each lane's seed,
// athletes, source heat, entry event and status - excluding Origin metadata. Two schedules with the same
// ContentHash describe the same regatta program regardless of which workbook
// (or workbook save) produced them; the Regatta Director's origin-refresh
// detector compares this, not the Excel file hash (persona-plan.md 3b).
func (s *Schedule) ContentHash() string {
	races := append([]ScheduleRace(nil), s.Races...)
	sort.Slice(races, func(i, j int) bool { return races[i].RaceNumber < races[j].RaceNumber })

	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%s\x1d", s.Name, s.Date)
	for _, r := range races {
		fmt.Fprintf(&b, "%d\x1e%s\x1e%s\x1e%s\x1e%d\x1e%s\x1e%s\x1d",
			r.RaceNumber, r.ScheduledTime, r.BoatClass, r.FlightInfo, r.BoatCount, r.LaneMapHash(), r.Progression)
		lanes := make([]int, 0, len(r.Lanes))
		for lane := range r.Lanes {
			lanes = append(lanes, lane)
		}
		sort.Ints(lanes)
		for _, lane := range lanes {
			e := r.Lanes[lane]
			seed := ""
			if e.Seed != nil {
				seed = strconv.Itoa(*e.Seed)
			}
			fmt.Fprintf(&b, "%d\x1e%s\x1e%s\x1e%s\x1e%s\x1e%s\x1f", lane, seed, e.Athletes, e.SourceHeat, e.EntryEvent, e.Status)
		}
	}
	return filesystem.HashBytes([]byte(b.String()))[:16]
}

// LaneMapHash is a stable fingerprint of one race's lane assignments: the race
// number plus each lane's school, additional info, and status, in ascending
// lane order - a scratch (Status: StatusScratched) is covered by this, same
// as any other lane-content change. BoatClass and FlightInfo are deliberately
// excluded - they change the race title, not which boat is in which lane, and
// do not invalidate an approved order of finish. So are an exhibition status
// and the info row's parsed parts (seed, athletes, ...): they are read from
// AdditionalInfo, which is already covered, and leaving them out means a
// schedule saved before they were read hashes the same - an upgrade marks
// no committed result stale.
//
// Stamped onto a RaceResult when it is written (RaceResult.LaneMapHash) so a
// later schedule change to the lane map is detectable after the fact, including
// across an app restart (persona-plan.md 3c). Mirrors RegattaKey: canonical
// bytes through filesystem.HashBytes, truncated to 12 hex characters.
func (r ScheduleRace) LaneMapHash() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d\x1f", r.RaceNumber)

	lanes := make([]int, 0, len(r.Lanes))
	for lane := range r.Lanes {
		lanes = append(lanes, lane)
	}
	sort.Ints(lanes)
	for _, lane := range lanes {
		e := r.Lanes[lane]
		status := e.Status
		if status == StatusExhibition {
			status = StatusOK
		}
		fmt.Fprintf(&b, "%d\x1e%s\x1e%s\x1e%s\x1f", lane, e.SchoolName, e.AdditionalInfo, status)
	}
	return filesystem.HashBytes([]byte(b.String()))[:12]
}

// LoadSchedule reads director/regattaSchedule.json. A missing file returns an
// error satisfying errors.Is(err, fs.ErrNotExist), which the caller treats as a
// normal first run; a file that does not parse returns ErrCorrupt.
func LoadSchedule(s persona.Session) (*Schedule, error) {
	path := s.SchedulePath()
	var sch Schedule
	if err := loadJSON(path, &sch); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			applog.Error("schedule load failed", "component", "store", "file", path, "err", err)
		}
		return nil, err
	}
	applog.Info("schedule hydrated", "component", "store", "file", path, "races", len(sch.Races))
	return &sch, nil
}

// SaveSchedule atomically writes the schedule to director/regattaSchedule.json,
// creating director/ if needed.
func SaveSchedule(s persona.Session, sch *Schedule) error {
	if s.Role != persona.RoleDirector {
		return ErrWrongPersona
	}
	path := s.SchedulePath()
	if err := saveJSONAtomic(path, sch); err != nil {
		applog.Error("schedule write failed", "component", "store", "file", path, "err", err)
		return err
	}
	applog.Info("schedule written", "component", "store", "file", path, "races", len(sch.Races))
	return nil
}
