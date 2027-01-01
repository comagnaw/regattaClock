package hsc

import (
	"errors"
	"slices"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// ErrRedealNoRoom is returned by Re-deal Event when an event that shares
// its races with other events has more crews, its waiting ones included,
// than those races have lanes left, and more than one race of its own to
// split.
var ErrRedealNoRoom = errors.New("hsc: the event's races have no lane left for its waiting crews; make room with Merge Into or Add After")

// redealMerged is Re-deal Event for an event one of whose races holds
// another event's crews (a merged race). The other events' crews stay
// where they are; the event's crews, and its crews waiting in Unplaced,
// are dealt over the lanes left - ranked, then the draw, in a snake across
// its races. In a race carrying the event's class they take the centre
// lanes first; merged into another event's race, the outer lanes (2 and 5,
// then 1 and 6), as Merge Into places merged-in crews.
//
// When the lanes left are too few - a full merged race and a write-in -
// and the event races in that one race, the race is split in two as Merge
// Into splits crews that don't fit (splitDeal): balanced, the event with
// the most crews in the centre, flights or heats and a Final. With more
// than one race it is refused: ErrRedealNoRoom.
func (f *File) redealMerged(ev Event, rank map[int]int, races []int, waiting []int, list *schools.List) error {
	ours := func(l Lane) bool { return l.EntryID != 0 && !l.Placeholder && hasKey(rank, l.EntryID) }
	var boats []Lane
	free := make([][]int, len(races)) // per race, the lanes the event may take, in order
	fixed := map[int]bool{}           // crews the deal must not move
	outer := []int{2, 5, 1, 6, 3, 4}
	for k, i := range races {
		r := f.Placed.Races[i]
		order := laneOrder[:]
		if r.Class != ev.Class {
			order = outer
		}
		for _, ln := range order {
			switch l := r.Lanes[ln]; {
			case ours(l):
				boats = append(boats, l)
				free[k] = append(free[k], ln)
			case l.empty():
				free[k] = append(free[k], ln)
			case l.EntryID != 0:
				fixed[l.EntryID] = true
			}
		}
	}
	for _, w := range waiting {
		boats = append(boats, f.Placed.Unplaced[w])
	}
	lanes := 0
	for _, fr := range free {
		lanes += len(fr)
	}
	if len(boats) > lanes {
		if len(races) > 1 {
			return ErrRedealNoRoom
		}
		return f.splitForWaiting(races[0], rank, list)
	}

	// Clear the event's lanes, then deal.
	for _, i := range races {
		for ln := 1; ln <= Lanes; ln++ {
			if ours(f.Placed.Races[i].Lanes[ln]) {
				f.Placed.Races[i].Lanes[ln] = Lane{}
			}
		}
	}
	ids := make([]int, len(boats))
	byID := make(map[int]Lane, len(boats))
	for k, b := range boats {
		ids[k], byID[b.EntryID] = b.EntryID, b
	}
	ranks := f.Settings.Seeds
	if f.Settings.Split != SplitHeats {
		ranks = nil // flights are drawn, not ranked
	}
	order, ranked := seedOrder(ids, ranks, f.lastBoats(), f.Settings.Draw)
	next := make([]int, len(races)) // per race, how many of its free lanes are taken
	snake := snakeOrder(len(races))
	pos := 0
	for _, id := range order {
		// The next race in the snake with a lane left.
		for next[snake[pos%len(snake)]] >= len(free[snake[pos%len(snake)]]) {
			pos++
		}
		k := snake[pos%len(snake)]
		pos++
		f.Placed.Races[races[k]].Lanes[free[k][next[k]]] = byID[id]
		next[k]++
	}
	for _, id := range order[:ranked] {
		fixed[id] = true
	}
	ptrs := make([]*Race, len(races))
	for k, i := range races {
		ptrs[k] = &f.Placed.Races[i]
	}
	separate(ptrs, fixed)
	f.Placed.Unplaced = slices.DeleteFunc(f.Placed.Unplaced, func(l Lane) bool { return hasKey(rank, l.EntryID) })
	return nil
}

// splitForWaiting splits race i - full, with the event's crews waiting for
// it - into two, as Merge Into splits crews that don't fit.
func (f *File) splitForWaiting(i int, rank map[int]int, list *schools.List) error {
	r := f.Placed.Races[i]
	if placeholders(r) > 0 {
		return ErrMergePlaceholders
	}
	all := crews(r)
	for _, l := range f.Placed.Unplaced {
		if hasKey(rank, l.EntryID) {
			all = append(all, l)
		}
	}
	round, final, err := f.splitRound(r)
	if err != nil {
		return err
	}
	p := MergePlan{Boats: len(all), Split: true, Sizes: [2]int{(len(all) + 1) / 2, len(all) / 2}, Heats: round == roundHeat, Final: final}
	if err := f.splitDeal(r.Number, 0, all, p, list); err != nil {
		return err
	}
	f.Placed.Unplaced = slices.DeleteFunc(f.Placed.Unplaced, func(l Lane) bool { return hasKey(rank, l.EntryID) })
	return nil
}

// snakeOrder is one back-and-forth of the snake across n races: 0..n-1,
// then n-1..0.
func snakeOrder(n int) []int {
	out := make([]int, 0, 2*n)
	for k := 0; k < n; k++ {
		out = append(out, k)
	}
	for k := n - 1; k >= 0; k-- {
		out = append(out, k)
	}
	return out
}
