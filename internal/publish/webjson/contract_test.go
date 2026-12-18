package webjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/publish"
)

// The format contract: file is the one definition of the web results format,
// for the app's own files and the imported past-results archive alike. Every
// field a file carries must be one file knows, and must survive a decode and
// re-encode unchanged - otherwise the archive and the app have drifted apart.

// archiveShape is a made-up file in the archive's shape, carrying every
// optional field the archive writes (the real archive is not in the repo).
const archiveShape = "testdata/results-1999-archive-shape.json"

// checkContract decodes data strictly and re-encodes it, failing on any field
// file does not know and on any field the round trip changes or drops.
func checkContract(t *testing.T, name string, data []byte) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f file
	if err := dec.Decode(&f); err != nil {
		t.Errorf("%s: not in the web results format: %v", name, err)
		return
	}
	again, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("%s: re-encode: %v", name, err)
	}
	var want, got any
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(again, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%s: a decode and re-encode changes the file:\n want %s\n  got %s", name, data, again)
	}
}

func TestFormat_ArchiveShape(t *testing.T) {
	data, err := os.ReadFile(archiveShape)
	if err != nil {
		t.Fatal(err)
	}
	checkContract(t, archiveShape, data)
}

// TestFormat_Archive checks every file of a results archive when
// RESULTS_ARCHIVE_DIR names its folder (sample-source/converted locally); the
// archive is not in the repo, so it is skipped otherwise.
func TestFormat_Archive(t *testing.T) {
	dir := os.Getenv("RESULTS_ARCHIVE_DIR")
	if dir == "" {
		t.Skip("set RESULTS_ARCHIVE_DIR to check a results archive")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "results-*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no results-*.json in %s (%v)", dir, err)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		checkContract(t, filepath.Base(path), data)
	}
	t.Logf("%d archive files in the web results format", len(paths))
}

func TestFormat_SampleData(t *testing.T) {
	paths, _ := filepath.Glob(filepath.Join(sampleData, "results-*.json"))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		checkContract(t, filepath.Base(path), data)
	}
}

func TestRead_ArchiveFileRefused(t *testing.T) {
	_, err := Read(archiveShape)
	if !errors.Is(err, publish.ErrArchive) {
		t.Fatalf("Read(archive file) error = %v, want ErrArchive", err)
	}
	if errors.Is(err, publish.ErrForeign) {
		t.Error("an archive file is refused as archive, not as foreign")
	}
}

func TestRead_ScheduledRaceIsNotPublished(t *testing.T) {
	body := `{"schemaVersion":1,"generator":"regattaClock","regatta":{"regattaKey":"k"},"races":[
	  {"raceNumber":1,"revision":"r1","results":[{"place":"1","lane":"2","school":"Linus"}]},
	  {"raceNumber":2,"status":"scheduled","revision":"","results":[],"lanes":{"1":{"school":"Lucy","additionalInfo":"","status":""}}}]}`
	path := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pub, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pub.Ledger[1]; !ok {
		t.Error("published race 1 missing from the ledger")
	}
	if _, ok := pub.Ledger[2]; ok {
		t.Error("scheduled race 2 is in the ledger; it would show as Published before it is raced")
	}
	if _, ok := pub.Rows[2]; ok {
		t.Error("scheduled race 2 has carried-forward rows")
	}
}

// The app writes none of the optional fields yet except a race's status (for
// races not yet published): its own files must otherwise read as before.
func TestWrite_LeavesOptionalFieldsOut(t *testing.T) {
	data, err := os.ReadFile(writeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"source", "sourceFile", "cancelled", "progression", "note", "seed", "athletes", "formerName"} {
		if strings.Contains(string(data), `"`+field+`"`) {
			t.Errorf("Write() wrote optional field %q:\n%s", field, data)
		}
	}
	checkContract(t, "Write() output", data)
}

// Publish Schedule before any race has results: every race with entries is
// listed as scheduled, the file's time is the write time, and reading it back
// gives an existing file with an empty ledger.
func TestWrite_ScheduleOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName(meta.Name, meta.Date))
	m := meta
	m.WrittenAt = publishedAt
	if err := Write(path, m, fixtureRaces(), publish.Ledger{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got file
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if !got.PublishedAt.Equal(publishedAt) {
		t.Errorf("publishedAt = %v, want the write time %v", got.PublishedAt, publishedAt)
	}
	if len(got.Races) != 2 || got.Races[0].Status != StatusScheduled || got.Races[1].Status != StatusScheduled {
		t.Fatalf("races = %+v, want races 1 and 2 scheduled", got.Races)
	}
	// A scheduled race carries no revision or publishedAt at all.
	if strings.Contains(string(data), `"revision"`) || strings.Contains(string(data), `"publishedAt": "0001`) {
		t.Errorf("a scheduled race wrote a revision or an empty publishedAt:\n%s", data)
	}
	pub, err := Read(path)
	if err != nil || !pub.Exists || len(pub.Ledger) != 0 {
		t.Errorf("Read() = %+v, %v; want an existing file with nothing published", pub, err)
	}
	checkContract(t, "schedule-only Write() output", data)
}

// What the Heat Sheet and the PFT add: progression and note on the race, seed,
// athletes and the exhibition status on lanes; an exhibition boat's place is
// "EXH", with its time, like a DQ, DNF or DNS row.
func TestWrite_HeatSheetMetadata(t *testing.T) {
	seed := 8
	races := []publish.PublishableRace{{
		RaceNumber: 1, Title: "Race 1 - W-2x - Heat 1", BoatClass: "W-2x", FlightInfo: "Heat 1",
		Progression: "2 to Advance", Note: "Restarted", WinningTime: "06:00.0",
		Lanes: map[int]store.ScheduleEntry{
			1: {SchoolName: "Snoopy", AdditionalInfo: "8", Seed: &seed, Athletes: "Brown/Brown"},
			2: {SchoolName: "Linus", AdditionalInfo: "Exhibition", Status: store.StatusExhibition},
		},
		Rows: []publish.Row{
			{Place: "1", Lane: "1", School: "Snoopy", AdditionalInfo: "8", Time: "06:00.0"},
			{Place: "EXH", Lane: "2", School: "Linus", AdditionalInfo: "Exhibition", Split: "00:02.0", Time: "06:02.0"},
		},
	}}
	path := filepath.Join(t.TempDir(), "r.json")
	if err := Write(path, meta, races, publish.Ledger{1: {Revision: "r1", PublishedAt: publishedAt}}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	r := f.Races[0]
	l1, l2 := r.Lanes["1"], r.Lanes["2"]
	if r.Progression != "2 to Advance" || r.Note != "Restarted" || l1.Seed == nil || *l1.Seed != 8 ||
		l1.Athletes != "Brown/Brown" || l2.Status != "EXH" {
		t.Errorf("race = %+v", r)
	}
	if ex := r.Results[1]; ex.Place != "EXH" || ex.Time != "06:02.0" {
		t.Errorf("exhibition result = %+v, want place EXH and its time", ex)
	}
	checkContract(t, "Write() with Heat Sheet metadata", data)
}

// A race carried forward from a file written when an exhibition boat's place
// was left empty is read back with a blank place; the next write fills it in
// from the lane's status. A blank place on any other lane stays blank.
func TestWrite_ExhibitionPlaceFromLaneStatus(t *testing.T) {
	races := []publish.PublishableRace{{
		RaceNumber: 1, Title: "Race 1", WinningTime: "06:00.0",
		Lanes: map[int]store.ScheduleEntry{
			1: {SchoolName: "Snoopy"},
			2: {SchoolName: "Linus", Status: store.StatusExhibition},
		},
		Rows: []publish.Row{
			{Place: "1", Lane: "1", School: "Snoopy", Time: "06:00.0"},
			{Place: "", Lane: "2", School: "Linus", Split: "00:02.0", Time: "06:02.0"},
			{Place: "", Lane: "3", School: "Lucy"},
		},
	}}
	path := filepath.Join(t.TempDir(), "r.json")
	if err := Write(path, meta, races, publish.Ledger{1: {Revision: "r1", PublishedAt: publishedAt}}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	var places []string
	for _, res := range f.Races[0].Results {
		places = append(places, res.Place)
	}
	if want := []string{"1", "EXH", ""}; !reflect.DeepEqual(places, want) {
		t.Errorf("places = %q, want %q", places, want)
	}
	checkContract(t, "Write() with a carried-forward exhibition row", data)
}

func TestWrite_FormerNames(t *testing.T) {
	races := []publish.PublishableRace{{
		RaceNumber: 1, Title: "Race 1 - W-2x", WinningTime: "06:00.0",
		Lanes:       map[int]store.ScheduleEntry{1: {SchoolName: "Snoopy High"}},
		FormerNames: map[int]string{1: "Beagle High"},
		Rows:        []publish.Row{{Place: "1", Lane: "1", School: "Snoopy High", FormerName: "Beagle High", Time: "06:00.0"}},
	}}
	path := filepath.Join(t.TempDir(), "r.json")
	if err := Write(path, meta, races, publish.Ledger{1: {Revision: "r1", PublishedAt: publishedAt}}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	if f.Races[0].Lanes["1"].FormerName != "Beagle High" || f.Races[0].Results[0].FormerName != "Beagle High" {
		t.Errorf("race = %+v", f.Races[0])
	}
	// A carried-forward row keeps its former name.
	pub, err := Read(path)
	if err != nil || pub.Rows[1][0].FormerName != "Beagle High" {
		t.Errorf("Read() rows = %+v, %v", pub.Rows[1], err)
	}
	checkContract(t, "Write() with former names", data)
}

func TestWrite_CancelledRace(t *testing.T) {
	races := []publish.PublishableRace{{
		RaceNumber: 3, Title: "Race 3 - M-8+ - Final", BoatClass: "M-8+", FlightInfo: "Final",
		Cancelled: &store.Cancellation{Reason: store.CancelOther, Note: "Course blocked", At: publishedAt},
		Lanes:     map[int]store.ScheduleEntry{1: {SchoolName: "Snoopy"}, 2: {SchoolName: "Linus"}},
		Rows:      []publish.Row{},
	}}
	path := filepath.Join(t.TempDir(), "r.json")
	if err := Write(path, meta, races, publish.Ledger{3: {Revision: "r3", PublishedAt: publishedAt}}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	r := f.Races[0]
	if r.Cancelled == nil || r.Cancelled.Reason != "other" || r.Cancelled.Note != "Course blocked" ||
		len(r.Results) != 0 || len(r.Lanes) != 2 || r.Status != "" || r.ApprovedAt != nil {
		t.Errorf("race = %+v, want cancelled with its lanes and no results", r)
	}
	checkContract(t, "Write() with a cancelled race", data)

	pub, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := pub.Cancelled[3]; !ok || c.Reason != "other" || c.Note != "Course blocked" || len(pub.Rows[3]) != 0 {
		t.Errorf("Read() cancelled = %+v, rows = %v", pub.Cancelled, pub.Rows[3])
	}
}
