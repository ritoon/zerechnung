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

ZeRechnung is a Go package for the electronic invoices of European countries.

- Keep generating your invoice PDFs the way you do today: ZeRechnung adds the XML invoice and the metadata, and the PDF becomes a Factur-X or ZUGFeRD e-invoice.
- Read and validate the invoices you receive, as hybrid PDFs or as XML, in the European standard or in a national format.
- Convert an invoice from one format to another: CII, UBL, FatturaPA, Facturae, KSeF and a dozen other formats share one invoice model.
- Sign and verify invoices, and build the QR codes and records that some countries add to them.

It is written in pure Go with the standard library only: no CGO, no Java, no external binary, no network call.
Its tests compare its findings with those of the official validators: see [How accurate is it?](#how-accurate-is-it).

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

## E-invoicing in a nutshell

An e-invoice carries its content as structured data, so that the buyer's software can book it without anyone retyping it.
Europe has one standard for that data, and each country builds on it in its own way.

- EN 16931 is the European standard.
  It lists what an invoice contains (seller, buyer, lines, VAT, totals…) as numbered business terms, such as BT-1 for the invoice number, and the rules that tie them together, such as totals that must add up.
  Public buyers in the EU must accept invoices that follow it.
- CII and UBL are the two XML syntaxes of EN 16931.
  They carry the same content in different XML, and ZeRechnung converts one into the other.
- Factur-X and ZUGFeRD are the French and German names of one hybrid format: a PDF/A-3 file that people read, with the CII XML inside that software reads.
  Its profiles, from MINIMUM to EXTENDED, say how much of the invoice the XML holds.
- A CIUS is a national version of EN 16931 that adds its own rules: XRechnung in Germany, NLCIUS in the Netherlands, CIUS-IT in Italy, CIUS-RO in Romania…
  Peppol BIS Billing 3.0 is the CIUS of the Peppol network, which carries invoices between businesses and administrations in many countries.
- National formats come from before EN 16931 or live beside it, each with its own XML: FatturaPA in Italy, Facturae in Spain, the KSeF invoice in Poland, ISDOC in the Czech Republic, OIOUBL in Denmark, UBL-TR in Turkey…
  ZeRechnung reads them into the EN 16931 model, so you can check them against the European rules or convert them to UBL or CII.
- Around the invoice, some countries add obligations of their own: a signature or a seal, a QR code to print (Portugal, Switzerland, Spain, Poland), records that the invoicing software chains together (VERI\*FACTU, TicketBAI), or status messages and reports for the tax administration (France).

The wiki page [Normes européennes par pays](https://github.com/ritoon/zerechnung/wiki/Normes-europ%C3%A9ennes-par-pays), in French, sets out country by country what applies and from when.

## What's supported

| Country | Standards | What ZeRechnung does |
|---|---|---|
| 🇦🇱 Albania | The e-invoice of the tax administration (DPT), in UBL or CII | read, write, validate with the national rules |
| 🇦🇹 Austria | ebInterface 4.3 to 6.1 | read, write 6.1, validate |
| 🇭🇷 Croatia | CIUS-HR and its extension (Fiskalizacija 2.0) | read, write, validate |
| 🇨🇿 Czech Republic | ISDOC 6 and its `.isdocx` packages | read, write 6.0.2, validate |
| 🇩🇰 Denmark | OIOUBL 2.1 (NemHandel) | read, validate |
| 🇪🇪 Estonia | e-arve 1.2 (EVS 923) | read, write 1.2.EN, validate |
| 🇫🇮 Finland | Finvoice 3.0 and 2.01, TEAPPSXML 3.0 (operator Tieto) | read, write, validate |
| 🇫🇷 France | Factur-X, the rules of the 2026 reform, Chorus Pro, the statuses of the invoice life cycle (CDAR), e-reporting (flux 10) | read, write, validate, build the statuses |
| 🇩🇪 Germany | ZUGFeRD, XRechnung 3.0.2 | read, write, validate |
| 🇬🇷 Greece | Invoices between businesses: EN 16931 with the Peppol rules | read, write, validate |
| 🇭🇺 Hungary | Online Számla 3.0, the invoice data reported to the NAV | read, write, validate |
| 🇮🇪 Ireland | Peppol BIS, with the two CIUS of the local authorities | read, write, validate |
| 🇮🇹 Italy | FatturaPA 1.2 (SDI), CIUS-IT and its extensions | read, write, validate, sign and verify |
| 🇳🇱 Netherlands | NLCIUS | read, write, validate |
| 🇵🇱 Poland | KSeF: invoices FA(3) and FA_RR(1), QR codes | read, write, validate, build and check the QR codes |
| 🇵🇹 Portugal | CIUS-PT, ATCUD and QR code | read, write, validate, build and check the ATCUD and the QR code |
| 🇷🇴 Romania | CIUS-RO (RO e-Factura) | read, write, validate |
| 🇷🇸 Serbia | CIUS-RS and its extension (SEF) | read, write, validate |
| 🇸🇰 Slovakia | eFaktúra: Peppol BIS with national requirements | read, write, validate |
| 🇸🇮 Slovenia | e-SLOG 2.0 | read, write, validate |
| 🇪🇸 Spain | Facturae 3.2 to 3.2.2 (FACe and the B2B reform), VERI\*FACTU, TicketBAI (Basque Country), UBL of the AEAT | Facturae: read, write, validate, sign; VERI\*FACTU and TicketBAI: write, chain, sign, QR code; UBL of the AEAT: read, write |
| 🇨🇭 🇱🇮 Switzerland and Liechtenstein | Swiss QR Code of the QR-bill | build, read, check, draw |
| 🇹🇷 Turkey | UBL-TR 1.2.1 (e-Fatura, e-Arşiv) and its seal (mali mühür) | read, write, validate, seal and verify |

Whatever the country, ZeRechnung also handles:

- EN 16931 invoices in CII and UBL 2.1, every Factur-X and ZUGFeRD 2.x profile from MINIMUM to EXTENDED, and ZUGFeRD 1.0 for reading;
- Peppol BIS Billing 3.0 and Self-Billing 3.0, with the national rules of Peppol;
- PAdES signatures of hybrid PDFs, from Baseline B-B to B-LTA;
- the conversion of a PDF to PDF/A-3, when it needs no PDF engine.

For EN 16931 invoices and their CIUS, "validate" means the official business rules.
For a national format outside EN 16931 (ebInterface, e-arve, e-SLOG, Finvoice, ISDOC, Online Számla, TEAPPSXML), it means its schema, and the EN 16931 rules apply once the invoice is converted to UBL or CII.
[Coverage and accuracy](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy) gives the version of each standard and the official artefacts behind each rule set.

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
  Your original bytes stay untouched.

Your PDF should already be PDF/A-3, which most PDF generators can do with an option.
If yours cannot, ZeRechnung can convert it when that needs no PDF engine, and tells you why otherwise: see [Creating invoices](https://github.com/ritoon/zerechnung/wiki/Creating-invoices).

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
Data the model has no field for stays in the invoice, and writing the invoice back puts it in place.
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
The seller above is in France, so the rules of the 2026 reform apply, and they find what the minimal invoice is missing:

```text
...
error [BR-FR] BR-FR-10_BT-30: BR-FR-10/BT-30 : le SIREN du vendeur (ram:ID avec schemeID 0002) est obligatoire ...
error [BR-FR] BR-FR-12_BT-49: BR-FR-12/BT-49 : l'adresse électronique de l'acheteur (BT-49) est obligatoire ...
error [BR-FR] BR-FR-13_BT-34: BR-FR-13/BT-34 : l'adresse électronique du vendeur (BT-34) est obligatoire ...
```

Each finding carries the official rule ID, its severity, and the place of the element in the XML.
Messages come straight from the official artefacts, so the French rules speak French.
A complete French invoice that passes these rules is in [example_test.go](example_test.go).

To pick the rules yourself:

| To check | Use |
|---|---|
| The standard only: schema, EN 16931, Factur-X profile | `nil` or `&validate.Options{}` |
| The national rules of the seller's country too | `&validate.Options{Auto: true}` |
| The French 2026 reform | `Rules: validate.Default \| validate.France` |
| The French public sector (Chorus Pro) | `Rules: validate.Default \| validate.France \| validate.ChorusPro` |
| As an approved platform of the French reform does | `&validate.Options{Platform: true}` |
| XRechnung | `Rules: validate.Default \| validate.Germany` |
| An XML file instead of a PDF | `validate.XML(xml, opts)` |

Invoices that declare a CIUS, such as XRechnung, Peppol BIS, NLCIUS or the CIUS of Italy, Portugal, Romania, Croatia and Serbia, get its rules without any option.
The other rule sets, for Slovakia, Albania or the Irish local authorities, are described in [Validating invoices](https://github.com/ritoon/zerechnung/wiki/Validating-invoices).

### Convert between formats

Every format package reads into and writes from the same `invoice.Invoice` model, so converting an invoice is a `Parse` followed by a `Marshal`:

```go
// Read an Italian FatturaPA invoice and write it as UBL.
inv, err := fatturapa.Parse(sdiXML)
ublXML, err := ubl.Marshal(inv, nil)

// Read a UBL invoice, write it as CII and embed it in your PDF.
inv, err = ubl.Parse(ublXML)
ciiXML, err := cii.Marshal(inv, nil)
pdf, err := zerechnung.Embed(host, ciiXML, nil)
```

When the target format has no room for some data, `Marshal` with the `Strict` option reports what it could not write.
[Packages](#packages) lists the format packages.

### Going further

| To… | See |
|---|---|
| Attach supporting documents, convert a PDF to PDF/A-3 or refuse one that is not PDF/A | [Creating invoices](https://github.com/ritoon/zerechnung/wiki/Creating-invoices) |
| Sign a hybrid PDF in PAdES and verify its signatures | [`ExampleSign`](https://pkg.go.dev/github.com/ritoon/zerechnung#example-Sign) |
| Check an invoice for Chorus Pro, or as an approved French platform | [Validating invoices](https://github.com/ritoon/zerechnung/wiki/Validating-invoices#france-b2g-invoices-for-chorus-pro) |
| Write the French statuses (CDAR) and e-reporting reports | [Reading invoices](https://github.com/ritoon/zerechnung/wiki/Reading-invoices#cdar-statuses-france) |
| Sign or seal FatturaPA, Facturae and UBL-TR invoices | [Reading invoices](https://github.com/ritoon/zerechnung/wiki/Reading-invoices#signed-files) |
| Build the QR codes of Portugal, Switzerland and Poland, the VERI\*FACTU records or the TicketBAI files | [Reading invoices](https://github.com/ritoon/zerechnung/wiki/Reading-invoices#atcud-and-qr-code-portugal) |
| Check many PDFs on a server | [Validating invoices](https://github.com/ritoon/zerechnung/wiki/Validating-invoices#checking-many-pdfs) |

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
| `zerechnung validate [-auto] [-fr] [-de] [-platform] file` | Validates a PDF or an XML invoice in any supported format, and exits with code 1 on errors |
| `zerechnung extract invoice.pdf` | Extracts the XML from a PDF |
| `zerechnung embed -xml invoice.xml input.pdf` | Embeds an XML invoice in a PDF |
| `zerechnung pdfa input.pdf` | Converts a PDF to PDF/A-3, or explains why it cannot |
| `zerechnung sign -key key.pem -cert cert.pem input.pdf` | Signs a PDF in PAdES |
| `zerechnung json file` | Prints the invoice as JSON |
| `zerechnung rules` | Lists the rules that are implemented |

Since `validate` exits with code 1 when it finds errors, you can drop it into a CI pipeline as is.
Run `zerechnung help` for every flag.

## HTTP server and Docker image

`zerechnung-server` exposes the package as an HTTP API, in a [Docker image](https://hub.docker.com/r/ritoon/zerechnung) for Linux and Windows Server.
One request turns invoice data into a signed Factur-X PDF, and other endpoints validate, sign, verify, extract and convert invoices.

```bash
docker run -d -p 8080:8080 \
  -e ZR_BASIC_USERS='billing:change-me' \
  -e ZR_SIGN_PKCS12_FILE=/run/secrets/sign.p12 -e ZR_SIGN_PKCS12_PASSWORD='p12 password' \
  -v "$PWD/company.p12:/run/secrets/sign.p12:ro" \
  ritoon/zerechnung

curl -u billing:change-me -H 'Content-Type: application/json' \
  --data-binary @server/examples/invoice-request.json -o invoice.pdf http://localhost:8080/v1/invoices
```

The [server's README](server/README.md) documents the endpoints, the authentication, the logs and the deployment with Compose and Kubernetes.
The server is a module of its own, as it uses the network, which this package never does.

## How accurate is it?

The tests run the official validators on the official test files and compare their findings with those of ZeRechnung, file by file:

| Reference | Standard | Same findings on |
|---|---|---|
| KoSIT validator | XRechnung | all 128 invoices |
| Mustang | Factur-X, ZUGFeRD | 239 of 282 invoices: the 43 differences come from the references themselves and are explained in [known.txt](conformance/parity/known.txt) |
| Validators of the Dutch NPa | NLCIUS | 283 of 290 files, with the 7 differences justified |
| XSLT of the FNFE-MPE | EXTENDED-CTC-FR | 226 of 227 files, with the 1 difference justified |
| XSLT of the FNFE-MPE | French statuses (CDAR) | all 2,149 statuses |
| Schematron of eSPap | CIUS-PT | the official examples and 5,462 variants |
| Schematron of ANAF | CIUS-RO | the official examples and 2,703 variants |
| Schematron of the Porezna uprava | CIUS-HR | the official examples and 5,128 variants |
| Schematron of Erhvervsstyrelsen | OIOUBL | the official examples and 21,911 variants |
| Schematron of the GİB | UBL-TR | the official examples and 13,017 variants |
| veraPDF | PDF/A-2b and PDF/A-3b | 609 of 614 invalid files caught, no false alarm on the 384 valid ones |

The variants are official examples changed to break the rules; those on which the reference itself stops with an error are left out.
OpenSSL, xmlsec1, pdfsig and EU DSS verify the FatturaPA, Facturae, PAdES and UBL-TR signatures that ZeRechnung writes, and ZeRechnung verifies the ones they write.

OIOUBL and UBL-TR are compared offline, and `go test` replays one variant per rule.
The other comparisons run on every pull request, where a new difference fails the build.
The method is described on [Coverage and accuracy](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy#measured-accuracy).

## Performance

Measured on an Apple M4 Pro with Go 1.27.4 (December 6, 2026) on the files of `testdata`:

| Operation | Time | Allocated per call |
|---|---|---|
| Extract the XML from a 149 KB PDF (`Extract`) | 23 µs | 36 KB in 187 allocations |
| Read a 13 KB invoice (`cii.Parse`) | 15 µs | 29 KB in 104 allocations |
| Fully validate a 13 KB invoice (`validate.XML`) | 24 µs | 23 KB in 75 allocations |
| Write a 13 KB invoice (`cii.Marshal`) | 2.9 µs | 8 KB in 1 allocation |
| Embed the XML in a 136 KB PDF (`Embed`) | 90 µs | 219 KB in 328 allocations |
| Check a 149 KB hybrid PDF (`Check`) | 564 µs | 154 KB in 818 allocations |

`Check` takes longer because it reads the whole PDF, fonts included, to catch what veraPDF would reject.
A [`Checker`](https://github.com/ritoon/zerechnung/wiki/Validating-invoices#checking-many-pdfs) that keeps the fonts between PDFs brings it down to about 310 µs, and `validate.Options{PDFA: validate.PDFABasic}` skips those checks (about 80 µs).

Run the benchmarks with:

```bash
go test -run '^$' -bench . -benchmem . ./cii ./validate
```

The comparison with the other libraries, in Go and in eight other languages, has its own repository, [ritoon/invoice-bench](https://github.com/ritoon/invoice-bench).

## Limitations

- `Check` finds most PDF/A problems, but it does not replace a full validator such as veraPDF, and it does not check PDF/A levels A and U.
- `ConvertPDFA` refuses what it cannot fix without a PDF engine, such as fonts to embed, CMYK colours or PDF 2.0, and tells you why.
- Countries not supported yet: North Macedonia, Moldova and Montenegro wait for a law or a published specification, and the Ukrainian tax invoice is out of scope ([why](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy#countries-not-supported)).
- Encrypted PDFs are detected, not decrypted.
- Factur-X invoices are checked against the code lists of Factur-X 1.09.2, older than version 18 of the EN 16931 lists in force since 15 November 2026: like the official schematrons, ZeRechnung then rejects the identifier schemes 0249 to 0251, the electronic address scheme 9960 and the Spanish VAT exemption codes, which the CEN rules accept in an EN 16931 XML alone.
- National formats outside EN 16931 follow the official mapping to EN 16931 when one exists, and the choices that each package documents otherwise.
- Only EN 16931-1:2017 is supported: an invoice of the 2026 edition, such as XRechnung 4.0, gets the error `EN16931-EDITION-01` until the CEN publishes its validation artefacts.
- Several countries publish no schematron (Albania, Italy, Serbia, Slovakia, the Irish local authorities): their rules are this package's reading of the official specification, and no reference validator can measure them.
- Signatures are verified against the trusted roots and revocation data you pass: nothing is fetched, and no EU trusted list is embedded.
- Spain: the UBL invoices of the AEAT are read and written, not validated, as the business rules of the AEAT are still a draft.
- The rules are rewritten in Go from the official artefacts, so a new version of an artefact needs a code update.
- Transmission is out of scope: ZeRechnung sends nothing to a tax platform or a network (PPF, SDI, KSeF, SEF, AEAT, GİB, Peppol…).
- ZUGFeRD 1.0 is read only, and written back as Factur-X.

The details, format by format, are on [Coverage and accuracy](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy#limitations).

## Packages

| Package | Role |
|---|---|
| `atcud` | The ATCUD and the QR code of Portuguese invoices |
| `cdar` | The statuses of the life cycle of French invoices (CDAR D22B) |
| `cii` | CII XML, profile by profile |
| `cmd/zerechnung` | The command-line tool |
| `earve` | e-arve XML (Estonia) |
| `ebinterface` | ebInterface XML (Austria) |
| `ereporting` | The reports of the French e-reporting (flux 10) |
| `eslog` | e-SLOG 2.0 XML (Slovenia) |
| `facturae` | Facturae XML and its XAdES signature (Spain) |
| `fatturapa` | FatturaPA files and their CAdES and XAdES signatures (Italy) |
| `finvoice` | Finvoice XML (Finland) |
| `invoice` | The EN 16931 model, exact decimals, dates, profiles, total calculation |
| `isdoc` | ISDOC 6 XML and its `.isdocx` packages (Czech Republic) |
| `ksef` | The KSeF invoices FA(3) and FA_RR(1) and their QR codes (Poland) |
| `onlineszamla` | The invoice data of Online Számla 3.0 (Hungary) |
| `qrbill` | The Swiss QR Code of the QR-bill |
| `qrcode` | QR Code symbols in PNG or SVG |
| `server` | The HTTP server and its Docker image (a module of its own) |
| `teappsxml` | TEAPPSXML 3.0 XML (Finland) |
| `ticketbai` | The TicketBAI files, their signature, identifier and QR code (Basque Country) |
| `ubl` | UBL 2.1 XML (Invoice, CreditNote) |
| `ubltr` | UBL-TR 1.2.1 XML and its seal (Turkey) |
| `validate` | Validation: schemas, EN 16931, Factur-X and the national rule sets |
| `verifactu` | The VERI\*FACTU billing records, their chained hash and the QR code (Spain) |
| `zerechnung` | Create, read, check, sign and verify hybrid PDFs |

## Documentation

The [wiki](https://github.com/ritoon/zerechnung/wiki) has the details this page leaves out:

- [Creating invoices](https://github.com/ritoon/zerechnung/wiki/Creating-invoices): what `Create` and `Embed` write, PDF/A, attachments, `/AFRelationship` by country, VAT on debits.
- [Reading invoices](https://github.com/ritoon/zerechnung/wiki/Reading-invoices): every format, tolerant reading, unknown data, signed files, QR codes.
- [Validating invoices](https://github.com/ritoon/zerechnung/wiki/Validating-invoices): options, rule sets and national rules.
- [Coverage and accuracy](https://github.com/ritoon/zerechnung/wiki/Coverage-and-accuracy): profiles, rules, measured accuracy, limitations.
- [Testing](https://github.com/ritoon/zerechnung/wiki/Testing): running the tests and the conformance suite.

Usage guides in French, German, Dutch, Italian and Spanish, with invoices typical of each country, are listed on the [home page of the wiki](https://github.com/ritoon/zerechnung/wiki).
So are the background of the project and an overview of e-invoicing rules across Europe, in French.

## Contributing

Contributions are welcome.
[CONTRIBUTING.md](CONTRIBUTING.md), in French, lists the principles of the package and the checks to run before a pull request (`scripts/check.sh`), and [Testing](https://github.com/ritoon/zerechnung/wiki/Testing) explains how to run the tests against the official artefacts.
The project follows the [Contributor Covenant code of conduct](CODE_OF_CONDUCT.md).
Please report security issues privately, as described in [SECURITY.md](SECURITY.md).

## License

ZeRechnung is released under the [MIT license](LICENSE).

The validation rules are rewritten in Go from official artefacts (CEN, FNFE-MPE, FeRD, KoSIT, OpenPEPPOL, the Dutch Peppol authority and the national tax administrations), which are not included in the repository.
Their versions and licenses are listed on [License and provenance](https://github.com/ritoon/zerechnung/wiki/License-and-provenance).

The QR code encoder of [`internal/qr`](internal/qr) is a trimmed copy of the encoder of [piglig/go-qr](https://github.com/piglig/go-qr) v1.1.0, released under the MIT license; its notice is in [internal/qr/LICENSE](internal/qr/LICENSE).
