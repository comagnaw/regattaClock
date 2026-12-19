package regatta

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/publish"
	"github.com/comagnaw/regattaClock/internal/publish/destinations"
	"github.com/comagnaw/regattaClock/internal/publish/spreadsheet"
	"github.com/comagnaw/regattaClock/internal/uitheme"
)

var publishNow = time.Date(2026, 10, 2, 10, 0, 0, 0, time.UTC)

func approvedFinish(key string) *store.FinishLog {
	fin := &store.FinishLog{Races: map[int]store.RaceResult{
		1: {RaceNumber: 1, WinningTime: "06:00.0", Approved: true, Rows: []store.LapRow{
			{Lane: 1, Place: "1", Split: "03:00.0", Time: "06:00.0"},
			{Lane: 2, Place: "2", Split: "03:02.0", Time: "06:04.0"},
		}},
		2: {RaceNumber: 2, WinningTime: "05:00.0"}, // saved, not approved
	}}
	fin.RegattaKey = key
	return fin
}

// startedPublisher starts a session as id on twoRaceSchedule with race 1
// approved and race 2 saved-but-unapproved in the primary finish.json.
func startedPublisher(t *testing.T, id string) *Regatta {
	t.Helper()
	sch := twoRaceSchedule()
	root := seedRegatta(t, sch)
	if err := store.SaveFinish(timerSession(t, "pft", root), approvedFinish(store.RegattaKey(sch.Name, sch.Date))); err != nil {
		t.Fatal(err)
	}
	app := test.NewTempApp(t)
	r := NewTimer(app)
	stopWatch(t, r)
	r.startSession(timerSession(t, id, root), sch)
	return r
}

func TestPublishButton_PrimaryFinishTimerOnly(t *testing.T) {
	if r := startedPublisher(t, "pft"); r.rows[1].publishBtn == nil {
		t.Error("pft row has no Publish button")
	}
	for _, id := range []string{"sft", "pst", "awd"} {
		r := startedPublisher(t, id)
		if r.rows[1].publishBtn != nil {
			t.Errorf("%s row has a Publish button, want only the primary finish timer", id)
		}
	}
}

func TestPublishButton_StateFollowsApprovalAndLedger(t *testing.T) {
	r := startedPublisher(t, "pft")

	if b := r.rows[1].publishBtn; b.Disabled() || b.Text != common.PublishButtonText {
		t.Errorf("approved, unpublished: %q disabled=%v, want enabled Publish", b.Text, b.Disabled())
	}
	if r.rows[1].publishInk.Theme != uitheme.ActionText {
		t.Error("approved, unpublished: Publish should be drawn in the needs-action amber")
	}
	if b := r.rows[2].publishBtn; !b.Disabled() {
		t.Error("unapproved race: Publish enabled, want disabled")
	}
	if r.rows[2].publishInk.Theme != uitheme.LiveText {
		t.Error("unapproved race: Publish should keep the theme's text")
	}

	rev := r.raceRevision(1, r.finishLog.Races[1])
	r.applyLedger(store.DestinationSpreadsheet, spreadsheet.Ledger{1: {Revision: rev}})
	if b := r.rows[1].publishBtn; b.Text != common.PublishedButtonText || b.Disabled() || r.rows[1].publishInk.Theme != uitheme.LiveText {
		t.Errorf("published, current: %q disabled=%v, want a clickable Published in the theme's text", b.Text, b.Disabled())
	}

	r.applyLedger(store.DestinationSpreadsheet, spreadsheet.Ledger{1: {Revision: "an-older-rev"}})
	if b := r.rows[1].publishBtn; b.Text != common.RepublishButtonText || r.rows[1].publishInk.Theme != uitheme.ActionText {
		t.Errorf("published, stale: %q, want Re-publish in the needs-action amber", b.Text)
	}
	if b := r.rows[1].publishBtn; b.Importance == widget.HighImportance {
		t.Error("Re-publish should no longer be a filled (High importance) button")
	}

	r.setPublishing(true)
	if !r.rows[1].publishBtn.Disabled() {
		t.Error("Publish enabled while a publish is in flight")
	}
}

func TestDerivePublishState(t *testing.T) {
	tests := []struct {
		name                  string
		canPublish, published bool
		rev, publishedRev     string
		want                  publishState
	}{
		{"unapproved", false, false, "", "", publishState{label: common.PublishButtonText}},
		{"unapproved but published", false, true, "", "r1", publishState{label: common.PublishedButtonText}},
		{"approved new", true, false, "r1", "", publishState{label: common.PublishButtonText, enabled: true, needsAction: true}},
		{"approved current", true, true, "r1", "r1", publishState{label: common.PublishedButtonText, enabled: true}},
		{"approved stale", true, true, "r2", "r1", publishState{label: common.RepublishButtonText, enabled: true, needsAction: true}},
	}
	for _, tt := range tests {
		if got := derivePublishState(tt.canPublish, tt.rev, tt.publishedRev, tt.published); got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func publishViews(fin *store.FinishLog) (skeleton, approved []publish.PublishableRace) {
	sch := twoRaceSchedule()
	return publish.ScheduleView(sch), publish.BuildView(sch, fin)
}

func TestMergePublished(t *testing.T) {
	fin := approvedFinish("k")
	skeleton, approved := publishViews(fin)
	earlier := publishNow.Add(-time.Hour)

	t.Run("first publish fills only that race", func(t *testing.T) {
		races, ledger := mergePublished(1, skeleton, approved, spreadsheet.Published{}, publishNow)
		if len(races) != 2 || len(races[0].Rows) != 2 || races[1].Rows != nil {
			t.Fatalf("races = %+v", races)
		}
		if e := ledger[1]; e.Revision != approved[0].Revision || !e.PublishedAt.Equal(publishNow) || len(ledger) != 1 {
			t.Errorf("ledger = %+v", ledger)
		}
	})

	t.Run("unchanged republish keeps publishedAt", func(t *testing.T) {
		prev := spreadsheet.Published{Ledger: spreadsheet.Ledger{1: {Revision: approved[0].Revision, PublishedAt: earlier}}}
		_, ledger := mergePublished(1, skeleton, approved, prev, publishNow)
		if !ledger[1].PublishedAt.Equal(earlier) {
			t.Errorf("PublishedAt = %v, want the original %v", ledger[1].PublishedAt, earlier)
		}
	})

	t.Run("stale ledger race refreshed alongside", func(t *testing.T) {
		prev := spreadsheet.Published{Ledger: spreadsheet.Ledger{1: {Revision: "old", PublishedAt: earlier}}}
		_, ledger := mergePublished(2, skeleton, approved, prev, publishNow)
		if e := ledger[1]; e.Revision != approved[0].Revision || !e.PublishedAt.Equal(publishNow) {
			t.Errorf("ledger[1] = %+v, want re-stamped to the current revision", e)
		}
		if _, ok := ledger[2]; ok {
			t.Error("unapproved race 2 entered the ledger")
		}
	})

	t.Run("un-approved ledger race carried forward", func(t *testing.T) {
		kept := []publish.Row{{Lane: "1", Place: "1", Time: "05:00.0"}}
		prev := spreadsheet.Published{
			Ledger: spreadsheet.Ledger{2: {Revision: "r2", PublishedAt: earlier}},
			Rows:   map[int][]publish.Row{2: kept},
		}
		races, ledger := mergePublished(1, skeleton, approved, prev, publishNow)
		if len(races[1].Rows) != 1 || races[1].Rows[0] != kept[0] {
			t.Errorf("race 2 rows = %+v, want the previously published rows", races[1].Rows)
		}
		if ledger[2].Revision != "r2" {
			t.Errorf("ledger[2] = %+v, want kept as published", ledger[2])
		}
	})
}

func TestPublishResults_WritesAndRereads(t *testing.T) {
	skeleton, approved := publishViews(approvedFinish("k"))
	path := filepath.Join(t.TempDir(), spreadsheet.FileName("Lock Test", "2026-10-02"))
	meta := spreadsheet.Meta{Name: "Lock Test", Date: "2026-10-02", RegattaKey: "k"}

	ledger, err := publishResults(spreadsheet.Destination{}, path, 1, meta, skeleton, approved, publishNow)
	if err != nil {
		t.Fatalf("publishResults() error = %v", err)
	}
	got, err := spreadsheet.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ledger[1].Revision != ledger[1].Revision || len(got.Rows[1]) != 2 {
		t.Errorf("read back %+v, want race 1 published", got)
	}
}

func TestPublishResults_ForeignWorkbookUntouched(t *testing.T) {
	skeleton, approved := publishViews(approvedFinish("k"))
	path := filepath.Join(t.TempDir(), spreadsheet.FileName("Lock Test", "2026-10-02"))
	if err := os.WriteFile(path, []byte("not ours"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := publishResults(spreadsheet.Destination{}, path, 1, spreadsheet.Meta{}, skeleton, approved, publishNow)
	if err == nil {
		t.Fatal("publishResults() over a foreign file succeeded")
	}
	if data, _ := os.ReadFile(path); string(data) != "not ours" {
		t.Error("foreign file was overwritten")
	}
}

func TestPublishErrorMessage(t *testing.T) {
	if got := publishErrorMessage("r.xlsx", spreadsheet.ErrLocked); got == spreadsheet.ErrLocked.Error() {
		t.Errorf("locked message = %q, want the close-and-retry copy", got)
	}
	if got := publishErrorMessage("r.json", fmt.Errorf("r.json: %w", publish.ErrArchive)); got != fmt.Sprintf(common.PublishArchiveFormat, "r.json") {
		t.Errorf("archive message = %q, want the past-results archive copy", got)
	}
	if got := publishErrorMessage("r.xlsx", errors.New("boom")); got != "boom" {
		t.Errorf("default message = %q", got)
	}
}

func TestPublishResults_OtherRegattasWorkbookRefused(t *testing.T) {
	skeleton, approved := publishViews(approvedFinish("k"))
	path := filepath.Join(t.TempDir(), spreadsheet.FileName("Lock Test", "2026-10-02"))
	lastYear := spreadsheet.Meta{Name: "Lock Test", RegattaKey: "last-year"}
	if _, err := publishResults(spreadsheet.Destination{}, path, 1, lastYear, skeleton, approved, publishNow); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	thisYear := spreadsheet.Meta{Name: "Lock Test", RegattaKey: "this-year"}
	_, err := publishResults(spreadsheet.Destination{}, path, 1, thisYear, skeleton, approved, publishNow)
	if !errors.Is(err, spreadsheet.ErrOtherRegatta) {
		t.Fatalf("publishResults() error = %v, want ErrOtherRegatta", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("the other regatta's workbook was rewritten")
	}
}

// startedPublisherWith starts a pft session whose finish.json (for sch)
// records resultsDir, with this machine's last-used folder set to lastUsed.
func startedPublisherWith(t *testing.T, sch *store.Schedule, root, resultsDir, lastUsed string) *Regatta {
	t.Helper()
	fin := approvedFinish(store.RegattaKey(sch.Name, sch.Date))
	fin.ResultsDir = resultsDir
	if err := store.SaveFinish(timerSession(t, "pft", root), fin); err != nil {
		t.Fatal(err)
	}
	app := test.NewTempApp(t)
	app.Preferences().SetString(common.PrefResultsDir, lastUsed)
	r := NewTimer(app)
	stopWatch(t, r)
	r.startSession(timerSession(t, "pft", root), sch)
	quiescePublisher(t, r)
	return r
}

// TestResultsDir_NewRegattaDoesNotInheritLastUsedFolder is the guard: a
// regatta with no folder recorded in finish.json must not publish to this
// machine's last-used folder (likely the previous regatta's) until the PFT
// confirms it.
func TestResultsDir_NewRegattaDoesNotInheritLastUsedFolder(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedPublisherWith(t, sch, seedRegatta(t, sch), "", t.TempDir())

	if got := r.resultsPath(store.DestinationSpreadsheet); got != "" {
		t.Errorf("resultsPath() = %q, want none until this regatta's folder is confirmed", got)
	}
}

func TestResultsDir_SavedFolderWinsOverLastUsed(t *testing.T) {
	sch := twoRaceSchedule()
	saved := t.TempDir()
	r := startedPublisherWith(t, sch, seedRegatta(t, sch), saved, t.TempDir())

	if got := r.resultsDir(store.DestinationSpreadsheet); got != saved {
		t.Errorf("resultsDir() = %q, want the folder saved in finish.json %q", got, saved)
	}
}

func TestResultsDir_UnreachableSavedFolderIsNotUsed(t *testing.T) {
	sch := twoRaceSchedule()
	gone := filepath.Join(t.TempDir(), "unplugged")
	r := startedPublisherWith(t, sch, seedRegatta(t, sch), gone, t.TempDir())

	if got := r.resultsPath(store.DestinationSpreadsheet); got != "" {
		t.Errorf("resultsPath() = %q, want none for an unreachable folder", got)
	}
	if got := r.savedResultsDir(store.DestinationSpreadsheet); got != gone {
		t.Errorf("savedResultsDir() = %q, want it kept (the drive may come back)", got)
	}
}

func TestResultsDir_NewRegattaDropsPreviousRegattasFolder(t *testing.T) {
	prev := twoRaceSchedule()
	root := seedRegatta(t, prev)
	fin := approvedFinish(store.RegattaKey(prev.Name, prev.Date))
	fin.ResultsDir = t.TempDir()
	if err := store.SaveFinish(timerSession(t, "pft", root), fin); err != nil {
		t.Fatal(err)
	}

	next := twoRaceSchedule()
	next.Date = "2027-10-01" // next year's running, same name
	if err := store.SaveSchedule(timerSession(t, "rd", root), next); err != nil {
		t.Fatal(err)
	}
	app := test.NewTempApp(t)
	r := NewTimer(app)
	stopWatch(t, r)
	r.startSession(timerSession(t, "pft", root), next)

	if got := r.savedResultsDir(store.DestinationSpreadsheet); got != "" {
		t.Errorf("savedResultsDir() = %q, want none - the previous regatta's finish.json was set aside", got)
	}
}

func TestSetResultsDir_RecordsForThisRegatta(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedPublisherWith(t, sch, seedRegatta(t, sch), "", "")
	dir := t.TempDir()

	if !r.setResultsDir(store.DestinationSpreadsheet, dir) {
		t.Fatal("setResultsDir() = false")
	}
	if r.finishLog.PublishDir(store.DestinationSpreadsheet) != dir || r.resultsDir(store.DestinationSpreadsheet) != dir {
		t.Errorf("finishLog spreadsheet folder = %q, want %q", r.finishLog.PublishDir(store.DestinationSpreadsheet), dir)
	}
	if got := r.App.Preferences().String(common.PrefResultsDir); got != dir {
		t.Errorf("last-used folder = %q, want %q", got, dir)
	}
}

func TestSetResultsDir_RefusedWhileWritesBlocked(t *testing.T) {
	sch := twoRaceSchedule()
	r := startedPublisherWith(t, sch, seedRegatta(t, sch), "", "")
	r.writesBlocked = true

	if r.setResultsDir(store.DestinationSpreadsheet, t.TempDir()) || r.finishLog.PublishDir(store.DestinationSpreadsheet) != "" {
		t.Error("setResultsDir() recorded a folder while finish.json writes are blocked")
	}
}

// startedMultiPublisher starts a pft session whose finish.json enables kinds,
// each with its own fresh folder. Returns the folders by kind.
func startedMultiPublisher(t *testing.T, kinds ...string) (*Regatta, map[string]string) {
	t.Helper()
	sch := twoRaceSchedule()
	root := seedRegatta(t, sch)
	fin := approvedFinish(store.RegattaKey(sch.Name, sch.Date))
	dirs := map[string]string{}
	fin.SetPublishDestinations(kinds)
	for _, k := range kinds {
		dirs[k] = t.TempDir()
		fin.SetPublishDir(k, dirs[k])
	}
	if err := store.SaveFinish(timerSession(t, "pft", root), fin); err != nil {
		t.Fatal(err)
	}
	app := test.NewTempApp(t)
	r := NewTimer(app)
	stopWatch(t, r)
	r.startSession(timerSession(t, "pft", root), sch)
	quiescePublisher(t, r)
	return r, dirs
}

func publishAndWait(t *testing.T, r *Regatta, n int) {
	t.Helper()
	r.publishRace(n)
	stopWithTimeout(t, r.publishes.Wait)
}

func TestPublishRace_FansOutToEveryDestination(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationSpreadsheet, store.DestinationWebJSON)
	publishAndWait(t, r, 1)

	for _, kind := range []string{store.DestinationSpreadsheet, store.DestinationWebJSON} {
		k, _ := destinations.ByID(kind)
		pub, err := k.New().Read(r.resultsPath(kind))
		if err != nil || len(pub.Rows[1]) != 2 {
			t.Errorf("%s: read back %+v, %v; want race 1 published", kind, pub, err)
		}
	}
	if b := r.rows[1].publishBtn; b.Text != common.PublishedButtonText {
		t.Errorf("button = %q, want Published once every destination has it", b.Text)
	}
}

func TestPublishRace_OneDestinationFailingStillWritesTheOther(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationSpreadsheet, store.DestinationWebJSON)
	workbook := r.resultsPath(store.DestinationSpreadsheet)
	if err := os.WriteFile(workbook, []byte("not ours"), 0o644); err != nil {
		t.Fatal(err)
	}

	publishAndWait(t, r, 1)

	if data, _ := os.ReadFile(workbook); string(data) != "not ours" {
		t.Error("the foreign workbook was overwritten")
	}
	k, _ := destinations.ByID(store.DestinationWebJSON)
	if pub, err := k.New().Read(r.resultsPath(store.DestinationWebJSON)); err != nil || len(pub.Ledger) != 1 {
		t.Errorf("web results = %+v, %v; want race 1 published despite the workbook failure", pub, err)
	}
	if _, ok := r.publishedLedgers[store.DestinationWebJSON][1]; !ok {
		t.Error("web results ledger not recorded after a partial failure")
	}
	if b := r.rows[1].publishBtn; b.Text != common.RepublishButtonText {
		t.Errorf("button = %q, want Re-publish while one destination lags", b.Text)
	}
}

func TestPublishedRev_CombinesDestinations(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationSpreadsheet, store.DestinationWebJSON)
	ss, wj := store.DestinationSpreadsheet, store.DestinationWebJSON

	if _, ok := r.publishedRev(1); ok {
		t.Error("published before any destination has it")
	}
	r.applyLedger(ss, publish.Ledger{1: {Revision: "r1"}})
	if rev, ok := r.publishedRev(1); !ok || rev != "" {
		t.Errorf("one of two = (%q, %v), want published-but-stale", rev, ok)
	}
	r.applyLedger(wj, publish.Ledger{1: {Revision: "r0"}})
	if rev, ok := r.publishedRev(1); !ok || rev != "" {
		t.Errorf("disagreeing = (%q, %v), want published-but-stale", rev, ok)
	}
	r.applyLedger(wj, publish.Ledger{1: {Revision: "r1"}})
	if rev, ok := r.publishedRev(1); !ok || rev != "r1" {
		t.Errorf("agreeing = (%q, %v), want (r1, true)", rev, ok)
	}
}

func TestPublishRace_UnavailableDestinationReportedNotWritten(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationRegattaCentral, store.DestinationWebJSON)
	publishAndWait(t, r, 1)

	if _, ok := r.publishedLedgers[store.DestinationWebJSON][1]; !ok {
		t.Error("web results not published alongside an unavailable destination")
	}
	// The unavailable kind does not count against "Published".
	if b := r.rows[1].publishBtn; b.Text != common.PublishedButtonText {
		t.Errorf("button = %q, want Published", b.Text)
	}
}

func TestSetResultsDir_NewKindKeepsLegacyWorkbookFolder(t *testing.T) {
	sch := twoRaceSchedule()
	legacy := t.TempDir()
	r := startedPublisherWith(t, sch, seedRegatta(t, sch), legacy, "")
	web := t.TempDir()

	if !r.setResultsDir(store.DestinationWebJSON, web) {
		t.Fatal("setResultsDir(webjson) = false")
	}
	if got := r.resultsDir(store.DestinationSpreadsheet); got != legacy {
		t.Errorf("workbook folder = %q, want the legacy %q kept", got, legacy)
	}
	if got := r.resultsDir(store.DestinationWebJSON); got != web {
		t.Errorf("web folder = %q, want %q", got, web)
	}
	if got := r.App.Preferences().String(resultsDirPref(store.DestinationWebJSON)); got != web {
		t.Errorf("web last-used folder = %q, want %q", got, web)
	}
	if got := r.App.Preferences().String(common.PrefResultsDir); got == web {
		t.Error("web folder overwrote the workbook's last-used preference")
	}
}

func readWeb(t *testing.T, r *Regatta) publish.Published {
	t.Helper()
	k, _ := destinations.ByID(store.DestinationWebJSON)
	pub, err := k.New().Read(r.resultsPath(store.DestinationWebJSON))
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

func publishScheduleAndWait(t *testing.T, r *Regatta) {
	t.Helper()
	r.publishSchedule()
	stopWithTimeout(t, r.publishes.Wait)
}

func TestPublishSchedule_WritesScheduleDestinationsOnly(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationSpreadsheet, store.DestinationWebJSON, store.DestinationRegattaCentral)
	if r.publishScheduleBtn == nil || r.publishScheduleBtn.Disabled() {
		t.Fatal("Publish Schedule missing or disabled for the primary finish timer")
	}
	publishScheduleAndWait(t, r)

	if pub := readWeb(t, r); !pub.Exists || len(pub.Ledger) != 0 {
		t.Errorf("web results = %+v; want the schedule written with no race published", pub)
	}
	if _, err := os.Stat(r.resultsPath(store.DestinationSpreadsheet)); err != nil {
		t.Errorf("workbook not written: %v", err)
	}
	// Nothing was published, so no race's button claims it was.
	if b := r.rows[1].publishBtn; b.Text != common.PublishButtonText {
		t.Errorf("race 1 button = %q, want Publish", b.Text)
	}
}

func TestPublishSchedule_KeepsPublishedResults(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationWebJSON)
	publishAndWait(t, r, 1)
	publishScheduleAndWait(t, r)

	pub := readWeb(t, r)
	if _, ok := pub.Ledger[1]; !ok || len(pub.Rows[1]) != 2 {
		t.Errorf("race 1 after Publish Schedule = %+v; want its published results kept", pub)
	}
	if b := r.rows[1].publishBtn; b.Text != common.PublishedButtonText {
		t.Errorf("race 1 button = %q, want Published", b.Text)
	}
}

func TestScheduleRefresh_OfferedOnlyOnceTheScheduleIsPublished(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationWebJSON)

	r.noteScheduleChangeForPublish(true)
	if r.scheduleRefreshPending || r.scheduleRefreshBanner.root.Visible() {
		t.Fatal("refresh offered before anything was published")
	}

	publishScheduleAndWait(t, r)
	r.noteScheduleChangeForPublish(false)
	if r.scheduleRefreshPending {
		t.Error("refresh offered without a schedule change")
	}
	r.noteScheduleChangeForPublish(true)
	if !r.scheduleRefreshPending || !r.scheduleRefreshBanner.root.Visible() {
		t.Fatal("refresh not offered after the published schedule changed")
	}

	// The one click answers it.
	publishScheduleAndWait(t, r)
	if r.scheduleRefreshPending || r.scheduleRefreshBanner.root.Visible() {
		t.Error("refresh still offered after the schedule was republished")
	}
}

func TestPublishSchedule_PrimaryFinishTimerOnly(t *testing.T) {
	sch := twoRaceSchedule()
	root := seedRegatta(t, sch)
	app := test.NewTempApp(t)
	r := NewTimer(app)
	stopWatch(t, r)
	r.startSession(timerSession(t, "sft", root), sch)
	quiescePublisher(t, r)
	if r.publishScheduleBtn != nil {
		t.Error("Publish Schedule shown to the secondary finish timer")
	}
}

func TestRaceNote_RecordedAndRepublished(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationWebJSON)
	if b := r.rows[1].noteBtn; b == nil || b.Disabled() {
		t.Fatal("Note button missing or disabled on an approved race")
	}
	if b := r.rows[2].noteBtn; !b.Disabled() {
		t.Error("Note button enabled on a race without an approved result")
	}
	publishAndWait(t, r, 1)

	if !r.setRaceNote(1, "  Restarted after equipment failure  ") {
		t.Fatal("setRaceNote() not recorded")
	}
	saved, err := store.LoadFinish(r.session)
	if err != nil || saved.Races[1].Note != "Restarted after equipment failure" {
		t.Fatalf("finish.json note = %q, %v", saved.Races[1].Note, err)
	}
	if b := r.rows[1].publishBtn; b.Text != common.RepublishButtonText {
		t.Errorf("publish button = %q, want Re-publish after the note changed", b.Text)
	}
	if b := r.rows[1].noteBtn; b.Text != common.RaceNoteSetButtonText {
		t.Errorf("note button = %q, want it marked", b.Text)
	}
	publishAndWait(t, r, 1)
	data, _ := os.ReadFile(r.resultsPath(store.DestinationWebJSON))
	if !strings.Contains(string(data), "Restarted after equipment failure") {
		t.Errorf("published file has no note:\n%s", data)
	}
}

func writeSchoolList(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "schools.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The school list names schools in the web results only; the workbook keeps
// the Heat Sheet's names.
func TestSchoolList_WebResultsOnly(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationSpreadsheet, store.DestinationWebJSON)
	list := writeSchoolList(t, `{"schools": {"Alpha Academy": ["A"]},
	  "renamed": {"Alpha Academy": [{"name": "Old Alpha", "until": "2030-07-01"}]}}`)
	if !r.setSchoolList(list) {
		t.Fatal("setSchoolList() not recorded")
	}
	if saved, err := store.LoadFinish(r.session); err != nil || saved.SchoolList() != list {
		t.Fatalf("finish.json school list = %q, %v", saved.SchoolList(), err)
	}
	publishAndWait(t, r, 1)

	web, _ := os.ReadFile(r.resultsPath(store.DestinationWebJSON))
	if !strings.Contains(string(web), `"school": "Alpha Academy"`) || !strings.Contains(string(web), `"formerName": "Old Alpha"`) {
		t.Errorf("web results do not use the school list:\n%s", web)
	}
	k, _ := destinations.ByID(store.DestinationSpreadsheet)
	pub, err := k.New().Read(r.resultsPath(store.DestinationSpreadsheet))
	if err != nil || len(pub.Rows[1]) == 0 {
		t.Fatalf("workbook = %+v, %v", pub, err)
	}
	for _, row := range pub.Rows[1] {
		if row.School == "Alpha Academy" {
			t.Error("the workbook used the school list")
		}
	}
	// Published under the school list's names, the race is still Published.
	if b := r.rows[1].publishBtn; b.Text != common.PublishedButtonText {
		t.Errorf("button = %q, want Published", b.Text)
	}
}

func TestSchoolList_UnloadableSkipsWebResults(t *testing.T) {
	r, _ := startedMultiPublisher(t, store.DestinationSpreadsheet, store.DestinationWebJSON)
	list := writeSchoolList(t, `{"schools": {"Alpha Academy": []}}`)
	if !r.setSchoolList(list) {
		t.Fatal("setSchoolList() not recorded")
	}
	if err := os.WriteFile(list, []byte("not a list"), 0o644); err != nil {
		t.Fatal(err)
	}
	publishAndWait(t, r, 1)

	if _, err := os.Stat(r.resultsPath(store.DestinationWebJSON)); err == nil {
		t.Error("web results written without a usable school list")
	}
	if _, err := os.Stat(r.resultsPath(store.DestinationSpreadsheet)); err != nil {
		t.Errorf("workbook not written: %v", err)
	}
}
