package hsc

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Versions of a draft: whole draft files saved beside it under a name the
// HSC gives ("Before merging 1x"), so a rebuild or an experiment can be
// undone by restoring the version into the draft. The HSC never works in a
// version: it is saved once and only read after. (Called copies in the
// file - Copy, SaveCopy - from before they were versions.)

// ErrCopyExists is returned by SaveCopy when a copy of that name is there
// already and replace isn't set.
var ErrCopyExists = errors.New("hsc: a copy of that name already exists")

// CopyFileName is the file a copy named name of the regatta's draft is
// saved as: "Al Urquia - Before merging 1x.hsc.json".
func CopyFileName(regattaName, name string) string {
	return safeName(regattaName) + " - " + safeName(name) + FileExt
}

// SaveCopy writes the whole draft - download, settings, placement, exports -
// as a copy named name in dir, and returns its path. The draft itself is
// unchanged. A copy of that name already there is replaced only with
// replace; otherwise ErrCopyExists.
func (f *File) SaveCopy(dir, name string, at time.Time, replace bool) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("hsc: a copy needs a name")
	}
	path := filepath.Join(dir, CopyFileName(f.Regatta.Name, name))
	if _, err := os.Stat(path); err == nil && !replace {
		return path, ErrCopyExists
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return "", err
	}
	var c File
	if err := json.Unmarshal(raw, &c); err != nil {
		return "", err
	}
	c.Copy, c.Copied = name, at
	if err := c.SaveFile(path); err != nil {
		return "", err
	}
	return path, nil
}

// DraftInfo is one draft file of a regatta in a folder, for a list of the
// draft and its copies.
type DraftInfo struct {
	Path  string
	Copy  string    // "" for the draft itself
	Saved time.Time // when the copy was made; the file's time for the draft
	Races int       // races placed; 0 before a build
}

// Restore is the draft as version v holds it - download, settings and
// placement, everything - to be saved over the draft f. Only the export
// history stays f's, so the heat sheet's version numbers carry on. The
// result names v as the version it was restored from.
func (f *File) Restore(v *File) *File {
	r := *v
	r.Copy, r.Copied = "", time.Time{}
	r.Restored = v.Copy
	r.Exports = f.Exports
	return &r
}

// SameWork reports whether o holds the same work as the draft f, so that
// replacing f with o loses nothing: the same download, the same settings,
// and - unless f's placement still follows its settings, which a build
// gives again - the same races and unplaced boats. Versions and the draft
// are compared this way before Restore and Start Over offer to keep the
// draft.
func (f *File) SameWork(o *File) bool {
	if o == nil || !f.Downloaded.Equal(o.Downloaded) || !sameJSON(normal(f.Settings), normal(o.Settings)) {
		return false
	}
	if f.Placed == nil || f.Placed.Auto {
		return true
	}
	return o.Placed != nil && sameJSON(f.Placed.Races, o.Placed.Races) && sameJSON(f.Placed.Unplaced, o.Placed.Unplaced)
}

// normal is s with its defaults filled in, so a setting left at its default
// and one set to it compare the same.
func normal(s Settings) Settings {
	if s.Center <= 0 {
		s.Center = DefaultCenter
	}
	return s
}

// sameJSON reports whether a and b save the same: the draft file's own
// notion of equal, ignoring what isn't saved.
func sameJSON(a, b any) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(ja) == string(jb)
}

// RegattaDrafts lists the draft files in dir for RC regatta id: the draft
// itself first, then its copies, newest first. Files that aren't drafts, or
// are another regatta's, are skipped.
func RegattaDrafts(dir, id string) ([]DraftInfo, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*"+FileExt))
	if err != nil {
		return nil, err
	}
	var out []DraftInfo
	for _, p := range paths {
		f, err := LoadFile(p)
		if err != nil || f.RegattaID != id {
			continue
		}
		d := DraftInfo{Path: p, Copy: f.Copy, Saved: f.Copied}
		if f.Copy == "" {
			if st, err := os.Stat(p); err == nil {
				d.Saved = st.ModTime()
			}
		}
		if f.Placed != nil {
			d.Races = len(f.Placed.Races)
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Copy == "") != (out[j].Copy == "") {
			return out[i].Copy == ""
		}
		return out[i].Saved.After(out[j].Saved)
	})
	return out, nil
}
