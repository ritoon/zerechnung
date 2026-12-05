package xmltree

import (
	"fmt"
	"hash/maphash"
	"os"
	"testing"

	"github.com/ritoon/zerechnung/internal/race"
)

// sameSlot reports whether two of the strings have hashes equal modulo the
// size of an intern table under seed: they share their set whatever the
// number of its slots.
func sameSlot(seed maphash.Seed, strs []string) bool {
	seen := make(map[uint64]bool, len(strs))
	for _, s := range strs {
		k := maphash.String(seed, s) % uint64(len(names.slots))
		if seen[k] {
			return true
		}
		seen[k] = true
	}
	return false
}

// TestInternSet checks that internWays strings that share their set stay
// in the table together.
func TestInternSet(t *testing.T) {
	if race.Enabled {
		t.Skip("the race detector allocates")
	}
	byKey := map[uint64][][]byte{}
	var set [][]byte
	for i := 0; set == nil; i++ {
		b := fmt.Appendf(nil, "v%d", i)
		k := maphash.Bytes(internSeed, b) % uint64(len(names.slots))
		byKey[k] = append(byKey[k], b)
		if len(byKey[k]) == internWays {
			set = byKey[k]
		}
	}
	tab := &internTable{max: 16}
	round := func() {
		for _, b := range set {
			if s := intern(tab, b); s != string(b) {
				t.Fatalf("intern(%q) = %q", b, s)
			}
		}
	}
	round()
	if n := testing.AllocsPerRun(20, round); n != 0 {
		t.Errorf("%q: %v allocations per round, want 0", set, n)
	}
}

// TestParseAllocsSeed checks that the allocations of a parse do not depend
// on the seed of the intern tables, drawn by each process: two names of the
// invoice whose hashes pick the same slot evicted each other at each parse
// when a slot held a single string.
func TestParseAllocsSeed(t *testing.T) {
	if race.Enabled {
		t.Skip("the race detector allocates")
	}
	data, err := os.ReadFile("../../testdata/EN16931_Einfach.cii.xml")
	if err != nil {
		t.Fatal(err)
	}
	root, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	nameSet, valueSet := map[string]bool{}, map[string]bool{}
	root.Walk(func(n *Node) bool {
		nameSet[n.Name], nameSet[n.Prefix] = true, true
		for _, a := range n.Attrs {
			nameSet[a.Name], nameSet[a.Prefix], valueSet[a.Value] = true, true, true
		}
		valueSet[n.Text] = true
		return true
	})
	var nameList, valueList []string
	for s := range nameSet {
		if s != "" && len(s) <= names.max {
			nameList = append(nameList, s)
		}
	}
	for s := range valueSet {
		if s != "" && len(s) <= values.max {
			valueList = append(valueList, s)
		}
	}

	// About half of the seeds make two names or two values share a slot.
	var clean, clash maphash.Seed
	var haveClean, haveClash bool
	for i := 0; i < 1000 && !(haveClean && haveClash); i++ {
		seed := maphash.MakeSeed()
		n, v := sameSlot(seed, nameList), sameSlot(seed, valueList)
		switch {
		case !n && !v && !haveClean:
			clean, haveClean = seed, true
		case n && !haveClash:
			clash, haveClash = seed, true
		}
	}
	if !haveClean || !haveClash {
		t.Fatal("no seed found")
	}

	saved := internSeed
	t.Cleanup(func() {
		internSeed = saved
		clearIntern()
	})
	allocs := func(seed maphash.Seed) float64 {
		internSeed = seed
		clearIntern()
		return testing.AllocsPerRun(20, func() {
			if _, err := Parse(data); err != nil {
				t.Fatal(err)
			}
		})
	}
	want := allocs(clean)
	if got := allocs(clash); got != want {
		t.Errorf("%v allocations per parse when two names share a slot, %v otherwise", got, want)
	}
}

// clearIntern empties the intern tables.
func clearIntern() {
	for _, t := range []*internTable{&names, &values} {
		for i := range t.slots {
			t.slots[i].Store(nil)
		}
	}
}
