package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"math"
	"slices"
	"strconv"
	"strings"
)

// benchData holds the benchmark results shown on the benchmarks page, read
// from data/benchmarks.json. The figures come from github.com/ritoon/invoice-bench:
// the Go ones from go/results (published in the wiki page Benchmarks), those of
// the other languages from results/<date>/tables.md; the texts are in the
// translations.
type benchData struct {
	Date       string        `json:"date"`        // of the Go campaign, YYYY-MM-DD
	Version    string        `json:"version"`     // of ZeRechnung in the Go campaign
	Go         []*benchChart `json:"go"`          // ZeRechnung and the other Go libraries
	PolyDate   string        `json:"poly_date"`   // of the campaign across languages
	PolyCommit string        `json:"poly_commit"` // of the code of ZeRechnung in that campaign
	Poly       []*benchChart `json:"poly"`        // the fastest library of each language
	Memory     *memData      `json:"memory"`      // what one call allocates
	Res        []*benchRes   `json:"resources"`   // CPU and memory, by language
	// OursDate and OursVersion, when set, date the rows of ZeRechnung, measured
	// again after both campaigns at that commit, with the same harness and
	// machine; the other rows keep the dates of their campaign.
	OursDate    string `json:"ours_date"`
	OursVersion string `json:"ours_version"`
}

// memData is the memory one call of each operation allocates: bytes, and the
// number of allocations where the language counts them.
type memData struct {
	Go   []*benchChart `json:"go"`
	Poly []*benchChart `json:"poly"` // the lightest library of each language
}

// benchChart is one operation on one input: a bar per library.
type benchChart struct {
	Op    string  `json:"op"`    // key of the name of the operation
	Input string  `json:"input"` // key of the description of the input
	Floor float64 `json:"floor"` // a reference value drawn as a dashed line, if shown
	// FloorLib is the generic PDF or XML library that sets the floor on the
	// page of all languages; empty for the floors of encoding/xml.
	FloorLib  string      `json:"floor_lib"`
	FloorText string      `json:"floor_text"` // key of the text of the floor: bm_floor, or bm_floor_generic with FloorLib
	Rows      []*benchRow `json:"rows"`

	Mem     bool        `json:"-"` // bytes allocated per call rather than durations
	Ticks   []benchTick `json:"-"` // a line per power of ten
	FloorAt float64     `json:"-"` // position of the floor, in percent
	Flagged bool        `json:"-"` // whether the rows say how many valid invoices they flag
	Gain    float64     `json:"-"` // how many times ZeRechnung is faster than the next library
}

// benchRow is the result of one library.
type benchRow struct {
	Lib     string   `json:"lib"`
	Lang    string   `json:"lang"`    // programming language, on the page of all languages
	US      float64  `json:"us"`      // time per operation, in µs; 0 if it failed
	KB      float64  `json:"kb"`      // bytes allocated per call, in KB of 1024 bytes, on a memory chart
	Allocs  *float64 `json:"allocs"`  // allocations per call, on a memory chart, if the language counts them
	Fail    string   `json:"fail"`    // key of why it failed
	Note    string   `json:"note"`    // key of a remark on the result
	Flagged *int     `json:"flagged"` // valid invoices of the corpus it reports as invalid

	V      float64 `json:"-"` // the value shown: US, or KB on a memory chart
	Ours   bool    `json:"-"`
	Best   bool    `json:"-"` // fastest, or lightest, of the chart
	Width  float64 `json:"-"` // length of the bar, in percent
	Factor float64 `json:"-"` // value divided by the best value
}

// benchRes is the CPU and memory use of one language: one process per
// library and per benchmark.
type benchRes struct {
	Lang string     `json:"lang"`
	Note string     `json:"note"` // key of a remark on the row
	RSS  [3]float64 `json:"rss"`  // peak resident memory of a process in MiB: lowest, median, highest
	CPU  [2]float64 `json:"cpu"`  // CPU time over wall time in percent: median, highest

	Ours bool `json:"-"`
}

// benchTick is a grid line of a chart.
type benchTick struct {
	V  float64 // µs, or KB on a memory chart
	At float64 // position, in percent
}

// loadBench reads data/benchmarks.json and lays out its charts: bar lengths
// are on a logarithmic scale, a grid line per power of ten.
func loadBench(fsys fs.FS, langs []*lang) (*benchData, error) {
	const name = "data/benchmarks.json"
	d := new(benchData)
	if err := decode(fsys, name, d); err != nil {
		return nil, err
	}
	if (d.OursDate == "") != (d.OursVersion == "") {
		return nil, fmt.Errorf("%s: ours_date and ours_version go together", name)
	}
	if d.OursDate != "" && (d.OursDate <= d.Date || d.OursDate <= d.PolyDate) {
		return nil, fmt.Errorf("%s: ours_date %s is not after both campaigns", name, d.OursDate)
	}
	src := sourceText(langs)
	charts := slices.Concat(d.Go, d.Poly)
	if m := d.Memory; m != nil {
		for _, c := range slices.Concat(m.Go, m.Poly) {
			c.Mem = true
			charts = append(charts, c)
		}
	}
	for _, c := range charts {
		if err := layoutChart(name, c, src); err != nil {
			return nil, err
		}
	}
	for _, r := range d.Res {
		rss, cpu := r.RSS, r.CPU
		if rss[0] <= 0 || rss[0] > rss[1] || rss[1] > rss[2] || cpu[0] <= 0 || cpu[0] > cpu[1] {
			return nil, fmt.Errorf("%s: resources of %s: want rss [lowest, median, highest] and cpu [median, highest]", name, r.Lang)
		}
		if _, ok := src[r.Note]; r.Note != "" && !ok {
			return nil, fmt.Errorf("%s: resources of %s: no text %q in %s.json", name, r.Lang, r.Note, sourceLang)
		}
		r.Ours = r.Lang == "Go"
	}
	if len(d.Res) > 0 && !slices.ContainsFunc(d.Res, func(r *benchRes) bool { return r.Ours }) {
		return nil, fmt.Errorf("%s: resources: no Go row", name)
	}
	return d, nil
}

// layoutChart checks the rows of a chart and places its bars and grid lines.
func layoutChart(name string, c *benchChart, src map[string]string) error {
	if c.FloorText == "" {
		c.FloorText = "bm_floor"
		if c.FloorLib != "" {
			c.FloorText = "bm_floor_generic"
		}
	}
	keys := []string{c.Op, c.Input}
	if c.Floor > 0 {
		keys = append(keys, c.FloorText)
	}
	var timed []*benchRow
	for _, r := range c.Rows {
		keys = append(keys, r.Fail, r.Note)
		r.Ours = r.Lib == "ZeRechnung"
		if r.Flagged != nil {
			c.Flagged = true
		}
		r.V = r.US
		if c.Mem {
			if r.US != 0 {
				return fmt.Errorf("%s: %s, %s: a memory chart gives kb, not us", name, c.Op, r.Lib)
			}
			r.V = r.KB
		} else if r.KB != 0 || r.Allocs != nil {
			return fmt.Errorf("%s: %s, %s: a time chart gives us, not kb or allocs", name, c.Op, r.Lib)
		}
		switch {
		case r.V > 0 && r.Fail == "":
			timed = append(timed, r)
		case r.V == 0 && r.Fail != "":
		default:
			return fmt.Errorf("%s: %s, %s: give either a value or a reason for the failure", name, c.Op, r.Lib)
		}
	}
	if !slices.IsSortedFunc(timed, func(a, b *benchRow) int { return cmpFloat(a.V, b.V) }) {
		return fmt.Errorf("%s: %s %s: sort the rows from the best", name, c.Op, c.Input)
	}
	if len(timed) < 2 || !slices.ContainsFunc(timed, func(r *benchRow) bool { return r.Ours }) {
		return fmt.Errorf("%s: %s %s: at least ZeRechnung and one other library", name, c.Op, c.Input)
	}
	for _, k := range keys {
		if _, ok := src[k]; k != "" && !ok {
			return fmt.Errorf("%s: %s: no text %q in %s.json", name, c.Op, k, sourceLang)
		}
	}

	// The scale runs from the power of ten below the best value to the power
	// of ten above the worst, and covers the floor.
	best, worst := timed[0].V, timed[len(timed)-1].V
	if c.Floor > 0 {
		best, worst = min(best, c.Floor), max(worst, c.Floor)
	}
	lo := int(math.Ceil(math.Log10(best))) - 1
	hi := int(math.Ceil(math.Log10(worst)))
	pos := func(v float64) float64 {
		return math.Round(1000*(math.Log10(v)-float64(lo))/float64(hi-lo)) / 10
	}
	for e := lo; e <= hi; e++ {
		v := math.Pow(10, float64(e))
		c.Ticks = append(c.Ticks, benchTick{V: v, At: pos(v)})
	}
	for _, r := range timed {
		r.Width = pos(r.V)
		r.Factor = r.V / timed[0].V
	}
	timed[0].Best = true
	if c.Floor > 0 {
		c.FloorAt = pos(c.Floor)
	}
	if timed[0].Ours && !c.Mem {
		c.Gain = timed[1].V / timed[0].V
	}
	return nil
}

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

// Val writes a value of chart c: a duration in µs, or a size in KB.
func (p *page) Val(c *benchChart, v float64) string {
	if c.Mem {
		return p.size(v, false)
	}
	return p.num(v, false)
}

// TickVal writes the value of a grid line of chart c.
func (p *page) TickVal(c *benchChart, v float64) string {
	if c.Mem {
		return p.size(v, true)
	}
	return p.num(v, true)
}

// size writes a size given in KB of 1024 bytes, as the wiki does: 8,0 KB,
// 245 KB, 1,3 MB, 65,6 MB. Grid lines are powers of ten in KB, and 1000 KB
// is written 1 MB, 10 000 KB 10 MB: 2.4 % off, which a logarithmic scale
// does not show.
func (p *page) size(kb float64, tick bool) string {
	v, unit, prec := kb, p.P["unit_kb"], 0
	switch {
	case kb >= 1000 && tick:
		v, unit = kb/1000, p.P["unit_mb"]
	case kb >= 1000:
		v, unit, prec = kb/1024, p.P["unit_mb"], 1
		if v >= 100 {
			prec = 0
		}
	case kb < 10 && !(tick && kb >= 1):
		prec = 1
	}
	return p.decimal(strconv.FormatFloat(v, 'f', prec, 64)) + "\u00a0" + unit
}

// Allocs writes a number of allocations: 1 allocation, 2 376 allocations.
func (p *page) Allocs(n float64) (template.HTML, error) {
	if n == 1 {
		return p.T["bm_alloc_one"], nil
	}
	return p.Fmt("bm_allocs", p.count(n))
}

// count writes a whole number with the digit grouping of the language:
// 24,617 in English, 24 617 (narrow no-break space) elsewhere.
func (p *page) count(n float64) string {
	s := strconv.FormatInt(int64(math.Round(n)), 10)
	sep := "\u202f"
	if p.Lang.Code == "en" {
		sep = ","
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(c)
	}
	return b.String()
}

// Dur writes a duration given in µs, as the wiki does: 3,0 µs, 124 µs,
// 1,14 ms.
func (p *page) Dur(us float64) string {
	return p.num(us, false)
}

// Tick writes the duration of a grid line: 10 µs, 1 ms.
func (p *page) Tick(us float64) string {
	return p.num(us, true)
}

func (p *page) num(us float64, tick bool) string {
	v, unit, prec := us, "µs", 1
	switch {
	case us < 1:
		v, unit, prec = us*1000, "ns", 0
	case us >= 1e6:
		v, unit, prec = us/1e6, "s", 2
	case us >= 1000:
		v, unit, prec = us/1000, "ms", 2
	case us >= 100:
		prec = 0
	}
	if tick {
		prec = 0
	}
	return p.decimal(strconv.FormatFloat(v, 'f', prec, 64)) + " " + unit
}

// Times writes a ratio: ×2,5, ×15.
func (p *page) Times(f float64) string {
	prec := 1
	if f >= 10 {
		prec = 0
	}
	return "×" + p.decimal(strconv.FormatFloat(f, 'f', prec, 64))
}

// MiB writes a memory size given in MiB: 7,2 Mio, 602 Mio, 2,08 Gio.
func (p *page) MiB(v float64) (template.HTML, error) {
	key, prec := "bm_unit_mib", 1
	switch {
	case v >= 1000:
		key, v, prec = "bm_unit_gib", v/1024, 2
	case v >= 100:
		prec = 0
	}
	return p.Fmt(key, p.decimal(strconv.FormatFloat(v, 'f', prec, 64)))
}

// Pct writes a percentage: 163 %, 163%.
func (p *page) Pct(v float64) (template.HTML, error) {
	return p.Fmt("bm_unit_pct", strconv.FormatFloat(v, 'f', 0, 64))
}

// decimal uses the decimal separator of the language of the page.
func (p *page) decimal(s string) string {
	if p.Lang.Code == "en" {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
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

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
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
