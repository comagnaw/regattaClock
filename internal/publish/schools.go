package publish

import (
	"maps"
	"sort"
	"time"

	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/schools"
)

// WithSchools returns races with each school named as list names it, and
// each renamed school's former name on the regatta's date (regattaDate as
// the schedule has it). The races passed in are not changed. It also returns
// the printed names list doesn't have, sorted, so its owner can add them;
// those publish as printed.
//
// Only a destination that takes a school list (the web results) gets this;
// the schedule and the results workbook keep the Heat Sheet's names. Revision
// is computed before, from the printed names, so a changed list never asks to
// republish - the next publish writes it anyway.
func WithSchools(races []PublishableRace, list *schools.List, regattaDate string) ([]PublishableRace, []string) {
	date := ""
	if d, ok := store.ParseRegattaDate(regattaDate); ok {
		date = d.Format(time.DateOnly)
	}
	unknown := map[string]bool{}
	resolve := func(printed string) (name, former string) {
		m := list.Match(printed)
		if !m.Known {
			if printed != "" {
				unknown[printed] = true
			}
			return printed, ""
		}
		if date != "" {
			former = list.FormerName(m.School, date)
		}
		return m.Name, former
	}

	out := make([]PublishableRace, len(races))
	for i, pr := range races {
		lanes := make(map[int]store.ScheduleEntry, len(pr.Lanes))
		formers := map[int]string{}
		for n, e := range pr.Lanes {
			e.SchoolName, formers[n] = resolve(e.SchoolName)
			if formers[n] == "" {
				delete(formers, n)
			}
			lanes[n] = e
		}
		rows := make([]Row, len(pr.Rows))
		for j, row := range pr.Rows {
			row.School, row.FormerName = resolve(row.School)
			rows[j] = row
		}
		pr.Lanes, pr.Rows = lanes, rows
		pr.FormerNames = maps.Clone(formers)
		out[i] = pr
	}

	names := make([]string, 0, len(unknown))
	for n := range unknown {
		names = append(names, n)
	}
	sort.Strings(names)
	return out, names
}
