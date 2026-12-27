package hsc

import (
	"sort"
	"strconv"
	"strings"
)

// Keeping numbered rounds in running order. A round's number belongs to
// its race, and placeholders name their race by it ("1st / Heat 2"), so a
// reorder that puts Heat 2 before Heat 1 renumbers them: the round's own
// numbers are handed out again in race order - Heats 1 and 3 stay 1 and 3 -
// and every placeholder naming a renumbered race is rewritten to follow it.
// Only "<round> <number>" labels are touched; "Exhibition Race" or "Heat
// 1A" never are. The reorder edits (MoveRace, MoveRaces) do this
// themselves; Renumbered says what they changed.

// Rename is one race given a new round number by a reorder.
type Rename struct {
	Race     int    // the race's number in the day
	Class    string // its event
	From, To string // its round before and after: "Heat 1", "Heat 2"
}

// Renumbered is what the last reorder renumbered, if anything; reading it
// clears it.
func (f *File) Renumbered() []Rename {
	r := f.renamed
	f.renamed = nil
	return r
}

// roundNumber splits "Heat 3" into "Heat" and 3; ok is false for a round
// without a number.
func roundNumber(flight string) (base string, n int, ok bool) {
	f := strings.TrimSpace(flight)
	i := strings.LastIndexByte(f, ' ')
	if i <= 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(f[i+1:])
	if err != nil {
		return "", 0, false
	}
	return f[:i], n, true
}

// renumberRounds puts every event's numbered rounds back in running order,
// rewriting the placeholders that name them, and records what changed.
func (f *File) renumberRounds() {
	f.renamed = nil
	if f.Placed == nil {
		return
	}
	races := f.Placed.Races
	type key struct{ class, base string }
	groups := map[key][]int{} // race indexes, in race order
	var order []key
	for i, r := range races {
		base, _, ok := roundNumber(r.Flight)
		if !ok {
			continue
		}
		k := key{r.Class, strings.ToLower(base)}
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], i)
	}
	relabel := map[string]map[string]string{} // class -> old label -> new
	for _, k := range order {
		idx := groups[k]
		nums := make([]int, len(idx))
		for j, i := range idx {
			_, nums[j], _ = roundNumber(races[i].Flight)
		}
		sorted := append([]int(nil), nums...)
		sort.Ints(sorted)
		for j, i := range idx {
			if nums[j] == sorted[j] {
				continue
			}
			base, _, _ := roundNumber(races[i].Flight)
			from := strings.TrimSpace(races[i].Flight)
			to := base + " " + strconv.Itoa(sorted[j])
			races[i].Flight = to
			if relabel[k.class] == nil {
				relabel[k.class] = map[string]string{}
			}
			relabel[k.class][from] = to
			f.renamed = append(f.renamed, Rename{Race: races[i].Number, Class: races[i].Class, From: from, To: to})
		}
	}
	// Placeholders follow the race they name: rewritten all at once, so a
	// swap of two labels doesn't rewrite one twice.
	for i := range races {
		m := relabel[races[i].Class]
		if m == nil {
			continue
		}
		for l := 1; l <= Lanes; l++ {
			lane := &races[i].Lanes[l]
			if to, ok := m[strings.TrimSpace(lane.Info)]; ok && lane.Placeholder {
				lane.Info = to
			}
		}
	}
	sort.Slice(f.renamed, func(a, b int) bool { return f.renamed[a].Race < f.renamed[b].Race })
}
