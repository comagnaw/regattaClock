package schools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `{
  "_comment": "made up",
  "schools": {
    "Snoopy High": ["Snoopy", "SHS"],
    "Linus Academy": [],
    "Beagle & Bird": ["B&B"]
  },
  "renamed": {
    "_comment": "first day of the new name",
    "Snoopy High": [{"name": "Beagle High", "until": "2021-07-01"}, {"name": "Doghouse School", "until": "2015-07-01"}]
  }
}`

func mustParse(t *testing.T, s string) *List {
	t.Helper()
	l, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestMatch(t *testing.T) {
	l := mustParse(t, sample)
	for printed, want := range map[string]Match{
		"Snoopy High":            {Name: "Snoopy High", School: "Snoopy High", Known: true},
		"snoopy  high":           {Name: "Snoopy High", School: "Snoopy High", Known: true},
		"shs":                    {Name: "Snoopy High", School: "Snoopy High", Known: true},
		"Snoopy A":               {Name: "Snoopy High A", School: "Snoopy High", Known: true},
		"Snoopy High F":          {Name: "Snoopy High F", School: "Snoopy High", Known: true}, // a sixth boat
		"Snoopy High G":          {Name: "Snoopy High G"},                                     // past six lanes
		"Linus Academy (W-3-4+)": {Name: "Linus Academy W-3-4+", School: "Linus Academy", Known: true},
		"B&B":                    {Name: "Beagle & Bird", School: "Beagle & Bird", Known: true},
		"Woodstock School":       {Name: "Woodstock School"},
		"Woodstock School B":     {Name: "Woodstock School B"},
	} {
		if got := l.Match(printed); got != want {
			t.Errorf("Match(%q) = %+v, want %+v", printed, got, want)
		}
	}
}

func TestFormerName(t *testing.T) {
	l := mustParse(t, sample)
	for date, want := range map[string]string{
		"2014-05-01": "Doghouse School",
		"2019-05-01": "Beagle High",
		"2021-07-01": "",
		"2026-05-01": "",
	} {
		if got := l.FormerName("Snoopy High", date); got != want {
			t.Errorf("FormerName(%s) = %q, want %q", date, got, want)
		}
	}
	if got := l.FormerName("Linus Academy", "2010-01-01"); got != "" {
		t.Errorf("a never-renamed school has former name %q", got)
	}
}

func TestParse_Refusals(t *testing.T) {
	for name, body := range map[string]string{
		"not json":         "<html>",
		"no schools":       `{"schools": {}}`,
		"spelling twice":   `{"schools": {"A School": ["AS"], "B School": ["AS"]}}`,
		"renamed unknown":  `{"schools": {"A School": []}, "renamed": {"B School": [{"name": "Old", "until": "2020-07-01"}]}}`,
		"renamed bad date": `{"schools": {"A School": []}, "renamed": {"A School": [{"name": "Old", "until": "July 2020"}]}}`,
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: Parse() accepted it", name)
		}
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "schools.json")
	if err := os.WriteFile(path, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing.json")); err == nil || !strings.Contains(err.Error(), "could not be read") {
		t.Errorf("Load(missing) error = %v", err)
	}
}

// Schools are the canonical names, once each, sorted - not the aliases.
func TestSchools(t *testing.T) {
	got := mustParse(t, sample).Schools()
	if want := []string{"Beagle & Bird", "Linus Academy", "Snoopy High"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("schools = %q, want %q", got, want)
	}
}
