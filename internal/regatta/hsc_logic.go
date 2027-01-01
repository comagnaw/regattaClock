package regatta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	if dir := replayDir(); dir != "" {
		return replayRC{dir: dir}, nil // testing without RegattaCentral
	}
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
	bulk, events, err := fetchOverview(ctx, c, regattaID)
	if err != nil {
		return hsc.Regatta{}, err
	}
	return downloadEntries(ctx, c, regattaID, bulk, events, progress)
}

// fetchOverview reads a regatta's overview from RC - its name, dates,
// venue, host and events, without their entries - in one request, so the
// HSC can confirm it is the regatta they want before the entries, one
// request an event, are downloaded.
func fetchOverview(ctx context.Context, c hscRC, regattaID string) (json.RawMessage, hsc.Regatta, error) {
	bulk, err := c.Bulk(ctx, regattaID)
	if err != nil {
		return nil, hsc.Regatta{}, err
	}
	events, err := hsc.ParseRegatta(bulk)
	if err != nil {
		return nil, hsc.Regatta{}, err
	}
	return bulk, events, nil
}

// downloadEntries downloads each event's entries for the overview
// fetchOverview read, and returns the whole regatta.
func downloadEntries(ctx context.Context, c hscRC, regattaID string, bulk json.RawMessage, events hsc.Regatta, progress func(done, total int)) (hsc.Regatta, error) {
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

// overviewText is a regatta's overview under its name, to confirm it
// before downloading: its date (and days), where, who hosts it, and its
// events, a line each.
func overviewText(r hsc.Regatta) string {
	var lines []string
	if !r.Date.IsZero() {
		when := r.Date.Format(common.HSCOverviewDateFormat)
		if r.Days > 1 {
			when = fmt.Sprintf(common.HSCOverviewDaysFormat, when, r.Days)
		}
		lines = append(lines, when)
	}
	for _, s := range []string{r.Venue, r.Host} {
		if s != "" {
			lines = append(lines, s)
		}
	}
	return strings.Join(append(lines, fmt.Sprintf(common.HSCOverviewEventsFormat, len(r.Events))), "\n")
}

// downloadErrorText is a failed download's message, with what to check:
// RC refusing the regatta usually means the ID is wrong, or the regatta
// isn't shared with the signed-in RC user.
func downloadErrorText(err error, regattaID, user string) string {
	var api *regattacentral.APIError
	switch {
	case errors.Is(err, regattacentral.ErrAuth):
		return common.HSCDownloadSignInFailed
	case errors.As(err, &api) && (api.StatusCode == http.StatusUnauthorized || api.StatusCode == http.StatusForbidden):
		if user == "" {
			user = common.HSCYourRCUser
		}
		return fmt.Sprintf(common.HSCDownloadRefusedFormat, regattaID, api.StatusCode, user)
	case errors.As(err, &api) && api.StatusCode == http.StatusNotFound:
		return fmt.Sprintf(common.HSCDownloadNotFoundFormat, regattaID)
	}
	return fmt.Sprintf(common.HSCDownloadFailedFormat, err)
}

// hscSettings and hscGap are the draft file's settings (hsc.Settings):
// the window edits them, and until step 2's draft file is in the window
// they are kept in preferences under PrefHSCSettingsFormat, keyed by the RC
// regatta id, so a later re-download keeps them.
type (
	hscSettings = hsc.Settings
	hscGap      = hsc.Gap
)

// hscDefaultCenter is the standard center, in minutes, until the HSC sets
// one: a new regatta shows it, and a blank center field uses it.
const hscDefaultCenter = hsc.DefaultCenter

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
	// Settings saved before the draft file stored the radio's label
	// ("Flights", "Heats"); the file stores "flights" and "heats".
	s.Split = strings.ToLower(s.Split)
	return s
}

// draftForDownload is the draft a finished RC download belongs to, and
// whether the download was applied to it:
//
//   - the open draft, when it is for the same RC regatta;
//   - otherwise the regatta's draft file in folder, when there is one;
//   - otherwise a new draft, starting from any settings saved in the app's
//     preferences before drafts had files.
//
// A draft that isn't built yet takes the new download. A built draft keeps
// its own: RC changes come into a built draft only through re-sync.
func draftForDownload(prefs fyne.Preferences, folder, id string, reg hsc.Regatta, now time.Time,
	open *hsc.File, openPath string) (f *hsc.File, path string, applied bool, err error) {
	switch {
	case open != nil && open.RegattaID == id:
		f, path = open, openPath
	case open != nil:
		return nil, "", false, folderTakenError{open.Regatta.Name}
	default:
		// One regatta per folder (author, 2027-01-02): the folder's draft
		// if it is this regatta's - whatever RC calls it now - and never
		// beside another regatta's.
		for _, d := range folderDrafts(folder) {
			if d.file.RegattaID != id {
				return nil, "", false, folderTakenError{d.file.Regatta.Name}
			}
			f, path = d.file, d.path
		}
		if f == nil {
			path = filepath.Join(folder, hsc.FileName(reg.Name))
			if _, err := loadIfExists(path); err != nil {
				return nil, "", false, err // a broken file where the draft goes
			}
			f = hsc.NewFile(id, reg, now)
			f.Settings = loadHSCSettings(prefs, id)
			return f, path, true, nil
		}
	}
	if f.Placed != nil && !f.Placed.Auto {
		return f, path, false, nil
	}
	// A placement that still follows the settings is built again from the
	// new download when the draft is shown.
	f.Placed = nil
	f.Regatta, f.Downloaded = reg, now
	return f, path, true, nil
}

// folderTakenError is a download for a folder holding another regatta.
type folderTakenError struct{ name string }

func (e folderTakenError) Error() string {
	return fmt.Sprintf(common.HSCFolderTakenFormat, e.name)
}

// draftOfVersion finds the draft a version belongs to - the regatta's
// draft in the version's folder - or, when there is none, makes one from
// the version.
func draftOfVersion(ver *hsc.File, path string) (*hsc.File, string, error) {
	dir := filepath.Dir(path)
	drafts, err := hsc.RegattaDrafts(dir, ver.RegattaID)
	if err != nil {
		return nil, "", err
	}
	for _, d := range drafts {
		if d.Copy == "" {
			f, err := hsc.LoadFile(d.Path)
			return f, d.Path, err
		}
	}
	f := (&hsc.File{}).FromVersion(ver)
	f.Exports = ver.Exports
	return f, filepath.Join(dir, hsc.FileName(ver.Regatta.Name)), nil
}

// loadIfExists opens the draft at path, or returns nil when there is none.
func loadIfExists(path string) (*hsc.File, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return hsc.LoadFile(path)
}

// settingsOptions turns the settings into draft options, with the window's
// wording when flights or heats hasn't been chosen. The school list is
// passed in, already loaded; nil writes RC's names as they are.
func settingsOptions(s hscSettings, list *schools.List) (hsc.Options, error) {
	o, err := s.Options(list)
	if errors.Is(err, hsc.ErrNoSplit) {
		return o, fmt.Errorf("%s", common.HSCNeedSplit)
	}
	return o, err
}

// splitValue and splitLabel map between the Format radio's labels
// and the values the settings store.
func splitValue(label string) string {
	switch label {
	case common.HSCFlights:
		return hsc.SplitFlights
	case common.HSCHeats:
		return hsc.SplitHeats
	case common.HSCHeatsByLevel:
		return hsc.SplitByLevel
	}
	return ""
}

func splitLabel(value string) string {
	switch value {
	case hsc.SplitFlights:
		return common.HSCFlights
	case hsc.SplitHeats:
		return common.HSCHeats
	case hsc.SplitByLevel:
		return common.HSCHeatsByLevel
	}
	return ""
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

// draftBarState is the draft bar's state: whether the open version has
// unsaved changes (or the draft isn't saved as one yet), then whether the
// placement follows the settings, was edited by hand, or is kept (an
// export, or a draft saved before the window tracked this); and when it was
// last rebuilt because the settings changed.
func draftBarState(p *hsc.Placement, named, unsaved bool, rebuilt rebuildMark) string {
	var parts []string
	switch {
	case !named:
		parts = append(parts, common.HSCBarNotSaved)
	case unsaved:
		parts = append(parts, common.HSCBarUnsaved)
	default:
		parts = append(parts, common.HSCBarSaved)
	}
	switch {
	case p == nil:
		parts = append(parts, common.HSCBarNotBuilt)
	case p.Auto:
		parts = append(parts, common.HSCBarFollows)
		if !rebuilt.at.IsZero() {
			format := common.HSCBarRebuiltFormat
			if rebuilt.same {
				format = common.HSCBarRebuiltSameFormat
			}
			parts = append(parts, fmt.Sprintf(format, rebuilt.at.Local().Format("15:04:05")))
		}
	case p.Edited:
		parts = append(parts, common.HSCBarEdited)
	default:
		parts = append(parts, common.HSCBarKept)
	}
	return strings.Join(parts, common.HSCBarSep)
}

// rebuildMark is the draft bar's note of the last rebuild: when, and
// whether the races came out the same as before it.
type rebuildMark struct {
	at   time.Time
	same bool
}

// markRebuild notes a rebuild at now that replaced before with after; a
// first build (nothing before) isn't a rebuild.
func markRebuild(before, after *hsc.Placement, now time.Time) rebuildMark {
	if before == nil || after == nil {
		return rebuildMark{}
	}
	return rebuildMark{at: now, same: reflect.DeepEqual(before.Races, after.Races)}
}

// progressionRefs is each race's advance rule with the races it sends boats
// to: "Top 3 to Final (#61), Next 3 to Petite Final (#60)". A rule's round
// is found among the races of the same event - the Final by its label,
// Semi Finals by "Semi Final 1", "Semi Final 2" - so it follows the races
// wherever they have been moved. Races with no rule, or whose rounds can't
// be found, are left out. For the Draft views only; the sheet prints the
// rule as written.
func progressionRefs(races []hsc.Race) map[int]string {
	out := map[int]string{}
	for _, r := range races {
		if r.Progression == "" {
			continue
		}
		rules := strings.Split(r.Progression, ", ")
		found := false
		for i, rule := range rules {
			at := strings.LastIndex(rule, " to ")
			if at < 0 {
				continue
			}
			round := rule[at+len(" to "):]
			var nums []int
			for _, to := range races {
				if to.Number != r.Number && to.Class == r.Class &&
					(to.Flight == round || strings.HasPrefix(to.Flight, round+" ")) {
					nums = append(nums, to.Number)
				}
			}
			if len(nums) > 0 {
				rules[i] = fmt.Sprintf(common.HSCProgressionRefFormat, rule, raceList(nums))
				found = true
			}
		}
		if found {
			out[r.Number] = strings.Join(rules, ", ")
		}
	}
	return out
}

// draftFilter narrows the running list. The class part is one class, or a
// boat size whatever the level - every men's single, M-1x, M-Jr-1x or
// M-N-1x - optionally of one gender; "" is any. find keeps the races with a
// crew whose school or stroke has all its words.
type draftFilter struct {
	class  string // one class, "W-Jr-1x"
	boat   string // "1x", "2x", "4x", "4+", "8+"
	gender string // "W" or "M"
	find   string
	// only, when set, keeps just the races a warning chip is about.
	only *warningFilter
}

// warningFilter is a warning chip's filter: its key, and its races.
type warningFilter struct {
	key   string
	races map[int]bool
}

func (f draftFilter) on() bool {
	return f.class != "" || f.boat != "" || f.gender != "" || findActive(f.find) || f.only != nil
}

// label is the Race button's text for the class part.
func (f draftFilter) label() string {
	switch {
	case f.class != "":
		return f.class
	case f.boat != "" && strings.EqualFold(f.gender, "W"):
		return fmt.Sprintf(common.HSCFilterWomenFmt, f.boat)
	case f.boat != "" && strings.EqualFold(f.gender, "M"):
		return fmt.Sprintf(common.HSCFilterMenFmt, f.boat)
	case f.boat != "" && f.gender != "":
		return f.gender + " " + f.boat
	case f.boat != "":
		return fmt.Sprintf(common.HSCFilterAllSizeFmt, f.boat)
	}
	return common.HSCFilterAllRaces
}

// classParts splits a class into its events ("W-1x & M-1x" is two) and
// each into gender and boat size, the first and last of its dashed parts.
func classParts(class string) (parts []string, genders, boats []string) {
	for _, part := range strings.Split(class, " & ") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		bits := strings.Split(part, "-")
		g, b := "", ""
		if len(bits) >= 2 {
			g, b = bits[0], bits[len(bits)-1]
		}
		parts, genders, boats = append(parts, part), append(genders, g), append(boats, b)
	}
	return parts, genders, boats
}

// matches reports whether a race of class passes the class part. A class
// of several events ("W-1x & M-1x") matches when any of them does.
func (f draftFilter) matches(class string) bool {
	if f.class == "" && f.boat == "" && f.gender == "" {
		return true
	}
	parts, genders, boats := classParts(class)
	for i, part := range parts {
		switch {
		case f.class != "":
			if strings.EqualFold(part, f.class) {
				return true
			}
		case boats[i] != "" && (f.boat == "" || strings.EqualFold(boats[i], f.boat)) &&
			(f.gender == "" || strings.EqualFold(genders[i], f.gender)):
			return true
		}
	}
	return false
}

// hasCrew reports whether one of the race's crews matches find: all its
// words in the lane's school or stroke.
func (f draftFilter) hasCrew(r hsc.Race) bool {
	if !findActive(f.find) {
		return true
	}
	for lane := 1; lane <= hsc.Lanes; lane++ {
		if f.laneFound(r.Lanes[lane]) {
			return true
		}
	}
	return false
}

// laneFound reports whether the crew search matches a lane's crew: all its
// words in the school or stroke. False when the search is off.
func (f draftFilter) laneFound(l hsc.Lane) bool {
	if !findActive(f.find) || l.Placeholder || l.School == "" {
		return false
	}
	hay := strings.ToLower(l.SchoolText() + " " + l.Rower)
	for _, w := range strings.Fields(strings.ToLower(f.find)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// filterRows keeps the races that pass the filter; break strips go, as
// they would sit between races that aren't shown.
func (f draftFilter) filterRows(rows []draftRow) []draftRow {
	if !f.on() {
		return rows
	}
	var out []draftRow
	for _, row := range rows {
		if row.race != nil && f.matches(row.race.Class) && f.hasCrew(*row.race) &&
			(f.only == nil || f.only.races[row.race.Number]) {
			out = append(out, row)
		}
	}
	return out
}

// filterGroup is a boat size in the Race filter's menu: the genders and
// classes the draft races in it, in running order.
type filterGroup struct {
	size    string
	genders []string
	classes []string
}

// filterSizes is the order the boat sizes are offered in; any other comes
// after them, alphabetically.
var filterSizes = []string{"1x", "2x", "2-", "4x", "4+", "4-", "8+"}

// filterGroups gathers the draft's classes by boat size, for the Race
// filter. A merged race offers each of its classes.
func filterGroups(races []hsc.Race) []filterGroup {
	at := map[string]int{}
	var out []filterGroup
	seen := map[string]bool{}
	for _, r := range races {
		parts, genders, boats := classParts(r.Class)
		for i, part := range parts {
			if boats[i] == "" {
				continue
			}
			k, ok := at[boats[i]]
			if !ok {
				k = len(out)
				at[boats[i]] = k
				out = append(out, filterGroup{size: boats[i]})
			}
			g := &out[k]
			if !slices.Contains(g.genders, genders[i]) {
				g.genders = append(g.genders, genders[i])
			}
			if !seen[part] {
				seen[part] = true
				g.classes = append(g.classes, part)
			}
		}
	}
	rank := func(size string) int {
		if i := slices.Index(filterSizes, size); i >= 0 {
			return i
		}
		return len(filterSizes)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i].size), rank(out[j].size)
		if ri != rj {
			return ri < rj
		}
		return out[i].size < out[j].size
	})
	for _, g := range out {
		sort.Strings(g.genders)
		slices.Reverse(g.genders) // W before M
	}
	return out
}

// raceChoices lists the races other than race n for a dropdown, titled as
// the running list titles them ("#13   09:31   M-Jr-1x   Heat 2"), with
// each line's race number, and the index to show first: the race just
// before n (or the first one).
func raceChoices(races []hsc.Race, n int) (titles []string, nums []int, first int) {
	all, allNums := raceTitles(races)
	for i, m := range allNums {
		if m == n {
			continue
		}
		titles, nums = append(titles, all[i]), append(nums, m)
		if m == n-1 {
			first = len(nums) - 1
		}
	}
	return titles, nums, first
}

// mergeChoices lists the races race n can merge into, titled as the
// running list titles them: with all false, only those of its boat size
// (1x, 4+, ...) whatever their gender or level - an RD merges singles into
// singles. first is the one to offer: the nearest before n, else the
// nearest after.
func mergeChoices(races []hsc.Race, n int, all bool) (titles []string, nums []int, first int) {
	if n < 1 || n > len(races) {
		return nil, nil, 0
	}
	every, everyNums, _ := raceChoices(races, n)
	class := races[n-1].Class
	for i, m := range everyNums {
		if other := races[m-1].Class; sameKind(class, other) || all && sameGender(class, other) {
			titles, nums = append(titles, every[i]), append(nums, m)
		}
	}
	first = 0
	for i, m := range nums {
		if m < n {
			first = i // the last before n
		}
	}
	return titles, nums, first
}

// sameKind reports whether classes a and b share a gender and a boat size
// ("W-1x" and "W-Jr-1x" do; "W-1x" and "M-1x" don't: a men's and a women's
// event are never raced together). A class of several events
// ("W-1x & W-N-1x") matches on any of its events.
func sameKind(a, b string) bool {
	_, ag, ab := classParts(a)
	_, bg, bb := classParts(b)
	for i := range ab {
		for k := range bb {
			if ab[i] != "" && strings.EqualFold(ab[i], bb[k]) && strings.EqualFold(ag[i], bg[k]) {
				return true
			}
		}
	}
	return false
}

// sameGender reports whether classes a and b share a gender: a men's and
// a women's event are never merged, whatever their boats. A class with no
// gender (no "W-" or "M-") matches any.
func sameGender(a, b string) bool {
	_, ag, _ := classParts(a)
	_, bg, _ := classParts(b)
	if !slices.ContainsFunc(ag, notEmpty) || !slices.ContainsFunc(bg, notEmpty) {
		return true
	}
	for _, x := range ag {
		for _, y := range bg {
			if x != "" && strings.EqualFold(x, y) {
				return true
			}
		}
	}
	return false
}

func notEmpty(s string) bool { return s != "" }

// genderOf is a class's gender, "W" for "W-Jr-1x"; "" when it has none.
func genderOf(class string) string {
	if _, gs, _ := classParts(class); len(gs) > 0 {
		return gs[0]
	}
	return ""
}

// kindOf is a class's gender and boat size, "W 1x" for "W-Jr-1x"; "" when
// it has no boat size.
func kindOf(class string) string {
	if _, gs, bs := classParts(class); len(bs) > 0 && bs[0] != "" {
		return strings.TrimSpace(gs[0] + " " + bs[0])
	}
	return ""
}

// isHeat reports whether a race is a heat ("Heat 2").
func isHeat(r hsc.Race) bool {
	return strings.HasPrefix(r.Flight, "Heat")
}

// fillChoices lists the races before race n that a later round can fill
// from - heats and semi-finals, and races of n's class - titled as the
// running list titles them. ticked are those to start ticked: n's class's
// semi-finals, or else its heats.
func fillChoices(races []hsc.Race, n int) (titles []string, nums []int, ticked []string) {
	if n < 1 || n > len(races) {
		return nil, nil, nil
	}
	class := races[n-1].Class
	round := func(r hsc.Race, prefix string) bool {
		return strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Flight)), strings.ToLower(prefix))
	}
	var semis, heats []string
	for _, r := range races[:n-1] {
		if r.Class != class && !round(r, "Heat") && !round(r, "Semi") {
			continue
		}
		name, _ := rowText(draftRow{race: &r})
		title := strings.TrimSpace(name + "   " + r.Flight)
		titles = append(titles, title)
		nums = append(nums, r.Number)
		switch {
		case r.Class == class && round(r, "Semi"):
			semis = append(semis, title)
		case r.Class == class && round(r, "Heat"):
			heats = append(heats, title)
		}
	}
	if len(semis) > 0 {
		return titles, nums, semis
	}
	return titles, nums, heats
}

// findMinLength is how long a search must be before the Entries tab
// searches: shorter, it would match most of the regatta.
const findMinLength = 2

// findMax is the most matches the Entries tab lists at once.
const findMax = 60

// entryMatch is one crew found by a search on the Entries tab.
type entryMatch struct {
	event  int // index into the regatta's events
	entry  hsc.Entry
	school string // as the heat sheet names it
}

// findEntries finds the crews matching query: every word of it, ignoring
// case, somewhere in the crew's class, school (as the sheet names it, or
// as RC does) or stroke. A query shorter than findMinLength finds nothing.
// school maps RC's name to the sheet's.
func findEntries(events []hsc.Event, school func(string) string, query string) []entryMatch {
	if !findActive(query) {
		return nil
	}
	words := strings.Fields(strings.ToLower(query))
	var out []entryMatch
	for i, ev := range events {
		for _, e := range ev.Entries {
			name := school(e.School)
			hay := strings.ToLower(strings.Join([]string{ev.Class, name, e.School, e.Stroke}, " "))
			all := true
			for _, w := range words {
				if !strings.Contains(hay, w) {
					all = false
					break
				}
			}
			if all {
				out = append(out, entryMatch{event: i, entry: e, school: name})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].event != out[j].event {
			return out[i].event < out[j].event
		}
		return schoolLess(out[i].school, out[i].entry.Stroke, out[j].school, out[j].entry.Stroke)
	})
	return out
}

// sortedEntries is an event's entries in school order, by the sheet's name
// for the school: how the Entries tab lists them. The event keeps RC's
// order, which Build deals unseeded crews in.
func sortedEntries(entries []hsc.Entry, school func(string) string) []hsc.Entry {
	out := append([]hsc.Entry(nil), entries...)
	sort.SliceStable(out, func(i, j int) bool {
		return schoolLess(school(out[i].School), out[i].Stroke, school(out[j].School), out[j].Stroke)
	})
	return out
}

// schoolLess orders crews by school, ignoring case, then by stroke.
func schoolLess(schoolA, strokeA, schoolB, strokeB string) bool {
	a, b := strings.ToLower(schoolA), strings.ToLower(schoolB)
	if a != b {
		return a < b
	}
	return strings.ToLower(strokeA) < strings.ToLower(strokeB)
}

// foundIn reports whether s holds any word of the search query, so the
// Entries tab's matches show which of class, school and stroke matched.
func foundIn(s, query string) bool {
	s = strings.ToLower(s)
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// findActive reports whether query is long enough to search.
func findActive(query string) bool {
	return len([]rune(strings.TrimSpace(query))) >= findMinLength
}

// matchesText is "1 match" or "N matches".
func matchesText(n int) string {
	if n == 1 {
		return common.HSCOneMatch
	}
	return fmt.Sprintf(common.HSCMatchesFormat, n)
}

// classChoices lists the classes a race can be given: the regatta's events
// in event order, then any other class already in the draft (a mix the
// HSC typed).
func classChoices(events []hsc.Event, races []hsc.Race) []string {
	var out []string
	seen := map[string]bool{}
	add := func(c string) {
		if c = strings.TrimSpace(c); c != "" && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, ev := range events {
		add(ev.Class)
	}
	for _, r := range races {
		add(r.Class)
	}
	return out
}

// roundChoices suggests rounds for a race of class: each numbered round at
// the next number class hasn't used ("Heat 3" after Heat 1 and Heat 2),
// the finals, then none. A final is offered even when class has one: a
// straight final split into heats still carries the label until it is
// relabelled, and the clash note says so. Race except (the one being
// relabelled; 0 for none) doesn't count as using its round. The numbers
// are only suggestions: once picked, a round keeps its number.
func roundChoices(races []hsc.Race, class string, except int) []string {
	used := map[string]bool{}
	for _, r := range races {
		if r.Class == class && r.Number != except {
			used[strings.ToLower(strings.TrimSpace(r.Flight))] = true
		}
	}
	var out []string
	for _, k := range hsc.RoundKinds() {
		if !k.Numbered {
			out = append(out, k.Name)
			continue
		}
		n := 1
		for used[strings.ToLower(fmt.Sprintf("%s %d", k.Name, n))] {
			n++
		}
		out = append(out, fmt.Sprintf("%s %d", k.Name, n))
	}
	return append(out, common.HSCNoneChoice)
}

// roundClash is the number of another race of class with round, other than
// race except; 0 if there is none or round is empty.
func roundClash(races []hsc.Race, class, round string, except int) int {
	round = strings.ToLower(strings.TrimSpace(round))
	if round == "" {
		return 0
	}
	for _, r := range races {
		if r.Number != except && r.Class == strings.TrimSpace(class) && strings.ToLower(strings.TrimSpace(r.Flight)) == round {
			return r.Number
		}
	}
	return 0
}

// clashText warns when a race would repeat its class's round.
func clashText(races []hsc.Race, class, round string, except int) string {
	n := roundClash(races, class, chosenText(round), except)
	switch {
	case n == 0:
		return ""
	case isFinal(round):
		return fmt.Sprintf(common.HSCFinalClashFormat, strings.TrimSpace(class), strings.TrimSpace(round), n, n)
	}
	return fmt.Sprintf(common.HSCRoundClashFormat, strings.TrimSpace(class), strings.TrimSpace(round), n)
}

// isFinal reports whether round is a Final or Petite Final.
func isFinal(round string) bool {
	for _, k := range hsc.RoundKinds() {
		if !k.Numbered && strings.EqualFold(strings.TrimSpace(round), k.Name) {
			return true
		}
	}
	return false
}

// lastRaceOf is class's last race in running order; 0 when it has none.
func lastRaceOf(races []hsc.Race, class string) int {
	last := 0
	for _, r := range races {
		if r.Class == strings.TrimSpace(class) {
			last = r.Number
		}
	}
	return last
}

// feedsFinal reports whether class has a numbered round other than
// flights - heats or semi-finals - that a final would take boats from.
func feedsFinal(races []hsc.Race, class string) bool {
	for _, r := range races {
		if r.Class != strings.TrimSpace(class) {
			continue
		}
		base := hsc.RoundBase(r.Flight)
		for _, k := range hsc.RoundKinds() {
			if k.Numbered && k.Name != "Flight" && strings.EqualFold(base, k.Name) {
				return true
			}
		}
	}
	return false
}

// ruleChoices is the advance rules to pick from, then none.
func ruleChoices() []string {
	return append(hsc.RuleChoices(), common.HSCNoneChoice)
}

// chosenText is a field's text as applied: "(none)" is empty.
func chosenText(t string) string {
	if strings.TrimSpace(t) == common.HSCNoneChoice {
		return ""
	}
	return t
}

// laneChoices lists race r's lanes for a dropdown, each with what is in
// it: "3: Lakeside Crew", "4: (empty)", "5: 1st Heat 2".
func laneChoices(r hsc.Race) []string {
	out := make([]string, hsc.Lanes)
	for lane := 1; lane <= hsc.Lanes; lane++ {
		l := r.Lanes[lane]
		what := l.SchoolText()
		switch {
		case l.Placeholder:
			what = strings.TrimSpace(l.School + " " + l.Info)
		case what == "":
			what = common.HSCLaneChoiceEmpty
		}
		out[lane-1] = fmt.Sprintf(common.HSCLaneChoiceFormat, lane, what)
	}
	return out
}

// raceTitles lists every race for a dropdown, titled as the running list
// titles them.
func raceTitles(races []hsc.Race) (titles []string, nums []int) {
	for _, r := range races {
		name, _ := rowText(draftRow{race: &r})
		titles = append(titles, strings.TrimSpace(name+"   "+r.Flight))
		nums = append(nums, r.Number)
	}
	return titles, nums
}

// moveSlots are the places races can move to: before each race not among
// them, titled as the running list titles it, then after the last race;
// befores is the race number each means (len+1 for the end).
func moveSlots(races []hsc.Race, moving []int) (titles []string, befores []int) {
	skip := map[int]bool{}
	for _, n := range moving {
		skip[n] = true
	}
	all, nums := raceTitles(races)
	for i, n := range nums {
		if !skip[n] {
			titles = append(titles, fmt.Sprintf(common.HSCMoveBeforeFormat, all[i]))
			befores = append(befores, n)
		}
	}
	return append(titles, common.HSCMoveToEnd), append(befores, len(races)+1)
}

// earlierChoices lists the races before race n for a dropdown, titled as
// raceChoices titles them, starting on the race just before n.
func earlierChoices(races []hsc.Race, n int) (titles []string, nums []int, first int) {
	t, ns, f := raceChoices(races, n)
	for i, m := range ns {
		if m < n {
			titles, nums = append(titles, t[i]), append(nums, m)
		}
	}
	if f >= len(nums) {
		f = len(nums) - 1
	}
	return titles, nums, max(f, 0)
}

// draftRow is one line of the Draft tab's race-order view: a race, or the
// break bar after one.
type draftRow struct {
	race *hsc.Race
	bar  *hsc.BreakBar
}

// raceOrderRows is the draft in running order: every race, with each break
// bar after the race it follows.
func raceOrderRows(d *hsc.Draft) []draftRow {
	if d == nil {
		return nil
	}
	bars := map[int]*hsc.BreakBar{}
	for i := range d.Breaks {
		bars[d.Breaks[i].After] = &d.Breaks[i]
	}
	var rows []draftRow
	for i := range d.Races {
		rows = append(rows, draftRow{race: &d.Races[i]})
		if b, ok := bars[d.Races[i].Number]; ok {
			rows = append(rows, draftRow{bar: b})
		}
	}
	return rows
}

// rowText is a race-order line: "#14   09:31   M-Jr-1x" over "Heat 2 · 5
// boats", or "Break   10:58 - 11:59" over "61 min".
func rowText(row draftRow) (name, sub string) {
	if b := row.bar; b != nil {
		name = common.HSCBreakItem
		if b.Start != "" {
			name = fmt.Sprintf(common.HSCBreakItemFormat, b.Start, b.End)
		}
		return name, fmt.Sprintf(common.HSCBreakMinutesFormat, int(b.Length/time.Minute))
	}
	r := row.race
	t := r.Time
	if t == "" {
		t = common.HSCNoTime
	}
	name = fmt.Sprintf(common.HSCRaceItemFormat, r.Number, t, r.Class)
	sub = boatsText(r.Boats())
	if r.Flight != "" {
		sub = fmt.Sprintf(common.HSCRaceItemSubFormat, r.Flight, sub)
	}
	return name, sub
}

// shortList joins up to max items, then says how many more there are, so a
// band column stays narrow.
func shortList(items []string, max int) string {
	if len(items) <= max {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf(common.HSCMoreFormat, strings.Join(items[:max], ", "), len(items)-max)
}

// raceList is race numbers as "#1, #4", shortened like shortList.
func raceList(ns []int) string {
	s := make([]string, len(ns))
	for i, n := range ns {
		s[i] = fmt.Sprintf(common.HSCScheduleRaceFormat, n)
	}
	return shortList(s, bandListMax)
}

// bandListMax is how many names or races a band column lists before
// "+N more".
const bandListMax = 3

// draftWarning is one warning chip on the Draft band: what it is about
// (key, one of the HSCNote names), how many, and either the races it
// concerns - the chip filters the race list to them - or, for a warning
// not about races, the items it lists.
type draftWarning struct {
	key   string
	count int
	races []int
	items []string
}

// draftSummary is the Draft band: a line of facts and notices - the latest
// export, races, boats, athletes, rankings ignored - and the warnings, in
// the order their chips show; crews marked Exhibition or Scratched last. eventOf names an unplaced
// crew's event.
func draftSummary(f *hsc.File, d *hsc.Draft, eventOf func(entryID int) string, list *schools.List) (facts string, warns []draftWarning) {
	var parts []string
	if f != nil {
		if n := len(f.Exports); n > 0 {
			last := f.Exports[n-1]
			parts = append(parts, fmt.Sprintf(common.HSCFactExportedFormat, last.Version, last.At.Local().Format(common.HSCWhenFormat)))
		} else {
			parts = append(parts, common.HSCFactNotExported)
		}
	}
	boats := 0
	for _, r := range d.Races {
		boats += r.Boats()
	}
	parts = append(parts, racesText(len(d.Races)), boatsText(boats))
	if f != nil {
		if n, ok := f.Regatta.Athletes(); ok {
			parts = append(parts, athletesText(n))
		}
		// Write-ins have no crew lists: their boats, so the athlete count
		// isn't silently short.
		switch n := len(f.Settings.WriteIns); n {
		case 0:
		case 1:
			parts = append(parts, common.HSCFactOneWriteIn)
		default:
			parts = append(parts, fmt.Sprintf(common.HSCFactWriteInsFormat, n))
		}
	}
	n := d.Notes
	if len(n.UnknownSeeds) > 0 {
		parts = append(parts, fmt.Sprintf(common.HSCFactOldRankingsFormat, len(n.UnknownSeeds)))
	}

	races := func(key string, count int, ns []int) {
		if count > 0 {
			warns = append(warns, draftWarning{key: key, count: count, races: sortedUnique(ns)})
		}
	}
	items := func(key string, list []string) {
		if len(list) > 0 {
			warns = append(warns, draftWarning{key: key, count: len(list), items: list})
		}
	}
	var hot []int
	for _, h := range n.HotDocks {
		hot = append(hot, h.First, h.Second)
	}
	races(common.HSCNoteHotDock, len(n.HotDocks), hot)
	var rec []int
	for _, g := range n.Recovery {
		rec = append(rec, g.Feeder, g.Race)
	}
	races(common.HSCNoteRecovery, len(n.Recovery), rec)
	races(common.HSCNoteSideBySide, len(n.SideBySide), n.SideBySide)
	races(common.HSCNoteSingleBoat, len(n.SingleBoatRaces), n.SingleBoatRaces)
	races(common.HSCNoteSmallRaces, len(n.SmallRaces), n.SmallRaces)
	races(common.HSCNoteEmptyRaces, len(n.EmptyRaces), n.EmptyRaces)
	races(common.HSCNoteMissingRounds, len(n.MissingRounds), n.MissingRounds)
	var unplaced []string
	for _, l := range d.Unplaced {
		unplaced = append(unplaced, fmt.Sprintf(common.HSCUnplacedItemFormat, l.School, l.Rower, eventOf(l.EntryID)))
	}
	items(common.HSCNoteUnplaced, unplaced)
	// Events a re-sync changed the size of enough to need other races, in a
	// hand-edited draft: their races, until Re-deal Event gives them new
	// ones (an event with no race yet is listed).
	if f != nil {
		var fr []int
		var fnew []string
		for _, fc := range f.FormatChanges(list) {
			has := false
			for _, r := range d.Races {
				if r.Class == fc.Class {
					fr, has = append(fr, r.Number), true
				}
			}
			if !has {
				fnew = append(fnew, fmt.Sprintf(common.HSCFormatChangedNewFormat, fc.Class, fc.Boats))
			}
		}
		if n := len(f.FormatChanges(list)); n > 0 && len(fnew) == 0 {
			races(common.HSCNoteFormatChanged, n, fr)
		} else if n > 0 {
			items(common.HSCNoteFormatChanged, fnew)
		}
	}
	items(common.HSCNoteUnknownSchools, n.UnknownSchools)
	items(common.HSCNoteBeyond, n.BeyondProgression)
	var timing []string
	for _, r := range n.UnusedTiming {
		timing = append(timing, fmt.Sprintf(common.HSCTimingIgnoredFormat, r))
	}
	items(common.HSCNoteUnusedTiming, timing)
	// Crews marked Exhibition or Scratched by hand: not problems, but worth
	// a quick review against what coaches said.
	var exh, scr []int
	nExh, nScr := 0, 0
	for _, r := range d.Races {
		for _, l := range r.Lanes[1:] {
			if l.EntryID == 0 || l.Placeholder {
				continue
			}
			if l.Exhibition {
				nExh++
				exh = append(exh, r.Number)
			}
			if l.Scratched {
				nScr++
				scr = append(scr, r.Number)
			}
		}
	}
	races(common.HSCNoteExhibition, nExh, exh)
	races(common.HSCNoteScratched, nScr, scr)
	// Write-ins: their races, a reminder they aren't in RegattaCentral; and
	// any RegattaCentral seems to have now (the team entered after all).
	if f != nil && len(f.Settings.WriteIns) > 0 {
		var wr []int
		for _, r := range d.Races {
			for _, l := range r.Lanes[1:] {
				if hsc.IsWriteIn(l.EntryID) && !l.Placeholder {
					wr = append(wr, r.Number)
				}
			}
		}
		races(common.HSCNoteWriteIns, len(f.Settings.WriteIns), wr)
		var inRC []string
		for _, id := range f.WriteInMatches(list) {
			for _, w := range f.Settings.WriteIns {
				if w.ID == id {
					inRC = append(inRC, fmt.Sprintf(common.HSCWriteInInRCFormat, w.School, eventOf(id)))
				}
			}
		}
		items(common.HSCNoteWriteInInRC, inRC)
	}
	return strings.Join(parts, common.HSCBarSep), warns
}

// athletesText is "1 athlete" or "N athletes".
func athletesText(n int) string {
	if n == 1 {
		return common.HSCOneAthlete
	}
	return fmt.Sprintf(common.HSCAthletesFormat, n)
}

// sortedUnique is ns in order, each once.
func sortedUnique(ns []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, x := range ns {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Ints(out)
	return out
}

// warningFor is the warning with key among warns, or nil.
func warningFor(warns []draftWarning, key string) *draftWarning {
	for i := range warns {
		if warns[i].key == key {
			return &warns[i]
		}
	}
	return nil
}

// bandCol is one column of an info band: a heading, its value, and a
// smaller detail line (may be empty).
type bandCol struct{ Head, Value, Detail string }

// scheduleTable is the Format & Times tab's schedule: notice is what the
// HSC still has to do before there is one (shown above the fields, not in
// the narrow column), cols the facts - Races, 1st Race,
// each Break and Center change in race order, Last Race, and Ignored for
// race numbers no race has - one column each, so more breaks widen the band
// rather than make it taller. Before a draft can be built it returns just a
// message saying what's needed. reg is nil before a download; buildErr is
// the error building the draft gave.
func scheduleTable(reg *hsc.Regatta, s hscSettings, d *hsc.Draft, buildErr error) (notice string, cols []bandCol) {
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
	cols = []bandCol{{Head: common.HSCScheduleRaces, Value: strconv.Itoa(n)}}
	if n == 0 {
		return "", cols
	}
	first, last := d.Races[0], d.Races[n-1]
	if first.Time == "" {
		return common.HSCScheduleNeedStart, cols
	}
	cols = append(cols, bandCol{common.HSCScheduleFirst, first.Time, fmt.Sprintf(common.HSCScheduleRaceFormat, first.Number)})

	at := map[int]string{}
	for _, r := range d.Races {
		at[r.Number] = r.Time
	}
	center := s.CenterMinutes()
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
			cols = append(cols, bandCol{
				fmt.Sprintf(common.HSCScheduleCenterFormat, centers),
				fmt.Sprintf(common.HSCScheduleMinutesFormat, g.Minutes),
				fmt.Sprintf(common.HSCScheduleCenterDetail, g.After),
			})
			continue
		}
		// A break runs from when the next race would have started, one
		// center after the race before it, to the next race's start. The
		// center is the last change at or before that race.
		c, from := center, 0
		for after, m := range centerAfter {
			if after <= g.After && after > from {
				c, from = m, after
			}
		}
		t, _ := time.Parse("15:04", start)
		breaks++
		cols = append(cols, bandCol{
			fmt.Sprintf(common.HSCScheduleBreakFormat, breaks),
			fmt.Sprintf(common.HSCScheduleSpanFormat, t.Add(time.Duration(c)*time.Minute).Format("15:04"), next),
			fmt.Sprintf(common.HSCScheduleBreakDetail, g.After, g.Minutes),
		})
	}
	cols = append(cols, bandCol{common.HSCScheduleLast, last.Time, fmt.Sprintf(common.HSCScheduleRaceFormat, last.Number)})
	if len(d.Notes.UnusedTiming) > 0 {
		cols = append(cols, bandCol{common.HSCScheduleIgnored, "#" + nums(d.Notes.UnusedTiming), common.HSCScheduleIgnoredDetail})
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

// layoutLabel is the Format & Times choice for a race order layout.
func layoutLabel(l hsc.Layout) string {
	switch l {
	case hsc.LayoutSmallFirst:
		return common.HSCLayoutSmall
	case hsc.LayoutLongestFirst:
		return common.HSCLayoutLongest
	case hsc.LayoutHeatsFirst:
		return common.HSCLayoutHeats
	}
	return common.HSCLayoutRC
}

// layoutValue is the race order layout a Format & Times choice names.
func layoutValue(label string) hsc.Layout {
	switch label {
	case common.HSCLayoutSmall:
		return hsc.LayoutSmallFirst
	case common.HSCLayoutLongest:
		return hsc.LayoutLongestFirst
	case common.HSCLayoutHeats:
		return hsc.LayoutHeatsFirst
	}
	return hsc.LayoutRC
}
