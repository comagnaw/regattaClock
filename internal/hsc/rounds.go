package hsc

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Empty races and missing rounds: loose ends hand edits leave. A race whose
// boats were all moved out, or are all scratched, races nothing; heats whose
// Final was removed, or that were made by hand, advance to a round the
// event doesn't have. Both are noted on the draft (File.Draft), and
// Re-deal Event adds the missing rounds (RedealEvent).

// ErrSemisByHand is returned by RedealEvent when an event's heats advance
// to semi-finals it doesn't have, and its heats aren't the ones the
// reference's layout gives it (split or merged by hand): the reference has
// no pattern for those semi-finals.
var ErrSemisByHand = errors.New("hsc: the heats advance to semi-finals the reference has no pattern for - add them by hand")

// emptyRace reports whether race r has no boat left to race: every lane
// empty, or only scratched boats. A later round holding only placeholders
// isn't empty: its boats come from results.
func emptyRace(r Race) bool {
	return r.Boats() == 0 && !r.hasPlaceholder()
}

// namedRounds are the rounds an advance rule sends boats to:
// "Top 3 to Grand Final, Next 3 to Petite Final" names Grand Final and
// Petite Final.
func namedRounds(rule string) []string {
	var out []string
	for part := range strings.SplitSeq(rule, ",") {
		if _, to, ok := strings.Cut(part, " to "); ok {
			if to = strings.TrimSpace(to); to != "" {
				out = append(out, to)
			}
		}
	}
	return out
}

// roundBase is a race's round without its number: "Heat 2" is Heat, and a
// Grand Final is the event's Final.
func roundBase(flight string) string {
	fl := strings.TrimSpace(flight)
	if base, _, ok := roundNumber(fl); ok {
		fl = base
	}
	if strings.EqualFold(fl, roundGrand) {
		return roundFinal
	}
	return fl
}

func sameClass(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// roundsOf are the numbers of class's races in round base, in order.
func roundsOf(races []Race, class, base string) []int {
	var out []int
	for _, r := range races {
		if sameClass(r.Class, class) && strings.EqualFold(roundBase(r.Flight), roundBase(base)) {
			out = append(out, r.Number)
		}
	}
	return out
}

// missingRounds are the numbers of races with an advance rule naming a
// round their event (races of the same class) doesn't have.
func missingRounds(races []Race) []int {
	var out []int
	for _, r := range races {
		for _, to := range namedRounds(r.Progression) {
			if len(roundsOf(races, r.Class, to)) == 0 {
				out = append(out, r.Number)
				break
			}
		}
	}
	return out
}

// needs reports which later rounds class's advance rules name: semi-finals,
// the Final (named Final or Grand Final), the Petite Final.
func needs(races []Race, class string) (semi, final, petite bool, finalName string) {
	finalName = roundFinal
	for _, r := range races {
		if !sameClass(r.Class, class) {
			continue
		}
		for _, to := range namedRounds(r.Progression) {
			switch roundBase(to) {
			case roundSemi:
				semi = true
			case roundFinal:
				final = true
				if strings.EqualFold(to, roundGrand) {
					finalName = roundGrand
				}
			case roundPetite:
				petite = true
			}
		}
	}
	if petite {
		finalName = roundGrand
	}
	return semi, final, petite, finalName
}

// addMissingRounds gives class's races the later rounds their advance rules
// name and the draft doesn't have. Semi-finals come from the event's fresh
// layout, when its heats are the draft's; a Final or Petite Final is added
// and filled from the semi-finals, else the heats (FillFromRaces), the
// recovery time after the last of them - a Petite Final just before its
// Final, a Final just after its Petite Final. Rounds already there are
// left as they are.
func (f *File) addMissingRounds(class string, list *schools.List) error {
	semi, _, _, _ := needs(f.Placed.Races, class)
	heats := roundsOf(f.Placed.Races, class, roundHeat)
	if semi && len(roundsOf(f.Placed.Races, class, roundSemi)) == 0 {
		if err := f.addSemis(class, heats, list); err != nil {
			return err
		}
	}
	// The semi-finals' own rules name the Final.
	_, final, petite, finalName := needs(f.Placed.Races, class)
	sources := roundsOf(f.Placed.Races, class, roundSemi)
	if len(sources) == 0 {
		sources = heats
	}
	if len(sources) == 0 {
		return nil
	}
	last := slices.Max(sources)
	petites := func() []int { return roundsOf(f.Placed.Races, class, roundPetite) }
	if final && len(roundsOf(f.Placed.Races, class, roundFinal)) == 0 {
		at := f.recoveryAfter(last, list)
		if p := petites(); len(p) > 0 {
			at = p[0] // just after its Petite Final
		}
		n, err := f.AddRace(at, class, finalName)
		if err != nil {
			return err
		}
		if err := f.FillFromRaces(n, sources); err != nil {
			return err
		}
	}
	if petite && len(petites()) == 0 {
		at := f.recoveryAfter(last, list)
		if fs := roundsOf(f.Placed.Races, class, roundFinal); len(fs) > 0 {
			at = fs[0] - 1 // just before its Final
		}
		n, err := f.AddRace(at, class, roundPetite)
		if err != nil {
			return err
		}
		if err := f.FillFromRaces(n, sources); err != nil {
			return err
		}
	}
	return nil
}

// addSemis adds class's semi-finals as its fresh layout has them, the
// recovery time after its last heat. The draft's heats must be the
// layout's: as many, labelled the same.
func (f *File) addSemis(class string, heats []int, list *schools.List) error {
	var ev *Event
	reg := f.Entries()
	for i := range reg.Events {
		if sameClass(reg.Events[i].Class, class) {
			ev = &reg.Events[i]
		}
	}
	if ev == nil || len(heats) == 0 {
		return ErrSemisByHand
	}
	fresh, err := f.freshEvent(*ev, list)
	if err != nil {
		return err
	}
	var freshHeats []string
	var semis []Race
	for _, r := range fresh {
		switch roundBase(r.Flight) {
		case roundHeat:
			freshHeats = append(freshHeats, strings.TrimSpace(r.Flight))
		case roundSemi:
			semis = append(semis, r)
		}
	}
	var draftHeats []string
	for _, n := range heats {
		draftHeats = append(draftHeats, f.raceLabel(n))
	}
	if len(semis) == 0 || !slices.Equal(freshHeats, draftHeats) {
		return ErrSemisByHand
	}
	at := f.recoveryAfter(slices.Max(heats), list)
	for _, s := range semis {
		n, err := f.AddRace(at, class, s.Flight)
		if err != nil {
			return err
		}
		r := &f.Placed.Races[n-1]
		r.Progression, r.Lanes = s.Progression, s.Lanes
		at = n
	}
	return nil
}

// placedState is what an edit can change of a placement, to put back when
// it fails part way.
type placedState struct {
	races           []Race
	lanes           []Lane
	breaks, centers []Gap
	sizes           map[int]int
}

func (f *File) savePlaced() placedState {
	return placedState{
		races:   slices.Clone(f.Placed.Races),
		lanes:   slices.Clone(f.Placed.Unplaced),
		breaks:  slices.Clone(f.Settings.Breaks),
		centers: slices.Clone(f.Settings.Centers),
		sizes:   maps.Clone(f.Placed.Sizes),
	}
}

func (f *File) restorePlaced(s placedState) {
	f.Placed.Races, f.Placed.Unplaced = s.races, s.lanes
	f.Settings.Breaks, f.Settings.Centers = s.breaks, s.centers
	f.Placed.Sizes = s.sizes
}
