package hsc

import (
	"encoding/binary"
	"hash/fnv"
	"sort"
)

// Seeding places an event's boats in its first-round races by the VASRA
// "Rankings and Seedings" reference
// (docs/features/personas/reference/VASRA Rankings and Seedings.pdf):
//
//   - Ranked boats go first, best first; unranked boats follow in the order
//     of a random draw. In heats an exhibition boat comes after them all,
//     ranked or not (author, 2026-12-31): it races for practice and can't
//     take a place, so it gets the seeding of the lowest boat.
//   - Boats are dealt across the races in a snake: rank 1 to race 1, rank 2
//     to race 2, ... then back from the last race, so the top boats are
//     spread and each race's draw is as even as it can be.
//   - Each round of the deal takes the next lane of laneOrder: 3, 4, 2, 5,
//     1, 6.
//   - Seven boats in two heats: heat 1 has three boats, heat 2 four. With
//     five or more ranked, the 5th and 6th swap, so the 5th races in the
//     heat that advances three.

// seedOrder orders an event's boats for dealing: ranked boats by ranking,
// then the unranked by the draw, then the exhibition boats (exh; nil for
// flights) in the same order among themselves. ranked is how many racing
// boats have a ranking; a ranked exhibition boat doesn't count.
func seedOrder(ids []int, ranks map[int]int, exh map[int]bool, draw int64) (order []int, ranked int) {
	order = append([]int(nil), ids...)
	sort.SliceStable(order, func(i, j int) bool {
		if ei, ej := exh[order[i]], exh[order[j]]; ei != ej {
			return ej
		}
		ri, iok := ranks[order[i]]
		rj, jok := ranks[order[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		}
		return unrankedKey(draw, order[i]) < unrankedKey(draw, order[j])
	})
	for _, id := range order {
		if _, ok := ranks[id]; ok && !exh[id] {
			ranked++
		}
	}
	return order, ranked
}

// unrankedKey orders the unranked boats: drawKey. The package's tests put
// them in entry-id order instead, so a layout can be read off the fixture;
// the draw has tests of its own.
var unrankedKey = drawKey

// drawKey is an unranked boat's place in the random draw: a hash of the
// draw and the boat's entry id. Each boat's key stands alone, so a boat
// added or scratched leaves the others in the same order, and the same
// draw always gives the same sheet.
func drawKey(draw int64, id int) uint64 {
	h := fnv.New64a()
	var b [16]byte
	binary.LittleEndian.PutUint64(b[:8], uint64(draw))
	binary.LittleEndian.PutUint64(b[8:], uint64(id))
	h.Write(b[:])
	return h.Sum64()
}

// sevenBoatSwap applies the reference's exception for seven boats in two
// heats with at least five ranked: the 5th and 6th change places.
func sevenBoatSwap(order []int, ranked int, heats bool) {
	if heats && len(order) == 7 && ranked >= 5 {
		order[4], order[5] = order[5], order[4]
	}
}

// seat is where the i-th boat of the deal goes among races races: which
// race (from 0) and which lane.
func seat(i, races int) (race, lane int) {
	round, pos := i/races, i%races
	if round%2 == 1 {
		pos = races - 1 - pos // the snake comes back
	}
	return pos, laneOrder[round]
}

// Crews that practise together - two boats of one school - shouldn't race
// in adjacent lanes; the reference leaves moving them to the RD. The app
// warns (Race.SideBySide, Notes.SideBySide) and, when it deals, swaps
// unranked boats to avoid it where it can (separateSchools). Ranked boats
// stay where their ranking puts them.

// SideBySide is the lanes of race r whose boat has a boat of the same
// school in the next lane: for each such pair, the lower lane. Scratched
// boats and placeholders don't count.
func (r Race) SideBySide() []int {
	var out []int
	for lane := 1; lane < Lanes; lane++ {
		a, b := r.Lanes[lane], r.Lanes[lane+1]
		if racing(a) && racing(b) && a.School == b.School {
			out = append(out, lane)
		}
	}
	return out
}

// racing reports whether a lane holds a boat that races.
func racing(l Lane) bool {
	return l.EntryID != 0 && !l.Placeholder && !l.Scratched && l.School != ""
}

// sideBySide counts the adjacent same-school pairs in races.
func sideBySide(races []*Race) int {
	n := 0
	for _, r := range races {
		n += len(r.SideBySide())
	}
	return n
}

// separate keeps an event's crews that practise together apart:
// separateSchools. The package's tests turn it off, so a layout can be read
// off a fixture that alternates two schools; TestSeparateSchools covers it.
var separate = separateSchools

// separateSchools swaps unranked boats among an event's races until no two
// boats of one school sit side by side, or no swap of an unranked boat
// makes it better. Ranked boats never move. The swaps follow the draw's
// placement, so the same draw always gives the same sheet.
func separateSchools(races []*Race, ranked map[int]bool) {
	type spot struct{ race, lane int }
	var spots []spot
	for ri, r := range races {
		for lane := 1; lane <= Lanes; lane++ {
			if l := r.Lanes[lane]; l.EntryID != 0 && !ranked[l.EntryID] {
				spots = append(spots, spot{ri, lane})
			}
		}
	}
	swap := func(a, b spot) {
		la, lb := &races[a.race].Lanes[a.lane], &races[b.race].Lanes[b.lane]
		*la, *lb = *lb, *la
	}
	for range Lanes * len(races) { // each pass removes at least one pair
		cur := sideBySide(races)
		if cur == 0 {
			return
		}
		improved := false
	search:
		for _, a := range spots {
			if !clashes(*races[a.race], a.lane) {
				continue
			}
			for _, b := range spots {
				if a == b {
					continue
				}
				swap(a, b)
				if sideBySide(races) < cur {
					improved = true
					break search
				}
				swap(a, b)
			}
		}
		if !improved {
			return
		}
	}
}

// clashes reports whether the boat in lane has a boat of its school beside
// it.
func clashes(r Race, lane int) bool {
	l := r.Lanes[lane]
	if !racing(l) {
		return false
	}
	for _, n := range []int{lane - 1, lane + 1} {
		if n >= 1 && n <= Lanes && racing(r.Lanes[n]) && r.Lanes[n].School == l.School {
			return true
		}
	}
	return false
}

// rankedSet is ids as a set.
func rankedSet(ids []int) map[int]bool {
	out := make(map[int]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// lastBoats are the boats of the event of class seeded after every other:
// its exhibition boats, in heats only (flights are drawn), as
// Options.lastBoats.
func (f *File) lastBoats(class string) map[int]bool {
	if !f.Settings.HeatsFor(class) {
		return nil
	}
	return f.Settings.Exhibition
}

// rankings are the rankings that place the event of class: none when it
// races flights, as Options.rankings.
func (f *File) rankings(class string) map[int]int {
	if !f.Settings.HeatsFor(class) {
		return nil // flights are drawn, not ranked
	}
	return f.Settings.Seeds
}
