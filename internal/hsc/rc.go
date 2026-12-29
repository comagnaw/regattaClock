// Package hsc is the Heat Sheet Creator's logic: it turns a RegattaCentral
// download (entries and crews - RC holds no race plan) into a draft Heat Sheet
// in the standard layout. The HSC window calls it; it has no UI of its own.
//
// Privacy: RC's data carries birth dates, emails and phone numbers. This
// package reads only what a heat sheet needs - event titles, entry ids and
// statuses, organisation names, and the stroke's name from the entry label -
// and never copies anything else into a draft, a note or a log line.
//
// See docs/features/personas/new/heat-sheet-creator.md ("Proof-of-concept
// plan") and docs/features/personas/hsc-rc-data-mapping.md.
package hsc

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Regatta is the part of a RegattaCentral regatta a heat sheet is built from.
type Regatta struct {
	Name string `json:"name"`
	// Date is the regatta's first day, at midnight in the regatta's own
	// timezone (UTC when RC's timezone can't be loaded).
	Date time.Time `json:"date"`
	// Venue is where it races ("Occoquan Reservoir, Fairfax Station, VA"),
	// Host who runs it, and Days how many days it races: to confirm the
	// regatta before its entries are downloaded.
	Venue string `json:"venue,omitempty"`
	Host  string `json:"host,omitempty"`
	Days  int    `json:"days,omitempty"`
	// Events in RC's own order (its sequence field).
	Events []Event `json:"events"`
}

// Event is one RC event and its entries, in the order RC lists them.
type Event struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"` // RC's title as written ("W - Jr 1x")
	Class    string  `json:"class"` // the heat sheet's form of it ("W-Jr-1x"); see BoatClass
	Sequence int     `json:"sequence"`
	Entries  []Entry `json:"entries"`
}

// Entry is one RC entry: a crew from one school in one event.
type Entry struct {
	ID      int `json:"id"`
	EventID int `json:"eventId"`
	// School is the organisation's name as RC has it, or the composite
	// crew's label. Matched against the HSC's school list when drafting.
	School string `json:"school"`
	// Stroke is the stroke seat's name as "I. Surname", from RC's entry
	// label ("Surname, I."). Empty when RC has no label.
	Stroke string `json:"stroke,omitempty"`
	// Scratched is true for an entry RC marks scratched (status SCR).
	Scratched bool `json:"scratched,omitempty"`
	// Boat is the school's order of its boats in the event - "A" its best,
	// then "B", "C" - from RC's seed field (not the coaches' ranking).
	// Empty when RC has none.
	Boat string `json:"boat,omitempty"`
	// Crew are the RC participant ids of the boat's rowers and coxswain,
	// coaches aside: a person in two crews races twice (hotdock.go). Ids
	// only - no names or other details are kept.
	Crew []int `json:"crew,omitempty"`
}

// RC's JSON, read field by field: only what a heat sheet needs is decoded.
type rcBulk struct {
	Data struct {
		Name        string `json:"name"`
		Timezone    string `json:"timezone"`
		PrimaryHost string `json:"primaryHost"`
		Venue       struct {
			Name   string `json:"name"`
			City   string `json:"city"`
			Region string `json:"region"`
		} `json:"venue"`
		RegattaDates  []int64   `json:"regattaDates"`
		Events        []rcEvent `json:"events"`
		Organizations []struct {
			ID   int    `json:"organizationId"`
			Name string `json:"name"`
		} `json:"organizations"`
	} `json:"data"`
}

type rcEvent struct {
	ID       int    `json:"eventId"`
	Title    string `json:"title"`
	Sequence int    `json:"sequence"`
}

type rcEntries struct {
	Data []rcEntry `json:"data"`
}

type rcEntry struct {
	ID             int    `json:"entryId"`
	EventID        int    `json:"eventId"`
	OrganizationID int    `json:"organizationId"`
	Label          string `json:"entryLabel"`
	Status         string `json:"status"`
	StatusCode     string `json:"statusCode"`
	Composite      bool   `json:"composite"`
	CompositeLabel string `json:"compositeLabel"`
	Seed           string `json:"seed"` // the boat letter, A / B / C
	Participants   []struct {
		ID   int    `json:"participantId"`
		Type string `json:"type"` // rower, coxswain or coach
	} `json:"entryParticipants"`
}

// ParseRegatta reads RC's bulk regatta response (Client.Bulk) and the entries
// of each event (Client.EventEntries, one response per event, in any order).
// Entries are attached to their events; an entry for an event the bulk
// response doesn't list is an error, since it would otherwise vanish.
func ParseRegatta(bulk json.RawMessage, entries ...json.RawMessage) (Regatta, error) {
	var b rcBulk
	if err := json.Unmarshal(bulk, &b); err != nil {
		return Regatta{}, fmt.Errorf("hsc: read RC regatta: %w", err)
	}
	r := Regatta{Name: strings.TrimSpace(b.Data.Name), Host: strings.TrimSpace(b.Data.PrimaryHost), Days: len(b.Data.RegattaDates)}
	var where []string
	for _, s := range []string{b.Data.Venue.Name, b.Data.Venue.City, b.Data.Venue.Region} {
		if s = strings.TrimSpace(s); s != "" {
			where = append(where, s)
		}
	}
	r.Venue = strings.Join(where, ", ")
	if len(b.Data.RegattaDates) > 0 {
		loc, err := time.LoadLocation(b.Data.Timezone)
		if err != nil || b.Data.Timezone == "" {
			loc = time.UTC
		}
		first := b.Data.RegattaDates[0]
		for _, d := range b.Data.RegattaDates[1:] {
			first = min(first, d)
		}
		t := time.UnixMilli(first).In(loc)
		r.Date = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	}

	orgs := make(map[int]string, len(b.Data.Organizations))
	for _, o := range b.Data.Organizations {
		orgs[o.ID] = strings.TrimSpace(o.Name)
	}

	byID := make(map[int]int, len(b.Data.Events))
	for _, e := range b.Data.Events {
		byID[e.ID] = len(r.Events)
		r.Events = append(r.Events, Event{
			ID: e.ID, Title: e.Title, Class: BoatClass(e.Title), Sequence: e.Sequence,
		})
	}

	for i, raw := range entries {
		var es rcEntries
		if err := json.Unmarshal(raw, &es); err != nil {
			return Regatta{}, fmt.Errorf("hsc: read RC entries (response %d): %w", i+1, err)
		}
		for _, x := range es.Data {
			ei, ok := byID[x.EventID]
			if !ok {
				return Regatta{}, fmt.Errorf("hsc: RC entry %d is for event %d, which the regatta doesn't list", x.ID, x.EventID)
			}
			school := orgs[x.OrganizationID]
			if x.Composite && strings.TrimSpace(x.CompositeLabel) != "" {
				school = strings.TrimSpace(x.CompositeLabel)
			}
			r.Events[ei].Entries = append(r.Events[ei].Entries, Entry{
				ID:        x.ID,
				EventID:   x.EventID,
				School:    school,
				Stroke:    StrokeName(x.Label),
				Scratched: strings.EqualFold(x.StatusCode, "SCR") || strings.EqualFold(x.Status, "Scratched"),
				Boat:      BoatLetter(x.Seed),
				Crew:      crewIDs(x),
			})
		}
	}

	sort.SliceStable(r.Events, func(i, j int) bool { return r.Events[i].Sequence < r.Events[j].Sequence })
	for i := range r.Events {
		es := r.Events[i].Entries
		sort.SliceStable(es, func(a, b int) bool { return es[a].ID < es[b].ID })
	}
	return r, nil
}

// LoadCapture reads a download saved by cmd/rcprobe: bulk.json plus one
// entries-<eventId>.json per event, all in dir. For development and tests;
// the HSC window downloads straight from RC.
func LoadCapture(dir string) (Regatta, error) {
	bulk, err := os.ReadFile(filepath.Join(dir, "bulk.json"))
	if err != nil {
		return Regatta{}, fmt.Errorf("hsc: read capture: %w", err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "entries-*.json"))
	if err != nil {
		return Regatta{}, fmt.Errorf("hsc: read capture: %w", err)
	}
	sort.Strings(files)
	entries := make([]json.RawMessage, 0, len(files))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return Regatta{}, fmt.Errorf("hsc: read capture: %w", err)
		}
		entries = append(entries, raw)
	}
	return ParseRegatta(bulk, entries...)
}

var (
	reHyphenSpace = regexp.MustCompile(`\s*-\s*`)
	reSpaces      = regexp.MustCompile(`\s+`)
)

// BoatClass turns an RC event title into the heat sheet's boat-class form, so
// every class on a draft is spelled one way however the regatta's events were
// typed into RC ("M-JR-4+" next to "M-Jr 1x" in one regatta):
//
//   - hyphens without spaces around them, remaining spaces as hyphens;
//   - the gender (the first part) in capitals: "M", "W";
//   - the boat (the last part) in lower case: "4x", "8+";
//   - a level in between in title case when it is a word ("Jr", "Fr") and
//     in capitals when it is a single letter ("N"); numbers as they are.
//
// "W - Jr 1x", "W-JR-1x" and "w-jr 1X" all become "W-Jr-1x"; "M -1 - 4x"
// becomes "M-1-4x".
func BoatClass(title string) string {
	s := strings.TrimSpace(title)
	s = reHyphenSpace.ReplaceAllString(s, "-")
	s = reSpaces.ReplaceAllString(s, "-")
	parts := strings.Split(s, "-")
	if len(parts) < 2 {
		return s
	}
	last := len(parts) - 1
	parts[0] = strings.ToUpper(parts[0])
	parts[last] = strings.ToLower(parts[last])
	for i := 1; i < last; i++ {
		parts[i] = levelCase(parts[i])
	}
	return strings.Join(parts, "-")
}

// levelCase spells a level part of a boat class: a word in title case ("Jr"),
// a single letter in capitals ("N"), anything with a digit as it is ("1",
// "1/2").
func levelCase(p string) string {
	if p == "" || strings.ContainsAny(p, "0123456789") {
		return p
	}
	if len(p) == 1 {
		return strings.ToUpper(p)
	}
	return strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
}

// StrokeName turns RC's entry label for the stroke seat ("Prentice, E.") into
// the heat sheet's form ("E. Prentice"). A label without a comma is returned
// trimmed, as written.
func StrokeName(label string) string {
	surname, initial, ok := strings.Cut(strings.TrimSpace(label), ",")
	if !ok {
		return strings.TrimSpace(label)
	}
	surname, initial = strings.TrimSpace(surname), strings.TrimSpace(initial)
	switch {
	case surname == "":
		return initial
	case initial == "":
		return surname
	}
	return initial + " " + surname
}

// crewIDs is an entry's rowers and coxswain by RC participant id.
func crewIDs(x rcEntry) []int {
	var out []int
	for _, p := range x.Participants {
		if p.ID != 0 && !strings.EqualFold(p.Type, "coach") {
			out = append(out, p.ID)
		}
	}
	return out
}

// Athletes counts the regatta's entered athletes - rowers and coxswains,
// from the crew lists - each once however many entries they are in: the
// people entered to race, not the seats filled down the course. Entries
// RegattaCentral marks scratched are left out. ok is false when no entry
// has a crew list (a download without them), so there is nothing to count.
func (r Regatta) Athletes() (n int, ok bool) {
	seen := map[int]bool{}
	for _, ev := range r.Events {
		for _, e := range ev.Entries {
			if len(e.Crew) > 0 {
				ok = true
			}
			if e.Scratched {
				continue
			}
			for _, p := range e.Crew {
				seen[p] = true
			}
		}
	}
	return len(seen), ok
}
