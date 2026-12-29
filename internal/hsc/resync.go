package hsc

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Re-sync: bringing a new RegattaCentral download into a draft the HSC has
// already worked on. The draft keeps the download it was made from
// (File.Regatta); Changes compares a new one with it, entry by entry by RC's
// entry id, and Resync applies the changes the HSC accepts - one by one -
// keeping their rankings, marks, write-ins and hand edits. A change left
// out stays as the draft has it and shows again at the next check: the
// draft's download takes only what was accepted.

// ChangeKind is what changed in RegattaCentral.
type ChangeKind int

const (
	ChangeAdded      ChangeKind = iota // a new entry
	ChangeWithdrawn                    // scratched in RC, or gone
	ChangeMoved                        // in another event now
	ChangeStroke                       // a new stroke
	ChangeSchool                       // the school RC names changed
	ChangeBoat                         // a new boat letter
	ChangeCrew                         // a changed crew list (hot docks)
	ChangeEventAdded                   // a new event, with its entries
	ChangeEventGone                    // an event gone: its entries left off
	ChangeRegatta                      // the regatta's name, dates or venue
)

// Change is one difference between the draft's download and a new one.
// EntryID and EventID say what it is about (EventID the entry's event in
// the new download, or the event added or gone); Was and Now describe it
// for the review.
type Change struct {
	Kind    ChangeKind
	EntryID int
	EventID int
	Class   string // the event's class, for the review
	School  string // the entry's school, as RC names it
	Was     string
	Now     string
}

// Changes lists how download next differs from the draft's own, in event
// order, then entry order. Write-ins aren't RC's and aren't compared.
func (f *File) Changes(next Regatta) []Change {
	old := f.Regatta
	type at struct {
		ev    *Event
		entry Entry
	}
	index := func(r Regatta) map[int]at {
		m := map[int]at{}
		for i := range r.Events {
			for _, e := range r.Events[i].Entries {
				m[e.ID] = at{&r.Events[i], e}
			}
		}
		return m
	}
	was, now := index(old), index(next)
	oldEvents := map[int]*Event{}
	for i := range old.Events {
		oldEvents[old.Events[i].ID] = &old.Events[i]
	}
	newEvents := map[int]bool{}
	for _, ev := range next.Events {
		newEvents[ev.ID] = true
	}

	var out []Change
	if old.Name != next.Name || !old.Date.Equal(next.Date) || old.Venue != next.Venue || old.Days != next.Days {
		out = append(out, Change{Kind: ChangeRegatta, Was: regattaLine(old), Now: regattaLine(next)})
	}
	for i := range next.Events {
		ev := &next.Events[i]
		if oldEvents[ev.ID] == nil {
			out = append(out, Change{Kind: ChangeEventAdded, EventID: ev.ID, Class: ev.Class, Now: fmt.Sprint(racingCount(*ev))})
			continue
		}
		for _, e := range ev.Entries {
			p, ok := was[e.ID]
			base := Change{EntryID: e.ID, EventID: ev.ID, Class: ev.Class, School: e.School}
			switch {
			case !ok:
				if !e.Scratched {
					out = append(out, withKind(base, ChangeAdded, "", e.Stroke))
				}
				continue
			case e.Scratched && !p.entry.Scratched:
				out = append(out, withKind(base, ChangeWithdrawn, "", ""))
				continue
			case e.Scratched:
				continue // scratched before, and still
			case p.entry.Scratched:
				out = append(out, withKind(base, ChangeAdded, "", e.Stroke)) // back in
				continue
			case p.ev.ID != ev.ID:
				out = append(out, withKind(base, ChangeMoved, p.ev.Class, ev.Class))
			}
			if p.entry.Stroke != e.Stroke {
				out = append(out, withKind(base, ChangeStroke, p.entry.Stroke, e.Stroke))
			}
			if p.entry.School != e.School {
				out = append(out, withKind(base, ChangeSchool, p.entry.School, e.School))
			}
			if p.entry.Boat != e.Boat {
				out = append(out, withKind(base, ChangeBoat, p.entry.Boat, e.Boat))
			}
			if !slices.Equal(sortedCopy(p.entry.Crew), sortedCopy(e.Crew)) {
				out = append(out, withKind(base, ChangeCrew, "", ""))
			}
		}
	}
	// Gone: an entry the draft had, racing, that the new download hasn't;
	// an event it hasn't at all.
	for i := range old.Events {
		ev := &old.Events[i]
		if !newEvents[ev.ID] {
			out = append(out, Change{Kind: ChangeEventGone, EventID: ev.ID, Class: ev.Class, Was: fmt.Sprint(racingCount(*ev))})
			continue
		}
		for _, e := range ev.Entries {
			if _, ok := now[e.ID]; !ok && !e.Scratched {
				out = append(out, Change{Kind: ChangeWithdrawn, EntryID: e.ID, EventID: ev.ID, Class: ev.Class, School: e.School})
			}
		}
	}
	return out
}

func withKind(c Change, k ChangeKind, was, now string) Change {
	c.Kind, c.Was, c.Now = k, was, now
	return c
}

func sortedCopy(ids []int) []int {
	out := slices.Clone(ids)
	sort.Ints(out)
	return out
}

func regattaLine(r Regatta) string {
	parts := []string{r.Name}
	if !r.Date.IsZero() {
		parts = append(parts, r.Date.Format("Jan 2, 2006"))
	}
	if r.Venue != "" {
		parts = append(parts, r.Venue)
	}
	return strings.Join(parts, ", ")
}

func racingCount(ev Event) int {
	n := 0
	for _, e := range ev.Entries {
		if !e.Scratched {
			n++
		}
	}
	return n
}

// Resync applies the accepted changes - each one of those Changes(next)
// gave - to the draft: its download takes them, and a placed draft follows.
// A draft that follows its settings is left for the caller to build again.
// In a kept one an added entry, or one moved to another event, waits in
// Unplaced; a withdrawn one, or one whose event is gone, is left off as any
// RC scratch is (its lane emptied); a new stroke or school is written on
// its lane. list names schools as the sheet prints them.
func (f *File) Resync(next Regatta, accepted []Change, list *schools.List, at time.Time) {
	ref := f.Regatta
	ref.Events = cloneEvents(ref.Events)
	find := func(evID int) *Event {
		for i := range ref.Events {
			if ref.Events[i].ID == evID {
				return &ref.Events[i]
			}
		}
		return nil
	}
	entryOf := func(r Regatta, evID, id int) (Entry, bool) {
		for _, ev := range r.Events {
			if ev.ID != evID {
				continue
			}
			for _, e := range ev.Entries {
				if e.ID == id {
					return e, true
				}
			}
		}
		return Entry{}, false
	}
	// drop takes entry id out of whichever event holds it in the reference.
	drop := func(id int) {
		for i := range ref.Events {
			ref.Events[i].Entries = slices.DeleteFunc(ref.Events[i].Entries, func(e Entry) bool { return e.ID == id })
		}
	}
	setEntry := func(evID int, e Entry) {
		if ev := find(evID); ev != nil {
			for i := range ev.Entries {
				if ev.Entries[i].ID == e.ID {
					ev.Entries[i] = e
					return
				}
			}
			ev.Entries = append(ev.Entries, e)
		}
	}
	kept := f.Placed != nil && !f.Placed.Auto
	unplace := func(id int) { // off its lane, onto Unplaced
		var lane Lane
		f.eachLane(id, func(l *Lane) {
			if l.EntryID == id {
				lane = *l
				*l = Lane{}
			}
		})
		if lane.EntryID == 0 {
			return
		}
		f.Placed.Unplaced = slices.DeleteFunc(f.Placed.Unplaced, func(l Lane) bool { return l.EntryID == id })
		f.Placed.Unplaced = append(f.Placed.Unplaced, lane)
	}
	leaveOff := func(id int) {
		f.eachLane(id, func(l *Lane) { *l = Lane{} })
		if f.Placed != nil {
			f.Placed.Unplaced = slices.DeleteFunc(f.Placed.Unplaced, func(l Lane) bool { return l.EntryID == id })
		}
	}
	waitUnplaced := func(e Entry) {
		f.Placed.Unplaced = append(f.Placed.Unplaced, Lane{EntryID: e.ID, School: sheetSchool(e.School, list), Rower: e.Stroke})
	}

	for _, c := range accepted {
		switch c.Kind {
		case ChangeRegatta:
			ref.Name, ref.Date, ref.Venue, ref.Host, ref.Days = next.Name, next.Date, next.Venue, next.Host, next.Days
		case ChangeEventAdded:
			for _, ev := range next.Events {
				if ev.ID == c.EventID {
					ref.Events = append(ref.Events, ev)
					if kept {
						for _, e := range ev.Entries {
							if !e.Scratched {
								waitUnplaced(e)
							}
						}
					}
				}
			}
		case ChangeEventGone:
			if ev := find(c.EventID); ev != nil {
				for i := range ev.Entries {
					ev.Entries[i].Scratched = true
					if kept {
						leaveOff(ev.Entries[i].ID)
					}
				}
			}
		case ChangeAdded:
			if e, ok := entryOf(next, c.EventID, c.EntryID); ok {
				drop(e.ID) // back in after a scratch: one copy
				setEntry(c.EventID, e)
				if kept {
					waitUnplaced(e)
				}
			}
		case ChangeWithdrawn:
			for i := range ref.Events {
				for k := range ref.Events[i].Entries {
					if ref.Events[i].Entries[k].ID == c.EntryID {
						ref.Events[i].Entries[k].Scratched = true
					}
				}
			}
			if kept {
				leaveOff(c.EntryID)
			}
		case ChangeMoved:
			if e, ok := entryOf(next, c.EventID, c.EntryID); ok {
				drop(e.ID)
				setEntry(c.EventID, e)
				if kept {
					unplace(e.ID)
				}
			}
		case ChangeStroke, ChangeSchool, ChangeBoat, ChangeCrew:
			e, ok := entryOf(next, c.EventID, c.EntryID)
			if !ok {
				continue
			}
			for i := range ref.Events {
				for k := range ref.Events[i].Entries {
					cur := &ref.Events[i].Entries[k]
					if cur.ID != e.ID {
						continue
					}
					switch c.Kind {
					case ChangeStroke:
						cur.Stroke = e.Stroke
					case ChangeSchool:
						cur.School = e.School
					case ChangeBoat:
						cur.Boat = e.Boat
					case ChangeCrew:
						cur.Crew = slices.Clone(e.Crew)
					}
				}
			}
			if kept {
				switch c.Kind {
				case ChangeStroke:
					f.eachLane(e.ID, func(l *Lane) { l.Rower = e.Stroke })
				case ChangeSchool:
					f.eachLane(e.ID, func(l *Lane) { l.School = sheetSchool(e.School, list) })
				}
			}
		}
	}
	f.Regatta = ref
	if len(accepted) > 0 {
		f.Downloaded = at
	}
}

func cloneEvents(evs []Event) []Event {
	out := slices.Clone(evs)
	for i := range out {
		out[i].Entries = slices.Clone(out[i].Entries)
	}
	return out
}
