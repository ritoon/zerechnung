package main

import (
	"bytes"
	"encoding/json"
	"html/template"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestNumbers(t *testing.T) {
	en := &page{Lang: &lang{Code: "en"}}
	fr := &page{Lang: &lang{Code: "fr"}}
	tests := []struct {
		p    *page
		us   float64
		want string
	}{
		{en, 3, "3.0\u00a0µs"},
		{fr, 30.2, "30,2\u00a0µs"},
		{fr, 124, "124\u00a0µs"},
		{fr, 1140, "1,14\u00a0ms"},
		{en, 14650, "14.65\u00a0ms"},
		{en, 0.496, "496\u00a0ns"},
		{en, 2.67e6, "2.67\u00a0s"},
	}
	for _, tt := range tests {
		if got := tt.p.Dur(tt.us); got != tt.want {
			t.Errorf("%s: Dur(%v) = %q, want %q", tt.p.Lang.Code, tt.us, got, tt.want)
		}
	}
	if got := fr.Tick(1000); got != "1\u00a0ms" {
		t.Errorf("Tick(1000) = %q", got)
	}
	if got := fr.Times(2.49); got != "×2,5" {
		t.Errorf("Times(2.49) = %q", got)
	}
	if got := en.Times(15.3); got != "×15" {
		t.Errorf("Times(15.3) = %q", got)
	}
}

func TestMemoryAndPercent(t *testing.T) {
	fr := &page{Lang: &lang{Code: "fr"}, T: map[string]template.HTML{
		"bm_unit_mib": "{1}\u00a0Mio", "bm_unit_gib": "{1}\u00a0Gio", "bm_unit_pct": "{1}\u202f%",
	}}
	for _, tt := range []struct {
		mib  float64
		want template.HTML
	}{
		{1.9, "1,9\u00a0Mio"},
		{20.9, "20,9\u00a0Mio"},
		{602, "602\u00a0Mio"},
		{2129, "2,08\u00a0Gio"},
	} {
		if got, err := fr.MiB(tt.mib); err != nil || got != tt.want {
			t.Errorf("MiB(%v) = %q, %v, want %q", tt.mib, got, err, tt.want)
		}
	}
	if got, err := fr.Pct(163); err != nil || got != "163\u202f%" {
		t.Errorf("Pct(163) = %q, %v", got, err)
	}
}

func TestLoadBench(t *testing.T) {
	langs, err := loadLangs(i18nFS)
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadBench(dataFS, langs)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range append(d.Go, d.Poly...) {
		if len(c.Ticks) < 2 || c.Ticks[0].At != 0 || c.Ticks[len(c.Ticks)-1].At != 100 {
			t.Errorf("%s %s: ticks %v do not run from 0 to 100", c.Op, c.Input, c.Ticks)
		}
		for _, r := range c.Rows {
			if r.Fail == "" && (r.Width <= 0 || r.Width > 100) {
				t.Errorf("%s %s: %s: width %v", c.Op, c.Input, r.Lib, r.Width)
			}
		}
	}
	if len(d.Go) == 0 || d.Go[0].Gain <= 1 {
		t.Errorf("no gain on the first Go chart")
	}
	for _, c := range d.Poly {
		if c.Floor > 0 && (c.FloorAt < 0 || c.FloorAt > 100) {
			t.Errorf("%s %s: floor at %v%%, off the scale", c.Op, c.Input, c.FloorAt)
		}
	}
	if len(d.Res) == 0 {
		t.Errorf("no CPU and memory figures")
	}
}

func TestCountriesSortByName(t *testing.T) {
	p := &page{
		Lang: &lang{Code: "de"},
		P:    map[string]string{"country_AT": "Österreich", "country_NL": "Niederlande", "country_PL": "Polen"},
		Comp: &compData{Countries: []*compCountry{{Code: "AT", EU: true}, {Code: "PL", EU: true}, {Code: "NL", EU: true}}},
	}
	var got []string
	for _, c := range p.Countries(true) {
		got = append(got, c.Code)
	}
	if want := "NL AT PL"; joinSpace(got) != want {
		t.Errorf("got %q, want %q", joinSpace(got), want)
	}
}

func TestDetailsSortByName(t *testing.T) {
	p := &page{
		Lang: &lang{Code: "de"},
		P:    map[string]string{"country_AT": "Österreich", "country_NL": "Niederlande", "country_PL": "Polen"},
		Comp: &compData{Details: []*compDetail{{Code: "AT"}, {Code: "NL"}, {Code: "PL"}}},
	}
	var got []string
	for _, d := range p.Details() {
		got = append(got, d.Code)
	}
	if want := "NL AT PL"; joinSpace(got) != want {
		t.Errorf("got %q, want %q", joinSpace(got), want)
	}
	if p.Comp.Details[0].Code != "AT" {
		t.Error("Details sorted the data in place")
	}
}

func joinSpace(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += " "
		}
		out += v
	}
	return out
}

func TestLoadBenchOursDate(t *testing.T) {
	langs, err := loadLangs(i18nFS)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		json string
		ok   bool
	}{
		{`{"date": "2026-11-22", "poly_date": "2026-11-22"}`, true},
		{`{"date": "2026-11-22", "poly_date": "2026-11-22", "ours_date": "2026-12-05", "ours_version": "829d049"}`, true},
		{`{"date": "2026-11-22", "poly_date": "2026-11-22", "ours_date": "2026-12-05"}`, false},
		{`{"date": "2026-11-22", "poly_date": "2026-11-22", "ours_version": "829d049"}`, false},
		{`{"date": "2026-11-22", "poly_date": "2026-12-06", "ours_date": "2026-12-05", "ours_version": "829d049"}`, false},
		{`{"date": "2026-11-22", "poly_date": "2026-11-22", "ours_date": "2026-11-22", "ours_version": "829d049"}`, false},
	}
	for _, tt := range tests {
		fsys := fstest.MapFS{"data/benchmarks.json": {Data: []byte(tt.json)}}
		if _, err := loadBench(fsys, langs); (err == nil) != tt.ok {
			t.Errorf("%s: error %v, want ok = %v", tt.json, err, tt.ok)
		}
	}
}

func TestLoadComp(t *testing.T) {
	langs, err := loadLangs(i18nFS)
	if err != nil {
		t.Fatal(err)
	}
	d, err := loadComp(dataFS, langs)
	if err != nil {
		t.Fatal(err)
	}
	if r := d.Reliability; r == nil || len(r.Scores) == 0 {
		t.Error("no measured reliability")
	}
}

// TestLoadCompReliability breaks the reliability of data/compliance.json one
// field at a time.
func TestLoadCompReliability(t *testing.T) {
	langs, err := loadLangs(i18nFS)
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(dataFS, "data/compliance.json")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		spoil func(r map[string]any, sc map[string]any)
	}{
		{"no date", func(r, _ map[string]any) { delete(r, "date") }},
		{"no version", func(r, _ map[string]any) { delete(r, "version") }},
		{"no scores", func(r, _ map[string]any) { r["scores"] = []any{} }},
		{"unknown country", func(_, sc map[string]any) { sc["country"] = "ZZ" }},
		{"score above 100", func(_, sc map[string]any) { sc["score"] = 101 }},
		{"cases not valid + invalid", func(_, sc map[string]any) { sc["cases"] = 1 }},
		{"more accepted than valid", func(_, sc map[string]any) { sc["valid"] = []int{3, 2}; sc["cases"] = 2 + 351 }},
		{"no PDFs", func(r, _ map[string]any) { r["pdfs"] = []int{0, 0} }},
		{"more flagged than files", func(r, _ map[string]any) { r["flagged"] = []int{27, 26} }},
	}
	for _, tt := range tests {
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		r := m["reliability"].(map[string]any)
		sc := r["scores"].([]any)[0].(map[string]any)
		tt.spoil(r, sc)
		broken, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		fsys := fstest.MapFS{"data/compliance.json": {Data: broken}}
		if _, err := loadComp(fsys, langs); err == nil {
			t.Errorf("%s: no error", tt.name)
		}
	}
}

// TestLoadCompSorted checks that the countries, the details and the scores of
// data/compliance.json must stay sorted by country code: a change that adds
// a country then inserts it where no other change does.
func TestLoadCompSorted(t *testing.T) {
	langs, err := loadLangs(i18nFS)
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(dataFS, "data/compliance.json")
	if err != nil {
		t.Fatal(err)
	}
	swap := func(list []any) { list[0], list[1] = list[1], list[0] }
	tests := []struct {
		name  string
		spoil func(m map[string]any)
	}{
		{"countries", func(m map[string]any) { swap(m["countries"].([]any)) }},
		{"details", func(m map[string]any) { swap(m["details"].([]any)) }},
		{"reliability scores", func(m map[string]any) {
			r := m["reliability"].(map[string]any)
			sc := r["scores"].([]any)[0].(map[string]any)
			before := map[string]any{"country": "AT", "score": 100, "cases": 2, "valid": []int{1, 1}, "invalid": []int{1, 1}}
			r["scores"] = []any{sc, before}
		}},
	}
	for _, tt := range tests {
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		tt.spoil(m)
		broken, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		fsys := fstest.MapFS{"data/compliance.json": {Data: broken}}
		if _, err := loadComp(fsys, langs); err == nil || !strings.Contains(err.Error(), "sorted by country code") {
			t.Errorf("%s out of order: error %v", tt.name, err)
		}
	}
}

// TestTextsSorted checks that each translation lists the names of the
// countries (country_XX) by country code, and the texts of the checkpoints
// of a country (cp_xx_*) together, the countries by code.
func TestTextsSorted(t *testing.T) {
	files, err := fs.Glob(i18nFS, "i18n/*.json")
	if err != nil {
		t.Fatal(err)
	}
	countryRE := regexp.MustCompile(`^country_([A-Z]{2})$`)
	checkRE := regexp.MustCompile(`^cp_([a-z]{2})_`)
	for _, name := range files {
		data, err := fs.ReadFile(i18nFS, name)
		if err != nil {
			t.Fatal(err)
		}
		keys := textKeys(t, name, data)
		countries := make(map[string]bool)
		var codes []string
		for _, k := range keys {
			if m := countryRE.FindStringSubmatch(k); m != nil {
				countries[strings.ToLower(m[1])] = true
				codes = append(codes, m[1])
			}
		}
		if !slices.IsSorted(codes) {
			t.Errorf("%s: country_* not sorted by code: %s", name, strings.Join(codes, " "))
		}
		var groups []string // the country of each run of cp_xx_* texts
		for _, k := range keys {
			if m := checkRE.FindStringSubmatch(k); m != nil && countries[m[1]] {
				if len(groups) == 0 || groups[len(groups)-1] != m[1] {
					groups = append(groups, m[1])
				}
			}
		}
		if !slices.IsSorted(groups) || len(slices.Compact(slices.Clone(groups))) != len(groups) {
			t.Errorf("%s: cp_xx_* not grouped by country and sorted by code: %s", name, strings.Join(groups, " "))
		}
	}
}

// textKeys returns the keys of the "text" object of a translation, in the
// order of the file.
func textKeys(t *testing.T, name string, data []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	var keys []string
	depth, inText := 0, false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return keys
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		switch v := tok.(type) {
		case json.Delim:
			if v == '{' || v == '[' {
				depth++
			} else {
				depth--
				inText = inText && depth > 1
			}
		case string:
			if depth == 1 && v == "text" && dec.More() {
				inText = true
				continue
			}
			if inText && depth == 2 {
				keys = append(keys, v)
				var value string
				if err := dec.Decode(&value); err != nil {
					t.Fatalf("%s: %s: %v", name, v, err)
				}
			}
		}
	}
}
