package hsc

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Lanes is the number of lanes a heat sheet race has.
const Lanes = 6

// laneOrder is the order boats fill a first-round race's lanes: from the
// middle out, so the best seed takes lane 3, the next lane 4, then 2, 5, 1
// and 6. This is the pattern the RD's own seeded heat sheets follow
// (hsc-rc-data-mapping.md).
var laneOrder = [Lanes]int{3, 4, 2, 5, 1, 6}

// rankings are the rankings that place and print in the event of class:
// heats are ranked, flights are not (practice racing, drawn at random), so
// an event racing flights has none.
func (o Options) rankings(class string) map[int]int {
	if !o.heatsFor(class) {
		return nil
	}
	return o.Seeds
}

// lastBoats are the boats of the event of class seeded after every other:
// exhibition boats, in heats only (flights are drawn).
func (o Options) lastBoats(class string) map[int]bool {
	if !o.heatsFor(class) {
		return nil
	}
	return o.Exhibition
}

// Options shape a draft. The zero value is valid: RC's school names as
// written, no seeds, flights, and no start times.
type Options struct {
	// Schools is the HSC's school list. An RC name it knows (by name or
	// alias) is written as the list's school name; one it doesn't know is
	// written as RC has it and reported in Notes.UnknownSchools. Nil writes
	// every RC name as is.
	Schools *schools.List

	// Seeds maps an RC entry id to its seed (1 is the best), from the
	// coaches' rankings the HSC operator enters. Seeds start blank: an entry
	// without one is placed after every seeded entry in its event.
	Seeds map[int]int
	// Draw orders the unranked boats: the random draw, kept in the draft
	// so a rebuild places them the same way (see drawKey). Any value is a
	// draw; a new one draws again.
	Draw int64
	// Boats are the HSC's boat letters by RC entry id, replacing RC's; see
	// PrintedBoats.
	Boats map[int]string
	// HotDock is the least time between two races sharing a rower,
	// coxswain or hull; Hulls are the entries that share one. See
	// hotDocks.
	HotDock time.Duration
	Hulls   []HullPair
	// letters are the boat letters to print, worked out from the regatta
	// by withLetters.
	letters map[int]string
	// Exhibition and Scratched mark entries by RC entry id (see
	// Settings.Exhibition). An exhibition boat counts toward an event's
	// size, and so its heats and advance rule, as it still takes a lane; it
	// just doesn't take a place, which the app's results already handle.
	Exhibition, Scratched map[int]bool

	// Heats chooses how an event with more boats than lanes is split, a
	// choice the HSC makes per regatta:
	//
	//   - false, flights ("Flight 1", "Flight 2"): practice racing with no
	//     ranking and nothing after it, usual early in the season;
	//   - true, heats ("Heat 1", ...) feeding later rounds by the progression
	//     reference: each heat prints its advance rule, and the Semi Final,
	//     Final and Petite Final races are added as placeholders. An event
	//     of six or fewer boats races a straight "Final".
	//
	// HeatLevels, when not nil, decides per event instead (Heats by level):
	// an event whose level is in it races heats, any other flights.
	Heats      bool
	HeatLevels []string
	// PetiteFinals adds a Petite Final for the next boats after those that
	// reach the Final. Only with Heats; the reference marks it VSRC-only.
	PetiteFinals bool

	// FirstStart is the first race's start, 24-hour "HH:MM". Empty leaves
	// every race's time blank, and the rest of the timing is unused.
	FirstStart string
	// Center is the standard time between one race's start and the next.
	// Needed with FirstStart.
	Center time.Duration
	// Centers changes the center from a particular race on: Centers[7] is
	// the gap between race 7's start and race 8's, and between every later
	// pair of races until the next change.
	Centers map[int]time.Duration
	// Breaks add time after particular races, on top of that race's center.
	Breaks []Break

	// Layout orders the races (layout.go); LayoutRC, the zero value, is
	// RegattaCentral's event order.
	Layout Layout
	// Recovery is the least time between a round's start and the start of
	// the round it feeds. The scheduler keeps it; Notes.Recovery reports
	// where the draft doesn't.
	Recovery time.Duration
}

// Break is a pause in racing after a race.
type Break struct {
	After  int           // the race number the break follows
	Length time.Duration // added to the gap before the next race
}

// Draft is a heat sheet built from RC: the first round in RC's event order,
// then any later rounds, numbered from 1.
type Draft struct {
	Name  string
	Date  time.Time
	Races []Race
	// Breaks are the breaks between races, in race order, each shown on
	// the sheet as a bar after its race.
	Breaks []BreakBar
	// Unplaced are boats taken out of their races and not placed again; the
	// sheet doesn't show them.
	Unplaced []Lane
	Notes    Notes
	// Links are every pair of races sharing a rower, coxswain or hull,
	// however far apart, sorted by the earlier race then the later: the
	// Hot Docks window's list. Notes.HotDocks are those too close.
	Links []HotDock
}

// BreakBar is one break between two races. Breaks after the same race are
// one bar, their lengths added.
type BreakBar struct {
	After  int // the race before the break
	Length time.Duration
	// Start and End are 24-hour "HH:MM": when the next race would have
	// started, and when it does. Empty without a first start.
	Start, End string
}

// Race is one block of the heat sheet.
type Race struct {
	Number int    `json:"number"`
	Time   string `json:"time,omitempty"` // 24-hour "HH:MM", or empty
	Class  string `json:"class"`          // boat class, e.g. "W-Jr-1x"
	// Flight is the race's round: "Flight 2", "Heat 1", "Semi Final 2",
	// "Final", "Petite Final"; empty for an event in one race of flights.
	Flight string `json:"flight,omitempty"`
	// Progression is the race's advance rule ("Top 3 to Final, Next 3 to
	// Petite Final"), empty when nothing follows.
	Progression string `json:"progression,omitempty"`
	// Lanes holds lanes 1-6 at Lanes[1] to Lanes[6]; Lanes[0] is unused.
	Lanes [Lanes + 1]Lane `json:"lanes"`
}

// Boats is the number of lanes with a boat in them: a school. A later
// round's lane that only names where its boat will come from is empty.
func (r Race) Boats() int {
	n := 0
	for _, l := range r.Lanes[1:] {
		if l.School != "" && !l.Placeholder && !l.Scratched {
			n++
		}
	}
	return n
}

// Lane is one lane of a race. Its three fields are the lane's three rows on
// the sheet.
type Lane struct {
	// EntryID is the RC entry the boat came from; 0 in a later round. The
	// draft file keeps it, so a boat is always traced to its entry; it is
	// not written to the exported sheet.
	EntryID int `json:"entryId,omitempty"`
	// School is row 1: the school. In a later round it holds the place the
	// boat must finish ("1st") until the RD writes in the school.
	School string `json:"school,omitempty"`
	// Info is row 2: the seed, when there is one. In a later round, the
	// race the boat comes from ("Heat 2"); it stays when the RD replaces
	// the place with the school, as RDs have written finals by hand.
	Info  string `json:"info,omitempty"`
	Rower string `json:"rower,omitempty"` // row 3: the stroke, "I. Surname"
	// Exhibition marks a boat racing for exhibition, not for a place: the
	// sheet adds "EXH" to its info row, which the app reads as EXH.
	// Set from Settings.Exhibition whenever the draft is made.
	Exhibition bool `json:"exhibition,omitempty"`
	// Scratched marks a boat the HSC has scratched: the sheet's info row
	// reads "SCR", which the app reads as a scratch. It keeps its lane
	// and doesn't count as a boat. Set from Settings.Scratched.
	Scratched bool `json:"scratched,omitempty"`
	// Placeholder marks a later-round lane not yet filled: its School is a
	// place, not a boat.
	Placeholder bool `json:"placeholder,omitempty"`
	// Event is the boat's own event when it races in another event's race
	// - merged in, or moved there - and "" otherwise. The sheet prints it in
	// the info row, as RDs have, which the app's reader takes as the boat's
	// event. Worked out each time the draft is made, never stored.
	Event string `json:"-"`
	// Boat is the letter printed after the school when it has more than one
	// boat in the event ("B"), from PrintedBoats. Worked out each time the
	// draft is made, never stored, so a changed letter follows the boat.
	Boat string `json:"-"`
}

// InfoText is the lane's info row as the sheet prints it: the seed, the
// boat's own event when it races in another's ("2 M-2x"), then "EXH" for
// an exhibition boat, which prints no seed - it races for practice and is
// seeded last whatever its ranking (author, 2026-12-31); just "SCR" for a
// scratched one.
func (l Lane) InfoText() string {
	if l.Scratched {
		return scratchedWord
	}
	info := l.Info
	if l.Exhibition {
		info = ""
	}
	var parts []string
	for _, p := range []string{info, l.Event} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if l.Exhibition {
		parts = append(parts, exhibitionWord)
	}
	return strings.Join(parts, " ")
}

// The words the app's heat sheet reader takes as a lane's status - the
// same codes the app shows in its Place column, and RC's own. The reader
// takes "EXH" anywhere in the info row (after a seed, "1 EXH") and "SCR"
// only as the whole row, which is how they are written here.
const (
	exhibitionWord = "EXH"
	scratchedWord  = "SCR"
)

// Notes is what the HSC operator should know about a draft: things the draft
// left out or couldn't resolve. None of it stops a draft being written.
type Notes struct {
	// UnknownSchools are RC organisation names the school list doesn't
	// know, sorted. Each is on the sheet as RC wrote it; adding it as an
	// alias in the school list fixes the next draft.
	UnknownSchools []string `json:"unknownSchools,omitempty"`
	// Scratched are entries RC marks scratched, left off the sheet.
	Scratched []NotedEntry `json:"scratched,omitempty"`
	// EmptyEvents are events with no entries left to race, left off the
	// sheet. Boat classes, in RC's event order.
	EmptyEvents []string `json:"emptyEvents,omitempty"`
	// UnknownSeeds are seeded entry ids the regatta doesn't have (or has
	// only as scratched), sorted. Their seeds were ignored.
	UnknownSeeds []int `json:"unknownSeeds,omitempty"`
	// SingleBoatRaces are the numbers of first-round races with only one
	// boat. The RD usually merges such an event into a compatible race; the
	// draft leaves that to them.
	SingleBoatRaces []int `json:"singleBoatRaces,omitempty"`
	// SmallRaces are the numbers of first-round races with two crews up to
	// Settings.SmallRaceMax - small fields an RD may merge into another
	// race, for competition and a shorter day. The reference sets no
	// minimum; this is a prompt, not a rule. Worked out each time the
	// draft is made.
	SmallRaces []int `json:"-"`
	// EmptyRaces are the numbers of races with no boat left to race -
	// every lane empty, or only scratched boats - left by hand edits. A
	// later round holding only placeholders isn't one. Worked out each
	// time the draft is made.
	EmptyRaces []int `json:"-"`
	// MissingRounds are the numbers of races whose advance rule names a
	// round their event doesn't have: heats whose Final was removed, or
	// made by hand. Re-deal Event adds it. Worked out each time the draft
	// is made.
	MissingRounds []int `json:"-"`
	// SideBySide are the numbers of races with two boats of one school in
	// adjacent lanes - crews that practise together, which the RD may want
	// apart. Worked out each time the draft is made.
	SideBySide []int `json:"-"`
	// HotDocks are pairs of races too close together for a rower,
	// coxswain or hull they share. Worked out each time the draft is made.
	HotDocks []HotDock `json:"-"`
	// Recovery are rounds starting less than the recovery time after the
	// round feeding them. Worked out whenever the draft is made.
	Recovery []RecoveryGap `json:"-"`
	// BeyondProgression are events racing heats with more boats than the
	// progression reference covers (24): their heats have no advance rule
	// and no later rounds. Boat classes, in RC's event order.
	BeyondProgression []string `json:"beyondProgression,omitempty"`
	// UnusedTiming are race numbers a center override or break names that
	// the draft doesn't have (or the last race, which nothing follows),
	// sorted. They were ignored.
	UnusedTiming []int `json:"unusedTiming,omitempty"`
}

// NotedEntry identifies an entry in Notes the way the sheet would show it.
type NotedEntry struct {
	EntryID int    `json:"entryId"`
	Class   string `json:"class"`
	School  string `json:"school"`
	Stroke  string `json:"stroke,omitempty"`
}

// Build drafts a heat sheet from an RC regatta.
func Build(r Regatta, opts Options) (Draft, error) {
	if err := opts.validate(); err != nil {
		return Draft{}, err
	}
	opts.letters = PrintedBoats(r, opts.Boats, opts.Schools)

	d := Draft{Name: r.Name, Date: r.Date}
	unknown := map[string]bool{}
	seedUsed := map[int]bool{}
	school := func(rcName string) string {
		if opts.Schools == nil || rcName == "" {
			return rcName
		}
		if m := opts.Schools.Match(rcName); m.Known {
			return m.School
		}
		unknown[rcName] = true
		return rcName
	}

	// Later rounds follow the whole first round: every event's semi-finals,
	// then every event's finals, in event order - the order Al Urquia ran,
	// and LayoutRC's. The other layouts reorder them (layout.go), so each
	// race keeps its event and round.
	var first, semis, finals []scheduled
	later := func(class string, lr laterRace) Race {
		race := Race{Class: class, Flight: lr.label, Progression: lr.progression}
		for i, src := range lr.lanes {
			if src.place == 0 {
				continue // a lane the progression leaves empty
			}
			race.Lanes[i+1] = Lane{School: ordinal(src.place), Info: src.from(), Placeholder: true}
		}
		return race
	}

	for evIdx, ev := range r.Events {
		var racing []Entry
		for _, e := range ev.Entries {
			if e.Scratched {
				d.Notes.Scratched = append(d.Notes.Scratched, NotedEntry{
					EntryID: e.ID, Class: ev.Class, School: school(e.School), Stroke: e.Stroke,
				})
				continue
			}
			racing = append(racing, e)
		}
		if len(racing) == 0 {
			d.Notes.EmptyEvents = append(d.Notes.EmptyEvents, ev.Class)
			continue
		}

		// Ranked boats first, then the unranked by the draw, dealt in a
		// snake (seeding.go).
		ids := make([]int, len(racing))
		byID := make(map[int]Entry, len(racing))
		for k, e := range racing {
			ids[k], byID[e.ID] = e.ID, e
		}
		heats := opts.heatsFor(ev.Class)
		ranks := opts.rankings(ev.Class)
		order, ranked := seedOrder(ids, ranks, opts.lastBoats(ev.Class), opts.Draw)
		sevenBoatSwap(order, ranked, heats)

		races := (len(racing) + Lanes - 1) / Lanes
		block := make([]Race, races)
		p, progresses := plan{}, false
		if heats {
			p, progresses = progressionFor(len(racing), opts.PetiteFinals)
			if len(racing) > maxProgression {
				d.Notes.BeyondProgression = append(d.Notes.BeyondProgression, ev.Class)
			}
		}
		for i := range block {
			block[i].Class = ev.Class
			switch {
			case heats && races == 1:
				block[i].Flight = roundFinal
			case heats:
				block[i].Flight = fmt.Sprintf("%s %d", roundHeat, i+1)
				block[i].Progression = p.ruleFor(i)
			case races > 1:
				block[i].Flight = fmt.Sprintf("Flight %d", i+1)
			}
		}
		for i, id := range order {
			e := byID[id]
			lane := Lane{EntryID: e.ID, School: school(e.School), Rower: e.Stroke, Boat: opts.letters[e.ID],
				Exhibition: opts.Exhibition[e.ID], Scratched: opts.Scratched[e.ID]}
			if s, ok := ranks[e.ID]; ok {
				lane.Info = strconv.Itoa(s)
				seedUsed[e.ID] = true
			} else if _, ok := opts.Seeds[e.ID]; ok {
				seedUsed[e.ID] = true // a flight event's ranking: known, just not used
			}
			r, ln := seat(i, races)
			block[r].Lanes[ln] = lane
		}
		ptrs := make([]*Race, len(block))
		for k := range block {
			ptrs[k] = &block[k]
		}
		separate(ptrs, rankedSet(order[:ranked]))
		rounds := 1
		if progresses {
			rounds = 2
			if len(p.semis) > 0 {
				rounds = 3
			}
		}
		for _, race := range block {
			first = append(first, scheduled{race: race, event: evIdx, round: stageFirst, rounds: rounds})
		}

		if progresses {
			for _, lr := range p.semis {
				semis = append(semis, scheduled{race: later(ev.Class, lr), event: evIdx, round: stageSemi, rounds: rounds})
			}
			for _, lr := range p.finals {
				finals = append(finals, scheduled{race: later(ev.Class, lr), event: evIdx, round: stageLast,
					petite: lr.label == roundPetite, rounds: rounds})
			}
		}
	}

	items := append(append(first, semis...), finals...)
	d.Races = opts.layOut(items, r)
	for i := range d.Races {
		d.Races[i].Number = i + 1
		// One boat in a first-round race (later rounds hold placeholders).
		if !d.Races[i].hasPlaceholder() && d.Races[i].Boats() == 1 {
			d.Notes.SingleBoatRaces = append(d.Notes.SingleBoatRaces, d.Races[i].Number)
		}
		if len(d.Races[i].SideBySide()) > 0 {
			d.Notes.SideBySide = append(d.Notes.SideBySide, d.Races[i].Number)
		}
	}
	d.Notes.UnusedTiming = opts.schedule(d.Races)
	d.Breaks = opts.breakBars(d.Races)
	d.Notes.HotDocks = opts.hotDocks(d.Races, r)
	d.Links = opts.allLinks(d.Races, r)
	d.Notes.Recovery = opts.recoveryGaps(d.Races)

	for name := range unknown {
		d.Notes.UnknownSchools = append(d.Notes.UnknownSchools, name)
	}
	sort.Strings(d.Notes.UnknownSchools)
	for id := range opts.Seeds {
		if opts.anyHeats() && !seedUsed[id] {
			d.Notes.UnknownSeeds = append(d.Notes.UnknownSeeds, id)
		}
	}
	sort.Ints(d.Notes.UnknownSeeds)
	return d, nil
}

// validate checks the options a draft can't be built without.
func (o Options) validate() error {
	if o.PetiteFinals && !o.anyHeats() {
		return fmt.Errorf("hsc: petite finals need heats; flights have no later rounds")
	}
	if o.FirstStart == "" {
		return nil
	}
	if _, err := time.Parse("15:04", strings.TrimSpace(o.FirstStart)); err != nil {
		return fmt.Errorf("hsc: first start %q is not a 24-hour HH:MM time", o.FirstStart)
	}
	if o.Center <= 0 {
		return fmt.Errorf("hsc: a first start needs a center: the time between race starts")
	}
	for race, c := range o.Centers {
		if c <= 0 {
			return fmt.Errorf("hsc: the center after race %d must be more than zero", race)
		}
	}
	for _, b := range o.Breaks {
		if b.Length <= 0 {
			return fmt.Errorf("hsc: the break after race %d needs a length", b.After)
		}
	}
	return nil
}

// schedule sets each race's start from the timing options, and returns the
// race numbers an override or break names that no gap follows, sorted. It
// does nothing without a first start.
// breakBars lists the breaks that fall between two of races, one per race
// they follow, in race order. A break after a race no race follows is left
// out (schedule notes it).
func (o Options) breakBars(races []Race) []BreakBar {
	length := map[int]time.Duration{}
	for _, b := range o.Breaks {
		if b.After >= 1 && b.After < len(races) {
			length[b.After] += b.Length
		}
	}
	var out []BreakBar
	for n, l := range length {
		bar := BreakBar{After: n, Length: l}
		// Race n+1 is races[n]: the break ends at its start.
		if end := races[n].Time; end != "" {
			t, _ := time.Parse("15:04", end)
			bar.Start, bar.End = t.Add(-l).Format("15:04"), end
		}
		out = append(out, bar)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].After < out[j].After })
	return out
}

// offsets is each race's start after the first race's: the centers in
// force (gap, after race n) and the breaks (extra, after race n).
func (o Options) offsets(races []Race, gap, extra map[int]time.Duration) []time.Duration {
	out := make([]time.Duration, len(races))
	var t time.Duration
	center := o.Center // a change stays in force until the next one
	for i := range races {
		out[i] = t
		n := races[i].Number
		if c, ok := gap[n]; ok {
			center = c
		}
		t += center + extra[n]
	}
	return out
}

// startOffsets is each race's start after the first race's, from the
// centers and breaks, whether or not the draft has a first start.
func (o Options) startOffsets(races []Race) []time.Duration {
	gap := map[int]time.Duration{}
	for n, c := range o.Centers {
		gap[n] = c
	}
	extra := map[int]time.Duration{}
	for _, b := range o.Breaks {
		extra[b.After] += b.Length
	}
	return o.offsets(races, gap, extra)
}

func (o Options) schedule(races []Race) []int {
	if o.FirstStart == "" {
		return nil
	}
	gap := map[int]time.Duration{} // after race n
	unused := map[int]bool{}
	valid := func(n int) bool { return n >= 1 && n < len(races) }
	for n, c := range o.Centers {
		if !valid(n) {
			unused[n] = true
			continue
		}
		gap[n] = c
	}
	extra := map[int]time.Duration{}
	for _, b := range o.Breaks {
		if !valid(b.After) {
			unused[b.After] = true
			continue
		}
		extra[b.After] += b.Length
	}

	t, _ := time.Parse("15:04", strings.TrimSpace(o.FirstStart))
	for i, off := range o.offsets(races, gap, extra) {
		races[i].Time = t.Add(off).Format("15:04")
	}

	var out []int
	for n := range unused {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}
