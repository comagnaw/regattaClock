package hsc

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// A small, made-up regatta in RC's response shape. Names are invented; the
// real downloads stay in the git-ignored internal/regattacentral/testdata.
const testBulk = `{"success":true,"data":{
  "name":"Test Spring Regatta","timezone":"US/Eastern",
  "regattaDates":[1774076400000],
  "events":[
    {"eventId":20,"title":"M - Jr 2x","sequence":2},
    {"eventId":10,"title":"W-Jr 1x","sequence":1},
    {"eventId":30,"title":"W - 2 - 8+","sequence":3}
  ],
  "organizations":[
    {"organizationId":1,"name":"Lakeside Crew"},
    {"organizationId":2,"name":"Hillview High School"}
  ]}}`

const testEntries10 = `{"data":[
  {"entryId":102,"eventId":10,"organizationId":2,"entryLabel":"Rivers, B.","status":"OK","statusCode":"OK","seed":"A",
   "entryParticipants":[{"participantId":7,"type":"rower"},{"participantId":8,"type":"coxswain"},{"participantId":9,"type":"coach"}]},
  {"entryId":101,"eventId":10,"organizationId":1,"entryLabel":"Stone, A.","status":"OK","statusCode":"OK","seed":" b "},
  {"entryId":103,"eventId":10,"organizationId":1,"entryLabel":"Marsh, C.","status":"Scratched","statusCode":"SCR"}
]}`

const testEntries20 = `{"data":[
  {"entryId":201,"eventId":20,"organizationId":1,"entryLabel":"Brook, D.","status":"OK","statusCode":"OK",
   "composite":true,"compositeLabel":"Lakeside/Hillview"}
]}`

func TestParseRegatta(t *testing.T) {
	r, err := ParseRegatta(json.RawMessage(testBulk), json.RawMessage(testEntries20), json.RawMessage(testEntries10))
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Test Spring Regatta" {
		t.Errorf("Name = %q", r.Name)
	}
	// 1774076400000 is 2026-03-21 07:00 UTC: the 21st in US/Eastern.
	if got := r.Date.Format("2006-01-02 15:04"); got != "2026-03-21 00:00" {
		t.Errorf("Date = %s, want the 21st at local midnight", got)
	}
	if loc := r.Date.Location().String(); loc != "US/Eastern" && loc != "UTC" {
		t.Errorf("Date location = %s", loc)
	}

	var order []string
	for _, e := range r.Events {
		order = append(order, e.Class)
	}
	if got := strings.Join(order, " "); got != "W-Jr-1x M-Jr-2x W-2-8+" {
		t.Errorf("events in sequence order = %q", got)
	}

	jr1x := r.Events[0]
	if len(jr1x.Entries) != 3 {
		t.Fatalf("W-Jr-1x entries = %d, want 3", len(jr1x.Entries))
	}
	// Entries in id order, whatever order RC sent them in.
	if jr1x.Entries[0].ID != 101 || jr1x.Entries[0].School != "Lakeside Crew" || jr1x.Entries[0].Stroke != "A. Stone" {
		t.Errorf("first entry = %+v", jr1x.Entries[0])
	}
	// The crew is the rowers and coxswain by participant id; coaches aside.
	if got := jr1x.Entries[1].Crew; len(got) != 2 || got[0] != 7 || got[1] != 8 {
		t.Errorf("crew = %v, want [7 8]", got)
	}
	// RC's seed is the boat letter, in capitals; an entry without one has none.
	if jr1x.Entries[0].Boat != "B" || jr1x.Entries[1].Boat != "A" || jr1x.Entries[2].Boat != "" {
		t.Errorf("boats = %q %q %q", jr1x.Entries[0].Boat, jr1x.Entries[1].Boat, jr1x.Entries[2].Boat)
	}
	if !jr1x.Entries[2].Scratched || jr1x.Entries[0].Scratched {
		t.Errorf("scratched flags = %v %v", jr1x.Entries[0].Scratched, jr1x.Entries[2].Scratched)
	}
	if got := r.Events[1].Entries[0].School; got != "Lakeside/Hillview" {
		t.Errorf("composite school = %q, want the composite label", got)
	}
	if n := len(r.Events[2].Entries); n != 0 {
		t.Errorf("W-2-8+ entries = %d, want none", n)
	}
}

func TestParseRegattaEntryForUnknownEvent(t *testing.T) {
	stray := `{"data":[{"entryId":9,"eventId":99,"organizationId":1,"status":"OK"}]}`
	if _, err := ParseRegatta(json.RawMessage(testBulk), json.RawMessage(stray)); err == nil {
		t.Fatal("an entry for an event the regatta doesn't list should be an error")
	}
}

func TestParseRegattaBadJSON(t *testing.T) {
	if _, err := ParseRegatta(json.RawMessage(`{`)); err == nil {
		t.Error("bad bulk JSON should be an error")
	}
	if _, err := ParseRegatta(json.RawMessage(testBulk), json.RawMessage(`[`)); err == nil {
		t.Error("bad entries JSON should be an error")
	}
}

func TestParseRegattaUnknownTimezone(t *testing.T) {
	bulk := strings.Replace(testBulk, "US/Eastern", "Nowhere/Special", 1)
	r, err := ParseRegatta(json.RawMessage(bulk))
	if err != nil {
		t.Fatal(err)
	}
	if r.Date.Location() != time.UTC || r.Date.Day() != 21 {
		t.Errorf("Date = %v, want the 21st in UTC", r.Date)
	}
}

func TestBoatClass(t *testing.T) {
	cases := map[string]string{
		"W - Jr 1x":    "W-Jr-1x",
		"W-Jr 1x":      "W-Jr-1x",
		"M -1 - 4x":    "M-1-4x",
		"W -1- 4x":     "W-1-4x",
		"W - Fr -  4+": "W-Fr-4+",
		"M-JR-4+":      "M-Jr-4+",
		"W-JR-4x":      "W-Jr-4x",
		"w-jr 1X":      "W-Jr-1x",
		"M - N - 8+":   "M-N-8+",
		"W - Fr - 8+":  "W-Fr-8+",
		"W-1/2-8+":     "W-1/2-8+",
		"M-1x":         "M-1x",
		"Mixed":        "Mixed",
		"  M-1x ":      "M-1x",
		"W - Jr  8+":   "W-Jr-8+",
		"":             "",
	}
	for in, want := range cases {
		if got := BoatClass(in); got != want {
			t.Errorf("BoatClass(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStrokeName(t *testing.T) {
	cases := map[string]string{
		"Prentice, E.":  "E. Prentice",
		" Smith ,  J. ": "J. Smith",
		"Van Dyke, A.":  "A. Van Dyke",
		"Solo":          "Solo",
		", K.":          "K.",
		"Lone,":         "Lone",
		"":              "",
	}
	for in, want := range cases {
		if got := StrokeName(in); got != want {
			t.Errorf("StrokeName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Athletes counts each rower and coxswain once, across entries, leaving out
// entries scratched in RegattaCentral; with no crew lists there is no count.
func TestAthletes(t *testing.T) {
	r := Regatta{Events: []Event{
		{Entries: []Entry{{ID: 1, Crew: []int{7}}, {ID: 2, Crew: []int{8}}, {ID: 3, Crew: []int{9}, Scratched: true}}},
		{Entries: []Entry{{ID: 4, Crew: []int{7, 10, 11}}}}, // 7 races twice: counted once
	}}
	if n, ok := r.Athletes(); n != 4 || !ok {
		t.Errorf("athletes = %d, %v; want 4 (7, 8, 10, 11)", n, ok)
	}
	if _, ok := (Regatta{Events: []Event{{Entries: []Entry{{ID: 1}}}}}).Athletes(); ok {
		t.Error("a count without crew lists")
	}
}

// The overview reads the venue, host and days, to confirm a regatta before
// its entries are downloaded.
func TestParseRegattaOverview(t *testing.T) {
	bulk := []byte(`{"data": {"name": " Polar Bear ", "timezone": "US/Eastern", "primaryHost": "VASRA",
		"regattaDates": [1773403200000, 1773489600000],
		"venue": {"name": "Occoquan Reservoir", "city": "Fairfax Station", "region": "VA"},
		"events": [], "organizations": []}}`)
	r, err := ParseRegatta(bulk)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Polar Bear" || r.Host != "VASRA" || r.Days != 2 || r.Venue != "Occoquan Reservoir, Fairfax Station, VA" {
		t.Errorf("overview = %+v", r)
	}
}
