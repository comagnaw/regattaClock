package regatta

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/comagnaw/regattaClock/internal/common"
	"github.com/comagnaw/regattaClock/internal/hsc"
)

// A regatta written to a replay folder downloads back as it was, so a
// scenario made from a draft's own download shows no changes until edited.
func TestReplayRoundTrip(t *testing.T) {
	loc, _ := time.LoadLocation("US/Eastern")
	reg := hsc.Regatta{Name: "Replay Regatta", Date: time.Date(2026, 4, 11, 0, 0, 0, 0, loc), Days: 2,
		Venue: "Occoquan Reservoir, Fairfax Station, VA", Host: "VASRA",
		Events: []hsc.Event{
			{ID: 1, Title: "Women's Junior Single", Class: "W-Jr-1x", Sequence: 1, Entries: []hsc.Entry{
				{ID: 11, EventID: 1, School: "Lakeside Crew", Stroke: "A. Stone", Boat: "A", Crew: []int{7}},
				{ID: 12, EventID: 1, School: "Hillview", Stroke: "Rivers", Scratched: true},
			}},
			{ID: 2, Title: "Men's Double", Class: "M-2x", Sequence: 2, Entries: []hsc.Entry{
				{ID: 21, EventID: 2, School: "Lakeside Crew", Stroke: "D. Brook", Crew: []int{7, 8}},
			}},
		}}
	// What a draft file holds: through JSON, the zone kept only as an offset.
	raw, _ := json.Marshal(reg)
	var saved hsc.Regatta
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "regatta.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := downloadRegatta(context.Background(), replayRC{dir}, "10051", nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &hsc.File{Regatta: saved}
	if changes := f.Changes(got); len(changes) != 0 {
		t.Errorf("round trip changed: %+v", changes)
	}
	if !got.Date.Equal(saved.Date) || got.Venue != saved.Venue || got.Host != saved.Host || got.Days != 2 {
		t.Errorf("regatta details = %+v", got)
	}
	if !reflect.DeepEqual(got.Events[0].Entries[0].Crew, []int{7}) {
		t.Errorf("crew = %v", got.Events[0].Entries[0].Crew)
	}
}

// With the replay folder set, the HSC's client is the replay, needing no
// sign-in.
func TestReplayClient(t *testing.T) {
	t.Setenv(HSCReplayEnv, t.TempDir())
	c, err := newHSCClient()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.(replayRC); !ok {
		t.Errorf("client = %T, want the replay", c)
	}
}

// In replay mode the HSC keeps its drafts apart from the real ones: its own
// drafts folder (inside the replay folder until one is chosen) and its own
// last draft.
func TestReplayKeepsDraftsApart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(HSCReplayEnv, dir)
	r := openHSC(t, &fakeRC{}) // sets the real drafts folder and none for replay
	v := r.heatSheet
	if got := v.draftsFolder(); got != filepath.Join(dir, "drafts") {
		t.Errorf("drafts folder = %q, want the replay's", got)
	}
	if hscKey(common.PrefHSCDraftPath) == common.PrefHSCDraftPath {
		t.Error("replay shares the real last-draft setting")
	}
	t.Setenv(HSCReplayEnv, "")
	if v.draftsFolder() == filepath.Join(dir, "drafts") {
		t.Error("a real session uses the replay's drafts folder")
	}
}
