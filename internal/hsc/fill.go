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
	var advance int
	advanceOf := map[int]int{} // a source's own count, when the sources differ
	switch len(srcs) {
	case 2:
		p, advance = twoToFinal(roundHeat), 3
		if petite {
			p = twoToPetite(roundHeat)
		}
		// Seven boats, as Build makes them: the 3-boat heat sends Top 2,
		// the 4-boat heat Top 3, and the Final's lane 1 (3rd of the 3-boat
		// heat) stays empty.
		if small, big, ok := f.sevenBoatHeats(srcs); ok {
			if petite {
				return ErrSevenNoPetite
			}
			srcs = []int{small, big} // the pattern's heat 1 is the 3-boat heat
			p[0] = source{}
			advanceOf[small], advanceOf[big] = 2, 3
		}
	case 3:
		p, advance = threeToFinal, 2
		if petite {
			p = threeToPetite
		}
	default:
		return ErrFillSources
	}

	for i, s := range p {
		if s.place == 0 {
			t.Lanes[i+1] = Lane{} // a lane the progression leaves empty
			continue
		}
		t.Lanes[i+1] = Lane{School: ordinal(s.place), Info: f.raceLabel(srcs[s.race-1]), Placeholder: true}
	}
	for _, n := range srcs {
		r := &f.Placed.Races[n-1]
		advance := advance
		if a, ok := advanceOf[n]; ok {
			advance = a
		}
		switch {
		case petite:
			r.Progression = rule(advance, roundFinal, true)
		default:
			to := strings.TrimSpace(t.Flight)
			if to == "" {
				to = roundFinal
			}
			keepPetite := strings.Contains(r.Progression, roundPetite)
			r.Progression = rule(advance, to, keepPetite)
		}
	}
	return nil
}

// sevenBoatHeats reports whether two source races hold seven boats between
// them, three and four: small is the 3-boat race, big the 4-boat one.
func (f *File) sevenBoatHeats(srcs []int) (small, big int, ok bool) {
	a, b := f.Placed.Races[srcs[0]-1].Boats(), f.Placed.Races[srcs[1]-1].Boats()
	switch {
	case a == 3 && b == 4:
		return srcs[0], srcs[1], true
	case a == 4 && b == 3:
		return srcs[1], srcs[0], true
	}
	return 0, 0, false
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
