package ubltr_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/cii"
	"github.com/ritoon/zerechnung/ebinterface"
	"github.com/ritoon/zerechnung/facturae"
	"github.com/ritoon/zerechnung/fatturapa"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ubl"
	"github.com/ritoon/zerechnung/ubltr"
	"github.com/ritoon/zerechnung/validate"
)

// The test invoices are fictitious and written by Marshal with Indent: a
// commercial invoice (TICARIFATURA, SATIS) of a software company, with a
// discount on a line, an order and a despatch advice; an invoice of
// cleaning services with VAT withholding (TEVKIFAT, code 606), its own
// UUID, a contract and an XSLT style sheet attached; and an export invoice
// (IHRACAT, ISTISNA) in euros, exempt under code 301, with the foreign
// buyer, the Incoterms, the customs tariff number and the package of the
// goods. Parties and identifiers are fictitious; the tax numbers have valid
// check digits. The examples of the GİB are not copied into the
// repository, as the GİB states no licence for them: TestOfficialSamples
// reads them from the package named by FX_UBLTR.
const (
	commercial     = "testdata/ticari.xml"
	withholding    = "testdata/tevkifat.xml"
	export         = "testdata/ihracat.xml"
	germanInvoice  = "../testdata/EN16931_Einfach.cii.xml"
	creditNote     = "../testdata/ubl-tc434-creditnote1.xml"
	italianInvoice = "../fatturapa/testdata/fpr12.xml"
	spanishInvoice = "../facturae/testdata/b2g.xml"
	austrianInvoic = "../ebinterface/testdata/invoice.xml"
)

var testInvoices = []string{commercial, withholding, export}

func read(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parse(t *testing.T, name string) *invoice.Invoice {
	t.Helper()
	inv, err := ubltr.Parse(read(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return inv
}

func marshal(t *testing.T, inv *invoice.Invoice, opts *ubltr.MarshalOptions) []byte {
	t.Helper()
	out, err := ubltr.Marshal(inv, opts)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// losses returns the terms that strict Marshal reports as lost.
func losses(t *testing.T, inv *invoice.Invoice) []string {
	t.Helper()
	_, err := ubltr.Marshal(inv, &ubltr.MarshalOptions{Strict: true})
	if err == nil {
		return nil
	}
	var le *ubltr.LossError
	if !errors.As(err, &le) {
		t.Fatalf("strict Marshal: %v", err)
	}
	return le.Terms
}

// check compares the values of an invoice, formatted with %v, to those
// expected.
func check(t *testing.T, name string, got map[string]any, want map[string]string) {
	t.Helper()
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if g := fmt.Sprint(got[k]); g != want[k] {
			t.Errorf("%s: %s = %q, want %q", name, k, g, want[k])
		}
	}
}

// unsigned reports whether the report of a UBL-TR invoice written by
// Marshal holds, besides the rules of the UBL-TR schematron (see turkish),
// only the finding on the UBL extension left empty for the signature and
// the warning on the scope of the checks (UBLTR-02).
func unsigned(r *validate.Report) bool {
	f := others(r)
	return len(f) == 2 && f[0].Rule == "XSD-MISSING" &&
		f[0].Path == "/Invoice/ext:UBLExtensions/ext:UBLExtension/ext:ExtensionContent" && f[1].Rule == "UBLTR-02"
}

// onlyScope reports whether the report of a UBL-TR invoice holds, besides
// the rules of the UBL-TR schematron, only the warning on the scope of the
// checks (UBLTR-02).
func onlyScope(r *validate.Report) bool {
	f := others(r)
	return len(f) == 1 && f[0].Rule == "UBLTR-02"
}

// signatureTemplate reports whether the report of a UBL-TR invoice holds,
// besides the rules of the UBL-TR schematron, only the warning on the scope
// of the checks (UBLTR-02) and the invalid signature (TR-SIG-02) of a
// ds:Signature left empty in the UBL extension, as in two examples of the
// GİB.
func signatureTemplate(r *validate.Report) bool {
	f := others(r)
	return len(f) == 2 && f[0].Rule == "UBLTR-02" && f[1].Rule == ubltr.RuleSignatureInvalid && f[1].Source == validate.SourceTRSeal &&
		strings.Contains(f[1].Message, `unsupported canonicalization ""`)
}

// others returns the findings of r but those of the UBL-TR schematron.
func others(r *validate.Report) []validate.Finding {
	var f []validate.Finding
	for _, x := range r.Findings {
		if x.Source != validate.SourceTR {
			f = append(f, x)
		}
	}
	return f
}

// turkish returns the rules of the UBL-TR schematron that r reports, each
// with its path. Package internal/rules/tr tests them; an invoice that
// Marshal writes from another syntax lacks Turkish data that they require
// (tax numbers, number of the invoice in the format of the GİB, exchange
// rate of a currency other than the lira), so that its report holds them.
func turkish(r *validate.Report) []string {
	var ids []string
	for _, x := range r.Findings {
		if x.Source == validate.SourceTR {
			ids = append(ids, x.Rule+" "+x.Path)
		}
	}
	return ids
}

// TestRoundTrip reads the test invoices and writes them back: Marshal gives
// the same document, without loss, and reading it gives the same invoice.
func TestRoundTrip(t *testing.T) {
	for _, name := range testInvoices {
		data := read(t, name)
		inv := parse(t, name)
		if got := inv.Unmodeled(); len(got) != 0 {
			t.Errorf("%s: Unmodeled = %q", name, got)
		}
		out := marshal(t, inv, &ubltr.MarshalOptions{Indent: true, Strict: true})
		if !bytes.Equal(out, data) {
			t.Errorf("%s: Marshal differs from the source:\n%s", name, out)
		}
		for _, opts := range []*ubltr.MarshalOptions{nil, {Indent: true}} {
			back, err := ubltr.Parse(marshal(t, inv, opts))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(back, inv) {
				t.Errorf("%s: the invoice read back differs", name)
			}
		}
	}
}

// TestSchema checks the test invoices against the UBL-TR schema and
// schematron: only the UBL extension that receives the signature, left
// empty, is reported.
func TestSchema(t *testing.T) {
	for _, name := range testInvoices {
		if r := validate.XML(read(t, name), nil); !unsigned(r) || len(turkish(r)) != 0 {
			t.Errorf("%s:\n%s", name, r)
		}
	}
}

func TestParseCommercial(t *testing.T) {
	inv := parse(t, commercial)
	tr := inv.Turkey
	if tr == nil || inv.Seller.Turkey == nil || inv.Buyer.Turkey == nil || inv.Buyer.Contact == nil || len(inv.Lines) != 2 ||
		len(inv.VATBreakdown) != 1 || len(inv.PaymentMeans) != 1 || len(inv.PaymentTerms) != 1 || len(inv.Lines[0].AllowancesCharges) != 1 {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	l0, l1, pm, tot := &inv.Lines[0], &inv.Lines[1], &inv.PaymentMeans[0], &inv.Totals
	ac := &l0.AllowancesCharges[0]
	check(t, commercial, map[string]any{
		"number":          inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String() + " " + inv.Currency,
		"turkey":          fmt.Sprintf("%s|%s|%q|%s|%s|%s", tr.ProfileID, tr.TypeCode, tr.UUID, tr.IssueTime, tr.OrderDate, tr.DespatchDate),
		"notes":           inv.Notes,
		"references":      inv.PurchaseOrderReference + " " + inv.DespatchAdviceReference,
		"seller":          fmt.Sprintf("%s|%s|%q|%v", inv.Seller.Name, inv.Seller.TaxRegistrationID, inv.Seller.VATID, inv.Seller.IDs),
		"seller address":  inv.Seller.Address,
		"seller contact":  *inv.Seller.Contact,
		"seller turkey":   fmt.Sprintf("%s %s %+v", inv.Seller.Turkey.TaxOffice, inv.Seller.Turkey.WebsiteURI, inv.Seller.Turkey.Address),
		"buyer":           fmt.Sprintf("%s|%s|%v|%v", inv.Buyer.Name, inv.Buyer.TaxRegistrationID, inv.Buyer.Address, *inv.Buyer.Contact),
		"buyer turkey":    fmt.Sprintf("%s %+v", inv.Buyer.Turkey.TaxOffice, inv.Buyer.Turkey.Address),
		"line 0":          fmt.Sprintf("%s %s %s %s %s%s %s %s", l0.ID, l0.Quantity, l0.UnitCode, l0.NetPrice, l0.VATCategoryCode, l0.VATRate, l0.NetAmount, l0.Item.SellerID),
		"line 0 discount": fmt.Sprintf("%t %s %s %s %q", ac.Charge, ac.Amount, ac.BaseAmount, ac.Percentage, ac.Reason),
		"line 1":          fmt.Sprintf("%s %s %s %s %q", l1.Quantity, l1.UnitCode, l1.NetPrice, l1.NetAmount, l1.Item.Name),
		"vat":             fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":          fmt.Sprintf("%s %q %q %s %s %s %s", tot.LineTotal, tot.AllowanceTotal.String(), tot.ChargeTotal.String(), tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal, tot.DuePayable),
		"means":           fmt.Sprintf("%s %s %+v", pm.TypeCode, pm.PayeeIBAN, *pm.Turkey),
		"terms":           fmt.Sprintf("%s %q", inv.PaymentTerms[0].DueDate, inv.PaymentTerms[0].Description),
	}, map[string]string{
		"number":          "ABC2026000000042 380 2026-11-20 TRY",
		"turkey":          `TICARIFATURA||""|10:15:00|2026-11-10|2026-11-18`,
		"notes":           "[{ Ödeme 30 gün içinde yapılacaktır.  []}]",
		"references":      "SIP-2026-118 IRS2026000000015",
		"seller":          `Örnek Yazılım Anonim Şirketi|1234567803|""|[{0123456789000015 MERSISNO}]`,
		"seller address":  "{Bağdat Caddesi   İstanbul 34728  TR}",
		"seller contact":  "{  +90 216 555 01 01 fatura@ornekyazilim.com.tr}",
		"seller turkey":   "Kadıköy https://www.ornekyazilim.com.tr {ID: Postbox: Room: BlockName: BuildingName: BuildingNumber:128 CitySubdivision:Kadıköy District: CountryName:}",
		"buyer":           "Deniz Lojistik Limited Şirketi|7750409379|{Atatürk Bulvarı   Ankara 06680  TR}|{Elif Demir   muhasebe@denizlojistik.com.tr}",
		"buyer turkey":    "Çankaya {ID: Postbox: Room:7 BlockName: BuildingName: BuildingNumber:45 CitySubdivision:Çankaya District: CountryName:}",
		"line 0":          "1 10 C62 1500.00 S20 14250.00 LIS-PRO-01",
		"line 0 discount": `false 750.00 15000.00 5 "Kampanya indirimi"`,
		"line 1":          `8 HUR 750.00 6000.00 "Kurulum hizmeti"`,
		"vat":             "[{S 20 20250.00 4050.00   <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"totals":          `20250.00 "" "" 20250.00 4050.00 24300.00 24300.00`,
		"means":           "42 TR330006100519786457841326 {DueDate: ChannelCode: AccountCurrency:TRY AccountNote: BranchName:Kadıköy Şubesi BankName:Örnek Bankası}",
		"terms":           `2026-12-20 "30 gün vadeli"`,
	})
}

// TestWithholding reads the invoice with VAT withholding: the withholding
// goes to the national block and is deducted from the amount due, not from
// the total VAT (BT-110), which is the sum of the VAT breakdown.
func TestWithholding(t *testing.T) {
	inv := parse(t, withholding)
	tr := inv.Turkey
	if tr == nil || len(tr.Withholding) != 1 || len(inv.AdditionalDocuments) != 1 || inv.AdditionalDocuments[0].Turkey == nil {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	w, d, tot := &tr.Withholding[0], &inv.AdditionalDocuments[0], &inv.Totals
	check(t, withholding, map[string]any{
		"number":      inv.Number + " " + inv.TypeCode + " " + inv.IssueDate.String(),
		"turkey":      fmt.Sprintf("%s|%s|%s|%s|%s", tr.ProfileID, tr.TypeCode, tr.UUID, tr.IssueTime, tr.ContractDate),
		"contract":    inv.ContractReference,
		"period":      fmt.Sprintf("%s %s", inv.InvoicingPeriod.Start, inv.InvoicingPeriod.End),
		"withholding": fmt.Sprintf("%s %s %s %s %q", w.TypeCode, w.TaxableAmount, w.Percent, w.TaxAmount, w.Name),
		"document":    fmt.Sprintf("%s %q %s %s %+v %t", d.ID, d.IssueDate.String(), d.AttachmentMimeCode, d.AttachmentFilename, *d.Turkey, bytes.Contains(d.Attachment, []byte("<xsl:stylesheet"))),
		"vat":         fmt.Sprintf("%v", inv.VATBreakdown),
		"totals":      fmt.Sprintf("%s %s %s %s %s", tot.LineTotal, tot.TaxBasisTotal, tot.TaxTotal, tot.GrandTotal, tot.DuePayable),
	}, map[string]string{
		"number":      "DEF2026000000007 380 2026-11-30",
		"turkey":      "TICARIFATURA|TEVKIFAT|3F2B6C1A-8E4D-4B7A-9C55-1D2E3F405162|16:40:00|2026-01-15",
		"contract":    "SOZ-2026-04",
		"period":      "2026-11-01 2026-11-30",
		"withholding": `606 2000.00 90 1800.00 "YAPI DENETİM, TEMİZLİK, ÇEVRE VE BAHÇE BAKIM HİZMETLERİ"`,
		"document":    `DEF2026000000007 "" application/xml DEF2026000000007.xslt {DocumentType:XSLT EncodingCode:Base64 CharacterSetCode:UTF-8} true`,
		"vat":         "[{S 20 10000.00 2000.00   <nil> <nil> <nil> <nil> <nil> <nil> []}]",
		"totals":      "10000.00 10000.00 2000.00 12000.00 10200.00",
	})
	// UBL-TR gives the VAT less the withholding as the tax total.
	if !bytes.Contains(read(t, withholding), []byte("<cac:TaxTotal>\n    <cbc:TaxAmount currencyID=\"TRY\">200.00<")) {
		t.Error("tax total of UBL-TR not written as VAT less withholding")
	}
	// Written in UBL, the invoice breaks the rule on the amount due, which
	// EN 16931 computes without withholding.
	if got := errorRules(validate.XML(mustUBL(t, inv), nil)); !slices.Contains(got, "BR-CO-16") {
		t.Errorf("UBL written back: %q", got)
	}
}

// TestExport reads the export invoice: currency and exchange rate, the
// exemption of the VAT breakdown, the buyer of the goods abroad
// (cac:BuyerCustomerParty) and the delivery of the line.
func TestExport(t *testing.T) {
	inv := parse(t, export)
	tr := inv.Turkey
	if tr == nil || tr.BuyerCustomer == nil || tr.BuyerCustomer.Turkey == nil || tr.BuyerCustomer.Turkey.Person == nil || inv.CurrencyExchange == nil ||
		len(inv.VATBreakdown) != 1 || inv.VATBreakdown[0].Turkey == nil || len(inv.Lines) != 1 || inv.Lines[0].Turkey == nil ||
		inv.Lines[0].Turkey.Delivery == nil || inv.Lines[0].Turkey.VAT == nil {
		t.Fatalf("unexpected structure: %+v", inv)
	}
	bc, ce, vb, l := tr.BuyerCustomer, inv.CurrencyExchange, &inv.VATBreakdown[0], &inv.Lines[0]
	tl := l.Turkey
	check(t, export, map[string]any{
		"number":   inv.Number + " " + inv.TypeCode + " " + inv.Currency + " " + tr.ProfileID + " " + tr.TypeCode,
		"exchange": fmt.Sprintf("%s %s %s %s", ce.SourceCurrency, ce.TargetCurrency, ce.Rate, ce.Date),
		"vat":      fmt.Sprintf("%s %q %s %s %q %s", vb.CategoryCode, vb.Rate.String(), vb.TaxableAmount, vb.TaxAmount, vb.ExemptionReason, vb.Turkey.ExemptionReasonCode),
		"customer": fmt.Sprintf("%s %v %v %s %s", bc.Name, bc.IDs, bc.Address, bc.Turkey.RegistrationName, bc.Turkey.Person.Name()),
		"line":     fmt.Sprintf("%s %s %s %s %s %q %s", l.Quantity, l.UnitCode, l.NetPrice, l.NetAmount, l.VATCategoryCode, l.VATRate.String(), l.Item.OriginCountry),
		"line vat": fmt.Sprintf("%s %s %s", tl.VAT.ExemptionReasonCode, tl.VAT.TypeCode, tl.BrandName),
		"delivery": fmt.Sprintf("%v %s %s %s %+v", tl.Delivery.Address, tl.Delivery.Terms, tl.Delivery.CustomsID, tl.Delivery.TransportModeCode, tl.Delivery.Packages),
		"totals":   fmt.Sprintf("%s %s %s", inv.Totals.TaxTotal, inv.Totals.GrandTotal, inv.Totals.DuePayable),
	}, map[string]string{
		"number":   "GHI2026000000003 380 EUR IHRACAT ISTISNA",
		"exchange": "EUR TRY 36.5012 2026-11-26",
		"vat":      `E "0" 4500.00 0.00 "11/1-a Mal ihracatı" 301`,
		"customer": "Beispiel Handels GmbH [{EXPORT PARTYTYPE}] {Hafenstraße   Hamburg 20457  DE} Beispiel Handels GmbH Jonas Becker",
		"line":     `1000 KGM 4.50 4500.00 E "0" TR`,
		"line vat": "301 0015 Ege",
		"delivery": "{Hafenstraße   Hamburg 20457  DE} CIF 081310000000 1 [{ID:TGHU1234567 Quantity:1 TypeCode:CN}]",
		"totals":   "0.00 4500.00 4500.00",
	})
}

// day returns the date s (2006-01-02).
func day(t *testing.T, s string) invoice.Date {
	t.Helper()
	d, err := invoice.ParseISODate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestTurkishData writes the data of UBL-TR that the test invoices do not
// carry, in two invoices derived from the commercial test invoice: the
// times of the invoicing period and the serial numbers of the charging
// units of an invoice of the charging of an electric vehicle (ENERJI,
// SARJANLIK), with every value of an instance of an item, and the passport
// and the bank account of the traveller of a tax-free sale
// (YOLCUBERABERFATURA). Each invoice is written in the order of the schema,
// meets the rules of the UBL-TR schematron that require these data, which
// it breaks without them, and reads back to the same invoice; strict
// Marshal loses nothing, and strict ubl.Marshal and cii.Marshal report
// these data as lost.
func TestTurkishData(t *testing.T) {
	charging := parse(t, commercial)
	charging.Turkey.ProfileID, charging.Turkey.TypeCode = "ENERJI", "SARJANLIK"
	charging.InvoicingPeriod = invoice.Period{Start: day(t, "2026-11-24"), End: day(t, "2026-11-24")}
	charging.Turkey.PeriodStartTime, charging.Turkey.PeriodEndTime = "18:05:00", "18:47:30"
	charging.Buyer.IDs = append(charging.Buyer.IDs, invoice.Identifier{ID: "06ABC123", Scheme: "PLAKA"})
	for i := range charging.Lines {
		l := &charging.Lines[i]
		if l.Turkey == nil {
			l.Turkey = new(invoice.TurkeyLine)
		}
		l.Turkey.Instances = []invoice.TurkeyItemInstance{{SerialID: "DC-0042-" + l.ID}}
	}
	charging.Lines[0].Turkey.Instances = append(charging.Lines[0].Turkey.Instances, invoice.TurkeyItemInstance{
		ProductTraceID: "MT-7", ManufactureDate: day(t, "2025-03-14"), ManufactureTime: "10:30:00",
		BestBeforeDate: day(t, "2035-03-14"), RegistrationID: "EPDK-2025-118", SerialID: "AC-0007",
		LotNumberID: "L2025-11", LotExpiryDate: day(t, "2030-12-31"),
	})

	taxFree := parse(t, commercial)
	taxFree.Turkey.ProfileID, taxFree.Turkey.TypeCode = "YOLCUBERABERFATURA", "ISTISNA"
	taxFree.Turkey.BuyerCustomer = &invoice.Party{
		Name:    "Emma Clarke",
		IDs:     []invoice.Identifier{{ID: "TAXFREE", Scheme: "PARTYTYPE"}},
		Address: invoice.Address{City: "London", CountryCode: "GB"},
		Turkey: &invoice.TurkeyParty{
			Address: invoice.TurkeyAddress{CitySubdivision: "Camden"},
			Person: &invoice.TurkeyPerson{
				FirstName: "Emma", FamilyName: "Clarke", NationalityID: "GB",
				Account: &invoice.TurkeyAccount{
					ID: "GB33BUKB20201555555555", Currency: "GBP", Note: "KDV iadesi",
					BranchName: "Camden", BankName: "Example Bank",
				},
				IdentityDocument: &invoice.TurkeyIdentityDocument{ID: "P1234567", IssueDate: day(t, "2022-05-10"), Type: "PASAPORT"},
			},
		},
	}
	taxFree.SellerTaxRepresentative = &invoice.Party{
		IDs: []invoice.Identifier{
			{ID: "3880612445", Scheme: "ARACIKURUMVKN"}, {ID: "urn:mail:yolcuberaberpk@ornek.com.tr", Scheme: "ARACIKURUMETIKET"},
		},
		Address: invoice.Address{City: "İstanbul", CountryCode: "TR"},
		Turkey:  &invoice.TurkeyParty{Address: invoice.TurkeyAddress{CitySubdivision: "Bakırköy"}},
	}

	for _, tc := range []struct {
		name    string
		inv     *invoice.Invoice
		written []string // the data, as Marshal writes it
		lost    []string // national data that strict ubl.Marshal and cii.Marshal report
		drop    func()   // removes the data
		rules   []string // rules of the schematron that the invoice breaks without the data
	}{
		{
			"SARJANLIK", charging,
			[]string{
				"<cac:InvoicePeriod><cbc:StartDate>2026-11-24</cbc:StartDate><cbc:StartTime>18:05:00</cbc:StartTime>" +
					"<cbc:EndDate>2026-11-24</cbc:EndDate><cbc:EndTime>18:47:30</cbc:EndTime></cac:InvoicePeriod>",
				"</cac:SellersItemIdentification><cac:ItemInstance><cbc:SerialID>DC-0042-1</cbc:SerialID></cac:ItemInstance>" +
					"<cac:ItemInstance><cbc:ProductTraceID>MT-7</cbc:ProductTraceID><cbc:ManufactureDate>2025-03-14</cbc:ManufactureDate>" +
					"<cbc:ManufactureTime>10:30:00</cbc:ManufactureTime><cbc:BestBeforeDate>2035-03-14</cbc:BestBeforeDate>" +
					"<cbc:RegistrationID>EPDK-2025-118</cbc:RegistrationID><cbc:SerialID>AC-0007</cbc:SerialID>" +
					"<cac:LotIdentification><cbc:LotNumberID>L2025-11</cbc:LotNumberID><cbc:ExpiryDate>2030-12-31</cbc:ExpiryDate>" +
					"</cac:LotIdentification></cac:ItemInstance></cac:Item>",
			},
			[]string{"EXT Turkey.PeriodStartTime", "EXT Turkey.PeriodEndTime", "EXT Lines[0].Turkey.Instances", "EXT Lines[1].Turkey.Instances"},
			func() {
				charging.Turkey.PeriodStartTime, charging.Turkey.PeriodEndTime = "", ""
				charging.Lines[1].Turkey.Instances = nil
			},
			[]string{"EnerjiInvoicePeriodCheck /Invoice", "EnerjiItemInstanceSerialIDCheck /Invoice/cac:InvoiceLine[2]"},
		},
		{
			"YOLCUBERABERFATURA", taxFree,
			[]string{
				"<cac:Person><cbc:FirstName>Emma</cbc:FirstName><cbc:FamilyName>Clarke</cbc:FamilyName><cbc:NationalityID>GB</cbc:NationalityID>" +
					"<cac:FinancialAccount><cbc:ID>GB33BUKB20201555555555</cbc:ID><cbc:CurrencyCode>GBP</cbc:CurrencyCode>" +
					"<cbc:PaymentNote>KDV iadesi</cbc:PaymentNote><cac:FinancialInstitutionBranch><cbc:Name>Camden</cbc:Name>" +
					"<cac:FinancialInstitution><cbc:Name>Example Bank</cbc:Name></cac:FinancialInstitution></cac:FinancialInstitutionBranch>" +
					"</cac:FinancialAccount><cac:IdentityDocumentReference><cbc:ID>P1234567</cbc:ID><cbc:IssueDate>2022-05-10</cbc:IssueDate>" +
					"<cbc:DocumentType>PASAPORT</cbc:DocumentType></cac:IdentityDocumentReference></cac:Person>",
			},
			[]string{"EXT Turkey.BuyerCustomer"},
			func() { taxFree.Turkey.BuyerCustomer.Turkey.Person.IdentityDocument = nil },
			[]string{"PassportIDCheck /Invoice/cac:BuyerCustomerParty"},
		},
	} {
		out := marshal(t, tc.inv, &ubltr.MarshalOptions{Indent: true, Strict: true})
		r := validate.XML(out, nil)
		if !unsigned(r) || len(turkish(r)) != 0 {
			t.Errorf("%s:\n%s", tc.name, r)
		}
		flat := string(marshal(t, tc.inv, nil))
		for _, s := range tc.written {
			if !strings.Contains(flat, s) {
				t.Errorf("%s: %s not written:\n%s", tc.name, s, flat)
			}
		}
		back, err := ubltr.Parse(out)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !reflect.DeepEqual(back, tc.inv) {
			t.Errorf("%s: the invoice read back differs:\n%+v\n%+v", tc.name, back, tc.inv)
		}
		_, err = ubl.Marshal(tc.inv, &ubl.MarshalOptions{Strict: true})
		var ue *ubl.LossError
		if !errors.As(err, &ue) {
			t.Fatalf("%s: strict ubl.Marshal: %v", tc.name, err)
		}
		_, err = cii.Marshal(tc.inv, &cii.MarshalOptions{Strict: true})
		var ce *cii.LossError
		if !errors.As(err, &ce) {
			t.Fatalf("%s: strict cii.Marshal: %v", tc.name, err)
		}
		for _, term := range tc.lost {
			if !slices.Contains(ue.Terms, term) || !slices.Contains(ce.Terms, term) {
				t.Errorf("%s: %s not reported as lost: UBL %q, CII %q", tc.name, term, ue.Terms, ce.Terms)
			}
		}
		tc.drop()
		if got := turkish(validate.XML(marshal(t, tc.inv, nil), nil)); !slices.Equal(got, tc.rules) {
			t.Errorf("%s without the data: rules %q, want %q", tc.name, got, tc.rules)
		}
	}
}

// TestVATWithoutType writes back a VAT subtotal without tax type, as two
// examples of exempt invoices of the GİB give it: Marshal writes neither
// the tax type 0015 nor the name KDV, but the name read.
func TestVATWithoutType(t *testing.T) {
	src := string(read(t, export))
	const scheme = "<cac:TaxScheme>\n          <cbc:Name>KDV</cbc:Name>\n          <cbc:TaxTypeCode>0015</cbc:TaxTypeCode>\n        </cac:TaxScheme>"
	if strings.Count(src, scheme) != 1 {
		t.Fatalf("%s: no single VAT tax scheme of the document", export)
	}
	for _, tc := range []struct{ scheme, name string }{
		{"<cac:TaxScheme></cac:TaxScheme>", ""},
		{"<cac:TaxScheme>\n          <cbc:Name>KDV</cbc:Name>\n        </cac:TaxScheme>", "KDV"},
	} {
		data := strings.Replace(src, scheme, tc.scheme, 1)
		inv, err := ubltr.Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if tv := inv.VATBreakdown[0].Turkey; !tv.NoTypeCode || tv.Name != tc.name {
			t.Errorf("%q: national block of the VAT %+v", tc.name, tv)
		}
		if out := marshal(t, inv, &ubltr.MarshalOptions{Indent: true, Strict: true}); string(out) != data {
			t.Errorf("%q: Marshal differs from the source:\n%s", tc.name, out)
		}
	}
}

// TestDerived writes an invoice without national block: Marshal derives the
// scenario, the type, the UUID and the signature, which Parse does not keep
// in the national block.
func TestDerived(t *testing.T) {
	inv := parse(t, commercial)
	inv.Turkey = nil
	out := string(marshal(t, inv, nil))
	for _, s := range []string{
		"<cbc:ProfileID>TEMELFATURA</cbc:ProfileID>",
		"<cbc:InvoiceTypeCode>SATIS</cbc:InvoiceTypeCode>",
		"<cbc:UUID>105C5F3D-3D11-5E16-A4B3-DA6E622A4577</cbc:UUID>",
		`<cac:Signature><cbc:ID schemeID="VKN_TCKN">1234567803</cbc:ID>`,
		"<cbc:URI>#Signature</cbc:URI>",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("%s not written:\n%s", s, out)
		}
	}
	back, err := ubltr.Parse([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if back.Turkey != nil {
		t.Errorf("national block read back: %+v", back.Turkey)
	}
	// The UUID depends on the seller, the number and the date.
	inv.Number = "ABC2026000000043"
	if again := string(marshal(t, inv, nil)); strings.Contains(again, "105C5F3D-3D11-5E16-A4B3-DA6E622A4577") {
		t.Error("same UUID for another invoice")
	}
	// A credit note is a return invoice.
	inv.TypeCode = "381"
	if out := string(marshal(t, inv, nil)); !strings.Contains(out, "<cbc:InvoiceTypeCode>IADE</cbc:InvoiceTypeCode>") {
		t.Errorf("credit note written as:\n%s", out)
	}
	// A type of invoice that UBL-TR cannot carry is lost.
	inv.TypeCode = "386"
	if got := losses(t, inv); !slices.Equal(got, []string{"BT-3"}) {
		t.Errorf("strict Marshal of a prepayment invoice: %q", got)
	}
}

// TestTypes reads the types of invoice of UBL-TR: the returns have the type
// code 381, the others 380, and the type is kept in the national block
// when it is not the one Marshal derives.
func TestTypes(t *testing.T) {
	src := string(read(t, commercial))
	for _, tc := range []struct{ typ, code, national string }{
		{"SATIS", "380", ""},
		{"IADE", "381", ""},
		{"TEVKIFATIADE", "381", "TEVKIFATIADE"},
		{"YTBIADE", "381", "YTBIADE"},
		{"ISTISNA", "380", "ISTISNA"},
		{"OZELMATRAH", "380", "OZELMATRAH"},
	} {
		data := strings.Replace(src, "<cbc:InvoiceTypeCode>SATIS<", "<cbc:InvoiceTypeCode>"+tc.typ+"<", 1)
		inv, err := ubltr.Parse([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if inv.TypeCode != tc.code || inv.Turkey.TypeCode != tc.national {
			t.Errorf("%s: type code %s, national type %q", tc.typ, inv.TypeCode, inv.Turkey.TypeCode)
		}
		if out := marshal(t, inv, &ubltr.MarshalOptions{Indent: true, Strict: true}); string(out) != data {
			t.Errorf("%s: Marshal differs from the source", tc.typ)
		}
	}
}

// TestNotUBLTR checks the errors of Parse on other documents.
func TestNotUBLTR(t *testing.T) {
	for _, data := range []string{
		string(read(t, germanInvoice)),
		string(read(t, creditNote)),
		strings.Replace(string(read(t, commercial)), "<cbc:CustomizationID>TR1.2<", "<cbc:CustomizationID>urn:cen.eu:en16931:2017<", 1),
		strings.Replace(string(read(t, commercial)), "<cbc:CustomizationID>TR1.2</cbc:CustomizationID>\n", "", 1),
	} {
		inv, err := ubltr.Parse([]byte(data))
		if inv != nil || !errors.Is(err, ubltr.ErrNotUBLTR) {
			t.Errorf("Parse = %v, %v", inv, err)
		}
	}
	if _, err := ubltr.Parse([]byte("<Invoice")); err == nil || errors.Is(err, ubltr.ErrNotUBLTR) {
		t.Errorf("Parse of malformed XML: %v", err)
	}
	if inv, issues := ubltr.ParseTree(nil); inv != nil || len(issues) != 1 {
		t.Errorf("ParseTree(nil) = %v, %v", inv, issues)
	}
}

// TestTolerant reads a document with other prefixes, an element that the
// model does not carry and a malformed date.
func TestTolerant(t *testing.T) {
	data := string(read(t, commercial))
	data = strings.ReplaceAll(data, "cbc:", "b:")
	data = strings.ReplaceAll(data, "xmlns:cbc=", "xmlns:b=")
	data = strings.ReplaceAll(data, "<Invoice xmlns=", "<inv:Invoice xmlns:inv=")
	data = strings.ReplaceAll(data, "</Invoice>", "</inv:Invoice>")
	data = strings.Replace(data, "<b:LineCountNumeric>", `<x:Extra xmlns:x="urn:example" a="1">x</x:Extra><b:LineCountNumeric>`, 1)
	data = strings.Replace(data, "<b:PaymentDueDate>2026-12-20<", "<b:PaymentDueDate>20.12.2026<", 1)
	inv, err := ubltr.Parse([]byte(data))
	var ie *ubltr.IssuesError
	if inv == nil || !errors.As(err, &ie) || len(ie.Issues) != 1 {
		t.Fatalf("Parse: %v", err)
	}
	if is := ie.Issues[0]; is.Path != "/Invoice/cac:PaymentTerms/cbc:PaymentDueDate" || is.Line != 132 ||
		err.Error() != "ubltr: unreadable value at "+is.String() {
		t.Errorf("issue %v: %v", is, err)
	}
	if got := inv.Unmodeled(); len(got) != 1 || !strings.Contains(got[0], "Extra") {
		t.Errorf("Unmodeled = %q", got)
	}
	if !inv.PaymentTerms[0].DueDate.IsZero() || inv.Number != "ABC2026000000042" || inv.Turkey.ProfileID != "TICARIFATURA" {
		t.Errorf("due date %s, number %s", inv.PaymentTerms[0].DueDate, inv.Number)
	}
	if got := losses(t, inv); len(got) != 1 || !strings.HasPrefix(got[0], "EXT ") || !strings.Contains(got[0], "Extra") {
		t.Errorf("strict Marshal: %q", got)
	}
}

// TestFromCII writes a German CII invoice: the UBL-TR values are derived
// from the EN 16931 fields, the written document is valid against the
// schema but for the signature (the UBL-TR schematron reports the Turkish
// data that a German invoice lacks, see turkish), strict mode lists the
// terms that UBL-TR cannot carry, and the invoice reads back with the same
// totals.
func TestFromCII(t *testing.T) {
	src, err := cii.Parse(read(t, germanInvoice))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &ubltr.MarshalOptions{Indent: true})
	for _, s := range []string{
		"<cbc:ProfileID>TEMELFATURA</cbc:ProfileID>",
		"<cbc:InvoiceTypeCode>SATIS</cbc:InvoiceTypeCode>",
		"<cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>",
		"<cbc:LineCountNumeric>2</cbc:LineCountNumeric>",
		"<cbc:CompanyID>DE123456789</cbc:CompanyID>",
		"<cbc:Percent>7.00</cbc:Percent>",
		"<cbc:Name>KDV</cbc:Name>",
	} {
		if !strings.Contains(string(out), s) {
			t.Errorf("%q not written:\n%s", s, out)
		}
	}
	if r := validate.XML(out, nil); !unsigned(r) {
		t.Errorf("schema:\n%s", r)
	}
	if got, want := losses(t, src), []string{"BT-21", "BT-148"}; !reflect.DeepEqual(got, want) {
		t.Errorf("strict Marshal = %q, want %q", got, want)
	}
	inv, err := ubltr.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Number != src.Number || inv.Seller.VATID != src.Seller.VATID || len(inv.Lines) != len(src.Lines) ||
		!inv.Totals.TaxBasisTotal.Equal(src.Totals.TaxBasisTotal) || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) ||
		!inv.Totals.DuePayable.Equal(src.Totals.DuePayable) || !inv.Totals.TaxTotal.Equal(src.Totals.TaxTotal) {
		t.Errorf("invoice read back: %+v", inv)
	}
	if r := validate.XML(mustUBL(t, inv), nil); !r.Valid() {
		t.Errorf("UBL written back:\n%s", r)
	}
}

// TestCreditNote writes a UBL credit note as a return invoice, valid
// against the schema but for the signature.
func TestCreditNote(t *testing.T) {
	src, err := ubl.Parse(read(t, creditNote))
	if err != nil {
		t.Fatal(err)
	}
	out := marshal(t, src, &ubltr.MarshalOptions{Indent: true})
	if !bytes.Contains(out, []byte("<cbc:InvoiceTypeCode>IADE</cbc:InvoiceTypeCode>")) {
		t.Errorf("not a return invoice:\n%s", out)
	}
	if r := validate.XML(out, nil); !unsigned(r) {
		t.Errorf("schema:\n%s", r)
	}
	inv, err := ubltr.Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if inv.TypeCode != "381" || inv.Number != src.Number || !inv.Totals.GrandTotal.Equal(src.Totals.GrandTotal) {
		t.Errorf("invoice read back: %s %s %s", inv.TypeCode, inv.Number, inv.Totals.GrandTotal)
	}
}

// errorRules returns the rules of the errors of r.
func errorRules(r *validate.Report) []string {
	var out []string
	for _, f := range r.Errors() {
		out = append(out, f.Rule)
	}
	return out
}

func mustUBL(t *testing.T, inv *invoice.Invoice) []byte {
	t.Helper()
	out, err := ubl.Marshal(inv, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestNationalData writes the test invoices in UBL and CII: strict mode
// reports the national data as lost. The UBL written is valid against the
// schema, but breaks rules of EN 16931 that UBL-TR does not follow: a
// seller identified by its tax number alone, which is BT-32, has none of
// the identifiers that BR-CO-26 requires, the schemes of the Turkish
// identifiers (MERSISNO…) are not in ISO 6523 (BR-CL-10), the style sheet
// that UBL-TR invoices attach is not of a MIME type of EN 16931 (BR-CL-24),
// and the amount due deducts the VAT withheld (BR-CO-16).
func TestNationalData(t *testing.T) {
	for _, tc := range []struct {
		name   string
		want   []string
		errors []string // rules of EN 16931 that the UBL written breaks
	}{
		{commercial, []string{
			"EXT Turkey.ProfileID", "EXT Turkey.IssueTime", "EXT Turkey.OrderDate", "EXT Turkey.DespatchDate",
			"EXT Seller.Turkey.TaxOffice", "EXT Seller.Turkey.WebsiteURI", "EXT Seller.Turkey.Address",
			"EXT Buyer.Turkey.TaxOffice", "EXT Buyer.Turkey.Address", "EXT PaymentMeans[0].Turkey.AccountCurrency",
			"EXT PaymentMeans[0].Turkey.BranchName", "EXT PaymentMeans[0].Turkey.BankName",
		}, []string{"BR-CL-10"}},
		{withholding, []string{
			"EXT Turkey.ProfileID", "EXT Turkey.TypeCode", "EXT Turkey.UUID", "EXT Turkey.IssueTime", "EXT Turkey.ContractDate",
			"EXT Turkey.Withholding", "EXT Seller.Turkey.TaxOffice", "EXT Seller.Turkey.Address", "EXT Buyer.Turkey.TaxOffice",
			"EXT Buyer.Turkey.Address", "EXT AdditionalDocuments[0].Turkey.DocumentType",
			"EXT AdditionalDocuments[0].Turkey.EncodingCode", "EXT AdditionalDocuments[0].Turkey.CharacterSetCode",
		}, []string{"BR-CO-26", "BR-CO-16", "BR-CL-24"}},
		{export, []string{
			"EXT Turkey.ProfileID", "EXT Turkey.TypeCode", "EXT Turkey.IssueTime", "EXT Turkey.BuyerCustomer",
			"EXT Seller.Turkey.TaxOffice", "EXT Seller.Turkey.Address", "EXT Buyer.Turkey.TaxOffice", "EXT Buyer.Turkey.Address",
			"EXT Lines[0].Turkey.VAT", "EXT Lines[0].Turkey.BrandName", "EXT Lines[0].Turkey.Delivery",
			"EXT VATBreakdown[0].Turkey.ExemptionReasonCode",
		}, []string{"BR-CO-26"}},
	} {
		inv := parse(t, tc.name)
		if got := inv.NationalData(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: NationalData = %q, want %q", tc.name, got, tc.want)
		}
		if got := errorRules(validate.XML(mustUBL(t, inv), nil)); !slices.Equal(got, tc.errors) {
			t.Errorf("%s: errors of the UBL written = %q, want %q", tc.name, got, tc.errors)
		}
		_, err := ubl.Marshal(inv, &ubl.MarshalOptions{Strict: true})
		var ue *ubl.LossError
		if !errors.As(err, &ue) {
			t.Fatalf("%s: strict ubl.Marshal: %v", tc.name, err)
		}
		_, err = cii.Marshal(inv, &cii.MarshalOptions{Strict: true})
		var ce *cii.LossError
		if !errors.As(err, &ce) {
			t.Fatalf("%s: strict cii.Marshal: %v", tc.name, err)
		}
		for _, term := range tc.want {
			if !slices.Contains(ue.Terms, term) || !slices.Contains(ce.Terms, term) {
				t.Errorf("%s: %s not reported as lost: UBL %q, CII %q", tc.name, term, ue.Terms, ce.Terms)
			}
		}
	}
}

// TestForeignData writes FatturaPA, Facturae and ebInterface invoices:
// strict mode reports the Italian, Spanish and Austrian national data as
// lost, and the written document is valid against the schema but for the
// signature.
func TestForeignData(t *testing.T) {
	it, err := fatturapa.Parse(read(t, italianInvoice))
	if err != nil {
		t.Fatal(err)
	}
	es, err := facturae.Parse(read(t, spanishInvoice))
	if err != nil {
		t.Fatal(err)
	}
	at, err := ebinterface.Parse(read(t, austrianInvoic))
	if err != nil {
		t.Fatal(err)
	}
	for _, inv := range []*invoice.Invoice{it, es, at} {
		national := inv.NationalData()
		if len(national) == 0 {
			t.Fatal("no national data")
		}
		got := losses(t, inv)
		for _, term := range national {
			if !slices.Contains(got, term) {
				t.Errorf("%s: %s not reported as lost: %q", inv.Number, term, got)
			}
		}
		if r := validate.XML(marshal(t, inv, nil), nil); !unsigned(r) {
			t.Errorf("%s:\n%s", inv.Number, r)
		}
	}
}

// unsignedRules returns the rules of ids (see turkish) but those of the XML
// signature in the UBL extension, which Marshal leaves empty.
func unsignedRules(ids []string) []string {
	return slices.DeleteFunc(ids, func(id string) bool {
		return strings.Contains(id, " /Invoice/ext:UBLExtensions/")
	})
}

// TestOfficialSamples reads the examples of invoices of the UBL-TR package
// of the GİB named by FX_UBLTR (conformance/fetch.sh): every invoice reads
// without issue and is valid against the schema, but the two examples of
// the HKS whose UBL extension is empty, and its signature verifies, but the
// two examples whose ds:Signature is an empty template (IHRACAT,
// YOLCUBERABER); Marshal writes a document valid against the schema but
// for the signature that reads back to the same document, losing only the
// data that the model does not carry, and that raises the rules of the
// UBL-TR schematron of the example, but those of its signature, and no
// other: the identity document of the traveller of a tax-free sale, the
// times of the invoice period of the charging of an electric vehicle, the
// serial numbers of a machine of the investment incentive and the tax
// scheme that two exempt invoices leave empty are written back. The other
// documents of the package (despatch advices, application responses) are
// not UBL-TR invoices.
func TestOfficialSamples(t *testing.T) {
	file := os.Getenv("FX_UBLTR")
	if file == "" {
		t.Skip("FX_UBLTR not set")
	}
	zr, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if path.Dir(f.Name) != "UBLTR_1.2.1_Paketi/xml" || path.Ext(f.Name) != ".xml" {
			continue
		}
		name := path.Base(f.Name)
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		inv, err := ubltr.Parse(data)
		if errors.Is(err, ubltr.ErrNotUBLTR) {
			continue
		}
		n++
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		r := validate.XML(data, nil)
		ok := onlyScope(r)
		switch {
		case strings.HasPrefix(name, "HKS-"):
			ok = unsigned(r)
		case name == "IHRACAT.xml" || name == "YOLCUBERABER.xml":
			ok = signatureTemplate(r)
		}
		if !ok {
			t.Errorf("%s:\n%s", name, r)
		}
		want := unsignedRules(turkish(r))
		slices.Sort(want)
		unmodeled := inv.Unmodeled()
		for _, term := range losses(t, inv) {
			if !slices.Contains(unmodeled, strings.TrimPrefix(term, "EXT ")) {
				t.Errorf("%s: %s lost (unmodeled %q)", name, term, unmodeled)
			}
		}
		out := marshal(t, inv, &ubltr.MarshalOptions{Indent: true})
		r = validate.XML(out, nil)
		got := turkish(r)
		slices.Sort(got)
		if !unsigned(r) || !slices.Equal(got, want) {
			t.Errorf("%s: written:\n got  %q\n want %q\n%s", name, got, want, r)
		}
		back, err := ubltr.Parse(out)
		if err != nil {
			t.Errorf("%s: read back: %v", name, err)
			continue
		}
		if again := marshal(t, back, &ubltr.MarshalOptions{Indent: true}); !bytes.Equal(again, out) {
			t.Errorf("%s: second Marshal differs", name)
		}
	}
	if n != 28 {
		t.Errorf("%d invoices in %s", n, file)
	}
}

// FuzzParse checks that Parse does not panic, and that Marshal writes the
// invoices it reads into a document that reads back.
func FuzzParse(f *testing.F) {
	for _, name := range testInvoices {
		f.Add(read(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		inv, err := ubltr.Parse(data)
		if inv == nil {
			return
		}
		var ie *ubltr.IssuesError
		if err != nil && !errors.As(err, &ie) {
			t.Fatalf("invoice with error %v", err)
		}
		out, err := ubltr.Marshal(inv, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ubltr.Parse(out); err != nil && !errors.As(err, &ie) {
			t.Fatalf("written document does not read back: %v\n%s", err, out)
		}
	})
}
