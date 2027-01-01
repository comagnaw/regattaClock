package hsc

import (
	"sort"
	"strings"
	"time"
)

// Race order layouts. Build lays the first round out in RegattaCentral's
// event order, then every semi-final, then every final - LayoutRC, the order
// Al Urquia ran. The other layouts hand the races to a scheduler that fills
// the day one race slot at a time: at each slot it places the race highest
// in the layout's priority that the rules allow there, and when none fits,
// the highest that keeps the rounds in order (the warnings show what it
// couldn't keep).
//
// The rules: an event's rounds race in order (heats, semi-finals, then its
// Petite Final immediately before its Final); an event's races in a round
// race back to back, with no break between them; a round starts at least
// the recovery time after the round feeding it; two races sharing a rower,
// coxswain or hull start at least the hot-dock time apart. Breaks and
// center changes stay after race numbers: the scheduler times a slot, not a
// race.

// Layout is how Build orders the races.
type Layout string

const (
	// LayoutRC is RegattaCentral's event order: every first round, then
	// the semi-finals, then the finals.
	LayoutRC Layout = ""
	// LayoutSmallFirst races the small boats first - 1x, 2x, 4x and 4+,
	// then 8+ - round by round: every first round, then the semi-finals,
	// then the finals. Suits flights: calmer water in the morning for the
	// small boats.
	LayoutSmallFirst Layout = "small"
	// LayoutLongestFirst is LayoutSmallFirst with the events that race
	// semi-finals first in each round, so a big field has time for its
	// semi-finals before its final. Suits heats.
	LayoutLongestFirst Layout = "longest"
	// LayoutHeatsFirst is LayoutSmallFirst with every final last: an event
	// small enough for one race races its straight final with the other
	// finals, not among the heats - all the heats, then the semi-finals,
	// then all the finals. With flights it is LayoutSmallFirst.
	LayoutHeatsFirst Layout = "heats"
)

// DefaultRecovery is the recovery time, in minutes, until the HSC sets one:
// the official minimum of two hours between rounds (author, 2027-01-01).
// Collegiate racing can call for up to five; the HSC types that in.
const DefaultRecovery = 120

// Rounds, in racing order.
const (
	stageFirst = iota // heats, flights, or a straight final
	stageSemi
	stageLast // the Final, and the Petite Final before it
)

// scheduled is a race as Build makes it, with what the scheduler needs:
// its event (index in the regatta), its round, whether it is a Petite
// Final, and how many rounds its event races.
type scheduled struct {
	race   Race
	event  int
	round  int
	petite bool
	rounds int
}

// sizeRank orders boat sizes small to large: 1x, then 2x and 2-, then 4x,
// 4+ and 4-, then 8+; anything else after.
func sizeRank(class string) int {
	_, _, boats := classParts(class)
	if len(boats) == 0 {
		return 4
	}
	switch boats[0] {
	case "1x":
		return 0
	case "2x", "2-":
		return 1
	case "4x", "4+", "4-":
		return 2
	case "8+":
		return 3
	}
	return 4
}

// classParts splits a class into its events ("W-1x & M-1x" is two) and each
// into gender and boat size: the first and last of its dashed parts.
func classParts(class string) (parts, genders, boats []string) {
	for _, part := range strings.Split(class, " & ") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		bits := strings.Split(part, "-")
		g, b := "", ""
		if len(bits) >= 2 {
			g, b = bits[0], bits[len(bits)-1]
		}
		parts, genders, boats = append(parts, part), append(genders, g), append(boats, b)
	}
	return parts, genders, boats
}

// pairKey is a class without its gender: W-Jr-1x and M-Jr-1x are both
// "Jr-1x", so the women's and men's events of a class race near each other.
func pairKey(class string) string {
	if i := strings.IndexByte(class, '-'); i > 0 {
		return class[i+1:]
	}
	return class
}

// layOut orders the races by the layout, numbered from 1. LayoutRC keeps
// them as given.
func (o Options) layOut(items []scheduled, r Regatta) []Race {
	out := make([]Race, len(items))
	if o.Layout == LayoutRC || len(items) == 0 {
		for i, it := range items {
			out[i] = it.race
		}
		return out
	}
	n := len(items)

	// Each slot's start after the first, from the centers and breaks after
	// race numbers - the same whichever race takes the slot.
	slots := make([]Race, n)
	for i := range slots {
		slots[i].Number = i + 1
	}
	off := o.startOffsets(slots)

	// The priority: the layout's key, then RC's order to break ties.
	pairFirst := map[string]int{} // a class pair's first event in RC order
	for i, ev := range r.Events {
		if _, ok := pairFirst[pairKey(ev.Class)]; !ok {
			pairFirst[pairKey(ev.Class)] = i
		}
	}
	prio := make([]int, n)
	for i := range prio {
		prio[i] = i
	}
	// Round by round, as RC's order runs - every first round, then the
	// semi-finals, then the finals - which leaves each event's rounds time
	// apart; within a round, small boats to large, the women's and men's
	// events of a class together. Longest events first lifts the events
	// with semi-finals to the front of each round, so they start early.
	key := func(i int) []int {
		it := items[i]
		semis := 1
		if o.Layout == LayoutLongestFirst && it.rounds >= 3 {
			semis = 0
		}
		round := it.round
		if o.Layout == LayoutHeatsFirst && o.heatsFor(it.race.Class) && it.rounds == 1 {
			round = stageLast // a straight final races with the finals
		}
		return []int{round, semis, sizeRank(it.race.Class), pairFirst[pairKey(it.race.Class)], it.event, i}
	}
	sort.SliceStable(prio, func(a, b int) bool {
		ka, kb := key(prio[a]), key(prio[b])
		for x := range ka {
			if ka[x] != kb[x] {
				return ka[x] < kb[x]
			}
		}
		return false
	})

	// Who is in each race, for hot docks: the people in its crews, and its
	// entries for shared hulls. Later rounds hold placeholders, no one yet.
	crewOf := map[int][]int{}
	for _, ev := range r.Events {
		for _, e := range ev.Entries {
			crewOf[e.ID] = e.Crew
		}
	}
	people := make([]map[int]bool, n)
	entries := make([]map[int]bool, n)
	for i, it := range items {
		people[i], entries[i] = map[int]bool{}, map[int]bool{}
		for _, l := range it.race.Lanes[1:] {
			if l.EntryID == 0 || l.Placeholder || l.Scratched {
				continue
			}
			entries[i][l.EntryID] = true
			for _, p := range crewOf[l.EntryID] {
				people[i][p] = true
			}
		}
	}
	share := func(a, b int) bool {
		for p := range people[a] {
			if people[b][p] {
				return true
			}
		}
		for _, h := range o.Hulls {
			if entries[a][h.A] && entries[b][h.B] || entries[a][h.B] && entries[b][h.A] {
				return true
			}
		}
		return false
	}

	// An event's rounds: how many races each has, and which feed which.
	type evRound struct{ event, round int }
	count := map[evRound]int{}
	for _, it := range items {
		count[evRound{it.event, it.round}]++
	}
	feeder := func(it scheduled) int { // the round feeding it, or -1
		switch it.round {
		case stageSemi:
			return stageFirst
		case stageLast:
			if count[evRound{it.event, stageSemi}] > 0 {
				return stageSemi
			}
			if count[evRound{it.event, stageFirst}] > 0 && it.rounds > 1 {
				return stageFirst
			}
		}
		return -1
	}

	at := make([]int, n)
	for i := range at {
		at[i] = -1
	}
	placed := map[evRound]int{}
	ready := func(i int) bool { // its event's earlier rounds and races are placed
		it := items[i]
		for j := 0; j < i; j++ { // Heat 1 before Heat 2, Petite Final before Final: items are in label order
			if other := items[j]; other.event == it.event && other.round == it.round && at[j] < 0 {
				return false
			}
		}
		for round := stageFirst; round < it.round; round++ {
			if placed[evRound{it.event, round}] < count[evRound{it.event, round}] {
				return false
			}
		}
		return true
	}
	// An event's races in a round race back to back, and no break comes
	// between them: block is i and the rest of its round still to place.
	breakAfter := map[int]bool{} // by slot: a break after that slot's race
	for _, b := range o.Breaks {
		if b.After >= 1 && b.Length > 0 {
			breakAfter[b.After-1] = true
		}
	}
	block := func(i int) []int {
		var out []int
		for j := i; j < n; j++ {
			if other := items[j]; other.event == items[i].event && other.round == items[i].round && at[j] < 0 {
				out = append(out, j)
			}
		}
		return out
	}
	// fits reports whether i's block can start at slot k: no break inside
	// it, and each of its races, at the slot it would take, far enough from
	// the round feeding it and from any race sharing a rower or hull.
	fits := func(i, k int) bool {
		blk := block(i)
		m := len(blk)
		if k+m > n {
			return false
		}
		for x := k; x < k+m-1; x++ {
			if breakAfter[x] {
				return false
			}
		}
		for x, b := range blk {
			it, slot := items[b], k+x
			if f := feeder(it); f >= 0 && o.Recovery > 0 {
				for j, other := range items {
					if other.event == it.event && other.round == f && at[j] >= 0 && off[slot]-off[at[j]] < o.Recovery {
						return false
					}
				}
			}
			if o.HotDock > 0 {
				for j := range items {
					if at[j] >= 0 && share(b, j) && off[slot]-off[at[j]] < o.HotDock {
						return false
					}
				}
			}
		}
		return true
	}
	put := func(i, k int) {
		at[i] = k
		out[k] = items[i].race
		placed[evRound{items[i].event, items[i].round}]++
	}

	var forced []int // the rest of a round's block, to follow straight on
	for k := 0; k < n; k++ {
		if len(forced) > 0 {
			put(forced[0], k)
			forced = forced[1:]
			continue
		}
		pick, fallback := -1, -1
		for _, i := range prio {
			if at[i] >= 0 || !ready(i) {
				continue
			}
			if fallback < 0 {
				fallback = i
			}
			if fits(i, k) {
				pick = i
				break
			}
		}
		if pick < 0 {
			pick = fallback
		}
		forced = block(pick)[1:]
		put(pick, k)
	}
	return out
}

// RecoveryGap is a round starting less than the recovery time after a race
// of the round feeding it: Feeder races first, Race after, Minutes apart
// (negative when Race starts first).
type RecoveryGap struct {
	Feeder, Race int
	Minutes      int
}

// roundOf is the round a race's label names, and whether it names one:
// "Heat 2", "Semi Final 1", "Final", "Grand Final", "Petite Final".
// Flights have none.
func roundOf(flight string) (int, bool) {
	switch RoundBase(flight) {
	case roundHeat:
		return stageFirst, true
	case roundSemi:
		return stageSemi, true
	case roundFinal, roundGrand, roundPetite:
		return stageLast, true
	}
	return 0, false
}

// recoveryGaps finds each round starting less than the recovery time after
// a race of the round feeding it, by the races' labels: heats feed the
// semi-finals, the semi-finals (or, without them, the heats) the Final and
// the Petite Final. Only with heats. Sorted by the later race, then the
// feeder.
func (o Options) recoveryGaps(races []Race) []RecoveryGap {
	if !o.anyHeats() || o.Recovery <= 0 {
		return nil
	}
	off := o.startOffsets(races)
	type key struct {
		class string
		round int
	}
	byRound := map[key][]int{} // race indexes
	for i, r := range races {
		if round, ok := roundOf(r.Flight); ok {
			k := key{r.Class, round}
			byRound[k] = append(byRound[k], i)
		}
	}
	var out []RecoveryGap
	for i, r := range races {
		round, ok := roundOf(r.Flight)
		if !ok || round == stageFirst {
			continue
		}
		feed := byRound[key{r.Class, round - 1}]
		if round == stageLast && len(feed) == 0 {
			feed = byRound[key{r.Class, stageFirst}]
		}
		for _, j := range feed {
			if gap := off[i] - off[j]; gap < o.Recovery {
				out = append(out, RecoveryGap{Feeder: races[j].Number, Race: r.Number, Minutes: int(gap / time.Minute)})
			}
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Race != out[b].Race {
			return out[a].Race < out[b].Race
		}
		return out[a].Feeder < out[b].Feeder
	})
	return out
}
