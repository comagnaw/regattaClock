package hsc

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/comagnaw/regattaClock/internal/schools"
)

// FileVersion is the draft file format this build writes. A file with a
// higher version was written by a newer regattaClock and is not opened.
const FileVersion = 1

// FileExt is the draft file's extension.
const FileExt = ".hsc.json"

// ErrNewerFile is returned by LoadFile for a file a newer regattaClock wrote.
var ErrNewerFile = errors.New("hsc: the draft file was saved by a newer regattaClock")

// File is the HSC's draft for one regatta, as saved to disk: the RC
// download it works from, the HSC's settings and seeds, the races once they
// are placed, and what has been exported. The app owns the draft; an
// exported sheet is never read back.
//
// It holds rower names, as the sheet does, and nothing else personal: no
// birthdates or contact details from RC.
type File struct {
	Version   int    `json:"version"`
	RegattaID string `json:"regattaId"`
	// Regatta is the RC download the draft works from, and Downloaded when
	// it was taken. A later download replaces it only when the HSC accepts
	// its changes (re-sync).
	Regatta    Regatta   `json:"regatta"`
	Downloaded time.Time `json:"downloaded"`
	Settings   Settings  `json:"settings"`
	// Placed is nil until the HSC builds the draft. From then on it is the
	// draft: settings that shape the races (flights or heats, seeds) no
	// longer change it, while timing settings still re-time it.
	Placed  *Placement `json:"placed,omitempty"`
	Exports []Export   `json:"exports,omitempty"`
	// Copy names a copy of the draft (see SaveCopy), and Copied is when it
	// was made; both are empty for the draft itself. A copy's exports carry
	// its name, so they never replace the draft's.
	Copy   string    `json:"copy,omitempty"`
	Copied time.Time `json:"copied,omitzero"`
	// Open names the version open in the draft - what Save writes
	// back to (see FromVersion); "" for a draft not saved as one yet.
	Open string `json:"open,omitempty"`

	// renamed is what the last reorder renumbered (see Renumbered).
	renamed []Rename
}

// Placement is the draft's races as placed, without start times (those
// come from the settings), and the notes from when they were built.
type Placement struct {
	Built time.Time `json:"built"`
	// Auto marks a placement the window built from the settings that
	// hasn't been edited by hand or exported since: it is built again
	// whenever the rankings or format change. Hand edits and an export
	// clear it, and the placement is kept from then on. A draft saved
	// before Auto existed has it false, so its placement is kept.
	Auto bool `json:"auto,omitempty"`
	// Edited is set by the first hand edit after a build.
	Edited bool   `json:"edited,omitempty"`
	Races  []Race `json:"races"`
	// Unplaced are boats taken out of their races, waiting to be placed
	// again; they keep their RC entry ids.
	Unplaced []Lane `json:"unplaced,omitempty"`
	Notes    Notes  `json:"notes"`
	// Sizes are each event's racing boats when it was last laid out - the
	// build, or a re-deal that gave it new races - by event id. A re-sync
	// that changes an event's size enough to need other races is found
	// against them (FormatChanges), however the HSC has edited its races.
	Sizes map[int]int `json:"sizes,omitempty"`
}

// Export is one heat sheet written from the draft: its version number, when,
// the file name, and the races as they were, so a later version can say
// what changed.
type Export struct {
	Version int       `json:"version"`
	At      time.Time `json:"at"`
	File    string    `json:"file"`
	Races   []Race    `json:"races"`
}

// NewFile starts a draft from an RC download.
func NewFile(regattaID string, r Regatta, downloaded time.Time) *File {
	return &File{
		Version:    FileVersion,
		RegattaID:  strings.TrimSpace(regattaID),
		Regatta:    r,
		Downloaded: downloaded,
		Settings:   Settings{Seeds: map[int]int{}},
	}
}

// FileName is the draft file's name for a regatta: "<name>.hsc.json", with
// characters a file name can't hold replaced.
func FileName(regattaName string) string {
	return safeName(regattaName) + FileExt
}

// safeName replaces the characters Windows and macOS file names can't hold.
func safeName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Regatta"
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < ' ' {
			return '-'
		}
		return r
	}, name)
}

// Build places the races from the download and the settings, replacing any
// placement. It is the first build, or a deliberate rebuild that discards
// the HSC's placement.
func (f *File) Build(list *schools.List, at time.Time) error {
	opts, err := f.Settings.Options(list)
	if err != nil {
		return err
	}
	d, err := Build(f.Entries(), opts)
	if err != nil {
		return err
	}
	races := append([]Race(nil), d.Races...)
	for i := range races {
		races[i].Time = ""
		for l := range races[i].Lanes {
			races[i].Lanes[l].Boat = "" // printed letters are worked out each time
		}
	}
	notes := d.Notes
	notes.UnusedTiming = nil // worked out again whenever the draft is timed
	notes.SideBySide = nil   // worked out again whenever the draft is made
	notes.HotDocks = nil
	notes.Recovery = nil
	f.Placed = &Placement{Built: at, Races: races, Notes: notes, Sizes: eventSizes(f.Entries())}
	return nil
}

// Draft is the draft as it stands. Before Build it is built live from the
// download and the settings; after, it is the placed races, timed from the
// settings, with the notes from when they were built.
func (f *File) Draft(list *schools.List) (Draft, error) {
	opts, err := f.Settings.Options(list)
	if err != nil {
		return Draft{}, err
	}
	if f.Placed == nil {
		return Build(f.Entries(), opts)
	}
	if err := opts.validate(); err != nil {
		return Draft{}, err
	}
	reg := f.Entries() // RC's download, with the write-ins
	opts.letters = PrintedBoats(reg, opts.Boats, opts.Schools)
	d := Draft{Name: f.Regatta.Name, Date: f.Regatta.Date, Notes: f.Placed.Notes}
	// Each boat's own event: its ranking follows that event's mode, and a
	// boat racing in another event's race carries its own event's class.
	classOf := map[int]string{}
	for _, ev := range reg.Events {
		for _, e := range ev.Entries {
			classOf[e.ID] = ev.Class
		}
	}
	d.Unplaced = append([]Lane(nil), f.Placed.Unplaced...)
	for i := range d.Unplaced {
		opts.markEntry(&d.Unplaced[i], classOf[d.Unplaced[i].EntryID])
	}
	d.Races = append([]Race(nil), f.Placed.Races...)
	d.Notes.SingleBoatRaces = nil
	for i := range d.Races {
		d.Races[i].Time = ""
		for l := range d.Races[i].Lanes {
			opts.markEntry(&d.Races[i].Lanes[l], classOf[d.Races[i].Lanes[l].EntryID])
		}
		if r := d.Races[i]; r.Boats() == 1 && !r.hasPlaceholder() {
			d.Notes.SingleBoatRaces = append(d.Notes.SingleBoatRaces, r.Number)
		}
		if r := d.Races[i]; r.Boats() >= 2 && r.Boats() <= f.Settings.SmallRaceMax() && !r.hasPlaceholder() {
			d.Notes.SmallRaces = append(d.Notes.SmallRaces, r.Number)
		}
		if emptyRace(d.Races[i]) {
			d.Notes.EmptyRaces = append(d.Notes.EmptyRaces, d.Races[i].Number)
		}
		if len(d.Races[i].SideBySide()) > 0 {
			d.Notes.SideBySide = append(d.Notes.SideBySide, d.Races[i].Number)
		}
	}
	for i := range d.Races {
		for l := range d.Races[i].Lanes {
			lane := &d.Races[i].Lanes[l]
			if c := classOf[lane.EntryID]; lane.EntryID != 0 && c != "" && c != d.Races[i].Class {
				lane.Event = c
			}
		}
	}
	d.Notes.MissingRounds = missingRounds(d.Races)
	d.Notes.UnusedTiming = opts.schedule(d.Races)
	d.Breaks = opts.breakBars(d.Races)
	d.Notes.HotDocks = opts.hotDocks(d.Races, reg)
	d.Links = opts.allLinks(d.Races, reg)
	d.Notes.Recovery = opts.recoveryGaps(d.Races)
	return d, nil
}

// markEntry gives a placed boat its seed, exhibition and scratched marks
// from the settings: they follow the entry wherever it has been moved, and
// a seed changed after the draft was built still prints (it moves nothing;
// see RedealEvent). class is the boat's own event, whose mode says whether
// its ranking prints.
func (o Options) markEntry(l *Lane, class string) {
	if l.EntryID == 0 || l.Placeholder {
		return
	}
	l.Info = ""
	if s, ok := o.rankings(class)[l.EntryID]; ok {
		l.Info = strconv.Itoa(s)
	}
	l.Boat = o.letters[l.EntryID]
	l.Exhibition = o.Exhibition[l.EntryID]
	l.Scratched = o.Scratched[l.EntryID]
}

// hasPlaceholder reports whether any lane is a later-round placeholder.
func (r Race) hasPlaceholder() bool {
	for _, l := range r.Lanes[1:] {
		if l.Placeholder {
			return true
		}
	}
	return false
}

// NextExportName is the file name the next export gets:
// "<name> Heat Sheet v<N>.xlsx".
func (f *File) NextExportName() string {
	if f.Copy != "" {
		return fmt.Sprintf("%s%s v%d - %s.xlsx", safeName(f.Regatta.Name), titleSuffix, f.nextVersion(), safeName(f.Copy))
	}
	return fmt.Sprintf("%s%s v%d.xlsx", safeName(f.Regatta.Name), titleSuffix, f.nextVersion())
}

func (f *File) nextVersion() int {
	v := 0
	for _, e := range f.Exports {
		if e.Version > v {
			v = e.Version
		}
	}
	return v + 1
}

// Export writes the draft as the next version of the heat sheet into dir,
// records it, and returns the path written. The caller saves the file.
func (f *File) Export(dir string, list *schools.List, at time.Time) (string, error) {
	d, err := f.Draft(list)
	if err != nil {
		return "", err
	}
	name := f.NextExportName()
	path := filepath.Join(dir, name)
	if err := d.WriteFile(path); err != nil {
		return "", err
	}
	f.Exports = append(f.Exports, Export{Version: f.nextVersion(), At: at, File: name, Races: d.Races})
	return path, nil
}

// SaveFile writes the draft to path, replacing it whole: it is written to a
// temporary file beside it first, so a failed save never leaves half a file.
func (f *File) SaveFile(path string) error {
	f.Version = FileVersion
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("hsc: save draft: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("hsc: save draft: %w", err)
	}
	_, werr := tmp.Write(append(raw, '\n'))
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("hsc: save draft: %w", errors.Join(werr, cerr))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("hsc: save draft: %w", err)
	}
	return nil
}

// LoadFile reads a draft file.
func LoadFile(path string) (*File, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("hsc: open draft: %w", err)
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("hsc: open draft %s: %w", filepath.Base(path), err)
	}
	if f.Version > FileVersion {
		return nil, ErrNewerFile
	}
	if f.Version < 1 {
		return nil, fmt.Errorf("hsc: open draft %s: not a draft file", filepath.Base(path))
	}
	if f.Settings.Seeds == nil {
		f.Settings.Seeds = map[int]int{}
	}
	// Unplaced holds crews only. An empty one was left by deleting a
	// write-in that was waiting there, before that was fixed; drop it.
	if f.Placed != nil {
		f.Placed.Unplaced = slices.DeleteFunc(f.Placed.Unplaced, func(l Lane) bool { return l.EntryID == 0 })
	}
	return &f, nil
}
