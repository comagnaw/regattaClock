package hsc

import (
	"slices"
	"strings"
)

// Heats by level (author, 2027-01-01): some regattas race their upper
// levels in heats and the rest in flights, and which levels are upper is
// the RD's or the racing organisation's call. The HSC ticks the levels
// that race heats for each regatta (Settings.HeatLevels).

// DefaultHeatLevels are the levels that race heats until the HSC ticks
// others: the upper boats, 1, 2 and Jr.
var DefaultHeatLevels = []string{"1", "2", "Jr"}

// Level is an event's level: the middle of its class, "1" in "W-1-4x",
// "Jr" in "M-Jr-8+". A class with no level ("W-1x", "M-2x") is a
// first-level event, so its level is "1" (author, 2027-01-01). A class of
// several events ("W-1x & W-N-1x", a merged race) takes its first event's.
func Level(class string) string {
	part, _, _ := strings.Cut(class, " & ")
	bits := strings.Split(strings.TrimSpace(part), "-")
	if len(bits) < 3 {
		return "1"
	}
	if l := strings.TrimSpace(strings.Join(bits[1:len(bits)-1], "-")); l != "" {
		return l
	}
	return "1"
}

// Levels are the levels of a regatta's events, each once, in a fixed
// order: the numbered levels by number, then the rest alphabetically
// (1, 2, 3, ..., Fr, Jr, N).
func Levels(r Regatta) []string {
	var out []string
	for _, ev := range r.Events {
		if l := Level(ev.Class); !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, l) }) {
			out = append(out, l)
		}
	}
	slices.SortFunc(out, compareLevels)
	return out
}

// compareLevels orders numbered levels by number before the others, which
// go alphabetically.
func compareLevels(a, b string) int {
	na, aNum := levelNumber(a)
	nb, bNum := levelNumber(b)
	switch {
	case aNum && bNum:
		return na - nb
	case aNum:
		return -1
	case bNum:
		return 1
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

func levelNumber(l string) (int, bool) {
	n := 0
	for _, c := range l {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, l != ""
}

// heatLevels is the levels that race heats: HeatLevels as the HSC ticked
// them, or DefaultHeatLevels while they haven't (nil; an empty list is
// none ticked).
func (s Settings) heatLevels() []string {
	if s.HeatLevels == nil {
		return DefaultHeatLevels
	}
	return s.HeatLevels
}

// HeatLevelsInForce is the levels that race heats with Heats by level:
// the HSC's ticks, or the defaults.
func (s Settings) HeatLevelsInForce() []string { return slices.Clone(s.heatLevels()) }

// HeatsFor reports whether the event of class races heats: every event
// with Heats, none with Flights, and with Heats by level those whose level
// is ticked.
func (s Settings) HeatsFor(class string) bool {
	switch s.Split {
	case SplitHeats:
		return true
	case SplitByLevel:
		return levelIn(s.heatLevels(), Level(class))
	}
	return false
}

// AnyHeats reports whether any event can race heats: Heats, or Heats by
// level.
func (s Settings) AnyHeats() bool {
	return s.Split == SplitHeats || s.Split == SplitByLevel
}

func levelIn(levels []string, l string) bool {
	return slices.ContainsFunc(levels, func(x string) bool { return strings.EqualFold(strings.TrimSpace(x), l) })
}

// heatsFor reports whether the event of class races heats, as
// Settings.HeatsFor: HeatLevels, when set, decides by the class's level;
// otherwise Heats decides for every event.
func (o Options) heatsFor(class string) bool {
	if o.HeatLevels != nil {
		return levelIn(o.HeatLevels, Level(class))
	}
	return o.Heats
}

// anyHeats reports whether any event can race heats.
func (o Options) anyHeats() bool { return o.Heats || o.HeatLevels != nil }
