package pl

import (
	"archive/zip"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/internal/rules"
	"github.com/ritoon/zerechnung/internal/xmltree"
)

// The invoices FA(3) of the tests: the fictitious invoices of package ksef
// (a domestic sale with a factor, an intra-Community supply in euros, a
// correction, a sale under the margin procedure, a distance sale under the
// one-stop shop procedure, and the example of the PDF generator of the
// ministry, see ../../../ksef/testdata/NOTICE) and testdata/zaliczka.xml, a
// fictitious advance invoice (ZAL) paid in two parts, with the lines of its
// order.
const (
	sale       = "../../../ksef/testdata/sprzedaz.xml"
	intraEU    = "../../../ksef/testdata/wdt-eur.xml"
	correction = "../../../ksef/testdata/korekta.xml"
	margin     = "../../../ksef/testdata/marza.xml"
	advance    = "testdata/zaliczka.xml"
)

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// check runs Check on an invoice FA(3).
func check(t *testing.T, data string) *rules.Report {
	t.Helper()
	root, err := xmltree.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	r := &rules.Report{}
	Check(&rules.Checker{Report: r, Source: rules.SourceKSeF}, root)
	return r
}

// edit applies the replacements of pairs (old, new, old, new…) to doc,
// each old string being required.
func edit(t *testing.T, doc string, pairs ...string) string {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(doc, pairs[i]) {
			t.Fatalf("%q not found", pairs[i])
		}
		doc = strings.Replace(doc, pairs[i], pairs[i+1], 1)
	}
	return doc
}

// Elements added to the invoices by the tests.
const (
	factorEnd = "\t\t<Rola>1</Rola>\n\t</Podmiot3>\n"
	// rozliczenie gives a charge of 17.00 and a deduction of 300.00 on the
	// sale, whose P_15 is 19175.00: 18892.00 is left to pay.
	rozliczenie = "<Rozliczenie><Obciazenia><Kwota>17.00</Kwota><Powod>Opłata skarbowa</Powod></Obciazenia><SumaObciazen>17.00</SumaObciazen>" +
		"<Odliczenia><Kwota>300.00</Kwota><Powod>Rozliczenie salda klienta</Powod></Odliczenia><SumaOdliczen>300.00</SumaOdliczen>" +
		"<DoZaplaty>18892.00</DoZaplaty></Rozliczenie>\n\t\t<Platnosc>"
	exemption = "<P_19>1</P_19>\n\t\t\t\t<P_19A>art. 43 ust. 1 pkt 29 lit. c ustawy o VAT</P_19A>"
)

// third returns a Podmiot3 of the role, identified by id (NIP, IDWew or
// BrakID), with its share when share is not empty.
func third(id, name, role, share string) string {
	s := "\t<Podmiot3>\n\t\t<DaneIdentyfikacyjne>" + id + "<Nazwa>" + name + "</Nazwa></DaneIdentyfikacyjne>\n\t\t<Rola>" + role + "</Rola>\n"
	if share != "" {
		s += "\t\t<Udzial>" + share + "</Udzial>\n"
	}
	return s + "\t</Podmiot3>\n"
}

// withThird adds the third parties to the sale, after its factor.
func withThird(t *testing.T, parties ...string) string {
	return edit(t, read(t, sale), factorEnd, factorEnd+strings.Join(parties, ""))
}

type finding struct {
	rule string
	sev  rules.Severity
}

func errs(ids ...string) []finding {
	var out []finding
	for _, id := range ids {
		out = append(out, finding{id, rules.Error})
	}
	return out
}

func warn(id string) []finding { return []finding{{id, rules.Warning}} }

// TestValid checks that the invoices of the tests raise no rule.
func TestValid(t *testing.T) {
	names, err := filepath.Glob("../../../ksef/testdata/*.xml")
	if err != nil || len(names) < 6 {
		t.Fatalf("invoices %v: %v", names, err)
	}
	for _, name := range append(names, advance) {
		if r := check(t, read(t, name)); len(r.Findings) != 0 {
			t.Errorf("%s:\n%s", name, r)
		}
	}
}

// TestOfficialSamples checks that the examples of the Ministry of Finance
// (the archive przyklady-fa3.zip of the directory FX_KSEF, see
// conformance/fetch.sh) raise no rule.
func TestOfficialSamples(t *testing.T) {
	dir := os.Getenv("FX_KSEF")
	if dir == "" {
		t.Skip("FX_KSEF is not set (see conformance/fetch.sh)")
	}
	z, err := zip.OpenReader(filepath.Join(dir, "przyklady-fa3.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	n := 0
	for _, f := range z.File {
		if path.Ext(f.Name) != ".xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		n++
		if r := check(t, string(data)); len(r.Findings) != 0 {
			t.Errorf("%s:\n%s", f.Name, r)
		}
	}
	if n < 26 {
		t.Errorf("%d examples, want 26", n)
	}
}

// TestRules checks each rule on an invoice altered to break it, and the
// cases where it does not apply.
func TestRules(t *testing.T) {
	for _, c := range []struct {
		name string
		doc  string
		want []finding
	}{
		{"JST without its unit", edit(t, read(t, sale), "<JST>2</JST>", "<JST>1</JST>"), warn(RuleJST)},
		{"JST unit without NIP", edit(t, withThird(t, third("<BrakID>1</BrakID>", "Szkoła Podstawowa nr 5", "8", "")), "<JST>2</JST>", "<JST>1</JST>"), warn(RuleJST)},
		{"JST with its unit", edit(t, withThird(t, third("<NIP>8420003104</NIP>", "Szkoła Podstawowa nr 5", "8", "")), "<JST>2</JST>", "<JST>1</JST>"), nil},
		{"JST with the IDWew of its unit", edit(t, withThird(t, third("<IDWew>8420003104-00001</IDWew>", "Szkoła Podstawowa nr 5", "8", "")), "<JST>2</JST>", "<JST>1</JST>"), nil},
		{"GV without its member", edit(t, read(t, sale), "<GV>2</GV>", "<GV>1</GV>"), warn(RuleGV)},
		{"GV member as JST unit", edit(t, withThird(t, third("<NIP>8420003104</NIP>", "Spółka X", "8", "")), "<GV>2</GV>", "<GV>1</GV>"), warn(RuleGV)},
		{"GV with its member", edit(t, withThird(t, third("<NIP>8420003104</NIP>", "Spółka X", "10", "")), "<GV>2</GV>", "<GV>1</GV>"), nil},
		{"share of a factor", edit(t, read(t, sale), "<Rola>1</Rola>", "<Rola>1</Rola>\n\t\t<Udzial>40</Udzial>"), errs(RuleShare)},
		{"share of an additional buyer", withThird(t, third("<NIP>8420003104</NIP>", "Biuro Rachunkowe Fikcja", "4", "40")), nil},
		{"shares of 100 %", withThird(t, third("<NIP>8420003104</NIP>", "Biuro Rachunkowe Fikcja", "4", "60"), third("<NIP>6010007774</NIP>", "Sklep Internetowy Przykład", "4", "40")), nil},
		{"shares above 100 %", withThird(t, third("<NIP>8420003104</NIP>", "Biuro Rachunkowe Fikcja", "4", "60"), third("<NIP>6010007774</NIP>", "Sklep Internetowy Przykład", "4", "40.5"), third("<NIP>1130000453</NIP>", "Fabryka Okien", "4", "10")), errs(RuleShare)},
		{"employee with a NIP", withThird(t, third("<NIP>8420003104</NIP>", "Jan Kowalski", "11", "")), errs(RuleEmployee)},
		{"employee", withThird(t, third("<BrakID>1</BrakID>", "Jan Kowalski", "11", "")), nil},
		{"self-billing with the buyer as issuer", edit(t, withThird(t, third("<NIP>7771002006</NIP>", "Hurtownia Testowa S.A.", "5", "")), "<P_17>2</P_17>", "<P_17>1</P_17>"), errs(RuleSelfBilling)},
		{"self-billing with another issuer", edit(t, withThird(t, third("<NIP>8420003104</NIP>", "Biuro Rachunkowe Fikcja", "5", "")), "<P_17>2</P_17>", "<P_17>1</P_17>"), nil},
		{"buyer as issuer without self-billing", withThird(t, third("<NIP>7771002006</NIP>", "Hurtownia Testowa S.A.", "5", "")), nil},
		{"Polish NIP of the buyer as EU VAT number", edit(t, read(t, intraEU), "<KodUE>DE</KodUE>", "<KodUE>PL</KodUE>"), errs(RuleBuyerNIP)},
		{"intra-Community supply without prefix", edit(t, read(t, intraEU), "<PrefiksPodatnika>PL</PrefiksPodatnika>", ""), errs(RuleSellerPrefix)},
		{"service np II without prefix", edit(t, read(t, intraEU), "<PrefiksPodatnika>PL</PrefiksPodatnika>", "", "<P_12>0 WDT</P_12>", "<P_12>23</P_12>", "<P_13_6_2>3600.00</P_13_6_2>", ""), errs(RuleSellerPrefix)},
		{"domestic sale without prefix", edit(t, read(t, sale), "<PrefiksPodatnika>PL</PrefiksPodatnika>", ""), nil},
		{"basic invoice without lines", edit(t, read(t, advance), "<RodzajFaktury>ZAL</RodzajFaktury>", "<RodzajFaktury>VAT</RodzajFaktury>"), warn(RuleLines)},
		{"settlement invoice without lines", edit(t, read(t, advance), "<RodzajFaktury>ZAL</RodzajFaktury>", "<RodzajFaktury>ROZ</RodzajFaktury>"), warn(RuleLines)},
		{"simplified invoice without lines", edit(t, read(t, advance), "<RodzajFaktury>ZAL</RodzajFaktury>", "<RodzajFaktury>UPR</RodzajFaktury>"), warn(RuleLines)},
		{"rate without its total", edit(t, read(t, sale), "<P_13_2>500.00</P_13_2>", "", "<P_14_2>40.00</P_14_2>", ""), errs(RuleRateTotal)},
		{"two rates without their total", edit(t, read(t, intraEU), "<P_13_6_2>3600.00</P_13_6_2>", "", "<P_13_9>500.00</P_13_9>", ""), errs(RuleRateTotal, RuleRateTotal)},
		{"simplified invoice without totals", edit(t, read(t, sale), "<RodzajFaktury>VAT</RodzajFaktury>", "<RodzajFaktury>UPR</RodzajFaktury>", "<P_13_2>500.00</P_13_2>", "", "<P_14_2>40.00</P_14_2>", ""), nil},
		{"margin line at a rate", edit(t, read(t, margin), "<P_11A>1800.00</P_11A>", "<P_11A>1800.00</P_11A>\n\t\t\t<P_12>23</P_12>"), nil},
		{"exempt sale without P_19", edit(t, read(t, sale), exemption, "<P_19N>1</P_19N>"), errs(RuleExemption)},
		{"exempt total without P_19", edit(t, read(t, sale), exemption, "<P_19N>1</P_19N>", "<P_12>zw</P_12>", "<P_12>8</P_12>"), errs(RuleExemption)},
		{"correction of an exempt sale", edit(t, read(t, correction), "<P_14_1>-207.00</P_14_1>", "<P_14_1>-207.00</P_14_1>\n\t\t<P_13_7>-100.00</P_13_7>"), nil},
		{"domestic reverse charge without P_18", edit(t, read(t, sale), "<P_12>zw</P_12>", "<P_12>oo</P_12>", "<P_13_7>800.00</P_13_7>", "<P_13_10>800.00</P_13_10>", exemption, "<P_19N>1</P_19N>"), errs(RuleReverseCharge)},
		{"domestic reverse charge", edit(t, read(t, sale), "<P_12>zw</P_12>", "<P_12>oo</P_12>", "<P_13_7>800.00</P_13_7>", "<P_13_10>800.00</P_13_10>", exemption, "<P_19N>1</P_19N>", "<P_18>2</P_18>", "<P_18>1</P_18>"), nil},
		{"margin sale without P_PMarzy", edit(t, read(t, margin), "<P_PMarzy>1</P_PMarzy>\n\t\t\t\t<P_PMarzy_3_1>1</P_PMarzy_3_1>", "<P_PMarzyN>1</P_PMarzyN>"), errs(RuleMargin)},
		{"zero margin total", edit(t, read(t, sale), "<P_13_7>800.00</P_13_7>", "<P_13_7>800.00</P_13_7>\n\t\t<P_13_11>0.00</P_13_11>"), nil},
		{"correction without the corrected invoice", edit(t, read(t, correction), "<PrzyczynaKorekty>Zwrot jednego monitora</PrzyczynaKorekty>", "", "<TypKorekty>2</TypKorekty>", "", "<DaneFaKorygowanej>", "<!--", "</DaneFaKorygowanej>", "-->"), errs(RuleCorrected)},
		{"correction of an advance invoice without the corrected invoice", edit(t, read(t, advance), "<RodzajFaktury>ZAL</RodzajFaktury>", "<RodzajFaktury>KOR_ZAL</RodzajFaktury>"), errs(RuleCorrected)},
		{"corrected seller NIP", edit(t, read(t, correction), "</DaneFaKorygowanej>", "</DaneFaKorygowanej>\n\t\t<Podmiot1K><DaneIdentyfikacyjne><NIP>1130000453</NIP><Nazwa>Stara nazwa</Nazwa></DaneIdentyfikacyjne><Adres><KodKraju>PL</KodKraju><AdresL1>ul. Stara 1</AdresL1></Adres></Podmiot1K>"), errs(RuleCorrectedNIP)},
		{"corrected seller name", edit(t, read(t, correction), "</DaneFaKorygowanej>", "</DaneFaKorygowanej>\n\t\t<Podmiot1K><DaneIdentyfikacyjne><NIP>6010007774</NIP><Nazwa>Stara nazwa</Nazwa></DaneIdentyfikacyjne><Adres><KodKraju>PL</KodKraju><AdresL1>ul. Stara 1</AdresL1></Adres></Podmiot1K>"), nil},
		{"corrected buyer NIP", edit(t, read(t, correction), "</DaneFaKorygowanej>", "</DaneFaKorygowanej>\n\t\t<Podmiot2K><DaneIdentyfikacyjne><NIP>1130000453</NIP><Nazwa>Stara nazwa</Nazwa></DaneIdentyfikacyjne></Podmiot2K>"), errs(RuleCorrectedNIP)},
		{"corrected buyer name", edit(t, read(t, correction), "</DaneFaKorygowanej>", "</DaneFaKorygowanej>\n\t\t<Podmiot2K><DaneIdentyfikacyjne><NIP>8420003104</NIP><Nazwa>Stara nazwa</Nazwa></DaneIdentyfikacyjne></Podmiot2K>"), nil},
		{"settlement", edit(t, read(t, sale), "<Platnosc>", rozliczenie), nil},
		{"wrong sum of the charges", edit(t, read(t, sale), "<Platnosc>", rozliczenie, "<SumaObciazen>17.00</SumaObciazen>", "<SumaObciazen>18.00</SumaObciazen>"), errs(RuleSettlementSum)},
		{"wrong sum of the deductions", edit(t, read(t, sale), "<Platnosc>", rozliczenie, "<SumaOdliczen>300.00</SumaOdliczen>", "<SumaOdliczen>30.00</SumaOdliczen>"), errs(RuleSettlementSum)},
		{"wrong amount to pay", edit(t, read(t, sale), "<Platnosc>", rozliczenie, "<DoZaplaty>18892.00</DoZaplaty>", "<DoZaplaty>19175.00</DoZaplaty>"), errs(RuleSettlementDue)},
		{"amount overpaid", edit(t, read(t, sale), "<Platnosc>", rozliczenie, "<Kwota>300.00</Kwota>", "<Kwota>20000.00</Kwota>", "<SumaOdliczen>300.00</SumaOdliczen>", "<SumaOdliczen>20000.00</SumaOdliczen>", "<DoZaplaty>18892.00</DoZaplaty>", "<DoRozliczenia>808.00</DoRozliczenia>"), nil},
		{"wrong amount overpaid", edit(t, read(t, sale), "<Platnosc>", rozliczenie, "<Kwota>300.00</Kwota>", "<Kwota>20000.00</Kwota>", "<SumaOdliczen>300.00</SumaOdliczen>", "<SumaOdliczen>20000.00</SumaOdliczen>", "<DoZaplaty>18892.00</DoZaplaty>", "<DoRozliczenia>800.00</DoRozliczenia>"), errs(RuleSettlementDue)},
		{"payment in full in one part", edit(t, read(t, advance), "<ZaplataCzesciowa>\n\t\t\t\t<KwotaZaplatyCzesciowej>2000.00", "<!--", "</ZaplataCzesciowa>", "-->"), errs(RulePartialPayments)},
		{"partial payment", edit(t, read(t, advance), "<ZnacznikZaplatyCzesciowej>2", "<ZnacznikZaplatyCzesciowej>1", "<ZaplataCzesciowa>\n\t\t\t\t<KwotaZaplatyCzesciowej>2000.00", "<!--", "</ZaplataCzesciowa>", "-->"), nil},
		{"wrong value of the order", edit(t, read(t, advance), "<WartoscZamowienia>13530.00", "<WartoscZamowienia>13500.00"), errs(RuleOrderValue)},
		{"value of the order of a correction", edit(t, read(t, advance), "<WartoscZamowienia>13530.00", "<WartoscZamowienia>13500.00", "<RodzajFaktury>ZAL</RodzajFaktury>", "<RodzajFaktury>KOR_ZAL</RodzajFaktury><DaneFaKorygowanej><DataWystFaKorygowanej>2026-03-01</DataWystFaKorygowanej><NrFaKorygowanej>ZAL/2026/03/0001</NrFaKorygowanej><NrKSeFN>1</NrKSeFN></DaneFaKorygowanej>"), nil},
	} {
		r := check(t, c.doc)
		var got []finding
		for _, f := range r.Findings {
			got = append(got, finding{f.Rule, f.Severity})
			if f.Source != rules.SourceKSeF || f.Path == "" || f.Line == 0 || f.Message == "" {
				t.Errorf("%s: %+v", c.name, f)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: findings %v, want %v\n%s", c.name, got, c.want, r)
		}
	}
}

// TestCatalog checks that the catalog lists the rules KSF-03 to KSF-20 in
// order, each citing the brochure, the missing data as warnings and the
// contradictions as errors.
func TestCatalog(t *testing.T) {
	warnings := []string{RuleJST, RuleGV, RuleLines}
	for i, r := range Catalog {
		if want := "KSF-" + string(rune('0'+(i+3)/10)) + string(rune('0'+(i+3)%10)); r.ID != want {
			t.Errorf("catalog[%d] = %s, want %s", i, r.ID, want)
		}
		sev := rules.Error
		if slices.Contains(warnings, r.ID) {
			sev = rules.Warning
		}
		if r.Severity != sev || !strings.Contains(r.Description, "Brochure FA(3) of the Ministry of Finance, September 2025, ") || !strings.Contains(r.Description, " p. ") {
			t.Errorf("%s: severity %s, description %q", r.ID, r.Severity, r.Description)
		}
	}
	if len(Catalog) != 18 {
		t.Errorf("%d rules, want 18", len(Catalog))
	}
}
