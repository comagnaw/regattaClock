package regatta

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/hsc"
)

// Replay mode, for testing the HSC without RegattaCentral: with
// REGATTACLOCK_HSC_REPLAY set to a folder, the HSC "downloads" the regatta
// in that folder's regatta.json - the form a draft file keeps its download
// in - instead of calling RegattaCentral. Edit the file between checks to
// play late entries, scratches and crew changes against a draft. No sign-in
// is needed and any regatta id is answered. A developer's switch: staff
// never set it.

// HSCReplayEnv names the replay folder.
const HSCReplayEnv = "REGATTACLOCK_HSC_REPLAY"

// replayDir is the replay folder, or "" when RegattaCentral is called.
func replayDir() string { return strings.TrimSpace(os.Getenv(HSCReplayEnv)) }

// hscKey is a preference key as replay mode keeps it: apart from the real
// one, so a replay session never opens, or saves into, the HSC's real
// drafts, and a real session never reopens a replayed draft.
func hscKey(key string) string {
	if replayDir() != "" {
		return key + ".Replay"
	}
	return key
}

// regattaFolder is the open regatta's folder - its draft's, or the one
// New Regatta... chose before its first download - where its draft,
// versions and exports are kept. One folder holds one regatta. In replay
// mode with none chosen it is a drafts folder inside the replay folder, so
// a replayed download never lands among the real drafts.
func (v *hscView) regattaFolder() string {
	if v.file != nil && v.filePath != "" {
		return filepath.Dir(v.filePath)
	}
	if v.folder != "" {
		return v.folder
	}
	if dir := replayDir(); dir != "" {
		drafts := filepath.Join(dir, "drafts")
		if err := os.MkdirAll(drafts, 0o700); err == nil {
			return drafts
		}
	}
	return ""
}

// replayRC answers the HSC's RegattaCentral calls from a folder.
type replayRC struct{ dir string }

func (replayRC) Token(context.Context) (string, error) { return "replay", nil }

// load reads the folder's regatta afresh, so edits show at the next check.
func (r replayRC) load() (hsc.Regatta, error) {
	raw, err := os.ReadFile(filepath.Join(r.dir, "regatta.json"))
	if err != nil {
		return hsc.Regatta{}, fmt.Errorf("replay: %w", err)
	}
	var reg hsc.Regatta
	if err := json.Unmarshal(raw, &reg); err != nil {
		return hsc.Regatta{}, fmt.Errorf("replay: regatta.json: %w", err)
	}
	return reg, nil
}

// Bulk is the regatta as RegattaCentral's bulk response: its name, dates,
// venue, host, events and schools.
func (r replayRC) Bulk(context.Context, string) (json.RawMessage, error) {
	reg, err := r.load()
	if err != nil {
		return nil, err
	}
	type event struct {
		ID       int    `json:"eventId"`
		Title    string `json:"title"`
		Sequence int    `json:"sequence"`
	}
	type org struct {
		ID   int    `json:"organizationId"`
		Name string `json:"name"`
	}
	var b struct {
		Data struct {
			Name         string  `json:"name"`
			Timezone     string  `json:"timezone"`
			PrimaryHost  string  `json:"primaryHost"`
			RegattaDates []int64 `json:"regattaDates"`
			Venue        struct {
				Name string `json:"name"`
			} `json:"venue"`
			Events        []event `json:"events"`
			Organizations []org   `json:"organizations"`
		} `json:"data"`
	}
	b.Data.Name, b.Data.PrimaryHost = reg.Name, reg.Host
	b.Data.Venue.Name = reg.Venue
	if !reg.Date.IsZero() {
		b.Data.Timezone = zoneName(reg.Date)
		for d := 0; d < max(reg.Days, 1); d++ {
			b.Data.RegattaDates = append(b.Data.RegattaDates, reg.Date.AddDate(0, 0, d).UnixMilli())
		}
	}
	for _, ev := range reg.Events {
		title := ev.Title
		if title == "" {
			title = ev.Class
		}
		b.Data.Events = append(b.Data.Events, event{ev.ID, title, ev.Sequence})
	}
	for name, id := range replayOrgs(reg) {
		b.Data.Organizations = append(b.Data.Organizations, org{id, name})
	}
	sort.Slice(b.Data.Organizations, func(i, j int) bool { return b.Data.Organizations[i].ID < b.Data.Organizations[j].ID })
	return json.Marshal(b)
}

// EventEntries is one event's entries as RegattaCentral returns them.
func (r replayRC) EventEntries(_ context.Context, _, eventID string) (json.RawMessage, error) {
	reg, err := r.load()
	if err != nil {
		return nil, err
	}
	id, _ := strconv.Atoi(eventID)
	orgs := replayOrgs(reg)
	type participant struct {
		ID   int    `json:"participantId"`
		Type string `json:"type"`
	}
	type entry struct {
		ID           int           `json:"entryId"`
		EventID      int           `json:"eventId"`
		Organization int           `json:"organizationId"`
		Label        string        `json:"entryLabel"`
		StatusCode   string        `json:"statusCode,omitempty"`
		Seed         string        `json:"seed,omitempty"`
		Participants []participant `json:"entryParticipants,omitempty"`
	}
	var out struct {
		Data []entry `json:"data"`
	}
	out.Data = []entry{}
	for _, ev := range reg.Events {
		for _, e := range ev.Entries {
			if e.EventID != id && !(e.EventID == 0 && ev.ID == id) {
				continue
			}
			x := entry{ID: e.ID, EventID: id, Organization: orgs[e.School], Label: replayLabel(e.Stroke), Seed: e.Boat}
			if e.Scratched {
				x.StatusCode = "SCR"
			}
			for _, p := range e.Crew {
				x.Participants = append(x.Participants, participant{p, "rower"})
			}
			out.Data = append(out.Data, x)
		}
	}
	return json.Marshal(out)
}

// replayOrgs numbers the regatta's schools, in name order.
func replayOrgs(reg hsc.Regatta) map[string]int {
	var names []string
	seen := map[string]bool{}
	for _, ev := range reg.Events {
		for _, e := range ev.Entries {
			if !seen[e.School] {
				seen[e.School] = true
				names = append(names, e.School)
			}
		}
	}
	sort.Strings(names)
	out := map[string]int{}
	for i, n := range names {
		out[n] = i + 1
	}
	return out
}

// replayLabel is a stroke as RegattaCentral labels it: "I. Surname" is
// "Surname, I."; anything else as it is.
func replayLabel(stroke string) string {
	initial, surname, ok := strings.Cut(strings.TrimSpace(stroke), " ")
	if !ok || !strings.HasSuffix(initial, ".") || len(initial) > 3 {
		return stroke
	}
	return surname + ", " + initial
}

// zoneName is a time zone whose midnight is the date's: its own name, or
// the Etc zone of its offset (Etc/GMT+4 is four hours behind UTC).
func zoneName(t time.Time) string {
	if name := t.Location().String(); name != "" && name != "Local" {
		if _, err := time.LoadLocation(name); err == nil {
			return name
		}
	}
	_, off := t.Zone()
	if off%3600 != 0 {
		return "UTC"
	}
	h := -off / 3600
	if h == 0 {
		return "UTC"
	}
	return fmt.Sprintf("Etc/GMT%+d", h)
}
