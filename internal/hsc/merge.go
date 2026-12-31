package hsc

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Merging races whose crews don't fit in one. MergeRaces puts one race's
// crews into another's empty lanes; when the two hold more crews than a
// race has lanes, MergeSplit deals them into two races side by side
// instead - the race merged into and a new one straight after it.
//
//   - The home event is the one with the most crews in the two races; the
//     pair carries its class. Its crews are dealt as Build deals an event
//     (ranked, then the draw; a snake across the two races, centre lanes
//     first), so they hold the centre.
//   - Every other crew is merged in: each such event goes whole into the
//     race with more room left, largest event first, and takes the outer
//     lanes left over - 2 and 5, then 1 and 6 - never 3 or 4 while the
//     home event has crews for them.
//   - The two races are balanced: their crew counts differ by one at most.
//   - With flights the pair is labelled Flight 1 and Flight 2 (Flight N and
//     N+1 when the race was Flight N, later flights of the event moving up
//     one). With heats, the straight Final becomes Heat 1 and Heat 2, and
//     each event with crews in both gets a new Final filled from them -
//     Top 3 of each heat, everyone advancing in a heat of three or fewer -
//     placed the recovery time after the heats.

// MergePlan is what merging two races will do, for the HSC to see first.
type MergePlan struct {
	Boats int    // the crews in the two races
	Split bool   // too many for one race: MergeSplit deals them into two
	Sizes [2]int // with Split, the crews in each of the two races
	Heats bool   // with Split, the pair is two heats, not two flights
	Final bool   // with Split, a Final is added after the heats
}

// Merges MergeSplit refuses.
var (
	ErrMergePlaceholders = errors.New("hsc: a race with progression placeholders can't be split by a merge")
	ErrMergeRound        = errors.New("hsc: only a flight or a straight Final can be split by a merge")
)

// PlanMerge says what merging race from into race into will do: fit in
// one race, or be split into two by MergeSplit - or why that is refused.
func (f *File) PlanMerge(into, from int) (MergePlan, error) {
	if into == from {
		return MergePlan{}, fmt.Errorf("hsc: can't merge race %d with itself", into)
	}
	dst, err := f.race(into)
	if err != nil {
		return MergePlan{}, err
	}
	src, err := f.race(from)
	if err != nil {
		return MergePlan{}, err
	}
	boats := len(crews(*dst)) + len(crews(*src))
	p := MergePlan{Boats: boats}
	if boats <= Lanes-placeholders(*dst) {
		return p, nil
	}
	p.Split = true
	// Two races of at most six crews each always fit in two races.
	if placeholders(*dst) > 0 || placeholders(*src) > 0 {
		return p, ErrMergePlaceholders
	}
	p.Sizes = [2]int{(boats + 1) / 2, boats / 2}
	var round string
	round, p.Final, err = f.splitRound(*dst)
	p.Heats = round == roundHeat
	return p, err
}

// splitRound is the round base the pair is labelled with, and whether a
// Final follows it: flights split into flights; with heats, only a
// straight Final splits, into heats.
func (f *File) splitRound(r Race) (string, bool, error) {
	round := strings.TrimSpace(r.Flight)
	base, _, numbered := roundNumber(round)
	if f.Settings.Split == SplitHeats {
		if round == "" || strings.EqualFold(round, roundFinal) {
			return roundHeat, true, nil
		}
		return "", false, ErrMergeRound
	}
	switch {
	case round == "", strings.EqualFold(round, roundFinal):
		return roundFlight, false, nil
	case numbered && strings.EqualFold(base, roundFlight):
		return roundFlight, false, nil
	}
	return "", false, ErrMergeRound
}

// MergeSplit merges race from into race into when their crews don't fit in
// one race, dealing them into race into and a new race straight after it
// (see the top of this file). Breaks and center changes stay between the
// same races.
func (f *File) MergeSplit(into, from int, list *schools.List) error {
	p, err := f.PlanMerge(into, from)
	if err != nil {
		return err
	}
	if !p.Split {
		return f.MergeRaces(into, from)
	}
	dst, src := f.Placed.Races[into-1], f.Placed.Races[from-1]
	all := append(crews(dst), crews(src)...)

	// The home event: most crews in the two races; ties to the one the
	// race merged into is labelled for.
	eventOf := map[int]Event{} // entry id -> its event
	events := map[int]Event{}  // event id -> event
	for _, ev := range f.Entries().Events {
		events[ev.ID] = ev
		for _, e := range ev.Entries {
			eventOf[e.ID] = ev
		}
	}
	count := map[int]int{}
	var order []int // event ids, as first met
	for _, l := range all {
		id := eventOf[l.EntryID].ID
		if count[id] == 0 {
			order = append(order, id)
		}
		count[id]++
	}
	home := order[0]
	for _, id := range order {
		if count[id] > count[home] || count[id] == count[home] && events[id].Class == dst.Class && events[home].Class != dst.Class {
			home = id
		}
	}

	// Home crews: ranked, then the draw, in a snake across the two races.
	var homeIDs []int
	byID := map[int]Lane{}
	others := map[int][]Lane{} // event id -> its merged-in crews, in lane order
	for _, l := range all {
		byID[l.EntryID] = l
		if id := eventOf[l.EntryID].ID; id == home {
			homeIDs = append(homeIDs, l.EntryID)
		} else {
			others[id] = append(others[id], l)
		}
	}
	ranks := f.Settings.Seeds
	if f.Settings.Split != SplitHeats {
		ranks = nil // flights are drawn, not ranked
	}
	seeded, ranked := seedOrder(homeIDs, ranks, f.Settings.Draw)
	var races [2]Race
	var used [2]int
	for i, id := range seeded {
		r, ln := seat(i, 2)
		races[r].Lanes[ln] = byID[id]
		used[r]++
	}
	fixed := rankedSet(seeded[:ranked])
	for _, l := range all {
		if eventOf[l.EntryID].ID != home {
			fixed[l.EntryID] = true // merged-in crews keep the lanes they're given
		}
	}

	// Merged-in events, largest first, each whole into the race with more
	// room; split only when neither has room for it.
	room := [2]int{p.Sizes[0] - used[0], p.Sizes[1] - used[1]}
	ids := make([]int, 0, len(others))
	for id := range others {
		ids = append(ids, id)
	}
	sort.SliceStable(ids, func(a, b int) bool {
		if len(others[ids[a]]) != len(others[ids[b]]) {
			return len(others[ids[a]]) > len(others[ids[b]])
		}
		return slices.Index(order, ids[a]) < slices.Index(order, ids[b])
	})
	outer := []int{2, 5, 1, 6, 3, 4}
	put := func(r int, l Lane) {
		for _, ln := range outer {
			if races[r].Lanes[ln].empty() {
				races[r].Lanes[ln] = l
				room[r]--
				return
			}
		}
	}
	for _, id := range ids {
		crew := others[id]
		more := 0
		if room[1] > room[0] {
			more = 1
		}
		if len(crew) <= room[more] {
			for _, l := range crew {
				put(more, l)
			}
			continue
		}
		for _, l := range crew {
			r := 0
			if room[1] > room[0] {
				r = 1
			}
			put(r, l)
		}
	}
	separate([]*Race{&races[0], &races[1]}, fixed)

	// Label the pair; the race merged into keeps its place, the new one
	// follows it, and the race merged away goes.
	class := events[home].Class
	if class == "" {
		class = dst.Class
	}
	n := 1
	base, k, numbered := roundNumber(dst.Flight)
	numbered = numbered && strings.EqualFold(base, roundFlight)
	if numbered {
		n = k
	}
	for i := range races {
		races[i].Class = class
		races[i].Flight = fmt.Sprintf("%s %d", pairRound(p), n+i)
	}
	if numbered {
		// Later flights of the event move up one to make room.
		for i := range f.Placed.Races {
			r := &f.Placed.Races[i]
			if base, k, ok := roundNumber(r.Flight); ok && i != into-1 && r.Class == class && strings.EqualFold(base, roundFlight) && k > n {
				r.Flight = fmt.Sprintf("%s %d", roundFlight, k+1)
			}
		}
	}
	races[0].Number, races[0].Progression = dst.Number, ""
	f.Placed.Races[into-1] = races[0]
	second, err := f.AddRace(into, class, races[1].Flight)
	if err != nil {
		return err
	}
	f.Placed.Races[second-1] = races[1]
	f.Placed.Races[second-1].Number = second
	gone := from
	if from > into {
		gone++ // the new race came before it
	}
	f.removeRace(gone)
	first := into
	if from < into {
		first--
	}
	second = first + 1
	if !p.Final {
		return nil
	}
	return f.finalsAfter(first, second, eventOf, list)
}

// finalsAfter adds, for each event with crews in both heats a and b, a
// Final filled from them - everyone advancing up to Top 3 - placed the
// recovery time after heat b, else at the end of the day.
func (f *File) finalsAfter(a, b int, eventOf map[int]Event, list *schools.List) error {
	// Each event's racing crews in each heat.
	in := func(n int) map[int]int {
		out := map[int]int{}
		for _, l := range f.Placed.Races[n-1].Lanes[1:] {
			if l.EntryID != 0 && racing(l) && !l.Exhibition {
				out[eventOf[l.EntryID].ID]++
			}
		}
		return out
	}
	ea, eb := in(a), in(b)
	for _, ev := range f.Entries().Events {
		if ea[ev.ID] == 0 || eb[ev.ID] == 0 {
			continue
		}
		n, err := f.AddRace(f.recoveryAfter(b, list), ev.Class, roundFinal)
		if err != nil {
			return err
		}
		f.fillAll(n, a, b, min(ea[ev.ID], 3), min(eb[ev.ID], 3))
	}
	return nil
}

// recoveryAfter is the race a later round goes after: the last race that
// starts less than the recovery time after race n, so the new race is the
// first that leaves it; the last race when none does.
func (f *File) recoveryAfter(n int, list *schools.List) int {
	opts, err := f.Settings.Options(list)
	if err != nil {
		return len(f.Placed.Races)
	}
	tmp := make([]Race, len(f.Placed.Races))
	for i := range tmp {
		tmp[i].Number = i + 1
	}
	off := opts.startOffsets(tmp)
	for i := n; i < len(off); i++ {
		if off[i]-off[n-1] >= opts.Recovery {
			return i // after race i, so the new race starts at i's slot
		}
	}
	return len(f.Placed.Races)
}

// fillAll writes the placeholders of race target, a Final, from heats a
// and b (a before b) in the reference's two-heat lanes, as FillFromRaces
// does - but with every crew of the event advancing, up to Top 3: na and
// nb of them. A Final made by splitting a straight Final keeps every crew
// that was in it. Each heat's advance rule is set to match.
func (f *File) fillAll(target, a, b, na, nb int) {
	t := &f.Placed.Races[target-1]
	p := twoToFinal(roundHeat)
	srcs := []int{a, b}
	advance := map[int]int{a: na, b: nb}
	slot := heatSlots(p, srcs, advance, 3)
	for i, s := range p {
		n := slot[s.race-1]
		if s.place == 0 || s.place > advance[n] {
			t.Lanes[i+1] = Lane{}
			continue
		}
		t.Lanes[i+1] = Lane{School: ordinal(s.place), Info: f.raceLabel(n), Placeholder: true}
	}
	for _, n := range srcs {
		f.Placed.Races[n-1].Progression = rule(advance[n], roundFinal, false)
	}
}

// pairRound is the round base the two races of a split are labelled with.
func pairRound(p MergePlan) string {
	if p.Heats {
		return roundHeat
	}
	return roundFlight
}

// crews is a race's lanes that hold a crew (scratched ones too: they keep
// their lane), in lane order.
func crews(r Race) []Lane {
	var out []Lane
	for _, l := range r.Lanes[1:] {
		if l.EntryID != 0 && !l.Placeholder {
			out = append(out, l)
		}
	}
	return out
}

// placeholders counts a race's progression placeholders.
func placeholders(r Race) int {
	n := 0
	for _, l := range r.Lanes[1:] {
		if l.Placeholder {
			n++
		}
	}
	return n
}
