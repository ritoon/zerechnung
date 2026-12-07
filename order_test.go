package zerechnung

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The catalogues that most pull requests extend are sorted, so that two pull
// requests that each add an entry insert it at different places, where git
// merges them without a conflict. The tests below check the order and say
// where an entry out of place belongs.

// sortKey is the key of an entry of a catalogue of the READMEs: lower case,
// without the marks of code and emphasis, nor the flags of the countries.
func sortKey(s string) string {
	s = strings.Map(func(r rune) rune {
		if isFlagLetter(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(strings.NewReplacer("`", "", "*", "").Replace(strings.ToLower(s)))
}

// isFlagLetter reports whether r is a regional indicator symbol, two of
// which make the emoji flag of a country.
func isFlagLetter(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// startsWithFlag reports whether s starts with the emoji flag of a country.
func startsWithFlag(s string) bool {
	r := []rune(s)
	return len(r) >= 2 && isFlagLetter(r[0]) && isFlagLetter(r[1])
}

// checkSorted reports the first entry of list that is not in increasing
// order of its key.
func checkSorted(t *testing.T, what string, list []string, key func(string) string) {
	t.Helper()
	if len(list) < 2 {
		t.Errorf("%s: %d entries, the test reads the wrong lines", what, len(list))
		return
	}
	for i := 1; i < len(list); i++ {
		if prev, k := key(list[i-1]), key(list[i]); k <= prev {
			t.Errorf("%s: %q comes after %q: insert each entry at its place in the order", what, short(list[i]), short(list[i-1]))
			return
		}
	}
}

func short(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

// readmeSection returns the lines of the section of a README under heading,
// up to the next heading of the same level.
func readmeSection(t *testing.T, file, heading string) []string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	i := slices.Index(lines, heading)
	if i < 0 {
		t.Fatalf("%s: no heading %q", file, heading)
	}
	lines = lines[i+1:]
	if j := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "## ") }); j >= 0 {
		lines = lines[:j]
	}
	return lines
}

// tableRows returns the body rows of the first table of lines.
func tableRows(lines []string) []string {
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "|---") })
	if i < 0 {
		return nil
	}
	var rows []string
	for _, l := range lines[i+1:] {
		if !strings.HasPrefix(l, "| ") {
			break
		}
		rows = append(rows, l)
	}
	return rows
}

func firstCell(row string) string {
	cell, _, _ := strings.Cut(strings.TrimPrefix(row, "| "), " | ")
	return sortKey(cell)
}

// TestReadmeSorted checks the order of the catalogues of README.md: the
// countries of What's supported and the packages by name, the limitations by
// their text. Each country of What's supported starts with its flag.
func TestReadmeSorted(t *testing.T) {
	countries := tableRows(readmeSection(t, "README.md", "## What's supported"))
	checkSorted(t, "README.md, What's supported", countries, firstCell)
	for _, row := range countries {
		if !startsWithFlag(strings.TrimPrefix(row, "| ")) {
			t.Errorf("README.md, What's supported: %q has no flag: start the country with its emoji flag", short(row))
		}
	}
	checkSorted(t, "README.md, Packages", tableRows(readmeSection(t, "README.md", "## Packages")), firstCell)
	var items []string
	for _, l := range readmeSection(t, "README.md", "## Limitations") {
		if item, ok := strings.CutPrefix(l, "- "); ok {
			items = append(items, item)
		}
	}
	checkSorted(t, "README.md, Limitations", items, sortKey)
}

var fxVar = regexp.MustCompile(`FX_[A-Z0-9_]+`)

// TestArtefactsSorted checks that the artefacts are sorted by their FX_*
// variable: the table of conformance/README.md, the blocks of
// conformance/fetch.sh that fetch them, by the smallest variable each sets,
// and the variables it prints.
func TestArtefactsSorted(t *testing.T) {
	lastVar := func(row string) string {
		cells := strings.Split(strings.TrimSuffix(row, " |"), " | ")
		return fxVar.FindString(cells[len(cells)-1])
	}
	checkSorted(t, "conformance/README.md, Artefacts", tableRows(readmeSection(t, "conformance/README.md", "## Artefacts")), lastVar)

	data, err := os.ReadFile("conformance/fetch.sh")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	start := strings.Index(src, "\ndone\n")
	end := strings.Index(src, "\nvars=(\n")
	if start < 0 || end < start {
		t.Fatal("conformance/fetch.sh: no loop over the tools or no vars=(")
	}
	var blocks []string
	for block := range strings.SplitSeq(src[start:end], "\n\n") {
		var comment []string
		for l := range strings.SplitSeq(block, "\n") {
			if strings.HasPrefix(l, "#") {
				comment = append(comment, l)
			}
		}
		if vars := fxVar.FindAllString(strings.Join(comment, "\n"), -1); len(vars) > 0 {
			blocks = append(blocks, slices.Min(vars))
		}
	}
	checkSorted(t, "conformance/fetch.sh, blocks", blocks, func(s string) string { return s })

	var printed []string
	for l := range strings.SplitSeq(src[end:], "\n") {
		if strings.HasPrefix(l, "\t\"FX_") {
			printed = append(printed, fxVar.FindString(l))
		}
	}
	checkSorted(t, "conformance/fetch.sh, vars", printed, func(s string) string { return s })
}
