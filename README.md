# ZeRechnung

[![Go Reference](https://pkg.go.dev/badge/github.com/ritoon/zerechnung.svg)](https://pkg.go.dev/github.com/ritoon/zerechnung)
[![CI](https://github.com/ritoon/zerechnung/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ritoon/zerechnung/actions/workflows/ci.yml)
[![Conformance](https://github.com/ritoon/zerechnung/actions/workflows/conformance.yml/badge.svg?branch=main)](https://github.com/ritoon/zerechnung/actions/workflows/conformance.yml)
[![Reference parity](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Fritoon%2Fzerechnung%2Fbadges%2Fbadge-parity.json)](#how-accurate-is-it)
[![Go Report Card](https://goreportcard.com/badge/github.com/ritoon/zerechnung)](https://goreportcard.com/report/github.com/ritoon/zerechnung)
[![codecov](https://codecov.io/gh/ritoon/zerechnung/graph/badge.svg)](https://codecov.io/gh/ritoon/zerechnung)
[![Go version](https://img.shields.io/github/go-mod/go-version/ritoon/zerechnung)](go.mod)
[![MIT license](https://img.shields.io/github/license/ritoon/zerechnung)](LICENSE)

<p align="center">
  <img src="docs/logo.png" alt="ZeRechnung, Go package for Factur-X and ZUGFeRD: the Go gopher reads an invoice next to a typewriter, a paper boat sits on the n, and a stack of invoices is marked FR and DE">
</p>

ZeRechnung is a Go package for e-invoices in the Factur-X, ZUGFeRD and XRechnung formats.

Keep generating your invoice PDFs the way you do today.
ZeRechnung adds the XML invoice and the metadata the standard requires, and the PDF becomes a compliant e-invoice.
It also reads and validates the invoices you receive, whether they come as hybrid PDFs or as plain XML (CII or UBL), signs hybrid PDFs in PAdES and verifies their signatures.
It reads, writes, validates, signs and verifies FatturaPA, the national format of the Italian SDI, and Facturae, the Spanish format of FACe and of the B2B reform.
It reads and writes the UBL invoices of the public solution of electronic invoicing of the Spanish tax agency (AEAT), with the Spanish terms of annex I of Orden HAC/1028/2026.
It reads, writes and validates ebInterface, the Austrian format of the invoices to the federal administration, Finvoice, the Finnish format of the e-invoices that banks and operators exchange, TEAPPSXML 3.0, the Finnish format of the operator Tieto, and e-arve, the Estonian national format (EVS 923), with its EN 16931 extension.
It reads, writes and validates the invoice data of Online Számla 3.0, the data of each invoice that Hungarian sellers report to the NAV, against the schema of the NAV, and e-SLOG 2.0, the Slovenian national format, with its national extensions.
It reads, writes and validates ISDOC 6, the Czech national format, against the schema of the Ministry of the Interior, and reads and writes its packages `.isdocx` with their attachments.
It reads, writes and validates the structured invoice FA(3) of the KSeF, the Polish national system of e-invoices, and its VAT RR invoice FA_RR(1) of the purchases from flat-rate farmers, against the schemas of the Ministry of Finance, and builds, reads and checks the QR codes of the KSeF.
It reads, writes and validates UBL-TR 1.2.1, the Turkish customization of UBL 2.1 for the e-Fatura and e-Arşiv invoices, against the schema and the schematron of the Turkish Revenue Administration (GİB), seals them with the financial electronic seal (mali mühür) in XAdES and verifies their seal.
It reads and validates OIOUBL 2.1, the Danish invoices and credit notes of NemHandel: it reads them into the model with their Danish meaning, and checks them against the official OIOUBL schematron.
For the French reform, it also reads, writes and validates the statuses of the life cycle of an invoice (CDAR).
It reads, writes and validates the reports of the French e-reporting (flux 10), the transactions and payments that are not e-invoiced.
For Portugal, it builds and checks the ATCUD and the QR code that every invoice carries, and draws the symbol in PNG or SVG.
For Switzerland, it builds, reads and checks the Swiss QR Code of the QR-bill, and draws it with its Swiss cross.
For the Spanish invoicing software (VERI*FACTU), it writes, reads and checks the billing records, chains their hashes, verifies a chain received, and builds and checks the QR code of the invoices.
For the Basque Country (TicketBAI), it writes, reads, checks, chains and signs the files of the invoices of Álava, Bizkaia and Gipuzkoa, verifies their signatures, and builds and checks the TicketBAI identifier and the QR code of the invoices.

- Pure Go, standard library only.
  No CGO, no Java, no external binary, no network calls.
- All Factur-X / ZUGFeRD 2.x profiles, from MINIMUM to EXTENDED, plus XRechnung, Peppol BIS Billing 3.0, NLCIUS, CIUS-IT and CIUS-RO (Romania, RO e-Factura), in CII and UBL 2.1, Peppol BIS Self-Billing 3.0, CIUS-PT, CIUS-HR (Croatia, Fiskalizacija 2.0) and CIUS-RS (Serbia, SEF) in UBL 2.1, and the Slovak eFaktúra (Peppol BIS with the requirements of the Finančná správa).
- Validation compared with the reference validators (KoSIT, Mustang) on every pull request, with the French 2026 reform, German, Dutch, Italian, Portuguese, Romanian, Croatian, Serbian, Slovak, Danish (OIOUBL) and Peppol rules built in.
- PDF/A-3 conversion of the PDFs that need no PDF engine for it, with the reasons for a refusal otherwise, checked by veraPDF in the CI.
- Fast and light: reading and validating a typical invoice takes about 25 µs and allocates 23 KB.

> [!WARNING]
> **ZeRechnung is still under development and is not ready for production.**
> It is published as an example only.
>
> Its main goal is to cover the European countries.
> It may not cover every case, neither in the standards it supports nor in its features.
>
> The project follows [semantic versioning](https://semver.org).
> Until v1, the API may change from one release to the next.
> From v1 on, we will consider the package stable enough for you to use it outside our own projects.
>
> Feedback from the community is welcome: open an [issue](https://github.com/ritoon/zerechnung/issues) with your comments on the project.

## Why this project

ZeRechnung is not meant to make VAT carousel fraud easier.
Its purpose is to make e-invoicing interoperable between the countries of Europe.

The European Union is supposed to be a free-trade area.
Yet a company that invoices a customer in a neighbouring country meets a different format, a different national CIUS, a different platform and a different set of rules at each border.
Even with a common European standard, EN 16931, lawmakers have turned the single market into a viscous one, constrained by norms and rules whose only justification seems to be the working time and the posts of the people who write them.
ZeRechnung tries to absorb that complexity so that businesses can exchange invoices across borders without having to master every national variant.

Europe would gain from one universal invoice format, accepted as is in every country.
It would make trade between countries simpler and would need far fewer government employees whose only role is to complicate things.

## Install

```bash
go get github.com/ritoon/zerechnung
```

ZeRechnung needs Go 1.24 or later.

## Quick start

### Turn your PDF into a Factur-X invoice

Describe the invoice with the `invoice` package, then hand it to `Create` together with the PDF your application already renders:

```go
package main

import (
	"log"
	"os"
	"time"

	"github.com/ritoon/zerechnung"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/validate"
)

func main() {
	host, err := os.ReadFile("invoice.pdf") // rendered by your app, ideally as PDF/A-3
	if err != nil {
		log.Fatal(err)
	}

	d := invoice.MustDecimal
	inv := &invoice.Invoice{
		Profile:   invoice.ProfileEN16931,
		Number:    "INV-2026-0042",
		TypeCode:  invoice.TypeCommercialInvoice,
		IssueDate: invoice.NewDate(2026, time.October, 15),
		Currency:  "EUR",
		Seller: invoice.Party{
			Name:    "Acme Software SAS",
			VATID:   "FR32123456789",
			Address: invoice.Address{City: "Paris", PostCode: "75001", CountryCode: "FR"},
		},
		Buyer: invoice.Party{
			Name:    "Example Client SARL",
			Address: invoice.Address{City: "Lyon", PostCode: "69002", CountryCode: "FR"},
		},
		PaymentTerms: []invoice.PaymentTerms{{DueDate: invoice.NewDate(2026, time.November, 14)}},
		Lines: []invoice.Line{{
			ID:              "1",
			Item:            invoice.Item{Name: "Support contract, October 2026"},
			Quantity:        d("2"),
			UnitCode:        "DAY",
			NetPrice:        d("450.00"),
			VATCategoryCode: invoice.VATStandard,
			VATRate:         d("20.00"),
		}},
	}

	pdf, err := zerechnung.Create(host, inv, &zerechnung.CreateOptions{
		Calculate: true,                // fill in line amounts, totals and the VAT breakdown
		Validate:  &validate.Options{}, // refuse to produce an invalid invoice
	})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("invoice-facturx.pdf", pdf, 0o644); err != nil {
		log.Fatal(err)
	}
}
```

A few things happen behind that call:

- `Calculate` works out the amounts the standard derives from the lines (here 900.00 net, 180.00 VAT, 1080.00 due), using exact decimals.
- With `Validate`, `Create` checks the XML first and returns a `*zerechnung.ValidationError` with the full report if anything is wrong.
  Nothing is written in that case.
- The PDF is changed with an incremental update.
  Your original bytes stay untouched, so an existing signature remains valid, though it does not cover the invoice: [sign after embedding](#sign-a-hybrid-pdf-in-pades).

Your PDF should already be PDF/A-3 (or PDF/A-4 for PDF 2.0), which most PDF generators can do with an option.
If yours cannot, ZeRechnung can [convert it to PDF/A-3](#convert-a-pdf-to-pdfa-3) when that needs no PDF engine, and tells you why otherwise.
The [Creating invoices](https://github.com/ritoon/zerechnung/wiki/Creating-invoices) page explains what the package writes and how to refuse a PDF that is not PDF/A.

### Read an invoice you received

```go
inv, _, err := zerechnung.Read(pdf)
if err != nil {
	log.Fatal(err)
}
fmt.Println(inv.Number, inv.Seller.Name, inv.Totals.DuePayable, inv.Currency)
for _, line := range inv.Lines {
	fmt.Println(line.Item.Name, line.Quantity, line.NetAmount)
}
```

```text
INV-2026-0042 Acme Software SAS 1080.00 EUR
Support contract, October 2026 2 900.00
```

`Read` accepts Factur-X and every ZUGFeRD version, including 1.0.
Data the model has no field for stays in the invoice: `inv.Unmodeled()` lists it, and writing the invoice back puts it in place.
More in [Reading invoices](https://github.com/ritoon/zerechnung/wiki/Reading-invoices).

### Validate an invoice

```go
report, _, err := zerechnung.Check(pdf, &validate.Options{Auto: true})
if err != nil {
	log.Fatal(err) // the file is not a readable PDF
}
if !report.Valid() {
	for _, f := range report.Errors() {
		fmt.Println(f)
	}
}
```

`Auto: true` adds the national rules of the seller's country.
The seller above is in France, so the 2026 reform rules apply, and they find what the minimal invoice is missing:

```text
...
error [BR-FR] BR-FR-10_BT-30: BR-FR-10/BT-30 : le SIREN du vendeur (ram:ID avec schemeID 0002) est obligatoire ...
error [BR-FR] BR-FR-12_BT-49: BR-FR-12/BT-49 : l'adresse électronique de l'acheteur (BT-49) est obligatoire ...
error [BR-FR] BR-FR-13_BT-34: BR-FR-13/BT-34 : l'adresse électronique du vendeur (BT-34) est obligatoire ...
```

Each finding carries the official rule ID, its severity, the XPath of the element and its line.
Messages come straight from the official artefacts, so the French rules speak French.
A complete French invoice that passes these rules is in [example_test.go](example_test.go).

To pick the rules yourself:

| To check | Use |
|---|---|
| The standard: schema, EN 16931, Factur-X profile rules | `nil` or `&validate.Options{}` |
| The national rules of the seller's country | `&validate.Options{Auto: true}` |
| The French 2026 reform | `Rules: validate.Default \| validate.France` |
| XRechnung (BR-DE) | `Rules: validate.Default \| validate.Germany` |
| French public sector (Chorus Pro) | `Rules: validate.Default \| validate.France \| validate.ChorusPro` |
| As an approved platform of the French reform, before a status 213 Rejetée | `&validate.Options{Platform: true}` |
| Peppol BIS Billing 3.0, Self-Billing 3.0 or NLCIUS | `validate.Peppol`, `validate.Netherlands` |
| CIUS-IT, the Italian CIUS of EN 16931 (BR-IT) | `validate.Italy` |
| CIUS-PT, the Portuguese CIUS of EN 16931 (BR-CIUS-PT, DT-CIUS-PT) | `validate.Portugal` |
| CIUS-RO, the Romanian CIUS of EN 16931 (BR-RO, BR-DEC-RO) | `validate.Romania` |
| The Slovak eFaktúra, beyond Peppol BIS (SK-*) | `validate.Slovakia`, or `Auto` for a seller in Slovakia |
| CIUS-HR, the Croatian CIUS of EN 16931 and its extension (HR-BR) | `validate.Croatia` |
| Irish local authorities, the CIUS of the local government for purchase order based invoices, beyond Peppol BIS (BR-IE) | `validate.LGMA` |
| Irish local authorities, the CIUS of the local government for invoices without purchase order (utility and telephone bills), beyond Peppol BIS (BR-IE) | `validate.LGMANonPO` |
| The Albanian e-invoice, beyond EN 16931 (AL-*) | `validate.Albania`, or `Auto` for a seller in Albania |
| CIUS-RS, the Serbian CIUS of EN 16931 and its extension, for the SEF (RS-*) | `validate.Serbia` |
| An XML file instead of a PDF | `validate.XML(xml, opts)` |
| A French status of the life cycle (CDAR, BR-FR-CDV) | `validate.XML(xml, nil)`: the rules apply whatever the options |
| A French e-reporting report (flux 10, schematron Flux10) | `validate.XML(xml, nil)`: the rules apply whatever the options |
| A Danish OIOUBL 2.1 invoice or credit note (OIOUBL schematron) | `validate.XML(xml, nil)`: the rules apply whatever the options |

XRechnung, Peppol, Peppol Self-Billing, NLCIUS, CIUS-IT, CIUS-PT, CIUS-RO, CIUS-HR and CIUS-RS invoices declare themselves, so their rules apply without any option.
A Slovak invoice declares Peppol BIS like any other: the Peppol rules apply to it, and `Auto` adds the Slovak requirements for a seller in Slovakia.
So does an invoice to an Irish local authority: select `validate.LGMA`, or `validate.LGMANonPO` for a utility or telephone bill without purchase order, to add the CIUS of the local government, which nothing in the invoice tells.
An Albanian invoice that gives the Albanian specification in BT-24 gets the Albanian rules without any option; one that declares EN 16931 only gets them with `Auto` for a seller in Albania.
All the options and rule sets are described in [Validating invoices](https://github.com/ritoon/zerechnung/wiki/Validating-invoices).

### Read and validate at once

```go
inv, report, _, err := zerechnung.ReadAndCheck(pdf, &validate.Options{Auto: true})
```

`ReadAndCheck` reads the PDF and parses the XML once, where `Read` followed by `Check` does both twice: the invoice and the error are those of `Read`, the report that of `Check`.
For an XML file, `validate.Parse(xml, opts)` does the same with the `Parse` function of its syntax (`cii`, `ubl`, `ubltr`, `fatturapa`, `facturae`, `ebinterface`, `finvoice`, `teappsxml`, `earve`, `onlineszamla`, `eslog`, `isdoc` or `ksef`) and `validate.XML`.
On the 13 KB example invoice, reading and validating the XML takes 30 µs instead of 40 µs; with `PDFA: validate.PDFABasic`, reading and checking the 149 KB PDF takes 87 µs instead of 131 µs.

### Work with the XML directly

The `cii`, `ubl`, `ubltr`, `fatturapa`, `facturae`, `ebinterface`, `finvoice`, `teappsxml`, `earve`, `onlineszamla`, `eslog`, `isdoc` and `ksef` packages read and write the XML with the same `invoice.Invoice` model, so converting between syntaxes is a parse and a marshal:

```go
// Write the CII XML for a given profile.
xml, err := cii.Marshal(inv, &cii.MarshalOptions{Profile: invoice.ProfileBasic})

// Convert a UBL invoice to CII.
fromUBL, err := ubl.Parse(ublXML)
ciiXML, err := cii.Marshal(fromUBL, nil)

// Convert a FatturaPA invoice to UBL, with its Italian data in the
// extensions of a domestic invoice (EXT-IT), and a CII invoice to FatturaPA.
fromSDI, err := fatturapa.Parse(sdiXML)
ublXML, err = ubl.Marshal(fromSDI, nil)
sdiXML, err = fatturapa.Marshal(inv, nil)

// Convert a Facturae invoice to UBL, and a UBL invoice to Facturae 3.2.2.
fromFACe, err := facturae.Parse(faceXML)
ublXML, err = ubl.Marshal(fromFACe, nil)
faceXML, err = facturae.Marshal(fromUBL, nil)

// Convert an ebInterface invoice (4.3 to 6.1) to CII, and a CII invoice to
// ebInterface 6.1.
fromERB, err := ebinterface.Parse(ebXML)
ciiXML, err = cii.Marshal(fromERB, nil)
ebXML, err = ebinterface.Marshal(inv, nil)

// Convert a Finvoice invoice (3.0 or 2.01) to UBL, and a UBL invoice to
// Finvoice 3.0, encoded in ISO-8859-15.
fromFinvoice, err := finvoice.Parse(finvoiceXML)
ublXML, err = ubl.Marshal(fromFinvoice, nil)
finvoiceXML, err = finvoice.Marshal(fromUBL, nil)

// Convert a TEAPPSXML 3.0 invoice to CII, and a UBL invoice to TEAPPSXML,
// encoded in ISO-8859-1.
fromTieto, err := teappsxml.Parse(tietoXML)
ciiXML, err = cii.Marshal(fromTieto, nil)
tietoXML, err = teappsxml.Marshal(fromUBL, nil)

// Write the invoice data that a Hungarian seller reports to the NAV
// (Online Számla 3.0) from a UBL invoice, and read them back.
navXML, err := onlineszamla.Marshal(fromUBL, nil)
fromNAV, err := onlineszamla.Parse(navXML)

// Convert a Slovenian e-SLOG 2.0 invoice to UBL, with its national data
// reported as lost in strict mode, and a UBL invoice to e-SLOG.
fromESLOG, err := eslog.Parse(eslogXML)
ublXML, err = ubl.Marshal(fromESLOG, nil)
eslogXML, err = eslog.Marshal(fromUBL, nil)
// Convert a Czech ISDOC 6 invoice, or its package .isdocx with the
// attachments, to UBL, and a UBL invoice to an ISDOC 6.0.2 package.
fromISDOC, err := isdoc.Parse(isdocXML)
fromISDOCX, err := isdoc.ParseArchive(isdocx)
ublXML, err = ubl.Marshal(fromISDOCX, nil)
isdocx, err = isdoc.MarshalArchive(fromUBL, nil)
// Convert a Polish structured invoice of the KSeF (FA(3), or a VAT RR
// invoice FA_RR(1)) to UBL, and a UBL invoice to FA(3).
fromKSeF, err := ksef.Parse(ksefXML)
ublXML, err = ubl.Marshal(fromKSeF, nil)
ksefXML, err = ksef.Marshal(fromUBL, nil)

// Convert a Turkish UBL-TR invoice (e-Fatura, e-Arşiv) to CII, and a UBL
// invoice to UBL-TR, to be signed before it is sent.
fromGIB, err := ubltr.Parse(gibXML)
ciiXML, err = cii.Marshal(fromGIB, nil)
gibXML, err = ubltr.Marshal(fromUBL, nil)

// Embed an XML invoice that another system produced.
pdf, err := zerechnung.Embed(host, xml, nil)
```

## More examples

### Attach supporting documents

```go
pdf, err := zerechnung.Embed(host, xml, &zerechnung.EmbedOptions{
	Attachments: []zerechnung.File{
		{Name: "order-4512.pdf", Data: order, Description: "Purchase order 4512"},
		{Name: "timesheet.csv", Data: timesheet}, // MIME type guessed from the extension
	},
})
```

### Refuse a PDF that is not PDF/A

```go
pdf, err := zerechnung.Create(host, inv, &zerechnung.CreateOptions{
	Embed: zerechnung.EmbedOptions{RequirePDFA: true},
})
if errors.Is(err, zerechnung.ErrNotPDFA) {
	// the host PDF does not declare PDF/A-2, PDF/A-3 or PDF/A-4
}
```

### Convert a PDF to PDF/A-3

```go
pdf, err := zerechnung.Embed(host, xml, &zerechnung.EmbedOptions{ConvertPDFA: true})
var ce *zerechnung.ConversionError
if errors.As(err, &ce) { // wraps zerechnung.ErrNotConvertible
	for _, r := range ce.Reasons {
		log.Println(r) // page 1 /Contents: the font "Helvetica" (Type1) shows text but its font program is not embedded…
	}
}
```

`ConvertPDFA` (or `EmbedOptions.ConvertPDFA`, for a host that does not declare PDF/A) rewrites a PDF 1.x file as PDF/A-3, in pure Go and without rendering it.
It adds a PDF/A output intent (an sRGB ICC profile computed by the package, unless the PDF has one), declares PDF/A-3 in the XMP metadata, removes JavaScript, forbidden actions and other entries PDF/A does not allow, re-encodes LZW streams with Flate, cleans graphics states, images and annotations, and completes the embedded files.
It refuses, with every reason and where it was found, what it cannot fix without a PDF engine: a font that shows visible text without being embedded, a glyph its font program lacks or whose width differs, DeviceCMYK without a CMYK profile, a JPEG 2000 image PDF/A does not allow, a hidden annotation or one without an appearance, a signed document, PDF 2.0.
The converted file must then pass the PDF/A checks of `Check`, and the CI runs veraPDF on the converted files (see [How accurate is it?](#how-accurate-is-it)).

### Show what is wrong when Create refuses an invoice

```go
var verr *zerechnung.ValidationError
if errors.As(err, &verr) {
	for _, f := range verr.Report.Errors() {
		fmt.Println(f.Rule, f.Message, f.Path)
	}
}
```

### Check an invoice for Chorus Pro

```go
report := validate.XML(xml, &validate.Options{
	Rules:       validate.Default | validate.France | validate.ChorusPro,
	PublicBuyer: validate.PublicBuyer{ServiceCodeRequired: true, EngagementRequired: true},
})
```

### Check many invoices on a server

The invoices of one issuer come from the same software and usually embed the same fonts.
A `Checker` keeps the font programs it reads, so that the next PDF that embeds them skips their decompression, about half the time of `Check`.
Create one and share it between requests: it is safe for concurrent use.

```go
var checker = zerechnung.NewChecker(&zerechnung.CheckerOptions{FontCache: 32 << 20}) // 32 MiB of decoded fonts

func handle(pdf []byte) (*validate.Report, error) {
	report, _, err := checker.Check(pdf, &validate.Options{Auto: true})
	return report, err
}
```

A font is found by the SHA-256 of its stream, so the findings are those of `Check`.
From the second PDF with the same fonts, the full check of the 149 KB example takes about 300 µs instead of 530 µs.

### Write an e-reporting report (France)

From September 2026 for large and mid-size companies, September 2027 for the others, the French reform asks the companies to report to the tax administration, through their platform, the transactions that are not e-invoiced (with consumers, with companies established abroad) and the payments of services.
The `ereporting` package reads and writes these reports (flux 10 of the PPF specifications), and `validate.XML` checks them against the schemas of France_RFE and the rules of the PPF on their content:

```go
rep := &ereporting.Report{
	Document: ereporting.Document{ID: "TR-2026-09-0001", IssueDateTime: time.Now(), TypeCode: "IN",
		Sender: ereporting.Party{ID: "0042", SchemeID: "0238", Name: "Plateforme agréée", RoleCode: "WK"},
		Issuer: ereporting.Party{ID: "123456782", SchemeID: "0002", Name: "Fromagerie du Val", RoleCode: "SE"}},
	Transactions: &ereporting.TransactionsReport{
		Period: ereporting.Period{Start: invoice.NewDate(2026, 9, 1), End: invoice.NewDate(2026, 9, 30)},
		// Invoices: the invoices to foreign companies; Transactions: the daily totals of the sales to consumers.
	},
}
xml, err := ereporting.Marshal(rep, &ereporting.MarshalOptions{Indent: true})
report := validate.XML(xml, nil) // the XSD-* rules, ER-01 and the 150 rules of the schematron Flux10 (F10-*)
```

### Declare VAT on debits (France)

```go
inv.TaxPointDateCode = invoice.TaxPointDebits
```

### Report the status of an invoice (France)

In the French reform, the platforms exchange the statuses of the life cycle of each invoice (Déposée, Rejetée, Refusée, Encaissée…) as CDAR messages, and send them to the PPF.
The `cdar` package reads, writes and builds them; `validate.XML` checks them against the CDAR D22B schema and the BR-FR-CDV rules:

```go
// The status 200 Déposée of an invoice the platform accepted, for the seller and the PPF.
status, err := cdar.Deposited(inv, &cdar.BuildOptions{Platform: cdar.Party{IDs: []invoice.Identifier{{ID: "0003", Scheme: cdar.SchemePlatform}}, Name: "PA-E Vendeur"}})

// Or the status 213 Rejetée, one detail per error of the validation report.
report := validate.XML(invoiceXML, &validate.Options{Platform: true})
status, err = cdar.Rejected(inv, report, nil)

xml, err := cdar.Marshal(status, &cdar.MarshalOptions{Indent: true})
fmt.Println(validate.XML(xml, nil).Valid()) // true

// On reception: the referenced invoice, its status and the reasons.
msg, err := cdar.Parse(xml)
```

`Platform: true` validates as an approved platform (plateforme agréée) does before it accepts an invoice or rejects it: the French rules apply whatever the other options, in the order of the explanatory note of the FNFE-MPE (schema, rules of EN 16931 and of the profile, rules BR-FR, then Chorus Pro), MINIMUM and BASIC are refused, and `Check` also makes errors of the checks of the Factur-X attachment and of its XMP description (`PDF-11`, `PDF-17`, `PDF-26`, `PDF-27`).
`cdar.Rejected` gives each error the reason of the status 213 that `cdar.RejectReason` finds for it: `MONTANTTOTAL_ERR` for the totals, `CALCUL_ERR` for the VAT breakdown, `ADR_ERR` for the electronic addresses, `REJ_CONT_B2G` for Chorus Pro, `REJ_SEMAN` otherwise.
The duplicates (`DOUBLON`, `REJ_UNI`), the directory and the routing (`DEST_INC`, `REJ_ADR`), the transmission to the PPF and the archiving need a state or the network, and stay with the platform.

### Sign a hybrid PDF in PAdES

`Sign` adds a PAdES signature (ETSI EN 319 142-1) to a PDF, as an incremental update that keeps PDF/A conformance.
Sign once the invoice is embedded, so that the signature covers it, or set `EmbedOptions.Sign` to do both in one call.
The key only signs a digest, and nothing is fetched: the time-stamp tokens come from the `Timestamper` you give, which sends the RFC 3161 request to your time-stamping authority.

```go
signed, err := zerechnung.Sign(hybrid, &zerechnung.SignOptions{
	Signer: key, Chain: []*x509.Certificate{cert, issuingCA},
	Reason: "Invoice", Location: "Paris",
	Timestamp: tsa, // optional: a signature time-stamp makes it B-T
})
// Long-term validation: the chain and the revocation data (B-LT), then a
// document time-stamp over them (B-LTA).
signed, err = zerechnung.AddValidationData(signed, &zerechnung.ValidationData{Certificates: chain, OCSP: responses})
signed, err = zerechnung.AddDocumentTimestamp(signed, tsa, 0)

// On reception: Check reports the signatures under SIG-01 to SIG-14, and
// VerifySignatures describes them (signer, seal or signature, qualified,
// PAdES level, what changed after each one).
report, sigs, err := zerechnung.VerifySignatures(signed, &validate.TrustOptions{Roots: qualifiedCAs})
```

`SignOptions.Certify` certifies the document instead (DocMDP).
`Embed` refuses a certified PDF (`ErrCertified`), since its certification permits no embedded file; into a PDF with an approval signature it embeds the invoice, which the signature then does not cover, and `Check` warns about it (SIG-05).

### Sign and verify a FatturaPA file

The SDI accepts FatturaPA files signed in CAdES (`.xml.p7m`) or XAdES, and requires the signature for invoices to public administrations.
The key only signs a digest, so it can stay in a smart card, an HSM or a remote signing service:

```go
opts := &fatturapa.SignOptions{Signer: key, Chain: []*x509.Certificate{cert, issuingCA}}
p7m, err := fatturapa.SignCAdES(sdiXML, opts) // or SignXAdES
name, err := fatturapa.FileName("IT", "01234567890", "00001", true) // IT01234567890_00001.xml.p7m

// On reception: the document, once every signature verifies.
doc, sig, err := fatturapa.Unwrap(p7m)

// The checks of the SDI, under its error codes (00100 expired, 00102 invalid, 00104 untrusted...).
report := fatturapa.VerifySignature(p7m, &fatturapa.VerifyOptions{Roots: qualifiedCAs, OCSP: responses, Name: name})
```

### Sign and verify a Facturae invoice

FACe only receives signed Facturae invoices, and the Spanish B2B reform asks for an advanced electronic signature too (Real Decreto 238/2026, article 7.3).
`facturae.Sign` writes the XAdES-EPES signature of the signature policy of Facturae v3.1, enveloped in the document; the key can stay in its device here too:

```go
signed, err := facturae.Sign(faceXML, &facturae.SignOptions{Signer: key, Chain: []*x509.Certificate{cert, issuingCA}})

// On reception: who signed, when, as what, under which policy, once the signature verifies.
sig, err := facturae.ReadSignature(signed)

// The policy, the signing time, the role and the certificate (ES-SIG-01 not signed, ES-SIG-03 policy, ES-SIG-09 untrusted...).
report := facturae.VerifySignature(signed, &facturae.VerifyOptions{Roots: qualifiedCAs, OCSP: responses})
```

### Seal and verify a UBL-TR invoice (Turkey)

The e-Fatura and e-Arşiv invoices carry the financial electronic seal (mali mühür) of the taxpayer or of its private integrator, or the qualified electronic signature of a sole proprietor: a XAdES-BES signature in the UBL extension of the invoice.
`ubltr.Sign` writes it where the GİB expects it, with a key that can stay in its device:

```go
sealed, err := ubltr.Sign(gibXML, &ubltr.SignOptions{Signer: key, Chain: []*x509.Certificate{sealCert, kamuSM}})

// On reception: who sealed it (the VKN of the seal, the TCKN of a signature) and when, once it verifies.
sig, err := ubltr.ReadSignature(sealed)

// The signed properties, cac:Signature and the certificate (TR-SIG-02 invalid, TR-SIG-05 other signer, TR-SIG-07 untrusted...).
report := ubltr.VerifySignature(sealed, &ubltr.VerifyOptions{Roots: kamuSMRoots, CRLs: crls})
```

### Print the ATCUD and the QR code (Portugal)

Every Portuguese invoice carries an ATCUD, the validation code of its series and its sequential number, and a QR code whose content the tax authority (AT) defines field by field.
The `atcud` package builds both from the invoice and the data of the AT, checks those of the invoices you receive, and returns the symbol: placing it on the document stays with the software that renders it.

```go
q, err := atcud.Build(inv, &atcud.Data{
	ValidationCode: "ZRSERIE7", // returned by the AT for the series of the invoice
	Hash:           "Zr4q",     // or atcud.HashChars(signature)
	Certificate:    "9999",     // the certificate number of your invoicing software
})
fmt.Println("ATCUD:" + q.ATCUD) // ATCUD:ZRSERIE7-41, printed right above the QR code
sym, err := q.Symbol()          // level M, byte mode, version 9 at least
err = sym.SVG(w, nil)           // or sym.PNG(w, &qrcode.Render{Scale: 8}); 30 × 30 mm at least on the page

// On reception: every field that breaks the specification, named by its code (A to S).
q, err = atcud.Parse(content)
```

The `qrcode` package draws the symbol, with rectangles over it if needed, such as the cross of the Swiss QR-bill.

### Print the Swiss QR Code (Switzerland)

The QR-bill is the payment part of the invoices of Switzerland and Liechtenstein: its Swiss QR Code holds the account, the creditor, the amount, the reference and the debtor, as the Implementation Guidelines of SIX define them.
The `qrbill` package builds the content from the invoice, checks the codes you receive line by line, and returns the symbol with its Swiss cross: the layout of the payment part and the receipt stays with the software that renders the invoice.

```go
ref, err := qrbill.NewQRReference("2026123")                 // 26 digits and their check digit, for a QR-IBAN
bill, err := qrbill.Build(inv, &qrbill.Data{Reference: ref}) // or a Creditor Reference (RF…) with an IBAN
sym, err := bill.Symbol()                                    // level M, version 25 at most
err = sym.SVG(w, qrbill.Render(sym, 4))                      // with the Swiss cross; 46 × 46 mm on the page

// On reception: every line that breaks the guidelines, named by its number and element.
bill, err = qrbill.Parse(content, qrbill.Guidelines24) // or qrbill.Guidelines23, valid until November 2027
```

### Chain the billing records and print the QR code (Spain, VERI*FACTU)

From 2027, the invoicing software of Spanish companies (Real Decreto 1007/2023) writes a billing record for every invoice it issues or cancels, chains each record to the previous one by its SHA-256 hash (Orden HAC/1177/2024) and prints a QR code on the invoice, whose URL lets the buyer check it with the AEAT.
The `verifactu` package writes and reads the records of the AEAT designs, computes and checks their hashes, and builds and checks the QR code: sending the records to the AEAT and drawing the invoice stay with the invoicing software.

```go
a := &verifactu.Alta{ID: verifactu.InvoiceID{Issuer: "89890001K", Number: "12345678/G33", Date: invoice.NewDate(2024, 1, 1)},
	Type: "F1", TaxTotal: invoice.MustDecimal("12.35"), Total: invoice.MustDecimal("123.45") /* ... */}
err := verifactu.Seal(last, a)        // links the record to the last one of the system and computes its hash
err = a.Check()                       // the values the schema of the AEAT refuses
doc, err := verifactu.Marshal(a, nil) // or MarshalBatch, RegFactuSistemaFacturacion
sym, err := a.QR().Symbol()           // level M; 30 to 40 mm wide, under verifactu.Heading and above verifactu.Legend

// On reception: the hash of each record, the links of the chain, the order of the records.
batch, err := verifactu.ParseBatch(data)
err = verifactu.Verify(batch.Records...)
q, err := verifactu.ParseQR(url) // each parameter that breaks the specification, with the error code of the AEAT
```

### Print the QR codes of the KSeF (Poland)

A visualization of an invoice of the KSeF, a PDF or a print, carries the code I, whose URL lets anyone check the invoice in the KSeF and download it, with the KSeF number of the invoice under it, or `OFFLINE` until the KSeF assigns it.
An invoice issued offline also carries the code II, signed by the KSeF certificate of the issuer, with `CERTYFIKAT` under it.
The `ksef` package builds both from the file of the invoice, as sent to the KSeF, and checks them on reception:

```go
code, err := ksef.NewInvoiceQR(data) // NIP of the seller, P_1 and SHA-256 of the file; code.Env = ksef.Test for the test environment
sym, err := code.Symbol()            // level M; ksef.LabelOffline under it until the KSeF number is known

// Offline: the code II, signed by the private key of the KSeF certificate (RSA or ECDSA P-256).
cert2 := code.CertificateQR(ksef.ContextNIP, "5250000015", cert)
err = cert2.Sign(key)
sym, err = cert2.Symbol() // ksef.LabelCertificate under it

// On reception: each part of the URL, the code I against the file, the code II against the certificate.
q, err := ksef.ParseInvoiceQR(url)
err = q.Verify(data)
c, err := ksef.ParseCertificateQR(url2)
err = c.Verify(cert)
```

### Sign the TicketBAI file and print the identifier and the QR code (Basque Country)

In Álava, Bizkaia and Gipuzkoa, the invoicing software generates a file for every invoice before issuing it, chains it to the file of the previous invoice, signs it in XAdES under the policy of the territory, and prints on the invoice the TicketBAI identifier and a QR code that lead to the service of the provincial council.
The `ticketbai` package writes, reads and checks the files of the schemas 1.2.2, chains and signs them, verifies their signatures, and builds and checks the identifier and the QR code: sending the files to the provincial councils (and the LROE of Bizkaia) stays with the invoicing software.

```go
inv := &ticketbai.Invoice{Issuer: ticketbai.Issuer{NIF: "B00000034", Name: "Emisor Ficticio SL"},
	Series: "TB-2026", Number: "000127", Date: invoice.NewDate(2026, 12, 3), Time: "10:20:30" /* ... */}
err := inv.Chain(prev)                // links the file to the previous invoice, read from its signed file
err = inv.Check()                     // the values the schema refuses
doc, err := ticketbai.Marshal(inv, nil)
signed, err := ticketbai.Sign(doc, &ticketbai.SignOptions{Territory: ticketbai.Gipuzkoa, Signer: key, Chain: certs})
f, err := ticketbai.Parse(signed)     // reads the value of the signature back
id, err := f.(*ticketbai.Invoice).Identifier()      // TBAI-B00000034-031226-…-CRC
qr, err := f.(*ticketbai.Invoice).QR(ticketbai.Gipuzkoa)
sym, err := qr.Symbol()               // level M, 30 to 40 mm wide, under the identifier

// On reception: the signature, the policy of the territory, the chain, the QR code.
s, err := ticketbai.ReadSignature(signed)
err = s.Check(ticketbai.Gipuzkoa)
err = ticketbai.VerifyChain(invoices...)
q, err := ticketbai.ParseQR(url)      // the URL of the territory, the identifier and the CRC-8
```

The runnable examples are in [example_test.go](example_test.go) and on [pkg.go.dev](https://pkg.go.dev/github.com/ritoon/zerechnung).

## Command line

```bash
go install github.com/ritoon/zerechnung/cmd/zerechnung@latest
```

```text
$ zerechnung info testdata/EN16931_Einfach.pdf
PDF version:        1.4
Attachment:         factur-x.xml (13396 bytes, text/xml)
AFRelationship:     Alternative (in /AF: true)
Modification date:  2022-02-18T17:13:44+01:00
PDF/A:              3B
XMP namespace:      urn:factur-x:pdfa:CrossIndustryDocument:invoice:1p0#
XMP profile:        EN 16931 (document INVOICE, file factur-x.xml, version 1.0)
Profile (BT-24):    EN 16931
Invoice:            471102, type 380, issued 2018-03-05
Seller:             Lieferant GmbH (DE)
Buyer:              Kunden AG Mitte (DE)
Total:              473.00 EUR without VAT, 529.87 with VAT, 529.87 due
Lines:              2

$ zerechnung validate testdata/EN16931_Einfach.pdf
Profile: EN 16931
warning [PDF] PDF-06: the catalog has no PDF/A output intent (/S /GTS_PDFA1) (catalog /OutputIntents)
0 error(s), 1 warning(s)
```

| Command | What it does |
|---|---|
| `zerechnung info invoice.pdf` | Summarises the PDF and the invoice |
| `zerechnung extract [-o out.xml] invoice.pdf` | Extracts the XML |
| `zerechnung validate [-fr] [-de] [-auto] [-platform] [-face] [-pdfa basic] [-roots roots.pem] [-json] ... file` | Validates a PDF or an XML file (CII, UBL, OIOUBL, FatturaPA, Facturae, whose signature it describes, ebInterface, Finvoice, TEAPPSXML 3.0, e-arve, the invoice data of Online Számla 3.0, e-SLOG 2.0, an ISDOC 6 invoice or its package `.isdocx`, the Polish structured invoice FA(3) or VAT RR invoice FA_RR(1) of the KSeF, a Turkish UBL-TR invoice, whose seal it describes and checks, a French CDAR status or a French e-reporting report), and exits with code 1 on errors; `-platform` validates as an approved platform of the French reform, `-face` requires the signature of a Facturae invoice and checks it, `-pdfa basic` skips the PDF/A checks that read the pages and the fonts, `-roots` checks the signatures of a PDF, with `-face` that of a Facturae invoice, and the seal of a UBL-TR invoice, against trusted roots |
| `zerechnung embed -xml invoice.xml [-attach file]... [-convert-pdfa] input.pdf` | Embeds an XML invoice in a PDF, converting it to PDF/A-3 first with `-convert-pdfa` |
| `zerechnung pdfa [-o out.pdf] input.pdf` | Converts a PDF to PDF/A-3, or prints why it cannot, one reason per line |
| `zerechnung sign -key key.pem -cert cert.pem [-certify 1\|2\|3] [-o out.pdf] input.pdf` | Signs a PDF in PAdES Baseline B-B with a PEM key and its certificate chain, or certifies it |
| `zerechnung json file` | Prints the parsed invoice as JSON (CII, UBL, FatturaPA, signed `.xml.p7m` included, Facturae, ebInterface, Finvoice, TEAPPSXML 3.0, e-arve, the invoice data of Online Számla 3.0, e-SLOG 2.0, an ISDOC 6 invoice or its package `.isdocx`, the Polish structured invoice FA(3) or VAT RR invoice FA_RR(1) of the KSeF or a Turkish UBL-TR invoice; an array for a FatturaPA or Facturae batch, a TEAPPSXML or e-arve file of several invoices or invoice data that modify several invoices), the parsed CDAR status or the parsed e-reporting report |
| `zerechnung rules [-fr] [-de] ...` | Lists the rules that are implemented |

Since `validate` exits with code 1 when it finds errors, you can drop it into a CI pipeline as is.
Run `zerechnung help` for every flag.

## HTTP server and Docker image

`zerechnung-server` exposes the package as an HTTP API for microservices, in a [Docker image](https://hub.docker.com/r/ritoon/zerechnung) for Linux and Windows Server.
One request turns invoice data into a signed Factur-X PDF: rendering as PDF/A-3, CII XML, validation and PAdES signature.
Other endpoints validate, sign, verify, extract and convert invoices: they recognize the Turkish UBL-TR invoices (e-Fatura, e-Arşiv), read them as JSON, seal them with the financial electronic seal (mali mühür) of the server's key and check their seal when they validate them.
Authentication uses a JWT or basic auth, the signing key is a PKCS#12 or PEM file, and logs can go to syslog, GELF, OpenTelemetry, Loki or HTTP.

```bash
docker run -d -p 8080:8080 \
  -e ZR_BASIC_USERS='billing:change-me' \
  -e ZR_SIGN_PKCS12_FILE=/run/secrets/sign.p12 -e ZR_SIGN_PKCS12_PASSWORD='p12 password' \
  -v "$PWD/company.p12:/run/secrets/sign.p12:ro" \
  ritoon/zerechnung

curl -u billing:change-me -H 'Content-Type: application/json' \
  --data-binary @server/examples/invoice-request.json -o invoice.pdf http://localhost:8080/v1/invoices
```

The [server's README](server/README.md) documents the endpoints, the settings and the deployment with Compose and Kubernetes.
The server is a module of its own, as it uses the network (JWKS, log collectors), which this package never does.

## What's supported

| Format | Read | Write | Validate |
|---|---|---|---|
| Albania, the electronic invoice of the DPT (EN 16931 in UBL and CII) | yes | yes | yes, with the requirements of instruction no. 20 of 2020 beyond EN 16931 |
| ATCUD and QR code, Portugal (Portaria n.º 195/2020, specifications of the AT 1.1) | yes | yes, from the invoice, and the symbol in PNG or SVG | the format of each field, the ATCUD against the document number |
| CDAR D22B statuses of the life cycle of an invoice, France (CDV) | yes | yes, and builds the statuses 200 Déposée and 213 Rejetée | XSD D22B and the BR-FR-CDV rules |
| CIUS-HR, Croatia (UBL), with its extension EXT-HR (Fiskalizacija 2.0) | yes | yes | yes |
| CIUS-IT, Italy (CII and UBL), with its extensions EXT-IT in UBL | yes | yes | yes |
| CIUS-PT, Portugal (UBL) | yes | yes | yes |
| CIUS-RO, Romania (UBL and CII) | yes | yes | yes |
| CIUS-RS, Serbia (UBL), with its extension (SEF) | yes, the extension and the seller VAT status kept as extensions of the model | yes, without them | yes, with the requirements of the specification of the Ministry of Finance, which publishes no schematron |
| e-arve 1.2 and 1.2.EN, Estonia (EVS 923), with the EN extension of ITL | yes | yes (1.2.EN) | XSD 1.2.EN of ITL; EN 16931 rules through CII or UBL |
| E-reporting reports, France (flux 10): transactions and payments | yes | yes | XSD of France_RFE 1.4.0.04, the values that cannot be read (ER-01) and the rules of the PPF (schematron Flux10) |
| e-SLOG 2.0, Slovenia (INVOIC D01B of GZS), with its national extensions | yes | yes | XSD eSLOG20_INVOIC_v200 of GZS and the values that cannot be read (ESLOG-01); EN 16931 rules through CII or UBL |
| ebInterface 4.3, 5.0, 6.0 and 6.1, Austria | yes | yes (6.1) | XSD of its version; EN 16931 rules through CII or UBL |
| eFaktúra, Slovakia (Peppol BIS in UBL) | yes | yes | yes, with the requirements of the Finančná správa beyond Peppol BIS |
| Factur-X 1.0x / ZUGFeRD 2.x (CII): MINIMUM, BASIC WL, BASIC, EN 16931, EXTENDED, EXTENDED-CTC-FR | yes | yes | yes |
| Facturae 3.2, 3.2.1 and 3.2.2, Spain | yes | yes (3.2.2) | XSD of its version; EN 16931 rules through CII or UBL |
| Facturae signatures, XAdES-EPES | yes | yes, under the policy of Facturae v3.1 | the policy, the role of the signer and the certificate (FACe rule set) |
| FatturaPA 1.2, Italy (FPA12 and FPR12) | yes | yes | XSD 1.2.4 and the SDI checks on the content; CIUS-IT and EXT-IT rules through UBL |
| FatturaPA signatures, CAdES (`.xml.p7m`) and XAdES | yes | yes, Baseline B | the SDI checks (§5.1.1) and the file size |
| Finvoice 3.0 and 2.01, Finland | yes | yes (3.0) | XSD of its version; EN 16931 rules through CII or UBL |
| Greece, invoices between businesses (decision A.1017/2020: EN 16931 and the rules of Peppol BIS, in UBL) | yes, with the MARK number and the invoice URL | yes | yes, Peppol BIS and its Greek rules; not the data of the certified providers (decision A.1112/2025) |
| Ireland, invoices to local authorities (Peppol BIS in CII and UBL) | yes | yes | yes, with the two CIUS of the local government (with and without purchase order) beyond Peppol BIS |
| ISDOC 6.0.2, Czech Republic (the national format of the Ministry of the Interior), and its package `.isdocx` | yes, 6.0 to 6.0.2, with the attachments of the package | yes (6.0.2), with the attachments of the package | XSD isdoc-invoice 6.0.2 of the Ministry of the Interior and the values that cannot be read (ISDOC-01); EN 16931 rules through CII or UBL |
| KSeF structured invoice FA(3), Poland (the national system of e-invoices) | yes | yes | XSD FA(3) of the Ministry of Finance, the values that cannot be read (KSF-01) and the content rules of its brochure (KSF-03 to KSF-20); EN 16931 rules through CII or UBL |
| KSeF VAT RR invoice FA_RR(1), Poland (purchases from flat-rate farmers) | yes | yes | XSD FA_RR(1) of the Ministry of Finance and the values that cannot be read (KSF-01); EN 16931 rules through CII or UBL |
| NLCIUS, the Netherlands (CII and UBL) | yes | yes | yes |
| OIOUBL 2.1, Denmark (UBL 2.1 Invoice and CreditNote of NemHandel) | yes | no, written in the EN 16931 binding | XSD UBL 2.1 and the OIOUBL schematron 1.17.2 |
| Online Számla 3.0 invoice data, Hungary (InvoiceData, the data reported to the NAV) | yes | yes | XSD 3.0 of the NAV and the values that cannot be read (OSZ-01); EN 16931 rules through CII or UBL |
| PAdES signatures of hybrid PDFs | yes | yes, Baseline B-B, B-T, B-LT and B-LTA, approval or certification | integrity, PAdES baseline level, DocMDP, the changes after each signature, trust and revocation against the data you pass |
| Peppol BIS Billing 3.0 (CII and UBL) | yes | yes | yes |
| Peppol BIS Self-Billing 3.0 (UBL): self-billed invoices, debit notes and credit notes | yes | yes | yes |
| QR codes of the KSeF, Poland (code I of every invoice and code II of the invoices issued offline, documentation of the Ministry of Finance of 21 August 2025) | yes | yes, from the file of the invoice, the code II signed in RSASSA-PSS or ECDSA P-256, and the symbol in PNG or SVG | each part of the URL against the patterns of the KSeF, the code I against the file of the invoice, the signature of the code II against the certificate |
| Swiss QR Code of the QR-bill, Switzerland and Liechtenstein (Implementation Guidelines 2.4 and 2.3 of SIX) | yes | yes, from the invoice, and the symbol with the Swiss cross in PNG or SVG | each line: account and reference, check digits, lengths, character set, amount, billing information S1 |
| TEAPPSXML 3.0, Finland (invoices of Tieto) | yes | yes | XSD 3.0 of Tieto and the values that cannot be read (TX-01); EN 16931 rules through CII or UBL |
| TicketBAI files, identifier and QR code, Basque Country (schemas 1.2.2 of Álava, Bizkaia and Gipuzkoa) | yes | yes, chained and signed in XAdES-EPES under the policy of the territory, and the symbol of the QR code in PNG or SVG | the values the schema refuses, the links of a chain, the signature and the policy of the territory, the CRC-8 of the identifier and of the QR code |
| UBL 2.1 Invoice and CreditNote (EN 16931) | yes | yes | yes |
| UBL invoices of the public solution of the AEAT, Spain (annex I of Orden HAC/1028/2026), with the Spanish terms BT-ES and BG-ES | yes | yes, in UBL 2.1 | no: `EN16931-EDITION-01`, the business rules of the AEAT being a draft |
| UBL-TR 1.2.1, Turkey (e-Fatura and e-Arşiv invoices of the GİB) | yes | yes, and seals in XAdES-BES (mali mühür) | XSD UBL-TR 1.2.1 and the UBL-TR schematron of the GİB, the values that cannot be read (UBLTR-01), the seal or signature of a signed invoice (TR-SIG); EN 16931 rules through CII or UBL |
| VERI*FACTU billing records and QR code, Spain (Orden HAC/1177/2024, specifications of the AEAT) | yes | yes, chained and hashed, and the symbol of the QR code in PNG or SVG | the values the schema of the records refuses, the hashes and the links of a chain, each parameter of the QR code with the error code of the AEAT |
| XRechnung (CII and UBL) | yes | yes | yes |
| ZUGFeRD 1.0 | yes | as Factur-X | minimal checks |

Validation covers the XSD schemas, the EN 16931 rules (CEN 1.3.17), the Factur-X 1.09.2 profile rules, the French BR-FR rules (2026 reform), the EXTENDED-CTC-FR rules of the FNFE-MPE (France_RFE 1.4.0.04, CII and UBL), the German BR-DE rules (XRechnung 3.0.2), Peppol BIS Billing 3.0 and Self-Billing 3.0 (release 3.1.0 of both), the Dutch BR-NL rules, the Italian CIUS-IT rules and those of its extensions (BR-IT, BR-IT-DE, technical rules 2.7), the Portuguese CIUS-PT rules (schematron 2.1.1 of eSPap), the Romanian CIUS-RO rules (schematron 1.0.9 of ANAF, also transposed to CII), the Slovak requirements of the eFaktúra (transposition 1.13 of the Finančná správa), the Croatian CIUS-HR rules and those of its extension (schematron of the Porezna uprava of 13 March 2026), the Serbian CIUS-RS rules and those of its extension (specification of the Ministry of Finance of 22 August 2024), the rules of the two CIUS of the Irish local government (versions 1.5 and 1.3 of the LGMA, with and without purchase order), the Albanian requirements of the e-invoice (instruction no. 20 of 2020 and specifications of the DPT), the Danish OIOUBL 2.1 rules (schematron 1.17.2 of Erhvervsstyrelsen), the Turkish UBL-TR rules (schematron of the GİB, history ending on 1 July 2026) and the checks of the seal of a UBL-TR invoice, the BR-FR-CDV rules of the French statuses of the life cycle (France_RFE 1.4.0.04), the content rules of the brochure FA(3) of the Polish KSeF (September 2025), the Chorus Pro checks, the FACe checks of the Facturae signature, the schemas of the French e-reporting reports and the 150 rules of the PPF on their content (flux 10 and schematron Flux10 of France_RFE 1.4.0.04), 72 checks of the PDF container and 14 checks of its signatures.
The rule counts and the official artefacts behind each set are on [Coverage and accuracy](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy).

## How accurate is it?

Every pull request runs the reference validators on the official test corpora and compares the results invoice by invoice:

- KoSIT validator (XRechnung): the same errors on all 128 invoices.
- Mustang: the same errors on 239 of 282 invoices.
  Each of the 43 differences comes from the references themselves and is explained in [known.txt](conformance/parity/known.txt).
- Dutch NPa validators (NLCIUS): the same rules on 283 of 290 files, with the 7 differences justified.
- FNFE-MPE XSLT (EXTENDED-CTC-FR, CII and UBL), run by Saxon: the same rules, at the same levels, on 226 of 227 files (the 10 official examples, the 4 test invoices and 213 variants), with the 1 difference justified.
- FNFE-MPE XSLT of the statuses of the life cycle (BR-FR-CDV), run by Saxon: the same rules, at the same levels, on all 2,149 CDAR statuses (the 59 official examples and 2,090 variants).
- eSPap schematron (CIUS-PT), compiled by SchXslt and run by Saxon: the same rules, at the same levels and on the same elements, on the 15 official examples, the 3 test invoices and the 5,462 of their 5,765 variants that Saxon completes.
  On the other 303, Saxon stops on an XPath type error in the test of an assertion, which the package holds failed: it raises that assertion every time.
- ANAF schematron (CIUS-RO, the pattern of its Romanian rules), compiled by SchXslt and run by Saxon: the same rules, at the same levels and on the same elements, on the 13 official UBL examples, the 2 UBL test invoices and the 2,703 of their 2,892 variants that Saxon completes.
  On the other 189, Saxon stops on an XPath type error: in the test of a Romanian rule, which the package holds failed and raises every time, or in that of BR-27, a rule of EN 16931 left out of the comparison.
- Porezna uprava schematron (CIUS-HR and its extension), compiled by SchXslt and run by Saxon: the same rules, at the same levels and on the same elements, on the 20 official examples, the 3 test invoices and the 5,128 of their 5,662 variants that Saxon completes.
  On the other 534, Saxon stops on an XPath type error in the test of an assertion, which the package holds failed: it raises that assertion every time.
- OIOUBL schematron of Erhvervsstyrelsen (release 1.17.2, its XSLT run by Saxon): the same rules on the 5 official examples of invoices and credit notes, the 6 test documents and the 21,911 of their 24,690 variants that Saxon completes.
  On the other 2,779, Saxon stops on a dynamic error, and they are not compared.
  Saxon does not run on each pull request for OIOUBL yet: `go test` replays one variant for each of the 453 rules they raise ([cases_gen_test.go](internal/rules/dk/cases_gen_test.go)).
- veraPDF corpus, PDF/A-2b and PDF/A-3b: `Check` reports 609 of the 614 invalid test files under a rule of the right clause, and no PDF/A error on the 384 valid ones.
  The 5 files it misses are listed with their reason in [check_pdfa_corpus_test.go](check_pdfa_corpus_test.go).
- OpenSSL, xmlsec1 and EU DSS on FatturaPA signatures, both ways: each verifies the CAdES and XAdES files the package signs (DSS finds them CAdES and XAdES Baseline B), and the package verifies the 13 files they sign.
- pdfsig and EU DSS on PAdES signatures, both ways: pdfsig verifies the signed hybrid invoices, DSS finds them PAdES-BASELINE-B, -T and -LTA as written (TOTAL_PASSED for B-LTA, which carries its revocation data), and the package verifies the PDF that DSS signs. veraPDF passes the signed PDF/A-3 invoices.
- xmlsec1 and EU DSS on Facturae signatures, both ways: each verifies the files `facturae.Sign` writes (DSS finds them XAdES Baseline B under the policy of Facturae v3.1, with the role of the signer and `ds:KeyInfo` signed), and the package verifies the 6 files they sign.
- xmlsec1 and EU DSS on the seal of UBL-TR invoices, both ways: each verifies the invoices `ubltr.Sign` seals (DSS finds them XAdES Baseline B), and the package verifies the 7 invoices they seal in the first UBL extension.
  The UBL-TR schematron of the GİB admits one transform per reference and requires `xades:SigningCertificate`: it refuses the seals that follow the enveloped-signature transform with a canonicalization, as DSS does by default, or that DSS writes in EN 319 132-1 (`SigningCertificateV2`), which `ubltr.VerifySignature` accepts.
  DSS cannot give the signature the Id that `cac:Signature` refers to, which `VerifySignature` reports as a warning (TR-SIG-04).
- veraPDF on the files `ConvertPDFA` writes: of the 998 test files of the same corpus, 836 are converted and 835 of them pass; the other one is a known failure (a value type of an XMP extension schema), listed in [convert_corpus_test.go](convert_corpus_test.go).
  The non-conforming PDFs the tests generate all pass once converted.

A new difference fails the build.
The method is described on [Coverage and accuracy](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy#measured-accuracy).

## Performance

Measured on an Apple M4 Pro with Go 1.27.4 (commit `ace0e38`, December 6, 2026), with `go test -bench -benchmem` on the files of `testdata`:

| Operation | Time | Allocated per call |
|---|---|---|
| Extract the XML from a 149 KB PDF (`Extract`) | 23 µs | 36 KB in 187 allocations |
| Read a 13 KB invoice (`cii.Parse`) | 15 µs | 29 KB in 104 allocations |
| Fully validate a 13 KB invoice (`validate.XML`) | 24 µs | 23 KB in 75 allocations |
| Write a 13 KB invoice (`cii.Marshal`) | 2.9 µs | 8 KB in 1 allocation |
| Embed the XML in a 136 KB PDF (`Embed`) | 90 µs | 219 KB in 328 allocations |
| Check a 149 KB hybrid PDF (`Check`) | 564 µs | 154 KB in 818 allocations |

`Check` applies the PDF/A requirements in depth: it reads every object of the PDF, its content streams and its font programs included, to catch what veraPDF would reject; v0.1.0 checked the same PDF in 74 µs without them.
Most of the time goes to decompressing its three font programs.
From the second PDF with the same fonts, a [`Checker`](#check-many-invoices-on-a-server) brings the full check down to about 310 µs.
When the PDF/A conformance is checked elsewhere, or only the invoice and its attachment matter, `validate.Options{PDFA: validate.PDFABasic}` (`-pdfa basic` on the command line) skips the checks that read the pages, the fonts and the file structure (PDF-41 to PDF-69, PDF-71, PDF-72): the same check then takes about 80 µs and allocates 87 KB.

The figures come from the benchmarks of the package, which need nothing but the repository: `BenchmarkExtract`, `BenchmarkEmbed` and `BenchmarkCheck` at the root, `BenchmarkParse` and `BenchmarkMarshal` in `cii`, `BenchmarkXMLCII` in `validate`.
Run them with:

```bash
go test -run '^$' -bench . -benchmem . ./cii ./validate
```

Importing the package allocates about 180 KB at startup, standard library included, instead of 2.9 MB before: the tables of the schemas, the rule sets and their regular expressions are built at their first use, which adds about 0.2 ms to the first invoice of each format.
The tests fail when an import goes beyond its budget (`internal/initcost`), or when `Extract`, `Check`, `cii.Parse` or `validate.XML` goes beyond its budget of allocations (`TestAllocs`).
The `zerechnung` command is built with a CPU profile ([PGO](CONTRIBUTING.md#profil-pgo-de-la-commande)), which makes it 1 to 3 % faster.

A large PDF need not be copied to the heap: the package never writes to its input, and the streams it reads point into it, so the input can be a file mapped in memory with `syscall.Mmap` on Unix systems ([`Example_mmap`](example_mmap_test.go)).

The comparison with the other libraries, the 14 other Go packages and those of TypeScript, Python, Rust, Java, C#, C, C++ and PHP, has its own repository, [ritoon/invoice-bench](https://github.com/ritoon/invoice-bench), and its own site, [ritoon.github.io/invoice-bench](https://ritoon.github.io/invoice-bench/): response time, CPU and memory, allocations, accuracy on the ZUGFeRD corpus, the standards each library enforces and a confidence score per country.
Its method is in [PROTOCOL.md](https://github.com/ritoon/invoice-bench/blob/main/PROTOCOL.md), its results in [`results/`](https://github.com/ritoon/invoice-bench/tree/main/results) and, for the Go packages, [`go/results/`](https://github.com/ritoon/invoice-bench/tree/main/go/results).

## Limitations

- Albanian electronic invoices (law 87/2019) are EN 16931 invoices, in UBL 2.1 or CII D16B, which the rules of EN 16931 check.
  The DPT publishes no schematron: the Albania rule set (`AL-01` to `AL-11`), which applies when BT-24 gives the Albanian specification (`urn:cen.eu:en16931:2017#compliant#urn:akshi.al:2019:1.0`) and with `Auto` for a seller in Albania, checks what instruction no. 20 of 1 June 2020 and the specifications of the General Directorate of Taxes require beyond EN 16931, with identifiers of its own: the business process (BT-23; one of P1 to P12, a warning), the invoice number of the fiscalisation (its ordinal number and the year of issue), the identifiers and electronic addresses of the seller and of the buyer (BT-29, BT-34, BT-46, BT-49; BT-46 is an error only when the invoice gives the buyer's VAT or legal identifier, a warning otherwise), the payment instructions, the invoice notes that carry the fiscalisation data, the text "Vetëfaturim" of a self-billed invoice and the format of an Albanian VAT identifier (AL followed by the NUIS).
  The content of the notes (time of issue, operator and business unit codes, NIVF and NSLF) is not checked, as the base specification gives them as free notes, with examples only; neither is the format of BT-29, BT-46 and of the electronic addresses, which its examples, taken from the Croatian specification, give as Croatian tax numbers, nor the texts of article 4(2) of the instruction that depend on the regime of the supply.
  Since the redesign of tatime.gov.al in October 2026, the specifications of the e-invoice answer 404: the rules follow the base specification of 29 June 2020 and version 3 of the technical specification of the e-invoice service, read from a public copy, and not version 4, which the DPT lists but does not serve.
  A CII invoice that gives the Albanian specification gets `FX-PROFILE-02` from the Factur-X rules, whose profiles do not include it: validate it with `Rules: validate.Schema | validate.EN16931`.
  The fiscalisation of the invoice, its signature and its exchange through the central invoice platform (CIS) of the DPT are out of scope.
- `Check` reports most PDF/A problems, those of the text and its fonts included, but it does not replace a full validator such as veraPDF: it does not read Type 1 font programs (CFF, TrueType and OpenType ones are read) or the value types of XMP extension schemas, and it applies only part of the PDF/A-4 requirements.
- CIUS-HR invoices are checked against the 62 rules of the schematron of the Croatian tax administration (Porezna uprava, version of 13 March 2026, for the specification 1.8 of the CIUS-HR and its extension EXT-HR), on top of EN 16931: the issue time and the operator required by the law on fiscalisation, the business process (P1 to P12, or P99: and a label), the code of the Croatian classification of products KPD, the Croatian VAT categories of table HR-TB-2 and the Croatian VAT breakdown of the extension HRFISK20Data, the OIB of the operator and of the parties in Croatia.
  The Schema rule set checks the extension against its schema, from the package "UBL2.1 eRačun" of the tax administration.
  The elements that the CIUS-HR adds to the syntax binding raise the warnings UBL-CR of EN 16931.
  The CIUS-HR has no CII binding, so a CII invoice that declares it gets `HR-SYNTAX-01`.
  The OIB of an electronic address of scheme 9934 is only a warning (`HR-OIB-01`), as the official examples carry invented ones.
  `ubl.Parse` and `ubl.Marshal` read and write the Croatian data in the national blocks of the model (`invoice.Croatia`); strict mode reports them when the invoice is written under another specification identifier, or in CII.
  The fiscalisation and the reports to the tax administration (eIzvještavanje), the access points (AMS, MPS), the signature, MIKROeRAČUN and the invoices to consumers are out of scope.
- CIUS-PT invoices are checked against the schematron 2.1.1 of eSPap, which replaces the CEN artefacts for them, as on the validator of the Portuguese public administration; the CIUS-PT has no CII binding, so a CII invoice that declares it gets `PT-SYNTAX-01`.
  The check digit of a Portuguese VAT identifier (NIF) is only a warning (`PT-NIF-02`), as the official examples carry invented NIFs.
  The CIUS-PT does not put the ATCUD, the QR code or the certificate of the invoicing software in the XML: only the format of the structured notes that carry the number and hash of a certified program is checked.
  SAF-T (PT), the e-fatura communication and the transmission are out of scope.
- CIUS-RO invoices are checked against the 121 Romanian rules of the schematron 1.0.9 of ANAF, on top of EN 16931, as RO e-Factura does.
  The schematron binds them to UBL only: the package transposes them to CII, which the Romanian order admits, under the same identifiers.
  The schematron is applied as published, with its slips: seven assertions can never fail (listed in [rule-coverage.txt](testdata/rule-coverage.txt)), and the rules on the tax representative, the delivery address and the document level allowances and charges do not apply to a credit note, as their context names a root that does not exist.
  The check digit of a Romanian tax identifier (CUI/CIF) in BT-31, BT-32, BT-48 and BT-63 is only a warning (`RO-CIF-01`, `RO-CIF-02`), as the official examples carry invented ones.
  The SPV of ANAF (upload, signature of the ministry, conversion to PDF), RO e-Transport and SAF-T (D406) are out of scope.
- CIUS-RS invoices are checked against 38 rules (`RS-01` to `RS-38`) written from the documents of the Serbian Ministry of Finance for the SEF (Sistem e-Faktura), on top of EN 16931: the specification of the Serbian CIUS and of its extension of 22 August 2024, the lists of VAT categories and of exemption codes (PDV-RS-*) of 2022 and 2024, and the checks that version 3.14 of the SEF added (API documentation of 31 July 2026).
  The ministry publishes neither a schematron, nor a validator, nor rule identifiers, nor the XSD of its extension: the identifiers are the package's, there is no comparison with a reference validator, and the 17 official examples of the SEF are checked by the tests.
  The seller VAT status (`RS-20`) and the buyer post code (`RS-27`), which the official examples leave out, are warnings.
  The check digits of the PIB and of the JMBG are not checked, as no published document gives their algorithm, nor is what the SEF checks against its registers (accounts of the parties, JBKJS of the users of public funds, invoices issued through the SEF).
  Some requirements of the CIUS-RS contradict EN 16931, and the EN 16931 rule set reports them as the CEN artefacts do: the Serbian VAT categories R, OE, SS and N and the rates of category AE (`BR-CL-17`, `BR-CL-18`), the exemption codes PDV-RS-* (`BR-CL-22`), the VAT breakdown in RSD of an invoice in another currency (`BR-S-08` and the like), the VAT identifiers on an invoice of category O (`BR-O-02` and the like).
  `ubl.Parse` keeps the extension of the CIUS-RS (`sbt:SrbDtExt`: advance payments and reduced totals) and the seller VAT status as extensions of the model; `ubl.Marshal` does not write them, and its strict mode reports them, so that an invoice written in another currency than RSD lacks its VAT breakdown in RSD (`RS-34`).
  The transmission to the SEF, the pre-filled VAT return and the electronic delivery notes are out of scope.
- e-arve is validated against the XSD schema 1.2.EN of ITL, which accepts version 1.2 (the content of the extension records, where the EN 16931 data goes, excepted), and for the values that `earve.Parse` cannot read (`EA-01`); the EN 16931 rules apply once the invoice is converted to UBL or CII, following the syntax binding of ITL (August 2018), whose open points the `earve` package documents.
  A file of version 1.2 has no payment means code (BT-81), which the EN 16931 rules then report.
  The official examples of ITL are not copied into the repository, as ITL states no licence for them: the tests read them from `conformance/fetch.sh`.
  The bank files of e-arve, the operators and the XBRL GL VAT declaration planned for 2027 are out of scope.
- e-Faktura, the central platform of the Public Revenue Office (UJP) of North Macedonia, is not supported.
  Its invoice is neither UBL nor a syntax of EN 16931: according to the API specification on the wiki of the project (efakturawiki.ujp.gov.mk), it is a JSON document of the UJP, a header and a content with the codes of its code lists (document types, tax indicators, payment types), signed as a JWS with the qualified certificate of the issuer and sent to the API of the platform, which checks it against the registers, the code lists and its formulas for the totals, and returns its identifier (EUID), the time of receipt and a link to print on the invoice as a QR code.
  The platform has been in test since 5 January 2026, and its test invoices have no legal or tax value (UJP, 5 January 2026); the second test phase changed the structure of the API calls and of the JSON (UJP, 4 June 2026).
  The wiki and the test platform did not answer the requests made for this package on 5 December 2026, so neither `go generate` nor `conformance/fetch.sh` could download and pin the specification.
  The law that would make e-Faktura mandatory was published as a draft on the national electronic register of regulations (ENER) in August 2026, and had not been adopted on 5 December 2026: voluntary use from 1 October 2026, then mandatory from 1 April 2027 for VAT taxpayers, from 1 July 2027 for the other businesses, from 1 October 2027 for budget users, public institutions and the National Bank, and from 1 January 2028 for everyone else.
  Reading, writing and validating its documents wait for that law and a stable specification; the transmission to the platform is out of scope, as are its other services (acceptance or rejection by the buyer, cancellation, download).
- e-SLOG 2.0 (Slovenia) is validated against the schema eSLOG20_INVOIC_v200.xsd of GZS (the XML signature excepted, which is kept but not verified), and for the values that `eslog.Parse` cannot read (`ESLOG-01`); the warning `ESLOG-02` recalls that e-SLOG is not a syntax of the EN 16931 artefacts, and neither its code lists nor its business rules are checked.
  The EN 16931 rules apply once the invoice is converted to UBL or CII, following annex A of the documentation of August 2020; the national extensions (receiving account, tax number of the buyer, fiscal verification data, payment method and purpose, line amounts with VAT, reverse charge of article 76a of ZDDV-1) go to `invoice.Slovenia`, and the `eslog` package documents the choices that annex A leaves open.
  A business process (BT-23) longer than the 17 characters of e-SLOG, such as that of Peppol BIS, is not written.
  GZS does not allow the modification of its schemas: neither the schema nor the official examples are copied into the repository, the tests read them from `conformance/fetch.sh`.
  The law on the exchange of electronic invoices (ZIERDED) makes e-invoicing between Slovenian businesses mandatory from 1 January 2028, in e-SLOG, in a syntax of EN 16931 on the list of the European Commission or, by prior agreement, in another international standard (article 5).
  Its implementing regulation, due by 6 December 2026, was presented as a draft to the national e-invoice forum on 2 November 2026 and had not been published on that date: PISRS listed no implementing act of ZIERDED.
  The draft sets the providers of e-routes, their protocols and the e-SLOG delivery and content responses, and has ePOS publish by 1 April 2027 a free validator of the schemas and business rules of the standards, with the mapping rules between them (slides of the 15th forum, ePOS).
  Public buyers keep receiving e-SLOG or EN 16931 invoices through UJP or Peppol, under the regulation of the minister of finance published on 23 November 2026, in force from 8 December 2026, which replaces that of 2019 (Uradni list RS 2010/2026, articles 3 and 6).
  Those responses, the other e-SLOG messages and the transmission through UJP, the providers or Peppol are out of scope.
- ebInterface is validated against the XSD schema of its version (the XML signature of version 4.3 and the content of the extensions excepted), and for the values that `ebinterface.Parse` cannot read (`EB-01`); the EN 16931 rules apply once the invoice is converted to UBL or CII, following the mapping of AUSTRIAPRO.
  The taxes other than VAT (`OtherTax`) are part of the total of ebInterface and not of EN 16931, so an invoice that has some breaks the EN 16931 rules on the totals once converted. ebInterface 7.0 is not supported: a document of its namespace is not recognized.
  [Issue #125](https://github.com/ritoon/zerechnung/issues/125) tracks it as in preparation and aligned with EN 16931-1:2026, citing the [e-Rechnung format page](https://www.erechnung.gv.at/erb/de_AT/tec_formats_ebinterface) and the [WKO minutes of 2 September 2026](https://www.wko.at/oe/netzwerke/protokoll-ak-e-billing-20260902.pdf); this is the status recorded in the issue, not a fresh verification of those sources.
  Reassessing support requires a published, versioned specification and XSD, the mapping to EN 16931-1:2026, and usable examples with their licensing status established.
  Any future implementation must pin and verify those artefacts and add the corresponding validation and tests before claiming support; no release date or automatic monitoring is promised.
  The official examples of AUSTRIAPRO are not copied into the repository, which states no licence for them: the tests read them from `conformance/fetch.sh`.
  The transmission to e-Rechnung.gv.at (USP, web service) is out of scope.
- Encrypted PDFs are detected, not decrypted.
- Facturae is validated against the XSD schema of its version (the content of the XML signature and of the extensions excepted): no official mapping to EN 16931 is published, so the `facturae` package follows its own, described in its documentation, and the EN 16931 rules apply once the invoice is converted to UBL or CII.
  Spain has published no Schematron nor NIF check for its B2B invoices, only the draft business rules of the UBL of the AEAT (see below), so there is no Spanish rule set: the FACe rule set only checks the signature.
- Facturae signatures are written in the basic format of the signature policy of Facturae v3.1 (XAdES-EPES), without the timestamp and validation data of its second format (XAdES-X-L).
  `VerifySignature` fetches nothing, as for FatturaPA: trust against the roots you pass (neither the Spanish trusted list nor @firma is embedded), revocation against the CRLs and OCSP responses you pass.
  A signature in SHA-1 is refused.
  Rewriting a signed invoice with `Marshal` drops its signature: sign the new document again.
- FatturaPA is validated against its XSD schema 1.2.4 (the content of the XML signature excepted) and against the 40 checks of the SDI on the content that need none of its data (codes 00300 to 00476 of appendix 1 of its technical specifications, under these codes): the tax codes are checked by their format and check character, not looked up in the Anagrafe tributaria, and neither the duplicate invoices (00404) nor the recipient codes (00311, 00312) are checked.
  The date of the invoice is compared with `Options.ReceivedAt`, the current time by default (00403).
  Convert it to UBL to apply the CIUS-IT rules and those of its extensions.
  `Marshal` writes one invoice per file.
  CIUS-IT invoices are checked against the rules of appendix 2 of the Italian technical rules, except BR-IT-DC-291 and BR-IT-DC-480, which depend on facts the invoice does not carry, and against the 45 rules of the Italian extensions of appendix 3 (BR-IT-DE-*, EXT-IT) when the seller is in Italy: on the UBL extensions and elements of the domestic invoice, which only UBL carries (BR-IT-DE-052 also applies to CII).
  `ubl.Parse` and `ubl.Marshal` map them to the FatturaPA data of the model (appendix 4.2) when the specification identifier declares the extension, so FatturaPA converted to UBL and back keeps what they carry; the rest, such as the bank details of FatturaPA or the CIG and CUP codes that BT-17 and BT-11 cannot hold, is reported by strict mode.
  CII carries none of it.
- FatturaPA signatures are written in Baseline B, without timestamps (B-T and above).
  `VerifySignature` fetches nothing: it checks trust against the roots you pass (the list of qualified authorities the SDI accepts is not embedded) and revocation against the CRLs and OCSP responses you pass.
- Finvoice is validated against the XSD schema of its version, 3.0 or 2.01, of Finanssiala (the content of `ExternalSpecificationDetails` excepted), and for the values that `finvoice.Parse` cannot read (`FV-01`); the EN 16931 rules apply once the invoice is converted to UBL or CII, following the column EN16931 of the Finvoice 3.0 data list (17 December 2020), with the choices the documentation of the `finvoice` package lists.
  Finvoice 2.01 is read, not written: `finvoice.Marshal` writes version 3.0, in ISO-8859-15.
  The summary rows made of `SubInvoiceRow`, the rows of consumer invoices that give only amounts with VAT, the sector codes of `DefinitionDetails` and the links without document reference break the EN 16931 rules once converted, as the source lacks what EN 16931 requires.
  Finvoice 1.3 and 2.0, the SOAP and ebXML envelopes of the transmission and the XSL rendering are not supported.
  The official examples, of Finanssiala (2.01) and of Energiateollisuus (3.0), are not copied into the repository: the tests read them from `FX_FINVOICE`.
- French e-reporting reports (flux 10) are checked against the schemas of France_RFE 1.4.0.04, for the values that `ereporting.Parse` cannot read (`ER-01`): a date that is not AAAAMMJJ, a time of transmission that is not AAAAMMJJHHMMSS, and against the 150 assertions of its schematron Flux10, the rules of the PPF drawn from annex 7 v1.8 of the specifications of the DGFiP (identifiers, dates, code lists, totals), applied as published.
  Its assertions have no identifier: a rule is named after its pattern, with a suffix `-2`, `-3`… for the second and following assertions of a pattern (`F10-TRANSMISSION-G1.104-2`), and its message keeps the code of annex 7 (`[G1.104]`).
  The checks that need the directories of the PPF (existence of a SIREN, of a country or currency code) are out of reach, and the BR-FR-MAP rules, which map an invoice to the data it reports, are not published as an artefact.
  The package does not build the report from invoices, nor send it: the transmission to the PPF is the platform's job.
- Greek invoices between businesses, to businesses outside the EU and to public buyers are electronic, issued by a certified provider or by the timologio application of the AADE: since 2 March 2026 for the businesses whose gross revenue of 2023 exceeds 1 million euros, since 2 November 2026 for the others (decision A.1128/2025, ΦΕΚ Β' 4937/2025, amended by A.1044/2026 and A.1197/2026).
  Their format is the one that article 14 of law 4308/2014 leaves to a decision of the minister, decision A.1017/2020 (ΦΕΚ Β' 457/2020): EN 16931 and the business rules of the Peppol CIUS, with the invoice number (BT-1) in six segments (TIN of the issuer, date, branch, document type of myDATA, series, number).
  The Peppol rules check such an invoice when it declares Peppol BIS Billing 3.0 in BT-24, with their Greek rules for a Greek seller, in UBL only: the invoice number, the names of the parties, the VAT identifiers EL and the check digit of the TIN, one MARK number and at most one invoice URL (`GR-R-001-1` to `GR-R-010`, `GR-S-008-1`, `GR-S-011`).
  They also ask for the TIN as electronic address (scheme 9933, `GR-R-009`, `GR-R-010`), which A.1017/2020 does not.
  `ubl.Parse` and `ubl.Marshal` read and write the MARK number and the invoice URL as supporting documents (BG-24, descriptions `##M.AR.K##` and `##INVOICE|URL##`).
  A.1017/2020 sets no specification identifier: an invoice that declares only EN 16931 gets the rules of EN 16931 alone.
  Not checked: the fields that A.1017/2020 marks with an asterisk, which it does not define, and the data that decision A.1112/2025 (ΦΕΚ Β' 4206/2025) adds to the invoices of the certified providers: the name and website of the provider, the issue time, the identifier (UID), the authentication string and the QR code.
  The UID and the authentication string are SHA-1 hashes that myDATA fills in and returns to the provider: the decision and the technical specifications of myDATA (version 2.0.2) list their fields, but set neither the separator nor the format of the amounts nor the case of the hash, and no published mapping places these data in UBL.
  The decision builds the QR code from the answer of myDATA; the specifications 2.0.2 build it from the URL through which the buyer gets the invoice from the provider (`downloadingInvoiceUrl`), as PDF, as detailed XML of myDATA or in EN 16931.
  The XML of myDATA is the fiscal summary that the provider transmits to the AADE, and in its detailed form one of the formats in which the buyer can get the invoice: it is neither read nor written.
  The schema of the summary (InvoicesDoc) is served by aade.gr, which refuses automated downloads, and identical copies of it are published in public repositories, but the terms of use of the AADE allow only faithful copies citing the AADE and forbid any modification or sale, which leaves open whether tables generated from it can enter this package.
  The transmission to myDATA and between providers is out of scope.
- Invoices to Irish public bodies are Peppol BIS Billing 3.0 invoices, which the Peppol rules check.
  The LGMA rule set (`BR-IE-*`), which only applies on request, adds the CIUS of the Irish local government for purchase order based invoices (version 1.5 of 2019-08, by the Local Government Management Agency, offline since and archived by the Internet Archive): the purchase order number, the address line 1, post code and city of the seller and of an Irish buyer, a credit note of type 381 only (errors), and its recommendations against BT-6, BT-7, BT-8, BT-26, BT-32, the country subdivisions, the allowance and charge reason codes, BT-111 and BT-121 (warnings).
  `BR-IE-1` is not checked: the invoice does not tell whether the supplier must give its CRO number, and the scheme 0190 that the CIUS gives for it is the Dutch OIN.
  The LGMANonPO rule set (`BR-IE-*`, source `BR-IE NON PO`), which only applies on request too, adds instead the CIUS for invoices without purchase order (utility and telephone bills, version 1.3 of 2019-08): the purchase order number or, for a utility company, the MPRN of the meter (BT-18), the address line 1, post code and city of an Irish seller, of an Irish buyer and of an Irish tax representative, the invoice type codes 380, 384, 389 and 381, the UBL syntax of a credit note, the reference of a corrected invoice and the payment means type codes (errors), and its recommendations against BT-6, BT-7, BT-8, BT-21, BT-26, BT-32, the country subdivisions and BT-121 (warnings).
  The two CIUS share their rule identifiers, not always their meaning.
  Its rules that ask for Dutch identifiers (`BR-IE-1`, `BR-IE-10`) or contradict the CIUS itself or Peppol BIS (`BR-IE-11`, the payment instructions it lists as not used; `BR-IE-23`, against BT-23, which Peppol BIS requires) are not checked, nor the other elements it lists as mandatory without a rule (the image of the invoice, the invoicing period).
  Neither are the CIUS of the NSSO (central government), which is not published, nor the ETB site codes (BT-19) and the other requirements per shared service of the Irish eInvoice Guideline for Shared Services (NSAI, 2022), which is a summary without rule identifiers.
  Revenue has not published the technical specifications nor the validation rules of the electronic invoice between businesses, mandatory from 1 November 2028: they are not implemented, and the real-time reporting to Revenue is out of scope.
  The Finance Bill (No. 2) 2026 asks for an invoice that complies with EN 16931-1 and shows the business identifier of the customer, its VAT number or a number that Revenue issues to it (Revenue, *Implementation of eInvoicing in Ireland, 2026 Update*, 21 October 2026).
  The draft regulations that Revenue published with it require a valid Peppol format sent over the Peppol network, unless the issuer and the recipient have agreed beforehand on another format or network (draft regulation 21A).
  Neither text says which business term carries the business identifier: a Peppol BIS Billing 3.0 invoice gets the Peppol rules, not the rules that Revenue keeps for its technical specifications.
- ISDOC 6 (Czech Republic) is validated against the schema isdoc-invoice-6.0.2.xsd of the Ministry of the Interior, with its identity constraints (the XML signature and the extensions of the user excepted, which are kept but not checked), and for the values that `isdoc.Parse` cannot read (`ISDOC-01`); the warning `ISDOC-02` recalls that ISDOC is not a syntax of EN 16931, and neither the schematron of ISDOC (isdoc-6.0.2.sch) nor its code lists are checked.
  The EN 16931 rules apply once the invoice is converted to UBL or CII; the Czech data (type of document, UUID, amounts in the local currency, deposits, store batches, bank code and symbols of the payments, digests of the attachments) go to `invoice.Czechia`, and the `isdoc` package documents the mapping and the values it derives.
  `isdoc.ParseArchive` and `isdoc.MarshalArchive` read and write the package `.isdocx`, a ZIP archive of the invoice, its manifest and the attachments it lists, whose digests are checked on reading.
  ISDOC is the most widespread format between Czech businesses, without obligation: there is no plan to make e-invoicing between businesses mandatory, and public buyers receive EN 16931 invoices (act 134/2016 Sb.).
  The schemas of ISDOC 6.0.2 (23 March 2022) are compiled into the package under their notice, which allows their use, modification and distribution provided the notice appears in all copies; the official examples come from the repositories of ISDOC under the Apache 2.0 licence.
  The invoice embedded in a PDF (ISDOC.PDF), the verification and the creation of the signature, the other documents of ISDOC (CommonDocument), ISDOC 5 and before, the records of sales of EET 2.0 (from 1 January 2027) and the transmission of the invoices are out of scope.
- Moldovan e-Factura is not supported.
  Invoices go through SIA e-Factura, the platform of the State Tax Service (SFS): mandatory for supplies under public procurement contracts since 1 January 2021, for the taxpayers on a list of the SFS and for some sectors, such as fuels (Fiscal Code, article 117, paragraphs 1¹ to 1⁵), voluntary for the others.
  Its invoice is a national XML (`Documents`, `Document`, `SupplierInfo`…), not a syntax of EN 16931: the semi-automated integration guide of the SFS (September 2025) describes the SOAP API of the platform and gives an example, but the XSD schema is only published in the help section of efactura.sfs.md, open to signed-in users, so neither `go generate` nor `conformance/fetch.sh` can fetch it, and sfs.md, legis.md (which holds order 317/2020 of the SFS on the platform) and monitorul.fisc.md refuse automated access.
  The signature, applied in the platform (mobile signature, MoldSign card) or sent with the XML through the API, is described in no public document.
  A draft law of the Ministry of Finance on e-invoicing in public procurement (17 February 2026) would have public buyers receive invoices that follow EN 16931, in UBL or CII, through SIA e-Factura, from the accession of Moldova to the EU: the EN 16931 rules already check these.
  The transmission to SIA e-Factura is out of scope.
- Montenegro has no structured electronic invoice yet: no law on it is adopted or published (state on 5 December 2026), and the amendments to the VAT law of February 2026 (Službeni list Crne Gore 12/2026) bring none.
  What applies is the fiscalisation of every invoice (law on fiscalisation, Službeni list Crne Gore 46/2019 and 73/2019), since 1 January 2021 and in real time since 1 June 2021: the issuer sends each invoice to the tax administration, and the invoice is valid only with the unique code that the administration returns.
  The package neither reads nor writes the fiscalisation messages.
  On 27 October 2023, Serbia granted Montenegro a free licence of its e-invoicing platform, the SEF, for three years, and no renewal of it has been announced.
  The programme of public finance management reform 2027–2031, which the government adopted on 24 September 2026, plans in its draft an e-invoicing system of the tax administration in operation by the end of 2028.
  No text sets a format: if Montenegro takes over the SEF, the format would be close to the Serbian CIUS, a hypothesis until a text says so.
- OIOUBL 2.1 invoices and credit notes (Denmark, NemHandel) are checked against the UBL 2.1 schema and the 603 rules of the OIOUBL schematron 1.17.2 of Erhvervsstyrelsen (1 May 2026), whatever the options: a UBL 2.1 Invoice or CreditNote is OIOUBL when its `cbc:CustomizationID` starts with `OIOUBL-`.
  OIOUBL 2.1 is a customization of UBL 2.1, not of UBL 2.0, which predates EN 16931 and is not a CIUS of it: its `cbc:TaxExclusiveAmount` holds the VAT amount and its VAT categories are Danish, so the rules of EN 16931 and the national rule sets do not apply.
  The schematron is applied as published, with its slips: the abstract rule `CardAccountCheck` that the payment means extend is not defined, and the rule that the schematron of the invoice declares outside any pattern is never applied, as by the official stylesheet.
  `ubl.Parse`, and through it `validate.Parse` and `zerechnung json`, read an OIOUBL document with the meaning that the guidelines of Erhvervsstyrelsen give its elements: `cbc:TaxExclusiveAmount`, the total of the taxes (guideline OIOUBL Totaler, section 3.9), is the VAT amount (BT-110) plus the other taxes, and the amount without VAT (BT-109), which OIOUBL does not give, is the sum of the line net amounts minus the allowances plus the charges; the VAT categories StandardRated, ZeroRated and ReverseCharge are read as S, Z and AE of UNTDID 5305, and B, M, L, K, O and G, which version 1.4 of the code list takes from it, as themselves; the VAT of a line gives its category and rate (BT-151, BT-152); a credit note is of type 381; the card type and the payment identification of an inpayment form (FIK, 93) or of a giro payment (50) are the remittance information (BT-83), written `71#000000002026418` as the Danish rules of Peppol BIS Billing 3.0 require it.
  What EN 16931 has no term for goes to the national blocks of the model (`invoice.Denmark`): the taxes other than VAT (excise duties), the tax totals of the lines and the payment channel; strict mode reports them when the invoice is written in UBL or CII.
  A VAT category without UNTDID 5305 code is read as written.
  The identifier schemes of OIOUBL (DK:CVR, DK:SE, GLN, GTIN…) are read as written, not translated to the schemes of ISO 6523 that EN 16931 expects, and the exchange rates, the address format, the UUID and the other elements without EN 16931 term are kept as extensions (`Invoice.Unmodeled`).
  `ubl.Marshal` does not write OIOUBL: it refuses an OIOUBL customization identifier, and writes an invoice read from OIOUBL in the EN 16931 binding, which NemHandel accepts as Peppol BIS Billing 3.0.
  OIOUBL requires what the model does not hold, such as the taxes of each line, its code lists and the address format.
  The other documents of OIOUBL (order, reminder, statement, application response…), the transport on NemHandel (eDelivery, NemHandel Registry) and Nemhandel Faktura (4), the Danish CIUS of EN 16931 announced for NemHandel, whose specification is not published yet, are out of scope.
- Only EN 16931-1:2017 is supported.
  An invoice whose specification identifier (BT-24) names EN 16931-1:2026, such as `urn:cen.eu:en16931:2026`, gets the error `EN16931-EDITION-01` and no other rule, since the 2026 validation artefacts are not published yet.
  Force a profile (`Options.Profile`, `-profile`) to apply the 2017 rules anyway.
  `Create` and `embed` do not write this edition; `ubl.Marshal` writes its identifier only for the invoices of the public solution of the AEAT, with the EN 16931 terms in the binding of the 2017 edition.
- PAdES signatures are qualified only if your certificate and signing device are: the package reads what the certificate declares (QCStatements), and checks trust against the roots you pass, as no EU trusted list is embedded.
  Nothing is fetched: time-stamp tokens come from your `Timestamper`, revocation data from you.
  Signature fields are invisible, without an appearance.
  `VerifySignatures` classifies the changes after a signature by the objects they touch, without rendering the pages.
  Encrypted PDFs are refused, and veraPDF checks the signed PDF/A-3 files only, not PDF/A-4.
- PDF/A conversion is partial.
  `ConvertPDFA` does not embed fonts, convert CMYK colours, create annotation appearances or write PDF/A-4: such PDFs are refused, with the reasons.
  Without conversion, your PDF must already meet PDF/A-2, PDF/A-3 or PDF/A-4.
- PDF/A levels A and U are not checked.
  Factur-X and ZUGFeRD only need level B (basic), which is what `ConvertPDFA` writes; a PDF that declares level A or U is checked as level B, without its logical structure (tags) or the Unicode mapping of its text.
- Peppol BIS invoices are checked against release 3.1.0 of Billing and of Self-Billing, published on 23 November 2026 and mandatory from 22 February 2027: the package applies it from this version on, before that date, and no longer applies releases 3.0.22 and 3.0.2.
  What passed 3.0.22 and fails 3.1.0 becomes an error: an element present without one of its mandatory children, or with two (the 120 cardinality rules `PEPPOL-EN16931-R141` to `R276`, UBL only), a GLN that is not 13 digits (`PEPPOL-COMMON-R040`), a Belgian enterprise number that does not start with 0 or 1 (`R043`), a malformed Dutch identifier (`R054` to `R057`, warnings before), an external attachment of a German invoice without an absolute URL (`DE-R-T02`), a Danish classification version (`DK-R-003`, also in CII) and, for a Danish buyer, a legal identifier without scheme 0184 (`DK-R-017`, now in CII).
  Release 3.1.0 also adds warnings on Belgian and Luxembourgish VAT identifiers (`R062`, `R058`), on the Luxembourgish national identifier (`R059`) and on the domestic Slovak invoice (`SK-R-001` to `SK-R-007`), limits `SE-R-006` to a Swedish buyer and drops `GR-R-001-5`; in CII, the VAT identifier is read under the scheme `VA`, so the Norwegian, Swedish and Italian rules apply to a seller whose VAT identifier has that country.
  Self-billed documents (BT-24 of Self-Billing, process `urn:fdc:peppol.eu:2017:poacc:selfbilling:01:1.0`) get the 185 Peppol rules of Self-Billing in place of those of Billing: type codes 389 and 527 for an invoice, 261 for a credit note, and none of the national rules of Billing, as the specification sets.
  Self-Billing has no CII syntax: a CII invoice that declares it gets the Peppol rules of Billing for CII, whose `PEPPOL-EN16931-R004` refuses its identifier.
  The agreement between the buyer and the seller, which Self-Billing requires, is not something the invoice carries, so it is not checked.
- Slovak eFaktúra invoices are Peppol BIS Billing 3.0 invoices, and Slovakia publishes no schematron: the Slovakia rule set (`SK-01` to `SK-15`) checks what the transposition of Peppol BIS to the Slovak legislation (version 1.13 of the Finančná správa) and its FAQ require beyond Peppol BIS, with identifiers of its own.
  A requirement that holds "if assigned" (IČ DPH, IČO, register entry) is an error only when the invoice tells that it holds (a VAT category that only a VAT payer invoices, reverse charge, the legal form of a company in the seller's name), a warning otherwise.
  Only the format of the DIČ, IČ DPH and IČO is checked: no official check digit is published.
  Self-billed invoices and credit notes (Peppol BIS Self-Billing) of a seller in Slovakia get the Slovak rules too, as the FAQ asks.
  The tax data document (TDD SK) that the access points report, its rules and Peppol transmission are out of scope.
- TEAPPSXML 3.0, the format of the Finnish operator Tieto, is validated against the XSD schema of the invoices of Tieto (version of 26 March 2018, updated 30 September 2019), and for the values that `teappsxml.Parse` cannot read or a document without invoice (`TX-01`); the warning `TX-02` recalls that it is not a syntax of EN 16931.
  The EN 16931 rules apply once the invoice is converted to UBL or CII, following the correlation table of Finvoice 3.0 and TEAPPSXML 3.0 of Tieto (7 June 2021) and its EU Norm column, with the choices the documentation of the `teappsxml` package lists: the data that TEAPPSXML shares with Finvoice go to `invoice.Finland`, the data of the batch (sender, identifier, time) to `invoice.Finland.TEAPPSXML` when the invoice does not give them, and a batch of several invoices is read by `teappsxml.ParseAll` and written by `MarshalAll`.
  TEAPPSXML 2.x, the other messages of TEAPPSXML (orders, despatch advices…), the transport frames of the operators (TRANSPORT_FRAME, kept as an extension) and the SOAP and ebXML envelopes are not supported.
  The amounts with VAT of the lines and of the prices, the attachments and links (BT-124 has no counterpart in the table) and the other data without counterpart in EN 16931 are kept as extensions, which `teappsxml.Marshal` reports as lost with `Strict`.
  The schema bears the copyright of Tieto without a licence: it is not copied into the repository, the tests read it from `FX_TEAPPSXML`, and the test invoices of the package are fictitious.
- The ATCUD and the QR code of Portuguese invoices follow Portaria n.º 195/2020 and version 1.1 (October 2020) of the technical specifications of the AT.
  `atcud.Build` fills a single fiscal space from the VAT breakdown, in the categories of the CIUS-PT: a breakdown of category S counts at the normal rate, so give a reduced or intermediate rate category RED or INT; the stamp duty and the other fiscal spaces are set by hand.
  It refuses an invoice in another currency than the euro, as the QR code holds euros and the invoice carries no exchange rate.
  `Parse` and `Check` check the format of each field and the ATCUD against the document number; they do not compare the totals with the amounts by rate, which the specification does not relate, and refuse the space after the colon that examples 6 and 7 of the specification print.
  The validation code of the series comes from the AT, and the package neither signs the document (Portaria n.º 363/2010) nor places the symbol on it: that is the job of the certified invoicing software.
- The invoice data of Online Számla 3.0 (InvoiceData, Hungary) are validated against the schema 3.0 of the NAV (invoiceData.xsd, invoiceBase.xsd and common.xsd of its repositories, MIT licence), and for the values that `onlineszamla.Parse` cannot read (`OSZ-01`); the warning `OSZ-02` recalls that they are not a syntax of EN 16931.
  They are the data that a Hungarian seller reports, not an invoice: `onlineszamla.Parse` maps them to the EN 16931 fields and keeps the rest (amounts in forints, VAT content, product codes, the reference to the modified invoice) in `invoice.Hungary`, and `Marshal` writes them from an invoice read from UBL or CII, a credit note as a modification with negative amounts; the documentation of the package lists the mapping and what is lost each way.
  The EN 16931 rules apply once the data are written in UBL or CII: a seller without community VAT number then breaks BR-CO-26, as Online Számla gives its Hungarian tax number (BT-32).
  The business validations of the NAV on reception (its ERROR and WARN messages) are not checked.
  The API of the NAV (manageInvoice, its authentication and signature), the annulment of an invoice (InvoiceAnnulment) and the eÁFA are out of scope.
- The platform mode (`validate.Options.Platform`, `-platform`) applies what an approved platform checks on the invoice itself: what needs a state or the network is left to it, the duplicates (`DOUBLON`, `REJ_UNI`), the directory and the routing (`DEST_INC`, `REJ_ADR`, status 221), the transmission to the PPF and the archiving.
  `cdar.RejectReason` finds the reason of the status 213 from the rule of each error; a reason the report cannot tell (`REJ_COH`, `REJ_REF_PJ`, `REJ_ASS_PJ`) is the platform's to give, by changing the details of the status.
- The rules are rewritten in Go from the official artefacts, so a new version of an artefact needs a code update.
- The statuses of the life cycle of French invoices are read, written and validated in CDAR D22B, the syntax of France_RFE 1.4.0.04, against the 43 assertions of its schematron BR-FR-CDV, applied as published: six of them can never fail (listed in [rule-coverage.txt](testdata/rule-coverage.txt)).
  `cdar.Deposited` and `cdar.Rejected` build the statuses 200 Déposée and 213 Rejetée that the platform of the seller emits, for the seller and the PPF or for the PPF alone; the other statuses are written by filling the model.
  The exchange of the statuses between the platforms and with the PPF is out of scope.
- The structured invoice FA(3) of the KSeF (Poland) is validated against the schema FA(3) of the Ministry of Finance (schemat_FA(3)_v1-0E.xsd and the three schemas it imports, from its repository CIRFMF/ksef-docs, MIT licence), and for the values that `ksef.Parse` cannot read (`KSF-01`); the warning `KSF-02` recalls that FA(3) is not a syntax of EN 16931.
  `ksef.Parse` maps it to the EN 16931 fields and keeps the Polish data (the VAT groups of the totals, the GTU codes and procedures, the annotations P_16 to P_PMarzy, the KSeF number of a corrected invoice, the third parties and their roles) in `invoice.Poland` and the extensions; `Marshal` writes it from an invoice read from UBL or CII, a credit note as a correction (KOR), and the documentation of the package lists the mapping and what is lost each way.
  The EN 16931 rules apply once the invoice is written in UBL or CII: a seller whose NIP has no prefix then breaks BR-CO-26, as FA(3) gives the VAT identifier of the seller only with its optional prefix, and an intra-Community supply breaks BR-IC-12, as FA(3) gives no country of delivery.
  The 18 content rules of the brochure of the ministry on FA(3) (September 2025) that the data of the invoice decide are checked, whatever the rule sets (`KSF-03` to `KSF-20`, source `KSeF`): the third parties (share of a joint buyer, employee, issuer of a self-billed invoice), the VAT number of an EU buyer, the prefix of the seller, the total of each VAT rate of the lines, the flags of the exemption, of the reverse charge and of the margin procedure, the data of a corrected invoice, the sums of the settlement, the partial payments and the value of the order of an advance invoice; the JST and GV flags of a buyer and the lines of an invoice that must have some are warnings, as the KSeF accepts an invoice without them.
  The rules that need an interpretation of the brochure or data outside the invoice, which the documentation of the package `internal/rules/pl` lists, and the checks of the KSeF on reception are not checked.
  The VAT RR invoice FA_RR(1), which a buyer issues in the KSeF for the products it buys from a flat-rate farmer, is validated against its schema of the Ministry of Finance (schemat_FA_RR(1)_v1-1E.xsd, from the same repository) and for `KSF-01`; the content rules of the brochure of the ministry on FA_RR(1) are not checked.
  `ksef.Parse` maps it as a self-billed invoice (389, its correction KOR_VAT_RR 384) whose seller is the farmer and whose VAT is the flat-rate refund of 6.5 or 7 % (category S); `ksef.Marshal` writes an invoice of kind `VAT_RR` or `KOR_VAT_RR` in FA_RR(1), with the amount due in Polish words (P_12_2) when the invoice does not carry it.
  Written in UBL or CII, a VAT RR invoice without the number of the farmer at the buyer (NrKontrahenta) breaks BR-CO-26, as the farmer has no VAT identifier.
  The QR codes of the KSeF are built, read and checked (`ksef.NewInvoiceQR`, `ksef.ParseCertificateQR`): the code I against the file of the invoice, the signature of the code II against the certificate, not what only the KSeF knows (that it received the invoice, that the certificate is valid and its holder may issue in the context); the code I of a VAT RR invoice FA_RR(1) is not built, as the documentation of the KSeF describes it with the issue date P_1 of FA(3) only.
  The API of the KSeF (sessions, tokens, sending) and the JPK are out of scope.
- The Swiss QR Code follows the Swiss Implementation Guidelines for the QR-bill of SIX, version 2.4 (in force from 14 November 2026) and version 2.3 (valid until November 2027): both write version 0200, and only 2.3 admits the QR-IBAN and the QR reference in EUR, so `Parse` takes the version to apply, which `Bill.Check` reads from `Bill.Guidelines`.
  `qrbill.Build` puts the address line of EN 16931 in the street and leaves the building number empty, which the guidelines tolerate; it leaves out a buyer whose address lacks a postal code, a town or a country, and makes a notification ("DO NOT USE FOR PAYMENT", amount 0.00) of an invoice with nothing to pay.
  It does not invent the reference: a QR-IBAN needs one, from the remittance information (BT-83) or `Data.Reference`.
  Example 4 of Annex A prints a Creditor Reference whose check digits are wrong (RF72… for RF24…): `Parse` refuses it, as the guidelines require the check digits of ISO 11649.
  Errors in the billing information and the alternative procedures, which a bank must not refuse a QR-bill for, are told apart (`FieldError.Additional`).
  The package returns the content and the symbol: the layout of the payment part and the receipt (210 × 105 mm, headings, perforation), the PDF of the HTTP server, eBill and the payment orders to the banks are out of scope.
- The TicketBAI files follow the schemas 1.2.2 that Álava, Bizkaia and Gipuzkoa publish, the same in the three territories, the chain the common specifications (version 1.1 of 12 February 2020), the identifier and the QR code annex V of the orders of the territories (Orden Foral 802/2021 of Álava, 1482/2020 of Bizkaia, 521/2020 of Gipuzkoa).
  `Check` applies the lengths, codes and formats of the schemas by hand: neither the validations of the territories between the values (the total against the breakdown, the address of the recipient that Gipuzkoa requires) nor the control character of the NIF are checked.
  The signatures follow the current policies of the territories (Álava, its policy of 2022, whose earlier digest it also accepts; Bizkaia, version 1.2 of its specifications, Orden Foral 601/2025; Gipuzkoa, version 1.2 of 19 February 2026); `ReadSignature` verifies a signature, but trust in its certificate and revocation are left to the caller.
  The signatures of the official examples of Álava verify; those of the examples of Gipuzkoa, indented and edited after signing, do not, and are read and checked only.
  The package does not send the files to the provincial councils (the web services of Álava and Gipuzkoa, the LROE of Bizkaia) and does not fill a file from an `invoice.Invoice`.
- The UBL invoices of the public solution of electronic invoicing of the AEAT (Spain) follow annex I of Orden HAC/1028/2026 (BOE-A-2026-20587, 5 October 2026), as the AEAT publishes it in its technical documentation (Anexo I, updated on 4 November 2026).
  `ubl.Parse` and `ubl.Marshal` read and write their Spanish terms (BT-ES and BG-ES) in the national blocks of the model (`invoice.Spain`, `AllowanceCharge.Spain`, `Line.Spain`) when BT-24 is `urn:cen.eu:en16931:2026#conformant#urn:aeat.es:spfe:1.0.0:extended` (`invoice.URNSPFE`); the QR code of a VERI*FACTU invoice (BT-ES-25) is the URL that `verifactu.QR` builds.
  Facturae carries the third party and the withholdings, not the rest, and strict mode reports what another format or specification identifier cannot carry.
  The annex takes UBL 2.5 as its reference and the validations of the AEAT (version 0.1.1 of 24 November 2026) also admit UBL 2.1, which `Marshal` writes: the charges collected on behalf of a third party (suplidos, BG-34, with BT-ES-10, BT-ES-11, BT-ES-15, BT-ES-16 and BG-ES-3, `cac:CollectionInvoiceLine`), which only UBL 2.5 has, are kept as extensions by `Parse` and not written.
  The EN 16931 terms stay in the binding of the 2017 edition, so the elements that the 2026 binding moves or adds (the notes in `cac:Annotation`, for example) are kept as extensions too.
  Where the annex published in the BOE and the documentation of the AEAT differ (the business process type, `urn:aeat:names:specification:ubl:schema:profile:B2B` in the BOE, the path of BT-ES-5), the package follows the AEAT and its example invoice.
  These invoices are not validated: the business rules of the AEAT (Reglas de negocio, version 0.1 of 19 November 2026) are a draft, the AEAT publishes neither XSD, nor schematron, nor the check of the NIF, and an EN 16931-1:2026 invoice gets `EN16931-EDITION-01`.
  The transmission to the AEAT is out of scope.
- The Ukrainian VAT tax invoice (податкова накладна) is out of scope, as decided in [issue #145](https://github.com/ritoon/zerechnung/issues/145).
  Since 1 January 2015, VAT payers issue it in electronic form only and register it in the unified register of tax invoices (ЄРПН) of the DPS: it is a fiscal document, distinct from the commercial invoice, and no e-invoice is mandatory between businesses or to public buyers in Ukraine.
  The DPS publishes its forms (J1201016 and F1201016, with the adjustment calculation J1201216, order 1307 of the Ministry of Finance of 31 December 2015, amended by order 400 of 9 August 2024) in its [register of electronic forms](https://tax.gov.ua/data/material/000/006/58768/Forms_deklar.htm), updated on 30 November 2026: XSD schemas in ARJ archives, in windows-1251 and without namespace, under the CC BY 4.0 licence of tax.gov.ua, which refuses automated downloads.
  The registration requires a qualified electronic signature in DSTU 4145-2002, with the hash GOST 34.311-95 or, for the certificates that the DPS issues since 26 August 2026, Kupyna (DSTU 7564:2014), and encryption in GOST 28147-89, in the transport container of order 499 of the DPA of 12 July 2010, whose cryptographic specification (its annex 3) is not published.
  The standard library of Go implements none of these algorithms, so the package could neither sign nor verify a tax invoice, and one that is neither signed nor registered serves no purpose.
  The pilot exchanges of e-invoices with Poland and Armenia (2021) used Peppol BIS Billing 3.0, which the Peppol rules check.
  The registration in the ЄРПН and the SAF-T UA are out of scope as well.
- The VERI*FACTU records follow the designs of the AEAT (SuministroInformacion.xsd and SuministroLR.xsd, version 1.0), their hash the specification of the AEAT of 27 August 2024 (version 0.1.2) and the QR code that of 10 December 2025 (version 0.5.0).
  `verifactu.Verify` computes the hash of a received record on the text of its amounts and of its time of generation, as written, so a record that writes `12.3` or a time in UTC (`Z`) is checked as its system hashed it.
  `Check` applies the lengths, codes and formats of the schema by hand: the schema is not compiled into the `validate` package, and neither the business rules of the AEAT (its error codes on reception) nor the control character of the NIF are checked.
  The package does not fill a record from an `invoice.Invoice`, does not send the records to the AEAT, does not sign them (the XAdES signature of the systems that are not VERI*FACTU, article 14 of the Orden) and does not keep the register of events.
  The Basque TicketBAI is the `ticketbai` package; the SII is out of scope.
- UBL-TR 1.2.1 (Turkey) is validated against the schema of the Invoice document of the UBL-TR package of the GİB (UBL-TR1.2.1_Paketi.zip), the content of the UBL extensions excepted, for the values that `ubltr.Parse` cannot read (`UBLTR-01`), and, whatever the options, against the 75 rules of the UBL-TR schematron of the GİB (e-FaturaPaketi, history ending on 1 July 2026) that apply to an invoice: the pattern of the invoice, the code lists and abstract rules it extends, and the nine rules the schematron declares outside any pattern (dates of issue, country, currency, unit, channel and MIME codes), which the skeleton of ISO Schematron applies with its first pattern.
  Its assertions have no identifier: each is reported under the identifier of its abstract rule (`ProfileIDCheck`, `InvoiceTypeCodeCheck`…), with its Turkish message, all as errors.
  The schematron declares no query binding, so the stylesheet compiled from it is of version 1.0, which an XSLT 2.0 processor runs in XPath 1.0 compatibility mode; the package evaluates it the same way, and reports what this stylesheet run by Saxon-HE reports on the examples of the GİB and on 13,194 variants of the test invoices.
  An e-Arşiv invoice (scenario `EARSIVFATURA`) gets the schematron with the parameter `type` set to `earchive`, as the e-Arşiv applications set it.
  The rules of the envelope (StandardBusinessDocument) and of the other documents of the e-Fatura system are out of scope; the rules that compare the parties of the invoice with the sender and the receiver of the envelope pass.
  The rule of the dates of issue compares them with the current date, in UTC.
  The warning `UBLTR-02` recalls that UBL-TR is not a CIUS of EN 16931.
  Package `ubl` reads a UBL-TR invoice too, as a UBL 2.1 invoice; `validate`, `validate.Parse` and the command recognize it by its customization identifier (TR1.2) and read it with `ubltr.Parse`, which maps it to the EN 16931 fields following the syntax binding of EN 16931 to UBL where UBL-TR keeps its elements, and keeps the Turkish data (scenario and type of invoice, UUID, time of issue, times of the invoicing period, tax offices, district and building of the addresses, identity document and bank account of a person, taxes other than VAT, VAT withholdings, exemption codes, export delivery and instances of the items of the lines) in `invoice.Turkey`; the documentation of the package lists the mapping and what is lost each way.
  `ubltr.Marshal` writes the 28 examples of invoices of the GİB back without breaking a rule of the schematron that the example meets, the rules of the seal it drops excepted: the passport and the bank account of the traveller of a tax-free sale (`PassportIDCheck`), the times of the invoicing period of the charging of an electric vehicle (`EnerjiInvoicePeriodCheck`) and the serial numbers of a charging unit or of a machine of the investment incentive (`cac:ItemInstance`, `EnerjiItemInstanceSerialIDCheck`, `YatirimTesvikItemInstanceCheck`) are written back.
  It drops, as `Unmodeled` reports, the data that the model does not carry, such as the carrier and the shipment of the delivery of the invoice, the head office and the agent of a party, or the issuer of an additional document.
  The EN 16931 rules apply once the invoice is written in UBL or CII: a seller identified by its tax number (VKN or TCKN, which is BT-32) alone then breaks BR-CO-26, the schemes of the Turkish identifiers (MERSISNO…) break BR-CL-10, the XSLT style sheet that UBL-TR invoices attach breaks BR-CL-24, and an invoice with VAT withholding (TEVKIFAT) breaks BR-CO-16, as UBL-TR deducts the VAT withheld from the amount due.
  `ubltr.Marshal` writes the UBL extension that receives the signature empty, which the schema reports until the invoice is signed.
  `ubltr.Sign` seals it in XAdES-BES, as the signed examples of the e-Fatura package show it and as the schematron requires: the ds:Signature in the first UBL extension, with the Id that `cac:Signature` refers to, one reference to the whole document with the enveloped-signature transform as its only transform, a signed reference to the signing certificate (`xades:SigningCertificate` of XAdES 1.3.2), SHA-256 and never RSA-SHA1; no signature policy, timestamp or validation data is written, as the GİB requires none.
  `ubltr.VerifySignature`, which `validate` applies to every signed UBL-TR invoice, checks its integrity, its signed properties, the reference and the signer of `cac:Signature` (the VKN or TCKN in the serial number of the subject of the certificate, a warning, as a private integrator may seal the invoices of its customers with its own seal) and the certificate at the reception of the invoice, but fetches nothing: trust against the roots you pass (the root of Kamu SM and of the providers of qualified certificates is not embedded), revocation against the CRLs and OCSP responses you pass; the certificate policies of Kamu SM, which tell a seal from a qualified electronic signature, are not checked.
  The canonicalization of `ds:SignedInfo` in its place in the document, with the namespaces it inherits, is that of the signing tool of the GİB: the signature values and the signed properties of the six signed invoices of the e-Fatura package verify, not their document digest, as the examples were edited after they were signed. xmlsec1 and EU DSS verify the seals of `ubltr.Sign`, and it verifies theirs (see [How accurate is it?](#how-accurate-is-it)).
  Rewriting a sealed invoice with `Marshal` drops its seal: seal the new document again.
  The examples of the GİB are not copied into the repository, as the GİB states no licence for them: the tests read them from `conformance/fetch.sh`.
  The transmission to the GİB or to the private integrators, the application responses, the e-İrsaliye (despatch advice) and the e-Defter are out of scope.
- XRechnung invoices are checked against XRechnung 3.0.2, the version in force since 1 February 2024 and, as the summer of 2026 brought no normative release, until 31 July 2027 at least; the artefacts come from the KoSIT validator configuration of 31 August 2026.
  XRechnung 4.0, which follows EN 16931-1:2026 and its 2026 syntax bindings, is not supported: only its specification document is published, as a pre-version of 15 September 2026 that is not meant for productive use, and its schematrons, XSD and KoSIT configuration wait for the CEN validation artefacts (the final version is expected in the spring of 2027).
  An invoice that declares it, with the identifier `urn:cen.eu:en16931:2026#compliant#urn:xeinkauf.de:kosit:xrechnung_4.0` that the pre-version gives in BT-24 (those of the Extension and of the CVD variant are not set yet), gets `EN16931-EDITION-01` and no other rule, as any EN 16931-1:2026 invoice does.
- ZUGFeRD 1.0 is read only, and written back as Factur-X.

The full list is on [Coverage and accuracy](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy#limitations).

## Packages

| Package | Role |
|---|---|
| `atcud` | Build and check the ATCUD and the QR code of Portuguese invoices |
| `cdar` | Read, write and build the statuses of the life cycle of French invoices (CDAR D22B) |
| `cii` | Read and write CII XML, profile by profile |
| `cmd/zerechnung` | The command-line tool |
| `earve` | Read e-arve 1.2 and 1.2.EN XML, write e-arve 1.2.EN (Estonia) |
| `ebinterface` | Read ebInterface 4.3, 5.0, 6.0 and 6.1 XML, write ebInterface 6.1 (Austria) |
| `ereporting` | Read and write the reports of the French e-reporting (flux 10) |
| `eslog` | Read and write e-SLOG 2.0 XML (Slovenia) |
| `facturae` | Read Facturae 3.2, 3.2.1 and 3.2.2 XML, write Facturae 3.2.2, sign and verify it in XAdES-EPES (Spain) |
| `fatturapa` | Read, write, sign and verify FatturaPA 1.2 files (Italy) |
| `finvoice` | Read Finvoice 3.0 and 2.01 XML, write Finvoice 3.0 (Finland) |
| `invoice` | The EN 16931 model, exact decimals, dates, profiles, total calculation |
| `isdoc` | Read and write ISDOC 6 XML and its packages `.isdocx` (Czech Republic) |
| `ksef` | Read and write the structured invoice FA(3) and the VAT RR invoice FA_RR(1) of the KSeF, and build, read and check its QR codes (Poland) |
| `onlineszamla` | Read and write the invoice data of Online Számla 3.0 reported to the NAV (Hungary) |
| `qrbill` | Build, read and check the Swiss QR Code of the QR-bill, and draw it with the Swiss cross |
| `qrcode` | Encode QR Code symbols and draw them in PNG or SVG |
| `server` | The HTTP server and its Docker image (a module of its own) |
| `teappsxml` | Read and write TEAPPSXML 3.0 XML, the invoices of Tieto (Finland) |
| `ticketbai` | Write, read, check, chain, sign and verify the TicketBAI files, and build and check the identifier and the QR code of Basque invoices |
| `ubl` | Read and write UBL 2.1 XML (Invoice, CreditNote) |
| `ubltr` | Read and write UBL-TR 1.2.1 XML, the e-Fatura and e-Arşiv invoices (Turkey), seal them (mali mühür) and verify their seal |
| `validate` | Validation: schemas, EN 16931, Factur-X, BR-FR, BR-FR-CDV, BR-DE, Peppol, BR-NL, BR-IT, CIUS-PT, BR-RO, SK, HR-BR, RS, Chorus Pro, FACe, e-reporting (Flux10) |
| `verifactu` | Write, read and check the VERI*FACTU billing records, their chained hash and the QR code of Spanish invoices |
| `zerechnung` | Create, read, extract, embed, check, sign and verify hybrid PDFs |

## Documentation

The [wiki](https://github.com/ritoon/zerechnung/wiki) has the details this page leaves out:

- [Creating invoices](https://github.com/ritoon/zerechnung/wiki/Creating-invoices): what `Create` and `Embed` write, PDF/A, attachments, `/AFRelationship` by country, VAT on debits.
- [Reading invoices](https://github.com/ritoon/zerechnung/wiki/Reading-invoices): tolerant reading, unknown data, UBL, ZUGFeRD 1.0.
- [Validating invoices](https://github.com/ritoon/zerechnung/wiki/Validating-invoices): options, rule sets and national rules.
- [Coverage and accuracy](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy): profiles, rules, measured accuracy, limitations.
- [Testing](https://github.com/ritoon/zerechnung/wiki/Testing): running the tests and the conformance suite.

Background on why the project exists and an overview of e-invoicing rules across Europe are also on the wiki, in French.
The criterion-by-criterion comparison with the other Go libraries is in [ritoon/invoice-bench](https://github.com/ritoon/invoice-bench), in [go/COVERAGE.md](https://github.com/ritoon/invoice-bench/blob/main/go/COVERAGE.md).

## Contributing

Contributions are welcome.
Run the tests with:

```bash
go test ./...
```

[CONTRIBUTING.md](CONTRIBUTING.md) lists the package's principles and the checks to run before a pull request, and [Testing](https://github.com/ritoon/zerechnung/wiki/Testing) explains how to run the tests against the official artefacts.
The project follows the [Contributor Covenant code of conduct](CODE_OF_CONDUCT.md).
Please report security issues privately, as described in [SECURITY.md](SECURITY.md).

## License

ZeRechnung is released under the [MIT license](LICENSE).

The validation rules are rewritten in Go from official artefacts (CEN, FNFE-MPE, FeRD, KoSIT, OpenPEPPOL, the Dutch Peppol authority), which are not included in the repository.
Their versions and licenses are listed on [License and provenance](https://github.com/ritoon/zerechnung/wiki/License-and-provenance).

The QR code encoder of [`internal/qr`](internal/qr) is a trimmed copy of the encoder of [piglig/go-qr](https://github.com/piglig/go-qr) v1.1.0, released under the MIT license; its notice is in [internal/qr/LICENSE](internal/qr/LICENSE).
