// Package webjson is the web-results publish destination: one JSON file per
// regatta, read by a public results page - a Google Sites page (Apps Script
// listing results-*.json in a Drive-synced folder) or a page on any plain web
// host. See examples/web-results and publish-destinations.md.
//
// Like the results workbook, the file is regenerated whole on every publish
// and carries its own ledger (each race's revision + publishedAt), so it is a
// rendered cache of publish.BuildView, never a source of truth.
package webjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/filesystem"
	"github.com/comagnaw/regattaClock/internal/persona/store"
	"github.com/comagnaw/regattaClock/internal/publish"
)

// SchemaVersion is the file format version the results page understands.
const SchemaVersion = 1

// Generator marks a file as written by RegattaClock; Read treats a file
// without it as foreign and never overwrites it.
const Generator = "regattaClock"

// ImportSourcePrefix starts the source of a file converted from past results
// ("import:xlsx", "import:pdf-grid"). Such a file is part of the results
// archive: Read refuses it so a publish never overwrites it.
const ImportSourcePrefix = "import:"

// StatusScheduled marks a race listed with its entries before it has results
// (races[].status). Such a race is not published: Read keeps it out of the
// ledger.
const StatusScheduled = "scheduled"

// Destination is the web-results JSON file as a publish.Destination.
type Destination struct{}

func (Destination) FileName(meta publish.Meta) string { return FileName(meta.Name, meta.Date) }
func (Destination) Read(path string) (publish.Published, error) {
	return Read(path)
}
func (Destination) Write(path string, meta publish.Meta, races []publish.PublishableRace, ledger publish.Ledger) error {
	return Write(path, meta, races, ledger)
}

// file is the web results format, schemaVersion 1: the one definition for
// the app's own files and the imported past-results archive. Fields marked
// optional are left out when empty; readers ignore fields they don't know.
// See examples/web-results/README.md and docs/features/heat-sheet-metadata.md.
type file struct {
	SchemaVersion int    `json:"schemaVersion"`
	Generator     string `json:"generator"`
	// Source and SourceFile (optional) name where an imported file came from;
	// the app's own files have neither.
	Source      string    `json:"source,omitempty"`
	SourceFile  string    `json:"sourceFile,omitempty"`
	Regatta     regatta   `json:"regatta"`
	PublishedAt time.Time `json:"publishedAt"`
	Races       []race    `json:"races"`
}

type regatta struct {
	Name       string        `json:"name"`
	Date       string        `json:"date"`
	Season     string        `json:"season"`
	RegattaKey string        `json:"regattaKey"`
	Cancelled  *cancellation `json:"cancelled,omitempty"` // optional: the whole regatta
}

// cancellation says why a race or regatta did not happen: Reason is
// "weather", "water" (course conditions) or "other", with Note saying why.
type cancellation struct {
	Reason string `json:"reason"`
	Note   string `json:"note"`
}

type race struct {
	RaceNumber    int        `json:"raceNumber"`
	Title         string     `json:"title"`
	ScheduledTime string     `json:"scheduledTime"`
	BoatClass     string     `json:"boatClass"`
	FlightInfo    string     `json:"flightInfo"`
	WinningTime   string     `json:"winningTime"`
	ApprovedAt    *time.Time `json:"approvedAt,omitempty"`
	// Status (optional) is StatusScheduled for a race listed before it has
	// results; a published race leaves it out.
	Status      string        `json:"status,omitempty"`
	Progression string        `json:"progression,omitempty"` // optional: the advancement rule
	Note        string        `json:"note,omitempty"`        // optional: a remark about the whole race
	Cancelled   *cancellation `json:"cancelled,omitempty"`   // optional
	// Revision and PublishedAt are set on every published race; a scheduled
	// race has neither.
	Revision    string          `json:"revision,omitempty"`
	PublishedAt time.Time       `json:"publishedAt,omitzero"`
	Lanes       map[string]lane `json:"lanes"`
	Results     []result        `json:"results"`
}

type lane struct {
	School         string `json:"school"`
	AdditionalInfo string `json:"additionalInfo"`
	Status         string `json:"status"`               // "SCR", "EXH" or empty
	Seed           *int   `json:"seed,omitempty"`       // optional: the Heat Sheet's seed
	Athletes       string `json:"athletes,omitempty"`   // optional: rowers' names as printed
	FormerName     string `json:"formerName,omitempty"` // optional: the school's name at the time
	// Info is the Info column ready to show (store.ScheduleEntry.Info): the
	// seed, the printed info without the noise and the race's own class, and
	// the rowers' names - the same text the Streamer's windows show. The app
	// always sets it, even to "", so the page can tell it from a file written
	// before it existed (or the past-results archive), which has none and
	// round-trips unchanged; the page then builds Info from the fields above.
	Info *string `json:"info,omitempty"`
}

type result struct {
	Place          string `json:"place"`
	Lane           string `json:"lane"`
	School         string `json:"school"`
	FormerName     string `json:"formerName,omitempty"` // optional
	AdditionalInfo string `json:"additionalInfo"`
	Split          string `json:"split"`
	Time           string `json:"time"`
}

// resultOf writes a result row. An exhibition boat's place is "EXH", as in
// finish.json, the workbook and the approval windows: it raced and keeps its
// time and split, but takes no place, and says so the way a DQ, DNF or DNS
// row does. A blank place on an exhibition lane - a race carried forward
// from a file written before EXH was published, when it was left empty - is
// filled in from the lane's status.
func resultOf(row publish.Row, lanes map[int]store.ScheduleEntry) result {
	place := row.Place
	if place == "" {
		if n, err := strconv.Atoi(row.Lane); err == nil && lanes[n].Status == store.StatusExhibition {
			place = string(store.StatusExhibition)
		}
	}
	return result{Place: place, Lane: row.Lane, School: row.School, FormerName: row.FormerName,
		AdditionalInfo: row.AdditionalInfo, Split: row.Split, Time: row.Time}
}

func rowOf(res result) publish.Row {
	return publish.Row{Place: res.Place, Lane: res.Lane, School: res.School, FormerName: res.FormerName,
		AdditionalInfo: res.AdditionalInfo, Split: res.Split, Time: res.Time}
}

var (
	nonSlug = regexp.MustCompile(`[^a-z0-9]+`)
	year    = regexp.MustCompile(`\b(19|20)\d{2}\b`)
)

// FileName is results-<season>-<slug>.json: the season is the regatta date's
// year and the slug is the lower-cased name with every run of other
// characters turned into "-". The results page lists results-*.json, so the
// prefix is load-bearing. A date with no recognisable year drops the season.
func FileName(regattaName, regattaDate string) string {
	slug := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(regattaName), "-"), "-")
	if slug == "" {
		slug = "regatta"
	}
	if season := Season(regattaDate); season != "" {
		return "results-" + season + "-" + slug + ".json"
	}
	return "results-" + slug + ".json"
}

// Season is the regatta date's year, or "" when it has none.
func Season(regattaDate string) string {
	if d, ok := store.ParseRegattaDate(regattaDate); ok {
		return strconv.Itoa(d.Year())
	}
	return year.FindString(regattaDate)
}

// isoDate is regattaDate as YYYY-MM-DD when it parses, so the results page can
// sort regattas by date; otherwise it is passed through as written.
func isoDate(regattaDate string) string {
	if d, ok := store.ParseRegattaDate(regattaDate); ok {
		return d.Format(time.DateOnly)
	}
	return strings.TrimSpace(regattaDate)
}

// Write renders every race to path: the published ones (in ledger) with their
// results, and every other race that has entries as scheduled, so the file
// reads like the Heat Sheet with results filling in race by race. It writes in
// place (filesystem.SaveBytesFileInPlace) so the file keeps its identity: a
// Drive-synced file keeps its Drive ID, which the results page caches on.
func Write(path string, meta publish.Meta, races []publish.PublishableRace, ledger publish.Ledger) error {
	out := file{
		SchemaVersion: SchemaVersion,
		Generator:     Generator,
		Regatta: regatta{
			Name:       meta.Name,
			Date:       isoDate(meta.Date),
			Season:     Season(meta.Date),
			RegattaKey: meta.RegattaKey,
		},
		Races: []race{},
	}
	for _, pr := range races {
		entry, ok := ledger[pr.RaceNumber]
		if !ok {
			if len(pr.Lanes) > 0 {
				out.Races = append(out.Races, toScheduled(pr))
			}
			continue
		}
		out.Races = append(out.Races, toRace(pr, entry))
		if entry.PublishedAt.After(out.PublishedAt) {
			out.PublishedAt = entry.PublishedAt
		}
	}
	if out.PublishedAt.IsZero() {
		out.PublishedAt = meta.WrittenAt.UTC() // only the schedule so far
	}
	sort.Slice(out.Races, func(i, j int) bool { return out.Races[i].RaceNumber < out.Races[j].RaceNumber })

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("web results could not be rendered: %w", err)
	}
	if err := filesystem.SaveBytesFileInPlace(append(data, '\n'), path); err != nil {
		if filesystem.IsFileLocked(err) {
			return fmt.Errorf("%w: %w", publish.ErrLocked, err)
		}
		return err
	}
	return nil
}

// toScheduled is a race listed before it has results: its lanes and entries,
// marked StatusScheduled, with no results, revision or publishedAt.
func toScheduled(pr publish.PublishableRace) race {
	r := race{
		RaceNumber:    pr.RaceNumber,
		Title:         pr.Title,
		ScheduledTime: pr.ScheduledTime,
		BoatClass:     pr.BoatClass,
		FlightInfo:    pr.FlightInfo,
		Status:        StatusScheduled,
		Progression:   pr.Progression,
		Lanes:         lanesOf(pr.Lanes, pr.FormerNames, pr.BoatClass),
		Results:       []result{},
	}
	return r
}

// lanesOf is the schedule's lane map as written: school, info and status as
// printed, plus the seed and athletes the Heat Sheet gave, and the Info
// column ready to show for a race of class raceClass.
func lanesOf(entries map[int]store.ScheduleEntry, formers map[int]string, raceClass string) map[string]lane {
	out := make(map[string]lane, len(entries))
	for n, e := range entries {
		out[strconv.Itoa(n)] = lane{School: e.SchoolName, AdditionalInfo: e.AdditionalInfo,
			Status: string(e.Status), Seed: e.Seed, Athletes: e.Athletes, FormerName: formers[n],
			Info: ptr(e.Info(raceClass))}
	}
	return out
}

func toRace(pr publish.PublishableRace, entry publish.LedgerEntry) race {
	r := race{
		RaceNumber:    pr.RaceNumber,
		Title:         pr.Title,
		ScheduledTime: pr.ScheduledTime,
		BoatClass:     pr.BoatClass,
		FlightInfo:    pr.FlightInfo,
		WinningTime:   pr.WinningTime,
		Progression:   pr.Progression,
		Note:          pr.Note,
		Revision:      entry.Revision,
		PublishedAt:   entry.PublishedAt.UTC(),
		Lanes:         lanesOf(pr.Lanes, pr.FormerNames, pr.BoatClass),
		Results:       make([]result, 0, len(pr.Rows)),
	}
	if !pr.ApprovedAt.IsZero() {
		at := pr.ApprovedAt.UTC()
		r.ApprovedAt = &at
	}
	if c := pr.Cancelled; c != nil {
		r.Cancelled = &cancellation{Reason: c.Reason, Note: c.Note}
	}
	for _, row := range pr.Rows {
		// A row with no lane is a lap the finish timer captured but never put
		// in a lane - an extra Lap tap, or one of the unused lap rows. The
		// referee never saw it, so it is not a result: the Excel writer has no
		// lane column for it either (spreadsheet/write.go writeBlock).
		if row.Lane == "" {
			continue
		}
		r.Results = append(r.Results, resultOf(row, pr.Lanes))
		// A race carried forward after an un-approve has its published rows
		// but no current winning time; the first-place row still has it.
		if r.WinningTime == "" && row.Place == "1" {
			r.WinningTime = row.Time
		}
	}
	return r
}

// Read loads path's ledger and published rows. A missing file is not an
// error and returns an empty Published; a file that is not a RegattaClock
// web-results file is publish.ErrForeign, and an imported past-results file
// is publish.ErrArchive. A race listed as scheduled has no results yet, so it
// is not part of the ledger.
func Read(path string) (publish.Published, error) {
	out := publish.Published{Ledger: publish.Ledger{}, Rows: map[int][]publish.Row{}, Cancelled: map[int]store.Cancellation{}}

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		if filesystem.IsFileLocked(err) {
			return out, fmt.Errorf("%w: %w", publish.ErrLocked, err)
		}
		return out, fmt.Errorf("web results %s could not be read: %w", path, err)
	}

	var in file
	if err := json.Unmarshal(data, &in); err != nil || in.Generator != Generator || in.SchemaVersion == 0 {
		return out, fmt.Errorf("%s: %w", path, publish.ErrForeign)
	}
	if in.SchemaVersion > SchemaVersion {
		return out, fmt.Errorf("web results %s is schema version %d, newer than this app's %d", path, in.SchemaVersion, SchemaVersion)
	}
	if strings.HasPrefix(in.Source, ImportSourcePrefix) {
		return out, fmt.Errorf("%s: %w", path, publish.ErrArchive)
	}

	out.Exists = true
	out.RegattaKey = in.Regatta.RegattaKey
	for _, r := range in.Races {
		if r.Status == StatusScheduled {
			continue
		}
		out.Ledger[r.RaceNumber] = publish.LedgerEntry{Revision: r.Revision, PublishedAt: r.PublishedAt}
		rows := make([]publish.Row, 0, len(r.Results))
		for _, res := range r.Results {
			rows = append(rows, rowOf(res))
		}
		out.Rows[r.RaceNumber] = rows
		if c := r.Cancelled; c != nil {
			out.Cancelled[r.RaceNumber] = store.Cancellation{Reason: c.Reason, Note: c.Note}
		}
	}
	return out, nil
}

// ptr returns a pointer to v, for an optional field that is always written.
func ptr[T any](v T) *T { return &v }
