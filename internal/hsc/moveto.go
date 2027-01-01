package hsc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Moving several races at once - an event's whole round, say its four heats
// - to a slot in the day. The races keep their order and are put back
// together; breaks and center changes stay at their positions, as with
// MoveRace.

// RoundBase is a race's round without its number: "Heat" for "Heat 3",
// "Semi Final" for "Semi Final 1", "Final" for "Final"; "" for none.
func RoundBase(flight string) string {
	f := strings.TrimSpace(flight)
	if i := strings.LastIndexByte(f, ' '); i > 0 {
		if _, err := strconv.Atoi(f[i+1:]); err == nil {
			return f[:i]
		}
	}
	return f
}

// RoundGroup is the races of race n's class in the same kind of round
// (Heat 1-4 together), in race order. A race with no round is a group of
// one.
func RoundGroup(races []Race, n int) []int {
	if n < 1 || n > len(races) {
		return nil
	}
	r := races[n-1]
	kind := strings.ToLower(RoundBase(r.Flight))
	if kind == "" {
		return []int{n}
	}
	var out []int
	for _, o := range races {
		if o.Class == r.Class && strings.ToLower(RoundBase(o.Flight)) == kind {
			out = append(out, o.Number)
		}
	}
	return out
}

// MovedRaces is races with the races numbered move taken out and put back
// together, in their order, just before race before (len(races)+1 for the
// end), renumbered; first is the first moved race's new number. before may
// not be one of the races moved.
func MovedRaces(races []Race, move []int, before int) (out []Race, first int, err error) {
	if len(move) == 0 {
		return nil, 0, fmt.Errorf("hsc: no races to move")
	}
	moving := map[int]bool{}
	for _, n := range move {
		if n < 1 || n > len(races) {
			return nil, 0, fmt.Errorf("hsc: there is no race %d", n)
		}
		if moving[n] {
			return nil, 0, fmt.Errorf("hsc: race %d is given twice", n)
		}
		moving[n] = true
	}
	if before < 1 || before > len(races)+1 {
		return nil, 0, fmt.Errorf("hsc: there is no race %d to move before", before)
	}
	if moving[before] {
		return nil, 0, fmt.Errorf("hsc: race %d is one of the races moved", before)
	}
	nums := append([]int(nil), move...)
	sort.Ints(nums)
	var group, rest []Race
	for _, n := range nums {
		group = append(group, races[n-1])
	}
	at := -1
	for _, r := range races {
		if r.Number == before {
			at = len(rest)
		}
		if !moving[r.Number] {
			rest = append(rest, r)
		}
	}
	if at < 0 {
		at = len(rest)
	}
	out = append(append(append([]Race(nil), rest[:at]...), group...), rest[at:]...)
	for i := range out {
		out[i].Number = i + 1
	}
	return out, at + 1, nil
}

// MoveRaces moves the races numbered move to just before race before
// (len+1 for the end) - see MovedRaces - and returns the first moved
// race's new number.
func (f *File) MoveRaces(move []int, before int) (int, error) {
	if f.Placed == nil {
		return 0, ErrNotBuilt
	}
	out, first, err := MovedRaces(f.Placed.Races, move, before)
	if err != nil {
		return 0, err
	}
	f.Placed.Races = out
	f.renumberRounds()
	return first, nil
}

// roundStage is when a kind of round races in an event: first rounds,
// then semi-finals, then finals; -1 for a round the order doesn't cover.
func roundStage(kind string) int {
	switch strings.ToLower(kind) {
	case strings.ToLower(roundHeat), "flight":
		return 0
	case strings.ToLower(roundSemi):
		return 1
	case strings.ToLower(roundFinal), strings.ToLower(roundGrand), strings.ToLower(roundPetite):
		return 2
	}
	return -1
}

// OutOfOrder names the first race of class that races before a round that
// feeds it ("Semi Final 1", "Heat 4"), or "" when the class's rounds are
// in order.
func OutOfOrder(races []Race, class string) (later, earlier string) {
	for i, a := range races {
		if a.Class != class {
			continue
		}
		sa := roundStage(RoundBase(a.Flight))
		if sa <= 0 {
			continue
		}
		for _, b := range races[i+1:] {
			if b.Class == class {
				if sb := roundStage(RoundBase(b.Flight)); sb >= 0 && sb < sa {
					return a.Flight, b.Flight
				}
			}
		}
	}
	return "", ""
}
