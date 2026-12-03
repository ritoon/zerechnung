package zerechnung

import (
	"slices"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmp"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/validate"
)

// TestCheckPlatform checks that Check reports as errors, for an approved
// platform, the checks of the container on what the Factur-X specification
// requires of the invoice attachment and its XMP description, and leaves
// the other warnings so.
func TestCheckPlatform(t *testing.T) {
	en := ciiXML(invoice.URNEN16931)
	mod := func(fn func(f *fixture)) *fixture {
		f := valid(en)
		fn(f)
		return f
	}
	for _, tc := range []struct {
		name    string
		f       *fixture
		rule    string
		blocked bool
	}{
		{"legacy name", mod(func(f *fixture) {
			f.files[0].name = "zugferd-invoice.xml"
			f.xmp = xmpWith(func(p *xmp.Params) { p.DocumentFileName = "zugferd-invoice.xml" })
		}), "PDF-11", true},
		{"application/xml", mod(func(f *fixture) { f.files[0].subtype = "application#2Fxml" }), "PDF-17", true},
		{"no Version", mod(func(f *fixture) { f.xmp = replaced(f.xmp, "<fx:Version>1.0</fx:Version>", "") }), "PDF-26", true},
		{"ZUGFeRD 1 namespace for CII", mod(func(f *fixture) {
			f.xmp = xmpWith(func(p *xmp.Params) { p.NamespaceURI = xmp.NSZUGFeRD1 })
		}), "PDF-27", true},
		{"no output intent", mod(func(f *fixture) { f.noOutputIntent = true }), "PDF-06", false},
		{"bad ModDate", mod(func(f *fixture) { f.files[0].modDate = "2026-11-16" }), "PDF-19", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pdf := tc.f.build()
			for _, platform := range []bool{false, true} {
				r, _, err := Check(pdf, &validate.Options{Platform: platform})
				if err != nil {
					t.Fatal(err)
				}
				i := slices.IndexFunc(r.Findings, func(f rules.Finding) bool { return f.Rule == tc.rule })
				if i < 0 {
					t.Fatalf("platform %v: %s not reported:\n%s", platform, tc.rule, r)
				}
				want := rules.Warning
				if platform && tc.blocked {
					want = rules.Error
				}
				if f := r.Findings[i]; f.Severity != want || f.Source != rules.SourcePDF {
					t.Errorf("platform %v: %+v, want severity %s", platform, f, want)
				}
				if got := slices.Contains(platformContainerRules, tc.rule); got != tc.blocked {
					t.Errorf("%s in platformContainerRules: %v", tc.rule, got)
				}
			}
		})
	}
	// Every rule of the list is a warning of ContainerCatalog otherwise.
	for _, id := range platformContainerRules {
		if containerSeverity(id) != rules.Warning {
			t.Errorf("%s is not a warning of ContainerCatalog", id)
		}
	}
}
