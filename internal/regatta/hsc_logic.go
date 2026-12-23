package regatta

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/regattacentral"
	"github.com/comagnaw/regattaClock/internal/schools"
)

// hscRC is the part of the RegattaCentral client the Heat Sheet Creator uses:
// reads only. *regattacentral.Client satisfies it; tests use a fake.
type hscRC interface {
	Token(ctx context.Context) (string, error)
	Bulk(ctx context.Context, regattaID string) (json.RawMessage, error)
	EventEntries(ctx context.Context, regattaID, eventID string) (json.RawMessage, error)
}

// newHSCClient builds the RC client from the sign-in saved in the OS
// credential store. A variable so tests can swap in a fake.
var newHSCClient = func() (hscRC, error) {
	creds, err := regattacentral.LoadCredentials()
	if err != nil {
		return nil, err
	}
	c, err := regattacentral.New(regattacentral.Config{Credentials: creds})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// hscDownloadTimeout bounds one whole download: the regatta plus every
// event's entries.
const hscDownloadTimeout = 3 * time.Minute

// downloadRegatta fetches a regatta and every event's entries from RC and
// parses them. progress, if set, is called before each event's entries are
// fetched (done of total). Only parsed fields leave this function; RC's raw
// responses, which hold birth dates and contact details, are dropped.
func downloadRegatta(ctx context.Context, c hscRC, regattaID string, progress func(done, total int)) (hsc.Regatta, error) {
	bulk, err := c.Bulk(ctx, regattaID)
	if err != nil {
		return hsc.Regatta{}, err
	}
	events, err := hsc.ParseRegatta(bulk)
	if err != nil {
		return hsc.Regatta{}, err
	}
	entries := make([]json.RawMessage, 0, len(events.Events))
	for i, ev := range events.Events {
		if progress != nil {
			progress(i+1, len(events.Events))
		}
		raw, err := c.EventEntries(ctx, regattaID, strconv.Itoa(ev.ID))
		if err != nil {
			return hsc.Regatta{}, fmt.Errorf("event %s: %w", ev.Class, err)
		}
		entries = append(entries, raw)
	}
	return hsc.ParseRegatta(bulk, entries...)
}

// hscGap is a break or a center change: minutes after a race.
type hscGap struct {
	After   int `json:"after"`
	Minutes int `json:"minutes"`
}

// hscSettings is what the HSC decides for one regatta, saved as JSON under
// PrefHSCSettingsFormat keyed by the RC regatta id, so a later re-download
// keeps it. Split is "" until the HSC chooses flights or heats: the choice
// is required, never defaulted.
// hscDefaultCenter is the standard center, in minutes, until the HSC sets
// one: a new regatta shows it, and a blank center field uses it.
const hscDefaultCenter = 7

type hscSettings struct {
	Split        string      `json:"split,omitempty"` // common.HSCFlights or common.HSCHeats
	PetiteFinals bool        `json:"petiteFinals,omitempty"`
	FirstStart   string      `json:"firstStart,omitempty"`
	Center       int         `json:"center,omitempty"` // minutes
	Breaks       []hscGap    `json:"breaks,omitempty"`
	Centers      []hscGap    `json:"centers,omitempty"`
	Seeds        map[int]int `json:"seeds,omitempty"` // RC entry id -> seed
}

func hscSettingsKey(regattaID string) string {
	return fmt.Sprintf(common.PrefHSCSettingsFormat, strings.TrimSpace(regattaID))
}

// loadHSCSettings reads a regatta's saved settings; a missing or unreadable
// value gives empty settings.
func loadHSCSettings(prefs fyne.Preferences, regattaID string) hscSettings {
	var s hscSettings
	if raw := prefs.String(hscSettingsKey(regattaID)); raw != "" {
		_ = json.Unmarshal([]byte(raw), &s)
	}
	if s.Seeds == nil {
		s.Seeds = map[int]int{}
	}
	if s.Center <= 0 {
		s.Center = hscDefaultCenter
	}
	return s
}

// saveHSCSettings stores a regatta's settings. Nothing is saved without a
// regatta id.
func saveHSCSettings(prefs fyne.Preferences, regattaID string, s hscSettings) {
	if strings.TrimSpace(regattaID) == "" {
		return
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return
	}
	prefs.SetString(hscSettingsKey(regattaID), string(raw))
}

// options turns the settings into draft options. The school list is passed
// in, already loaded; nil writes RC's names as they are.
func (s hscSettings) options(list *schools.List) (hsc.Options, error) {
	if s.Split == "" {
		return hsc.Options{}, fmt.Errorf("%s", common.HSCNeedSplit)
	}
	o := hsc.Options{
		Schools:    list,
		Seeds:      s.Seeds,
		Heats:      s.Split == common.HSCHeats,
		FirstStart: strings.TrimSpace(s.FirstStart),
		Center:     time.Duration(s.Center) * time.Minute,
	}
	if s.Center <= 0 {
		o.Center = hscDefaultCenter * time.Minute
	}
	o.PetiteFinals = o.Heats && s.PetiteFinals
	if len(s.Centers) > 0 {
		o.Centers = map[int]time.Duration{}
		for _, g := range s.Centers {
			o.Centers[g.After] = time.Duration(g.Minutes) * time.Minute
		}
	}
	for _, g := range s.Breaks {
		o.Breaks = append(o.Breaks, hsc.Break{After: g.After, Length: time.Duration(g.Minutes) * time.Minute})
	}
	return o, nil
}

// parseSeed reads a seed field: blank is no seed, otherwise a whole number
// from 1.
func parseSeed(text string) (seed int, set bool, err error) {
	t := strings.TrimSpace(text)
	if t == "" {
		return 0, false, nil
	}
	n, err := strconv.Atoi(t)
	if err != nil || n < 1 {
		return 0, false, fmt.Errorf("%s", common.HSCSeedInvalid)
	}
	return n, true, nil
}

// parseGap reads one break or center-change row. A row with both fields blank
// is skipped (ok false, no error).
func parseGap(label, after, minutes string) (g hscGap, ok bool, err error) {
	a, m := strings.TrimSpace(after), strings.TrimSpace(minutes)
	if a == "" && m == "" {
		return hscGap{}, false, nil
	}
	if g.After, err = strconv.Atoi(a); err != nil || g.After < 1 {
		return hscGap{}, false, fmt.Errorf(common.HSCBadAfterRaceFormat, label, a)
	}
	if g.Minutes, err = strconv.Atoi(m); err != nil || g.Minutes < 1 {
		return hscGap{}, false, fmt.Errorf(common.HSCBadMinutesFormat, label, m)
	}
	return g, true, nil
}

// nums lists race numbers as "3, 7, 12".
func nums(ns []int) string {
	s := make([]string, len(ns))
	for i, v := range ns {
		s[i] = strconv.Itoa(v)
	}
	return strings.Join(s, ", ")
}

// draftNotes turns a draft's notes into the lines the Draft tab shows.
func draftNotes(n hsc.Notes) []string {
	var out []string
	if len(n.UnknownSchools) > 0 {
		out = append(out, fmt.Sprintf(common.HSCNoteUnknownSchools, strings.Join(n.UnknownSchools, ", ")))
	}
	if len(n.Scratched) > 0 {
		out = append(out, fmt.Sprintf(common.HSCNoteScratched, len(n.Scratched)))
	}
	if len(n.EmptyEvents) > 0 {
		out = append(out, fmt.Sprintf(common.HSCNoteEmptyEvents, strings.Join(n.EmptyEvents, ", ")))
	}
	if len(n.UnknownSeeds) > 0 {
		out = append(out, fmt.Sprintf(common.HSCNoteUnknownSeeds, len(n.UnknownSeeds)))
	}
	if len(n.SingleBoatRaces) > 0 {
		out = append(out, fmt.Sprintf(common.HSCNoteSingleBoat, nums(n.SingleBoatRaces)))
	}
	if len(n.BeyondProgression) > 0 {
		out = append(out, fmt.Sprintf(common.HSCNoteBeyond, strings.Join(n.BeyondProgression, ", ")))
	}
	if len(n.UnusedTiming) > 0 {
		out = append(out, fmt.Sprintf(common.HSCNoteUnusedTiming, nums(n.UnusedTiming)))
	}
	return out
}

// scheduleCol is one column of the schedule band: a heading, its value,
// and a smaller detail line (may be empty).
type scheduleCol struct{ Head, Value, Detail string }

// scheduleTable is the Format & Times tab's schedule band: Races, 1st Race,
// each Break and Center change in race order, Last Race, and Ignored for
// race numbers no race has - one column each, so more breaks widen the band
// rather than make it taller. Before a draft can be built it returns just a
// message saying what's needed. reg is nil before a download; buildErr is
// the error building the draft gave.
func scheduleTable(reg *hsc.Regatta, s hscSettings, d *hsc.Draft, buildErr error) (msg string, cols []scheduleCol) {
	switch {
	case reg == nil:
		return common.HSCScheduleNoRegatta, nil
	case s.Split == "":
		return common.HSCScheduleNeedSplit, nil
	case buildErr != nil:
		return buildErr.Error(), nil
	}
	n := 0
	if d != nil {
		n = len(d.Races)
	}
	cols = []scheduleCol{{Head: common.HSCScheduleRaces, Value: strconv.Itoa(n)}}
	if n == 0 {
		return "", cols
	}
	first, last := d.Races[0], d.Races[n-1]
	if first.Time == "" {
		return "", append(cols, scheduleCol{Head: common.HSCScheduleFirst, Value: common.HSCScheduleNeedStart})
	}
	cols = append(cols, scheduleCol{common.HSCScheduleFirst, first.Time, fmt.Sprintf(common.HSCScheduleRaceFormat, first.Number)})

	at := map[int]string{}
	for _, r := range d.Races {
		at[r.Number] = r.Time
	}
	center := s.Center
	if center <= 0 {
		center = hscDefaultCenter
	}
	centerAfter := map[int]int{}
	for _, g := range s.Centers {
		centerAfter[g.After] = g.Minutes
	}
	// Breaks and center changes that fall between two races, in race order
	// (a break before a center change after the same race).
	type gap struct {
		hscGap
		isBreak bool
	}
	var gaps []gap
	for _, g := range s.Breaks {
		gaps = append(gaps, gap{g, true})
	}
	for _, g := range s.Centers {
		gaps = append(gaps, gap{g, false})
	}
	sort.SliceStable(gaps, func(i, j int) bool {
		if gaps[i].After != gaps[j].After {
			return gaps[i].After < gaps[j].After
		}
		return gaps[i].isBreak && !gaps[j].isBreak
	})
	breaks, centers := 0, 0
	for _, g := range gaps {
		start, next := at[g.After], at[g.After+1]
		if start == "" || next == "" {
			continue
		}
		if !g.isBreak {
			centers++
			cols = append(cols, scheduleCol{
				fmt.Sprintf(common.HSCScheduleCenterFormat, centers),
				fmt.Sprintf(common.HSCScheduleMinutesFormat, g.Minutes),
				fmt.Sprintf(common.HSCScheduleCenterDetail, g.After),
			})
			continue
		}
		// A break runs from when the next race would have started, one
		// center after the race before it, to the next race's start.
		c := center
		if m, ok := centerAfter[g.After]; ok {
			c = m
		}
		t, _ := time.Parse("15:04", start)
		breaks++
		cols = append(cols, scheduleCol{
			fmt.Sprintf(common.HSCScheduleBreakFormat, breaks),
			fmt.Sprintf(common.HSCScheduleSpanFormat, t.Add(time.Duration(c)*time.Minute).Format("15:04"), next),
			fmt.Sprintf(common.HSCScheduleBreakDetail, g.After, g.Minutes),
		})
	}
	cols = append(cols, scheduleCol{common.HSCScheduleLast, last.Time, fmt.Sprintf(common.HSCScheduleRaceFormat, last.Number)})
	if len(d.Notes.UnusedTiming) > 0 {
		cols = append(cols, scheduleCol{common.HSCScheduleIgnored, "#" + nums(d.Notes.UnusedTiming), common.HSCScheduleIgnoredDetail})
	}
	return "", cols
}

// regattaCounts is what the download status line reports.
func regattaCounts(r hsc.Regatta) (events, entries, scratched int) {
	for _, ev := range r.Events {
		for _, e := range ev.Entries {
			entries++
			if e.Scratched {
				scratched++
			}
		}
	}
	return len(r.Events), entries, scratched
}

// sortedGaps orders breaks or center changes by race.
func sortedGaps(gs []hscGap) []hscGap {
	out := append([]hscGap(nil), gs...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].After < out[j].After })
	return out
}
