package facturx

import (
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/codes"
	"github.com/ritoon/zerechnung/invoice"
)

// TestCENCodeListsV18 pins codes that version 18 of the EN 16931 code
// lists added, in force since 15/11/2026: the identifier schemes 0249 to
// 0251, the electronic address scheme 9960 and the Spanish VAT exemption
// reason codes (ConnectingEurope/eInvoicing-EN16931#525). The CEN artefacts
// 1.3.17, from which internal/codes is generated, have them; the code lists
// of the Factur-X 1.09.2 schematrons, published before, do not. So the CEN
// rules admit these codes, and the Factur-X code list assertions reject
// them, as the official schematrons do: in a BASIC WL, BASIC or EXTENDED
// invoice, and in an EN 16931 invoice inside a PDF (a MINIMUM invoice has
// none of these elements). A new version of Factur-X that takes up version
// 18 makes this test fail until README.md (Limitations) and codedb.go
// follow.
func TestCENCodeListsV18(t *testing.T) {
	en := readTestdata(t, "EN16931_Einfach.cii.xml")
	const (
		buyerID = "<ram:ID>GE2020211</ram:ID>"
		vatS    = "<ram:CategoryCode>S</ram:CategoryCode>\n        <ram:RateApplicablePercent>19.00"
	)
	globalID := func(scheme string) [2]string {
		return [2]string{buyerID, buyerID + `<ram:GlobalID schemeID="` + scheme + `">1234567890</ram:GlobalID>`}
	}
	exemption := func(code string) [2]string {
		return [2]string{vatS, strings.Replace(vatS, "\n", "\n        <ram:ExemptionReasonCode>"+code+"</ram:ExemptionReasonCode>\n", 1)}
	}
	for _, c := range []struct {
		code string
		cen  func(string) bool // the CEN code list, as BR-CL-11, 22 and 25 apply it
		edit [2]string
		want [4]string // the assertions raised in BASIC WL, BASIC, EN 16931 in a PDF, EXTENDED
	}{
		{"0249", codes.ICD, globalID("0249"), [4]string{"FX-SCH-A-000421", "FX-SCH-A-000494", "FX-SCH-A-000567", "FX-SCH-A-000697"}},
		{"0250", codes.ICD, globalID("0250"), [4]string{"FX-SCH-A-000421", "FX-SCH-A-000494", "FX-SCH-A-000567", "FX-SCH-A-000697"}},
		{"0251", codes.ICD, globalID("0251"), [4]string{"FX-SCH-A-000421", "FX-SCH-A-000494", "FX-SCH-A-000567", "FX-SCH-A-000697"}},
		{"9960", codes.EAS, [2]string{codeBuyer, `</ram:PostalTradeAddress><ram:URIUniversalCommunication><ram:URIID schemeID="9960">buyer@example.org</ram:URIID></ram:URIUniversalCommunication></ram:BuyerTradeParty>`},
			[4]string{"FX-SCH-A-000429", "FX-SCH-A-000498", "FX-SCH-A-000571", "FX-SCH-A-000704"}},
		{"VATEX-ES-IVA23/24", codes.VATEX, exemption("VATEX-ES-IVA23/24"), [4]string{"FX-SCH-A-000181", "FX-SCH-A-000510", "FX-SCH-A-000589", "FX-SCH-A-000855"}},
		{"VATEX-ES-N1", codes.VATEX, exemption("VATEX-ES-N1"), [4]string{"FX-SCH-A-000181", "FX-SCH-A-000510", "FX-SCH-A-000589", "FX-SCH-A-000855"}},
	} {
		if !c.cen(c.code) {
			t.Errorf("%s is not in the CEN code list of internal/codes", c.code)
		}
		if !strings.Contains(en, c.edit[0]) {
			t.Fatalf("%s: %q not found", c.code, c.edit[0])
		}
		doc := strings.Replace(en, c.edit[0], c.edit[1], 1)
		for i, p := range []struct {
			urn    string
			hybrid bool
		}{{invoice.URNBasicWL, false}, {invoice.URNBasic, false}, {invoice.URNEN16931, true}, {invoice.URNExtended, false}} {
			r := runHybrid(t, strings.Replace(doc, codeBT24, "<ram:ID>"+p.urn+"</ram:ID>", 1), p.hybrid)
			if got := codeFindings(r); got != c.want[i] {
				t.Errorf("%s in %s (hybrid %t): code list rules %q, want %q", c.code, p.urn, p.hybrid, got, c.want[i])
			}
		}
		// An EN 16931 XML alone is checked against the CEN lists only.
		if got := codeFindings(runHybrid(t, doc, false)); got != "" {
			t.Errorf("%s in an EN 16931 XML alone: code list rules %q, want none", c.code, got)
		}
	}
}
