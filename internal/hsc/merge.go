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
//     a new Final for the whole field is filled from them as Fill From
//     Heats does - Top 3 of each, one fewer from a heat of three or fewer -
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
// straight Final splits, into heats. The race merged into decides, by its
// own event's mode (Heats by level): it keeps its class.
func (f *File) splitRound(r Race) (string, bool, error) {
	round := strings.TrimSpace(r.Flight)
	base, _, numbered := roundNumber(round)
	if f.Settings.HeatsFor(r.Class) {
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
	all := append(crews(f.Placed.Races[into-1]), crews(f.Placed.Races[from-1])...)
	return f.splitDeal(into, from, all, p, list)
}

// splitDeal deals crews all into race into and a new race straight after
// it, as the top of this file describes, labelling the pair by p and
// adding a Final after heats. Race from, when not 0, is merged away; its
// crews are among all. Re-deal Event uses it with from 0 and the event's
// waiting crews among all.
func (f *File) splitDeal(into, from int, all []Lane, p MergePlan, list *schools.List) error {
	dst := f.Placed.Races[into-1]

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
	// Seeded by the mode of the race merged into, which keeps its class
	// (Heats by level).
	seeded, ranked := seedOrder(homeIDs, f.rankings(dst.Class), f.lastBoats(dst.Class), f.Settings.Draw)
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
	first := into
	if from != 0 {
		gone := from
		if from > into {
			gone++ // the new race came before it
		}
		f.removeRace(gone)
		if from < into {
			first--
		}
	}
	second = first + 1
	if !p.Final {
		return nil
	}
	return f.finalAfter(first, second, class, list)
}

// finalAfter adds the Final heats a and b feed - one, for the whole
// merged field, as they raced - filled by FillFromRaces, the reference's
// rule: Top 3 of each heat, one fewer from a heat of three or fewer (two
// heats of 4 and 3 send 3 and 2, lane 1 empty). It goes the recovery time
// after heat b, else at the end of the day.
func (f *File) finalAfter(a, b int, class string, list *schools.List) error {
	n, err := f.AddRace(f.recoveryAfter(b, list), class, roundFinal)
	if err != nil {
		return err
	}
	return f.FillFromRaces(n, []int{a, b})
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
