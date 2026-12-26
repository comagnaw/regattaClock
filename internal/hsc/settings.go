package hsc

import (
	"errors"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// Split values: how an event too big for one race is split. Settings.Split
// is "" until the HSC chooses; the choice is required, never defaulted.
const (
	SplitFlights = "flights"
	SplitHeats   = "heats"
)

// DefaultCenter is the standard center, in minutes, until the HSC sets one.
const DefaultCenter = 7

// ErrNoSplit is returned by Settings.Options before the HSC has chosen
// flights or heats.
var ErrNoSplit = errors.New("hsc: choose flights or heats")

// Settings are the HSC's choices for one regatta, as the draft file keeps
// them. Times are in whole minutes.
type Settings struct {
	Split        string      `json:"split,omitempty"` // SplitFlights, SplitHeats, or ""
	PetiteFinals bool        `json:"petiteFinals,omitempty"`
	FirstStart   string      `json:"firstStart,omitempty"` // 24-hour "HH:MM"
	Center       int         `json:"center,omitempty"`     // minutes; 0 uses DefaultCenter
	Breaks       []Gap       `json:"breaks,omitempty"`
	Centers      []Gap       `json:"centers,omitempty"` // center changes, each holding until the next
	Seeds        map[int]int `json:"seeds,omitempty"`   // RC entry id -> seed
	// Exhibition and Scratched mark entries by RC entry id: racing for
	// exhibition, or scratched by the HSC (RC's own scratches are left off
	// the draft). They follow the boat wherever it is placed.
	Exhibition map[int]bool `json:"exhibition,omitempty"`
	Scratched  map[int]bool `json:"scratched,omitempty"`
	// EventOrder is the order the HSC puts the events in, by RC event id:
	// Build lays out first rounds, then semi-finals, then finals in it.
	// Events not in it follow in RC's order. Empty is RC's order.
	EventOrder []int `json:"eventOrder,omitempty"`
}

// Gap is a break, or a center change, after a race.
type Gap struct {
	After   int `json:"after"`
	Minutes int `json:"minutes"`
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
		Exhibition: s.Exhibition,
		Scratched:  s.Scratched,
		EventOrder: s.EventOrder,
		Heats:      s.Split == SplitHeats,
		FirstStart: strings.TrimSpace(s.FirstStart),
		Center:     time.Duration(s.CenterMinutes()) * time.Minute,
	}
	o.PetiteFinals = o.Heats && s.PetiteFinals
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

// OrderEvents is events in order, by RC event id: those order names first,
// in its order, then the rest in their own order. Ids order names that
// aren't events are skipped.
func OrderEvents(events []Event, order []int) []Event {
	if len(order) == 0 {
		return events
	}
	at := map[int]int{}
	for i, ev := range events {
		at[ev.ID] = i
	}
	used := map[int]bool{}
	out := make([]Event, 0, len(events))
	for _, id := range order {
		if i, ok := at[id]; ok && !used[id] {
			used[id] = true
			out = append(out, events[i])
		}
	}
	for _, ev := range events {
		if !used[ev.ID] {
			out = append(out, ev)
		}
	}
	return out
}
