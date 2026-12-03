package fr

import (
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

func TestCheckProfile(t *testing.T) {
	doc := load(t, baseEN16931)
	for _, c := range []struct {
		profile invoice.Profile
		s       ProfileSettings
		rule    string
		sev     rules.Severity
	}{
		{invoice.ProfileMinimum, ProfileSettings{}, RuleProfileMinimum, rules.Error},
		{invoice.ProfileMinimum, ProfileSettings{RejectBasicWL: true, RejectBasic: true}, RuleProfileMinimum, rules.Error},
		{invoice.ProfileBasicWL, ProfileSettings{}, "", 0},
		{invoice.ProfileBasicWL, ProfileSettings{RejectBasic: true}, "", 0},
		{invoice.ProfileBasicWL, ProfileSettings{RejectBasicWL: true}, RuleProfileBasicWL, rules.Error},
		{invoice.ProfileBasic, ProfileSettings{}, RuleProfileBasic, rules.Warning},
		{invoice.ProfileBasic, ProfileSettings{RejectBasicWL: true}, RuleProfileBasic, rules.Warning},
		{invoice.ProfileBasic, ProfileSettings{RejectBasic: true}, RuleProfileBasic, rules.Error},
		{invoice.ProfileEN16931, ProfileSettings{RejectBasicWL: true, RejectBasic: true}, "", 0},
		{invoice.ProfileExtended, ProfileSettings{RejectBasicWL: true, RejectBasic: true}, "", 0},
		{invoice.ProfileExtendedCTCFR, ProfileSettings{RejectBasicWL: true, RejectBasic: true}, "", 0},
		{invoice.ProfileXRechnung, ProfileSettings{RejectBasicWL: true, RejectBasic: true}, "", 0},
		{invoice.ProfileUnknown, ProfileSettings{RejectBasicWL: true, RejectBasic: true}, "", 0},
	} {
		urn := c.profile.URN()
		if c.profile == invoice.ProfileUnknown {
			urn = "urn:example:unknown"
		}
		data := strings.Replace(doc, "<ram:ID>urn:cen.eu:en16931:2017</ram:ID>", "<ram:ID>"+urn+"</ram:ID>", 1)
		root, err := xmltree.Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		r := &rules.Report{}
		CheckProfile(&rules.Checker{Doc: rules.NewDoc(root, invoice.ProfileUnknown), Report: r, Source: rules.SourceFR}, c.s)
		if c.rule == "" {
			if len(r.Findings) != 0 {
				t.Errorf("%s (%+v): unexpected findings\n%s", c.profile, c.s, r)
			}
			continue
		}
		if len(r.Findings) != 1 {
			t.Fatalf("%s (%+v): %d findings, want 1\n%s", c.profile, c.s, len(r.Findings), r)
		}
		f := r.Findings[0]
		if f.Rule != c.rule || f.Severity != c.sev || f.Source != rules.SourceFR ||
			!strings.HasPrefix(f.Message, c.rule+" : ") || !strings.HasSuffix(f.Path, "GuidelineSpecifiedDocumentContextParameter/ram:ID") || f.Line == 0 {
			t.Errorf("%s: bad finding %+v", c.profile, f)
		}
		// FR-PROFILE-02 is a warning in ProfileCatalog, an error for an
		// approved platform.
		if !inProfileCatalog(f.Rule, f.Severity) && !c.s.RejectBasic {
			t.Errorf("%s: %s (%s) is not in ProfileCatalog", c.profile, f.Rule, f.Severity)
		}
	}
}

// TestCheckProfileForced checks that the profile forced by the caller wins
// over BT-24, and that a document without BT-24 is located at the root.
func TestCheckProfileForced(t *testing.T) {
	root, err := xmltree.Parse([]byte(load(t, baseEN16931)))
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckProfile(&rules.Checker{Doc: rules.NewDoc(root, invoice.ProfileMinimum), Report: r, Source: rules.SourceFR}, ProfileSettings{})
	if !r.Has(RuleProfileMinimum) {
		t.Errorf("forced MINIMUM not reported:\n%s", r)
	}

	root, err = xmltree.Parse([]byte(`<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"/>`))
	if err != nil {
		t.Fatal(err)
	}
	r = &rules.Report{}
	CheckProfile(&rules.Checker{Doc: rules.NewDoc(root, invoice.ProfileBasic), Report: r, Source: rules.SourceFR}, ProfileSettings{})
	if len(r.Findings) != 1 || r.Findings[0].Path != "/rsm:CrossIndustryInvoice" {
		t.Errorf("document without BT-24:\n%s", r)
	}

	CheckProfile(nil, ProfileSettings{RejectBasicWL: true, RejectBasic: true})
	CheckProfile(&rules.Checker{}, ProfileSettings{RejectBasicWL: true, RejectBasic: true})
}

func TestProfileCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range ProfileCatalog {
		if seen[r.ID] || !strings.HasPrefix(r.ID, "FR-PROFILE-") || r.Description == "" || inCatalog(r.ID) {
			t.Errorf("bad entry %+v", r)
		}
		seen[r.ID] = true
	}
	if len(ProfileCatalog) != 3 {
		t.Errorf("%d entries, want 3", len(ProfileCatalog))
	}
}

func inProfileCatalog(id string, sev rules.Severity) bool {
	for _, r := range ProfileCatalog {
		if r.ID == id && r.Severity == sev {
			return true
		}
	}
	return false
}
