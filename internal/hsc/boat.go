package hsc

import (
	"strings"
	"unicode"

	"github.com/comagnaw/regattaClock/internal/schools"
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
// Schools are told apart by the name the sheet prints - list's name for
// them, when it knows them - so a write-in typed "Mount Vernon" and RC's
// "Mount Vernon HS" are one school; a nil list compares names as written,
// ignoring case and spaces at the ends.
func MultiBoat(r Regatta, list *schools.List) map[int]bool {
	out := map[int]bool{}
	for _, ev := range r.Events {
		bySchool := map[string][]int{}
		for _, e := range ev.Entries {
			if !e.Scratched {
				k := strings.ToLower(strings.TrimSpace(sheetSchool(e.School, list)))
				bySchool[k] = append(bySchool[k], e.ID)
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
func PrintedBoats(r Regatta, overrides map[int]string, list *schools.List) map[int]string {
	multi := MultiBoat(r, list)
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
