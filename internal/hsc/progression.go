package hsc

import (
	"fmt"
	"strings"
)

// Progressions follow the VASRA "Standard Progression (Lane Assignment) From
// Heats to Finals" reference (docs/features/personas/reference/
// Progressions.pdf): how many heats an event's entry count needs, how many
// boats each heat advances, and which lane each advancing boat takes in the
// next round - top boats to the inner lanes, and no boat beside one from its
// own previous race.
//
// Round names and the advance wording are the app's own ("Top 3 to Grand
// Final, Next 3 to Petite Final"; "Semi Final", "Petite Final"), the form
// published results already use (examples/web-results/README.md). An event
// with a Petite Final races a Grand Final; one without, a Final
// (author, 2027-01-01).

const (
	roundHeat   = "Heat"
	roundSemi   = "Semi Final"
	roundFinal  = "Final"
	roundPetite = "Petite Final"
	roundGrand  = "Grand Final" // the Final of an event with a Petite Final
	roundFlight = "Flight"
)

// maxProgression is the largest event the reference covers.
const maxProgression = 24

// source is where a boat in a later round comes from: its place in an
// earlier race of the event ("1st Heat 2").
type source struct {
	place int    // 1 for the winner
	round string // roundHeat or roundSemi
	race  int    // which heat or semi-final, from 1
}

func (s source) String() string {
	return ordinal(s.place) + " " + s.from()
}

// from is the race the boat comes from: "Heat 2".
func (s source) from() string {
	return fmt.Sprintf("%s %d", s.round, s.race)
}

// ordinal writes 1 as "1st", 2 as "2nd", and so on.
func ordinal(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return fmt.Sprintf("%d%s", n, suffix)
}

// pattern is one later race's lanes 1-6, as sources.
type pattern [Lanes]source

// The reference's lane patterns. Each takes the round its boats come from.
//
// Two races to a final (MiddleOutLowAlternatingReverse): 2 heats of 7-12
// entries, or the 2 semi-finals of 19-24 entries; each advances 3.
func twoToFinal(round string) pattern {
	return pattern{{3, round, 1}, {2, round, 2}, {1, round, 1}, {1, round, 2}, {2, round, 1}, {3, round, 2}}
}

func twoToPetite(round string) pattern {
	return pattern{{6, round, 1}, {5, round, 2}, {4, round, 1}, {4, round, 2}, {5, round, 1}, {6, round, 2}}
}

// Three heats to a final (MiddleOutHigh), 13-18 entries; each advances 2.
var (
	threeToFinal = pattern{
		{2, roundHeat, 3}, {2, roundHeat, 1}, {1, roundHeat, 2}, {1, roundHeat, 1}, {1, roundHeat, 3}, {2, roundHeat, 2},
	}
	threeToPetite = pattern{
		{4, roundHeat, 3}, {4, roundHeat, 1}, {3, roundHeat, 2}, {3, roundHeat, 1}, {3, roundHeat, 3}, {4, roundHeat, 2},
	}
)

// Four heats to two semi-finals (MiddleOutLow), 19-24 entries; each heat
// advances 3.
var (
	fourToSemi1 = pattern{
		{3, roundHeat, 1}, {2, roundHeat, 4}, {1, roundHeat, 1}, {1, roundHeat, 4}, {2, roundHeat, 1}, {3, roundHeat, 4},
	}
	fourToSemi2 = pattern{
		{3, roundHeat, 2}, {2, roundHeat, 3}, {1, roundHeat, 2}, {1, roundHeat, 3}, {2, roundHeat, 2}, {3, roundHeat, 3},
	}
)

// laterRace is a placeholder race the progression adds after the heats.
type laterRace struct {
	label       string // "Semi Final 1", "Final", "Grand Final", "Petite Final"
	progression string // the race's own advance rule, for a semi-final
	lanes       pattern
}

// plan is an event's progression: the advance rule printed on each heat, and
// the later races it implies, in race order.
type plan struct {
	heatRule  string
	heatRules []string // per heat, when they differ (seven boats); else heatRule
	semis     []laterRace
	finals    []laterRace // the Petite Final, when there is one, then the (Grand) Final
}

// ruleFor is heat i's advance rule (from 0).
func (p plan) ruleFor(i int) string {
	if i < len(p.heatRules) {
		return p.heatRules[i]
	}
	return p.heatRule
}

// rule writes an advance rule: "Top 3 to Final", or with a Petite Final
// "Top 3 to Grand Final, Next 3 to Petite Final". to is the round the top
// boats go to; a Final with a Petite Final is written Grand Final.
func rule(n int, to string, petite bool) string {
	final := to == roundFinal || to == roundGrand
	if petite && to == roundFinal {
		to = roundGrand
	}
	r := fmt.Sprintf("Top %d to %s", n, to)
	if petite && final {
		r += fmt.Sprintf(", Next %d to %s", n, roundPetite)
	}
	return r
}

// finalName is the name of an event's last race: Grand Final when it has a
// Petite Final, else Final.
func finalName(petite bool) string {
	if petite {
		return roundGrand
	}
	return roundFinal
}

// IsFinalRound reports whether a race's round is a final of any kind:
// Final, Grand Final or Petite Final.
func IsFinalRound(round string) bool {
	switch strings.ToLower(strings.TrimSpace(round)) {
	case strings.ToLower(roundFinal), strings.ToLower(roundGrand), strings.ToLower(roundPetite):
		return true
	}
	return false
}

// RuleChoices are the advance rules the reference uses, worded as Build and
// FillFromRaces write them, for the HSC to pick from.
func RuleChoices() []string {
	return []string{
		rule(3, roundFinal, false),
		rule(3, roundFinal, true),
		rule(2, roundFinal, false),
		rule(2, roundFinal, true),
		rule(3, roundSemi, false),
	}
}

// RoundKind is a round the HSC can give a race; a numbered one is written
// with its number ("Heat 2").
type RoundKind struct {
	Name     string
	Numbered bool
}

// RoundKinds are the rounds the HSC can give a race, in the order they are
// offered.
func RoundKinds() []RoundKind {
	return []RoundKind{
		{roundHeat, true}, {roundSemi, true}, {roundFinal, false}, {roundGrand, false}, {roundPetite, false}, {"Flight", true},
	}
}

// progressionFor is the plan for an event racing heats with the given number
// of boats. ok is false when the reference has no progression for it: six
// boats or fewer race a straight final, and more than 24 is beyond the table.
func progressionFor(boats int, petite bool) (p plan, ok bool) {
	finals := func(toFinal, toPetite pattern) []laterRace {
		var fs []laterRace
		if petite {
			fs = append(fs, laterRace{label: roundPetite, lanes: toPetite})
		}
		return append(fs, laterRace{label: finalName(petite), lanes: toFinal})
	}
	switch {
	case boats <= Lanes || boats > maxProgression:
		return plan{}, false
	case boats == 7:
		// Seven boats: heat 1 has three and sends two to the Final, heat 2
		// has four and sends three (VASRA Rankings and Seedings). The
		// Final is the 2-heat pattern without 3rd in heat 1, so lane 1 is
		// empty. Four boats are left over, too few for a Petite Final.
		final := twoToFinal(roundHeat)
		final[0] = source{}
		return plan{
			heatRules: []string{rule(2, roundFinal, false), rule(3, roundFinal, false)},
			finals:    []laterRace{{label: roundFinal, lanes: final}},
		}, true
	case boats <= 12:
		return plan{
			heatRule: rule(3, roundFinal, petite),
			finals:   finals(twoToFinal(roundHeat), twoToPetite(roundHeat)),
		}, true
	case boats <= 18:
		return plan{
			heatRule: rule(2, roundFinal, petite),
			finals:   finals(threeToFinal, threeToPetite),
		}, true
	}
	semiRule := rule(3, roundFinal, petite)
	return plan{
		heatRule: rule(3, roundSemi, petite),
		semis: []laterRace{
			{label: roundSemi + " 1", progression: semiRule, lanes: fourToSemi1},
			{label: roundSemi + " 2", progression: semiRule, lanes: fourToSemi2},
		},
		finals: finals(twoToFinal(roundSemi), twoToPetite(roundSemi)),
	}, true
}
