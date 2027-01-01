package hsc

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Progression placeholders for races the HSC adds by hand - an event split
// into heats in the draft, and the Final they feed. Build writes these for
// the events it plans; FillFromRaces writes them, with the same reference
// lane patterns, for a race added afterwards. SetPlaceholder writes one lane
// for what the patterns don't cover.

// ErrFillSources is returned by FillFromRaces for a number of earlier races
// the reference has no pattern for.
var ErrFillSources = errors.New("hsc: fill a final from 2 or 3 heats, or 2 semi-finals")

// ErrSevenNoPetite is returned for a Petite Final filled from two heats of
// seven boats: four are left over, too few for one.
var ErrSevenNoPetite = errors.New("hsc: two heats of seven boats have no Petite Final")

// ErrRaceHasCrews is returned when placeholders would replace a crew.
var ErrRaceHasCrews = errors.New("hsc: the race holds crews - unplace or move them first")

// FillFromRaces writes the progression placeholders of race target from
// the earlier races sources: their places, in the reference's lanes, and
// under each the race it comes from, as that race is labelled ("Heat 2").
// A target whose round is a Petite Final takes the places after those the
// Final takes. Each source's advance rule is set to match ("Top 3 to
// Final"; with ", Next 3 to Petite Final" once a Petite Final is filled
// from it too). Placeholders already in the target are replaced; a crew in
// it refuses the fill.
func (f *File) FillFromRaces(target int, sources []int) error {
	t, err := f.race(target)
	if err != nil {
		return err
	}
	srcs := append([]int(nil), sources...)
	sort.Ints(srcs)
	for i, n := range srcs {
		if _, err := f.race(n); err != nil {
			return err
		}
		if n >= target {
			return fmt.Errorf("hsc: race %d isn't before race %d", n, target)
		}
		if i > 0 && srcs[i-1] == n {
			return fmt.Errorf("hsc: race %d is given twice", n)
		}
	}
	for _, l := range t.Lanes[1:] {
		if !l.Placeholder && !l.empty() {
			return ErrRaceHasCrews
		}
	}

	petite := strings.Contains(strings.ToLower(t.Flight), strings.ToLower(roundPetite))
	var p pattern
	var base int // what each source advances when its heat is full
	switch len(srcs) {
	case 2:
		p, base = twoToFinal(roundHeat), 3
		if petite {
			p = twoToPetite(roundHeat)
		}
		if petite && f.sevenBoats(srcs) {
			return ErrSevenNoPetite
		}
	case 3:
		p, base = threeToFinal, 2
		if petite {
			p = threeToPetite
		}
	default:
		return ErrFillSources
	}

	// A heat advances one fewer than its boats, never more than base: the
	// 3-boat heat of seven sends Top 2. A race with no boats yet is taken
	// as full.
	boats := map[int]int{}
	advance := map[int]int{}
	for _, n := range srcs {
		b := f.Placed.Races[n-1].advancing()
		boats[n], advance[n] = b, base
		if b > 0 && b-1 < base {
			advance[n] = max(b-1, 1)
		}
	}
	slot := heatSlots(p, srcs, advance, base)

	for i, s := range p {
		n := slot[s.race-1]
		place := s.place
		if petite {
			place = s.place - base + advance[n] // "Next" follows the source's own Top
		}
		if s.place == 0 || !petite && place > advance[n] {
			t.Lanes[i+1] = Lane{} // a lane the progression leaves empty
			continue
		}
		t.Lanes[i+1] = Lane{School: ordinal(place), Info: f.raceLabel(n), Placeholder: true}
	}
	for _, n := range srcs {
		r := &f.Placed.Races[n-1]
		switch {
		case petite:
			r.Progression = rule(advance[n], roundFinal, true)
		default:
			to := strings.TrimSpace(t.Flight)
			if to == "" {
				to = roundFinal
			}
			// A Final keeps the Petite Final its feeders had; written as
			// the Grand Final it is then (rule).
			keepPetite := strings.Contains(r.Progression, roundPetite)
			r.Progression = rule(advance[n], to, keepPetite)
		}
	}
	return nil
}

// heatSlots says which source race fills each heat of pattern p: slot[k]
// is the race for the pattern's heat k+1. Sources advancing a full base
// keep their order; a short heat takes the slot whose lowest place sits in
// an outside lane - lane 1, then lane 6 - so the lane its missing boat
// would fill is an edge one, as Build leaves lane 1 empty for seven boats.
func heatSlots(p pattern, srcs []int, advance map[int]int, base int) []int {
	slot := make([]int, len(srcs))
	var short, full []int
	for _, n := range srcs {
		if advance[n] < base {
			short = append(short, n)
		} else {
			full = append(full, n)
		}
	}
	sort.SliceStable(short, func(i, j int) bool { return advance[short[i]] < advance[short[j]] })
	for _, lane := range []int{0, Lanes - 1} {
		if len(short) == 0 {
			break
		}
		if k := p[lane].race - 1; k < len(slot) && slot[k] == 0 {
			slot[k], short = short[0], short[1:]
		}
	}
	full = append(full, short...) // a third short heat takes what's left
	for k := range slot {
		if slot[k] == 0 {
			slot[k], full = full[0], full[1:]
		}
	}
	return slot
}

// sevenBoats reports whether two source races hold seven boats between
// them, three and four - the reference gives those no Petite Final.
func (f *File) sevenBoats(srcs []int) bool {
	a, b := f.Placed.Races[srcs[0]-1].advancing(), f.Placed.Races[srcs[1]-1].advancing()
	return a == 3 && b == 4 || a == 4 && b == 3
}

// advancing counts the boats in a race that can advance: placed crews,
// not scratched, not racing for exhibition.
func (r Race) advancing() int {
	n := 0
	for _, l := range r.Lanes[1:] {
		if l.School != "" && !l.Placeholder && !l.Scratched && !l.Exhibition {
			n++
		}
	}
	return n
}

// SetPlaceholder writes one progression placeholder at s: the place the
// boat must finish (1 for the winner) in the earlier race from, labelled as
// that race is ("Heat 2"). The lane must be empty or hold a placeholder.
func (f *File) SetPlaceholder(s Spot, place, from int) error {
	l, err := f.lane(s)
	if err != nil {
		return err
	}
	if _, err := f.race(from); err != nil {
		return err
	}
	if from >= s.Race {
		return fmt.Errorf("hsc: race %d isn't before race %d", from, s.Race)
	}
	if place < 1 || place > Lanes {
		return fmt.Errorf("hsc: place %d isn't from 1 to %d", place, Lanes)
	}
	if !l.Placeholder && !l.empty() {
		return ErrRaceHasCrews
	}
	*l = Lane{School: ordinal(place), Info: f.raceLabel(from), Placeholder: true}
	return nil
}

// raceLabel is how a placeholder names race n: its round ("Heat 2"), or
// "Race n" when it has none.
func (f *File) raceLabel(n int) string {
	if fl := strings.TrimSpace(f.Placed.Races[n-1].Flight); fl != "" {
		return fl
	}
	return fmt.Sprintf("Race %d", n)
}
