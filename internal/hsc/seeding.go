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
//     of a random draw.
//   - Boats are dealt across the races in a snake: rank 1 to race 1, rank 2
//     to race 2, ... then back from the last race, so the top boats are
//     spread and each race's draw is as even as it can be.
//   - Each round of the deal takes the next lane of laneOrder: 3, 4, 2, 5,
//     1, 6.
//   - Seven boats in two heats: heat 1 has three boats, heat 2 four. With
//     five or more ranked, the 5th and 6th swap, so the 5th races in the
//     heat that advances three.

// seedOrder orders an event's boats for dealing: ranked boats by ranking,
// then the unranked by the draw. ranked is how many have a ranking.
func seedOrder(ids []int, ranks map[int]int, draw int64) (order []int, ranked int) {
	order = append([]int(nil), ids...)
	sort.SliceStable(order, func(i, j int) bool {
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
		if _, ok := ranks[id]; ok {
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
