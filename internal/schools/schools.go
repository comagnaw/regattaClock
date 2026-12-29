// Package schools is the optional school list a primary finish timer can
// give the web results (docs/features/heat-sheet-metadata.md, "The school
// list"): the canonical name for each school, the spellings it appears
// under, and the former names of renamed schools. The app stays neutral
// about school names unless such a list is configured; when one is, only
// the web results use it - the schedule, the app's screens and the results
// workbook keep the Heat Sheet's names.
//
// The file format is the past-results archive's schools.json:
//
//	{
//	  "schools": {"ACHS": ["TC Williams", "TCW"], "Oakton": []},
//	  "renamed": {"ACHS": [{"name": "T.C. Williams", "until": "2021-07-01"}]}
//	}
//
// Keys starting with "_" are comments. "until" is the first day of the new
// name: a regatta before it shows the former name.
package schools

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// List is a loaded school list.
type List struct {
	index   map[string]string   // match key -> canonical name
	renamed map[string][]Former // canonical name -> former names, oldest change first
}

// Schools are the list's schools, by their canonical names, sorted: the
// names a sheet prints.
func (l *List) Schools() []string {
	seen := map[string]bool{}
	var out []string
	for _, name := range l.index {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// Former is a school's earlier name, used before Until (YYYY-MM-DD).
type Former struct {
	Name  string `json:"name"`
	Until string `json:"until"`
}

// Match is what the list makes of one printed name.
type Match struct {
	// Name is the name to publish: the canonical school, with any boat
	// letter or class the printed name carried after it ("Oakton A").
	Name string
	// School is the canonical school alone, for its former name.
	School string
	// Known is false for a name the list doesn't have; Name is then the
	// printed name, unchanged.
	Known bool
}

var (
	nonWord = regexp.MustCompile(`[^a-z0-9&]+`)
	// A boat's letter (A-F, one per lane) or number, or its class, after
	// the school's name.
	reEntrySuffix = regexp.MustCompile(`\s+([A-F]|[1-4]V?|[WJ][1-8]|Junior)$`)
	reClassSuffix = regexp.MustCompile(`\s*\(?\b([MW]-[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*[x+]?)\)?$`)
)

// key is a name as matched: lower case, apostrophes dropped, and every run
// of other characters but letters, digits and "&" one space - so case,
// periods, hyphens and extra spaces don't matter.
func key(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "'", ""))
	return strings.TrimSpace(nonWord.ReplaceAllString(s, " "))
}

// Load reads a school list file.
func Load(path string) (*List, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("school list %s could not be read: %w", path, err)
	}
	l, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("school list %s: %w", path, err)
	}
	return l, nil
}

// Parse reads a school list. It refuses one spelling listed under two
// schools, a renamed entry for a school the list doesn't have, and an
// "until" that isn't a date.
func Parse(data []byte) (*List, error) {
	var raw struct {
		Schools map[string][]string        `json:"schools"`
		Renamed map[string]json.RawMessage `json:"renamed"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("not a school list: %w", err)
	}
	if len(raw.Schools) == 0 {
		return nil, fmt.Errorf("no schools listed")
	}
	l := &List{index: map[string]string{}, renamed: map[string][]Former{}}
	add := func(spelling, school string) error {
		k := key(spelling)
		if prev, ok := l.index[k]; ok && prev != school {
			return fmt.Errorf("%q is listed under both %q and %q", spelling, prev, school)
		}
		l.index[k] = school
		return nil
	}
	for school, spellings := range raw.Schools {
		if strings.HasPrefix(school, "_") {
			continue
		}
		if err := add(school, school); err != nil {
			return nil, err
		}
		for _, s := range spellings {
			if err := add(s, school); err != nil {
				return nil, err
			}
		}
	}
	for school, msg := range raw.Renamed {
		if strings.HasPrefix(school, "_") {
			continue
		}
		if _, ok := raw.Schools[school]; !ok {
			return nil, fmt.Errorf("renamed school %q is not in the list", school)
		}
		var formers []Former
		if err := json.Unmarshal(msg, &formers); err != nil {
			return nil, fmt.Errorf("renamed %q: %w", school, err)
		}
		for _, f := range formers {
			if _, err := time.Parse(time.DateOnly, f.Until); err != nil || f.Name == "" {
				return nil, fmt.Errorf("renamed %q: needs a name and an until date (YYYY-MM-DD)", school)
			}
		}
		sort.Slice(formers, func(i, j int) bool { return formers[i].Until < formers[j].Until })
		l.renamed[school] = formers
	}
	return l, nil
}

// Match finds a printed name in the list: the name itself, or the name with
// a trailing boat letter or class taken off ("Oakton A", "Robinson
// (W-3-4+)"), which is then kept on the published name.
func (l *List) Match(printed string) Match {
	s := strings.Join(strings.Fields(printed), " ")
	if s == "" {
		return Match{Name: printed}
	}
	if c, ok := l.index[key(s)]; ok {
		return Match{Name: c, School: c, Known: true}
	}
	base, parts := s, []string{}
	for {
		if m := reClassSuffix.FindStringSubmatchIndex(base); m != nil && m[0] > 0 {
			parts = append([]string{base[m[2]:m[3]]}, parts...)
			base = strings.TrimSpace(base[:m[0]])
			continue
		}
		if m := reEntrySuffix.FindStringSubmatchIndex(base); m != nil {
			parts = append([]string{base[m[2]:m[3]]}, parts...)
			base = strings.TrimSpace(base[:m[0]])
			continue
		}
		break
	}
	if c, ok := l.index[key(base)]; ok && len(parts) > 0 {
		return Match{Name: c + " " + strings.Join(parts, " "), School: c, Known: true}
	}
	return Match{Name: printed}
}

// FormerName is the name school went by on date (YYYY-MM-DD), or "" when it
// had its current name then.
func (l *List) FormerName(school, date string) string {
	for _, f := range l.renamed[school] {
		if date < f.Until {
			return f.Name
		}
	}
	return ""
}
