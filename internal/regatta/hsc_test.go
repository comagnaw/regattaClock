package regatta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
	"github.com/comagnaw/regattaClock/internal/persona"
	"github.com/comagnaw/regattaClock/internal/regattacentral"
	"github.com/comagnaw/regattaClock/internal/schools"
	"github.com/comagnaw/regattaClock/internal/secretstore"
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

func TestHSCSettingsRoundTrip(t *testing.T) {
	prefs := test.NewTempApp(t).Preferences()
	if s := loadHSCSettings(prefs, "999"); s.Split != "" || len(s.Seeds) != 0 || s.Seeds == nil || s.Center != hscDefaultCenter {
		t.Errorf("fresh settings = %+v", s)
	}
	want := hscSettings{
		Split: hsc.SplitHeats, PetiteFinals: true, FirstStart: "08:30", Center: 6,
		Breaks: []hscGap{{After: 10, Minutes: 45}}, Centers: []hscGap{{After: 3, Minutes: 9}},
		Seeds: map[int]int{11: 1, 12: 2},
	}
	saveHSCSettings(prefs, "999", want)
	if got := loadHSCSettings(prefs, "999"); !reflect.DeepEqual(got, want) {
		t.Errorf("loaded %+v, want %+v", got, want)
	}
	if got := loadHSCSettings(prefs, "1000"); got.Split != "" {
		t.Errorf("another regatta's settings = %+v, want empty", got)
	}
	saveHSCSettings(prefs, " ", want) // no regatta id: nothing saved
	if got := loadHSCSettings(prefs, ""); got.Split != "" {
		t.Errorf("saved without a regatta id: %+v", got)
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

func TestDraftTable(t *testing.T) {
	two := []hsc.Race{{Lanes: [7]hsc.Lane{1: {School: "A"}, 2: {School: "B"}}}, {Lanes: [7]hsc.Lane{3: {School: "C"}}}}
	got := draftTable(&hsc.Draft{Races: two})
	want := []bandCol{{Head: "Races", Value: "2"}, {Head: "Boats", Value: "3"}, {Head: "Notes", Value: "none"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("no notes = %q", got)
	}
	got = draftTable(&hsc.Draft{Races: two, Notes: hsc.Notes{
		UnknownSchools: []string{"A", "B", "C", "D", "E"}, Scratched: make([]hsc.NotedEntry, 2), EmptyEvents: []string{"W-8+"},
		UnknownSeeds: []int{5}, SingleBoatRaces: []int{1, 4}, BeyondProgression: []string{"M-1x"}, UnusedTiming: []int{99},
	}})
	want = []bandCol{
		{Head: "Races", Value: "2"},
		{Head: "Boats", Value: "3"},
		{"Not in School List", "5", "A, B, C +2 more"},
		{"Scratched", "2", "left off"},
		{"No Entries", "1", "W-8+"},
		{"Old Seeds", "1", "ignored"},
		{"One-Boat Races", "2", "#1, #4"},
		{"Over 24 Entries", "1", "M-1x"},
		{"Timing Ignored", "1", "#99"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("notes =\n%q\nwant\n%q", got, want)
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

	r := NewTimer(test.NewTempApp(t))
	r.startHeatSheetCreator()
	return r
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
	if got := loadHSCSettings(r.App.Preferences(), "999").Seeds; got[11] != 1 {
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
	v.firstStart.SetText("08:00")
	v.center.SetText("7")
	v.breaks.addRow(hscGap{After: 1, Minutes: 30})
	v.preview()
	if v.draft == nil {
		t.Fatalf("preview failed: %q", v.draftBand.msg)
	}
	if c := v.draftBand.cols; v.draftBand.msg != "" || len(c) < 2 || c[0].Value != "2" || c[1].Value != "3" {
		t.Errorf("band = %q %q, want 2 races, 3 boats", v.draftBand.msg, c)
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
	saved := loadHSCSettings(r.App.Preferences(), "999")
	if saved.Split != hsc.SplitHeats || !saved.PetiteFinals || saved.FirstStart != "08:00" || saved.Center != 7 ||
		!reflect.DeepEqual(saved.Breaks, []hscGap{{After: 1, Minutes: 30}}) {
		t.Errorf("saved = %+v", saved)
	}
	r.startHeatSheetCreator()
	w := r.heatSheet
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
		{"no start", reg, flights, &hsc.Draft{Races: []hsc.Race{{Number: 1}, {Number: 2}}}, nil, "",
			[]bandCol{{Head: "Races", Value: "2"}, {Head: "1st Race", Value: common.HSCScheduleNeedStart}}},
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
		l := func(i int) string { return col.Objects[i].(*widget.Label).Text }
		cols = append(cols, l(0)+"="+l(1)+"/"+l(2))
	}
	return strings.Join(cols, " | ")
}

// The schedule band follows the Format & Times fields as they change,
// starting from the default 7-minute center.
func TestHSCScheduleFollowsFields(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	if got := bandShown(v.schedule); got != common.HSCScheduleNoRegatta {
		t.Errorf("before download: %q", got)
	}
	loadTestRegatta(t, v)
	if v.center.Text != "7" {
		t.Errorf("center field = %q, want the default 7", v.center.Text)
	}
	if got := bandShown(v.schedule); got != common.HSCScheduleNeedSplit {
		t.Errorf("before flights/heats: %q", got)
	}
	v.split.SetSelected(common.HSCFlights)
	if got := bandShown(v.schedule); got != "Races=2/ | 1st Race="+common.HSCScheduleNeedStart+"/" {
		t.Errorf("before a start: %q", got)
	}
	v.firstStart.SetText("08:30")
	if got := bandShown(v.schedule); got != "Races=2/ | 1st Race=08:30/#1 | Last Race=08:37/#2" {
		t.Errorf("default center: %q", got)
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
	if got := bandShown(v.schedule); !strings.HasPrefix(got, "The draft couldn't be built:") {
		t.Errorf("bad start: %q", got)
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
	if !loadHSCSettings(r.App.Preferences(), "999").PetiteFinals {
		t.Fatal("petite finals not saved with heats")
	}
	v.split.SetSelected(common.HSCFlights)
	if v.petite.Checked || !v.petite.Disabled() {
		t.Errorf("with flights: checked=%v disabled=%v, want unchecked and disabled", v.petite.Checked, v.petite.Disabled())
	}
	if loadHSCSettings(r.App.Preferences(), "999").PetiteFinals {
		t.Error("petite finals still saved after switching to flights")
	}
	v.split.SetSelected(common.HSCHeats)
	if v.petite.Checked || v.petite.Disabled() {
		t.Errorf("back to heats: checked=%v disabled=%v, want unchecked and enabled", v.petite.Checked, v.petite.Disabled())
	}

	// Settings saved before this fix, flights with petite on, load cleared.
	saveHSCSettings(r.App.Preferences(), "999", hscSettings{Split: hsc.SplitFlights, PetiteFinals: true})
	v.settings = loadHSCSettings(r.App.Preferences(), "999")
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
		if len(b.cols) == 0 {
			t.Fatalf("%s band shows %q, want the table", name, b.msg)
		}
		if got, want := b.band.Size().Height, b.band.MinSize().Height; got < want {
			t.Errorf("%s band is %v high, want at least %v", name, got, want)
		}
	}
}

// detailText is every label's text in an event split's right pane, joined.
func detailText(s *eventSplit) string {
	var out []string
	var walk func(o fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *widget.Label:
			if w.Text != "" {
				out = append(out, w.Text)
			}
		case *fyne.Container:
			for _, c := range w.Objects {
				walk(c)
			}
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
	if name != "M-2x" || sub != "1 entry, 0 seeded" {
		t.Errorf("item = %q / %q", name, sub)
	}
	v.seedEntry(21).SetText("1")
	item()
	if sub != "1 entry, 1 seeded" {
		t.Errorf("after a seed: %q", sub)
	}
}

// The Draft tab lists the draft's events with their races; the event on
// show stays chosen when the draft is rebuilt.
func TestHSCDraftSplit(t *testing.T) {
	r := openHSC(t, &fakeRC{})
	v := r.heatSheet
	loadTestRegatta(t, v)
	v.split.SetSelected(common.HSCFlights)
	v.firstStart.SetText("08:00")
	v.preview()
	if len(v.draftEvents) != 2 || v.draftEvents[0].class != "W-Jr-1x" || v.draftEvents[1].class != "M-2x" {
		t.Fatalf("draft events = %+v", v.draftEvents)
	}
	if got := detailText(v.draftSplit); !strings.HasPrefix(got, "#1   08:00 | Lane 1") || !strings.Contains(got, "A. Stone") {
		t.Errorf("first event = %q", got)
	}
	v.draftSplit.list.Select(1)
	v.preview() // rebuilt: M-2x stays on show
	if got := detailText(v.draftSplit); !strings.HasPrefix(got, "#2   08:07") || !strings.Contains(got, "D. Brook") {
		t.Errorf("after a rebuild = %q", got)
	}
	v.firstStart.SetText("8:xx")
	v.preview() // no draft: nothing listed
	if len(v.draftEvents) != 0 || v.draftSplit.list.Length() != 0 {
		t.Errorf("events after a failed draft = %d", len(v.draftEvents))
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
