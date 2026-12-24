package hsc

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func fileRegatta() Regatta {
	return Regatta{
		Name: "Spring: Sprints", Date: time.Date(2027, 3, 20, 0, 0, 0, 0, time.UTC),
		Events: []Event{event(1, "M-1x", 8, 100), event(2, "W-1x", 3, 200), event(3, "M-2x", 1, 300)},
	}
}

var fileTime = time.Date(2027, 3, 1, 9, 30, 0, 0, time.UTC)

func TestSettingsOptions(t *testing.T) {
	if _, err := (Settings{}).Options(nil); !errors.Is(err, ErrNoSplit) {
		t.Errorf("no split: err = %v, want ErrNoSplit", err)
	}
	o, err := Settings{Split: SplitFlights, PetiteFinals: true, FirstStart: " 08:00 "}.Options(nil)
	if err != nil {
		t.Fatal(err)
	}
	if o.Heats || o.PetiteFinals || o.Center != DefaultCenter*time.Minute || o.FirstStart != "08:00" {
		t.Errorf("flights options = %+v, want no heats, no petite, the default center", o)
	}
	o, err = Settings{
		Split: SplitHeats, PetiteFinals: true, Center: 5,
		Breaks: []Gap{{After: 3, Minutes: 20}}, Centers: []Gap{{After: 2, Minutes: 9}},
	}.Options(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Heats || !o.PetiteFinals || o.Center != 5*time.Minute || o.Centers[2] != 9*time.Minute ||
		!reflect.DeepEqual(o.Breaks, []Break{{After: 3, Length: 20 * time.Minute}}) {
		t.Errorf("heats options = %+v", o)
	}
}

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"Polar Bear":         "Polar Bear.hsc.json",
		`Spring: A/B "Day"?`: `Spring- A-B -Day--.hsc.json`,
		"  ":                 "Regatta.hsc.json",
	} {
		if got := FileName(in); got != want {
			t.Errorf("FileName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Before Build the draft follows the settings; after, the placement holds
// against format and seed changes, while timing still re-times it.
func TestFileDraftBeforeAndAfterBuild(t *testing.T) {
	f := NewFile(" 999 ", fileRegatta(), fileTime)
	if f.RegattaID != "999" || f.Settings.Seeds == nil {
		t.Fatalf("new file = %+v", f)
	}
	if _, err := f.Draft(nil); !errors.Is(err, ErrNoSplit) {
		t.Errorf("draft without a split: err = %v", err)
	}
	f.Settings.Split = SplitFlights
	f.Settings.FirstStart = "08:00"
	live, err := f.Draft(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Races) != 4 { // M-1x in two flights, W-1x, M-2x
		t.Fatalf("live races = %d, want 4", len(live.Races))
	}

	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.Placed.Races {
		if r.Time != "" {
			t.Fatalf("placed race %d stores time %q; times come from the settings", r.Number, r.Time)
		}
	}
	placed, err := f.Draft(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(placed.Races, live.Races) {
		t.Errorf("placed draft differs from the live one it was built from")
	}
	if !reflect.DeepEqual(placed.Notes.SingleBoatRaces, []int{4}) {
		t.Errorf("single-boat races = %v, want [4]", placed.Notes.SingleBoatRaces)
	}

	// A seed or a switch to heats no longer moves anything...
	f.Settings.Seeds[108] = 1
	f.Settings.Split = SplitHeats
	// ...but the timing does.
	f.Settings.FirstStart = "09:00"
	f.Settings.Center = 10
	f.Settings.Breaks = []Gap{{After: 1, Minutes: 30}}
	d, err := f.Draft(nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range d.Races {
		if r.Class != live.Races[i].Class || r.Flight != live.Races[i].Flight {
			t.Errorf("race %d relabelled after a format change: %+v", r.Number, r)
		}
		for lane := 1; lane <= Lanes; lane++ {
			if r.Lanes[lane].EntryID != live.Races[i].Lanes[lane].EntryID {
				t.Errorf("race %d lane %d: a boat moved after a seed change", r.Number, lane)
			}
		}
	}
	// The new seed prints where the boat is.
	if l := d.Races[1].Lanes[5]; l.EntryID != 108 || l.Info != "1" {
		t.Errorf("seeded boat's lane = %+v, want 108 printing seed 1", l)
	}
	if got := []string{d.Races[0].Time, d.Races[1].Time, d.Races[2].Time}; !reflect.DeepEqual(got, []string{"09:00", "09:40", "09:50"}) {
		t.Errorf("times = %v, want re-timed from 09:00, 10 min centers, a 30 min break after race 1", got)
	}
	if len(d.Breaks) != 1 || d.Breaks[0].Start != "09:10" || d.Breaks[0].End != "09:40" {
		t.Errorf("breaks = %+v", d.Breaks)
	}

	// Rebuilding is deliberate and starts over from the settings.
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	if f.Placed.Races[0].Flight != "Heat 1" {
		t.Errorf("rebuilt with heats: race 1 = %q", f.Placed.Races[0].Flight)
	}
}

func TestFileSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	f := NewFile("999", fileRegatta(), fileTime)
	f.Settings = Settings{Split: SplitHeats, FirstStart: "08:30", Center: 6, Seeds: map[int]int{101: 1, 102: 2},
		Breaks: []Gap{{After: 2, Minutes: 15}}, Centers: []Gap{{After: 3, Minutes: 8}}}
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, FileName(f.Regatta.Name))
	if err := f.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, f) {
		t.Errorf("loaded file differs from the one saved:\n got %+v\nwant %+v", got, f)
	}
	// Every boat keeps its RC entry.
	for _, r := range got.Placed.Races {
		for _, l := range r.Lanes[1:] {
			if l.School != "" && !l.Placeholder && l.EntryID == 0 {
				t.Errorf("race %d: a boat lost its entry id: %+v", r.Number, l)
			}
		}
	}

	// Saving again replaces the file and leaves nothing else behind.
	f.Settings.Center = 9
	if err := f.SaveFile(path); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("files after two saves = %d, want only the draft", len(entries))
	}
	if got, _ := LoadFile(path); got.Settings.Center != 9 {
		t.Errorf("second save not read back: center %d", got.Settings.Center)
	}
}

func TestLoadFileRejects(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err := LoadFile(write("newer.hsc.json", `{"version": 99}`)); !errors.Is(err, ErrNewerFile) {
		t.Errorf("newer file: err = %v, want ErrNewerFile", err)
	}
	if _, err := LoadFile(write("other.hsc.json", `{"name": "not a draft"}`)); err == nil {
		t.Error("a JSON file without a version opened as a draft")
	}
	if _, err := LoadFile(write("broken.hsc.json", `{`)); err == nil {
		t.Error("broken JSON opened")
	}
	if _, err := LoadFile(filepath.Join(dir, "missing.hsc.json")); err == nil {
		t.Error("a missing file opened")
	}
	if f, err := LoadFile(write("bare.hsc.json", `{"version": 1}`)); err != nil || f.Settings.Seeds == nil {
		t.Errorf("bare file: %+v, %v; want empty seeds ready to fill", f, err)
	}
}

// Each export is the next version, recorded with its races; the sheet reads
// back.
func TestFileExportVersions(t *testing.T) {
	dir := t.TempDir()
	f := NewFile("999", fileRegatta(), fileTime)
	f.Settings.Split = SplitFlights
	f.Settings.FirstStart = "08:00"
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	if got := f.NextExportName(); got != "Spring- Sprints Heat Sheet v1.xlsx" {
		t.Errorf("first export name = %q", got)
	}
	p1, err := f.Export(dir, nil, fileTime)
	if err != nil {
		t.Fatal(err)
	}
	f.Settings.FirstStart = "09:00"
	p2, err := f.Export(dir, nil, fileTime.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p2) != "Spring- Sprints Heat Sheet v2.xlsx" || len(f.Exports) != 2 {
		t.Fatalf("second export %q, exports %d", filepath.Base(p2), len(f.Exports))
	}
	if f.Exports[0].Version != 1 || f.Exports[1].Version != 2 || f.Exports[1].Races[0].Time != "09:00" {
		t.Errorf("export records = %+v", f.Exports)
	}
	for _, p := range []string{p1, p2} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("export not written: %v", err)
		}
	}
	got := writeAndRead(t, mustDraft(t, f))
	if len(got.Races) != 4 || got.Races[0].ScheduledTime != "09:00" {
		t.Errorf("read back %d races, first at %q", len(got.Races), got.Races[0].ScheduledTime)
	}
}

func mustDraft(t *testing.T, f *File) Draft {
	t.Helper()
	d, err := f.Draft(nil)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// A save or export into a folder that doesn't exist fails, and an export
// that fails isn't recorded.
func TestFileWriteFailures(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone")
	f := NewFile("999", fileRegatta(), fileTime)
	if err := f.SaveFile(filepath.Join(missing, "x.hsc.json")); err == nil {
		t.Error("saved into a missing folder")
	}
	if _, err := f.Export(missing, nil, fileTime); err == nil {
		t.Error("exported without a split chosen")
	}
	f.Settings.Split = SplitFlights
	if _, err := f.Export(missing, nil, fileTime); err == nil {
		t.Error("exported into a missing folder")
	}
	if len(f.Exports) != 0 {
		t.Errorf("failed exports recorded: %+v", f.Exports)
	}
	if err := f.Build(nil, fileTime); err != nil {
		t.Fatal(err)
	}
	f.Settings.FirstStart = "8:xx"
	if _, err := f.Draft(nil); err == nil {
		t.Error("a placed draft timed from a bad first start")
	}
	f.Settings.Split = ""
	if err := f.Build(nil, fileTime); !errors.Is(err, ErrNoSplit) {
		t.Errorf("build without a split: %v", err)
	}
}
