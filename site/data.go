package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

// compData is the compliance page, read from data/compliance.json: for each
// country, the e-invoicing obligations and what ZeRechnung checks. The
// facts come from the wiki pages Normes-européennes-par-pays and
// Ce-que-valide-ZeRechnung; the texts are in the translations.
type compData struct {
	AsOf        string         `json:"asof"` // date of the facts, YYYY-MM-DD
	Countries   []*compCountry `json:"countries"`
	Details     []*compDetail  `json:"details"`
	Reliability *compRel       `json:"reliability"` // the verdicts measured against the reference validators
}

// compRel is the reliability of the verdicts of ZeRechnung, measured by the
// conformance cases and the corpus survey of github.com/ritoon/invoice-bench.
type compRel struct {
	Date    string `json:"date"`    // of the measurement, YYYY-MM-DD
	Version string `json:"version"` // commit of ZeRechnung measured
	// Scores are the confidence scores, one per country with conformance
	// cases: 100 × √(S × D), S the share of valid cases accepted, D the mean
	// detection of the expected rules.
	Scores  []relScore `json:"scores"`
	PDFs    [2]int     `json:"pdfs"`    // PDFs of the corpus whose XML is extracted, out of how many
	Flagged [2]int     `json:"flagged"` // valid XML of the corpus flagged, out of how many; the official schematrons flag as many
}

// relScore is the confidence score of ZeRechnung on the conformance cases of
// one country.
type relScore struct {
	Country string `json:"country"`
	Score   int    `json:"score"`
	Cases   int    `json:"cases"`   // cases the reference judged
	Valid   [2]int `json:"valid"`   // valid cases accepted, out of how many
	Invalid [2]int `json:"invalid"` // invalid cases rejected with an expected rule, out of how many
}

// compCountry is one row of the overview. The name of the country is the
// text country_<code>.
type compCountry struct {
	Code  string      `json:"code"`
	EU    bool        `json:"eu"`
	B2G   string      `json:"b2g"` // "since 2014", "from 2027", "none"… (see Status)
	B2B   string      `json:"b2b"`
	Cover [][2]string `json:"cover"` // format, and yes, partial or no
}

// compDetail lists the checkpoints of one country.
type compDetail struct {
	Code   string      `json:"code"`
	Guide  string      `json:"guide"` // page of the wiki with a guide for the country
	Checks []compCheck `json:"checks"`
}

// compCheck is one checkpoint: what a country requires, whether ZeRechnung
// checks it, and with which rule sets.
type compCheck struct {
	Text   string   `json:"text"`   // key of the text
	Status string   `json:"status"` // yes, partial or no
	Rules  []string `json:"rules"`  // rule sets or functions of ZeRechnung
}

var statusKinds = map[string]bool{
	"since": true, "from": true, "planned": true, "reception": true,
	"request": true, "voluntary": false, "none": false,
}

func loadComp(fsys fs.FS, langs []*lang) (*compData, error) {
	const name = "data/compliance.json"
	d := new(compData)
	if err := decode(fsys, name, d); err != nil {
		return nil, err
	}
	src := sourceText(langs)
	need := func(key string) error {
		if _, ok := src[key]; !ok {
			return fmt.Errorf("%s: no text %q in %s.json", name, key, sourceLang)
		}
		return nil
	}
	// The lists are sorted by country code, so that two changes that add a
	// country each insert it at a different place.
	if err := sortedBy(name+": countries", d.Countries, func(c *compCountry) string { return c.Code }); err != nil {
		return nil, err
	}
	if err := sortedBy(name+": details", d.Details, func(c *compDetail) string { return c.Code }); err != nil {
		return nil, err
	}
	if r := d.Reliability; r != nil {
		if err := sortedBy(name+": reliability scores", r.Scores, func(s relScore) string { return s.Country }); err != nil {
			return nil, err
		}
	}
	seen := make(map[string]bool)
	for _, c := range d.Countries {
		if seen[c.Code] {
			return nil, fmt.Errorf("%s: %s twice", name, c.Code)
		}
		seen[c.Code] = true
		if err := need("country_" + c.Code); err != nil {
			return nil, err
		}
		if _, ok := flags[c.Code]; !ok {
			return nil, fmt.Errorf("%s: %s: no flag in flags.go", name, c.Code)
		}
		for _, s := range []string{c.B2G, c.B2B} {
			kind, year, _ := strings.Cut(s, " ")
			withYear, ok := statusKinds[kind]
			if !ok || withYear != (year != "") {
				return nil, fmt.Errorf("%s: %s: status %q", name, c.Code, s)
			}
		}
		for _, cv := range c.Cover {
			if !validStatus(cv[1]) {
				return nil, fmt.Errorf("%s: %s: %s: status %q", name, c.Code, cv[0], cv[1])
			}
		}
	}
	for _, dt := range d.Details {
		if !seen[dt.Code] {
			return nil, fmt.Errorf("%s: details of %s, which the overview does not list", name, dt.Code)
		}
		if err := need("cp_" + strings.ToLower(dt.Code) + "_intro"); err != nil {
			return nil, err
		}
		for _, ck := range dt.Checks {
			if err := need(ck.Text); err != nil {
				return nil, err
			}
			if !validStatus(ck.Status) {
				return nil, fmt.Errorf("%s: %s: status %q", name, ck.Text, ck.Status)
			}
		}
	}
	if r := d.Reliability; r != nil {
		if r.Date == "" || r.Version == "" || len(r.Scores) == 0 {
			return nil, fmt.Errorf("%s: reliability: want a date, a version and scores", name)
		}
		for _, sc := range r.Scores {
			if !seen[sc.Country] {
				return nil, fmt.Errorf("%s: reliability: %s, which the overview does not list", name, sc.Country)
			}
			if sc.Score < 0 || sc.Score > 100 || sc.Cases != sc.Valid[1]+sc.Invalid[1] || !fraction(sc.Valid) || !fraction(sc.Invalid) {
				return nil, fmt.Errorf("%s: reliability: %s: want a score out of 100 and cases = valid + invalid", name, sc.Country)
			}
		}
		if !fraction(r.PDFs) || !fraction(r.Flagged) {
			return nil, fmt.Errorf("%s: reliability: want pdfs and flagged as [count, out of]", name)
		}
	}
	return d, nil
}

// sortedBy reports an error when the keys of list are not in increasing
// order.
func sortedBy[T any](what string, list []T, key func(T) string) error {
	for i := 1; i < len(list); i++ {
		if prev, k := key(list[i-1]), key(list[i]); k <= prev {
			return fmt.Errorf("%s: %s after %s, want them sorted by country code", what, k, prev)
		}
	}
	return nil
}

// fraction reports whether f is a count out of a positive total.
func fraction(f [2]int) bool { return f[1] > 0 && f[0] >= 0 && f[0] <= f[1] }

func validStatus(s string) bool { return s == "yes" || s == "partial" || s == "no" }

// Countries returns the countries of the overview, in or out of the EU,
// sorted by their name in the language of the page.
func (p *page) Countries(eu bool) []*compCountry {
	var cs []*compCountry
	for _, c := range p.Comp.Countries {
		if c.EU == eu {
			cs = append(cs, c)
		}
	}
	slices.SortFunc(cs, func(a, b *compCountry) int {
		return strings.Compare(fold(p.P["country_"+a.Code]), fold(p.P["country_"+b.Code]))
	})
	return cs
}

// Details returns the checkpoints of the countries, sorted by their name in
// the language of the page, as the overview.
func (p *page) Details() []*compDetail {
	ds := slices.Clone(p.Comp.Details)
	slices.SortFunc(ds, func(a, b *compDetail) int {
		return strings.Compare(fold(p.P["country_"+a.Code]), fold(p.P["country_"+b.Code]))
	})
	return ds
}

// Country returns the name of a country in the language of the page.
func (p *page) Country(code string) template.HTML { return p.T["country_"+code] }

// Status writes an obligation of the overview: "since 2014", "from 2027".
func (p *page) Status(s string) (template.HTML, error) {
	kind, year, _ := strings.Cut(s, " ")
	if kind == "none" {
		return `<span class="none" aria-label="` + template.HTML(template.HTMLEscapeString(p.P["cp_none"])) + `">—</span>`, nil
	}
	if year == "" {
		return p.Fmt("cp_" + kind)
	}
	return p.Fmt("cp_"+kind, year)
}

// Date writes a YYYY-MM-DD date in the language of the page.
func (p *page) Date(iso string) (string, error) {
	y, m, ok := strings.Cut(iso, "-")
	m, d, ok2 := strings.Cut(m, "-")
	mi, err := strconv.Atoi(m)
	if !ok || !ok2 || err != nil || mi < 1 || mi > 12 {
		return "", fmt.Errorf("date %q: want YYYY-MM-DD", iso)
	}
	months := strings.Split(p.P["months"], ",")
	if len(months) != 12 {
		return "", fmt.Errorf("i18n/%s.json: months must list the 12 months, separated by commas", p.Lang.Code)
	}
	d = strings.TrimPrefix(d, "0")
	month := strings.TrimSpace(months[mi-1])
	switch p.Lang.Code {
	case "en":
		return d + " " + month + " " + y, nil
	case "de":
		return d + ". " + month + " " + y, nil
	case "es", "pt":
		return d + " de " + month + " de " + y, nil
	default:
		return d + " " + month + " " + y, nil
	}
}

// decode reads a JSON file, refusing unknown fields.
func decode(fsys fs.FS, name string, v any) error {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func sourceText(langs []*lang) map[string]string {
	for _, l := range langs {
		if l.Code == sourceLang {
			return l.Text
		}
	}
	return nil
}

// fold lowers s and removes the accents of Latin letters, so that names
// sort as a reader expects: Österreich among the O.
func fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if f, ok := accents[r]; ok {
			r = f
		}
		b.WriteRune(r)
	}
	return b.String()
}

var accents = func() map[rune]rune {
	m := make(map[rune]rune)
	for base, list := range map[rune]string{
		'a': "àáâãäåā", 'c': "çčć", 'e': "èéêëēě", 'i': "ìíîïī", 'n': "ñň",
		'o': "òóôõöøō", 'u': "ùúûüūů", 'y': "ýÿ", 's': "šś", 'z': "žźż", 'r': "ř",
	} {
		for _, r := range list {
			m[r] = base
		}
	}
	return m
}()
