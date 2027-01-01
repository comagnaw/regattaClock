package hsc

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Split values: how an event too big for one race is split. Settings.Split
// is "" until the HSC chooses; the choice is required, never defaulted.
const (
	SplitFlights = "flights"
	SplitHeats   = "heats"
	// SplitByLevel races the levels in Settings.HeatLevels in heats and
	// every other level in flights (levels.go).
	SplitByLevel = "levels"
)

// DefaultCenter is the standard center, in minutes, until the HSC sets one.
const DefaultCenter = 7

// ErrNoSplit is returned by Settings.Options before the HSC has chosen
// flights or heats.
var ErrNoSplit = errors.New("hsc: choose flights or heats")

// Settings are the HSC's choices for one regatta, as the draft file keeps
// them. Times are in whole minutes.
type Settings struct {
	Split        string `json:"split,omitempty"` // SplitFlights, SplitHeats, SplitByLevel, or ""
	PetiteFinals bool   `json:"petiteFinals,omitempty"`
	// HeatLevels are the levels that race heats with SplitByLevel ("1",
	// "2", "Jr"); nil uses DefaultHeatLevels, an empty list ticks none. Kept
	// in the draft, one regatta's choice: never carried to the next.
	HeatLevels []string    `json:"heatLevels"`
	FirstStart string      `json:"firstStart,omitempty"` // 24-hour "HH:MM"
	Center     int         `json:"center,omitempty"`     // minutes; 0 uses DefaultCenter
	Breaks     []Gap       `json:"breaks,omitempty"`
	Centers    []Gap       `json:"centers,omitempty"` // center changes, each holding until the next
	Seeds      map[int]int `json:"seeds,omitempty"`   // RC entry id -> coaches' ranking
	// Boats are the HSC's boat letters (A, B, ...) by RC entry id, where
	// they differ from RC's - a coach's accommodations can reorder a
	// school's boats after entry.
	Boats map[int]string `json:"boats,omitempty"`
	// Draw is the random draw that orders unranked boats; 0 until the
	// first build sets one. Redraw sets a new one.
	Draw int64 `json:"draw,omitempty"`
	// HotDock is the least time, in minutes, between two races that share
	// a rower, coxswain or hull; 0 uses DefaultHotDock.
	HotDock int `json:"hotDock,omitempty"`
	// Hulls are pairs of entries sharing a boat (hull), by RC entry id:
	// coaches say so in their accommodations; RC doesn't know.
	Hulls []HullPair `json:"hulls,omitempty"`
	// Exhibition and Scratched mark entries by RC entry id: racing for
	// exhibition, or scratched by the HSC (RC's own scratches are left off
	// the draft). They follow the boat wherever it is placed.
	Exhibition map[int]bool `json:"exhibition,omitempty"`
	Scratched  map[int]bool `json:"scratched,omitempty"`
	// Layout is how the races are ordered (see Layout); "" is
	// RegattaCentral's event order.
	Layout Layout `json:"layout,omitempty"`
	// Recovery is the least time, in minutes, between a round and the round
	// it feeds; 0 uses DefaultRecovery.
	Recovery int `json:"recovery,omitempty"`
	// SmallRace is the most crews a first-round race can hold and still be
	// listed as small - worth merging, as RDs merge two-boat events into
	// another class's race; 0 uses DefaultSmallRace, 1 lists none.
	SmallRace int `json:"smallRace,omitempty"`
	// WriteIns are entries the HSC made by hand (writein.go), joined to
	// their events whenever the draft is made.
	WriteIns []WriteIn `json:"writeIns,omitempty"`
	// LastWriteIn is the lowest write-in id ever given out, so a deleted
	// write-in's id is never reused: a new one with the old id would take
	// its ranking, marks and - by the draw - its lane.
	LastWriteIn int `json:"lastWriteIn,omitempty"`
}

// RecoveryMinutes is the recovery time in force: Recovery, or
// DefaultRecovery.
func (s Settings) RecoveryMinutes() int {
	if s.Recovery <= 0 {
		return DefaultRecovery
	}
	return s.Recovery
}

// DefaultSmallRace is the most crews a race listed as small holds when
// Settings.SmallRace is blank.
const DefaultSmallRace = 3

// SmallRaceMax is the small-race size in force: SmallRace, or
// DefaultSmallRace.
func (s Settings) SmallRaceMax() int {
	if s.SmallRace <= 0 {
		return DefaultSmallRace
	}
	return s.SmallRace
}

// Gap is a break, or a center change, after a race.
type Gap struct {
	After   int `json:"after"`
	Minutes int `json:"minutes"`
}

// HullPair is two entries sharing a hull.
type HullPair struct {
	A int `json:"a"`
	B int `json:"b"`
}

// DefaultHotDock is the hot-dock gap, in minutes, until the HSC sets one:
// 40 gives time for a hull swap and for rowers hot-seating between crews
// (author, 2027-01-01).
const DefaultHotDock = 40

// HotDockMinutes is the hot-dock gap in force: HotDock, or DefaultHotDock.
func (s Settings) HotDockMinutes() int {
	if s.HotDock <= 0 {
		return DefaultHotDock
	}
	return s.HotDock
}

// CenterMinutes is the standard center in force: Center, or DefaultCenter
// when it isn't set.
func (s Settings) CenterMinutes() int {
	if s.Center <= 0 {
		return DefaultCenter
	}
	return s.Center
}

// Options turns the settings into draft options. list is the HSC's school
// list, already loaded; nil writes RC's names as they are.
func (s Settings) Options(list *schools.List) (Options, error) {
	if s.Split == "" {
		return Options{}, ErrNoSplit
	}
	o := Options{
		Schools:    list,
		Seeds:      s.Seeds,
		Boats:      s.Boats,
		Draw:       s.Draw,
		HotDock:    time.Duration(s.HotDockMinutes()) * time.Minute,
		Hulls:      s.Hulls,
		Exhibition: s.Exhibition,
		Scratched:  s.Scratched,
		Heats:      s.Split == SplitHeats,
		FirstStart: strings.TrimSpace(s.FirstStart),
		Center:     time.Duration(s.CenterMinutes()) * time.Minute,
		Layout:     s.Layout,
		Recovery:   time.Duration(s.RecoveryMinutes()) * time.Minute,
	}
	if s.Split == SplitByLevel {
		o.HeatLevels = slices.Clone(s.heatLevels())
		if o.HeatLevels == nil {
			o.HeatLevels = []string{} // none ticked: every event races flights
		}
	}
	o.PetiteFinals = o.anyHeats() && s.PetiteFinals
	if len(s.Centers) > 0 {
		o.Centers = map[int]time.Duration{}
		for _, g := range s.Centers {
			o.Centers[g.After] = time.Duration(g.Minutes) * time.Minute
		}
	}
	for _, g := range s.Breaks {
		o.Breaks = append(o.Breaks, Break{After: g.After, Length: time.Duration(g.Minutes) * time.Minute})
	}
	return o, nil
}
