package tr

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The mutation cases of cases_gen_test.go check, for each rule of the
// UBL-TR schematron that a change of one of the base documents can make
// fail, that the package reports exactly the rules that the reference
// reports for that variant. The reference is the schematron of the GİB
// compiled by the skeleton of ISO Schematron, as the e-Fatura applications
// compile it, and run by Saxon-HE:
//
//   - the assertions of the abstract rules of UBL-TR_Common_Schematron.xml
//     get the identifier of their abstract rule (id="ProfileIDCheck"…), so
//     that the SVRL output names them;
//   - iso_dsdl_include.xsl, iso_abstract_expand.xsl and
//     iso_svrl_for_xslt2.xsl (the skeleton of ISO Schematron, as the
//     validation artifacts of the NPa ship it, see conformance/fetch.sh)
//     compile UBL-TR_Main_Schematron.xml into a stylesheet;
//   - the stylesheet runs on the variants, with the parameter type set to
//     earchive for those whose scenario is EARSIVFATURA, as Check sets it.
//
// The cases are rebuilt in two steps:
//
//	go test ./internal/rules/tr -run '^TestVariants$' -variants DIR
//	(run the stylesheet on DIR/efatura/in/*.xml, and with type=earchive on
//	DIR/earchive/in/*.xml, writing the output of each variant to
//	DIR/<dir>/out/<name>.xml)
//	go test ./internal/rules/tr -run '^TestUpdateCases$' -variants DIR
//
// TestVariants writes every candidate mutation of the base documents, and
// their list (DIR/manifest.tsv); TestUpdateCases picks, for each rule that
// the outputs raise, the variant that raises the fewest other rules, and
// writes cases_gen_test.go; TestParity, with -variants, compares every
// variant with its output.
var variantsDir = flag.String("variants", "", "directory of the variants of the mutation cases (TestVariants, TestUpdateCases, TestParity)")

// signature is a XAdES signature, in the extension of a UBL-TR invoice,
// with the elements that the schematron requires; its values are not
// those of a real signature, which the schematron does not check.
const signature = `<ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#" Id="Signature">
          <ds:SignedInfo>
            <ds:CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/>
            <ds:SignatureMethod Algorithm="http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"/>
            <ds:Reference URI="">
              <ds:Transforms>
                <ds:Transform Algorithm="http://www.w3.org/2000/09/xmldsig#enveloped-signature"/>
              </ds:Transforms>
              <ds:DigestMethod Algorithm="http://www.w3.org/2001/04/xmlenc#sha256"/>
              <ds:DigestValue>AAAA</ds:DigestValue>
            </ds:Reference>
          </ds:SignedInfo>
          <ds:SignatureValue>AAAA</ds:SignatureValue>
          <ds:KeyInfo>
            <ds:X509Data>
              <ds:X509SubjectName>CN=Örnek Yazılım A.Ş.</ds:X509SubjectName>
              <ds:X509Certificate>AAAA</ds:X509Certificate>
            </ds:X509Data>
          </ds:KeyInfo>
          <ds:Object>
            <xades:QualifyingProperties xmlns:xades="http://uri.etsi.org/01903/v1.3.2#" Target="#Signature">
              <xades:SignedProperties Id="SignedProperties">
                <xades:SignedSignatureProperties>
                  <xades:SigningTime>2026-11-20T10:15:00</xades:SigningTime>
                  <xades:SigningCertificate>
                    <xades:Cert>
                      <xades:CertDigest>
                        <ds:DigestMethod Algorithm="http://www.w3.org/2001/04/xmlenc#sha256"/>
                        <ds:DigestValue>AAAA</ds:DigestValue>
                      </xades:CertDigest>
                    </xades:Cert>
                  </xades:SigningCertificate>
                </xades:SignedSignatureProperties>
              </xades:SignedProperties>
            </xades:QualifyingProperties>
          </ds:Object>
        </ds:Signature>`

// bases are the base documents: the three invoices of package ubltr, a
// commercial invoice, an invoice with a withholding of KDV and an export
// invoice, and three variants of the first, each obtained by its edits:
// an e-Arşiv invoice, a basic invoice that returns goods (IADE, with the
// invoice it refers to) and the commercial invoice with a XAdES signature
// in its extension. The stylesheet of the schematron run by Saxon-HE
// accepts them all (TestBases).
var bases = []struct {
	name, file string
	edits      []edit
}{
	{"ticari", "../../../ubltr/testdata/ticari.xml", nil},
	{"tevkifat", "../../../ubltr/testdata/tevkifat.xml", nil},
	{"ihracat", "../../../ubltr/testdata/ihracat.xml", nil},
	{"earsiv", "../../../ubltr/testdata/ticari.xml", []edit{
		{1, "<cbc:ProfileID>TICARIFATURA</cbc:ProfileID>", "<cbc:ProfileID>EARSIVFATURA</cbc:ProfileID>"},
	}},
	{"iade", "../../../ubltr/testdata/ticari.xml", []edit{
		{1, "<cbc:ProfileID>TICARIFATURA</cbc:ProfileID>", "<cbc:ProfileID>TEMELFATURA</cbc:ProfileID>"},
		{1, "<cbc:InvoiceTypeCode>SATIS</cbc:InvoiceTypeCode>", "<cbc:InvoiceTypeCode>IADE</cbc:InvoiceTypeCode>"},
		{1, "  <cac:DespatchDocumentReference>\n", "  <cac:BillingReference>\n    <cac:InvoiceDocumentReference>\n      <cbc:ID>ABC2026000000017</cbc:ID>\n      <cbc:IssueDate>2026-11-02</cbc:IssueDate>\n      <cbc:DocumentTypeCode>IADE</cbc:DocumentTypeCode>\n    </cac:InvoiceDocumentReference>\n  </cac:BillingReference>\n  <cac:DespatchDocumentReference>\n"},
	}},
	{"imzali", "../../../ubltr/testdata/ticari.xml", []edit{
		{1, "<ext:ExtensionContent></ext:ExtensionContent>", "<ext:ExtensionContent>\n        " + signature + "\n      </ext:ExtensionContent>"},
	}},
}

// baseDoc returns the base document of that name.
func baseDoc(t testing.TB, name string) string {
	t.Helper()
	for _, b := range bases {
		if b.name != name {
			continue
		}
		doc := load(t, b.file)
		for _, e := range b.edits {
			doc = apply(t, doc, e)
		}
		return doc
	}
	t.Fatalf("no base %s", name)
	return ""
}

// edit replaces occurrence nth (1-based) of old by new.
type edit struct {
	nth      int
	old, new string
}

func apply(t testing.TB, doc string, e edit) string {
	t.Helper()
	at, off := -1, 0
	for range e.nth {
		i := strings.Index(doc[off:], e.old)
		if i < 0 {
			t.Fatalf("edit: occurrence %d of %q not found", e.nth, e.old)
		}
		at, off = off+i, off+i+len(e.old)
	}
	return doc[:at] + e.new + doc[at+len(e.old):]
}

func load(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// findings returns the sorted identifiers of the rules that the package
// reports for the document doc.
func findings(t testing.TB, doc string) []string {
	t.Helper()
	return ruleIDs(check(t, []byte(doc)))
}

func ruleIDs(r *rules.Report) []string {
	var ids []string
	for _, f := range r.Findings {
		ids = append(ids, f.Rule)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// mutation is a candidate change of a base document.
type mutation struct {
	base string
	e    edit
}

var (
	reLeaf   = regexp.MustCompile(`<((?:cbc|ds|xades):[A-Za-z0-9]+)((?: [A-Za-z]+="[^"]*")*)>([^<]*)</(?:cbc|ds|xades):[A-Za-z0-9]+>`)
	reAttr   = regexp.MustCompile(` ([A-Za-z]+)="([^"]*)"`)
	reNumber = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	reDate   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reOpen   = regexp.MustCompile(`(?m)^( *)<((?:cac|ds|xades):[A-Za-z0-9]+)(?: [^>]*)?>\n`)
	reTag    = regexp.MustCompile(`<(/?)([A-Za-z]+:[A-Za-z0-9]+)[^>]*?(/?)>`)
)

var (
	profiles     = []string{"TICARIFATURA", "TEMELFATURA", "EARSIVFATURA", "IHRACAT", "YOLCUBERABERFATURA", "OZELFATURA", "KAMU", "HKS", "ENERJI", "ILAC_TIBBICIHAZ", "YATIRIMTESVIK", "IDIS", "EARSIV", "ticarifatura"}
	invoiceTypes = []string{"SATIS", "IADE", "TEVKIFAT", "TEVKIFATIADE", "ISTISNA", "OZELMATRAH", "IHRACKAYITLI", "KONAKLAMAVERGISI", "SGK", "KOMISYONCU", "HKSSATIS", "HKSKOMISYONCU", "SARJ", "SARJANLIK", "TEKNOLOJIDESTEK", "YTBSATIS", "YTBIADE", "YTBISTISNA", "YTBTEVKIFAT", "YTBTEVKIFATIADE", "X"}
	taxTypes     = []string{"0015", "9015", "0003", "0061", "0071", "4080", "4171", "8001", "9021", "0059", "X"}
	exemptions   = []string{"301", "302", "350", "351", "701", "801", "806", "555", "308", "339", "X"}
	schemes      = []string{"VKN", "TCKN", "MERSISNO", "TICARETSICILNO", "HIZMETNO", "MUSTERINO", "PASAPORTNO", "PARTYTYPE", "ARACIKURUMVKN", "ARACIKURUMETIKET", "DISTRIBUTORNO", "SUBENO", "X"}
)

// tryCodes are values tried in the elements and attributes of these names;
// a key name@parent applies to the elements of that name in an aggregate of
// that local name only.
var tryCodes = map[string][]string{
	"cbc:UBLVersionID":           {"2.0", "2.2"},
	"cbc:CustomizationID":        {"TR1.2.1", "TR1.3", "TR1.0"},
	"cbc:ProfileID":              profiles,
	"cbc:InvoiceTypeCode":        invoiceTypes,
	"cbc:ID":                     {"ABC2026000000001", "ABC20260000000011", "abc2026000000001", "ABC2004000000001", "GIB2026000000001", "1234567803", "12345678901", "123456789"},
	"cbc:ID@PartyIdentification": {"1234567803", "12345678901", "123456789", "0123456789000015", "1460415308", "X"},
	"cbc:UUID":                   {"105c5f3d-3d11-5e16-a4b3-da6e622a4577", "105C5F3D3D115E16A4B3DA6E622A4577", "X"},
	"cbc:CopyIndicator":          {"true", "1"},
	"cbc:DocumentCurrencyCode":   {"TRY", "EUR", "USD", "XXX", "try"},
	"cbc:PricingCurrencyCode":    {"TRY", "EUR", "XXX"},
	"cbc:TaxCurrencyCode":        {"TRY", "EUR", "XXX"},
	"cbc:SourceCurrencyCode":     {"TRY", "EUR", "XXX"},
	"cbc:TargetCurrencyCode":     {"TRY", "EUR", "XXX"},
	"cbc:CurrencyCode":           {"TRY", "EUR", "XXX"},
	"cbc:IdentificationCode":     {"TR", "DE", "XX", "tr"},
	"cbc:TaxTypeCode":            taxTypes,
	"cbc:TaxExemptionReasonCode": exemptions,
	"cbc:PaymentMeansCode":       {"1", "10", "20", "42", "48", "49", "97", "ZZZ", "X"},
	"cbc:ChannelCode":            {"TELEFON", "EPOSTA", "X"},
	"cbc:DocumentTypeCode":       {"IADE", "SATIS", "XSLT", "OKCBF", "X"},
	"cbc:DeliveryTermsID":        {"CIF", "FOB", "X"},
	"cbc:TransportModeCode":      {"1", "3", "X"},
	"cbc:PackagingTypeCode":      {"BX", "X"},
	"cbc:ChargeIndicator":        {"true", "false", "1"},
	"cbc:Percent":                {"20", "10", "1", "0", "100", "-20"},
	"cbc:LineCountNumeric":       {"1", "3", "0"},
	"currencyID":                 {"TRY", "EUR", "XXX", "try"},
	"unitCode":                   {"C62", "NIU", "KGM", "HUR", "XX", "c62"},
	"mimeCode":                   {"application/xml", "application/pdf", "text/plain", "X"},
	"schemeID":                   schemes,
	"listID":                     {"X"},
	"Algorithm":                  {"http://www.w3.org/2000/09/xmldsig#rsa-sha1", "X"},
	"URI":                        {"#x", "X"},
}

// dates are values tried in the dates: the dates of issue that the
// schematron compares with the current date stay in the future or before
// 2005 whatever the day of the test.
var dates = []string{"2099-01-01", "2004-12-31", "2005-01-01", "2026-11-16Z", "2026-11-16+03:00", "20261116", "2026-02-30", "2026-11-1X"}

// inserts are edits of each base document beyond the candidates of each
// element: the parts of the documents that the bases leave out.
var inserts = map[string][]edit{
	"ticari": {
		{1, "<cbc:Note>", "<cbc:CurrencyCode>XXX</cbc:CurrencyCode>\n  <cbc:Note>"},
		{1, "<cbc:Note>", "<cbc:ChannelCode>X</cbc:ChannelCode>\n  <cbc:Note>"},
		{1, "<cbc:Note>", `<cbc:Note mimeCode="X">x</cbc:Note>` + "\n  <cbc:Note>"},
		{1, "  <cac:OrderReference>\n", "  <cac:PricingExchangeRate>\n    <cbc:SourceCurrencyCode>EUR</cbc:SourceCurrencyCode>\n    <cbc:TargetCurrencyCode>TRY</cbc:TargetCurrencyCode>\n    <cbc:CalculationRate>35.5</cbc:CalculationRate>\n  </cac:PricingExchangeRate>\n  <cac:OrderReference>\n"},
		{1, "  <cac:OrderReference>\n", "  <cac:WithholdingTaxTotal>\n    <cbc:TaxAmount currencyID=\"TRY\">1.00</cbc:TaxAmount>\n  </cac:WithholdingTaxTotal>\n  <cac:OrderReference>\n"},
		{1, "<ext:ExtensionContent></ext:ExtensionContent>", "<ext:ExtensionContent><x/></ext:ExtensionContent>"},
		{1, "  </cac:AccountingCustomerParty>\n", "  </cac:AccountingCustomerParty>\n  <cac:BuyerCustomerParty>\n    <cac:Party>\n      <cac:PartyIdentification>\n        <cbc:ID schemeID=\"PARTYTYPE\">TAXFREE</cbc:ID>\n      </cac:PartyIdentification>\n    </cac:Party>\n  </cac:BuyerCustomerParty>\n"},
	},
	"iade": {
		{1, "  </cac:BillingReference>\n", "    <cac:AdditionalDocumentReference>\n      <cbc:ID>1</cbc:ID>\n      <cbc:IssueDate>2026-11-02</cbc:IssueDate>\n      <cbc:DocumentTypeCode>OKCBF</cbc:DocumentTypeCode>\n    </cac:AdditionalDocumentReference>\n  </cac:BillingReference>\n"},
	},
}

// header is the part of the commercial invoice from its scenario to its
// type, which combinations replaces.
const header = "<cbc:ProfileID>TICARIFATURA</cbc:ProfileID>"

// combinations returns the changes of both the scenario and the type of
// the commercial invoice, which the rules of each scenario restrict.
func combinations(base, doc string) []edit {
	start := strings.Index(doc, header)
	end := strings.Index(doc, "</cbc:InvoiceTypeCode>")
	if base != "ticari" || start < 0 || end < start {
		return nil
	}
	old := doc[start : end+len("</cbc:InvoiceTypeCode>")]
	var out []edit
	for _, p := range []string{"TEMELFATURA", "IHRACAT", "YOLCUBERABERFATURA", "OZELFATURA", "KAMU", "HKS", "ENERJI", "ILAC_TIBBICIHAZ", "YATIRIMTESVIK", "IDIS"} {
		for _, t := range []string{"KOMISYONCU", "SGK", "HKSSATIS", "SARJ", "IHRACKAYITLI", "OZELMATRAH", "KONAKLAMAVERGISI", "TEKNOLOJIDESTEK", "YTBSATIS"} {
			v := strings.Replace(old, "TICARIFATURA", p, 1)
			v = strings.Replace(v, "<cbc:InvoiceTypeCode>SATIS<", "<cbc:InvoiceTypeCode>"+t+"<", 1)
			out = append(out, edit{1, old, v})
		}
	}
	return out
}

// occurrence returns the rank, among the occurrences of s in doc, of the one
// at offset at.
func occurrence(doc, s string, at int) int {
	return strings.Count(doc[:at], s) + 1
}

// parent returns the local name of the element that contains offset at.
func parent(doc string, at int) string {
	var stack []string
	for _, m := range reTag.FindAllStringSubmatch(doc[:at], -1) {
		switch {
		case m[3] == "/":
		case m[1] == "/":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		default:
			stack = append(stack, m[2])
		}
	}
	if len(stack) == 0 {
		return ""
	}
	_, local, _ := strings.Cut(stack[len(stack)-1], ":")
	return local
}

// candidates returns the candidate mutations of a base document: for each
// basic element, its removal, its repetition, an empty, textual or long
// value, other numbers, decimals, dates and codes, the removal or change of
// its attributes; for each aggregate, its removal and its repetition; for
// each empty element of the signature, the change of its attributes; the
// edits of inserts; the combinations of scenario and type of the
// commercial invoice; and the insertions that the rules of the schematron
// suggest (see insertions).
func candidates(base, doc string) []mutation {
	var out []mutation
	add := func(at int, old, new string) {
		out = append(out, mutation{base, edit{occurrence(doc, old, at), old, new}})
	}
	long := []string{strings.Repeat("x", 1025), " " + strings.Repeat("x", 19) + " ", ".50", "1,00"}
	for _, m := range reLeaf.FindAllStringSubmatchIndex(doc, -1) {
		whole := doc[m[0]:m[1]]
		name, attrs, value := doc[m[2]:m[3]], doc[m[4]:m[5]], doc[m[6]:m[7]]
		elem := func(attrs, value string) string { return "<" + name + attrs + ">" + value + "</" + name + ">" }
		add(m[0], whole, "")
		add(m[0], whole, whole+whole)
		add(m[0], whole, elem(attrs, ""))
		add(m[0], whole, elem(attrs, " "))
		add(m[0], whole, elem(attrs, "X y"))
		for _, v := range long {
			add(m[0], whole, elem(attrs, v))
		}
		if reNumber.MatchString(value) {
			for _, d := range []string{"0.01", "1.00", "-1.01", "0.001", "0.006", "2.00"} {
				add(m[0], whole, elem(attrs, addDecimal(value, d)))
			}
			add(m[0], whole, elem(attrs, "0"))
			add(m[0], whole, elem(attrs, "0.00"))
			add(m[0], whole, elem(attrs, "-"+value))
			add(m[0], whole, elem(attrs, value+"0"))
			add(m[0], whole, elem(attrs, value+".5"))
		}
		if reDate.MatchString(value) {
			for _, d := range dates {
				add(m[0], whole, elem(attrs, d))
			}
		}
		codes := tryCodes[name+"@"+parent(doc, m[0])]
		if codes == nil {
			codes = tryCodes[name]
		}
		for _, c := range codes {
			if c != value {
				add(m[0], whole, elem(attrs, c))
			}
		}
		for _, a := range reAttr.FindAllStringSubmatch(attrs, -1) {
			add(m[0], whole, elem(strings.Replace(attrs, a[0], "", 1), value))
			add(m[0], whole, elem(strings.Replace(attrs, a[0], ` `+a[1]+`="X Y"`, 1), value))
			for _, c := range tryCodes[a[1]] {
				if c != a[2] {
					add(m[0], whole, elem(strings.Replace(attrs, a[0], ` `+a[1]+`="`+c+`"`, 1), value))
				}
			}
		}
		if attrs == "" && strings.HasPrefix(name, "cbc:") {
			for _, a := range []string{"currencyID", "unitCode", "mimeCode"} {
				add(m[0], whole, elem(` `+a+`="X"`, value))
			}
		}
	}
	for _, m := range reOpen.FindAllStringSubmatchIndex(doc, -1) {
		indent, name := doc[m[2]:m[3]], doc[m[4]:m[5]]
		end := strings.Index(doc[m[0]:], "\n"+indent+"</"+name+">\n")
		if end < 0 {
			continue
		}
		block := doc[m[0] : m[0]+end+len("\n"+indent+"</"+name+">\n")]
		add(m[0], block, "")
		add(m[0], block, block+block)
	}
	for _, m := range reEmpty.FindAllStringSubmatchIndex(doc, -1) {
		whole, name, attrs := doc[m[0]:m[1]], doc[m[2]:m[3]], doc[m[4]:m[5]]
		add(m[0], whole, "")
		add(m[0], whole, whole+whole)
		for _, a := range reAttr.FindAllStringSubmatch(attrs, -1) {
			add(m[0], whole, "<"+name+strings.Replace(attrs, a[0], "", 1)+"/>")
			for _, c := range tryCodes[a[1]] {
				add(m[0], whole, "<"+name+strings.Replace(attrs, a[0], ` `+a[1]+`="`+c+`"`, 1)+"/>")
			}
		}
	}
	for _, e := range inserts[base] {
		out = append(out, mutation{base, e})
	}
	for _, e := range combinations(base, doc) {
		out = append(out, mutation{base, e})
	}
	for _, e := range insertions(doc) {
		out = append(out, mutation{base, e})
	}
	return out
}

var (
	// reEmpty is an empty element of the signature, with its attributes.
	reEmpty = regexp.MustCompile(`<(ds:[A-Za-z0-9]+)((?: [A-Za-z]+="[^"]*")*)/>`)
	// reStep is the last step of the context of a rule, without its
	// predicates.
	reStep = regexp.MustCompile(`((?:cac|inv):[A-Za-z]+)(?:\[[^\]]*\])*$`)
	// reChild is a path of elements that a test reads from the element
	// checked: names that no / or @ precedes, separated by /.
	reChild = regexp.MustCompile(`(?:^|[^/@A-Za-z:.])((?:cac|cbc):[A-Za-z]+(?:/(?:cac|cbc):[A-Za-z]+)*)`)
)

// insertions returns, for each rule of the schematron whose context ends
// with an aggregate that doc holds, the insertion in that aggregate (in its
// first occurrence) of each path of elements that the tests of the rule
// read from it, nested, ending with an empty aggregate or a basic element
// valued 1, and of the first element of the path alone; twice when a test
// counts more than one of it. They reach the rules that exclude an element
// of the document, or limit its number, which the bases leave out.
func insertions(doc string) []edit {
	var out []edit
	seen := map[edit]bool{}
	for _, p := range invoiceSchema.patterns {
		for _, r := range p.Rules {
			m := reStep.FindStringSubmatch(r.Context)
			if m == nil {
				continue
			}
			open := "<" + m[1] + ">\n"
			if strings.HasPrefix(m[1], "inv:") {
				open = "  <cbc:UBLVersionID>"
			}
			at := strings.Index(doc, open)
			if at < 0 {
				continue
			}
			indent := doc[strings.LastIndexByte(doc[:at], '\n')+1 : at]
			for _, a := range expand(r).Asserts {
				for _, c := range reChild.FindAllStringSubmatch(a.Test, -1) {
					steps := strings.Split(c[1], "/")
					paths := [][]string{steps}
					if len(steps) > 1 {
						paths = append(paths, steps[:1])
					}
					for _, path := range paths {
						elem := ""
						for i := len(path) - 1; i >= 0; i-- {
							switch name := path[i]; {
							case elem != "":
								elem = "<" + name + ">" + elem + "</" + name + ">"
							case strings.HasPrefix(name, "cbc:"):
								elem = "<" + name + ">1</" + name + ">"
							default:
								elem = "<" + name + "/>"
							}
						}
						block := indent + "  " + elem + "\n"
						if strings.Contains(a.Test, "count("+strings.Join(path, "/")+") > 1") {
							block += block
						}
						e := edit{1, open, open + block}
						if strings.HasPrefix(m[1], "inv:") {
							e = edit{1, open, strings.TrimPrefix(block, "  ") + open}
						}
						if !seen[e] {
							seen[e] = true
							out = append(out, e)
						}
					}
				}
			}
		}
	}
	return out
}

// addDecimal returns v + d with at least the decimals of both.
func addDecimal(v, d string) string {
	scale := max(decimalsOf(v), decimalsOf(d), 2)
	x, _ := strconv.ParseFloat(v, 64)
	y, _ := strconv.ParseFloat(d, 64)
	return strconv.FormatFloat(x+y, 'f', scale, 64)
}

func decimalsOf(s string) int {
	if _, f, ok := strings.Cut(s, "."); ok {
		return len(f)
	}
	return 0
}

// stylesheetDir returns the directory of the variants of the stylesheet
// that checks root: earchive for an invoice whose scenario is
// EARSIVFATURA, as Check decides, efatura for any other.
func stylesheetDir(root *xmltree.Node) string {
	if isEarchive(root) {
		return "earchive"
	}
	return "efatura"
}

// TestVariants writes the candidate mutations of the base documents to
// -variants, with their list.
func TestVariants(t *testing.T) {
	var lines []string
	n := 0
	if *variantsDir != "" {
		for _, dir := range []string{"efatura", "earchive"} {
			for _, sub := range []string{"in", "out"} {
				if err := os.MkdirAll(filepath.Join(*variantsDir, dir, sub), 0o755); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, b := range bases {
		doc := baseDoc(t, b.name)
		for _, m := range candidates(b.name, doc) {
			n++
			name := fmt.Sprintf("v%05d.xml", n)
			v := apply(t, doc, m.e)
			root, err := xmltree.Parse([]byte(v))
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if *variantsDir == "" {
				continue
			}
			dir := stylesheetDir(root)
			if err := os.WriteFile(filepath.Join(*variantsDir, dir, "in", name), []byte(v), 0o644); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, strings.Join([]string{dir + "/" + name, b.name, strconv.Itoa(m.e.nth), strconv.Quote(m.e.old), strconv.Quote(m.e.new)}, "\t"))
		}
	}
	if *variantsDir == "" {
		t.Logf("%d variants (-variants DIR writes them)", n)
		return
	}
	if err := os.WriteFile(filepath.Join(*variantsDir, "manifest.tsv"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

var (
	// reFailed is the start tag of a failed assertion in an SVRL output,
	// reID its identifier: <svrl:failed-assert … id="ProfileIDCheck".
	reFailed = regexp.MustCompile(`<svrl:failed-assert\b[^>]*>`)
	reID     = regexp.MustCompile(`\bid="([^"]+)"`)
)

// outputIDs returns the sorted identifiers of the failed assertions of an
// SVRL output, "?" for one without identifier, or ok false when the output
// is not complete (Saxon stopped).
func outputIDs(data []byte) (ids []string, ok bool) {
	if !bytes.HasSuffix(bytes.TrimSpace(data), []byte("</svrl:schematron-output>")) {
		return nil, false
	}
	for _, tag := range reFailed.FindAll(data, -1) {
		id := "?"
		if m := reID.FindSubmatch(tag); m != nil {
			id = string(m[1])
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return slices.Compact(ids), true
}

// variant is a variant of the manifest, with the rules of its output.
type variant struct {
	name string
	base string
	e    edit
	want []string
}

// readVariants reads the manifest of -variants and the outputs of its
// variants, and returns them with the number of variants that stopped
// Saxon.
func readVariants(t *testing.T) ([]variant, int) {
	f, err := os.Open(filepath.Join(*variantsDir, "manifest.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []variant
	stopped := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<22)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		nth, _ := strconv.Atoi(p[2])
		old, _ := strconv.Unquote(p[3])
		new, _ := strconv.Unquote(p[4])
		dir, name, _ := strings.Cut(p[0], "/")
		data, err := os.ReadFile(filepath.Join(*variantsDir, dir, "out", name))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		want, ok := outputIDs(data)
		if !ok {
			stopped++
			continue
		}
		out = append(out, variant{p[0], p[1], edit{nth, old, new}, want})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out, stopped
}

// TestUpdateCases writes cases_gen_test.go from the variants of -variants
// and their outputs.
func TestUpdateCases(t *testing.T) {
	if *variantsDir == "" {
		// Nothing to write. Not a skip: the job of the official artefacts
		// fails on any skipped test.
		t.Log("-variants DIR not set: cases_gen_test.go left as is")
		return
	}
	vs, stopped := readVariants(t)
	best := map[string]variant{}
	for _, v := range vs {
		for _, id := range v.want {
			// The fewest other rules, then the shortest edit.
			if b, seen := best[id]; !seen || len(v.want) < len(b.want) ||
				len(v.want) == len(b.want) && len(v.e.old)+len(v.e.new) < len(b.e.old)+len(b.e.new) {
				best[id] = v
			}
		}
	}
	var ids []string
	for id := range best {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	seen := map[string]bool{}
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by TestUpdateCases (mutations_test.go); DO NOT EDIT.\n\n")
	fmt.Fprintf(&b, "package tr\n\n")
	fmt.Fprintf(&b, "// cases are variants of the base documents, each with the rules that the\n// UBL-TR schematron compiled by the skeleton of ISO Schematron and run by\n// Saxon-HE reports for it: for each of the %d rules raised by the %d\n// candidate mutations (%d of which stop Saxon), the variant that raises\n// the fewest other rules.\n", len(ids), len(vs)+stopped, stopped)
	fmt.Fprintf(&b, "var cases = []struct {\n\tbase string\n\te    edit\n\twant []string\n}{\n")
	for _, id := range ids {
		v := best[id]
		key := v.base + "\x00" + strconv.Itoa(v.e.nth) + v.e.old + "\x00" + v.e.new
		if seen[key] {
			continue
		}
		seen[key] = true
		fmt.Fprintf(&b, "\t{%q, edit{%d, %q, %q}, []string{%s}},\n", v.base, v.e.nth, v.e.old, v.e.new, quoteAll(v.want))
	}
	b.WriteString("}\n")
	var never []string
	for _, r := range Catalog() {
		if _, ok := best[r.ID]; !ok {
			never = append(never, r.ID)
		}
	}
	fmt.Fprintf(&b, "\n// untested lists the %d rules of the catalog that no candidate mutation\n// raises.\nvar untested = []string{%s}\n", len(never), quoteAll(never))
	if err := os.WriteFile("cases_gen_test.go", b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d rules raised, %d never; %d variants, %d stop Saxon", len(ids), len(never), len(vs)+stopped, stopped)
}

func quoteAll(s []string) string {
	q := make([]string, len(s))
	for i, x := range s {
		q[i] = strconv.Quote(x)
	}
	return strings.Join(q, ", ")
}

// TestParity compares, with -variants, the rules that the package reports
// for every variant with those of its output.
func TestParity(t *testing.T) {
	if *variantsDir == "" {
		t.Log("-variants DIR not set: nothing to compare")
		return
	}
	docs := map[string]string{}
	for _, b := range bases {
		docs[b.name] = baseDoc(t, b.name)
	}
	vs, stopped := readVariants(t)
	diff := 0
	// extra and missing count, by rule, the variants for which the
	// package reports a rule that the reference does not, and the reverse.
	extra, missing := map[string]int{}, map[string]int{}
	for _, v := range vs {
		got := findings(t, apply(t, docs[v.base], v.e))
		if slices.Equal(got, v.want) {
			continue
		}
		diff++
		for _, id := range got {
			if !slices.Contains(v.want, id) {
				extra[id]++
			}
		}
		for _, id := range v.want {
			if !slices.Contains(got, id) {
				missing[id]++
			}
		}
		if diff <= 50 {
			t.Errorf("%s (%s, occurrence %d of %q → %q):\n got  %v\n want %v", v.name, v.base, v.e.nth, v.e.old, v.e.new, got, v.want)
		}
	}
	if diff > 0 {
		t.Errorf("extra: %v\nmissing: %v", extra, missing)
	}
	t.Logf("%d variants, %d stop Saxon, %d differ", len(vs)+stopped, stopped, diff)
}

// TestCases checks the mutation cases against the rules the reference
// reports for them.
func TestCases(t *testing.T) {
	docs := map[string]string{}
	for _, b := range bases {
		docs[b.name] = baseDoc(t, b.name)
	}
	covered := map[string]bool{}
	for _, c := range cases {
		got := findings(t, apply(t, docs[c.base], c.e))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s, occurrence %d of %q → %q:\n got  %v\n want %v", c.base, c.e.nth, c.e.old, c.e.new, got, c.want)
		}
		for _, id := range c.want {
			covered[id] = true
		}
	}
	for _, id := range untested {
		if covered[id] {
			t.Errorf("%s is both tested and listed as untested", id)
		}
	}
	t.Logf("%d cases, %d rules tested, %d untested", len(cases), len(covered), len(untested))
}
