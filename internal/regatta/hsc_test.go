package regatta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/regattacentral"
	"github.com/comagnaw/regattaClock/internal/schools"
	"github.com/comagnaw/regattaClock/internal/secretstore"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

// A made-up regatta in RC's response shape: two events, one with a
// scratched entry.
const hscTestBulk = `{"data":{"name":"Test Spring Regatta","timezone":"UTC","regattaDates":[1774051200000],
  "events":[{"eventId":1,"title":"W - Jr 1x","sequence":1},{"eventId":2,"title":"M-2x","sequence":2}],
  "organizations":[{"organizationId":7,"name":"Lakeside Crew"},{"organizationId":8,"name":"Hillview"}]}}`

var hscTestEntries = map[string]string{
	"1": `{"data":[
	  {"entryId":11,"eventId":1,"organizationId":7,"entryLabel":"Stone, A.","status":"OK","statusCode":"OK"},
	  {"entryId":12,"eventId":1,"organizationId":8,"entryLabel":"Rivers, B.","status":"OK","statusCode":"OK"},
	  {"entryId":13,"eventId":1,"organizationId":8,"entryLabel":"Marsh, C.","status":"Scratched","statusCode":"SCR"}]}`,
	"2": `{"data":[{"entryId":21,"eventId":2,"organizationId":7,"entryLabel":"Brook, D.","status":"OK","statusCode":"OK"}]}`,
}

// fakeRC serves the test regatta. failEvent, when set, fails that event's
// entries; tokenErr fails Token.
type fakeRC struct {
	failEvent string
	tokenErr  error
	asked     []string
}

func (f *fakeRC) Token(context.Context) (string, error) { return "token", f.tokenErr }

func (f *fakeRC) Bulk(_ context.Context, id string) (json.RawMessage, error) {
	f.asked = append(f.asked, "bulk "+id)
	return json.RawMessage(hscTestBulk), nil
}

func (f *fakeRC) EventEntries(_ context.Context, id, eventID string) (json.RawMessage, error) {
	f.asked = append(f.asked, "entries "+id+"/"+eventID)
	if eventID == f.failEvent {
		return nil, errors.New("RC is down")
	}
	return json.RawMessage(hscTestEntries[eventID]), nil
}

func TestDownloadRegatta(t *testing.T) {
	f := &fakeRC{}
	var progress []string
	reg, err := downloadRegatta(context.Background(), f, "999", func(done, total int) {
		progress = append(progress, fmt.Sprintf("%d/%d", done, total))
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.asked, []string{"bulk 999", "entries 999/1", "entries 999/2"}) {
		t.Errorf("asked RC for %v", f.asked)
	}
	if !reflect.DeepEqual(progress, []string{"1/2", "2/2"}) {
		t.Errorf("progress = %v", progress)
	}
	if events, entries, scratched := regattaCounts(reg); events != 2 || entries != 4 || scratched != 1 {
		t.Errorf("counts = %d events, %d entries, %d scratched", events, entries, scratched)
	}
	if reg.Events[0].Class != "W-Jr-1x" || reg.Events[0].Entries[0].Stroke != "A. Stone" {
		t.Errorf("first event = %+v", reg.Events[0])
	}
}

func TestDownloadRegattaFailure(t *testing.T) {
	_, err := downloadRegatta(context.Background(), &fakeRC{failEvent: "2"}, "999", nil)
	if err == nil || !strings.Contains(err.Error(), "M-2x") {
		t.Errorf("err = %v, want one naming the event", err)
	}
}

// Settings kept in preferences before drafts had files are read once, into
// a new draft.
func TestHSCSettingsFromPreferences(t *testing.T) {
	prefs := test.NewTempApp(t).Preferences()
	if s := loadHSCSettings(prefs, "999"); s.Split != "" || len(s.Seeds) != 0 || s.Seeds == nil || s.Center != hscDefaultCenter {
		t.Errorf("fresh settings = %+v", s)
	}
	want := hscSettings{
		Split: hsc.SplitHeats, PetiteFinals: true, FirstStart: "08:30", Center: 6,
		Breaks: []hscGap{{After: 10, Minutes: 45}}, Centers: []hscGap{{After: 3, Minutes: 9}},
		Seeds: map[int]int{11: 1, 12: 2},
	}
	prefs.SetString(hscSettingsKey("999"), `{"split":"heats","petiteFinals":true,"firstStart":"08:30","center":6,`+
		`"breaks":[{"after":10,"minutes":45}],"centers":[{"after":3,"minutes":9}],"seeds":{"11":1,"12":2}}`)
	if got := loadHSCSettings(prefs, "999"); !reflect.DeepEqual(got, want) {
		t.Errorf("loaded %+v, want %+v", got, want)
	}
	if got := loadHSCSettings(prefs, "1000"); got.Split != "" {
		t.Errorf("another regatta's settings = %+v, want empty", got)
	}
}

func TestHSCSettingsOptions(t *testing.T) {
	if _, err := settingsOptions(hscSettings{}, nil); err == nil || err.Error() != common.HSCNeedSplit {
		t.Errorf("no split: err = %v", err)
	}
	flights := hscSettings{Split: hsc.SplitFlights, PetiteFinals: true}
	o, err := settingsOptions(flights, nil)
	if err != nil || o.Heats || o.PetiteFinals {
		t.Errorf("flights options = %+v, %v (petite finals only go with heats)", o, err)
	}
	s := hscSettings{
		Split: hsc.SplitHeats, PetiteFinals: true, FirstStart: " 08:30 ", Center: 6,
		Breaks: []hscGap{{After: 10, Minutes: 45}}, Centers: []hscGap{{After: 3, Minutes: 9}},
		Seeds: map[int]int{11: 1},
	}
	o, err = settingsOptions(s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Heats || !o.PetiteFinals || o.FirstStart != "08:30" || o.Center != 6*time.Minute ||
		o.Centers[3] != 9*time.Minute || len(o.Breaks) != 1 || o.Breaks[0] != (hsc.Break{After: 10, Length: 45 * time.Minute}) ||
		o.Seeds[11] != 1 {
		t.Errorf("options = %+v", o)
	}
}

func TestParseSeed(t *testing.T) {
	for in, want := range map[string]struct {
		seed int
		set  bool
		bad  bool
	}{
		"": {}, "  ": {}, "1": {seed: 1, set: true}, " 12 ": {seed: 12, set: true},
		"0": {bad: true}, "-2": {bad: true}, "A": {bad: true}, "1.5": {bad: true},
	} {
		seed, set, err := parseSeed(in)
		if (err != nil) != want.bad || seed != want.seed || set != want.set {
			t.Errorf("parseSeed(%q) = %d, %v, %v", in, seed, set, err)
		}
	}
}

func TestParseGap(t *testing.T) {
	if _, ok, err := parseGap("Breaks", "", " "); ok || err != nil {
		t.Errorf("blank row: ok %v, err %v", ok, err)
	}
	if g, ok, err := parseGap("Breaks", "12", "45"); !ok || err != nil || g != (hscGap{After: 12, Minutes: 45}) {
		t.Errorf("good row = %+v, %v, %v", g, ok, err)
	}
	for _, row := range [][2]string{{"x", "45"}, {"0", "45"}, {"12", ""}, {"12", "0"}, {"", "45"}} {
		if _, _, err := parseGap("Breaks", row[0], row[1]); err == nil || !strings.HasPrefix(err.Error(), "Breaks: ") {
			t.Errorf("row %q: err = %v, want one naming the list", row, err)
		}
	}
}

// The Draft band: a line of facts and notices, and a warning per kind -
// race warnings carry their races, the rest their items.
func TestDraftSummary(t *testing.T) {
	two := []hsc.Race{{Lanes: [7]hsc.Lane{1: {School: "A"}, 2: {School: "B"}}}, {Lanes: [7]hsc.Lane{3: {School: "C"}}}}
	eventOf := func(int) string { return "M-1x" }
	facts, warns := draftSummary(nil, &hsc.Draft{Races: two}, eventOf, nil)
	if facts != "2 races · 3 boats" || len(warns) != 0 {
		t.Errorf("no notes = %q %v", facts, warns)
	}
	f := &hsc.File{Exports: []hsc.Export{{Version: 2, At: time.Date(2026, 12, 28, 15, 4, 0, 0, time.Local)}}}
	facts, warns = draftSummary(f, &hsc.Draft{Races: two, Unplaced: []hsc.Lane{{EntryID: 5, School: "Lakeside", Rower: "A. Stone"}}, Notes: hsc.Notes{
		UnknownSchools: []string{"A", "B"}, Scratched: make([]hsc.NotedEntry, 2), EmptyEvents: []string{"W-8+"},
		UnknownSeeds: []int{5}, SingleBoatRaces: []int{4, 1}, BeyondProgression: []string{"M-1x"}, UnusedTiming: []int{99},
		SideBySide: []int{2}, HotDocks: []hsc.HotDock{{First: 1, Second: 3}, {First: 3, Second: 5}},
	}}, eventOf, nil)
	if facts != "v2 exported Dec 28 15:04 · 2 races · 3 boats · 1 old rankings ignored" {
		t.Errorf("facts = %q", facts)
	}
	want := []draftWarning{
		{key: "Hot Dock", count: 2, races: []int{1, 3, 5}},
		{key: "Side by Side", count: 1, races: []int{2}},
		{key: "One-Boat Races", count: 2, races: []int{1, 4}},
		{key: "Unplaced", count: 1, items: []string{"Lakeside - A. Stone (M-1x)"}},
		{key: "Not in School List", count: 2, items: []string{"A", "B"}},
		{key: "Over 24 Entries", count: 1, items: []string{"M-1x"}},
		{key: "Timing Ignored", count: 1, items: []string{fmt.Sprintf(common.HSCTimingIgnoredFormat, 99)}},
	}
	if !reflect.DeepEqual(warns, want) {
		t.Errorf("warnings =\n%+v\nwant\n%+v", warns, want)
	}
	// Crews marked Exhibition or Scratched by hand: a chip each, last,
	// filtering to their races.
	marked := []hsc.Race{
		{Number: 1, Lanes: [7]hsc.Lane{1: {EntryID: 1, School: "A", Exhibition: true}, 2: {EntryID: 2, School: "B", Scratched: true}}},
		{Number: 2, Lanes: [7]hsc.Lane{3: {EntryID: 3, School: "C", Scratched: true}}},
	}
	_, warns = draftSummary(nil, &hsc.Draft{Races: marked}, eventOf, nil)
	if want := []draftWarning{
		{key: "Exhibition", count: 1, races: []int{1}},
		{key: "Scratched", count: 2, races: []int{1, 2}},
	}; !reflect.DeepEqual(warns, want) {
		t.Errorf("marked = %+v", warns)
	}
	// With crew lists, the athletes entered follow the boats.
	f = &hsc.File{Regatta: hsc.Regatta{Events: []hsc.Event{{Entries: []hsc.Entry{{ID: 1, Crew: []int{7, 8}}, {ID: 2, Crew: []int{7}}}}}}}
	if facts, _ = draftSummary(f, &hsc.Draft{Races: two}, eventOf, nil); facts != "not exported yet · 2 races · 3 boats · 2 athletes" {
		t.Errorf("with athletes = %q", facts)
	}
}

// openHSC opens the Heat Sheet Creator on a test app with an in-memory
// secret store and a fake RC.
func openHSC(t *testing.T, f *fakeRC) *Regatta {
	t.Helper()
	secretstore.SetBackend(secretstore.NewMemoryBackend())
	t.Cleanup(func() { secretstore.SetBackend(nil) })
	old := newHSCClient
	newHSCClient = func() (hscRC, error) {
		if _, err := regattacentral.LoadCredentials(); err != nil {
			return nil, err
		}
		return f, nil
	}
	t.Cleanup(func() { newHSCClient = old })

	app := test.NewTempApp(t)
	r := NewTimer(app)
	r.startHeatSheetCreator()
	r.heatSheet.chooser.close()      // nothing to open yet
	r.heatSheet.folder = t.TempDir() // as New Regatta... chooses one
	r.heatSheet.refreshFolderLabel()
	return r
}

// restartHSC starts the HSC again, as after closing the app, and continues
// with the last draft.
func restartHSC(t *testing.T, r *Regatta) *hscView {
	t.Helper()
	r.startHeatSheetCreator()
	test.Tap(dialogButton(t, r.heatSheet, common.HSCStartContinue))
	return r.heatSheet
}

// savedSettings reads the open draft's settings back from its file.
func savedSettings(t *testing.T, v *hscView) hscSettings {
	t.Helper()
	f, err := hsc.LoadFile(v.filePath)
	if err != nil {
		t.Fatal(err)
	}
	return f.Settings
}

func signIn(t *testing.T) {
	t.Helper()
	for _, key := range regattacentral.SecretKeys {
		if err := secretstore.Set(regattacentral.SecretService, key, "value-"+key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHSCOpensWithoutARegattaFolder(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	if r.mode != modeHeatSheet || r.heatSheet == nil || r.session.Root != "" {
		t.Fatalf("mode %v, view %v, root %q", r.mode, r.heatSheet != nil, r.session.Root)
	}
	v := r.heatSheet
	if v.signInStatus.Text != common.HSCNotSignedIn || !v.signOutButton.Disabled() {
		t.Errorf("sign-in status = %q", v.signInStatus.Text)
	}
	if len(v.tabs.Items) != 4 {
		t.Errorf("tabs = %d, want 4", len(v.tabs.Items))
	}

	v.download()
	if v.downloadStatus.Text != common.HSCNeedRegattaID {
		t.Errorf("download without an id: %q", v.downloadStatus.Text)
	}
	v.regattaID.SetText("999")
	v.download()
	if v.downloadStatus.Text != common.HSCNeedSignIn {
		t.Errorf("download without a sign-in: %q", v.downloadStatus.Text)
	}

	r.switchPersona()
	if r.heatSheet != nil || r.mode != modeUnset {
		t.Errorf("switch persona left the HSC open")
	}
}

func TestHSCSignInStatus(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	signIn(t)
	v := r.heatSheet
	v.refreshSignIn()
	want := fmt.Sprintf(common.HSCSignedInFormat, "value-"+regattacentral.KeyUsername)
	if v.signInStatus.Text != want || v.signOutButton.Disabled() {
		t.Errorf("status = %q", v.signInStatus.Text)
	}
	for _, key := range regattacentral.SecretKeys {
		_ = secretstore.Delete(regattacentral.SecretService, key)
	}
	v.refreshSignIn()
	if v.signInStatus.Text != common.HSCNotSignedIn {
		t.Errorf("after sign-out: %q", v.signInStatus.Text)
	}
}

// loadTestRegatta puts the fake download into the view, as a finished
// download does.
func loadTestRegatta(t *testing.T, v *hscView) {
	t.Helper()
	reg, err := downloadRegatta(context.Background(), &fakeRC{}, "999", nil)
	if err != nil {
		t.Fatal(err)
	}
	v.loaded("999", reg)
}

func TestHSCSeedsPreviewAndSettings(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	if !strings.HasPrefix(v.downloadStatus.Text, "Test Spring Regatta: 2 events, 4 entries (1 scratched)") {
		t.Errorf("download status = %q", v.downloadStatus.Text)
	}
	if got := r.App.Preferences().String(common.PrefHSCRegattaID); got != "999" {
		t.Errorf("remembered regatta = %q", got)
	}

	// A seed typed into the first entry's field is saved for the regatta.
	v.seedEntry(11).SetText("1")
	if got := savedSettings(t, v).Seeds; got[11] != 1 {
		t.Errorf("saved seeds = %v", got)
	}

	// No format chosen: the preview says so.
	v.preview()
	if v.draft != nil || v.draftBand.msg != common.HSCNeedSplit {
		t.Errorf("preview without a format: %q", v.draftBand.msg)
	}

	v.split.SetSelected(common.HSCFlights)
	if !v.petite.Disabled() {
		t.Error("Petite Finals offered with flights")
	}
	if !v.seedEntry(11).Disabled() {
		t.Error("rankings open with flights, which aren't ranked")
	}
	v.split.SetSelected(common.HSCHeats) // rankings place and print with heats
	if v.seedEntry(11).Disabled() {
		t.Error("rankings still off with heats")
	}
	// Ticking Exhibition turns the crew's ranking off, keeping the number,
	// and the event's ranked count leaves it out; clearing it turns it on.
	row := v.entryControlsFor(11, nil).(*fyne.Container)
	seed := row.Objects[1].(*fyne.Container).Objects[0].(*focusEntry)
	exh := row.Objects[2].(*widget.Check)
	exh.SetChecked(true)
	if !seed.Disabled() || seed.Text != "1" || !v.seedEntry(11).Disabled() {
		t.Errorf("exhibition crew's ranking: disabled %v, text %q", seed.Disabled(), seed.Text)
	}
	exh.SetChecked(false)
	if seed.Disabled() || savedSettings(t, v).Seeds[11] != 1 {
		t.Error("clearing Exhibition didn't turn the ranking back on")
	}
	v.firstStart.SetText("08:00")
	v.center.SetText("7")
	v.breaks.addRow(hscGap{After: 1, Minutes: 30})
	v.preview()
	if v.draft == nil {
		t.Fatalf("preview failed: %q", v.draftBand.msg)
	}
	// The export first, then races and boats.
	if v.draftBand.msg != "" || !strings.HasPrefix(v.draftBand.facts, common.HSCFactNotExported+" · 2 races · 3 boats") {
		t.Errorf("band = %q %q, want not exported, 2 races, 3 boats", v.draftBand.msg, v.draftBand.facts)
	}
	if got := []string{v.draft.Races[0].Time, v.draft.Races[1].Time}; !reflect.DeepEqual(got, []string{"08:00", "08:37"}) {
		t.Errorf("times = %v, want the break after race 1", got)
	}
	if v.draft.Races[0].Lanes[3].Info != "1" {
		t.Errorf("seed not on the sheet: %+v", v.draft.Races[0].Lanes[3])
	}

	// Everything chosen is kept for the regatta and comes back on reopening.
	v.split.SetSelected(common.HSCHeats)
	v.petite.SetChecked(true)
	saved := savedSettings(t, v)
	if saved.Split != hsc.SplitHeats || !saved.PetiteFinals || saved.FirstStart != "08:00" || saved.Center != 7 ||
		!reflect.DeepEqual(saved.Breaks, []hscGap{{After: 1, Minutes: 30}}) {
		t.Errorf("saved = %+v", saved)
	}
	w := restartHSC(t, r)
	if w.split.Selected != common.HSCHeats || !w.petite.Checked || w.firstStart.Text != "08:00" || w.center.Text != "7" {
		t.Errorf("reopened with %q %v %q %q", w.split.Selected, w.petite.Checked, w.firstStart.Text, w.center.Text)
	}
	if got, err := w.breaks.read(); err != nil || !reflect.DeepEqual(got, []hscGap{{After: 1, Minutes: 30}}) {
		t.Errorf("reopened breaks = %v, %v", got, err)
	}
}

func TestHSCBadBreakStopsThePreview(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	v.breaks.addRow(hscGap{})
	v.breaks.list[0].after.SetText("2")
	v.breaks.list[0].minutes.SetText("soon")
	v.preview()
	if v.draft != nil || !strings.HasPrefix(v.draftBand.msg, common.HSCBreaksLabel+": ") {
		t.Errorf("preview with a bad break: %q", v.draftBand.msg)
	}
	v.breaks.remove(v.breaks.list[0].row)
	v.preview()
	if v.draft == nil {
		t.Errorf("preview after removing the bad break: %q", v.draftBand.msg)
	}
}

func TestHSCSchoolListNamesSchools(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	list, err := schools.Parse([]byte(`{"schools":{"Lakeside":["Lakeside Crew"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	v.schoolList = list
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	v.preview()
	if v.draft == nil {
		t.Fatal(v.draftBand.msg)
	}
	if got := v.draft.Races[0].Lanes[3].School; got != "Lakeside" {
		t.Errorf("school = %q, want the list's name", got)
	}
	if len(v.draft.Notes.UnknownSchools) != 1 || v.draft.Notes.UnknownSchools[0] != "Hillview" {
		t.Errorf("unknown schools = %v", v.draft.Notes.UnknownSchools)
	}
}

func TestHSCPersonaRouting(t *testing.T) {
	secretstore.SetBackend(secretstore.NewMemoryBackend())
	t.Cleanup(func() { secretstore.SetBackend(nil) })
	r := NewTimer(test.NewTempApp(t))
	r.onPersonaChosen(persona.HeatSheetDefinition, "rc-hsc")
	if r.mode != modeHeatSheet || r.heatSheet == nil {
		t.Errorf("challenge accepted but the HSC didn't open: mode %v", r.mode)
	}

	p := NewTimer(test.NewTempApp(t))
	p.startAssignedPersona(persona.HeatSheetDefinition)
	if p.mode != modeHeatSheet || p.heatSheet == nil {
		t.Errorf("pinned host didn't open the HSC: mode %v", p.mode)
	}
}

func TestHSCCountsText(t *testing.T) {
	if entriesText(1) != "1 entry" || entriesText(3) != "3 entries" || boatsText(1) != "1 boat" || boatsText(0) != "0 boats" {
		t.Errorf("%q %q %q %q", entriesText(1), entriesText(3), boatsText(1), boatsText(0))
	}
}

func TestHSCScheduleTable(t *testing.T) {
	reg := &hsc.Regatta{}
	flights := hscSettings{Split: hsc.SplitFlights}
	for _, c := range []struct {
		name string
		reg  *hsc.Regatta
		s    hscSettings
		d    *hsc.Draft
		err  error
		msg  string
		cols []bandCol
	}{
		{"no regatta", nil, flights, nil, nil, common.HSCScheduleNoRegatta, nil},
		{"no split", reg, hscSettings{}, nil, nil, common.HSCScheduleNeedSplit, nil},
		{"build error", reg, flights, nil, errors.New("bad start"), "bad start", nil},
		{"no races", reg, flights, &hsc.Draft{}, nil, "", []bandCol{{Head: "Races", Value: "0"}}},
		{"no start", reg, flights, &hsc.Draft{Races: []hsc.Race{{Number: 1}, {Number: 2}}}, nil, common.HSCScheduleNeedStart,
			[]bandCol{{Head: "Races", Value: "2"}}},
		{"times", reg,
			// Default 7-minute center; 9 after race 1; a 30-minute break
			// after race 2; a break after race 4 that has no race after it.
			hscSettings{Split: hsc.SplitFlights, Breaks: []hscGap{{After: 4, Minutes: 5}, {After: 2, Minutes: 30}}, Centers: []hscGap{{After: 1, Minutes: 9}}},
			&hsc.Draft{
				Races: []hsc.Race{{Number: 1, Time: "08:30"}, {Number: 2, Time: "08:39"}, {Number: 3, Time: "09:16"}, {Number: 4, Time: "09:23"}},
				Notes: hsc.Notes{UnusedTiming: []int{4, 9}},
			}, nil, "",
			[]bandCol{
				{"Races", "4", ""},
				{"1st Race", "08:30", "#1"},
				{"Center 1", "9 min", "from #1 on"},
				{"Break 1", "08:48-09:16", "after #2, 30 min"},
				{"Last Race", "09:23", "#4"},
				{"Ignored", "#4, 9", "no such race"},
			}},
		{"break and center after the same race", reg,
			hscSettings{Split: hsc.SplitFlights, Center: 5, Breaks: []hscGap{{After: 2, Minutes: 15}, {After: 1, Minutes: 20}}, Centers: []hscGap{{After: 1, Minutes: 10}}},
			&hsc.Draft{Races: []hsc.Race{{Number: 1, Time: "08:00"}, {Number: 2, Time: "08:30"}, {Number: 3, Time: "08:50"}}}, nil, "",
			[]bandCol{
				{"Races", "3", ""},
				{"1st Race", "08:00", "#1"},
				{"Break 1", "08:10-08:30", "after #1, 20 min"},
				{"Center 1", "10 min", "from #1 on"},
				{"Break 2", "08:40-08:50", "after #2, 15 min"},
				{"Last Race", "08:50", "#3"},
			}},
	} {
		msg, cols := scheduleTable(c.reg, c.s, c.d, c.err)
		if msg != c.msg || !reflect.DeepEqual(cols, c.cols) {
			t.Errorf("%s:\n got %q %q\nwant %q %q", c.name, msg, cols, c.msg, c.cols)
		}
	}
}

// bandShown reads an info band's widgets as "Head=Value/Detail | ...", or
// its message.
func bandShown(b *infoBand) string {
	if len(b.box.Objects) != 1 {
		return fmt.Sprintf("%d objects", len(b.box.Objects))
	}
	if l, ok := b.box.Objects[0].(*widget.Label); ok {
		return l.Text
	}
	row := b.box.Objects[0].(*container.Scroll).Content.(*fyne.Container)
	var cols []string
	for _, o := range row.Objects {
		col, ok := o.(*fyne.Container)
		if !ok {
			continue // separator
		}
		if b.vertical { // a fact: heading and value on a line, then its detail
			line := col.Objects[0].(*fyne.Container).Objects
			detail := ""
			if len(col.Objects) > 1 {
				detail = col.Objects[1].(*widget.Label).Text
			}
			cols = append(cols, line[0].(*widget.Label).Text+"="+line[1].(*widget.Label).Text+"/"+detail)
			continue
		}
		l := func(i int) string { return col.Objects[i].(*widget.Label).Text }
		cols = append(cols, l(0)+"="+l(1)+"/"+l(2))
	}
	return strings.Join(cols, " | ")
}

// formatNotice is the Format & Times notice strip's text, or "" when the
// strip is hidden.
func formatNotice(v *hscView) string {
	if !v.formatNote.Visible() {
		return ""
	}
	return v.formatMsg.Text
}

// The schedule band follows the Format & Times fields as they change,
// starting from the default 7-minute center. What is still missing shows
// in the notice strip over the fields; the narrow column keeps the facts.
func TestHSCScheduleFollowsFields(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	if got, n := bandShown(v.schedule), formatNotice(v); got != common.HSCScheduleNone || n != common.HSCScheduleNoRegatta {
		t.Errorf("before download: %q, notice %q", got, n)
	}
	loadTestRegatta(t, v)
	if v.center.Text != "7" {
		t.Errorf("center field = %q, want the default 7", v.center.Text)
	}
	if got, n := bandShown(v.schedule), formatNotice(v); got != common.HSCScheduleNone || n != common.HSCScheduleNeedSplit {
		t.Errorf("before flights/heats: %q, notice %q", got, n)
	}
	v.split.SetSelected(common.HSCFlights)
	if got, n := bandShown(v.schedule), formatNotice(v); got != "Races=2/" || n != common.HSCScheduleNeedStart {
		t.Errorf("before a start: %q, notice %q", got, n)
	}
	v.firstStart.SetText("08:30")
	if got, n := bandShown(v.schedule), formatNotice(v); got != "Races=2/ | 1st Race=08:30/#1 | Last Race=08:37/#2" || n != "" {
		t.Errorf("default center: %q, notice %q", got, n)
	}
	v.center.SetText("10")
	if got := bandShown(v.schedule); got != "Races=2/ | 1st Race=08:30/#1 | Last Race=08:40/#2" {
		t.Errorf("center 10: %q", got)
	}
	v.center.SetText("") // blank falls back to the default
	if got := bandShown(v.schedule); got != "Races=2/ | 1st Race=08:30/#1 | Last Race=08:37/#2" {
		t.Errorf("blank center: %q", got)
	}
	v.breaks.addRow(hscGap{After: 1, Minutes: 20})
	v.breaks.changed()
	if got := bandShown(v.schedule); got != "Races=2/ | 1st Race=08:30/#1 | Break 1=08:37-08:57/after #1, 20 min | Last Race=08:57/#2" {
		t.Errorf("with a break: %q", got)
	}
	v.firstStart.SetText("8:3x")
	if got, n := bandShown(v.schedule), formatNotice(v); got != common.HSCScheduleNone || !strings.HasPrefix(n, "The draft couldn't be built:") {
		t.Errorf("bad start: %q, notice %q", got, n)
	}
}

// Opening the HSC grows the window to hscHeight, and never shrinks one
// already taller.
func TestHSCWindowHeight(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	if h := r.window.Canvas().Size().Height; h < hscHeight {
		t.Errorf("height = %v, want at least %v", h, hscHeight)
	}
	r.window.Resize(fyne.NewSize(1000, 950))
	r.startHeatSheetCreator()
	r.heatSheet.chooser.close()
	if s := r.window.Canvas().Size(); s.Height < 950 || s.Width < 1000 {
		t.Errorf("reopened at %v, want 1000x950 kept", s)
	}
}

// Switching back to flights clears Petite Finals, on screen and saved.
func TestHSCFlightsClearPetite(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCHeats)
	v.petite.SetChecked(true)
	if !savedSettings(t, v).PetiteFinals {
		t.Fatal("petite finals not saved with heats")
	}
	v.split.SetSelected(common.HSCFlights)
	if v.petite.Checked || !v.petite.Disabled() {
		t.Errorf("with flights: checked=%v disabled=%v, want unchecked and disabled", v.petite.Checked, v.petite.Disabled())
	}
	if savedSettings(t, v).PetiteFinals {
		t.Error("petite finals still saved after switching to flights")
	}
	v.split.SetSelected(common.HSCHeats)
	if v.petite.Checked || v.petite.Disabled() {
		t.Errorf("back to heats: checked=%v disabled=%v, want unchecked and enabled", v.petite.Checked, v.petite.Disabled())
	}

	// Settings saved before this fix, flights with petite on, load cleared.
	v.settings = hscSettings{Split: hsc.SplitFlights, PetiteFinals: true, Seeds: map[int]int{}}
	v.loadFormatFields()
	if v.petite.Checked || v.settings.PetiteFinals {
		t.Errorf("loaded flights with petite: checked=%v setting=%v", v.petite.Checked, v.settings.PetiteFinals)
	}
}

// A band that changes from a one-line message to the three-row table gets
// the height the table needs: the tab around it lays out again.
func TestHSCBandsLayOutAfterChange(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	v.tabs.SelectIndex(3)
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.preview()
	for name, b := range map[string]*infoBand{"draft": v.draftBand, "schedule": v.schedule} {
		if len(b.cols) == 0 && b.facts == "" {
			t.Fatalf("%s band shows %q, want its facts", name, b.msg)
		}
		if b.vertical { // down the side of its tab: as wide as it needs
			v.tabs.SelectIndex(2)
			if got, want := b.band.Size().Width, b.band.MinSize().Width; got < want || got == 0 {
				t.Errorf("%s column is %v wide, want at least %v", name, got, want)
			}
			continue
		}
		if got, want := b.band.Size().Height, b.band.MinSize().Height; got < want {
			t.Errorf("%s band is %v high, want at least %v", name, got, want)
		}
	}
}

// laneHeads is the lane headings row that starts the By event pane.
const laneHeads = "Lane 1 | Lane 2 | Lane 3 | Lane 4 | Lane 5 | Lane 6 | "

// detailText is every label's and heading's text in an event split's right
// pane, joined.
func detailText(s *eventSplit) string {
	var out []string
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.Label:
			if w.Text != "" {
				out = append(out, w.Text)
			}
		case *canvas.Text:
			if w.Text != "" {
				out = append(out, w.Text)
			}
		case *fyne.Container:
			for _, c := range w.Objects {
				walk(c)
			}
		case *container.ThemeOverride:
			walk(w.Content)
		case *tapCell:
			walk(w.content)
		}
	}
	walk(s.detail.Content)
	return strings.Join(out, " | ")
}

// The Seeds tab lists events on the left; choosing one shows its entries on
// the right, and its seeded count follows the seeds typed.
func TestHSCSeedsSplit(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	if got := detailText(v.seedSplit); got != common.HSCSeedsEmpty {
		t.Errorf("before download: %q", got)
	}
	loadTestRegatta(t, v)
	if n := v.seedSplit.list.Length(); n != 2 {
		t.Fatalf("events listed = %d, want 2", n)
	}
	if got := detailText(v.seedSplit); !strings.HasPrefix(got, "W-Jr-1x - 3 entries, 1 scratched") || !strings.Contains(got, "A. Stone") {
		t.Errorf("first event = %q", got)
	}
	v.seedSplit.list.Select(1)
	if got := detailText(v.seedSplit); !strings.HasPrefix(got, "M-2x - 1 entry") || strings.Contains(got, "A. Stone") {
		t.Errorf("second event = %q", got)
	}
	name, sub := "", ""
	item := func() {
		o := v.seedSplit.list.CreateItem()
		v.seedSplit.list.UpdateItem(1, o)
		rows := o.(*fyne.Container).Objects
		name, sub = rows[0].(*widget.Label).Text, rows[1].(*widget.Label).Text
	}
	item()
	if name != "M-2x" || sub != "1 entry, 0 ranked" {
		t.Errorf("item = %q / %q", name, sub)
	}
	v.seedEntry(21).SetText("1")
	item()
	if sub != "1 entry, 1 ranked" {
		t.Errorf("after a seed: %q", sub)
	}
}

// The Draft tab is the running list of races; the race chosen stays chosen
// when the draft is rebuilt.
func TestHSCDraftRunningList(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.tabs.SelectIndex(3)
	v.preview()
	if v.draftRunning.Length() != 2 || v.draftRaceNum != 1 {
		t.Fatalf("running lines %d, race chosen %d; want 2 and the first", v.draftRunning.Length(), v.draftRaceNum)
	}
	if got, _ := cardText(t, v, 1); got != "#2 | 08:07 | M-2x | Lakeside Crew" {
		t.Errorf("line 2 = %q", got)
	}
	v.selectLane(2, 0)
	v.preview() // rebuilt: race 2 stays chosen
	if v.draftRaceNum != 2 || v.draftEvent != "M-2x" {
		t.Errorf("after a rebuild: race %d, event %q", v.draftRaceNum, v.draftEvent)
	}
	v.firstStart.SetText("8:xx")
	v.preview() // no draft: nothing listed
	if v.draftRunning.Length() != 0 || v.draftRaceNum != 0 {
		t.Errorf("lines after a failed draft = %d", v.draftRunning.Length())
	}
}

// Settings saved before the draft file kept the radio's label; they load
// as the file's values, and the radio maps both ways.
func TestHSCSettingsSplitValues(t *testing.T) {
	prefs := test.NewTempApp(t).Preferences()
	prefs.SetString(hscSettingsKey("999"), `{"split":"Heats","petiteFinals":true}`)
	if s := loadHSCSettings(prefs, "999"); s.Split != hsc.SplitHeats || !s.PetiteFinals {
		t.Errorf("old settings loaded as %+v", s)
	}
	for _, label := range []string{common.HSCFlights, common.HSCHeats} {
		if got := splitLabel(splitValue(label)); got != label {
			t.Errorf("%q round-trips to %q", label, got)
		}
	}
	if splitValue("") != "" || splitLabel("") != "" {
		t.Error("an unchosen split maps to something")
	}
}

// A download goes to the open draft for its regatta, else the regatta's
// saved draft, else a new one seeded from old preferences; a built draft
// keeps its own download.
func TestDraftForDownload(t *testing.T) {
	prefs := test.NewTempApp(t).Preferences()
	folder := t.TempDir()
	now := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	reg := hsc.Regatta{Name: "Spring Sprints", Events: []hsc.Event{{ID: 1, Class: "M-1x", Entries: []hsc.Entry{{ID: 11, School: "A"}}}}}
	prefs.SetString(hscSettingsKey("999"), `{"split":"flights","firstStart":"08:00"}`)

	// New: settings carried over from preferences.
	f, path, applied, err := draftForDownload(prefs, folder, "999", reg, now, nil, "")
	if err != nil || !applied || f.RegattaID != "999" || f.Settings.Split != hsc.SplitFlights || f.Settings.FirstStart != "08:00" {
		t.Fatalf("new draft = %+v %v %v", f, applied, err)
	}
	if path != filepath.Join(folder, "Spring Sprints.hsc.json") {
		t.Errorf("path = %q", path)
	}
	if err := f.SaveFile(path); err != nil {
		t.Fatal(err)
	}

	// The saved draft is found again; not built, so it takes the download.
	reg2 := reg
	reg2.Events = append(reg2.Events, hsc.Event{ID: 2, Class: "W-1x"})
	g, gpath, applied, err := draftForDownload(prefs, folder, "999", reg2, now.Add(time.Hour), nil, "")
	if err != nil || !applied || gpath != path || len(g.Regatta.Events) != 2 || !g.Downloaded.Equal(now.Add(time.Hour)) {
		t.Fatalf("reopened = %+v %v %v", g, applied, err)
	}

	// The open draft, built: keeps its download.
	if err := g.Build(nil, now); err != nil {
		t.Fatal(err)
	}
	h, _, applied, err := draftForDownload(prefs, folder, "999", reg, now.Add(2*time.Hour), g, gpath)
	if err != nil || applied || h != g || len(h.Regatta.Events) != 2 {
		t.Errorf("built draft took the download: applied %v, events %d, err %v", applied, len(h.Regatta.Events), err)
	}

	// One regatta per folder: another regatta isn't put beside it, with
	// the draft open or not.
	for _, open := range []*hsc.File{nil, g} {
		if _, _, _, err := draftForDownload(prefs, folder, "1000", reg, now, open, gpath); !errors.As(err, new(folderTakenError)) {
			t.Errorf("another regatta in the folder (open %v): %v", open != nil, err)
		}
	}

	// The folder's draft is found by regatta, even after RC renames it.
	renamed := reg2
	renamed.Name = "Spring Sprints 2027"
	if m, mpath, _, err := draftForDownload(prefs, folder, "999", renamed, now, nil, ""); err != nil || mpath != path || m.RegattaID != "999" {
		t.Errorf("renamed regatta: %q %v", mpath, err)
	}

	// A broken file where the draft should be is an error, not a new draft.
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "Broken.hsc.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := draftForDownload(prefs, other, "5", hsc.Regatta{Name: "Broken"}, now, nil, ""); err == nil {
		t.Error("a broken draft file was replaced")
	}
}

// The draft bar says whether the open version has unsaved changes, and
// whether the placement follows the settings, was edited by hand, or is
// kept.
func TestDraftBarState(t *testing.T) {
	at := time.Date(2026, 12, 28, 10, 41, 7, 0, time.Local) // seconds show: a rebuild can follow another within the minute
	for _, c := range []struct {
		p              *hsc.Placement
		named, unsaved bool
		rebuilt        rebuildMark
		want           string
	}{
		{nil, false, true, rebuildMark{}, "not saved as a version · not built yet"},
		{&hsc.Placement{Auto: true}, true, false, rebuildMark{}, "saved · follows your rankings and format"},
		{&hsc.Placement{Auto: true}, true, true, rebuildMark{at: at}, "unsaved changes · follows your rankings and format · rebuilt 10:41:07"},
		{&hsc.Placement{Auto: true}, true, true, rebuildMark{at: at, same: true}, "unsaved changes · follows your rankings and format · rebuilt 10:41:07, no change"},
		{&hsc.Placement{Edited: true}, true, true, rebuildMark{}, "unsaved changes · edited by hand"},
		{&hsc.Placement{}, true, false, rebuildMark{}, "saved · placement kept"},
	} {
		if got := draftBarState(c.p, c.named, c.unsaved, c.rebuilt); got != c.want {
			t.Errorf("%+v = %q, want %q", c.p, got, c.want)
		}
	}
}

// The window keeps the draft in its file: built, it locks the format and
// seeds; exports are numbered beside it; the app reopens it as it was.
func TestHSCDraftFileWorkflow(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	if !v.exportButton.Disabled() || !v.saveButton.Disabled() || !v.saveAsButton.Disabled() || !v.newButton.Disabled() {
		t.Error("export, save or new offered with no draft")
	}
	folder := v.regattaFolder()
	loadTestRegatta(t, v)
	if v.filePath != filepath.Join(folder, "Test Spring Regatta.hsc.json") {
		t.Fatalf("draft saved at %q", v.filePath)
	}
	v.split.SetSelected(common.HSCHeats) // ranked: the rankings print
	v.firstStart.SetText("08:00")
	if s := savedSettings(t, v); s.Split != hsc.SplitHeats || s.FirstStart != "08:00" {
		t.Errorf("settings not saved to the file: %+v", s)
	}

	// Built as soon as the format allows: it follows the settings, so the
	// format note is hidden and Start Over is offered.
	if v.file.Placed == nil || !v.file.Placed.Auto || !v.placedNote.Hidden || v.newButton.Disabled() {
		t.Fatalf("not auto-built: placed %v, note hidden %v", v.file.Placed != nil, v.placedNote.Hidden)
	}
	if !strings.Contains(v.barState.Text, common.HSCBarFollows) || v.barName.Text != "Test Spring Regatta" {
		t.Errorf("bar = %q %q", v.barName.Text, v.barState.Text)
	}
	// A hand edit keeps the placement: the format stays open (a change
	// asks, then rebuilds) and the note says so.
	v.tabs.SelectIndex(3)
	v.applyEdit(func(*hsc.File) error { return nil }, 1, 0)
	if !v.file.Placed.Edited || v.file.Placed.Auto || v.split.Disabled() || v.placedNote.Hidden {
		t.Errorf("after an edit: edited %v auto %v, split disabled %v, note hidden %v", v.file.Placed.Edited, v.file.Placed.Auto, v.split.Disabled(), v.placedNote.Hidden)
	}
	if !strings.Contains(v.barState.Text, common.HSCBarEdited) {
		t.Errorf("bar = %q", v.barState.Text)
	}
	// Seeds stay editable on a kept draft: the printed seed follows, no
	// boat moves. Exhibition and Scratched are set per entry.
	if v.seedEntry(11).Disabled() || v.seedNote.Text != common.HSCSeedsPlacedNote || v.seedNote.Hidden {
		t.Error("seeds locked on a built draft, or the note doesn't say what a change does")
	}
	before := v.file.Placed.Races[0].Lanes
	v.seedSplit.list.Select(0)
	row := v.entryControls(12).(*fyne.Container).Objects
	row[1].(*fyne.Container).Objects[0].(*focusEntry).SetText("1")                    // after the Boat slot
	row[2].(*widget.Check).SetChecked(true)                                           // exhibition
	v.entryControls(11).(*fyne.Container).Objects[3].(*widget.Check).SetChecked(true) // scratched
	if s := savedSettings(t, v); s.Seeds[12] != 1 || !s.Exhibition[12] || !s.Scratched[11] {
		t.Errorf("marks not saved: seeds %v, exhibition %v, scratched %v", s.Seeds, s.Exhibition, s.Scratched)
	}
	v.preview()
	race := v.draft.Races[0]
	if race.Lanes != before {
		for lane := 1; lane <= hsc.Lanes; lane++ {
			if race.Lanes[lane].EntryID != before[lane].EntryID {
				t.Errorf("lane %d: a boat moved after a seed change", lane)
			}
		}
	}
	if got := []string{race.Lanes[4].InfoText(), race.Lanes[3].InfoText()}; !reflect.DeepEqual(got, []string{"EXH", "SCR"}) {
		t.Errorf("printed info rows = %q, want 12 exhibition (no ranking), 11 scratched", got)
	}
	v.entryControls(11).(*fyne.Container).Objects[3].(*widget.Check).SetChecked(false)
	if savedSettings(t, v).Scratched[11] {
		t.Error("scratch not cleared")
	}

	// Export twice: v1, v2 beside the draft; timing still applies.
	v.export()
	v.firstStart.SetText("09:00")
	v.export()
	for _, n := range []string{"Test Spring Regatta Heat Sheet v1.xlsx", "Test Spring Regatta Heat Sheet v2.xlsx"} {
		if _, err := os.Stat(filepath.Join(folder, n)); err != nil {
			t.Errorf("export missing: %v", err)
		}
	}
	if !strings.HasPrefix(v.draftBand.facts, "v2 exported") {
		t.Errorf("band after two exports = %q", v.draftBand.facts)
	}

	// Reopening the app opens the draft as it was, with no download.
	w := restartHSC(t, r)
	if w.file == nil || w.file.Placed == nil || len(w.file.Exports) != 2 || w.firstStart.Text != "09:00" || w.split.Disabled() {
		t.Fatalf("reopened draft = %+v", w.file)
	}
	if w.barFile.Text != common.HSCUntitled || !strings.Contains(w.barState.Text, common.HSCBarEdited) {
		t.Errorf("draft bar = %q %q", w.barFile.Text, w.barState.Text)
	}
}

// Without a regatta folder there's nowhere to save, so a download waits.
func TestHSCDownloadNeedsFolder(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	signIn(t)
	v := r.heatSheet
	v.folder = ""
	v.refreshFolderLabel()
	if v.folderLabel.Text != common.HSCRegattaFolderNone {
		t.Errorf("folder line = %q", v.folderLabel.Text)
	}
	v.regattaID.SetText("999")
	v.download()
	if v.downloadStatus.Text != common.HSCNeedRegattaFolder {
		t.Errorf("status = %q", v.downloadStatus.Text)
	}
}

// One regatta per folder: with a regatta open, or its draft in the
// folder, another regatta's download is refused before it starts.
func TestHSCDownloadFolderTaken(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	signIn(t)
	v := r.heatSheet
	loadTestRegatta(t, v) // regatta 999
	if v.folderLabel.Text != filepath.Dir(v.filePath) {
		t.Errorf("folder line = %q", v.folderLabel.Text)
	}
	v.regattaID.SetText("1000")
	v.download()
	if !strings.Contains(v.downloadStatus.Text, "already holds Test Spring Regatta") {
		t.Errorf("open regatta: status = %q", v.downloadStatus.Text)
	}

	// New Regatta... in the same folder, had it been let through.
	dir := filepath.Dir(v.filePath)
	r.newHSCRegatta(dir)
	w := r.heatSheet
	w.regattaID.SetText("1000")
	w.download()
	if !strings.Contains(w.downloadStatus.Text, "already holds Test Spring Regatta") {
		t.Errorf("folder's regatta: status = %q", w.downloadStatus.Text)
	}
}

func TestRaceOrderRows(t *testing.T) {
	if raceOrderRows(nil) != nil {
		t.Error("rows without a draft")
	}
	d := &hsc.Draft{
		Races: []hsc.Race{
			{Number: 1, Time: "08:00", Class: "M-1x", Flight: "Heat 1", Lanes: [hsc.Lanes + 1]hsc.Lane{3: {School: "A"}, 4: {School: "B"}}},
			{Number: 2, Class: "W-1x"},
		},
		Breaks: []hsc.BreakBar{{After: 1, Length: 30 * time.Minute, Start: "08:07", End: "08:37"}},
	}
	rows := raceOrderRows(d)
	if len(rows) != 3 || rows[0].race.Number != 1 || rows[1].bar == nil || rows[2].race.Number != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	for i, want := range [][2]string{
		{"#1   08:00   M-1x", "Heat 1 · 2 boats"},
		{"Break   08:07 - 08:37", "30 min"},
		{"#2   --:--   W-1x", "0 boats"},
	} {
		if name, sub := rowText(rows[i]); name != want[0] || sub != want[1] {
			t.Errorf("row %d = %q / %q, want %q / %q", i, name, sub, want[0], want[1])
		}
	}
	if name, _ := rowText(draftRow{bar: &hsc.BreakBar{Length: time.Hour}}); name != "Break" {
		t.Errorf("untimed break = %q", name)
	}
}

// cardText is the running list's line i as shown: a race card's block -
// "#1 | 08:00 | W-Jr-1x", then its round and advance rule when it has them
// - then its lanes' schools; or a break strip's text. marked reports the
// chosen event's box.
func cardText(t *testing.T, v *hscView, i int) (txt string, marked bool) {
	t.Helper()
	o := v.draftRunning.CreateItem()
	v.draftRunning.UpdateItem(i, o)
	c := v.draftCards[o]
	if c.race.Hidden {
		return c.barTxt.Text, false
	}
	parts := []string{"#" + c.num.Text, c.time.Text}
	for _, l := range c.info {
		if l.Text != "" {
			parts = append(parts, l.Text)
		}
	}
	for lane := range hsc.Lanes {
		if s := c.cells[0][lane].Text; s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " | "), c.frame.root.Visible() // in the chosen event's box
}

// The running list is the whole draft, breaks in place, the chosen race's
// event boxed; Go to chooses a race, clearing filters that hide it.
func TestHSCDraftByRace(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.breaks.addRow(hscGap{After: 1, Minutes: 20})
	v.breaks.changed()
	v.tabs.SelectIndex(3)

	if v.draftRunning.Length() != 3 { // race 1, the break, race 2
		t.Fatalf("running lines %d", v.draftRunning.Length())
	}
	v.draftGoto.OnSubmitted("2")
	if v.draftEvent != "M-2x" || v.draftRaceNum != 2 {
		t.Errorf("go to race 2: event %q, race %d", v.draftEvent, v.draftRaceNum)
	}
	for i, want := range []struct {
		text   string
		marked bool
	}{
		{"#1 | 08:00 | W-Jr-1x | Lakeside Crew | Hillview", false},
		{"Break   08:07 - 08:27   (20 min)", false},
		{"#2 | 08:27 | M-2x | Lakeside Crew", true}, // M-2x is the event chosen
	} {
		if got, marked := cardText(t, v, i); got != want.text || marked != want.marked {
			t.Errorf("line %d = %q marked %v, want %q marked %v", i, got, marked, want.text, want.marked)
		}
	}
	v.draftGoto.OnSubmitted("99") // no such race: nothing changes
	if v.draftRaceNum != 2 {
		t.Error("an unknown race number moved the view")
	}
	// Race 1 filtered out: going to it clears the filter.
	v.setRaceFilter(draftFilter{class: "M-2x"})
	if v.draftRunning.Length() != 1 || v.draftRaceFilter.Text != "M-2x" {
		t.Fatalf("filtered: %d lines, button %q", v.draftRunning.Length(), v.draftRaceFilter.Text)
	}
	v.draftGoto.OnSubmitted("1")
	if v.draftRunning.Length() != 3 || v.draftRaceNum != 1 || v.draftRaceFilter.Text != common.HSCFilterAllRaces {
		t.Errorf("go to a hidden race: %d lines, race %d, button %q", v.draftRunning.Length(), v.draftRaceNum, v.draftRaceFilter.Text)
	}
}

// The entries list is as wide as its widest entry.
func TestEventListFitsItsText(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	if sw := v.seedSplit.strut.MinSize().Width; sw < fyne.MeasureText("2 entries, 0 ranked", theme.TextSize(), fyne.TextStyle{Italic: true}).Width {
		t.Errorf("entries list %v is narrower than its text", sw)
	}
}

// An advance rule names the races it sends boats to, found by event and
// round wherever they are in the order.
func TestProgressionRefs(t *testing.T) {
	entries := func(n, base int) []hsc.Entry {
		var es []hsc.Entry
		for i := 1; i <= n; i++ {
			es = append(es, hsc.Entry{ID: base + i, School: "S"})
		}
		return es
	}
	reg := hsc.Regatta{Events: []hsc.Event{
		{ID: 1, Class: "M-1x", Entries: entries(8, 100)},  // 2 heats -> Petite Final, Grand Final
		{ID: 2, Class: "W-8+", Entries: entries(20, 200)}, // 4 heats -> 2 Semi Finals -> Petite Final, Grand Final
		{ID: 3, Class: "M-2x", Entries: entries(3, 300)},  // a straight Final: no rule
	}}
	d, err := hsc.Build(reg, hsc.Options{Heats: true, PetiteFinals: true})
	if err != nil {
		t.Fatal(err)
	}
	num := map[string]int{}
	for _, r := range d.Races {
		num[r.Class+" "+r.Flight] = r.Number
	}
	refs := progressionRefs(d.Races)
	f := func(format string, args ...any) string { return fmt.Sprintf(format, args...) }
	for _, c := range []struct{ race, want string }{
		{"M-1x Heat 1", f("Top 3 to Grand Final (#%d), Next 3 to Petite Final (#%d)", num["M-1x Grand Final"], num["M-1x Petite Final"])},
		{"W-8+ Heat 2", f("Top 3 to Semi Final (#%d, #%d)", num["W-8+ Semi Final 1"], num["W-8+ Semi Final 2"])},
		{"W-8+ Semi Final 1", f("Top 3 to Grand Final (#%d), Next 3 to Petite Final (#%d)", num["W-8+ Grand Final"], num["W-8+ Petite Final"])},
	} {
		if got := refs[num[c.race]]; got != c.want {
			t.Errorf("%s: %q, want %q", c.race, got, c.want)
		}
	}
	if _, ok := refs[num["M-2x Final"]]; ok {
		t.Error("a race with no rule got references")
	}
	// A rule whose round isn't in the draft is left as written.
	if got := progressionRefs([]hsc.Race{{Number: 1, Class: "M-1x", Progression: "Top 3 to Final"}}); len(got) != 0 {
		t.Errorf("rule with no target races = %v", got)
	}
}

// Only break strips get a height of their own: setting one per race re-lays
// the whole running list each time, which stalled a large regatta's tab.
func TestRunningListSetsOnlyBreakHeights(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.breaks.addRow(hscGap{After: 1, Minutes: 20})
	v.breaks.changed()
	v.tabs.SelectIndex(3)
	if !reflect.DeepEqual(v.draftBarRows, map[int]bool{1: true}) {
		t.Fatalf("rows with their own height = %v, want only the break (row 1)", v.draftBarRows)
	}
	// The break goes: its row is a race again and gets the race height back.
	v.breaks.remove(v.breaks.list[0].row)
	v.preview()
	if len(v.draftBarRows) != 0 {
		t.Errorf("rows with their own height after the break went = %v", v.draftBarRows)
	}
}

// draftEditWindow is the test regatta, flights, timed, built, in By race:
// race 1 W-Jr-1x (lanes 3, 4: entries 11, 12), race 2 M-2x (lane 3: 21),
// a break after race 1.
func draftEditWindow(t *testing.T) (*Regatta, *hscView) {
	t.Helper()
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.breaks.addRow(hscGap{After: 1, Minutes: 20})
	v.breaks.changed()
	v.tabs.SelectIndex(3)
	v.buildDraft()
	return r, v
}

// entries is each race's lanes 1-6 as RC entry ids, from the saved draft.
func savedLayout(t *testing.T, v *hscView) [][hsc.Lanes]int {
	t.Helper()
	f, err := hsc.LoadFile(v.filePath)
	if err != nil {
		t.Fatal(err)
	}
	var out [][hsc.Lanes]int
	for _, r := range f.Placed.Races {
		var ids [hsc.Lanes]int
		for l := 1; l <= hsc.Lanes; l++ {
			ids[l-1] = r.Lanes[l].EntryID
		}
		out = append(out, ids)
	}
	return out
}

func TestHSCEditBarChoosing(t *testing.T) {
	_, v := draftEditWindow(t)
	if !v.edit.root.Objects[0].Visible() {
		t.Error("edit bar not shown")
	}
	// Clicking lane 3 of race 1 chooses that crew.
	o := v.draftRunning.CreateItem()
	v.draftRunning.UpdateItem(0, o)
	var cells []*tapCell
	var walk func(fyne.CanvasObject)
	walk = func(c fyne.CanvasObject) {
		switch w := c.(type) {
		case *tapCell:
			cells = append(cells, w)
		case *fyne.Container:
			for _, x := range w.Objects {
				walk(x)
			}
		}
	}
	walk(o)
	if len(cells) != 1+3*hsc.Lanes {
		t.Fatalf("clickable cells = %d, want the race block and 18 lane cells", len(cells))
	}
	card := v.draftCards[o]
	test.Tap(card.taps[0][2]) // row 1, lane 3
	if v.draftRaceNum != 1 || v.draftLane != 3 {
		t.Fatalf("chosen race %d lane %d, want 1/3", v.draftRaceNum, v.draftLane)
	}
	if v.edit.raceTag.Text != "RACE #1" || v.edit.crewTag.Text != "CREW Lane 3" {
		t.Errorf("edit bar tags %q / %q", v.edit.raceTag.Text, v.edit.crewTag.Text)
	}
	// Clicking the race block chooses the race, without a crew.
	test.Tap(card.handle)
	if v.draftRaceNum != 1 || v.draftLane != 0 {
		t.Errorf("heading click: race %d lane %d, want 1/0", v.draftRaceNum, v.draftLane)
	}
	if v.edit.up.Disabled() == false || v.edit.down.Disabled() || v.edit.remove.Disabled() == false || v.edit.place.Disabled() == false {
		t.Error("race 1 with crews: Up and Remove should be off, Down on; Place off on a full lane")
	}
}

func TestHSCEditRaces(t *testing.T) {
	_, v := draftEditWindow(t)
	v.selectLane(1, 0)

	// Move race 1 down: race 2 is chosen; the break stays after race 1.
	v.moveRace(+1)(1)
	if got := savedLayout(t, v); got[0][2] != 21 || got[1][2] != 11 || v.draftRaceNum != 2 {
		t.Fatalf("after move down: %v, chosen %d", got, v.draftRaceNum)
	}
	if !reflect.DeepEqual(savedSettings(t, v).Breaks, []hscGap{{After: 1, Minutes: 20}}) {
		t.Errorf("a move shifted the break: %v", savedSettings(t, v).Breaks)
	}

	// Add an empty race after race 1: the break follows to stay between the
	// same races, in the file, the window and its break rows.
	v.doAddRace(1, "W-1x", "Final")
	if s := savedSettings(t, v); len(s.Breaks) != 1 || s.Breaks[0].After != 1 {
		t.Errorf("break after an add at 1 = %v, want still after race 1", s.Breaks)
	}
	if got := savedLayout(t, v); len(got) != 3 || v.draftRaceNum != 2 || v.draft.Races[1].Class != "W-1x" {
		t.Fatalf("after add: %d races, chosen %d", len(got), v.draftRaceNum)
	}
	v.doRelabel(2, "W-1x", "Exhibition Race", "")
	if v.draft.Races[1].Flight != "Exhibition Race" {
		t.Errorf("relabel: %+v", v.draft.Races[1])
	}
	v.doRemoveRace(2)
	if got := savedLayout(t, v); len(got) != 2 {
		t.Errorf("after remove: %d races", len(got))
	}
	if rows, err := v.breaks.read(); err != nil || !reflect.DeepEqual(rows, savedSettings(t, v).Breaks) {
		t.Errorf("break rows %v differ from the file's %v", rows, savedSettings(t, v).Breaks)
	}

	// From race 2, Merge Into race 1: race 1 takes race 2's crews.
	v.doMerge(2, 1)
	// Race 1 is M-2x's (moved down above): it keeps its class, and the
	// merged-in W-Jr-1x crews print theirs.
	if got := savedLayout(t, v); len(got) != 1 || v.draftRaceNum != 1 || v.draft.Races[0].Class != "M-2x" ||
		v.draft.Races[0].Lanes[2].InfoText() != "W-Jr-1x" || v.draft.Races[0].Lanes[3].InfoText() != "" {
		t.Errorf("after merge: %v, class %q, lanes 2/3 info %q/%q", got, v.draft.Races[0].Class,
			v.draft.Races[0].Lanes[2].InfoText(), v.draft.Races[0].Lanes[3].InfoText())
	}
}

func TestHSCEditCrews(t *testing.T) {
	_, v := draftEditWindow(t)

	// Unplace 12 (race 1 lane 4), then place it in race 2 lane 1.
	v.selectLane(1, 4)
	v.unplaceBoat(1)
	if v.draft == nil || len(v.draft.Unplaced) != 1 {
		t.Fatalf("unplaced = %v", v.draft)
	}
	if warningFor(v.draftBand.warns, common.HSCNoteUnplaced) == nil {
		t.Errorf("band has no Unplaced warning: %+v", v.draftBand.warns)
	}
	v.selectLane(2, 1)
	if v.edit.place.Disabled() {
		t.Error("Place off on an empty lane with a crew unplaced")
	}
	v.doPlace(0, hsc.Spot{Race: 2, Lane: 1})
	if got := savedLayout(t, v); got[1][0] != 12 || len(v.draft.Unplaced) != 0 {
		t.Fatalf("after place: %v", got)
	}

	// Move 11 (race 1 lane 3) onto 21 (race 2 lane 3): they swap.
	v.doMoveBoat(hsc.Spot{Race: 1, Lane: 3}, hsc.Spot{Race: 2, Lane: 3})
	if got := savedLayout(t, v); got[0][2] != 21 || got[1][2] != 11 || v.draftRaceNum != 2 || v.draftLane != 3 {
		t.Errorf("after swap: %v, chosen %d/%d", got, v.draftRaceNum, v.draftLane)
	}
	// A bad lane changes nothing.
	before := savedLayout(t, v)
	v.doMoveBoat(hsc.Spot{Race: 2, Lane: 3}, hsc.Spot{Race: 1, Lane: 9})
	if !reflect.DeepEqual(savedLayout(t, v), before) {
		t.Error("a bad lane moved a crew")
	}

	// Re-deal W-Jr-1x from seeds: its crews are both in race 2 now, so the
	// re-deal stays there - 12, seeded, takes lane 3; 11 lane 4.
	v.settings.Seeds[12] = 1
	v.settings.Split = hsc.SplitHeats // rankings place with heats, not flights
	v.save()
	v.doRedeal(2, 1)
	if got := savedLayout(t, v); got[1][2] != 12 || got[1][3] != 11 || got[0][2] != 21 {
		t.Errorf("after re-deal: %v", got)
	}
	if twice, missing := v.file.Check(); len(twice)+len(missing) != 0 {
		t.Errorf("check after edits: twice %v missing %v", twice, missing)
	}
}

// Merge Into from an earlier race: race 1 merges into race 2, which keeps
// its class, becomes race 1, and stays chosen.
func TestHSCMergeIntoLater(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x (11, 12), race 2 M-2x (21)
	v.selectLane(1, 0)
	v.doMerge(1, 2)
	got := savedLayout(t, v)
	if len(got) != 1 || v.draftRaceNum != 1 || v.draft.Races[0].Class != "M-2x" {
		t.Fatalf("after merging race 1 into race 2: %v, chosen %d, class %q", got, v.draftRaceNum, v.draft.Races[0].Class)
	}
	if got[0][2] != 21 {
		t.Errorf("race 2's own crew moved: %v", got[0])
	}
	for lane := 1; lane <= hsc.Lanes; lane++ {
		l := v.draft.Races[0].Lanes[lane]
		if (l.EntryID == 11 || l.EntryID == 12) && l.InfoText() != "W-Jr-1x" {
			t.Errorf("merged-in crew %d prints %q, want its class", l.EntryID, l.InfoText())
		}
	}
}

// Merge Into's dropdown lists the other races as the running list titles
// them, starting on the race just before.
func TestRaceChoices(t *testing.T) {
	races := []hsc.Race{
		{Number: 1, Time: "08:00", Class: "M-1x", Flight: "Heat 1"},
		{Number: 2, Time: "08:07", Class: "M-1x", Flight: "Heat 2"},
		{Number: 3, Class: "W-2x"},
	}
	titles, nums, first := raceChoices(races, 3)
	if !reflect.DeepEqual(titles, []string{"#1   08:00   M-1x   Heat 1", "#2   08:07   M-1x   Heat 2"}) ||
		!reflect.DeepEqual(nums, []int{1, 2}) || first != 1 {
		t.Errorf("choices from race 3 = %q %v first %d", titles, nums, first)
	}
	if titles, nums, first := raceChoices(races, 1); nums[0] != 2 || first != 0 || titles[1] != "#3   --:--   W-2x" {
		t.Errorf("choices from race 1 = %q %v first %d", titles, nums, first)
	}
}

// The filter matches boat size and gender, whatever the level.
func TestDraftFilterMatches(t *testing.T) {
	for _, c := range []struct {
		f     draftFilter
		class string
		want  bool
	}{
		{draftFilter{}, "W-Jr-4+", true},
		{draftFilter{boat: "1x"}, "M-1x", true},
		{draftFilter{boat: "1x"}, "M-Jr-1x", true},
		{draftFilter{boat: "1x"}, "M-N-1x", true},
		{draftFilter{boat: "1x"}, "M-2x", false},
		{draftFilter{boat: "4+"}, "W-2-4+", true},
		{draftFilter{boat: "4+"}, "W-1-4x", false},
		{draftFilter{gender: "W"}, "W-Jr-8+", true},
		{draftFilter{gender: "W"}, "M-Jr-8+", false},
		{draftFilter{boat: "1x", gender: "M"}, "W-1x", false},
		{draftFilter{boat: "1x", gender: "M"}, "W-1x & M-1x", true},
		{draftFilter{boat: "1x"}, "Mixed race", false},
		{draftFilter{class: "M-Jr-1x"}, "M-Jr-1x", true},
		{draftFilter{class: "M-Jr-1x"}, "M-1x", false},
		{draftFilter{class: "M-1x"}, "W-1x & M-1x", true},
	} {
		if got := c.f.matches(c.class); got != c.want {
			t.Errorf("%+v matches %q = %v, want %v", c.f, c.class, got, c.want)
		}
	}
}

// The class filter narrows the running list, breaks going while it's on;
// the crew search narrows it to races with that crew; All races brings
// everything back.
func TestHSCDraftFilter(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x, break, race 2 M-2x
	v.setRaceFilter(draftFilter{boat: "1x"})
	if v.draftRunning.Length() != 1 || v.draftRows[0].race.Number != 1 || v.draftRaceFilter.Text != "All 1x" {
		t.Errorf("1x: running lines %d (no break, no M-2x), button %q", v.draftRunning.Length(), v.draftRaceFilter.Text)
	}
	v.setRaceFilter(draftFilter{boat: "2x", gender: "M"})
	if v.draftRunning.Length() != 1 || v.draftRows[0].race.Class != "M-2x" || v.draftRaceNum != 2 {
		t.Errorf("men's 2x: running lines %d, race chosen %d", v.draftRunning.Length(), v.draftRaceNum)
	}
	v.setRaceFilter(draftFilter{})
	v.draftFind.SetText("hillview")
	if v.draftRunning.Length() != 1 || v.draftRows[0].race.Number != 1 {
		t.Errorf("hillview: running lines %d", v.draftRunning.Length())
	}
	// The found crew is drawn in colour; the race's other crews aren't.
	o := v.draftRunning.CreateItem()
	v.draftRunning.UpdateItem(0, o)
	c := v.draftCards[o]
	if c.cells[0][3].Importance != widget.WarningImportance || c.cells[2][3].Importance != widget.WarningImportance {
		t.Error("Hillview (lane 4) isn't coloured")
	}
	if c.cells[0][2].Importance != widget.MediumImportance {
		t.Error("Lakeside (lane 3) is coloured")
	}
	v.setRaceFilter(draftFilter{class: "M-2x"}) // and hillview: nothing
	if v.draftRunning.Length() != 0 || v.draftRaceNum != 0 {
		t.Errorf("M-2x with hillview: %d lines, race %d", v.draftRunning.Length(), v.draftRaceNum)
	}
	v.draftFind.SetText("")
	v.setRaceFilter(draftFilter{})
	if v.draftRunning.Length() != 3 {
		t.Errorf("all: running %d", v.draftRunning.Length())
	}
}

// The Race menu offers each boat size the draft races, its genders when it
// has both, and its classes; a merged race offers each of its classes.
func TestFilterGroups(t *testing.T) {
	races := []hsc.Race{{Class: "W-Jr-1x"}, {Class: "M-2x"}, {Class: "M-1-1x"}, {Class: "W-8+ & M-8+"}, {Class: "W-Jr-1x"}}
	got := filterGroups(races)
	want := []filterGroup{
		{size: "1x", genders: []string{"W", "M"}, classes: []string{"W-Jr-1x", "M-1-1x"}},
		{size: "2x", genders: []string{"M"}, classes: []string{"M-2x"}},
		{size: "8+", genders: []string{"W", "M"}, classes: []string{"W-8+", "M-8+"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %+v", got)
	}
	for f, label := range map[draftFilter]string{
		{}: common.HSCFilterAllRaces, {boat: "1x"}: "All 1x", {boat: "1x", gender: "W"}: "Women's 1x",
		{boat: "8+", gender: "M"}: "Men's 8+", {class: "W-Jr-1x"}: "W-Jr-1x",
	} {
		if f.label() != label {
			t.Errorf("%+v label = %q, want %q", f, f.label(), label)
		}
	}
}

// An event split by hand: relabel two races as heats, add a Final after
// them, and fill it from the heats; then one lane by hand.
func TestHSCFillFromHeats(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x (11, 12), race 2 M-2x (21)
	v.doRelabel(1, "W-Jr-1x", "Heat 1", "")
	v.doRelabel(2, "W-Jr-1x", "Heat 2", "")
	v.doAddRace(2, "W-Jr-1x", "Final")

	titles, nums, ticked := fillChoices(v.draft.Races, 3)
	if !reflect.DeepEqual(nums, []int{1, 2}) || !reflect.DeepEqual(ticked, titles) {
		t.Fatalf("fill choices %q %v, ticked %q", titles, nums, ticked)
	}
	v.doFill(3, nums)
	final := v.draft.Races[2]
	var got []string
	for lane := 1; lane <= hsc.Lanes; lane++ {
		got = append(got, final.Lanes[lane].School+" "+final.Lanes[lane].Info)
	}
	// Heats of 2 boats and 1: each sends one fewer than it holds, at least 1.
	if !reflect.DeepEqual(got, []string{" ", " ", "1st Heat 1", "1st Heat 2", " ", " "}) {
		t.Errorf("final lanes = %q", got)
	}
	if r := v.draft.Races[0].Progression; r != "Top 1 to Final" {
		t.Errorf("heat 1 rule = %q", r)
	}
	if refs := progressionRefs(v.draft.Races); !strings.Contains(refs[1], "#3") {
		t.Errorf("rule doesn't point at the Final: %v", refs)
	}
	if v.draftRaceNum != 3 {
		t.Errorf("chosen race %d, want the Final", v.draftRaceNum)
	}

	// Set Placeholder: off on a crew, on over a placeholder.
	v.selectLane(1, 3)
	if !v.edit.placeholder.Disabled() {
		t.Error("Set Placeholder on over a crew")
	}
	v.selectLane(3, 1)
	if v.edit.placeholder.Disabled() {
		t.Error("Set Placeholder off over a placeholder")
	}
	v.doSetPlaceholder(hsc.Spot{Race: 3, Lane: 1}, 4, 2)
	if l := v.draft.Races[2].Lanes[1]; l.School != "4th" || l.Info != "Heat 2" || !l.Placeholder {
		t.Errorf("lane 1 = %+v", l)
	}
	if v.draftRaceNum != 3 || v.draftLane != 1 {
		t.Errorf("chosen %d/%d, want 3/1", v.draftRaceNum, v.draftLane)
	}
}

func TestEarlierChoicesAndPlaceName(t *testing.T) {
	races := []hsc.Race{{Number: 1, Class: "M-1x"}, {Number: 2, Class: "M-1x"}, {Number: 3, Class: "M-1x"}}
	if _, nums, first := earlierChoices(races, 3); !reflect.DeepEqual(nums, []int{1, 2}) || first != 1 {
		t.Errorf("earlier than 3: %v first %d", nums, first)
	}
	if _, nums, _ := earlierChoices(races, 1); len(nums) != 0 {
		t.Errorf("earlier than 1: %v", nums)
	}
	if got := []string{placeName(1), placeName(2), placeName(3), placeName(6)}; !reflect.DeepEqual(got, []string{"1st", "2nd", "3rd", "6th"}) {
		t.Errorf("places = %v", got)
	}
}

func TestRoundChoicesAndClash(t *testing.T) {
	races := []hsc.Race{
		{Number: 1, Class: "W-Jr-1x", Flight: "Heat 1"},
		{Number: 2, Class: "W-Jr-1x", Flight: "heat 2"},
		{Number: 3, Class: "W-Jr-1x", Flight: "Final"},
		{Number: 4, Class: "M-2x"},
	}
	if got := roundChoices(races, "W-Jr-1x", 0); !reflect.DeepEqual(got, []string{
		"Heat 3", "Semi Final 1", "Final", "Grand Final", "Petite Final", "Flight 1", common.HSCNoneChoice, // Final though it has one
	}) {
		t.Errorf("W-Jr-1x rounds = %q", got)
	}
	// Relabelling heat 2 frees its number; a fresh class starts at 1.
	if got := roundChoices(races, "W-Jr-1x", 2)[0]; got != "Heat 2" {
		t.Errorf("relabelling race 2: first round %q, want Heat 2", got)
	}
	if got := roundChoices(races, "M-2x", 0); got[0] != "Heat 1" || got[2] != "Final" {
		t.Errorf("M-2x rounds = %q", got)
	}
	if n := roundClash(races, "W-Jr-1x", "Heat 2", 0); n != 2 {
		t.Errorf("clash = %d, want race 2", n)
	}
	if n := roundClash(races, "W-Jr-1x", "Heat 2", 2); n != 0 {
		t.Errorf("race 2 clashes with itself: %d", n)
	}
	if got := clashText(races, "W-Jr-1x", "Heat 1", 0); got != "W-Jr-1x already has Heat 1 (#1)." {
		t.Errorf("clash text = %q", got)
	}
	if got := clashText(races, "W-Jr-1x", "Final", 0); got != "W-Jr-1x already has Final (#3) - relabel #3 (say Heat 1) if it's now a heat." {
		t.Errorf("clash text = %q", got)
	}
	if clashText(races, "W-Jr-1x", common.HSCNoneChoice, 0) != "" || clashText(races, "M-2x", "", 0) != "" {
		t.Error("no round warned of a clash")
	}
}

func TestClassRuleAndLaneChoices(t *testing.T) {
	events := []hsc.Event{{Class: "W-1x"}, {Class: "M-1x"}}
	races := []hsc.Race{{Class: "M-1x"}, {Class: "W-1x & M-1x"}}
	if got := classChoices(events, races); !reflect.DeepEqual(got, []string{"W-1x", "M-1x", "W-1x & M-1x"}) {
		t.Errorf("classes = %q", got)
	}
	rules := ruleChoices()
	if rules[0] != "Top 3 to Final" || rules[1] != "Top 3 to Grand Final, Next 3 to Petite Final" ||
		rules[len(rules)-1] != common.HSCNoneChoice {
		t.Errorf("rules = %q", rules)
	}
	// The rules offered are the ones Build writes.
	d, err := hsc.Build(hsc.Regatta{Events: []hsc.Event{{ID: 1, Class: "M-1x", Entries: func() []hsc.Entry {
		var es []hsc.Entry
		for i := 1; i <= 8; i++ {
			es = append(es, hsc.Entry{ID: i, EventID: 1, School: "Lakeside Crew"})
		}
		return es
	}()}}}, hsc.Options{Heats: true, PetiteFinals: true})
	if err != nil || d.Races[0].Progression != rules[1] {
		t.Errorf("Build's rule %q isn't offered (%v)", d.Races[0].Progression, err)
	}
	var r hsc.Race
	r.Lanes[3] = hsc.Lane{EntryID: 1, School: "Lakeside Crew"}
	r.Lanes[5] = hsc.Lane{School: "1st", Info: "Heat 2", Placeholder: true}
	if got := laneChoices(r); !reflect.DeepEqual(got, []string{
		"1: (empty)", "2: (empty)", "3: Lakeside Crew", "4: (empty)", "5: 1st Heat 2", "6: (empty)",
	}) {
		t.Errorf("lanes = %q", got)
	}
	if chosenText(common.HSCNoneChoice) != "" || chosenText("Heat 1") != "Heat 1" {
		t.Error("chosenText")
	}
}

// dialogWidgets finds the widgets of type T in the dialog on top.
func dialogWidgets[T fyne.CanvasObject](t *testing.T, v *hscView) []T {
	t.Helper()
	var out []T
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if w, ok := o.(T); ok {
			out = append(out, w)
		}
		switch c := o.(type) {
		case *fyne.Container:
			for _, x := range c.Objects {
				walk(x)
			}
		case fyne.Widget:
			r := test.TempWidgetRenderer(t, c)
			for _, x := range r.Objects() {
				walk(x)
			}
		}
	}
	if top := v.r.window.Canvas().Overlays().Top(); top != nil {
		walk(top)
	}
	return out
}

// Relabel's fields are dropdowns that can still be typed in; changing the
// class re-suggests the round and warns of a clash.
func TestHSCRelabelFields(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x, race 2 M-2x
	v.doRelabel(1, "W-Jr-1x", "Heat 1", "")
	items, read := v.labelFields("M-2x", "", "", 2, true)
	class := items[0].Widget.(*widget.SelectEntry)
	round := items[1].Widget.(*widget.SelectEntry)
	clash := items[3].Widget.(*fyne.Container).Objects[0].(*widget.Label) // the notice's plain label carries its text
	class.SetText("W-Jr-1x")
	round.SetText("Heat 1")
	if clash.Text != "W-Jr-1x already has Heat 1 (#1)." {
		t.Errorf("clash note = %q", clash.Text)
	}
	round.SetText("Heat 2")
	if clash.Text != "" {
		t.Errorf("clash note on a new round = %q", clash.Text)
	}
	items[2].Widget.(*widget.SelectEntry).SetText(common.HSCNoneChoice)
	if c, r, p := read(); c != "W-Jr-1x" || r != "Heat 2" || p != "" {
		t.Errorf("read = %q %q %q", c, r, p)
	}
	if items, _ := v.labelFields("M-2x", "", "", 0, false); len(items) != 3 {
		t.Errorf("Add Race has %d fields, want class, round and the note", len(items))
	}
}

// Move / Swap picks a race and a lane from dropdowns; the lanes follow the
// race and show what is in each.
func TestHSCMoveBoatDialog(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x: 11 lane 3, 12 lane 4; race 2 M-2x: 21 lane 3
	v.selectLane(1, 3)
	v.moveBoat(1)
	races, lanes := dialogWidgets[*raceSelect](t, v), dialogWidgets[*widget.Select](t, v)
	if len(races) != 1 || len(lanes) != 1 {
		t.Fatalf("race pickers %d, lane selects %d", len(races), len(lanes))
	}
	race, lane := races[0], lanes[0]
	if race.SelectedIndex() != 0 || lane.Selected != "3: Lakeside Crew" {
		t.Errorf("starts on race %d, lane %q", race.SelectedIndex(), lane.Selected)
	}
	race.SetSelectedIndex(1)
	if lane.Options[0] != "1: (empty)" || lane.SelectedIndex() != 2 {
		t.Errorf("race 2 lanes %q, chosen %d", lane.Options, lane.SelectedIndex())
	}
	lane.SetSelectedIndex(0)
	test.Tap(dialogButton(t, v, common.HSCApply))
	if got := savedLayout(t, v); got[1][0] != 11 || got[0][2] != 0 || v.draftRaceNum != 2 || v.draftLane != 1 {
		t.Errorf("after move: %v, chosen %d/%d", got, v.draftRaceNum, v.draftLane)
	}
}

// dialogButton is the dialog's button labelled text.
func dialogButton(t *testing.T, v *hscView, label string) *widget.Button {
	t.Helper()
	for _, b := range dialogWidgets[*widget.Button](t, v) {
		if b.Text == label {
			return b
		}
	}
	t.Fatalf("no %q button", label)
	return nil
}

// Exhibition and Scratched in the Draft tab's edit bar mark the chosen
// crew, as the Entries tab does, and keep it chosen.
func TestHSCDraftMarksChosenCrew(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x: 11 lane 3, 12 lane 4
	v.selectLane(1, 0)
	if !v.edit.exh.Disabled() || !v.edit.scr.Disabled() {
		t.Error("marks on with no crew chosen")
	}
	v.selectLane(1, 4)
	if v.edit.exh.Disabled() || v.edit.exh.Checked {
		t.Fatal("Exhibition not offered for crew 12")
	}
	v.edit.exh.SetChecked(true)
	if !v.settings.Exhibition[12] || !savedSettings(t, v).Exhibition[12] {
		t.Error("Exhibition not saved")
	}
	if got := v.draft.Races[0].Lanes[4].InfoText(); got != "EXH" {
		t.Errorf("lane 4 info = %q, want EXH", got)
	}
	if v.draftRaceNum != 1 || v.draftLane != 4 || !v.edit.exh.Checked {
		t.Errorf("chosen %d/%d, ticked %v", v.draftRaceNum, v.draftLane, v.edit.exh.Checked)
	}
	v.edit.scr.SetChecked(true)
	if got := v.draft.Races[0].Lanes[4].InfoText(); got != "SCR" {
		t.Errorf("lane 4 info = %q, want SCR", got)
	}
	// Another crew: the boxes follow it, without marking it.
	v.selectLane(1, 3)
	if v.edit.exh.Checked || v.edit.scr.Checked || v.settings.Exhibition[11] || v.settings.Scratched[11] {
		t.Error("crew 11 shows or got crew 12's marks")
	}
	v.selectLane(1, 4)
	v.edit.scr.SetChecked(false)
	if v.settings.Scratched[12] || !v.settings.Exhibition[12] {
		t.Errorf("unticking Scratched: scr %v exh %v", v.settings.Scratched[12], v.settings.Exhibition[12])
	}
}

// A search matches every word, ignoring case, in a crew's class, school
// (the sheet's name or RC's) or stroke.
func TestFindEntries(t *testing.T) {
	events := []hsc.Event{
		{Class: "W-Jr-1x", Entries: []hsc.Entry{{ID: 11, School: "Lakeside HS", Stroke: "A. Stone"}, {ID: 12, School: "Hillview", Stroke: "B. Smith"}}},
		{Class: "M-2x", Entries: []hsc.Entry{{ID: 21, School: "Lakeside HS", Stroke: "D. Smith"}}},
	}
	sheet := func(rc string) string {
		if rc == "Lakeside HS" {
			return "Lakeside Crew"
		}
		return rc
	}
	ids := func(q string) []int {
		var out []int
		for _, m := range findEntries(events, sheet, q) {
			out = append(out, m.entry.ID)
		}
		return out
	}
	for q, want := range map[string][]int{
		"lakeside":      {11, 21},
		"LAKESIDE crew": {11, 21}, // the sheet's name
		"hs 2x":         {21},     // RC's name, and the class
		"smith":         {12, 21},
		"jr smith":      {12},
		"m-2x":          {21},
		"nobody":        nil,
		"l":             nil, // too short to search
		"  ":            nil,
	} {
		if got := ids(q); !reflect.DeepEqual(got, want) {
			t.Errorf("%q found %v, want %v", q, got, want)
		}
	}
	if m := findEntries(events, sheet, "stone"); m[0].school != "Lakeside Crew" || m[0].event != 0 {
		t.Errorf("match = %+v", m[0])
	}
	if matchesText(1) != "1 match" || matchesText(3) != "3 matches" {
		t.Error("matchesText")
	}
}

// The Find box narrows the events list to those with a match and lists the
// matches, with their controls; clearing it brings the event back.
func TestHSCEntriesFind(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)      // W-Jr-1x: 11 Lakeside Crew A. Stone, 12 Hillview, 13 Hillview (RC scratch); M-2x: 21 Lakeside Crew
	v.seedSplit.list.Select(1) // M-2x on show
	v.seedFind.SetText("lakeside")
	if n := v.seedSplit.list.Length(); n != 2 {
		t.Errorf("events with a match = %d, want 2", n)
	}
	got := detailText(v.seedSplit)
	if !strings.HasPrefix(got, `2 matches for "lakeside"`) || !strings.Contains(got, "A. Stone") ||
		!strings.Contains(got, "D. Brook") || strings.Contains(got, "B. Rivers") {
		t.Errorf("matches = %q", got)
	}
	// The school that matched is amber; the class and stroke aren't; the
	// Find box is outlined.
	colour := map[string]widget.Importance{}
	var paint func(o fyne.CanvasObject)
	paint = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.Label:
			colour[w.Text] = w.Importance
		case *fyne.Container:
			for _, c := range w.Objects {
				paint(c)
			}
		}
	}
	paint(v.seedSplit.detail.Content)
	if colour["Lakeside Crew"] != widget.WarningImportance || colour["A. Stone"] != widget.MediumImportance || colour["W-Jr-1x"] != widget.MediumImportance {
		t.Errorf("colours: school %v, stroke %v, class %v", colour["Lakeside Crew"], colour["A. Stone"], colour["W-Jr-1x"])
	}
	if !v.seedFindLine.Visible() {
		t.Error("Find box not outlined while searching")
	}
	o := v.seedSplit.list.CreateItem()
	v.seedSplit.list.UpdateItem(0, o)
	if sub := o.(*fyne.Container).Objects[1].(*widget.Label).Text; sub != "1 match" {
		t.Errorf("W-Jr-1x item = %q", sub)
	}

	// Mark a match: saved as from the event's list.
	checks := []*widget.Check{}
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.Check:
			checks = append(checks, w)
		case *fyne.Container:
			for _, c := range w.Objects {
				walk(c)
			}
		}
	}
	walk(v.seedSplit.detail.Content)
	if len(checks) != 4 {
		t.Fatalf("checks = %d, want Exhibition and Scratched for 2 crews", len(checks))
	}
	checks[3].SetChecked(true) // D. Brook, Scratched
	if !savedSettings(t, v).Scratched[21] {
		t.Error("Scratched from the matches not saved")
	}

	// Hillview: the RC scratch is listed, without controls.
	v.seedFind.SetText("hillview")
	if got := detailText(v.seedSplit); !strings.Contains(got, "C. Marsh") || !strings.Contains(got, common.HSCScratched) {
		t.Errorf("hillview = %q", got)
	}
	v.seedFind.SetText("nobody")
	if got := detailText(v.seedSplit); got != `No crew matches "nobody".` || v.seedSplit.list.Length() != 0 {
		t.Errorf("no match = %q, %d events", got, v.seedSplit.list.Length())
	}

	// Choosing an event while searching shows all of it.
	v.seedFind.SetText("stone")
	v.seedSplit.list.Select(0)
	if got := detailText(v.seedSplit); !strings.HasPrefix(got, "W-Jr-1x - 3 entries") {
		t.Errorf("event from a search = %q", got)
	}
	// Clearing: every event, and the event last on show.
	v.seedFind.SetText("")
	if v.seedFindLine.Visible() {
		t.Error("Find box still outlined after clearing")
	}
	if n := v.seedSplit.list.Length(); n != 2 {
		t.Errorf("events after clearing = %d", n)
	}
	if got := detailText(v.seedSplit); !strings.HasPrefix(got, "W-Jr-1x - 3 entries") {
		t.Errorf("after clearing = %q", got)
	}
}

// A mark made on the Draft tab shows on the Entries tab when it comes back
// into view.
func TestHSCEntriesShowDraftMarks(t *testing.T) {
	_, v := draftEditWindow(t)
	v.selectLane(1, 4)
	v.edit.exh.SetChecked(true)
	v.tabs.SelectIndex(1)
	found := false
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.Check:
			if w.Text == common.HSCExhibitionToggle && w.Checked {
				found = true
			}
		case *fyne.Container:
			for _, c := range w.Objects {
				walk(c)
			}
		}
	}
	walk(v.seedSplit.detail.Content)
	if !found {
		t.Error("the Entries tab doesn't show the Draft tab's Exhibition mark")
	}
}

// The matches list stops at findMax rows and says so.
func TestHSCEntriesFindCap(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	ev := &v.regatta.Events[1]
	for i := 0; i < findMax+5; i++ {
		ev.Entries = append(ev.Entries, hsc.Entry{ID: 1000 + i, School: "Lakeside Crew", Stroke: fmt.Sprintf("Z%d. Rower", i)})
	}
	v.seedFind.SetText("rower")
	if got := detailText(v.seedSplit); !strings.HasPrefix(got, fmt.Sprintf(`%d of %d shown for "rower"`, findMax, findMax+5)) {
		t.Errorf("capped title = %q", got)
	}
}

// The Draft tab's help covers every button on the tab and in its edit bar,
// by the label it shows.
func TestHSCDraftHelpCoversButtons(t *testing.T) {
	_, v := draftEditWindow(t)
	var names []string
	for _, s := range common.HSCDraftHelp {
		for _, it := range s.Items {
			names = append(names, it.Name)
			if it.What == "" {
				t.Errorf("%q has no description", it.Name)
			}
		}
	}
	inHelp := func(label string) bool {
		for _, n := range names {
			if n == label || strings.HasPrefix(n, label+" / ") || strings.HasSuffix(n, " / "+label) {
				return true
			}
		}
		return false
	}
	var buttons []*widget.Button
	buttons = append(buttons, v.newButton, v.exportButton, v.edit.place, v.edit.placeholder)
	buttons = append(buttons, v.edit.race...)
	buttons = append(buttons, v.edit.lane...)
	for _, b := range buttons {
		if b.Text == "" { // the up / down arrows, named in the help by HSCMoveUpDown
			if !inHelp(common.HSCMoveUpDown) {
				t.Error("the arrow buttons aren't in the help")
			}
			continue
		}
		if !inHelp(b.Text) {
			t.Errorf("button %q isn't in the help", b.Text)
		}
	}
	for _, c := range []*widget.Check{v.edit.exh, v.edit.scr} {
		if !inHelp(c.Text) {
			t.Errorf("check %q isn't in the help", c.Text)
		}
	}
	for _, f := range []string{v.draftGoto.PlaceHolder, v.draftFind.PlaceHolder, common.HSCFilterAllRaces} {
		if !inHelp(f) {
			t.Errorf("filter %q isn't in the help", f)
		}
	}

	v.showDraftHelp()
	top := v.r.window.Canvas().Overlays().Top()
	if top == nil {
		t.Fatal("no help dialog")
	}
	found := false
	for _, l := range dialogWidgets[*widget.Label](t, v) {
		if l.Text == common.HSCFillFromHeats {
			found = true
		}
	}
	if !found {
		t.Error("the help dialog doesn't list Fill From Heats")
	}
}

// The chosen crew's lane is outlined in ChosenOutline - yellow on the dark
// theme - and only that lane.
func TestHSCChosenLaneOutline(t *testing.T) {
	_, v := draftEditWindow(t)
	v.selectLane(1, 4)
	o := v.draftRunning.CreateItem()
	v.draftRunning.UpdateItem(0, o)
	lines := v.draftCards[o].lines // the lane borders, row by row
	if len(lines) != 3*hsc.Lanes {
		t.Fatalf("lane borders = %d", len(lines))
	}
	for i, l := range lines {
		chosen := i%hsc.Lanes == 3
		if (l.StrokeColor == uitheme.ChosenOutline()) != chosen || (l.StrokeWidth == 2) != chosen {
			t.Errorf("cell %d: stroke %v width %v, chosen %v", i, l.StrokeColor, l.StrokeWidth, chosen)
		}
	}
}

// The HSC window is headed by the wordmark, at the race tree's size.
func TestHSCWindowWordmark(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	var img *canvas.Image
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *canvas.Image:
			if img == nil {
				img = w
			}
		case *fyne.Container:
			for _, c := range w.Objects {
				walk(c)
			}
		}
	}
	walk(r.window.Content())
	if img == nil {
		t.Fatal("no wordmark in the HSC window")
	}
	if got := img.MinSize(); got != fyne.NewSize(treeWordmarkWidth, treeWordmarkHeight) {
		t.Errorf("wordmark size = %v, want the race tree's %vx%v", got, treeWordmarkWidth, treeWordmarkHeight)
	}
}

// The Entries tab lists an event's crews by school, then stroke.
func TestSortedEntries(t *testing.T) {
	entries := []hsc.Entry{
		{ID: 1, School: "lakeside", Stroke: "B. Two"},
		{ID: 2, School: "Hillview", Stroke: "Z. Last"},
		{ID: 3, School: "Lakeside", Stroke: "A. One"},
		{ID: 4, School: "RC Name", Stroke: "C. Three"},
	}
	sheet := func(rc string) string {
		if rc == "RC Name" {
			return "Academy" // the sheet's name sorts it first
		}
		return rc
	}
	var got []int
	for _, e := range sortedEntries(entries, sheet) {
		got = append(got, e.ID)
	}
	if !reflect.DeepEqual(got, []int{4, 2, 3, 1}) {
		t.Errorf("order = %v, want 4 2 3 1", got)
	}
	if entries[0].ID != 1 {
		t.Error("sortedEntries reordered the event itself")
	}
}

// entryRows are the Entries tab's right-pane rows: each one's highlight and
// its seed field and boxes.
func entryRows(v *hscView) (bgs []*canvas.Rectangle, seeds []*focusEntry, checks [][]*widget.Check) {
	var walk func(fyne.CanvasObject, int)
	walk = func(o fyne.CanvasObject, row int) {
		switch w := o.(type) {
		case *focusEntry:
			seeds = append(seeds, w)
		case *widget.Check:
			checks[row] = append(checks[row], w)
		case *fyne.Container:
			for _, c := range w.Objects {
				walk(c, row)
			}
		}
	}
	var find func(fyne.CanvasObject)
	find = func(o fyne.CanvasObject) {
		c, ok := o.(*fyne.Container)
		if !ok {
			return
		}
		if len(c.Objects) == 2 {
			if bg, ok := c.Objects[0].(*canvas.Rectangle); ok {
				bgs = append(bgs, bg)
				checks = append(checks, nil)
				walk(c.Objects[1], len(bgs)-1)
				return
			}
		}
		for _, x := range c.Objects {
			find(x)
		}
	}
	find(v.seedSplit.detail.Content)
	return bgs, seeds, checks
}

// Working on an entry row - its seed field focused, or a box ticked -
// highlights the whole row, and only that row.
func TestHSCEntriesRowHighlight(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v) // W-Jr-1x: Hillview B. Rivers, Hillview C. Marsh (RC scratch), Lakeside Crew A. Stone
	if got := detailText(v.seedSplit); !strings.Contains(got, "Hillview | B. Rivers") ||
		strings.Index(got, "B. Rivers") > strings.Index(got, "A. Stone") {
		t.Errorf("not in school order: %q", got)
	}
	v.tabs.SelectIndex(1) // the Entries tab, on show so its fields can take focus
	bgs, seeds, checks := entryRows(v)
	if len(bgs) != 3 || len(seeds) != 2 {
		t.Fatalf("rows %d, seed fields %d", len(bgs), len(seeds))
	}
	lit := func() []bool {
		var out []bool
		for _, bg := range bgs {
			out = append(out, bg.FillColor != color.Transparent)
		}
		return out
	}
	r.window.Canvas().Focus(seeds[1]) // Lakeside Crew, the third row
	if got := lit(); !reflect.DeepEqual(got, []bool{false, false, true}) {
		t.Errorf("after focusing Lakeside's seed: %v", got)
	}
	if bgs[2].FillColor != uitheme.Color(theme.ColorNameSelection) {
		t.Errorf("highlight = %v", bgs[2].FillColor)
	}
	checks[0][0].SetChecked(true) // Hillview B. Rivers, Exhibition
	if got := lit(); !reflect.DeepEqual(got, []bool{true, false, false}) {
		t.Errorf("after ticking Hillview's box: %v", got)
	}
	if !v.settings.Exhibition[12] {
		t.Error("the tick wasn't saved")
	}
}

// Up, Down and Enter move between the Entries tab's seed fields; Down or
// Enter in the Find box goes to the first, Up from the first back to it.
func TestHSCEntriesKeys(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v) // W-Jr-1x seed fields: Hillview B. Rivers, Lakeside Crew A. Stone
	v.tabs.SelectIndex(1)
	_, seeds, _ := entryRows(v)
	c := r.window.Canvas()
	key := func(o fyne.Focusable, name fyne.KeyName) { o.TypedKey(&fyne.KeyEvent{Name: name}) }

	c.Focus(seeds[0])
	key(seeds[0], fyne.KeyDown)
	if c.Focused() != seeds[1] {
		t.Fatal("Down didn't move to the next seed")
	}
	key(seeds[1], fyne.KeyDown) // the last: stays
	if c.Focused() != seeds[1] {
		t.Error("Down from the last seed moved")
	}
	key(seeds[1], fyne.KeyUp)
	if c.Focused() != seeds[0] {
		t.Error("Up didn't move to the seed above")
	}
	seeds[0].SetText("2")
	key(seeds[0], fyne.KeyReturn)
	if c.Focused() != seeds[1] || savedSettings(t, v).Seeds[12] != 2 {
		t.Errorf("Enter: focus %v, seed %v", c.Focused(), savedSettings(t, v).Seeds)
	}
	key(seeds[1], fyne.KeyUp)
	key(seeds[0], fyne.KeyUp)
	if c.Focused() != v.seedFind {
		t.Error("Up from the first seed didn't go to Find")
	}
	key(v.seedFind, fyne.KeyDown)
	if c.Focused() != seeds[0] {
		t.Error("Down from Find didn't go to the first seed")
	}
	// Other keys still edit the field.
	key(seeds[0], fyne.KeyEnd)
	key(seeds[0], fyne.KeyBackspace)
	if seeds[0].Text != "" {
		t.Errorf("Backspace left %q", seeds[0].Text)
	}

	// Search: Enter in Find goes to the first match's seed.
	v.seedFind.SetText("lakeside")
	_, seeds, _ = entryRows(v)
	c.Focus(v.seedFind)
	key(v.seedFind, fyne.KeyReturn)
	if c.Focused() != seeds[0] {
		t.Error("Enter in Find didn't go to the first match")
	}
	v.seedFind.SetText("nobody")
	c.Focus(v.seedFind)
	key(v.seedFind, fyne.KeyDown) // no matches: stays
	if c.Focused() != v.seedFind {
		t.Error("Down with no matches left Find")
	}
}

// Moving down past the bottom of the pane scrolls the row into view.
func TestHSCEntriesKeysScroll(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	ev := &v.regatta.Events[1]
	for i := range 40 {
		ev.Entries = append(ev.Entries, hsc.Entry{ID: 2000 + i, School: fmt.Sprintf("School %02d", i), Stroke: "A. Rower"})
	}
	v.tabs.SelectIndex(1)
	v.seedSplit.list.Select(1)
	_, seeds, _ := entryRows(v)
	c := r.window.Canvas()
	c.Focus(seeds[0])
	for i := 0; i < len(seeds)-1; i++ {
		seeds[i].TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	}
	if c.Focused() != seeds[len(seeds)-1] {
		t.Fatal("didn't reach the last seed")
	}
	if v.seedSplit.detail.Offset.Y == 0 {
		t.Error("the pane didn't scroll to the last seed")
	}
	for i := len(seeds) - 1; i > 0; i-- {
		seeds[i].TypedKey(&fyne.KeyEvent{Name: fyne.KeyUp})
	}
	if v.seedSplit.detail.Offset.Y != 0 {
		t.Errorf("back at the top, offset %v", v.seedSplit.detail.Offset.Y)
	}
}

// On a built draft, changing flights or heats, or Petite Finals, asks:
// Rebuild applies it and builds again, keeping seeds and marks; Cancel
// puts the choice back and leaves the draft alone.
func TestHSCFormatChangeOnBuiltDraft(t *testing.T) {
	_, v := draftEditWindow(t) // built with flights: race 1 W-Jr-1x, race 2 M-2x
	v.settings.Seeds[12] = 1
	v.markEntry(&v.settings.Exhibition, 11, true) // saves
	v.preview()
	v.doAddRace(2, "M-2x", "Extra") // a hand edit: three races
	if len(v.file.Placed.Races) != 3 {
		t.Fatalf("races = %d", len(v.file.Placed.Races))
	}
	if v.split.Disabled() {
		t.Fatal("format locked on a built draft")
	}

	// Cancel: back to Flights, nothing rebuilt.
	v.split.SetSelected(common.HSCHeats)
	if got := dialogWidgets[*widget.Label](t, v); len(got) == 0 || !strings.Contains(fmt.Sprint(hscLabelTexts(got)), "Changing to Heats") ||
		!strings.Contains(fmt.Sprint(hscLabelTexts(got)), "which are kept") {
		t.Errorf("prompt = %q", hscLabelTexts(got))
	}
	test.Tap(dialogButton(t, v, common.CancelButtonText))
	if v.split.Selected != common.HSCFlights || v.settings.Split != hsc.SplitFlights || len(v.file.Placed.Races) != 3 {
		t.Errorf("after Cancel: %q, %q, %d races", v.split.Selected, v.settings.Split, len(v.file.Placed.Races))
	}

	// Rebuild: Heats saved, the hand edit gone, seeds and marks kept.
	v.split.SetSelected(common.HSCHeats)
	test.Tap(dialogButton(t, v, common.HSCRebuildConfirm))
	s := savedSettings(t, v)
	if s.Split != hsc.SplitHeats || len(v.file.Placed.Races) != 2 {
		t.Errorf("after Rebuild: %q, %d races", s.Split, len(v.file.Placed.Races))
	}
	if s.Seeds[12] != 1 || !s.Exhibition[11] {
		t.Errorf("rebuild lost seeds or marks: %v %v", s.Seeds, s.Exhibition)
	}
	if v.petite.Disabled() {
		t.Error("Petite Finals not offered with heats")
	}

	// The rebuild follows the settings again; a hand edit keeps it.
	if !v.file.Placed.Auto {
		t.Error("a rebuilt draft doesn't follow the settings")
	}
	v.applyEdit(func(*hsc.File) error { return nil }, 1, 0)

	// Petite Finals: Cancel unticks; Rebuild keeps it.
	v.petite.SetChecked(true)
	test.Tap(dialogButton(t, v, common.CancelButtonText))
	if v.petite.Checked || v.settings.PetiteFinals {
		t.Error("Cancel left Petite Finals on")
	}
	v.petite.SetChecked(true)
	test.Tap(dialogButton(t, v, common.HSCRebuildConfirm))
	if !savedSettings(t, v).PetiteFinals || !v.petite.Checked {
		t.Error("Rebuild didn't keep Petite Finals")
	}
}

// Before a build, the format changes without asking.
func TestHSCFormatChangeBeforeBuild(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCHeats)
	if v.r.window.Canvas().Overlays().Top() != nil {
		t.Error("asked before the draft was built")
	}
	if v.settings.Split != hsc.SplitHeats {
		t.Errorf("split = %q", v.settings.Split)
	}
}

func hscLabelTexts(ls []*widget.Label) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Text)
	}
	return out
}

// Move To moves a race, or its event's whole round, to a slot picked from
// the dropdown, and warns when a round would race before the one feeding it.
func TestHSCMoveTo(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x (11, 12), race 2 M-2x (21)
	v.doRelabel(1, "W-Jr-1x", "Heat 1", "")
	v.doAddRace(1, "W-Jr-1x", "Heat 2") // race 2; M-2x is race 3
	v.doAddRace(3, "W-Jr-1x", "Final")  // race 4
	v.selectLane(2, 0)
	v.moveTo(2)

	radios := dialogWidgets[*widget.RadioGroup](t, v)
	sel := dialogWidgets[*raceSelect](t, v)
	if len(radios) != 1 || len(sel) != 1 {
		t.Fatalf("radios %d, selects %d", len(radios), len(sel))
	}
	what, to := radios[0], sel[0]
	if !reflect.DeepEqual(what.Options, []string{"This race only (#2)", "All W-Jr-1x Heats - 2 races: #1, #2"}) ||
		what.Selected != what.Options[1] {
		t.Errorf("choices %q, selected %q", what.Options, what.Selected)
	}
	// The heats' own slots aren't offered; the end is. It starts where the
	// heats are now, before #3.
	if len(to.Options) != 3 || !strings.HasPrefix(to.Options[0], "Before #3") || to.Options[2] != common.HSCMoveToEnd {
		t.Errorf("slots = %q", to.Options)
	}
	if to.SelectedIndex() != 0 {
		t.Errorf("starts on slot %d, want 0 (where the heats are)", to.SelectedIndex())
	}
	// To the end: the Final would race before them.
	to.SetSelectedIndex(2)
	warned := false
	for _, l := range dialogWidgets[*widget.Label](t, v) {
		if l.Text == "W-Jr-1x Final would race before W-Jr-1x Heat 1." {
			warned = true
		}
	}
	if !warned {
		t.Errorf("no order warning: %q", hscLabelTexts(dialogWidgets[*widget.Label](t, v)))
	}
	// Before the Final instead: after M-2x, no warning.
	to.SetSelectedIndex(1)
	test.Tap(dialogButton(t, v, common.HSCApply))
	var got []string
	for _, r := range v.draft.Races {
		got = append(got, r.Class+" "+r.Flight)
	}
	if !reflect.DeepEqual(got, []string{"M-2x ", "W-Jr-1x Heat 1", "W-Jr-1x Heat 2", "W-Jr-1x Final"}) {
		t.Errorf("after the move = %q", got)
	}
	if v.draftRaceNum != 2 {
		t.Errorf("chosen race %d, want the first heat at #2", v.draftRaceNum)
	}
	if !reflect.DeepEqual(savedSettings(t, v).Breaks, []hscGap{{After: 1, Minutes: 20}}) {
		t.Errorf("the break moved: %v", savedSettings(t, v).Breaks)
	}

	// A race with no round offers only itself.
	v.selectLane(1, 0)
	v.moveTo(1)
	radios = dialogWidgets[*widget.RadioGroup](t, v)
	if got := radios[len(radios)-1].Options; len(got) != 1 {
		t.Errorf("M-2x choices = %q", got)
	}
}

func TestMoveSlotsAndPlural(t *testing.T) {
	races := []hsc.Race{{Number: 1, Class: "A"}, {Number: 2, Class: "B"}, {Number: 3, Class: "C"}}
	titles, befores := moveSlots(races, []int{2})
	if !reflect.DeepEqual(befores, []int{1, 3, 4}) || titles[2] != common.HSCMoveToEnd || !strings.HasPrefix(titles[0], "Before #1") {
		t.Errorf("slots %q %v", titles, befores)
	}
	if plural("Heat") != "Heats" || plural("Semi Final") != "Semi Finals" || plural("") != "" {
		t.Error("plural")
	}
}

// versionCount is how many versions the open draft has in its folder.
func versionCount(t *testing.T, v *hscView) int {
	t.Helper()
	drafts, err := hsc.RegattaDrafts(filepath.Dir(v.filePath), v.file.RegattaID)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range drafts {
		if d.Copy != "" {
			n++
		}
	}
	return n
}

func init() {
	dragTicker = false // tests step auto-scroll themselves
	draftFindDelay = 0 // and filter as soon as the crew search changes
	// A fixed draw for unranked boats; 5 happens to keep the test regatta's
	// boats in entry-id order (11, 12, 13; 21, 22, 23), as the tests' lane
	// layouts expect. TestHSCRedraw covers a new draw.
	newDraw = func() int64 { return 5 }
}

// laneCenter is the window position of the middle of race's lane cell in
// the running list, from the card showing it.
func laneCenter(t *testing.T, v *hscView, race, lane int) fyne.Position {
	t.Helper()
	for _, c := range v.draftCards {
		if c.raceNum == race && c.race.Visible() {
			tc := c.taps[0][lane-1]
			at := fyne.CurrentApp().Driver().AbsolutePositionForObject(tc)
			if at.IsZero() {
				continue
			}
			return at.Add(fyne.NewPos(tc.Size().Width/2, tc.Size().Height/2))
		}
	}
	t.Fatalf("race %d isn't on show", race)
	return fyne.Position{}
}

// Dragging a crew onto another race's lane moves it there; the lane under
// the pointer is outlined while dragging.
func TestHSCDragCrew(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x: 11 lane 3, 12 lane 4; race 2 M-2x: 21 lane 3
	start, onto := laneCenter(t, v, 1, 3), laneCenter(t, v, 2, 1)
	v.dragCrew(1, 3, start)
	if !v.drag.active || !v.drag.ghost.Visible() || v.drag.label.Text != "Lakeside Crew" {
		t.Fatalf("drag didn't start: %+v", v.drag)
	}
	if v.drag.target != (hsc.Spot{}) {
		t.Errorf("its own lane is a target: %v", v.drag.target)
	}
	v.dragCrew(1, 3, onto)
	if v.drag.target != (hsc.Spot{Race: 2, Lane: 1}) {
		t.Fatalf("target = %v, want race 2 lane 1", v.drag.target)
	}
	outlined := false
	for _, c := range v.draftCards {
		if c.raceNum == 2 && c.lines[0].StrokeWidth == 4 && c.lines[0].StrokeColor == uitheme.ChosenOutline() {
			outlined = true
		}
	}
	if !outlined {
		t.Error("the drop lane isn't outlined")
	}
	v.dropCrew()
	if got := savedLayout(t, v); got[1][0] != 11 || got[0][2] != 0 {
		t.Errorf("after the drop: %v", got)
	}
	if v.drag.active || v.drag.ghost.Visible() || v.draftRaceNum != 2 || v.draftLane != 1 {
		t.Errorf("after the drop: active %v, chosen %d/%d", v.drag.active, v.draftRaceNum, v.draftLane)
	}

	// Onto a crew: they swap.
	v.dragCrew(1, 4, laneCenter(t, v, 1, 4))
	v.dragCrew(1, 4, laneCenter(t, v, 2, 3))
	v.dropCrew()
	if got := savedLayout(t, v); got[0][3] != 21 || got[1][2] != 12 {
		t.Errorf("after the swap: %v", got)
	}
}

// Let go anywhere but a lane, and nothing moves; an empty lane doesn't
// start a drag.
func TestHSCDragCrewCancelled(t *testing.T) {
	_, v := draftEditWindow(t)
	before := savedLayout(t, v)
	v.dragCrew(1, 3, laneCenter(t, v, 1, 3))
	v.dragCrew(1, 3, fyne.NewPos(5, 5)) // the window's corner, off the list
	if v.drag.target != (hsc.Spot{}) {
		t.Errorf("target off the list = %v", v.drag.target)
	}
	v.dropCrew()
	if !reflect.DeepEqual(savedLayout(t, v), before) || v.drag.active {
		t.Error("a drop off the lanes moved something")
	}
	v.dragCrew(1, 1, laneCenter(t, v, 1, 1)) // empty
	if v.drag.active {
		t.Error("an empty lane started a drag")
	}
}

// A race already in full view stays put when it is chosen again (after an
// edit such as Relabel); one out of view is scrolled to.
func TestHSCScrollToRaceKeepsVisibleRace(t *testing.T) {
	_, v := draftEditWindow(t)
	for range 20 {
		v.doAddRace(2, "M-2x", "Extra")
	}
	v.draftRunning.ScrollToOffset(0)
	view := v.draftRunning.Size().Height
	low := -1 // the lowest race wholly in view
	for i := range v.draftRows {
		if at, h, _ := v.rowSpan(i); v.draftRows[i].bar == nil && at+h <= view {
			low = i
		}
	}
	if low < 1 {
		t.Fatalf("no race low in the view (view %v)", view)
	}
	n := v.draftRows[low].race.Number
	v.scrollToRace(n)
	if off := v.draftRunning.GetScrollOffset(); off != 0 {
		t.Errorf("race #%d was in view but the list scrolled to %v", n, off)
	}
	if v.draftRaceNum != n {
		t.Errorf("chosen race = %d, want %d", v.draftRaceNum, n)
	}
	last := v.draftRows[len(v.draftRows)-1].race.Number
	v.scrollToRace(last)
	if v.draftRunning.GetScrollOffset() == 0 {
		t.Errorf("race #%d was out of view and the list didn't scroll", last)
	}
}

// Near the list's edges a drag scrolls it, faster nearer the edge.
func TestHSCDragAutoScroll(t *testing.T) {
	if s := scrollStep(10, 0, 500); s >= 0 {
		t.Errorf("near the top: %v", s)
	}
	if s := scrollStep(490, 0, 500); s <= 0 {
		t.Errorf("near the bottom: %v", s)
	}
	if s := scrollStep(250, 0, 500); s != 0 {
		t.Errorf("in the middle: %v", s)
	}
	if a, b := scrollStep(499, 0, 500), scrollStep(460, 0, 500); a <= b {
		t.Errorf("not faster nearer the edge: %v vs %v", a, b)
	}

	_, v := draftEditWindow(t)
	for range 20 {
		v.doAddRace(2, "M-2x", "Extra")
	}
	v.scrollToRace(1)
	v.draftRunning.ScrollToOffset(0)
	v.dragCrew(1, 3, laneCenter(t, v, 1, 3))
	listAt := fyne.CurrentApp().Driver().AbsolutePositionForObject(v.draftRunning)
	v.drag.pointer = listAt.Add(fyne.NewPos(100, v.draftRunning.Size().Height-2))
	for range 10 {
		v.autoScrollStep()
	}
	if v.draftRunning.GetScrollOffset() <= 0 {
		t.Error("the list didn't scroll down near its bottom edge")
	}
	v.dropCrew()
}

// Esc cancels a drag: nothing moves, letting go afterwards does nothing,
// and the window's own key handler is back.
func TestHSCDragCrewEsc(t *testing.T) {
	_, v := draftEditWindow(t)
	c := v.r.window.Canvas()
	other := 0
	c.SetOnTypedKey(func(*fyne.KeyEvent) { other++ })
	before := savedLayout(t, v)
	v.dragCrew(1, 3, laneCenter(t, v, 1, 3))
	v.dragCrew(1, 3, laneCenter(t, v, 2, 1))
	c.OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyA}) // other keys pass through
	if other != 1 {
		t.Errorf("a key during the drag didn't reach the window's handler")
	}
	c.OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if v.drag.active || v.drag.ghost.Visible() {
		t.Error("Esc didn't cancel the drag")
	}
	v.dropCrew() // letting go after Esc
	if !reflect.DeepEqual(savedLayout(t, v), before) {
		t.Error("a cancelled drag moved a crew")
	}
	c.OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if other != 2 {
		t.Error("the window's key handler wasn't put back")
	}
}

// The edit bar's tags name what is chosen; the race row ends with the
// advance rule; each row offers only the edits that fit: a crew's lane its
// moves and marks, an empty lane Place and Set Placeholder; with no crew
// chosen the crew row is a hint.
func TestHSCEditBarRows(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x: lanes 3, 4; race 2 M-2x: lane 3
	e := v.edit
	v.draftRaceNum, v.draftLane = 0, 0
	v.refreshEditBar()
	if e.raceTag.Text != "RACE" || e.raceNote.Text != common.HSCEditPickRace || e.raceButtons.Visible() {
		t.Errorf("nothing chosen: %q %q, buttons shown %v", e.raceTag.Text, e.raceNote.Text, e.raceButtons.Visible())
	}
	v.doRelabel(1, "W-Jr-1x", "Heat 1", "Top 2 to Final")
	v.selectLane(1, 0)
	if e.raceTag.Text != "RACE #1" || e.raceNote.Text != "Top 2 to Final" || !e.raceButtons.Visible() {
		t.Errorf("race chosen: %q %q", e.raceTag.Text, e.raceNote.Text)
	}
	if e.crewTag.Text != "CREW" || e.crewNote.Text != common.HSCEditPickCrew || e.lane[0].Visible() || e.exh.Visible() || e.place.Visible() {
		t.Errorf("no crew: %q %q", e.crewTag.Text, e.crewNote.Text)
	}
	v.selectLane(1, 3)
	if e.crewTag.Text != "CREW Lane 3" || !e.lane[0].Visible() || !e.lane[1].Visible() || !e.exh.Visible() || !e.scr.Visible() || e.place.Visible() || e.placeholder.Visible() {
		t.Errorf("crew chosen: %q", e.crewTag.Text)
	}
	v.selectLane(2, 1)
	if e.crewTag.Text != "CREW Lane 1 (empty)" || e.lane[0].Visible() || e.exh.Visible() || !e.place.Visible() || !e.placeholder.Visible() {
		t.Errorf("empty lane: %q", e.crewTag.Text)
	}
}

// cardAt is the window position of a point in the card showing race (or,
// with race 0, the break strip after bar), frac of the way down it.
func cardAt(t *testing.T, v *hscView, race, bar int, frac float32) fyne.Position {
	t.Helper()
	dr := fyne.CurrentApp().Driver()
	for _, c := range v.draftCards {
		if (race != 0 && c.raceNum == race) || (race == 0 && c.raceNum == 0 && c.barAfter == bar) {
			at := dr.AbsolutePositionForObject(c.root)
			if at.IsZero() {
				continue
			}
			return at.Add(fyne.NewPos(c.root.Size().Width/2, c.root.Size().Height*frac))
		}
	}
	t.Fatalf("race %d / bar %d isn't on show", race, bar)
	return fyne.Position{}
}

// Dragging a race's heading into the gap between cards moves the race; its
// own place is no move.
func TestHSCDragRace(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x, break, race 2 M-2x
	v.dragRace(2, cardAt(t, v, 2, 0, 0.1))
	if !v.drag.active || !v.drag.race || v.drag.label.Text != "#2  M-2x" {
		t.Fatalf("race drag didn't start: %+v %q", v.drag.active, v.drag.label.Text)
	}
	if v.drag.before != 0 || v.drag.gap.Visible() {
		t.Errorf("its own place is a target: before %d", v.drag.before)
	}
	v.dragRace(2, cardAt(t, v, 0, 1, 0.5)) // the break strip after race 1: before race 2, no move
	if v.drag.before != 0 {
		t.Errorf("over the break: before %d, want no move", v.drag.before)
	}
	v.dragRace(2, cardAt(t, v, 1, 0, 0.2)) // the top of race 1
	if v.drag.before != 1 || !v.drag.gap.Visible() {
		t.Fatalf("over race 1's top: before %d, gap %v", v.drag.before, v.drag.gap.Visible())
	}
	v.dropCrew()
	var got []string
	for _, r := range v.draft.Races {
		got = append(got, r.Class)
	}
	if !reflect.DeepEqual(got, []string{"M-2x", "W-Jr-1x"}) || v.draftRaceNum != 1 {
		t.Errorf("after the drop: %q, chosen %d", got, v.draftRaceNum)
	}
	if v.drag.active || v.drag.gap.Visible() || v.drag.ghost.Visible() {
		t.Error("the drag didn't end")
	}
	if !reflect.DeepEqual(savedSettings(t, v).Breaks, []hscGap{{After: 1, Minutes: 20}}) {
		t.Errorf("the break moved: %v", savedSettings(t, v).Breaks)
	}
}

// With Shift held, the drag takes the event's whole round; the ghost warns
// when the drop would put a round before the one feeding it.
func TestHSCDragRaceRound(t *testing.T) {
	_, v := draftEditWindow(t)
	v.doRelabel(1, "W-Jr-1x", "Heat 1", "")
	v.doAddRace(1, "W-Jr-1x", "Heat 2")        // race 2; M-2x race 3
	v.doAddRace(3, "W-Jr-1x", "Final")         // race 4
	v.r.window.Resize(fyne.NewSize(900, 1500)) // every card on show
	v.draftRunning.ScrollToTop()
	shift := fyne.KeyModifier(0)
	dragModifiers = func() fyne.KeyModifier { return shift }
	t.Cleanup(func() { dragModifiers = func() fyne.KeyModifier { return 0 } })

	shift = fyne.KeyModifierShift
	v.dragRace(1, cardAt(t, v, 1, 0, 0.1))
	if !reflect.DeepEqual(v.drag.moving, []int{1, 2}) || v.drag.label.Text != "All W-Jr-1x Heats (2 races)" {
		t.Fatalf("Shift: moving %v, ghost %q", v.drag.moving, v.drag.label.Text)
	}
	v.dragRace(1, cardAt(t, v, 4, 0, 0.9)) // below the Final
	if v.drag.before != 5 || !strings.Contains(v.drag.warn.Text, "Final would race before") || !v.drag.warn.Visible() {
		t.Errorf("below the Final: before %d, warning %q", v.drag.before, v.drag.warn.Text)
	}
	v.dragRace(1, cardAt(t, v, 4, 0, 0.1)) // above the Final: fine
	if v.drag.before != 4 || v.drag.warn.Visible() {
		t.Errorf("above the Final: before %d, warning %q", v.drag.before, v.drag.warn.Text)
	}
	// Shift let go: just the race picked up.
	shift = 0
	v.dragRace(1, cardAt(t, v, 4, 0, 0.1))
	if !reflect.DeepEqual(v.drag.moving, []int{1}) || v.drag.label.Text != "#1  W-Jr-1x  Heat 1" {
		t.Errorf("no Shift: moving %v, ghost %q", v.drag.moving, v.drag.label.Text)
	}
	shift = fyne.KeyModifierShift
	v.dragRace(1, cardAt(t, v, 4, 0, 0.1))
	v.dropCrew()
	var got []string
	for _, r := range v.draft.Races {
		got = append(got, r.Class+" "+r.Flight)
	}
	if !reflect.DeepEqual(got, []string{"M-2x ", "W-Jr-1x Heat 1", "W-Jr-1x Heat 2", "W-Jr-1x Final"}) {
		t.Errorf("after the drop: %q", got)
	}

	// Esc cancels a race drag too.
	v.dragRace(1, cardAt(t, v, 1, 0, 0.1))
	v.dragRace(1, cardAt(t, v, 4, 0, 0.9))
	v.r.window.Canvas().OnTypedKey()(&fyne.KeyEvent{Name: fyne.KeyEscape})
	v.dropCrew()
	if v.draft.Races[0].Class != "M-2x" || v.drag.gap.Visible() {
		t.Error("Esc didn't cancel the race drag")
	}
}

func TestNoMove(t *testing.T) {
	for _, c := range []struct {
		moving []int
		before int
		want   bool
	}{
		{[]int{3}, 3, true}, {[]int{3}, 4, true}, {[]int{3}, 2, false},
		{[]int{3, 4}, 5, true}, {[]int{3, 4}, 6, false},
		{[]int{3, 5}, 3, false}, // spread out: gathering them is a move
	} {
		if got := noMove(c.moving, c.before); got != c.want {
			t.Errorf("noMove(%v, %d) = %v", c.moving, c.before, got)
		}
	}
}

// A run of the event's races, with a break strip inside it, is one box; a
// race of the event elsewhere is a box of its own.
func TestEventRunAt(t *testing.T) {
	race := func(class string) draftRow { return draftRow{race: &hsc.Race{Class: class}} }
	bar := draftRow{bar: &hsc.BreakBar{After: 1}}
	rows := []draftRow{race("A"), bar, race("A"), race("A"), race("B"), race("A"), bar, race("B")}
	want := []eventRun{
		{true, true, false}, {true, false, false}, {true, false, false}, {true, false, true},
		{}, {true, true, true}, {}, {},
	}
	for i := range rows {
		if got := eventRunAt(rows, i, "A"); got != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got, want[i])
		}
	}
	if got := eventRunAt(rows, 0, ""); got.on {
		t.Error("no event chosen, but a box")
	}
}

// The chosen event's cards show their part of the box; the others none.
func TestHSCEventBox(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x, break, race 2 M-2x
	v.selectLane(1, 0)
	v.draftRunning.Refresh()
	for _, c := range v.draftCards {
		if at := fyne.CurrentApp().Driver().AbsolutePositionForObject(c.root); at.IsZero() {
			continue
		}
		switch {
		case c.raceNum == 1:
			if !c.frame.root.Visible() || !c.frame.first || !c.frame.last {
				t.Errorf("race 1: box %v first %v last %v", c.frame.root.Visible(), c.frame.first, c.frame.last)
			}
		case c.raceNum == 2 || c.barAfter == 1:
			if c.frame.root.Visible() {
				t.Errorf("race %d / break %d boxed", c.raceNum, c.barAfter)
			}
		}
	}
}

// A reorder that puts Heat 2 before Heat 1 renumbers them; the edit bar
// says so until the next edit.
func TestHSCRenumberedNote(t *testing.T) {
	_, v := draftEditWindow(t)
	v.doRelabel(1, "W-Jr-1x", "Heat 1", "")
	v.doAddRace(1, "W-Jr-1x", "Heat 2") // race 2
	if v.edit.renumbered.Visible() {
		t.Fatal("a note before any reorder")
	}
	v.moveRace(+1)(1) // Heat 1 after Heat 2
	if v.draft.Races[0].Flight != "Heat 1" || v.draft.Races[1].Flight != "Heat 2" {
		t.Errorf("rounds = %q, %q", v.draft.Races[0].Flight, v.draft.Races[1].Flight)
	}
	want := "Renumbered W-Jr-1x: #1 is now Heat 1, #2 is now Heat 2."
	if !v.edit.renumbered.Visible() || v.edit.renumbered.Text != want {
		t.Errorf("note = %q (shown %v)", v.edit.renumbered.Text, v.edit.renumbered.Visible())
	}
	// The crews went with their race: Lakeside (lane 3) now races second.
	if v.draft.Races[1].Lanes[3].EntryID != 11 {
		t.Errorf("crews didn't follow their race: %v", v.draft.Races[1].Lanes[3])
	}
	v.doRelabel(1, "W-Jr-1x", "Heat 1", "") // the next edit clears it
	if v.edit.renumbered.Visible() {
		t.Error("the note outlived the next edit")
	}
}

func TestRenumberedText(t *testing.T) {
	got := renumberedText([]hsc.Rename{
		{Race: 3, Class: "A", To: "Heat 1"}, {Race: 9, Class: "B", To: "Semi Final 2"}, {Race: 4, Class: "A", To: "Heat 2"},
	})
	if got != "Renumbered A: #3 is now Heat 1, #4 is now Heat 2. Renumbered B: #9 is now Semi Final 2." {
		t.Errorf("text = %q", got)
	}
	if renumberedText(nil) != "" {
		t.Error("text with nothing renumbered")
	}
}

// The race picker opens on its choice, highlighted mid-list, not at the
// top; picking from the list sets the choice and closes it.
func TestRaceSelectOpensOnChoice(t *testing.T) {
	_, v := draftEditWindow(t)
	v.r.window.Resize(fyne.NewSize(1280, 700))
	var opts []string
	for i := 1; i <= 80; i++ {
		opts = append(opts, fmt.Sprintf("#%d   race %d", i, i))
	}
	changed := ""
	s := newRaceSelect(opts, func(o string) { changed = o })
	v.r.window.SetContent(container.NewVBox(s))
	s.SetSelectedIndex(59)
	if changed != opts[59] || s.button.Text != opts[59] {
		t.Fatalf("choice %q, button %q", changed, s.button.Text)
	}
	test.Tap(s.button)
	if s.popUp == nil || !s.popUp.Visible() {
		t.Fatal("list not open")
	}
	if off := s.list.GetScrollOffset(); off <= 0 {
		t.Errorf("list opened at the top (offset %v)", off)
	}
	changed = ""
	s.list.Select(61)
	if s.SelectedIndex() != 61 || changed != opts[61] || s.popUp.Visible() {
		t.Errorf("picked %d (%q), still open %v", s.SelectedIndex(), changed, s.popUp.Visible())
	}
}

// Go to # brings the race to the middle of the list, not its bottom edge;
// the first and last races sit at the ends, as far as the list scrolls.
func TestHSCGotoCentres(t *testing.T) {
	_, v := draftEditWindow(t)
	v.r.window.Resize(fyne.NewSize(1280, 1000))
	d := &hsc.Draft{}
	for n := 1; n <= 75; n++ {
		d.Races = append(d.Races, hsc.Race{Number: n, Class: fmt.Sprintf("W-%d-1x", n%9), Flight: "Heat 1"})
	}
	v.draft = d
	v.fillDraft()
	dr := fyne.CurrentApp().Driver()
	listTop := dr.AbsolutePositionForObject(v.draftRunning).Y
	view := v.draftRunning.Size().Height
	centre := func(n int) float32 {
		for _, c := range v.draftCards {
			if c.raceNum == n && c.root.Visible() {
				if at := dr.AbsolutePositionForObject(c.root); !at.IsZero() {
					return at.Y - listTop + c.root.Size().Height/2
				}
			}
		}
		t.Fatalf("race %d not drawn", n)
		return 0
	}
	v.draftGoto.OnSubmitted("40")
	if got := centre(40); got < view*0.4 || got > view*0.6 {
		t.Errorf("race 40's middle at %v of a %v list, want near the middle", got, view)
	}
	v.draftGoto.OnSubmitted("1")
	if off := v.draftRunning.GetScrollOffset(); off != 0 {
		t.Errorf("race 1: offset %v, want the top", off)
	}
	v.draftGoto.OnSubmitted("75")
	if got := centre(75); got < view*0.6 || got > view {
		t.Errorf("race 75's middle at %v of a %v list, want near the bottom", got, view)
	}
}

// Add After for another class that already races puts the race after that
// class's last race by default, with the chosen race still offered; for
// the chosen race's own class it goes after the chosen race. A Final added
// to an event with heats points at Fill From Heats.
func TestHSCAddRaceElsewhere(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x, break, race 2 M-2x
	v.doRelabel(1, "W-Jr-1x", "Heat 1", "")
	v.doAddRace(2, "W-4x", "") // race 3, another class
	v.selectLane(3, 0)
	v.addRace(3)
	place := dialogWidgets[*widget.RadioGroup](t, v)[0]
	if !reflect.DeepEqual(place.Options, []string{"After the chosen race (#3)"}) {
		t.Errorf("own class: %q", place.Options)
	}
	class, round := dialogWidgets[*widget.SelectEntry](t, v)[0], dialogWidgets[*widget.SelectEntry](t, v)[1]
	class.SetText("W-Jr-1x")
	if !reflect.DeepEqual(place.Options, []string{"After W-Jr-1x's last race (#1)", "After the chosen race (#3)"}) || place.Selected != place.Options[0] {
		t.Errorf("other class: %q, selected %q", place.Options, place.Selected)
	}
	round.SetText("Final")
	test.Tap(dialogButton(t, v, common.HSCApply))
	if v.draft.Races[1].Class != "W-Jr-1x" || v.draft.Races[1].Flight != "Final" || v.draftRaceNum != 2 {
		t.Errorf("race 2 = %+v, chosen %d", v.draft.Races[1], v.draftRaceNum)
	}
	if want := "Next: Fill From Heats... on #2 to add the 1st / Heat 2 places."; !v.edit.renumbered.Visible() || v.edit.renumbered.Text != want {
		t.Errorf("note = %q (shown %v)", v.edit.renumbered.Text, v.edit.renumbered.Visible())
	}
}

// The Entries tab's Boat column offers a letter only for a school with two
// or more boats in the event, starting at RC's; a letter other than RC's is
// saved, RC's own clears it; the draft prints it after the school.
func TestHSCBoatColumn(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	v.loaded("998", hsc.Regatta{Name: "Boats", Events: []hsc.Event{{ID: 1, Class: "W-1x", Entries: []hsc.Entry{
		{ID: 11, EventID: 1, School: "Lakeside Crew", Stroke: "A. Stone", Boat: "A"},
		{ID: 12, EventID: 1, School: "Lakeside Crew", Stroke: "B. Rivers", Boat: "B"},
		{ID: 13, EventID: 1, School: "Hillview", Stroke: "C. Marsh", Boat: "A"},
	}}}})
	var sels []*widget.Select
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.Select:
			sels = append(sels, w)
		case *fyne.Container:
			for _, c := range w.Objects {
				walk(c)
			}
		}
	}
	walk(v.seedSplit.detail.Content)
	if len(sels) != 2 || sels[0].Selected != "A" || sels[1].Selected != "B" { // Hillview's only boat has none
		t.Fatalf("boat selects = %d", len(sels))
	}
	sels[0].SetSelected("B")
	if got := savedSettings(t, v).Boats; got[11] != "B" {
		t.Errorf("saved boats = %v", got)
	}
	sels[0].SetSelected("A") // RC's letter again
	if got := savedSettings(t, v).Boats; len(got) != 0 {
		t.Errorf("RC's letter kept an override: %v", got)
	}
	sels[1].SetSelected("C")
	v.split.SetSelected(common.HSCFlights)
	v.preview()
	var schools []string
	for _, l := range v.draft.Races[0].Lanes[1:] {
		if l.School != "" {
			schools = append(schools, l.SchoolText())
		}
	}
	sort.Strings(schools)
	if !reflect.DeepEqual(schools, []string{"Hillview", "Lakeside Crew A", "Lakeside Crew C"}) {
		t.Errorf("draft schools = %q", schools)
	}
}

// A draft gets its draw when opened and keeps it; Redraw draws again -
// straight away before the draft is built, after asking once it is, since
// placing the boats again rebuilds it.
func TestHSCRedraw(t *testing.T) {
	next := int64(5)
	saved := newDraw
	newDraw = func() int64 { next++; return next }
	t.Cleanup(func() { newDraw = saved })

	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	if got := savedSettings(t, v).Draw; got != 6 {
		t.Fatalf("draw on opening = %d, want 6", got)
	}
	v.split.SetSelected(common.HSCFlights)
	v.redraw()
	if got := savedSettings(t, v).Draw; got != 7 {
		t.Errorf("unbuilt redraw = %d, want 7", got)
	}
	// A draft that follows the settings redraws without asking.
	v.redraw()
	if got := savedSettings(t, v).Draw; got != 8 || v.file.Placed == nil || !v.file.Placed.Auto {
		t.Errorf("auto redraw = %d, built %v", got, v.file.Placed != nil)
	}
	// A hand-edited one asks first.
	v.applyEdit(func(*hsc.File) error { return nil }, 1, 0)
	v.redraw()
	if got := savedSettings(t, v).Draw; got != 8 {
		t.Errorf("an edited draft redrew without asking: %d", got)
	}
	test.Tap(dialogButton(t, v, common.HSCRebuildConfirm))
	if got := savedSettings(t, v).Draw; got != 9 || v.file.Placed == nil {
		t.Errorf("after confirming: draw %d, built %v", got, v.file.Placed != nil)
	}
}

// Two boats of one school side by side: the band lists the race, and the
// card outlines both lanes in amber.
func TestHSCSideBySide(t *testing.T) {
	_, v := draftEditWindow(t) // race 1: 11 Lakeside lane 3; race 2: 21 Lakeside lane 3
	v.doMoveBoat(hsc.Spot{Race: 1, Lane: 3}, hsc.Spot{Race: 2, Lane: 4})
	v.selectLane(1, 0) // the moved crew's chosen outline would cover lane 4's
	if w := warningFor(v.draftBand.warns, common.HSCNoteSideBySide); w == nil || !reflect.DeepEqual(w.races, []int{2}) {
		t.Errorf("band = %+v", v.draftBand.warns)
	}
	o := v.draftRunning.CreateItem()
	v.draftRunning.UpdateItem(2, o) // race 1, the break, race 2
	c := v.draftCards[o]
	warn := uitheme.Color(theme.ColorNameWarning)
	for lane := 1; lane <= hsc.Lanes; lane++ {
		line := c.lines[lane-1] // the school row
		if amber := line.StrokeColor == warn; amber != (lane == 3 || lane == 4) {
			t.Errorf("lane %d amber = %v", lane, amber)
		}
	}
}

// A rower in two crews whose races start closer than the hot-dock gap:
// the band lists the pair, the race number is amber, and the edit bar
// names the other race. A shorter gap clears it; shared hulls are added
// and removed on Format & Times.
func TestHSCHotDock(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	v.loaded("997", hsc.Regatta{Name: "Docks", Events: []hsc.Event{
		{ID: 1, Class: "M-1x", Entries: []hsc.Entry{
			{ID: 11, EventID: 1, School: "Lakeside Crew", Stroke: "A. Stone", Crew: []int{7}},
			{ID: 12, EventID: 1, School: "Hillview", Stroke: "B. Rivers", Crew: []int{8}},
		}},
		{ID: 2, Class: "M-2x", Entries: []hsc.Entry{{ID: 21, EventID: 2, School: "Lakeside Crew", Stroke: "C. Marsh", Crew: []int{7, 9}}}},
	}})
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.tabs.SelectIndex(3)
	if !reflect.DeepEqual(v.draft.Notes.HotDocks, []hsc.HotDock{{First: 1, Second: 2, Minutes: 7, Entries: []int{11, 21}}}) {
		t.Fatalf("hot docks = %+v", v.draft.Notes.HotDocks)
	}
	if w := warningFor(v.draftBand.warns, common.HSCNoteHotDock); w == nil || w.count != 1 || !reflect.DeepEqual(w.races, []int{1, 2}) {
		t.Errorf("band = %+v", v.draftBand.warns)
	}
	o := v.draftRunning.CreateItem()
	v.draftRunning.UpdateItem(0, o)
	if v.draftCards[o].num.Importance != widget.WarningImportance {
		t.Error("race 1's number isn't amber")
	}
	v.selectLane(1, 0)
	// The other race by number, class and round; no advance rule beside it.
	if want := fmt.Sprintf(common.HSCHotDockWithFormat, 2, raceName(v.draft, 2), 7); v.edit.raceNote.Text != want || !v.edit.raceNote.warn {
		t.Errorf("edit bar = %q", v.edit.raceNote.Text)
	}
	// The crew that needs the hot dock - 11, not 12 in the same race - is
	// outlined red, and choosing it names the other race.
	laneOf := func(race, id int) int {
		for l := 1; l <= hsc.Lanes; l++ {
			if v.draft.Races[race-1].Lanes[l].EntryID == id {
				return l
			}
		}
		t.Fatalf("entry %d not in race %d", id, race)
		return 0
	}
	hot, other := laneOf(1, 11), laneOf(1, 12)
	v.selectLane(2, 0) // nothing chosen in race 1, so no chosen outline there
	o = v.draftRunning.CreateItem()
	v.draftRunning.UpdateItem(0, o)
	red := uitheme.Color(theme.ColorNameError)
	if lines := v.draftCards[o].lines; lines[hot-1].StrokeColor != red || lines[other-1].StrokeColor == red {
		t.Errorf("hot-dock crew in lane %d not red, or lane %d red too", hot, other)
	}
	v.selectLane(1, hot)
	if got := v.edit.crewNote.Text; got != fmt.Sprintf(common.HSCCrewHotDockFormat, 2, raceName(v.draft, 2), 7) {
		t.Errorf("crew note = %q", got)
	}
	v.selectLane(1, other)
	if v.edit.crewNote.Text != "" {
		t.Errorf("crew without a hot dock has note %q", v.edit.crewNote.Text)
	}

	v.hotDock.SetText("5")
	v.preview()
	if len(v.draft.Notes.HotDocks) != 0 || savedSettings(t, v).HotDock != 5 {
		t.Errorf("a 5-minute gap: %+v", v.draft.Notes.HotDocks)
	}

	// Shared hulls: picked, saved, listed and removed.
	v.addHull()
	pick := dialogWidgets[*raceSelect](t, v)
	pick[0].SetSelectedIndex(0) // M-1x Hillview (schools in order)
	pick[1].SetSelectedIndex(2) // M-2x Lakeside
	test.Tap(dialogButton(t, v, common.HSCApply))
	if got := savedSettings(t, v).Hulls; !reflect.DeepEqual(got, []hsc.HullPair{{A: 12, B: 21}}) {
		t.Fatalf("hulls = %+v", got)
	}
	v.doAddHull(21, 12) // the same pair again
	if len(v.settings.Hulls) != 1 {
		t.Errorf("a pair added twice: %+v", v.settings.Hulls)
	}
	row := v.hullList.Objects[0].(*fyne.Container)
	test.Tap(row.Objects[1].(*widget.Button))
	if got := savedSettings(t, v).Hulls; len(got) != 0 {
		t.Errorf("after Remove: %+v", got)
	}
}

// A draft built from the settings follows them: a ranking change places the
// boats again at once, and the bar says when; after a hand edit it doesn't.
func TestHSCAutoBuildFollowsRankings(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	if v.file.Placed != nil {
		t.Fatal("built before flights or heats was chosen")
	}
	v.split.SetSelected(common.HSCHeats)
	if v.file.Placed == nil || !v.file.Placed.Auto {
		t.Fatal("not built once heats was chosen")
	}
	lane3 := func() int { return v.file.Placed.Races[0].Lanes[3].EntryID }
	v.settings.Seeds = map[int]int{11: 1}
	v.save()
	if lane3() != 11 {
		t.Errorf("lane 3 = %d, want the top-ranked 11", lane3())
	}
	v.settings.Seeds = map[int]int{12: 1}
	v.save()
	if lane3() != 12 || v.rebuilt.at.IsZero() || v.rebuilt.same || !strings.Contains(v.barState.Text, "rebuilt") {
		t.Errorf("after re-ranking: lane 3 = %d, bar %q", lane3(), v.barState.Text)
	}
	if !savedLayoutHas(t, v, 12) {
		t.Error("the rebuild wasn't saved")
	}

	v.applyEdit(func(*hsc.File) error { return nil }, 1, 0)
	v.settings.Seeds = map[int]int{11: 1}
	v.save()
	if lane3() != 12 {
		t.Error("a hand-edited draft moved boats on a ranking change")
	}
}

// savedLayoutHas reports whether the saved draft's race 1 has entry id in
// lane 3.
func savedLayoutHas(t *testing.T, v *hscView, id int) bool {
	t.Helper()
	return savedLayout(t, v)[0][2] == id
}

// closeDialogs takes every dialog off the window.
func closeDialogs(v *hscView) {
	o := v.r.window.Canvas().Overlays()
	for o.Top() != nil {
		o.Remove(o.Top())
	}
}

// versionPath is the file of the open draft's version name.
func versionPath(v *hscView, name string) string {
	return filepath.Join(filepath.Dir(v.filePath), hsc.CopyFileName(v.file.Regatta.Name, name))
}

// Save writes changes back to the open version; Save As saves under a new
// name and opens it; the bar says which version is open and whether it has
// unsaved changes.
func TestHSCSaveAndSaveAs(t *testing.T) {
	_, v := draftEditWindow(t)
	if v.barFile.Text != common.HSCUntitled || !strings.Contains(v.barState.Text, common.HSCBarNotSaved) || v.saveButton.Disabled() {
		t.Fatalf("new draft bar = %q %q", v.barFile.Text, v.barState.Text)
	}
	v.saveAs("One", nil)
	if v.file.Open != "One" || v.barFile.Text != "One" || !strings.HasPrefix(v.barState.Text, common.HSCBarSaved) || !v.saveButton.Disabled() {
		t.Fatalf("after Save As: open %q, bar %q %q", v.file.Open, v.barFile.Text, v.barState.Text)
	}
	draft := v.filePath

	// A change: unsaved until Save, which writes it to One.
	v.doMoveBoat(hsc.Spot{Race: 1, Lane: 3}, hsc.Spot{Race: 1, Lane: 6})
	if !strings.HasPrefix(v.barState.Text, common.HSCBarUnsaved) || v.saveButton.Disabled() {
		t.Errorf("after a change: bar %q", v.barState.Text)
	}
	if one, _ := hsc.LoadFile(versionPath(v, "One")); one.Placed.Races[0].Lanes[6].EntryID != 0 {
		t.Error("a change reached the version before Save")
	}
	v.saveDraft()
	if one, _ := hsc.LoadFile(versionPath(v, "One")); one.Placed.Races[0].Lanes[6].EntryID == 0 {
		t.Error("Save didn't write the change to the open version")
	}
	if !strings.HasPrefix(v.barState.Text, common.HSCBarSaved) || v.filePath != draft {
		t.Errorf("after Save: bar %q, file %s", v.barState.Text, v.filePath)
	}

	// Save As Two, then a change saved to Two leaves One alone.
	v.saveAs("Two", nil)
	v.doMoveBoat(hsc.Spot{Race: 2, Lane: 3}, hsc.Spot{Race: 2, Lane: 5})
	v.saveDraft()
	one, _ := hsc.LoadFile(versionPath(v, "One"))
	two, _ := hsc.LoadFile(versionPath(v, "Two"))
	if one.Placed.Races[1].Lanes[5].EntryID != 0 || two.Placed.Races[1].Lanes[5].EntryID == 0 {
		t.Error("Save wrote to the wrong version")
	}
	// Save As over another version asks first.
	v.saveAs("One", nil)
	test.Tap(dialogButton(t, v, "Yes"))
	if one, _ := hsc.LoadFile(versionPath(v, "One")); one.Placed.Races[1].Lanes[5].EntryID == 0 || v.file.Open != "One" {
		t.Error("Save As didn't replace One after asking")
	}
}

// Opening a version with unsaved changes asks: Don't Save drops them - the
// way to undo a Start Over - and Save writes them first. With no changes it
// just opens. The export history stays the draft's.
func TestHSCOpenVersionAsksToSave(t *testing.T) {
	_, v := draftEditWindow(t)
	id := v.file.Placed.Races[0].Lanes[3].EntryID
	v.doMoveBoat(hsc.Spot{Race: 1, Lane: 3}, hsc.Spot{Race: 1, Lane: 6})
	v.saveAs("One", nil)
	v.export()

	// New: an untitled draft from the settings, One left as saved; then
	// back to One - the new draft isn't saved, so it asks: Don't Save.
	v.startNew()
	test.Tap(dialogButton(t, v, common.HSCNewConfirm))
	if v.draft.Races[0].Lanes[6].EntryID == id || v.file.Open != "" || v.barFile.Text != common.HSCUntitled {
		t.Fatalf("New: moved crew kept %v, open %q", v.draft.Races[0].Lanes[6].EntryID == id, v.file.Open)
	}
	if !v.file.Placed.Auto {
		t.Error("a new draft doesn't follow the settings")
	}
	v.askSave(func() { v.openVersion(versionPath(v, "One")) })
	test.Tap(dialogButton(t, v, common.HSCDontSaveButton))
	if v.draft.Races[0].Lanes[6].EntryID != id || !strings.HasPrefix(v.barState.Text, common.HSCBarSaved) {
		t.Errorf("Don't Save didn't bring One back: bar %q", v.barState.Text)
	}
	if len(v.file.Exports) != 1 {
		t.Errorf("exports = %d, want the draft's 1", len(v.file.Exports))
	}
	if one, _ := hsc.LoadFile(versionPath(v, "One")); one.Placed.Races[0].Lanes[6].EntryID != id {
		t.Error("New reached the version")
	}

	// No changes: opens without asking.
	v.saveAs("Two", nil)
	v.askSave(func() { v.openVersion(versionPath(v, "One")) })
	if v.file.Open != "One" {
		t.Errorf("open = %q, want One without asking", v.file.Open)
	}

	// A change, then Save: written to One, then Two opens.
	v.doMoveBoat(hsc.Spot{Race: 2, Lane: 3}, hsc.Spot{Race: 2, Lane: 5})
	v.askSave(func() { v.openVersion(versionPath(v, "Two")) })
	test.Tap(dialogButton(t, v, common.HSCSaveButton))
	if one, _ := hsc.LoadFile(versionPath(v, "One")); one.Placed.Races[1].Lanes[5].EntryID == 0 || v.file.Open != "Two" {
		t.Errorf("Save then open: One saved %v, open %q", one.Placed.Races[1].Lanes[5].EntryID != 0, v.file.Open)
	}
}

// A version file from Browse opens in its regatta's draft. Deleting the open
// version leaves the draft untitled.
func TestHSCOpenVersionFileAndDelete(t *testing.T) {
	_, v := draftEditWindow(t)
	draft := v.filePath
	v.saveAs("Two", nil)
	v.saveAs("Three", nil)
	f, err := hsc.LoadFile(versionPath(v, "Two"))
	if err != nil {
		t.Fatal(err)
	}
	v.openFile(f, versionPath(v, "Two"))
	if v.filePath != draft || v.file.Copy != "" || v.file.Open != "Two" {
		t.Errorf("opened %s (copy %q, open %q), want Two in the draft", v.filePath, v.file.Copy, v.file.Open)
	}
	v.confirmDeleteVersion(versionPath(v, "Two"), "Two")
	test.Tap(dialogButton(t, v, "Yes"))
	if _, err := os.Stat(versionPath(v, "Two")); err == nil {
		t.Error("the version wasn't deleted")
	}
	if v.file.Open != "" || v.barFile.Text != common.HSCUntitled {
		t.Errorf("after deleting the open version: open %q, bar %q", v.file.Open, v.barFile.Text)
	}
	if n := versionCount(t, v); n != 1 {
		t.Errorf("versions = %d, want Three", n)
	}
}

// New with unsaved changes asks Save / Don't Save / Cancel first; Cancel
// leaves the draft as it was.
func TestHSCNewAsksAboutChanges(t *testing.T) {
	_, v := draftEditWindow(t)
	v.saveAs("One", nil)
	v.doMoveBoat(hsc.Spot{Race: 1, Lane: 3}, hsc.Spot{Race: 1, Lane: 6})
	moved := v.file.Placed.Races[0].Lanes[6].EntryID
	v.startNew()
	test.Tap(dialogButton(t, v, common.HSCNewConfirm))
	test.Tap(dialogButton(t, v, common.CancelButtonText))
	if v.file.Open != "One" || v.file.Placed.Races[0].Lanes[6].EntryID != moved {
		t.Fatal("Cancel changed the draft")
	}
	v.startNew()
	test.Tap(dialogButton(t, v, common.HSCNewConfirm))
	test.Tap(dialogButton(t, v, common.HSCSaveButton))
	if one, _ := hsc.LoadFile(versionPath(v, "One")); one.Placed.Races[0].Lanes[6].EntryID != moved {
		t.Error("Save didn't write the change to One before New")
	}
	if v.file.Open != "" || v.file.Placed.Races[0].Lanes[6].EntryID == moved {
		t.Errorf("after New: open %q", v.file.Open)
	}
}

// The Entries tab keeps its instructions behind ?, showing a note only once
// a ranking change no longer moves boats; School and Stroke are as wide as
// the longest name plus a margin, the controls straight after.
func TestHSCEntriesLayout(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCHeats)
	if !v.seedNote.Hidden {
		t.Error("the kept-draft note shows on a draft that follows the settings")
	}
	school, stroke := v.entryColumnWidths()
	longest := fyne.MeasureText("Lakeside Crew", theme.TextSize(), fyne.TextStyle{}).Width
	if school < longest+entryColumnMargin || school > longest+entryColumnMargin+2*theme.InnerPadding()+1 || stroke > entryColumnMax {
		t.Errorf("columns = %v, %v; longest school %v", school, stroke, longest)
	}
	v.tabs.SelectIndex(1)
	v.seedSplit.list.Select(0)
	ctl := v.entryControls(12)
	if x := fyne.CurrentApp().Driver().AbsolutePositionForObject(ctl).X; x > school+stroke+200 {
		t.Errorf("controls start at x %v, want close after the names (%v)", x, school+stroke)
	}
	v.showEntriesHelp()
	if len(dialogWidgets[*widget.Label](t, v)) == 0 {
		t.Error("no Entries help")
	}
}

// Up and Down in the Entries event list choose the event above or below,
// not just highlight it; a pointer hovering an event doesn't choose it.
func TestHSCEntriesListKeys(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.tabs.SelectIndex(1)
	list := v.seedSplit.list
	list.Select(0)
	first := v.seedEvent
	r.window.Canvas().Focus(list)
	list.TypedKey(&fyne.KeyEvent{Name: fyne.KeyDown})
	if v.seedEvent == first {
		t.Fatal("Down didn't choose the next event")
	}
	list.TypedKey(&fyne.KeyEvent{Name: fyne.KeyUp})
	if v.seedEvent != first {
		t.Error("Up didn't choose the event above")
	}
	list.OnHighlighted(1) // as a hover does
	if v.seedEvent != first {
		t.Error("hovering an event chose it")
	}
	// Chosen another way, the keys carry on from there.
	list.Select(1)
	list.TypedKey(&fyne.KeyEvent{Name: fyne.KeyUp})
	if v.seedEvent != first {
		t.Error("Up after choosing by click didn't go to the event above")
	}
}

// Tab moves through the Format & Times fields in reading order, and through
// the RegattaCentral tab's.
func TestHSCFormatTabOrder(t *testing.T) {
	r, v := draftEditWindow(t)
	c := r.window.Canvas()
	v.tabs.SelectIndex(2)
	c.Focus(v.firstStart)
	c.FocusNext()
	if c.Focused() != v.center {
		t.Errorf("Tab from First race went to %T, want Center", c.Focused())
	}
	c.FocusNext()
	if c.Focused() != v.breaks.list[0].after {
		t.Errorf("Tab from Center went to %T, want the first break", c.Focused())
	}
	v.tabs.SelectIndex(0)
	c.Focus(v.regattaID)
	c.FocusNext()
	if c.Focused() != v.downloadButton {
		t.Errorf("Tab from Regatta ID went to %T, want Download", c.Focused())
	}
}

// A warning chip filters the race list to its races; again shows them all.
func TestHSCWarningChipFilters(t *testing.T) {
	_, v := draftEditWindow(t) // race 1 W-Jr-1x, race 2 M-2x (one boat)
	w := warningFor(v.draftBand.warns, common.HSCNoteSingleBoat)
	if w == nil || !reflect.DeepEqual(w.races, []int{2}) {
		t.Fatalf("one-boat warning = %+v", w)
	}
	v.toggleWarningFilter(*w)
	var shown []int
	for _, row := range v.draftRows {
		if row.race != nil {
			shown = append(shown, row.race.Number)
		}
	}
	if !reflect.DeepEqual(shown, []int{2}) {
		t.Errorf("filtered races = %v, want [2]", shown)
	}
	v.toggleWarningFilter(*w)
	if v.filter.only != nil || len(v.draftRows) < 2 {
		t.Errorf("second click didn't show every race: %d rows", len(v.draftRows))
	}
	// On again: Go to a race it hides clears it, as it does the others.
	v.toggleWarningFilter(*w)
	v.gotoRace("1")
	if v.filter.only != nil {
		t.Error("Go to # a hidden race left the warning filter on")
	}
}

// On the Entries tab, an event with no crew racing - none entered, or all
// scratched - is greyed in the event list.
func TestHSCEntriesGreyEmptyEvents(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	v.loaded("996", hsc.Regatta{Name: "Grey", Events: []hsc.Event{
		{ID: 1, Class: "M-1x", Entries: []hsc.Entry{{ID: 11, EventID: 1, School: "Lakeside Crew", Stroke: "A. Stone"}}},
		{ID: 2, Class: "W-8+"},
		{ID: 3, Class: "M-2x", Entries: []hsc.Entry{{ID: 31, EventID: 3, School: "Hillview", Stroke: "B. Rivers", Scratched: true}}},
	}})
	v.tabs.SelectIndex(1)
	list := v.seedSplit.list
	for i, want := range []widget.Importance{widget.MediumImportance, widget.LowImportance, widget.LowImportance} {
		o := list.CreateItem()
		list.UpdateItem(i, o)
		name := o.(*fyne.Container).Objects[0].(*widget.Label)
		if name.Importance != want {
			t.Errorf("event %q importance = %v, want %v", name.Text, name.Importance, want)
		}
	}
}

// raceName is a race's class and round, for naming the other race of a hot
// dock.
func TestRaceName(t *testing.T) {
	d := &hsc.Draft{Races: []hsc.Race{{Number: 1, Class: "M-2x", Flight: "Heat 1"}, {Number: 2, Class: "W-1x"}}}
	for n, want := range map[int]string{1: "M-2x Heat 1", 2: "W-1x", 3: ""} {
		if got := raceName(d, n); got != want {
			t.Errorf("race %d = %q, want %q", n, got, want)
		}
	}
	if got := fmt.Sprintf(common.HSCHotDockWithFormat, 22, raceName(d, 1), 20); got != "Hot dock with #22 M-2x Heat 1, 20 min apart" {
		t.Errorf("note = %q", got)
	}
}

// A final starting less than the recovery time after its heats: the band's
// Recovery chip holds the three races, and the final's race note names the
// heat and the minutes; a shorter recovery clears it.
func TestHSCRecoveryWarning(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	ev := hsc.Event{ID: 1, Class: "W-1x"}
	for i := 1; i <= 8; i++ {
		ev.Entries = append(ev.Entries, hsc.Entry{ID: 100 + i, EventID: 1, School: fmt.Sprintf("School %d", i), Stroke: "A. Rower"})
	}
	v.loaded("995", hsc.Regatta{Name: "Recover", Events: []hsc.Event{ev}})
	v.split.SetSelected(common.HSCHeats)
	v.firstStart.SetText("08:00")
	v.tabs.SelectIndex(3)
	v.preview()
	w := warningFor(v.draftBand.warns, common.HSCNoteRecovery)
	if w == nil || w.count != 2 || !reflect.DeepEqual(w.races, []int{1, 2, 3}) {
		t.Fatalf("recovery warning = %+v", w)
	}
	v.selectLane(3, 0)
	want := fmt.Sprintf(common.HSCRecoveryBeforeFormat, 1, "W-1x Heat 1", 14, hsc.DefaultRecovery)
	if !strings.Contains(v.edit.raceNote.Text, want) || !v.edit.raceNote.warn {
		t.Errorf("race note = %q, want it to hold %q", v.edit.raceNote.Text, want)
	}
	v.settings.Recovery = 5
	v.save()
	v.preview()
	if warningFor(v.draftBand.warns, common.HSCNoteRecovery) != nil {
		t.Errorf("a 5-minute recovery still warns: %+v", v.draftBand.warns)
	}
}

// Race order on Format & Times: a draft that follows the settings is laid
// out again at once; a hand-edited one asks, Cancel putting the choice
// back. The recovery time is saved, blank using the default.
func TestHSCLayoutControls(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	v.loaded("994", hsc.Regatta{Name: "Order", Events: []hsc.Event{
		{ID: 1, Class: "W-8+", Entries: []hsc.Entry{{ID: 11, EventID: 1, School: "A", Stroke: "A. A"}}},
		{ID: 2, Class: "M-1x", Entries: []hsc.Entry{{ID: 21, EventID: 2, School: "B", Stroke: "B. B"}}},
	}})
	v.split.SetSelected(common.HSCFlights)
	if v.layout.Selected != common.HSCLayoutRC || v.file.Placed.Races[0].Class != "W-8+" {
		t.Fatalf("default = %q, first race %q", v.layout.Selected, v.file.Placed.Races[0].Class)
	}
	v.layout.SetSelected(common.HSCLayoutSmall)
	if s := savedSettings(t, v); s.Layout != hsc.LayoutSmallFirst || v.file.Placed.Races[0].Class != "M-1x" {
		t.Errorf("small first: saved %q, first race %q", s.Layout, v.file.Placed.Races[0].Class)
	}

	// Hand-edited: asks; Cancel puts it back, the order unchanged.
	v.applyEdit(func(*hsc.File) error { return nil }, 1, 0)
	v.layout.SetSelected(common.HSCLayoutRC)
	test.Tap(dialogButton(t, v, common.CancelButtonText))
	if v.layout.Selected != common.HSCLayoutSmall || v.settings.Layout != hsc.LayoutSmallFirst || v.file.Placed.Races[0].Class != "M-1x" {
		t.Errorf("after Cancel: %q, %q, first race %q", v.layout.Selected, v.settings.Layout, v.file.Placed.Races[0].Class)
	}
	v.layout.SetSelected(common.HSCLayoutRC)
	test.Tap(dialogButton(t, v, common.HSCRebuildConfirm))
	if v.settings.Layout != hsc.LayoutRC || v.file.Placed.Races[0].Class != "W-8+" {
		t.Errorf("after Rebuild: %q, first race %q", v.settings.Layout, v.file.Placed.Races[0].Class)
	}

	v.recovery.SetText("45")
	if s := savedSettings(t, v); s.Recovery != 45 || s.RecoveryMinutes() != 45 {
		t.Errorf("recovery = %d", s.Recovery)
	}
	v.recovery.SetText("")
	if s := savedSettings(t, v); s.Recovery != 0 || s.RecoveryMinutes() != hsc.DefaultRecovery {
		t.Errorf("blank recovery = %d", s.Recovery)
	}
	// Opening the draft again shows what was saved.
	v.layout.SetSelected(common.HSCLayoutLongest)
	v.recovery.SetText("50")
	w := restartHSC(t, r)
	if w.layout.Selected != common.HSCLayoutLongest || w.recovery.Text != "50" {
		t.Errorf("reopened: %q, %q", w.layout.Selected, w.recovery.Text)
	}
}

// markRebuild notes every rebuild, saying when the races came out the same;
// a first build isn't one.
func TestMarkRebuild(t *testing.T) {
	now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local)
	a := &hsc.Placement{Races: []hsc.Race{{Number: 1, Class: "W-1x"}}}
	b := &hsc.Placement{Races: []hsc.Race{{Number: 1, Class: "M-1x"}}}
	if m := markRebuild(nil, a, now); !m.at.IsZero() {
		t.Error("a first build marked as a rebuild")
	}
	if m := markRebuild(a, b, now); !m.at.Equal(now) || m.same {
		t.Errorf("changed = %+v", m)
	}
	if m := markRebuild(a, &hsc.Placement{Races: a.Races}, now); !m.same {
		t.Errorf("same = %+v", m)
	}
}

// The Format & Times help gives Race order its own section, closed by a
// note on the rules every order keeps - not another item.
func TestHSCFormatHelpRaceOrder(t *testing.T) {
	var order *common.HSCHelpSection
	for i := range common.HSCFormatHelp {
		if common.HSCFormatHelp[i].Title == common.HSCLayoutLabel {
			order = &common.HSCFormatHelp[i]
		}
	}
	if order == nil || len(order.Items) != 4 || order.Note == "" {
		t.Fatalf("Race order section = %+v", order)
	}
	for _, it := range order.Items {
		if !slices.Contains([]string{common.HSCLayoutRC, common.HSCLayoutSmall, common.HSCLayoutLongest, common.HSCLayoutHeats}, it.Name) {
			t.Errorf("item %q isn't a race order", it.Name)
		}
	}
	_, v := draftEditWindow(t)
	v.showFormatHelp()
	found := false
	for _, l := range dialogWidgets[*widget.Label](t, v) {
		found = found || l.Text == order.Note
	}
	if !found {
		t.Error("the help doesn't show the Race order note")
	}
}

// Add Write-in on the Entries tab: the write-in is listed under its event,
// tagged, placed in the draft that follows the settings, counted on the
// band and chipped; Edit and Delete follow it.
func TestHSCWriteInScreens(t *testing.T) {
	_, v := draftEditWindow(t) // event W-Jr-1x first
	v.tabs.SelectIndex(1)
	v.seedSplit.list.Select(0)
	evID := v.regatta.Events[v.seedEvent].ID
	var add *widget.Button
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.Button:
			if w.Text == common.HSCAddWriteIn {
				add = w
			}
		case *fyne.Container:
			for _, x := range w.Objects {
				walk(x)
			}
		}
	}
	walk(v.seedSplit.detail.Content)
	if add == nil {
		t.Fatal("no Add Write-in... under the event's crews")
	}
	test.Tap(add)
	schoolField := dialogWidgets[*widget.SelectEntry](t, v)
	entries := dialogWidgets[*widget.Entry](t, v)
	if len(schoolField) != 1 || len(entries) != 1 {
		t.Fatalf("dialog fields: %d school, %d entries", len(schoolField), len(entries))
	}
	schoolField[0].SetText("Ridgeway")
	entries[0].SetText("K. Lake")
	test.Tap(dialogButton(t, v, common.HSCApply))
	if len(v.settings.WriteIns) != 1 || v.settings.WriteIns[0].EventID != evID || v.settings.WriteIns[0].School != "Ridgeway" {
		t.Fatalf("write-ins = %+v", v.settings.WriteIns)
	}
	id := v.settings.WriteIns[0].ID
	if s := savedSettings(t, v); len(s.WriteIns) != 1 {
		t.Error("the write-in wasn't saved")
	}
	if !strings.Contains(detailText(v.seedSplit), "Ridgeway | K. Lake") || !strings.Contains(detailText(v.seedSplit), common.HSCWriteInTag) {
		t.Errorf("Entries pane = %q", detailText(v.seedSplit))
	}
	// The draft follows the settings: rebuilt with the write-in placed.
	v.tabs.SelectIndex(3)
	placed := false
	for _, r := range v.draft.Races {
		for _, l := range r.Lanes[1:] {
			placed = placed || l.EntryID == id
		}
	}
	if !placed {
		t.Error("the write-in isn't placed")
	}
	if !strings.Contains(v.draftBand.facts, common.HSCFactOneWriteIn) || warningFor(v.draftBand.warns, common.HSCNoteWriteIns) == nil {
		t.Errorf("band = %q %+v", v.draftBand.facts, v.draftBand.warns)
	}

	// Edit, then Delete.
	v.writeInDialog(evID, id)
	entries = dialogWidgets[*widget.Entry](t, v)
	entries[0].SetText("M. Shore")
	test.Tap(dialogButton(t, v, common.HSCApply))
	if v.settings.WriteIns[0].Stroke != "M. Shore" {
		t.Errorf("edited = %+v", v.settings.WriteIns[0])
	}
	v.confirmDeleteWriteIn(id)
	test.Tap(dialogButton(t, v, "Yes"))
	if len(v.settings.WriteIns) != 0 || strings.Contains(detailText(v.seedSplit), common.HSCWriteInTag) {
		t.Errorf("after delete: %+v", v.settings.WriteIns)
	}
}

// A write-in on a hand-edited draft goes to Unplaced; one RegattaCentral
// seems to have too is chipped.
func TestHSCWriteInKeptAndInRC(t *testing.T) {
	_, v := draftEditWindow(t)
	v.applyEdit(func(*hsc.File) error { return nil }, 1, 0) // hand-edited
	evID := v.regatta.Events[0].ID
	school := v.regatta.Events[0].Entries[0].School // RC already has this school in the event
	v.changeWriteIns(func(f *hsc.File) error {
		_, err := f.AddWriteIn(evID, school, "Z. Zed", "", nil)
		return err
	})
	if len(v.draft.Unplaced) != 1 || !hsc.IsWriteIn(v.draft.Unplaced[0].EntryID) {
		t.Errorf("unplaced = %+v", v.draft.Unplaced)
	}
	if w := warningFor(v.draftBand.warns, common.HSCNoteWriteInInRC); w == nil || len(w.items) != 1 {
		t.Errorf("in-RC warning = %+v", v.draftBand.warns)
	}
}

// Deleting a write-in whose lane is chosen on the Draft tab leaves no lane
// chosen, and the next write-in gets a new id.
func TestHSCDeleteChosenWriteIn(t *testing.T) {
	_, v := draftEditWindow(t)
	ev := v.regatta.Events[0].ID
	v.changeWriteIns(func(f *hsc.File) error { _, err := f.AddWriteIn(ev, "First", "K. Lake", "", nil); return err })
	id := v.settings.WriteIns[0].ID
	for _, r := range v.draft.Races {
		for l := 1; l <= hsc.Lanes; l++ {
			if r.Lanes[l].EntryID == id {
				v.selectLane(r.Number, l)
			}
		}
	}
	if v.draftLane == 0 {
		t.Fatal("the write-in isn't placed")
	}
	v.confirmDeleteWriteIn(id)
	test.Tap(dialogButton(t, v, "Yes"))
	if v.draftLane != 0 {
		t.Errorf("lane %d still chosen after the write-in went", v.draftLane)
	}
	v.changeWriteIns(func(f *hsc.File) error { _, err := f.AddWriteIn(ev, "Second", "M. Shore", "", nil); return err })
	if got := v.settings.WriteIns[0].ID; got == id {
		t.Errorf("the new write-in reused id %d", got)
	}
}

// Download first reads the regatta's overview and asks: its entries are
// downloaded only on Download; Cancel downloads nothing more.
func TestHSCDownloadConfirmsTheRegatta(t *testing.T) {
	saved := hscBackground
	hscBackground = func(work func()) { work() }
	t.Cleanup(func() { hscBackground = saved })
	f := &fakeRC{}
	r := openHSC(t, f)
	signIn(t)
	v := r.heatSheet
	v.regattaID.SetText("999")

	v.download()
	if !reflect.DeepEqual(f.asked, []string{"bulk 999"}) {
		t.Errorf("asked before confirming = %v", f.asked)
	}
	labels := hscLabelTexts(dialogWidgets[*widget.Label](t, v))
	if !strings.Contains(strings.Join(labels, "|"), "Test Spring Regatta") {
		t.Errorf("overview = %q", labels)
	}
	test.Tap(dialogButton(t, v, common.CancelButtonText))
	if v.downloadStatus.Text != common.HSCDownloadCancelled || v.file != nil || len(f.asked) != 1 || v.downloadButton.Disabled() {
		t.Errorf("after Cancel: %q, asked %v", v.downloadStatus.Text, f.asked)
	}

	v.download()
	test.Tap(dialogButton(t, v, common.HSCOverviewConfirm))
	if v.file.Regatta.Name != "Test Spring Regatta" || len(f.asked) != 4 {
		t.Errorf("downloaded %q, asked %v", v.file.Regatta.Name, f.asked)
	}
}

// A refused download says what to check: the regatta ID, and that the
// regatta is shared with the signed-in user.
func TestDownloadErrorText(t *testing.T) {
	refused := &regattacentral.APIError{StatusCode: http.StatusForbidden}
	if got := downloadErrorText(fmt.Errorf("bulk: %w", refused), "10051", "hsc@example"); got != fmt.Sprintf(common.HSCDownloadRefusedFormat, "10051", 403, "hsc@example") {
		t.Errorf("403 = %q", got)
	}
	if got := downloadErrorText(&regattacentral.APIError{StatusCode: http.StatusUnauthorized}, "1", ""); !strings.Contains(got, common.HSCYourRCUser) {
		t.Errorf("401 without a user = %q", got)
	}
	if got := downloadErrorText(&regattacentral.APIError{StatusCode: http.StatusNotFound}, "7", ""); got != fmt.Sprintf(common.HSCDownloadNotFoundFormat, "7") {
		t.Errorf("404 = %q", got)
	}
	if got := downloadErrorText(regattacentral.ErrAuth, "7", ""); got != common.HSCDownloadSignInFailed {
		t.Errorf("auth = %q", got)
	}
	if got := downloadErrorText(errors.New("RC is down"), "7", ""); got != fmt.Sprintf(common.HSCDownloadFailedFormat, "RC is down") {
		t.Errorf("other = %q", got)
	}
}

// The overview under a regatta's name: date (and days), venue, host,
// events.
func TestOverviewText(t *testing.T) {
	r := hsc.Regatta{Name: "Polar Bear", Date: time.Date(2027, 3, 13, 0, 0, 0, 0, time.UTC), Days: 2,
		Venue: "Occoquan Reservoir, Fairfax Station, VA", Host: "VASRA", Events: make([]hsc.Event, 28)}
	want := "Saturday, March 13, 2027 (2 days)\nOccoquan Reservoir, Fairfax Station, VA\nVASRA\n28 events"
	if got := overviewText(r); got != want {
		t.Errorf("overview =\n%s\nwant\n%s", got, want)
	}
}

// inStep runs the RegattaCentral download in step for a test.
func inStep(t *testing.T) {
	t.Helper()
	saved := hscBackground
	hscBackground = func(work func()) { work() }
	t.Cleanup(func() { hscBackground = saved })
}

// Check RC for changes: none, then a review of what changed, a tick box
// each; Accept takes the ticked ones, an unticked one shows again; Download
// on the regatta open goes the same way.
func TestHSCCheckRC(t *testing.T) {
	inStep(t)
	r := openHSC(t, &fakeRC{})
	signIn(t)
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	if v.checkButton.Disabled() {
		t.Fatal("Check RC is off with a draft open")
	}
	v.checkRC()
	if !strings.HasPrefix(v.downloadStatus.Text, "No changes in RegattaCentral") {
		t.Fatalf("status = %q", v.downloadStatus.Text)
	}

	// The draft's download is missing two of RC's racing entries: RC has
	// two new entries since.
	removed := 0
	for i := range v.file.Regatta.Events {
		ev := &v.file.Regatta.Events[i]
		for k := 0; k < len(ev.Entries) && removed < 2; k++ {
			if !ev.Entries[k].Scratched {
				ev.Entries = append(ev.Entries[:k], ev.Entries[k+1:]...)
				removed++
				break
			}
		}
	}
	v.download() // the regatta open: a check, not a new download
	checks := dialogWidgets[*widget.Check](t, v)
	if len(checks) != 2 {
		t.Fatalf("review has %d tick boxes, want 2", len(checks))
	}
	checks[1].SetChecked(false)
	test.Tap(dialogButton(t, v, common.HSCChangesAccept))
	if v.downloadStatus.Text != fmt.Sprintf(common.HSCChangesTakenFormat, 1, 2) {
		t.Errorf("status = %q", v.downloadStatus.Text)
	}
	if again := v.file.Changes(mustDownload(t)); len(again) != 1 {
		t.Errorf("the unticked change isn't offered again: %+v", again)
	}
	v.checkRC()
	test.Tap(dialogButton(t, v, common.CancelButtonText))
	if v.downloadStatus.Text != common.HSCChangesCancelled {
		t.Errorf("after Cancel: %q", v.downloadStatus.Text)
	}
}

// mustDownload is the fake RegattaCentral's regatta.
func mustDownload(t *testing.T) hsc.Regatta {
	t.Helper()
	reg, err := downloadRegatta(context.Background(), &fakeRC{}, "999", nil)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// An event whose size changed enough to need other races is on the Format
// Changed chip of a hand-edited draft.
func TestHSCFormatChangedChip(t *testing.T) {
	_, v := draftEditWindow(t)
	v.split.SetSelected(common.HSCHeats)
	v.applyEdit(func(*hsc.File) error { return nil }, 1, 0) // hand-edited
	evID := v.regatta.Events[0].ID
	v.file.Placed.Sizes[evID] = 10 // laid out for ten boats, heats and a Final; it has two now
	v.preview()
	w := warningFor(v.draftBand.warns, common.HSCNoteFormatChanged)
	if w == nil || len(w.races) == 0 {
		t.Fatalf("format changed chip = %+v", v.draftBand.warns)
	}
}

// Merge Into says first whether the crews fit; when they don't, OK deals
// them into the race and a new one after it, and the note says so - with
// heats, a Final too.
func TestHSCMergeOverflow(t *testing.T) {
	for _, heats := range []bool{false, true} {
		r := openHSC(t, &fakeRC{})
		v := r.heatSheet
		entries := func(event, n, base int, school string) []hsc.Entry {
			var out []hsc.Entry
			for i := 1; i <= n; i++ {
				out = append(out, hsc.Entry{ID: base + i, EventID: event, School: fmt.Sprintf("%s %d", school, i), Stroke: fmt.Sprintf("R. Rower%d", i)})
			}
			return out
		}
		v.loaded("996", hsc.Regatta{Name: "Merging", Events: []hsc.Event{
			{ID: 1, Class: "W-1x", Entries: entries(1, 5, 100, "Lakeside")},
			{ID: 2, Class: "M-1x", Entries: entries(2, 1, 200, "Hillview")},
			{ID: 3, Class: "W-2x", Entries: entries(3, 2, 300, "Riverside")},
		}})
		split := common.HSCFlights
		if heats {
			split = common.HSCHeats
		}
		v.split.SetSelected(split)
		v.firstStart.SetText("08:00")
		v.tabs.SelectIndex(3)

		note := newNotice(widget.NewLabel, "")
		p, err := v.file.PlanMerge(1, 2)
		v.showMergePlan(note, p, err, 1)
		if note.warn || note.Text != fmt.Sprintf(common.HSCMergeFitsFormat, 6, 1) {
			t.Errorf("heats %v: 5+1 note = %q (amber %v)", heats, note.Text, note.warn)
		}
		v.doMerge(2, 1)
		p, err = v.file.PlanMerge(1, 2)
		v.showMergePlan(note, p, err, 1)
		kind := common.HSCMergeFlights
		if heats {
			kind = common.HSCMergeHeats
		}
		want := fmt.Sprintf(common.HSCMergeSplitFormat, 8, 1, 4, 4, kind)
		if heats {
			want += fmt.Sprintf(common.HSCMergeFinalFormat, hsc.DefaultRecovery)
		}
		if !note.warn || note.Text != want {
			t.Errorf("heats %v: overflow note = %q (amber %v)\nwant %q", heats, note.Text, note.warn, want)
		}
		v.doMerge(2, 1)
		var got []string
		for _, race := range v.file.Placed.Races {
			n := race.Boats()
			for _, l := range race.Lanes[1:] {
				if l.Placeholder {
					n++
				}
			}
			got = append(got, fmt.Sprintf("%s %s %d", race.Class, race.Flight, n))
		}
		wantRaces := []string{"W-1x Flight 1 4", "W-1x Flight 2 4"}
		if heats {
			wantRaces = []string{"W-1x Heat 1 4", "W-1x Heat 2 4", "W-1x Final 6"}
		}
		if !reflect.DeepEqual(got, wantRaces) {
			t.Errorf("heats %v: races = %q, want %q", heats, got, wantRaces)
		}
		if v.draftRaceNum != 1 {
			t.Errorf("heats %v: chosen race = %d, want the first of the pair", heats, v.draftRaceNum)
		}
	}
}

// Re-deal Event in a merged race offers each event, the one with a
// write-in waiting first, and places the write-in without moving the
// other event's crews.
func TestHSCRedealMergedRace(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	entries := func(event, n, base int, school string) []hsc.Entry {
		var out []hsc.Entry
		for i := 1; i <= n; i++ {
			out = append(out, hsc.Entry{ID: base + i, EventID: event, School: fmt.Sprintf("%s %d", school, i), Stroke: fmt.Sprintf("R. Rower%d", i)})
		}
		return out
	}
	v.loaded("995", hsc.Regatta{Name: "Redeal", Events: []hsc.Event{
		{ID: 1, Class: "W-1x", Entries: entries(1, 4, 100, "Lakeside")},
		{ID: 2, Class: "M-1x", Entries: entries(2, 1, 200, "Hillview")},
	}})
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.tabs.SelectIndex(3)
	v.doMerge(2, 1) // race 1: W-1x 4 + M-1x 1
	if _, err := v.file.AddWriteIn(2, "Write-in Crew", "W. Rower", "", v.schoolList); err != nil {
		t.Fatal(err)
	}
	events, pick := raceEvents(v.file, v.file.Placed.Races[0])
	if len(events) != 2 || events[0].Class != "W-1x" || events[1].Class != "M-1x" || pick != 1 {
		t.Fatalf("events = %+v, pick %d; want W-1x, M-1x and the write-in's M-1x first", events, pick)
	}
	before := map[int]int{}
	for l := 1; l <= hsc.Lanes; l++ {
		if id := v.file.Placed.Races[0].Lanes[l].EntryID; id > 100 && id < 200 {
			before[l] = id
		}
	}
	v.doRedeal(1, events[pick].ID)
	race := v.file.Placed.Races[0]
	for l, id := range before {
		if race.Lanes[l].EntryID != id {
			t.Errorf("W-1x crew %d moved from lane %d", id, l)
		}
	}
	if race.Boats() != 6 || len(v.file.Placed.Unplaced) != 0 {
		t.Errorf("race has %d crews, %d unplaced; want the write-in in", race.Boats(), len(v.file.Placed.Unplaced))
	}
}

// The Small Races chip lists races of two crews up to the Small race size
// on Format & Times: 3 if blank, and 1 turns it off.
func TestHSCSmallRacesChip(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	entries := func(event, n, base int) []hsc.Entry {
		var out []hsc.Entry
		for i := 1; i <= n; i++ {
			out = append(out, hsc.Entry{ID: base + i, EventID: event, School: fmt.Sprintf("School %d", i), Stroke: fmt.Sprintf("R. Rower%d", i)})
		}
		return out
	}
	v.loaded("994", hsc.Regatta{Name: "Small", Events: []hsc.Event{
		{ID: 1, Class: "W-1x", Entries: entries(1, 2, 100)},
		{ID: 2, Class: "M-1x", Entries: entries(2, 3, 200)},
		{ID: 3, Class: "W-2x", Entries: entries(3, 5, 300)},
	}})
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.tabs.SelectIndex(3)
	if w := warningFor(v.draftBand.warns, common.HSCNoteSmallRaces); w == nil || !reflect.DeepEqual(w.races, []int{1, 2}) {
		t.Errorf("blank (3): chip = %+v, want races 1 and 2", w)
	}
	v.smallRace.SetText("2")
	v.preview() // the Draft tab redraws when shown
	if v.settings.SmallRace != 2 {
		t.Errorf("setting = %d, want 2", v.settings.SmallRace)
	}
	if w := warningFor(v.draftBand.warns, common.HSCNoteSmallRaces); w == nil || !reflect.DeepEqual(w.races, []int{1}) {
		t.Errorf("2: chip = %+v, want race 1", w)
	}
	v.smallRace.SetText("1")
	v.preview() // the Draft tab redraws when shown
	if w := warningFor(v.draftBand.warns, common.HSCNoteSmallRaces); w != nil {
		t.Errorf("1: chip = %+v, want none", w)
	}
}

// Merge Into lists races of the chosen race's boat size, any gender or
// level; the tick box shows every race. A race with no other of its size
// starts with every race shown.
func TestHSCMergeIntoSameBoat(t *testing.T) {
	if !sameKind("W-1x", "W-Jr-1x") || sameKind("W-1x", "M-1x") || sameKind("W-1x", "W-2x") || !sameKind("W-1x & M-2x", "M-N-2x") || sameKind("Exhibition", "W-1x") {
		t.Error("sameKind")
	}
	if k := kindOf("W-Jr-1x"); k != "W 1x" {
		t.Errorf("kindOf = %q", k)
	}
	races := []hsc.Race{{Number: 1, Class: "W-1x"}, {Number: 2, Class: "M-2x"}, {Number: 3, Class: "M-Jr-1x"}, {Number: 4, Class: "M-N-1x"}, {Number: 5, Class: "W-8+"}}
	if _, nums, first := mergeChoices(races, 3, false); !reflect.DeepEqual(nums, []int{4}) || first != 0 {
		t.Errorf("same kind from #3 = %v (first %d), want [4]", nums, first)
	}
	if _, nums, first := mergeChoices(races, 4, true); !reflect.DeepEqual(nums, []int{2, 3}) || first != 1 {
		t.Errorf("every M race from #4 = %v (first %d), want [2 3] offering #3", nums, first)
	}
	if !sameGender("W-1x", "W-8+") || sameGender("W-1x", "M-8+") || !sameGender("Exhibition", "M-1x") {
		t.Error("sameGender")
	}

	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	entries := func(event, n, base int) []hsc.Entry {
		var out []hsc.Entry
		for i := 1; i <= n; i++ {
			out = append(out, hsc.Entry{ID: base + i, EventID: event, School: fmt.Sprintf("School %d", i), Stroke: fmt.Sprintf("R. Rower%d", i)})
		}
		return out
	}
	v.loaded("993", hsc.Regatta{Name: "Sizes", Events: []hsc.Event{
		{ID: 1, Class: "W-1x", Entries: entries(1, 2, 100)},
		{ID: 2, Class: "M-2x", Entries: entries(2, 2, 200)},
		{ID: 3, Class: "M-1x", Entries: entries(3, 2, 300)},
		{ID: 4, Class: "W-8+", Entries: entries(4, 2, 400)},
		{ID: 5, Class: "M-N-1x", Entries: entries(5, 2, 500)},
	}})
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.tabs.SelectIndex(3)
	num := func(class string) int {
		for _, r := range v.draft.Races {
			if r.Class == class {
				return r.Number
			}
		}
		t.Fatalf("no %s race", class)
		return 0
	}
	v.mergeInto(num("M-1x"))
	pick := dialogWidgets[*raceSelect](t, v)[0]
	all := dialogWidgets[*widget.Check](t, v)[0]
	if len(pick.Options) != 1 || !strings.Contains(pick.Options[0], "M-N-1x") || all.Checked || all.Text != fmt.Sprintf(common.HSCMergeAllGenderFormat, "M", "M 1x") {
		t.Errorf("M 1x race: options %q, tick %v %q", pick.Options, all.Checked, all.Text)
	}
	all.SetChecked(true)
	if len(pick.Options) != 2 || strings.Contains(strings.Join(pick.Options, " "), "W-") {
		t.Errorf("every M race: options %q, want M-2x and M-N-1x", pick.Options)
	}
	test.Tap(dialogButton(t, v, common.CancelButtonText))

	v.mergeInto(num("W-8+")) // no other W 8+
	pick = dialogWidgets[*raceSelect](t, v)[0]
	all = dialogWidgets[*widget.Check](t, v)[0]
	if !all.Checked || len(pick.Options) != 1 || !strings.Contains(pick.Options[0], "W-1x") {
		t.Errorf("8+ with none of its kind: tick %v, options %q; want every W race", all.Checked, pick.Options)
	}
	test.Tap(dialogButton(t, v, common.CancelButtonText))

	// The only W race has nothing to merge into: an amber note says so.
	for i := range v.draft.Races {
		if v.draft.Races[i].Class == "W-1x" {
			v.draft.Races[i].Class = "M-4x"
		}
	}
	v.mergeInto(num("W-8+"))
	var said []string
	for _, l := range dialogWidgets[*widget.Label](t, v) {
		said = append(said, l.Text)
	}
	if want := fmt.Sprintf(common.HSCMergeNoGenderFormat, "W", num("W-8+")); !slices.Contains(said, want) || len(dialogWidgets[*raceSelect](t, v)) != 0 {
		t.Errorf("no W race to merge into: %q", said)
	}
	test.Tap(dialogButton(t, v, common.CloseButtonText))

	// A heat merged away is asked about first; Cancel leaves it.
	n, m := num("M-1x"), num("M-N-1x")
	v.draft.Races[n-1].Flight = "Heat 1"
	before := savedLayout(t, v)
	v.confirmMerge(n, m)
	said = nil
	for _, l := range dialogWidgets[*widget.Label](t, v) {
		said = append(said, l.Text)
	}
	if !strings.Contains(strings.Join(said, " "), "M-1x Heat 1") {
		t.Errorf("no heat confirmation: %q", said)
	}
	test.Tap(dialogButton(t, v, common.CancelButtonText))
	if !reflect.DeepEqual(savedLayout(t, v), before) {
		t.Error("Cancel on the heat confirmation merged")
	}
	v.confirmMerge(n, m)
	test.Tap(dialogButton(t, v, common.HSCMergeHeatConfirm))
	if reflect.DeepEqual(savedLayout(t, v), before) {
		t.Error("Merge on the heat confirmation didn't merge")
	}
}

// The arrow keys move the Draft tab's choice: Up and Down the race (past
// the break), keeping the lane; Left and Right the lane, down to the race
// block. A click gives the list the keyboard, and Tab leaves it for the
// buttons.
func TestHSCDraftArrowKeys(t *testing.T) {
	r, v := draftEditWindow(t) // a break after race 1
	key := func(k fyne.KeyName) { v.draftRunning.TypedKey(&fyne.KeyEvent{Name: k}) }
	at := func(race, lane int) {
		t.Helper()
		if v.draftRaceNum != race || v.draftLane != lane {
			t.Errorf("chosen #%d lane %d, want #%d lane %d", v.draftRaceNum, v.draftLane, race, lane)
		}
	}
	v.draftRaceNum, v.draftLane = 0, 0
	key(fyne.KeyDown) // nothing chosen: the first race
	at(1, 0)
	var card *raceCard
	for _, c := range v.draftCards {
		card = c
		break
	}
	card.onLane(1, 3) // a click on race 1 lane 3
	if r.window.Canvas().Focused() != v.draftRunning {
		t.Error("a click didn't give the list the keyboard")
	}
	key(fyne.KeyDown) // past the break
	at(2, 3)
	key(fyne.KeyRight)
	at(2, 4)
	for range 8 {
		key(fyne.KeyLeft)
	}
	at(2, 0) // the race block, no further
	for range 8 {
		key(fyne.KeyRight)
	}
	at(2, hsc.Lanes)
	key(fyne.KeyUp)
	at(1, hsc.Lanes)
	key(fyne.KeyUp) // the first race: stays
	at(1, hsc.Lanes)
	key(fyne.KeySpace) // dropped: it would choose the list's own highlight
	at(1, hsc.Lanes)
	if v.edit.raceTag.Text != "RACE #1" || !strings.HasPrefix(v.edit.crewTag.Text, "CREW Lane 6") {
		t.Errorf("edit bar tags %q / %q", v.edit.raceTag.Text, v.edit.crewTag.Text)
	}

	// Tab goes on through the tab's controls and reaches the buttons.
	c := r.window.Canvas()
	button := false
	for range 40 {
		c.FocusNext()
		if _, ok := c.Focused().(*widget.Button); ok {
			button = true
			break
		}
	}
	if !button {
		t.Error("Tab never reached a button")
	}
}

// levelCheck is Heats by level's tick box for level.
func levelCheck(t *testing.T, v *hscView, level string) *widget.Check {
	t.Helper()
	for _, o := range v.levelGrid.Objects {
		if c, ok := o.(*widget.Check); ok && c.Text == level {
			return c
		}
	}
	t.Fatalf("no tick box for level %q", level)
	return nil
}

// Heats by level shows a tick box per level in the download, ticked from
// the defaults; a level's tick turns its events' rankings on or off, and
// is saved with the regatta.
func TestHSCHeatsByLevel(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v) // W-Jr-1x (level Jr: 11, 12) and M-2x (level 1: 21)
	v.split.SetSelected(common.HSCFlights)
	if v.levelBox.Visible() {
		t.Error("levels shown with Flights")
	}
	v.split.SetSelected(common.HSCHeatsByLevel)
	if !v.levelBox.Visible() {
		t.Fatal("levels hidden with Heats by level")
	}
	var shown []string
	for _, o := range v.levelGrid.Objects {
		c := o.(*widget.Check)
		shown = append(shown, fmt.Sprintf("%s=%v", c.Text, c.Checked))
	}
	if got := strings.Join(shown, " "); got != "1=true Jr=true" {
		t.Errorf("levels = %q", got)
	}
	if s := savedSettings(t, v); s.Split != hsc.SplitByLevel || s.HeatLevels != nil {
		t.Errorf("saved split %q levels %v, want levels with the defaults", s.Split, s.HeatLevels)
	}
	if v.petite.Disabled() {
		t.Error("Petite Finals not offered with Heats by level")
	}
	if v.seedEntry(11).Disabled() || v.seedEntry(21).Disabled() {
		t.Error("rankings off for a heats level")
	}

	// Untick Jr: its event races flights, so its rankings are off.
	levelCheck(t, v, "Jr").SetChecked(false)
	if got := savedSettings(t, v).HeatLevels; !slices.Equal(got, []string{"1"}) {
		t.Errorf("saved levels = %v", got)
	}
	if !v.seedEntry(11).Disabled() || v.seedEntry(21).Disabled() {
		t.Error("Jr unticked: want W-Jr-1x's ranking off and M-2x's on")
	}
	v.seedSplit.list.Select(0)
	if _, detail := v.seedSplit.item(0); strings.Contains(detail, "ranked") {
		t.Errorf("a flight event lists %q", detail)
	}

	// None ticked is kept as none, not the defaults.
	levelCheck(t, v, "1").SetChecked(false)
	if got := savedSettings(t, v).HeatLevels; got == nil || len(got) != 0 {
		t.Errorf("saved levels = %#v, want an empty list", got)
	}
	v.loadFormatFields()
	if levelCheck(t, v, "1").Checked || levelCheck(t, v, "Jr").Checked {
		t.Error("reloaded with levels ticked")
	}
}

// On a built draft, ticking a level asks first; Cancel puts the tick back.
func TestHSCHeatLevelOnBuiltDraft(t *testing.T) {
	_, v := draftEditWindow(t)
	v.split.SetSelected(common.HSCHeatsByLevel) // the draft follows its settings: no question
	v.doAddRace(2, "M-2x", "Extra")             // a hand edit
	levelCheck(t, v, "Jr").SetChecked(false)
	if got := fmt.Sprint(hscLabelTexts(dialogWidgets[*widget.Label](t, v))); !strings.Contains(got, "Changing to heats for levels 1") {
		t.Errorf("prompt = %q", got)
	}
	test.Tap(dialogButton(t, v, common.CancelButtonText))
	if !levelCheck(t, v, "Jr").Checked || savedSettings(t, v).HeatLevels != nil {
		t.Error("Cancel didn't put the Jr tick back")
	}
	levelCheck(t, v, "Jr").SetChecked(false)
	test.Tap(dialogButton(t, v, common.HSCRebuildConfirm))
	if got := savedSettings(t, v).HeatLevels; !slices.Equal(got, []string{"1"}) || !v.file.Placed.Auto {
		t.Errorf("after Rebuild: levels %v, follows settings %v", got, v.file.Placed.Auto)
	}
}

// The Empty Races and Missing Rounds chips: a removed Final puts its heats
// on Missing Rounds until Re-deal Event adds it back; a race of scratched
// crews is empty, Remove takes it, and clearing a scratch brings the crew
// back to Unplaced.
func TestHSCEmptyAndMissingChips(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	entries := func(event, n, base int) []hsc.Entry {
		var out []hsc.Entry
		for i := 1; i <= n; i++ {
			out = append(out, hsc.Entry{ID: base + i, EventID: event, School: fmt.Sprintf("School %d", i), Stroke: fmt.Sprintf("R. Rower%d", i)})
		}
		return out
	}
	v.loaded("993", hsc.Regatta{Name: "Loose Ends", Events: []hsc.Event{
		{ID: 1, Class: "M-1x", Entries: entries(1, 9, 100)},
		{ID: 2, Class: "W-1x", Entries: entries(2, 2, 200)},
	}})
	v.split.SetSelected(common.HSCHeats)
	v.firstStart.SetText("08:00")
	v.tabs.SelectIndex(3)
	numberOf := func(class, flight string) int {
		for _, race := range v.file.Placed.Races {
			if race.Class == class && race.Flight == flight {
				return race.Number
			}
		}
		return 0
	}
	if w := warningFor(v.draftBand.warns, common.HSCNoteMissingRounds); w != nil {
		t.Fatalf("built: missing rounds chip = %+v", w)
	}

	v.doRemoveRace(numberOf("M-1x", "Final"))
	v.preview()
	heats := []int{numberOf("M-1x", "Heat 1"), numberOf("M-1x", "Heat 2")}
	if w := warningFor(v.draftBand.warns, common.HSCNoteMissingRounds); w == nil || !reflect.DeepEqual(w.races, heats) {
		t.Errorf("Final removed: chip = %+v, want races %v", w, heats)
	}
	v.applyEdit(func(f *hsc.File) error { return f.RedealEvent(1, v.schoolList) }, heats[0], 0)
	v.preview()
	if numberOf("M-1x", "Final") == 0 {
		t.Error("Re-deal Event didn't add the Final back")
	}
	if w := warningFor(v.draftBand.warns, common.HSCNoteMissingRounds); w != nil {
		t.Errorf("after the re-deal: chip = %+v", w)
	}

	w1x := numberOf("W-1x", "Final")
	v.markEntry(&v.settings.Scratched, 201, true)
	v.markEntry(&v.settings.Scratched, 202, true)
	v.preview()
	if w := warningFor(v.draftBand.warns, common.HSCNoteEmptyRaces); w == nil || !reflect.DeepEqual(w.races, []int{w1x}) {
		t.Errorf("all scratched: chip = %+v, want race %d", w, w1x)
	}
	v.doRemoveRace(w1x)
	v.preview()
	if numberOf("W-1x", "Final") != 0 {
		t.Fatal("Remove didn't take the race of scratched crews")
	}
	if w := warningFor(v.draftBand.warns, common.HSCNoteEmptyRaces); w != nil {
		t.Errorf("removed: chip = %+v", w)
	}
	v.markEntry(&v.settings.Scratched, 201, false)
	if u := v.file.Placed.Unplaced; len(u) != 1 || u[0].EntryID != 201 {
		t.Errorf("unscratched: unplaced = %+v, want 201", u)
	}
}
