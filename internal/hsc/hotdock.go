package hsc

import (
	"slices"
	"sort"
	"time"
)

// A hot dock is a rower, coxswain or hull racing twice too close together:
// a crew needs time to come off the water and boat again. Coaches list
// these needs in their accommodations; RC's crew lists show who rows twice,
// and the HSC enters shared hulls (Settings.Hulls).

// HotDock is two races too close for a person or hull they share.
type HotDock struct {
	First, Second int // race numbers, First the earlier
	// Minutes is the time between their starts - from the race times, or
	// worked out from the centers and breaks when the draft has no first
	// start.
	Minutes int
	// Hull is true when only a shared hull links them, not a person.
	Hull bool
	// Entries are the RC entry ids of the crews that need the hot dock - in
	// either race - sorted: the boats to move to fix it.
	Entries []int
}

// hotDocks are the links (o.links) closer than o.HotDock: none when it
// is 0.
func (o Options) hotDocks(races []Race, r Regatta) []HotDock {
	if o.HotDock <= 0 {
		return nil
	}
	var out []HotDock
	for _, l := range o.links(races, r) {
		if l.gap < o.HotDock {
			out = append(out, l.HotDock)
		}
	}
	return out
}

// allLinks are every pair of races that share a rower or coxswain or a
// hull, however far apart - the hot docks and the pairs that are not (yet)
// one (Draft.Links).
func (o Options) allLinks(races []Race, r Regatta) []HotDock {
	var out []HotDock
	for _, l := range o.links(races, r) {
		out = append(out, l.HotDock)
	}
	return out
}

// pairLink is a linked pair of races and the exact time between their starts.
type pairLink struct {
	HotDock
	gap time.Duration
}

// links finds the pairs of races that share a rower or coxswain (from r's
// crews) or a hull (o.Hulls). Scratched boats and placeholders don't race,
// so they don't count. Sorted by the earlier race, then the later.
func (o Options) links(races []Race, r Regatta) []pairLink {
	off := o.startOffsets(races)
	raceOf := map[int]int{} // entry id -> index in races
	for i, race := range races {
		for _, l := range race.Lanes[1:] {
			if l.EntryID != 0 && !l.Placeholder && !l.Scratched {
				raceOf[l.EntryID] = i
			}
		}
	}

	type key struct{ a, b int }
	found := map[key]pairLink{}
	link := func(e1, e2 int, hull bool) {
		i, ok1 := raceOf[e1]
		j, ok2 := raceOf[e2]
		if !ok1 || !ok2 || i == j {
			return
		}
		if i > j {
			i, j = j, i
		}
		gap := off[j] - off[i]
		k := key{i, j}
		h, seen := found[k]
		if !seen {
			h = pairLink{HotDock{First: races[i].Number, Second: races[j].Number, Minutes: int(gap / time.Minute), Hull: hull}, gap}
		}
		h.Hull = h.Hull && hull // a shared person outranks a shared hull
		for _, e := range []int{e1, e2} {
			if !slices.Contains(h.Entries, e) {
				h.Entries = append(h.Entries, e)
			}
		}
		found[k] = h
	}

	byPerson := map[int][]int{}
	for _, ev := range r.Events {
		for _, e := range ev.Entries {
			for _, p := range e.Crew {
				byPerson[p] = append(byPerson[p], e.ID)
			}
		}
	}
	for _, entries := range byPerson {
		for x := 0; x < len(entries); x++ {
			for y := x + 1; y < len(entries); y++ {
				link(entries[x], entries[y], false)
			}
		}
	}
	for _, h := range o.Hulls {
		link(h.A, h.B, true)
	}

	out := make([]pairLink, 0, len(found))
	for _, h := range found {
		sort.Ints(h.Entries)
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].First != out[j].First {
			return out[i].First < out[j].First
		}
		return out[i].Second < out[j].Second
	})
	return out
}
