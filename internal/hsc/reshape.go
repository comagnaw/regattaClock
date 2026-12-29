package hsc

import (
	"fmt"
	"slices"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// An event whose size changes - a re-sync brings late entries in, or
// scratches take boats out - can need other races: 6 to 8 boats turns a
// straight Final into two heats and a Final; 12 to 13, two heats into
// three; with flights, 6 to 7 makes two flights. A draft that follows its
// settings is built again and just has them. In a kept draft the HSC
// re-deals the event (RedealEvent), which gives it its new races and leaves
// every other race and hand edit as it is.

// FormatChange is an event whose races no longer fit its size: the races it
// has (by label) and those it needs.
type FormatChange struct {
	EventID int
	Class   string
	Boats   int
	Has     []string // its races' labels in the draft, in order
	Needs   []string // the labels a fresh layout gives it
	fresh   []Race   // that fresh layout
}

// FormatChanges are the events of a kept draft whose size calls for other
// races than they have. None in a draft that follows its settings: it is
// built again whenever its download changes.
func (f *File) FormatChanges(list *schools.List) []FormatChange {
	if f.Placed == nil || f.Placed.Auto {
		return nil
	}
	var out []FormatChange
	for _, ev := range f.Entries().Events {
		if fc, ok := f.formatChange(ev.ID, list); ok {
			out = append(out, fc)
		}
	}
	return out
}

// formatChange reports whether event eventID's size has changed since it
// was laid out enough to need other races, and what. Only the size counts:
// races the HSC split, merged or relabelled by hand are theirs.
func (f *File) formatChange(eventID int, list *schools.List) (FormatChange, bool) {
	var ev Event
	found := false
	for _, e := range f.Entries().Events {
		if e.ID == eventID {
			ev, found = e, true
		}
	}
	if !found {
		return FormatChange{}, false
	}
	was, ok := f.Placed.Sizes[eventID]
	now := racingCount(ev)
	if !ok || was == now {
		return FormatChange{}, false // laid out before sizes were kept, or unchanged
	}
	before, err1 := f.layoutFor(ev, was, list)
	fresh, err2 := f.freshEvent(ev, list)
	if err1 != nil || err2 != nil {
		return FormatChange{}, false
	}
	fc := FormatChange{EventID: eventID, Class: ev.Class, Boats: now, fresh: fresh}
	for _, r := range f.Placed.Races {
		if r.Class == ev.Class {
			fc.Has = append(fc.Has, r.Flight)
		}
	}
	for _, r := range fresh {
		fc.Needs = append(fc.Needs, r.Flight)
	}
	if slices.Equal(labels(before), fc.Needs) {
		return FormatChange{}, false // the same races fit
	}
	return fc, true
}

// layoutFor is the races an event of n racing boats gets - its labels are
// all that's read.
func (f *File) layoutFor(ev Event, n int, list *schools.List) ([]Race, error) {
	ev.Entries = nil
	for i := 0; i < n; i++ {
		ev.Entries = append(ev.Entries, Entry{ID: 1<<30 + i, EventID: ev.ID, School: fmt.Sprintf("s%d", i)})
	}
	return f.freshEvent(ev, list)
}

func labels(races []Race) []string {
	var out []string
	for _, r := range races {
		out = append(out, r.Flight)
	}
	return out
}

// eventSizes is each event's racing boats, by event id.
func eventSizes(r Regatta) map[int]int {
	out := map[int]int{}
	for _, ev := range r.Events {
		out[ev.ID] = racingCount(ev)
	}
	return out
}

// freshEvent is event ev laid out on its own, as Build would: its races,
// in round order, untimed and unnumbered.
func (f *File) freshEvent(ev Event, list *schools.List) ([]Race, error) {
	opts, err := f.Settings.Options(list)
	if err != nil {
		return nil, err
	}
	opts.Layout, opts.FirstStart, opts.Breaks, opts.Centers = LayoutRC, "", nil, nil
	reg := f.Entries()
	reg.Events = []Event{ev}
	d, err := Build(reg, opts)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(d.Races)
	for i := range out {
		out[i].Time = ""
		for l := range out[i].Lanes {
			out[i].Lanes[l].Boat = ""
		}
	}
	return out, nil
}

// reshapeEvent replaces an event's races with its fresh layout. Its first
// round takes the place of its old first race; its later rounds the place
// of its old first later round - or, when it had none, the first place the
// recovery time after its last first-round race, else the end of the day.
// Breaks and center changes stay between the same races. Every other race
// is untouched. Refused when one of its races holds another event's boats.
func (f *File) reshapeEvent(fc FormatChange, list *schools.List) error {
	type slot struct {
		race Race
		old  int // index in the old order, -1 for a new race
	}
	var kept []slot
	firstAt, laterAt := -1, -1
	ids := map[int]bool{}
	for _, ev := range f.Entries().Events {
		if ev.ID == fc.EventID {
			for _, e := range ev.Entries {
				ids[e.ID] = true
			}
		}
	}
	for i, r := range f.Placed.Races {
		if r.Class != fc.Class {
			kept = append(kept, slot{r, i})
			continue
		}
		for _, l := range r.Lanes[1:] {
			if l.EntryID != 0 && !l.Placeholder && !ids[l.EntryID] {
				return fmt.Errorf("hsc: race %d mixes %s with another event; move its boats by hand", r.Number, fc.Class)
			}
		}
		// Races of its boats are its first round; races of placeholders,
		// its later rounds. (A straight Final holds boats: a first round.)
		if hasPlaceholderRace(r) {
			if laterAt < 0 {
				laterAt = len(kept)
			}
		} else if firstAt < 0 {
			firstAt = len(kept)
		}
	}
	if firstAt < 0 {
		firstAt = len(kept) // a new event: at the end of the day
	}

	var first, later []Race
	for _, r := range fc.fresh {
		if hasPlaceholderRace(r) {
			later = append(later, r)
		} else {
			first = append(first, r)
		}
	}
	insert := func(at int, races []Race) {
		var add []slot
		for _, r := range races {
			add = append(add, slot{r, -1})
		}
		kept = slices.Insert(kept, at, add...)
	}
	insert(firstAt, first)
	if len(later) > 0 {
		at := len(kept)
		switch {
		case laterAt >= 0:
			at = laterAt
			if laterAt >= firstAt {
				at += len(first)
			}
		default:
			// The first place the recovery time after its last heat.
			last := firstAt + len(first) - 1
			tmp := make([]Race, len(kept))
			for i := range tmp {
				tmp[i].Number = i + 1
			}
			opts, _ := f.Settings.Options(list)
			off := opts.startOffsets(tmp)
			for i := last + 1; i < len(kept); i++ {
				if off[i]-off[last] >= opts.Recovery {
					at = i
					break
				}
			}
		}
		insert(at, later)
	}

	// Breaks and center changes follow the race they came after: its new
	// place, or, if it went, the nearest earlier race that stayed.
	newAt := map[int]int{} // old index -> new number
	for i, s := range kept {
		if s.old >= 0 {
			newAt[s.old] = i + 1
		}
	}
	follow := func(after int) (int, bool) {
		for old := after - 1; old >= 0; old-- {
			if n, ok := newAt[old]; ok {
				return n, true
			}
		}
		return 0, false
	}
	races := make([]Race, len(kept))
	for i, s := range kept {
		races[i] = s.race
	}
	f.Placed.Races = races
	f.renumber()
	f.shiftGaps(follow)
	if f.Placed.Sizes == nil {
		f.Placed.Sizes = map[int]int{}
	}
	f.Placed.Sizes[fc.EventID] = fc.Boats
	// Its boats are placed now: none of them waits in Unplaced.
	f.Placed.Unplaced = slices.DeleteFunc(f.Placed.Unplaced, func(l Lane) bool { return ids[l.EntryID] })
	return nil
}

func hasPlaceholderRace(r Race) bool {
	for _, l := range r.Lanes[1:] {
		if l.Placeholder {
			return true
		}
	}
	return false
}
