package de

import (
	"math/big"
	"runtime"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/race"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

func TestXSRat(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string // "" when the value is not a decimal
	}{
		{"12.50", "25/2"},
		{" \n+0.5\t", "1/2"},
		{"-.5", "-1/2"},
		{"5.", "5"},
		{"10.000000000000000000", "10"}, // 18 decimals, beyond int64
		{"168125.0000000", "168125"},
		{"", ""},
		{".", ""},
		{"+", ""},
		{"1e5", ""},
		{"1/2", ""},
		{"0x10", ""},
		{"1_000", ""},
		{"1,5", ""},
		{"1.2.3", ""},
		{" 1", ""},
	} {
		got, ok := xsRat(&xmltree.Node{Text: c.in})
		switch {
		case c.want == "" && ok:
			t.Errorf("xsRat(%q) = %v, want an error", c.in, got)
		case c.want != "" && !ok:
			t.Errorf("xsRat(%q) failed, want %s", c.in, c.want)
		case c.want != "":
			if want, _ := new(big.Rat).SetString(c.want); got.Cmp(want) != 0 {
				t.Errorf("xsRat(%q) = %v, want %s", c.in, got, c.want)
			}
		}
	}
	if _, ok := xsRat(nil); ok {
		t.Error("xsRat(nil) succeeded")
	}
}

// TestEmptyLeafLargeText checks that PEPPOL-EN16931-R008, which looks for
// empty elements, does not copy the text of a leaf to find out. With
// normalize-space() computed in full, the attachment of
// XRECHNUNG_Elektron.cii.xml (1.3 MB of base64) took 0.4 ms to scan, and a
// base64 text in lines of 76 characters was copied twice.
func TestEmptyLeafLargeText(t *testing.T) {
	if race.Enabled {
		t.Skip("the race detector allocates")
	}
	const size = 1 << 20
	b64 := strings.Repeat(strings.Repeat("QUFB", 19)+"\n", size/77)
	for _, c := range []struct{ name, file string }{
		{"CII", base},
		{"UBL", ublBase},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := apply(t, load(t, c.file), one(rep(">JVBERi0xLjQK<", ">"+b64+"<")))
			root, err := xmltree.Parse([]byte(doc))
			if err != nil {
				t.Fatal(err)
			}
			d := newDoc(root)
			if got := allocatedBytes(5, func() { checkDoc(d) }); got > size/4 {
				t.Errorf("Check allocates %d bytes per call with a %d-byte attachment, want at most %d", got, len(b64), size/4)
			}
		})
	}
}

// allocatedBytes returns the bytes that f allocates per call, averaged over
// runs calls after a first one.
func allocatedBytes(runs int, f func()) uint64 {
	f()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range runs {
		f()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / uint64(runs)
}
