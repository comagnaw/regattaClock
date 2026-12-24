package hsc

import (
	"sort"
	"strings"
)

// MergeClasses names a race that combines events, by the event wording the
// app uses everywhere (decided 2026-11-25):
//
//   - one gender and one boat, mixing levels: the levels joined with "/",
//     in the order 1, 2, 3, 4, 5, Jr, Fr, N, LT ("M-2/Jr-4+");
//   - mixing genders or boats: each event in full joined with " & ",
//     women first, then 1x, 2x, 4x, 4+, 8+ ("W-1x & M-1x").
//
// A class it can't read (not "G-Level-Boat" or "G-Boat") is kept as
// written, joined with " & " after the rest.
func MergeClasses(classes ...string) string {
	type group struct {
		gender, boat string
		levels       []string
		noLevel      bool
	}
	groups := map[string]*group{}
	var order []string
	var odd []string
	seen := map[string]bool{}
	for _, c := range classes {
		for _, part := range strings.Split(c, " & ") {
			part = strings.TrimSpace(part)
			if part == "" || seen[part] {
				continue
			}
			seen[part] = true
			gender, levels, boat, ok := splitClass(part)
			if !ok {
				odd = append(odd, part)
				continue
			}
			key := gender + "|" + boat
			g := groups[key]
			if g == nil {
				g = &group{gender: gender, boat: boat}
				groups[key] = g
				order = append(order, key)
			}
			if len(levels) == 0 {
				g.noLevel = true
			}
			for _, l := range levels {
				if !contains(g.levels, l) {
					g.levels = append(g.levels, l)
				}
			}
		}
	}

	var events []struct {
		gender, boat, text string
	}
	for _, key := range order {
		g := groups[key]
		sort.SliceStable(g.levels, func(i, j int) bool { return levelRank(g.levels[i]) < levelRank(g.levels[j]) })
		add := func(text string) {
			events = append(events, struct{ gender, boat, text string }{g.gender, g.boat, text})
		}
		// A class without a level can't share a "/" with levelled ones: it
		// stands as its own event.
		if g.noLevel {
			add(g.gender + "-" + g.boat)
		}
		if len(g.levels) > 0 {
			add(g.gender + "-" + strings.Join(g.levels, "/") + "-" + g.boat)
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		gi, gj := genderRank(events[i].gender), genderRank(events[j].gender)
		if gi != gj {
			return gi < gj
		}
		return boatRank(events[i].boat) < boatRank(events[j].boat)
	})
	out := make([]string, 0, len(events)+len(odd))
	for _, e := range events {
		out = append(out, e.text)
	}
	return strings.Join(append(out, odd...), " & ")
}

// splitClass reads "W-Jr-4+", "M-2/Jr-4+" or "W-1x" into its gender, levels
// and boat.
func splitClass(c string) (gender string, levels []string, boat string, ok bool) {
	parts := strings.Split(c, "-")
	if len(parts) < 2 || len(parts) > 3 || parts[0] == "" || parts[len(parts)-1] == "" {
		return "", nil, "", false
	}
	gender, boat = parts[0], parts[len(parts)-1]
	if len(parts) == 3 {
		for _, l := range strings.Split(parts[1], "/") {
			if l = strings.TrimSpace(l); l != "" {
				levels = append(levels, l)
			}
		}
		if len(levels) == 0 {
			return "", nil, "", false
		}
	}
	return gender, levels, boat, true
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

var levelOrder = []string{"1", "2", "3", "4", "5", "Jr", "Fr", "N", "LT"}

func levelRank(l string) int {
	for i, x := range levelOrder {
		if strings.EqualFold(x, l) {
			return i
		}
	}
	return len(levelOrder)
}

func genderRank(g string) int {
	switch strings.ToUpper(g) {
	case "W":
		return 0
	case "M":
		return 1
	}
	return 2
}

var boatOrder = []string{"1x", "2x", "4x", "4+", "8+"}

func boatRank(b string) int {
	for i, x := range boatOrder {
		if strings.EqualFold(x, b) {
			return i
		}
	}
	return len(boatOrder)
}
