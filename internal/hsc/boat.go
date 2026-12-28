package hsc

import (
	"strings"
	"unicode"
)

// BoatLetters are the letters the HSC can give a boat: A to F, one per
// lane, as the school list's matcher reads them after a school's name on
// the web results ("Lakeside Crew B").
var BoatLetters = []string{"A", "B", "C", "D", "E", "F"}

// BoatLetter is RC's seed field as a boat letter: one letter in capitals,
// or "" for anything else.
func BoatLetter(seed string) string {
	s := strings.TrimSpace(seed)
	if r := []rune(s); len(r) == 1 && unicode.IsLetter(r[0]) {
		return strings.ToUpper(s)
	}
	return ""
}

// MultiBoat is the entries whose school has two or more boats in the
// event, RC's scratches aside: only they need a letter to tell them apart.
func MultiBoat(r Regatta) map[int]bool {
	out := map[int]bool{}
	for _, ev := range r.Events {
		bySchool := map[string][]int{}
		for _, e := range ev.Entries {
			if !e.Scratched {
				bySchool[e.School] = append(bySchool[e.School], e.ID)
			}
		}
		for _, ids := range bySchool {
			if len(ids) > 1 {
				for _, id := range ids {
					out[id] = true
				}
			}
		}
	}
	return out
}

// PrintedBoats is the letter each boat prints after its school: the HSC's
// letter from overrides, or else RC's, for a school with two or more boats
// in the event. A school's only boat prints none.
func PrintedBoats(r Regatta, overrides map[int]string) map[int]string {
	multi := MultiBoat(r)
	out := map[int]string{}
	for _, ev := range r.Events {
		for _, e := range ev.Entries {
			if !multi[e.ID] {
				continue
			}
			l := e.Boat
			if o := overrides[e.ID]; o != "" {
				l = o
			}
			if l != "" {
				out[e.ID] = l
			}
		}
	}
	return out
}

// SchoolText is the lane's school as the sheet prints it: the school, then
// its boat letter when the school has more than one boat in the event.
func (l Lane) SchoolText() string {
	if l.Boat == "" {
		return l.School
	}
	return l.School + " " + l.Boat
}
