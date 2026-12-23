package hsc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Lanes is the number of lanes a heat sheet race has.
const Lanes = 6

// laneOrder is the order boats fill a race's lanes: from the middle out, so
// the best seed takes lane 3, the next lane 4, then 2, 5, 1 and 6. This is the
// pattern the RD's own seeded heat sheets follow (hsc-rc-data-mapping.md).
var laneOrder = [Lanes]int{3, 4, 2, 5, 1, 6}

// Options shape a draft. The zero value is valid: RC's school names as
// written, no seeds, no start times, split events labelled "Flight".
type Options struct {
	// Schools is the HSC's school list. An RC name it knows (by name or
	// alias) is written as the list's school name; one it doesn't know is
	// written as RC has it and reported in Notes.UnknownSchools. Nil writes
	// every RC name as is.
	Schools *schools.List

	// Seeds maps an RC entry id to its seed (1 is the best), from the
	// coaches' rankings the HSC operator enters. Seeds start blank: an entry
	// without one is placed after every seeded entry in its event.
	Seeds map[int]int

	// FirstStart is the first race's start, 24-hour "HH:MM". Empty leaves
	// every race's time blank for the RD to fill in.
	FirstStart string
	// Spacing is the time between race starts. Needed with FirstStart.
	Spacing time.Duration

	// SplitLabel names the races of an event with more boats than lanes:
	// "Flight" gives "Flight 1", "Flight 2". Empty means "Flight".
	SplitLabel string
}

// Draft is a heat sheet built from RC: one or more races per event, in RC's
// event order, numbered from 1.
type Draft struct {
	Name  string
	Date  time.Time
	Races []Race
	Notes Notes
}

// Race is one block of the heat sheet.
type Race struct {
	Number int
	Time   string // 24-hour "HH:MM", or empty
	Class  string // boat class, e.g. "W-Jr-1x"
	Flight string // "Flight 2" for a split event, else empty
	// Lanes holds lanes 1-6 at Lanes[1] to Lanes[6]; Lanes[0] is unused.
	Lanes [Lanes + 1]Lane
}

// Boats is the number of lanes with a boat in them.
func (r Race) Boats() int {
	n := 0
	for _, l := range r.Lanes[1:] {
		if !l.Empty() {
			n++
		}
	}
	return n
}

// Lane is one boat in a race. Its three fields are the lane's three rows on
// the sheet.
type Lane struct {
	// EntryID is the RC entry the boat came from. Not written to the sheet
	// yet: tracing boats back to RC after the RD edits the sheet is step 2
	// of the proof of concept.
	EntryID int
	School  string // row 1: the school
	Info    string // row 2: the seed, when there is one
	Rower   string // row 3: the stroke, "I. Surname"
}

// Empty reports whether no boat is in the lane.
func (l Lane) Empty() bool { return l.School == "" && l.Info == "" && l.Rower == "" }

// Notes is what the HSC operator should know about a draft: things the draft
// left out or couldn't resolve. None of it stops a draft being written.
type Notes struct {
	// UnknownSchools are RC organisation names the school list doesn't
	// know, sorted. Each is on the sheet as RC wrote it; adding it as an
	// alias in the school list fixes the next draft.
	UnknownSchools []string
	// Scratched are entries RC marks scratched, left off the sheet.
	Scratched []NotedEntry
	// EmptyEvents are events with no entries left to race, left off the
	// sheet. Boat classes, in RC's event order.
	EmptyEvents []string
	// UnknownSeeds are seeded entry ids the regatta doesn't have (or has
	// only as scratched), sorted. Their seeds were ignored.
	UnknownSeeds []int
	// SingleBoatRaces are the numbers of races with only one boat. The RD
	// usually merges such an event into a compatible race; the draft leaves
	// that to them.
	SingleBoatRaces []int
}

// NotedEntry identifies an entry in Notes the way the sheet would show it.
type NotedEntry struct {
	EntryID int
	Class   string
	School  string
	Stroke  string
}

// Build drafts a heat sheet from an RC regatta.
func Build(r Regatta, opts Options) (Draft, error) {
	var start time.Time
	if opts.FirstStart != "" {
		t, err := time.Parse("15:04", strings.TrimSpace(opts.FirstStart))
		if err != nil {
			return Draft{}, fmt.Errorf("hsc: first start %q is not a 24-hour HH:MM time", opts.FirstStart)
		}
		if opts.Spacing <= 0 {
			return Draft{}, fmt.Errorf("hsc: a first start needs a spacing between races")
		}
		start = t
	}
	label := opts.SplitLabel
	if label == "" {
		label = "Flight"
	}

	d := Draft{Name: r.Name, Date: r.Date}
	unknown := map[string]bool{}
	seedUsed := map[int]bool{}
	school := func(rcName string) string {
		if opts.Schools == nil || rcName == "" {
			return rcName
		}
		if m := opts.Schools.Match(rcName); m.Known {
			return m.School
		}
		unknown[rcName] = true
		return rcName
	}

	for _, ev := range r.Events {
		var racing []Entry
		for _, e := range ev.Entries {
			if e.Scratched {
				d.Notes.Scratched = append(d.Notes.Scratched, NotedEntry{
					EntryID: e.ID, Class: ev.Class, School: school(e.School), Stroke: e.Stroke,
				})
				continue
			}
			racing = append(racing, e)
		}
		if len(racing) == 0 {
			d.Notes.EmptyEvents = append(d.Notes.EmptyEvents, ev.Class)
			continue
		}

		// Seeded entries first, best seed first; then the unseeded in RC's
		// order. Dealing them round the event's races spreads the seeds:
		// seed 1 to the first race, seed 2 to the second, and so on.
		sort.SliceStable(racing, func(i, j int) bool {
			si, iok := opts.Seeds[racing[i].ID]
			sj, jok := opts.Seeds[racing[j].ID]
			switch {
			case iok && jok:
				return si < sj
			case iok != jok:
				return iok
			}
			return false
		})
		races := (len(racing) + Lanes - 1) / Lanes
		block := make([]Race, races)
		for i := range block {
			block[i].Class = ev.Class
			if races > 1 {
				block[i].Flight = fmt.Sprintf("%s %d", label, i+1)
			}
		}
		for i, e := range racing {
			lane := Lane{EntryID: e.ID, School: school(e.School), Rower: e.Stroke}
			if s, ok := opts.Seeds[e.ID]; ok {
				lane.Info = strconv.Itoa(s)
				seedUsed[e.ID] = true
			}
			block[i%races].Lanes[laneOrder[i/races]] = lane
		}
		d.Races = append(d.Races, block...)
	}

	for i := range d.Races {
		d.Races[i].Number = i + 1
		if !start.IsZero() {
			d.Races[i].Time = start.Add(time.Duration(i) * opts.Spacing).Format("15:04")
		}
		if d.Races[i].Boats() == 1 {
			d.Notes.SingleBoatRaces = append(d.Notes.SingleBoatRaces, d.Races[i].Number)
		}
	}

	for name := range unknown {
		d.Notes.UnknownSchools = append(d.Notes.UnknownSchools, name)
	}
	sort.Strings(d.Notes.UnknownSchools)
	for id := range opts.Seeds {
		if !seedUsed[id] {
			d.Notes.UnknownSeeds = append(d.Notes.UnknownSeeds, id)
		}
	}
	sort.Ints(d.Notes.UnknownSeeds)
	return d, nil
}
