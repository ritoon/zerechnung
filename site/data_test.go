package main

import (
	"encoding/json"
	"io/fs"
	"testing"
	"testing/fstest"
)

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
