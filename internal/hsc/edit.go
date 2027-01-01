package hsc

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Editing a built draft (step 3). Every edit works on File.Placed, keeps
// each boat's RC entry id, and leaves race numbers running 1 to N in sheet
// order. Breaks and center changes are positional - "after the 30th race" -
// so adding or removing a race shifts them to stay between the same two
// races, and reordering races leaves them where they are.

// ErrNotBuilt is returned by an edit on a draft that hasn't been built.
var ErrNotBuilt = errors.New("hsc: build the draft before editing it")

// Spot is one lane of one race, by race number (1-based, as printed) and
// lane (1-6).
type Spot struct {
	Race, Lane int
}

// race returns race n of the placement, or an error.
func (f *File) race(n int) (*Race, error) {
	if f.Placed == nil {
		return nil, ErrNotBuilt
	}
	if n < 1 || n > len(f.Placed.Races) {
		return nil, fmt.Errorf("hsc: there is no race %d", n)
	}
	return &f.Placed.Races[n-1], nil
}

// lane returns the lane at s, or an error.
func (f *File) lane(s Spot) (*Lane, error) {
	r, err := f.race(s.Race)
	if err != nil {
		return nil, err
	}
	if s.Lane < 1 || s.Lane > Lanes {
		return nil, fmt.Errorf("hsc: there is no lane %d", s.Lane)
	}
	return &r.Lanes[s.Lane], nil
}

// empty reports whether a lane has nothing in it: no boat, no placeholder.
func (l Lane) empty() bool {
	return l.School == "" && l.EntryID == 0 && !l.Placeholder
}

// MoveBoat moves the boat at from to to. If to holds a boat, the two swap.
func (f *File) MoveBoat(from, to Spot) error {
	a, err := f.lane(from)
	if err != nil {
		return err
	}
	b, err := f.lane(to)
	if err != nil {
		return err
	}
	if a.empty() {
		return fmt.Errorf("hsc: race %d lane %d is empty", from.Race, from.Lane)
	}
	*a, *b = *b, *a
	return nil
}

// Unplace takes the boat at s out of its race, onto the unplaced list.
// A later-round placeholder is cleared rather than kept.
func (f *File) Unplace(s Spot) error {
	l, err := f.lane(s)
	if err != nil {
		return err
	}
	if l.empty() {
		return fmt.Errorf("hsc: race %d lane %d is empty", s.Race, s.Lane)
	}
	if !l.Placeholder {
		f.Placed.Unplaced = append(f.Placed.Unplaced, *l)
	}
	*l = Lane{}
	return nil
}

// Place puts unplaced boat i into the empty lane at s.
func (f *File) Place(i int, s Spot) error {
	l, err := f.lane(s)
	if err != nil {
		return err
	}
	if i < 0 || i >= len(f.Placed.Unplaced) {
		return fmt.Errorf("hsc: there is no unplaced boat %d", i)
	}
	if !l.empty() {
		return fmt.Errorf("hsc: race %d lane %d isn't empty", s.Race, s.Lane)
	}
	*l = f.Placed.Unplaced[i]
	f.Placed.Unplaced = append(f.Placed.Unplaced[:i], f.Placed.Unplaced[i+1:]...)
	return nil
}

// SetRaceLabel sets a race's class, round and advance rule as printed.
func (f *File) SetRaceLabel(n int, class, flight, progression string) error {
	r, err := f.race(n)
	if err != nil {
		return err
	}
	r.Class = strings.TrimSpace(class)
	r.Flight = strings.TrimSpace(flight)
	r.Progression = strings.TrimSpace(progression)
	return nil
}

// AddRace inserts an empty race after race n (0 puts it first), with the
// given class and round, and returns its number.
func (f *File) AddRace(after int, class, flight string) (int, error) {
	if f.Placed == nil {
		return 0, ErrNotBuilt
	}
	if after < 0 || after > len(f.Placed.Races) {
		return 0, fmt.Errorf("hsc: there is no race %d", after)
	}
	races := f.Placed.Races
	nr := Race{Class: strings.TrimSpace(class), Flight: strings.TrimSpace(flight)}
	races = append(races[:after], append([]Race{nr}, races[after:]...)...)
	f.Placed.Races = races
	f.renumber()
	f.shiftGaps(func(p int) (int, bool) {
		if p > after {
			return p + 1, true
		}
		return p, true
	})
	return after + 1, nil
}

// RemoveRace removes race n. It must hold no boat that would race: later-
// round placeholders, and boats the HSC scratched, go with it. A scratched
// boat taken off this way waits in Unplaced again if its scratch is cleared
// (Unscratched).
func (f *File) RemoveRace(n int) error {
	r, err := f.race(n)
	if err != nil {
		return err
	}
	for _, l := range r.Lanes[1:] {
		if !l.empty() && !l.Placeholder && !f.Settings.Scratched[l.EntryID] {
			return fmt.Errorf("hsc: race %d still has boats; move or unplace them first", n)
		}
	}
	f.removeRace(n)
	return nil
}

func (f *File) removeRace(n int) {
	f.Placed.Races = append(f.Placed.Races[:n-1], f.Placed.Races[n:]...)
	f.renumber()
	f.shiftGaps(func(p int) (int, bool) {
		switch {
		case p >= n:
			p-- // after the removed race: now after the one before it
		}
		return p, p >= 1
	})
}

// MoveRace moves race from to position to, shifting the races between.
// Breaks and center changes stay at their positions.
func (f *File) MoveRace(from, to int) error {
	if _, err := f.race(from); err != nil {
		return err
	}
	if _, err := f.race(to); err != nil {
		return err
	}
	races := f.Placed.Races
	r := races[from-1]
	races = append(races[:from-1], races[from:]...)
	races = append(races[:to-1], append([]Race{r}, races[to-1:]...)...)
	f.Placed.Races = races
	f.renumber()
	f.renumberRounds()
	return nil
}

// MergeRaces moves every boat of race from into the empty lanes of race
// into, centre lanes first, and removes race from. The merged-in event is a
// child of the race it joins, as RDs merge them: the race keeps its class,
// and each merged-in boat prints its own class in its info row (see
// Lane.Event).
func (f *File) MergeRaces(into, from int) error {
	if into == from {
		return fmt.Errorf("hsc: can't merge race %d with itself", into)
	}
	dst, err := f.race(into)
	if err != nil {
		return err
	}
	src, err := f.race(from)
	if err != nil {
		return err
	}
	var boats []Lane
	for _, l := range src.Lanes[1:] {
		if !l.empty() && !l.Placeholder {
			boats = append(boats, l)
		}
	}
	var free []int
	for _, lane := range laneOrder {
		if dst.Lanes[lane].empty() {
			free = append(free, lane)
		}
	}
	if len(boats) > len(free) {
		return fmt.Errorf("hsc: race %d has %d free lanes; race %d has %d boats", into, len(free), from, len(boats))
	}
	sort.Ints(free[:len(boats)]) // keep the moved boats in their own order
	for i, l := range boats {
		dst.Lanes[free[i]] = l
	}
	f.removeRace(from)
	return nil
}

// RedealEvent places one event's boats again from the current rankings,
// the way Build does (seeding.go): ranked boats first, then the unranked by
// the draw, dealt in a snake across the event's races, centre lanes first.
// Only
// the event's own races take part - they keep their place in the order and
// their labels - and the rest of the draft is untouched. When one of its
// races holds another event's crews (a merged race), those stay where they
// are and the event is dealt over the lanes left (redealMerged).
//
// Then it gives the event the later rounds its advance rules name and the
// draft doesn't have - a Final removed, or heats made by hand
// (addMissingRounds). Nothing changes when any of it fails.
func (f *File) RedealEvent(eventID int, list *schools.List) error {
	if f.Placed == nil {
		return ErrNotBuilt
	}
	saved := f.savePlaced()
	err := f.redealEvent(eventID, list)
	if err == nil {
		for _, class := range f.eventClasses(eventID) {
			if err = f.addMissingRounds(class, list); err != nil {
				break
			}
		}
	}
	if err != nil {
		f.restorePlaced(saved)
	}
	return err
}

// eventClasses are the classes of the races holding event eventID's boats
// - its own, and a merged race's - each once, in race order.
func (f *File) eventClasses(eventID int) []string {
	ids := map[int]bool{}
	for _, ev := range f.Entries().Events {
		if ev.ID == eventID {
			for _, e := range ev.Entries {
				ids[e.ID] = true
			}
		}
	}
	var out []string
	for _, r := range f.Placed.Races {
		for _, l := range r.Lanes[1:] {
			if ids[l.EntryID] && !slices.ContainsFunc(out, func(c string) bool { return sameClass(c, r.Class) }) {
				out = append(out, r.Class)
			}
		}
	}
	return out
}

func (f *File) redealEvent(eventID int, list *schools.List) error {
	// An event whose size now calls for other races - a re-sync brought
	// boats in or took them out - gets them first (reshape.go).
	if fc, ok := f.formatChange(eventID, list); ok {
		return f.reshapeEvent(fc, list)
	}
	reg := f.Entries() // with the write-ins
	var ev *Event
	for i := range reg.Events {
		if reg.Events[i].ID == eventID {
			ev = &reg.Events[i]
		}
	}
	if ev == nil {
		return fmt.Errorf("hsc: there is no event %d", eventID)
	}
	rank := map[int]int{} // RC order of the event's entries
	for i, e := range ev.Entries {
		rank[e.ID] = i
	}

	var races []int // indexes into Placed.Races
	var boats []Lane
	mixed := false
	for i, r := range f.Placed.Races {
		ours, others := 0, 0
		for _, l := range r.Lanes[1:] {
			switch {
			case l.EntryID == 0:
			case hasKey(rank, l.EntryID):
				ours++
			default:
				others++
			}
		}
		if ours == 0 {
			continue
		}
		mixed = mixed || others > 0
		races = append(races, i)
		for _, l := range r.Lanes[1:] {
			if l.EntryID != 0 {
				boats = append(boats, l)
			}
		}
	}
	// The event's boats waiting in Unplaced (brought in by a re-sync) are
	// dealt too, when its races have room for them.
	var waiting []int
	for k, l := range f.Placed.Unplaced {
		if hasKey(rank, l.EntryID) {
			waiting = append(waiting, k)
		}
	}
	if len(races) == 0 {
		return fmt.Errorf("hsc: no race holds %s", ev.Class)
	}
	if mixed {
		return f.redealMerged(*ev, rank, races, waiting, list)
	}
	if len(boats)+len(waiting) <= len(races)*Lanes {
		for _, k := range waiting {
			boats = append(boats, f.Placed.Unplaced[k])
		}
		f.Placed.Unplaced = slices.DeleteFunc(f.Placed.Unplaced, func(l Lane) bool { return hasKey(rank, l.EntryID) })
	}

	// The same seeding as Build: ranked first, the rest by the draw, in a
	// snake across the event's races.
	ids := make([]int, len(boats))
	byID := make(map[int]Lane, len(boats))
	for k, b := range boats {
		ids[k], byID[b.EntryID] = b.EntryID, b
	}
	order, ranked := seedOrder(ids, f.rankings(ev.Class), f.lastBoats(ev.Class), f.Settings.Draw)
	sevenBoatSwap(order, ranked, f.Settings.HeatsFor(ev.Class) && len(races) == 2)
	for _, i := range races {
		for lane := 1; lane <= Lanes; lane++ {
			f.Placed.Races[i].Lanes[lane] = Lane{}
		}
	}
	for i, id := range order {
		r, ln := seat(i, len(races))
		f.Placed.Races[races[r]].Lanes[ln] = byID[id]
	}
	ptrs := make([]*Race, len(races))
	for k, i := range races {
		ptrs[k] = &f.Placed.Races[i]
	}
	separate(ptrs, rankedSet(order[:ranked]))
	return nil
}

func hasKey(m map[int]int, k int) bool {
	_, ok := m[k]
	return ok
}

// renumber numbers the races 1 to N in order.
func (f *File) renumber() {
	for i := range f.Placed.Races {
		f.Placed.Races[i].Number = i + 1
	}
}

// shiftGaps moves each break and center change to the position move gives
// it, dropping those it reports gone.
func (f *File) shiftGaps(move func(after int) (int, bool)) {
	shift := func(gs []Gap) []Gap {
		var out []Gap
		for _, g := range gs {
			if p, ok := move(g.After); ok {
				g.After = p
				out = append(out, g)
			}
		}
		return out
	}
	f.Settings.Breaks = shift(f.Settings.Breaks)
	f.Settings.Centers = shift(f.Settings.Centers)
}

// Check is the draft's consistency after editing: RC entries placed more
// than once, and racing RC entries neither placed nor unplaced (one the HSC
// scratched needn't be on the sheet). Both should
// be empty; an edit never causes either, so anything here means the file
// was changed outside the app.
func (f *File) Check() (twice, missing []int) {
	if f.Placed == nil {
		return nil, nil
	}
	count := map[int]int{}
	for _, r := range f.Placed.Races {
		for _, l := range r.Lanes[1:] {
			if l.EntryID != 0 {
				count[l.EntryID]++
			}
		}
	}
	for _, l := range f.Placed.Unplaced {
		if l.EntryID != 0 {
			count[l.EntryID]++
		}
	}
	for id, n := range count {
		if n > 1 {
			twice = append(twice, id)
		}
	}
	for _, ev := range f.Entries().Events {
		for _, e := range ev.Entries {
			if !e.Scratched && !f.Settings.Scratched[e.ID] && count[e.ID] == 0 {
				missing = append(missing, e.ID)
			}
		}
	}
	sort.Ints(twice)
	sort.Ints(missing)
	return twice, missing
}

// Unscratched puts entry id back among the boats to place, in Unplaced,
// when the HSC has cleared its scratch and it is on no lane - its race was
// removed while it was scratched. A boat still on the sheet is left where
// it is.
func (f *File) Unscratched(id int, list *schools.List) {
	if f.Placed == nil || f.Settings.Scratched[id] {
		return
	}
	on := false
	f.eachLane(id, func(l *Lane) { on = on || l.EntryID == id })
	if on {
		return
	}
	for _, ev := range f.Entries().Events {
		for _, e := range ev.Entries {
			if e.ID == id && !e.Scratched {
				f.Placed.Unplaced = append(f.Placed.Unplaced, Lane{EntryID: id, School: sheetSchool(e.School, list), Rower: e.Stroke})
			}
		}
	}
}
