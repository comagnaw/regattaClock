package hsc

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBoatLetter(t *testing.T) {
	for in, want := range map[string]string{"A": "A", " b ": "B", "": "", "AB": "", "1": "", "C": "C"} {
		if got := BoatLetter(in); got != want {
			t.Errorf("BoatLetter(%q) = %q, want %q", in, got, want)
		}
	}
}

// boatRegatta has Lakeside's A and B in the 1x (and a scratched C), its
// only 2x, and Hillview's only 1x.
func boatRegatta() Regatta {
	return Regatta{Events: []Event{
		{ID: 1, Class: "W-1x", Entries: []Entry{
			{ID: 11, EventID: 1, School: "Lakeside Crew", Stroke: "A. Stone", Boat: "A"},
			{ID: 12, EventID: 1, School: "Lakeside Crew", Stroke: "B. Rivers", Boat: "B"},
			{ID: 13, EventID: 1, School: "Lakeside Crew", Stroke: "C. Marsh", Boat: "C", Scratched: true},
			{ID: 14, EventID: 1, School: "Hillview", Stroke: "D. Brook", Boat: "A"},
		}},
		{ID: 2, Class: "M-2x", Entries: []Entry{
			{ID: 21, EventID: 2, School: "Lakeside Crew", Stroke: "E. Lane", Boat: "A"},
		}},
	}}
}

// Only a school with two or more boats racing in an event prints letters;
// the HSC's letter replaces RC's.
func TestPrintedBoats(t *testing.T) {
	r := boatRegatta()
	if got := MultiBoat(r); !reflect.DeepEqual(got, map[int]bool{11: true, 12: true}) {
		t.Errorf("multi = %v", got)
	}
	if got := PrintedBoats(r, nil); !reflect.DeepEqual(got, map[int]string{11: "A", 12: "B"}) {
		t.Errorf("printed = %v", got)
	}
	if got := PrintedBoats(r, map[int]string{11: "B", 12: "A", 14: "C"}); !reflect.DeepEqual(got, map[int]string{11: "B", 12: "A"}) {
		t.Errorf("with the HSC's letters = %v", got)
	}
	if (Lane{School: "Lakeside Crew", Boat: "B"}).SchoolText() != "Lakeside Crew B" || (Lane{School: "Hillview"}).SchoolText() != "Hillview" {
		t.Error("SchoolText")
	}
}

// The letters reach the built draft, a placed draft after the HSC changes
// one, and the exported sheet - never the draft file.
func TestBoatLettersInDraft(t *testing.T) {
	f := NewFile("1", boatRegatta(), time.Now())
	f.Settings.Split = SplitFlights
	if err := f.Build(nil, time.Now()); err != nil {
		t.Fatal(err)
	}
	letters := func() map[string]bool {
		d, err := f.Draft(nil)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, r := range d.Races {
			for _, l := range r.Lanes[1:] {
				if l.School != "" {
					out[l.SchoolText()] = true
				}
			}
		}
		return out
	}
	if got := letters(); !got["Lakeside Crew A"] || !got["Lakeside Crew B"] || !got["Hillview"] || !got["Lakeside Crew"] {
		t.Errorf("built = %v", got)
	}
	f.Settings.Boats = map[int]string{12: "C"}
	if got := letters(); !got["Lakeside Crew C"] || got["Lakeside Crew B"] {
		t.Errorf("after the HSC's C = %v", got)
	}
	for _, r := range f.Placed.Races {
		for _, l := range r.Lanes {
			if l.Boat != "" || strings.HasSuffix(l.School, " C") {
				t.Errorf("a letter was stored: %+v", l)
			}
		}
	}
}

// The exported sheet prints "Lakeside Crew B" in the school row, and the
// RD's reader reads it back as written.
func TestBoatLettersReadBack(t *testing.T) {
	d, err := Build(boatRegatta(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := writeAndRead(t, d)
	names := map[string]bool{}
	for _, r := range got.Races {
		for _, l := range r.Lanes {
			names[l.SchoolName] = true
		}
	}
	for _, want := range []string{"Lakeside Crew A", "Lakeside Crew B", "Hillview", "Lakeside Crew"} {
		if !names[want] {
			t.Errorf("%q not read back: %v", want, names)
		}
	}
}
