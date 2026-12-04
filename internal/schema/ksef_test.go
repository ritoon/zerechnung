package schema

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// ksefInvoice and ksefCorrection are fictitious invoices FA(3) of package
// ksef: a domestic sale with a factor and an exemption, and a correction;
// ksefRR, ksefRRCorrection and ksefRREUR fictitious VAT RR invoices
// FA_RR(1): a purchase in zlotys, its correction and a purchase in euros.
const (
	ksefInvoice      = "../../ksef/testdata/sprzedaz.xml"
	ksefCorrection   = "../../ksef/testdata/korekta.xml"
	ksefRR           = "../../ksef/testdata/rr.xml"
	ksefRRCorrection = "../../ksef/testdata/rr-korekta.xml"
	ksefRREUR        = "../../ksef/testdata/rr-eur.xml"
)

// checkKSeF parses data and runs CheckKSeF.
func checkKSeF(t testing.TB, data []byte) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	CheckKSeF(&rules.Checker{Report: r, Source: rules.SourceSyntax}, root)
	return r
}

// ksefSamples returns the invoices FA(3) and FA_RR(1) of package ksef.
func ksefSamples(t testing.TB) []string {
	t.Helper()
	names, err := filepath.Glob("../../ksef/testdata/*.xml")
	if err != nil || len(names) == 0 {
		t.Fatalf("no KSeF invoices: %v", err)
	}
	return names
}

func TestKSeFTestdata(t *testing.T) {
	for _, name := range ksefSamples(t) {
		if r := checkKSeF(t, readFile(t, name)); len(r.Findings) > 0 {
			t.Errorf("%s: unexpected findings:\n%s", name, r)
		}
	}
	if KSeFVersion() != "FA(3)" {
		t.Errorf("KSeFVersion() = %q", KSeFVersion())
	}
	CheckKSeF(&rules.Checker{Report: &rules.Report{}}, nil)
}

// ksefMutation is an edit of a document that checks a kind of finding or a
// construct of the schema of FA(3).
type ksefMutation struct {
	name, doc, old, new string
	rule, msg           string // rule "" = valid
}

// ksefMutations are edits of ksefInvoice and ksefCorrection that check each
// kind of finding and the constructs of the schema of FA(3): the groups
// nested in the content models (the totals by rate, the exemption, the
// margin scheme, the identification of the buyer, the payment and the
// corrected invoice), the bounds of the date and time of generation, the
// indicators of type xs:byte and the union of patterns of the REGON.
var ksefMutations = []ksefMutation{
	{name: "net amount without its VAT", old: "<P_14_2>40.00</P_14_2>", rule: RuleMissing, msg: "P_14_2 is missing in Fa (with P_13_2)"},
	{name: "VAT without its net amount", old: "<P_13_2>500.00</P_13_2>", rule: RuleMissing, msg: "P_13_2 is missing in Fa (with P_14_2)"},
	{name: "VAT in zlotys of a group", old: "<P_14_2>40.00</P_14_2>", new: "<P_14_2>40.00</P_14_2><P_14_2W>40.00</P_14_2W>"},
	{name: "VAT in zlotys alone", old: "<P_13_2>500.00</P_13_2>\n\t\t<P_14_2>40.00</P_14_2>", new: "<P_14_2W>40.00</P_14_2W>", rule: RuleMissing},
	{name: "one-stop shop without VAT", old: "<P_13_7>800.00</P_13_7>", new: "<P_13_5>800.00</P_13_5><P_13_7>800.00</P_13_7>"},
	{name: "totals out of order", old: "<P_13_1>14500.00</P_13_1>\n\t\t<P_14_1>3335.00</P_14_1>", new: "<P_14_1>3335.00</P_14_1><P_13_1>14500.00</P_13_1>", rule: RuleOrder},
	{name: "no totals", old: "<P_13_1>14500.00</P_13_1>\n\t\t<P_14_1>3335.00</P_14_1>\n\t\t<P_13_2>500.00</P_13_2>\n\t\t<P_14_2>40.00</P_14_2>\n\t\t<P_13_7>800.00</P_13_7>"},
	{name: "exemption without its basis", old: "<P_19A>art. 43 ust. 1 pkt 29 lit. c ustawy o VAT</P_19A>", rule: RuleMissing, msg: "in Zwolnienie"},
	{name: "exemption with two bases", old: "<P_19A>art. 43 ust. 1 pkt 29 lit. c ustawy o VAT</P_19A>", new: "<P_19A>art. 43</P_19A><P_19B>art. 132</P_19B>", rule: RuleUnexpected, msg: "P_19B is not allowed in Zwolnienie with P_19A: they are alternatives"},
	{name: "exemption and no exemption", old: "<P_19A>art. 43 ust. 1 pkt 29 lit. c ustawy o VAT</P_19A>", new: "<P_19A>art. 43</P_19A><P_19N>1</P_19N>", rule: RuleUnexpected, msg: "they are alternatives"},
	{name: "basis without exemption", old: "<P_19>1</P_19>", rule: RuleMissing, msg: "in Zwolnienie"},
	{name: "empty exemption", old: "<P_19>1</P_19>\n\t\t\t\t<P_19A>art. 43 ust. 1 pkt 29 lit. c ustawy o VAT</P_19A>", rule: RuleMissing},
	{name: "margin scheme", old: "<P_PMarzyN>1</P_PMarzyN>", new: "<P_PMarzy>1</P_PMarzy><P_PMarzy_2>1</P_PMarzy_2>"},
	{name: "margin scheme without its kind", old: "<P_PMarzyN>1</P_PMarzyN>", new: "<P_PMarzy>1</P_PMarzy>", rule: RuleMissing, msg: "in PMarzy"},
	{name: "kind of margin without margin", old: "<P_PMarzyN>1</P_PMarzyN>", new: "<P_PMarzy_3_1>1</P_PMarzy_3_1>", rule: RuleMissing, msg: "in PMarzy"},
	{name: "buyer from another member state", old: "<NIP>7771002006</NIP>", new: "<KodUE>DE</KodUE><NrVatUE>123456789</NrVatUE>"},
	{name: "EU code without the VAT number", old: "<NIP>7771002006</NIP>", new: "<KodUE>DE</KodUE>", rule: RuleMissing, msg: "in DaneIdentyfikacyjne"},
	{name: "buyer outside the Union", old: "<NIP>7771002006</NIP>", new: "<KodKraju>US</KodKraju><NrID>12-3456789</NrID>"},
	{name: "buyer identifier without its country", old: "<NIP>7771002006</NIP>", new: "<NrID>12-3456789</NrID>"},
	{name: "buyer without identifier and name", old: "<NIP>7771002006</NIP>\n\t\t\t<Nazwa>Hurtownia Testowa S.A.</Nazwa>", new: "<BrakID>1</BrakID>"},
	{name: "two identifiers of the buyer", old: "<NIP>7771002006</NIP>", new: "<NIP>7771002006</NIP><BrakID>1</BrakID>", rule: RuleUnexpected},
	{name: "no identifier of the buyer", old: "<NIP>7771002006</NIP>", rule: RuleMissing},
	{name: "paid invoice", old: "<TerminPlatnosci>", new: "<Zaplacono>1</Zaplacono><DataZaplaty>2026-02-16</DataZaplaty><TerminPlatnosci>"},
	{name: "paid without the date", old: "<TerminPlatnosci>", new: "<Zaplacono>1</Zaplacono><TerminPlatnosci>", rule: RuleMissing, msg: "in Platnosc"},
	{name: "partial payment", old: "<TerminPlatnosci>", new: "<ZnacznikZaplatyCzesciowej>1</ZnacznikZaplatyCzesciowej><ZaplataCzesciowa><KwotaZaplatyCzesciowej>100.00</KwotaZaplatyCzesciowej><DataZaplatyCzesciowej>2026-02-16</DataZaplatyCzesciowej><FormaPlatnosci>1</FormaPlatnosci></ZaplataCzesciowa><TerminPlatnosci>"},
	{name: "partial payment without payments", old: "<TerminPlatnosci>", new: "<ZnacznikZaplatyCzesciowej>1</ZnacznikZaplatyCzesciowej><TerminPlatnosci>", rule: RuleMissing, msg: "in Platnosc"},
	{name: "two forms of payment", old: "<FormaPlatnosci>6</FormaPlatnosci>", new: "<FormaPlatnosci>6</FormaPlatnosci><PlatnoscInna>1</PlatnoscInna>", rule: RuleUnexpected, msg: "they are alternatives"},
	{name: "other form of payment", old: "<FormaPlatnosci>6</FormaPlatnosci>", new: "<PlatnoscInna>1</PlatnoscInna><OpisPlatnosci>kompensata</OpisPlatnosci>"},
	{name: "empty due date", old: "<Termin>2026-03-02</Termin>", new: ""},
	{name: "corrected invoice outside the KSeF", doc: ksefCorrection, old: "<NrKSeF>1</NrKSeF>\n\t\t\t<NrKSeFFaKorygowanej>6010007774-20260120-0A1B2C-3D4E5F-A7</NrKSeFFaKorygowanej>", new: "<NrKSeFN>1</NrKSeFN>"},
	{name: "KSeF number without the indicator", doc: ksefCorrection, old: "<NrKSeF>1</NrKSeF>", rule: RuleMissing, msg: "in DaneFaKorygowanej"},
	{name: "indicator without the KSeF number", doc: ksefCorrection, old: "<NrKSeFFaKorygowanej>6010007774-20260120-0A1B2C-3D4E5F-A7</NrKSeFFaKorygowanej>", rule: RuleMissing, msg: "in DaneFaKorygowanej"},
	{name: "bad KSeF number", doc: ksefCorrection, old: "-0A1B2C-3D4E5F-A7<", new: "-0A1B2C-3D4E5F-G7<", rule: RuleType, msg: "does not match the pattern"},
	{name: "KSeF number without its middle hyphen", doc: ksefCorrection, old: "-0A1B2C-3D4E5F-A7<", new: "-0A1B2C3D4E5F-A7<"},
	{name: "correction without corrected invoice", doc: ksefCorrection, old: "<DaneFaKorygowanej>", new: "<OkresFaKorygowanej>styczeń 2026</OkresFaKorygowanej><DaneFaKorygowanej>", rule: RuleOrder},
	{name: "generated before FA(3)", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2025-08-31T23:59:59Z</DataWytworzeniaFa>", rule: RuleType, msg: "is less than 2025-09-01T00:00:00Z"},
	{name: "generated at the start of FA(3)", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2025-09-01T02:00:00+02:00</DataWytworzeniaFa>"},
	{name: "generated one hour before FA(3)", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2025-09-01T00:00:00+01:00</DataWytworzeniaFa>", rule: RuleType, msg: "is less than"},
	{name: "local time after the start", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2025-09-01T00:00:01</DataWytworzeniaFa>"},
	{name: "local time at the start", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2025-09-01T00:00:00</DataWytworzeniaFa>", rule: RuleType, msg: "is less than"},
	{name: "local time before the start", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2025-08-31T10:00:00</DataWytworzeniaFa>", rule: RuleType, msg: "is less than"},
	{name: "local time at the end", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2050-01-01T23:59:59</DataWytworzeniaFa>", rule: RuleType, msg: "is greater than"},
	{name: "generated after 2050", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2050-01-02T00:00:00Z</DataWytworzeniaFa>", rule: RuleType, msg: "is greater than 2050-01-01T23:59:59Z"},
	{name: "fractional seconds", old: "<DataWytworzeniaFa>2026-02-16T09:30:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2026-02-16T09:30:00.0792168Z</DataWytworzeniaFa>"},
	{name: "issue date before 2006", old: "<P_1>2026-02-16</P_1>", new: "<P_1>2005-12-31</P_1>", rule: RuleType, msg: "is less than 2006-01-01"},
	{name: "indicator 2", old: "<P_16>2</P_16>", new: "<P_16> 2 </P_16>"},
	{name: "indicator 3", old: "<P_16>2</P_16>", new: "<P_16>3</P_16>", rule: RuleType, msg: "is not an allowed value"},
	{name: "indicator of 4 digits", old: "<P_16>2</P_16>", new: "<P_16>0002</P_16>"},
	{name: "indicator out of a byte", old: "<P_16>2</P_16>", new: "<P_16>258</P_16>", rule: RuleType},
	{name: "wrong variant", old: "<WariantFormularza>3</WariantFormularza>", new: "<WariantFormularza>2</WariantFormularza>", rule: RuleType},
	{name: "wrong system code", old: `kodSystemowy="FA (3)"`, new: `kodSystemowy="FA (2)"`, rule: RuleType},
	{name: "no schema version", old: ` wersjaSchemy="1-0E"`, rule: RuleAttributeMissing},
	{name: "REGON of 14 digits", old: "<REGON>012345678</REGON>", new: "<REGON>01234567890123</REGON>"},
	{name: "REGON of 10 digits", old: "<REGON>012345678</REGON>", new: "<REGON>0123456789</REGON>", rule: RuleType, msg: "does not match any member type"},
	{name: "bad NIP", old: "<NIP>7771002006</NIP>", new: "<NIP>7701002006</NIP>"},
	{name: "NIP starting with 0", old: "<NIP>7771002006</NIP>", new: "<NIP>0771002006</NIP>", rule: RuleType, msg: "does not match the pattern"},
	{name: "three decimals in an amount", old: "<P_15>19175.00</P_15>", new: "<P_15>19175.001</P_15>", rule: RuleType, msg: "does not match the pattern"},
	{name: "eight decimals in a price", old: "<P_9A>9.50</P_9A>", new: "<P_9A>9.50000001</P_9A>"},
	{name: "unknown rate", old: "<P_12>8</P_12>", new: "<P_12>19</P_12>", rule: RuleType, msg: "is not an allowed value"},
	{name: "bad e-mail address", old: "<Email>biuro@example.pl</Email>", new: "<Email>biuro</Email>", rule: RuleType},
	{name: "unknown element", old: "<P_1M>", new: "<extra/><P_1M>", rule: RuleUnexpected, msg: "extra is not allowed in Fa"},
	{name: "element in the namespace of the types", old: "<P_1M>Warszawa</P_1M>", new: `<etd:P_1M xmlns:etd="http://crd.gov.pl/xml/schematy/dziedzinowe/mf/2022/01/05/eD/DefinicjeTypy/">Warszawa</etd:P_1M>`, rule: RuleNamespace},
	{name: "missing kind", old: "<RodzajFaktury>VAT</RodzajFaktury>", rule: RuleMissing, msg: "RodzajFaktury is missing in Fa"},
	{name: "four contacts", old: "</DaneKontaktowe>", new: "</DaneKontaktowe><DaneKontaktowe/><DaneKontaktowe/><DaneKontaktowe/>", rule: RuleCount},

	// FA_RR(1): its own values and content models, and the domain types it
	// shares with FA(3).
	{name: "RR without the amount in words", doc: ksefRR, old: "<P_12_2>trzy tysiące czterdzieści dziewięć złotych 50/100</P_12_2>", rule: RuleMissing, msg: "P_12_2 is missing in FakturaRR"},
	{name: "RR rate of FA(3)", doc: ksefRR, old: "<P_9>7</P_9>", new: "<P_9>8</P_9>", rule: RuleType, msg: "is not an allowed value (6.5, 7)"},
	{name: "RR rate of 6.5 %", doc: ksefRR, old: "<P_9>7</P_9>", new: "<P_9>6.50</P_9>"},
	{name: "RR line without its refund", doc: ksefRR, old: "<P_10>126.00</P_10>", rule: RuleMissing, msg: "P_10 is missing in FakturaRRWiersz"},
	{name: "RR payment in cash", doc: ksefRR, old: "<FormaPlatnosci>1</FormaPlatnosci>", new: "<FormaPlatnosci>2</FormaPlatnosci>", rule: RuleType, msg: "is not an allowed value (1)"},
	{name: "RR other form of payment", doc: ksefRR, old: "<FormaPlatnosci>1</FormaPlatnosci>", new: "<PlatnoscInna>1</PlatnoscInna><OpisPlatnosci>gotówka</OpisPlatnosci>"},
	{name: "RR other form without its description", doc: ksefRR, old: "<FormaPlatnosci>1</FormaPlatnosci>", new: "<PlatnoscInna>1</PlatnoscInna>", rule: RuleMissing, msg: "in Platnosc"},
	{name: "RR short bank account", doc: ksefRR, old: "<NrRB>61109010140000071219812874</NrRB>", new: "<NrRB>611090101</NrRB>", rule: RuleType},
	{name: "RR generated before FA_RR(1)", doc: ksefRR, old: "<DataWytworzeniaFa>2026-03-16T08:15:00Z</DataWytworzeniaFa>", new: "<DataWytworzeniaFa>2025-12-31T23:59:59Z</DataWytworzeniaFa>", rule: RuleType, msg: "is less than 2026-01-01T00:00:00Z"},
	{name: "RR system code of FA(3)", doc: ksefRR, old: `kodSystemowy="FA_RR (1)"`, new: `kodSystemowy="FA (3)"`, rule: RuleType},
	{name: "RR kind of FA(3)", doc: ksefRR, old: "<RodzajFaktury>VAT_RR</RodzajFaktury>", new: "<RodzajFaktury>VAT</RodzajFaktury>", rule: RuleType, msg: "is not an allowed value"},
	{name: "RR element of FA(3)", doc: ksefRR, old: "<P_4C>", new: "<P_2>RR/1</P_2><P_4C>", rule: RuleUnexpected, msg: "P_2 is not allowed in FakturaRR"},
	{name: "RR bad NIP of the farmer", doc: ksefRR, old: "<NIP>8291003006</NIP>", new: "<NIP>0291003006</NIP>", rule: RuleType, msg: "does not match the pattern"},
	{name: "RR corrected invoice outside the KSeF", doc: ksefRRCorrection, old: "<NrKSeF>1</NrKSeF>\n\t\t\t<NrKSeFFaKorygowanej>9510001204-20260316-1A2B3C-4D5E6F-B8</NrKSeFFaKorygowanej>", new: "<NrKSeFN>1</NrKSeFN>"},
	{name: "RR correction without the corrected invoice", doc: ksefRRCorrection, old: "<DaneFaKorygowanej>\n\t\t\t<DataWystFaKorygowanej>2026-03-16</DataWystFaKorygowanej>\n\t\t\t<NrFaKorygowanej>RR/2026/03/014</NrFaKorygowanej>\n\t\t\t<NrKSeF>1</NrKSeF>\n\t\t\t<NrKSeFFaKorygowanej>9510001204-20260316-1A2B3C-4D5E6F-B8</NrKSeFFaKorygowanej>\n\t\t</DaneFaKorygowanej>", rule: RuleMissing, msg: "DaneFaKorygowanej is missing in FakturaRR"},
	{name: "RR third party of role 4", doc: ksefRREUR, old: "<Rola>2</Rola>", new: "<Rola>4</Rola>", rule: RuleType, msg: "is not an allowed value"},
	{name: "RR third party without a role", doc: ksefRREUR, old: "<Rola>2</Rola>", rule: RuleMissing, msg: "in Podmiot3"},
	{name: "RR refund in zlotys of an invoice in zlotys", doc: ksefRREUR, old: "<P_11_2W>1189.05</P_11_2W>", new: ""},
}

func TestKSeFMutations(t *testing.T) {
	for _, c := range ksefMutations {
		t.Run(c.name, func(t *testing.T) {
			r := checkKSeF(t, c.apply(t))
			if c.rule == "" {
				if len(r.Findings) > 0 {
					t.Errorf("unexpected findings:\n%s", r)
				}
				return
			}
			for _, f := range r.Findings {
				if f.Rule == c.rule && strings.Contains(f.Message, c.msg) {
					return
				}
			}
			t.Errorf("no %s finding with %q:\n%s", c.rule, c.msg, r)
		})
	}
}

// apply returns the document of the mutation.
func (c ksefMutation) apply(t testing.TB) []byte {
	doc := c.doc
	if doc == "" {
		doc = ksefInvoice
	}
	return replace(t, readFile(t, doc), c.old, c.new)
}

func TestKSeFRoot(t *testing.T) {
	for _, data := range []string{
		`<Faktura xmlns="http://crd.gov.pl/wzor/2023/06/29/12648/"/>`,
		`<FakturaRR xmlns="http://crd.gov.pl/wzor/2026/03/06/14189/"/>`,
		`<Invoice xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/"/>`,
	} {
		r := checkKSeF(t, []byte(data))
		if len(r.Findings) != 1 || r.Findings[0].Rule != RuleRoot || !strings.Contains(r.Findings[0].Message, "(FA_RR(1))") {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
	// Each root element is checked against its own structure.
	for data, want := range map[string]string{
		`<Faktura xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/"/>`: "Naglowek is missing in Faktura",
		`<Faktura xmlns="http://crd.gov.pl/wzor/2026/03/06/14189/"/>`: "Naglowek is missing in Faktura",
	} {
		r := checkKSeF(t, []byte(data))
		if len(r.Findings) == 0 || r.Findings[0].Rule != RuleMissing || !strings.Contains(r.Findings[0].Message, want) {
			t.Errorf("%s: findings:\n%s", data, r)
		}
	}
	rr := strings.Replace(string(readFile(t, ksefRR)), "<P_11_1>", "<P_15>3049.50</P_15><P_11_1>", 1)
	if r := checkKSeF(t, []byte(rr)); len(r.Findings) != 1 || r.Findings[0].Rule != RuleUnexpected {
		t.Errorf("an element of FA(3) in FA_RR(1): findings:\n%s", r)
	}
}

// TestKSeFXmllint compares CheckKSeF with xmllint on the invoices FA(3) and
// FA_RR(1) and their mutations, against the schemas of the directory named
// by FX_KSEF_XSD: the main schema of the structure of each document. The
// main schemas import the domain types by their location on crd.gov.pl:
// their copies import the local file.
func TestKSeFXmllint(t *testing.T) {
	dir := os.Getenv("FX_KSEF_XSD")
	if dir == "" {
		t.Skip("FX_KSEF_XSD is not set")
	}
	xmllint, err := exec.LookPath("xmllint")
	if err != nil {
		t.Fatal("FX_KSEF_XSD is set but xmllint is missing")
	}
	const (
		main   = "schemat_FA(3)_v1-0E.xsd"
		mainRR = "schemat_FA_RR(1)_v1-1E.xsd"
		types  = "StrukturyDanych_v10-0E.xsd"
	)
	tmp := t.TempDir()
	for _, name := range []string{main, mainRR, types, "ElementarneTypyDanych_v10-0E.xsd", "KodyKrajow_v10-0E.xsd"} {
		data := readFile(t, filepath.Join(dir, name))
		if name == main || name == mainRR {
			data = replace(t, data, `schemaLocation="http://crd.gov.pl/xml/schematy/dziedzinowe/mf/2022/01/05/eD/DefinicjeTypy/`+types+`"`,
				`schemaLocation="`+types+`"`)
		}
		if err := os.WriteFile(filepath.Join(tmp, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	docs := map[string][]byte{}
	for _, name := range ksefSamples(t) {
		docs[filepath.Base(name)] = readFile(t, name)
	}
	for _, c := range ksefMutations {
		docs[c.name] = c.apply(t)
	}
	var invalid int
	for name, data := range docs {
		path := filepath.Join(tmp, "invoice.xml")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		schema := main
		if root, err := xmltree.Parse(data); err == nil && root.Space == ksefNamespaces[ksefRoots[1].ns] {
			schema = mainRR
		}
		out, err := exec.Command(xmllint, "--noout", "--nonet", "--schema", filepath.Join(tmp, schema), path).CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		// xmllint exits with 3 when the document is not valid, and with
		// another code on any other error.
		if err != nil && exit.ExitCode() != 3 {
			t.Fatalf("%s: xmllint: %v\n%s", name, err, out)
		}
		libxml := err == nil
		r := checkKSeF(t, data)
		if ours := len(r.Findings) == 0; ours != libxml {
			t.Errorf("%s: valid for xmllint %t, for CheckKSeF %t\nxmllint: %s\nCheckKSeF:\n%s", name, libxml, ours, out, r)
		}
		if !libxml {
			invalid++
		}
	}
	if invalid == 0 || invalid == len(docs) {
		t.Errorf("%d documents of %d invalid", invalid, len(docs))
	}
}
