package hsc

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Write-ins are a break-glass step: a team that can't enter through
// RegattaCentral, but has told the HSC it is committed to racing, is entered
// by hand. A write-in is kept in the draft's settings - a new download
// replaces the download, while settings carry through downloads, versions,
// New and Save As - with a negative entry id, so it never collides with
// RegattaCentral's. It joins its event whenever the draft is made (Entries),
// so seeding, heats, lanes, rankings, marks and the export treat it as any
// crew. It has no crew list: no hot docks are found for it, and it isn't in
// the athlete count; a shared hull is the override.

// WriteIn is an entry the HSC made by hand: its school as typed or picked,
// the stroke ("I. Surname"), and a boat letter when the school has two or
// more boats in the event.
type WriteIn struct {
	ID      int    `json:"id"` // negative
	EventID int    `json:"eventId"`
	School  string `json:"school"`
	Stroke  string `json:"stroke,omitempty"`
	Boat    string `json:"boat,omitempty"`
}

// ErrNoEvent is returned for a write-in to an event the regatta doesn't have.
var ErrNoEvent = errors.New("hsc: the regatta has no such event")

// IsWriteIn reports whether an entry id is a write-in's.
func IsWriteIn(id int) bool { return id < 0 }

// Entries is the regatta as the draft is made from it: RegattaCentral's
// download with each write-in joined to its event, after RC's entries.
func (f *File) Entries() Regatta {
	r := f.Regatta
	if len(f.Settings.WriteIns) == 0 {
		return r
	}
	r.Events = slices.Clone(r.Events)
	for i := range r.Events {
		ev := &r.Events[i]
		for _, w := range f.Settings.WriteIns {
			if w.EventID == ev.ID {
				ev.Entries = append(slices.Clone(ev.Entries), Entry{
					ID: w.ID, EventID: w.EventID, School: w.School, Stroke: w.Stroke, Boat: w.Boat,
				})
			}
		}
	}
	return r
}

// AddWriteIn writes in an entry for event eventID and returns its id. A
// placement that follows the settings is left for the caller to build
// again; a kept one gets the new boat in Unplaced, for the HSC to place, so
// no hand edit is lost. list names the school as the sheet prints it.
func (f *File) AddWriteIn(eventID int, school, stroke, boat string, list *schools.List) (int, error) {
	school, stroke, boat = strings.TrimSpace(school), strings.TrimSpace(stroke), strings.ToUpper(strings.TrimSpace(boat))
	if school == "" {
		return 0, fmt.Errorf("hsc: a write-in needs a school")
	}
	if !f.hasEvent(eventID) {
		return 0, ErrNoEvent
	}
	id := min(-1, f.Settings.LastWriteIn-1) // never one given out before
	for _, w := range f.Settings.WriteIns {
		id = min(id, w.ID-1)
	}
	f.Settings.LastWriteIn = id
	f.Settings.WriteIns = append(f.Settings.WriteIns, WriteIn{ID: id, EventID: eventID, School: school, Stroke: stroke, Boat: boat})
	if f.Placed != nil && !f.Placed.Auto {
		f.Placed.Unplaced = append(f.Placed.Unplaced, Lane{EntryID: id, School: sheetSchool(school, list), Rower: stroke})
	}
	return id, nil
}

// EditWriteIn changes a write-in's school, stroke and boat letter, here and
// wherever it is placed.
func (f *File) EditWriteIn(id int, school, stroke, boat string, list *schools.List) error {
	school, stroke, boat = strings.TrimSpace(school), strings.TrimSpace(stroke), strings.ToUpper(strings.TrimSpace(boat))
	if school == "" {
		return fmt.Errorf("hsc: a write-in needs a school")
	}
	i := f.writeIn(id)
	if i < 0 {
		return fmt.Errorf("hsc: there is no write-in %d", id)
	}
	w := &f.Settings.WriteIns[i]
	w.School, w.Stroke, w.Boat = school, stroke, boat
	f.eachLane(id, func(l *Lane) { l.School, l.Rower = sheetSchool(school, list), stroke })
	return nil
}

// RemoveWriteIn deletes a write-in: from the settings, with its ranking and
// marks, and from the placement - its lane left empty, or taken off
// Unplaced.
func (f *File) RemoveWriteIn(id int) error {
	i := f.writeIn(id)
	if i < 0 {
		return fmt.Errorf("hsc: there is no write-in %d", id)
	}
	f.Settings.WriteIns = slices.Delete(f.Settings.WriteIns, i, i+1)
	delete(f.Settings.Seeds, id)
	delete(f.Settings.Boats, id)
	delete(f.Settings.Exhibition, id)
	delete(f.Settings.Scratched, id)
	// Off Unplaced first: eachLane visits Unplaced too, and a lane it has
	// emptied can no longer be found by its id.
	if f.Placed != nil {
		f.Placed.Unplaced = slices.DeleteFunc(f.Placed.Unplaced, func(l Lane) bool { return l.EntryID == id })
	}
	f.eachLane(id, func(l *Lane) { *l = Lane{} })
	return nil
}

// WriteInMatches are the write-ins RegattaCentral seems to have now: an RC
// entry of the same school (as the sheet prints it) in the same event, not
// scratched. The team entered after all; the write-in should go.
func (f *File) WriteInMatches(list *schools.List) []int {
	var out []int
	for _, w := range f.Settings.WriteIns {
		want := strings.ToLower(sheetSchool(w.School, list))
		for _, ev := range f.Regatta.Events {
			if ev.ID != w.EventID {
				continue
			}
			for _, e := range ev.Entries {
				if !e.Scratched && strings.ToLower(sheetSchool(e.School, list)) == want {
					out = append(out, w.ID)
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (f *File) hasEvent(id int) bool {
	for _, ev := range f.Regatta.Events {
		if ev.ID == id {
			return true
		}
	}
	return false
}

func (f *File) writeIn(id int) int {
	for i, w := range f.Settings.WriteIns {
		if w.ID == id {
			return i
		}
	}
	return -1
}

// eachLane calls do on every placed lane holding entry id.
func (f *File) eachLane(id int, do func(*Lane)) {
	if f.Placed == nil {
		return
	}
	for r := range f.Placed.Races {
		for l := range f.Placed.Races[r].Lanes {
			if f.Placed.Races[r].Lanes[l].EntryID == id {
				do(&f.Placed.Races[r].Lanes[l])
			}
		}
	}
	for l := range f.Placed.Unplaced {
		if f.Placed.Unplaced[l].EntryID == id {
			do(&f.Placed.Unplaced[l])
		}
	}
}

// sheetSchool is a school as the sheet prints it: the school list's name
// when it knows it, else as written.
func sheetSchool(name string, list *schools.List) string {
	if list != nil {
		if m := list.Match(name); m.Known {
			return m.School
		}
	}
	return name
}
