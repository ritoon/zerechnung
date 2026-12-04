// Package ksef reads and writes the structured invoice FA(3) of the Polish
// KSeF (Krajowy System e-Faktur, the national e-invoicing system of the
// Ministry of Finance): the Faktura document of the logical structure FA(3)
// of 25 June 2025, which a Polish seller issues in the KSeF. It also reads
// and writes the VAT RR invoice of the logical structure FA_RR(1) of
// 6 March 2026, which a VAT taxpayer issues in the KSeF for the
// agricultural products it buys from a flat-rate farmer (see FA_RR(1)
// below).
//
// FA(3) is not a syntax of EN 16931: it is the national format of the
// Polish invoice, whose data differ from those of EN 16931 (totals by group
// of VAT rates, annotations on the VAT procedures, amounts in zlotys of an
// invoice in another currency, corrections that give the state before and
// after). Parse turns an invoice FA(3) into an invoice.Invoice, the model of
// packages cii and ubl, following the mapping below: the data that
// EN 16931 carries goes to the EN 16931 fields, the rest to the national
// blocks of the model (see invoice.Poland), so that the invoice can be
// written in UBL or CII and validated against the EN 16931 rules,
// cii.Marshal and ubl.Marshal reporting the Polish data as lost in strict
// mode. Marshal writes an invoice.Invoice as an invoice FA(3), from its
// national blocks and its EN 16931 fields, so that an invoice read from
// UBL or CII can be issued in the KSeF; an invoice of kind VAT_RR or
// KOR_VAT_RR (invoice.Poland.Kind) as a VAT RR invoice FA_RR(1).
//
// Reading is tolerant: any namespace prefix is accepted (the namespace is
// checked), values are trimmed, a value that cannot be read is reported as
// an Issue while the rest of the document is still read, and the elements
// that the model does not carry are kept as extensions (see
// invoice.Extension), which Marshal writes back where the schema places
// them.
//
// The package also builds, reads and checks the QR codes that a
// visualization of an invoice carries (see the section QR codes below).
//
// Nothing is sent to the KSeF: its API (the sessions, the tokens and the
// encryption of the invoices sent), the KSeF number that it assigns and the
// JPK files are outside the package.
//
// # Mapping
//
// The Ministry of Finance publishes no mapping between FA(3) and EN 16931;
// the package follows the information brochure on the logical structure
// FA(3) for the meaning of each element. The main correspondences, by the
// local names of the elements:
//
//   - BT-1 Invoice number: P_2. BT-2 Issue date: P_1; its place (P_1M),
//     the date and time of generation (DataWytworzeniaFa) and the system
//     that generated the invoice (SystemInfo) go to the national block.
//   - BT-3 Invoice type code: RodzajFaktury, kept in the national block.
//     VAT, ROZ (settlement of advances) and UPR (simplified) are 380, 389
//     with the self-billing annotation (P_17); ZAL (advance) is 386; KOR,
//     KOR_ZAL and KOR_ROZ (corrections) are 384. Marshal writes the kind
//     of the national block, else KOR for 384 and for a credit note (381
//     and the other codes of invoice.IsCreditNoteType), whose quantities
//     and amounts it writes negative, as FA(3) writes a reduction; ZAL for
//     386, VAT for the others.
//   - BG-3 Preceding invoice reference: DaneFaKorygowanej of a correction.
//     BT-25 NrFaKorygowanej, BT-26 DataWystFaKorygowanej; its KSeF number
//     (NrKSeFFaKorygowanej) goes to the national block of the reference.
//     The reason and type of the correction, the period of a discount and
//     the corrected number (PrzyczynaKorekty, TypKorekty,
//     OkresFaKorygowanej, NrFaKorygowany) go to the national block.
//   - BT-5 Invoice currency code: KodWaluty. BT-6 VAT accounting currency
//     and BT-111 VAT total in accounting currency: PLN and the sum of the
//     VAT amounts in zlotys (P_14_xW) of an invoice in another currency,
//     each of which stays in the national block of its VAT breakdown. The
//     exchange rates of the lines and of an advance (KursWaluty,
//     KursWalutyZ) go to the national blocks.
//   - BT-72 Actual delivery date: P_6. BG-14 Invoicing period: OkresFa
//     (P_6_Od, P_6_Do). The date of supply of a line (P_6A) is the line
//     delivery date of the model, a term of the EXTENDED profile.
//   - BT-12 Contract reference, BT-13 Purchase order reference: the first
//     NrUmowy and NrZamowienia of WarunkiTransakcji. BT-16 Despatch advice
//     reference: the first WZ. The others, and their dates, stay as
//     extensions.
//   - BG-4 Seller: Podmiot1. BT-27 Nazwa. BT-32 Seller tax registration
//     identifier: NIP. BT-31 Seller VAT identifier: PrefiksPodatnika
//     followed by the NIP; Marshal writes the NIP of BT-32, else that of
//     BT-31 without its prefix PL. BT-29 Seller identifier: GLN (scheme
//     0088). BG-5 Seller postal address: Adres. BG-6 Seller contact: the
//     first DaneKontaktowe (Telefon BT-42, Email BT-43). The EORI number
//     and the status of the seller (StatusInfoPodatnika) go to the national
//     block, the correspondence address (AdresKoresp) and the other
//     contacts stay as extensions.
//   - BG-7 Buyer: Podmiot2. BT-44 Nazwa. Its NIP goes to its tax
//     registration identifier, as that of the seller; BT-48 Buyer VAT
//     identifier: KodUE followed by NrVatUE; BT-46 Buyer identifier: NrID,
//     the tax identifier of a buyer outside the Union, whose country
//     (KodKraju) goes to the national block, or the GLN. A buyer without
//     identifier (BrakID), the customer number (NrKlienta), the buyer
//     identifier of a correction (IDNabywcy) and the indicators of a local
//     government unit (JST) and of a member of a VAT group (GV) go to the
//     national block.
//   - BG-10 Payee: the Podmiot3 whose role (Rola) is 1, the factor,
//     identified by a NIP, an EU VAT number or another identifier as the
//     buyer. Marshal writes the payee as a Podmiot3 of role 1. The other
//     third parties (Podmiot3), the authorized party (PodmiotUpowazniony)
//     and the attachment (Zalacznik) stay as extensions.
//   - The addresses: AdresL1 is BT-35, AdresL2 BT-36, KodKraju the country
//     code. Marshal writes BT-35 as AdresL1 and joins the second and third
//     lines, the postal code with the city and the country subdivision in
//     AdresL2.
//   - BG-25 Invoice line: FaWiersz. BT-126 NrWierszaFa, BT-153 P_7, BT-155
//     Indeks, BT-157 GTIN (scheme 0160), BT-129 P_8B, BT-130 P_8A (szt.
//     H87, kg KGM, godz. HUR, usł. E48, kpl. SET, op. PK and the other
//     usual units; any other text stays in the national block, without a
//     unit code), BT-146 P_9A, BT-131 P_11, BG-27 the discount P_10 (reason
//     code 95). The price and amount with VAT and the VAT of the line (P_9B,
//     P_11A, P_11Vat) go to the national block; when the line gives no net
//     price or amount, they are derived from those with VAT and the rate.
//     The classification codes (PKWiU, CN, PKOB), the UUID of the line, the
//     excise duty, the group of goods and services (GTU), the procedure, the
//     annex 15 indicator and the line of the state before a correction
//     (StanPrzed, read with its quantity and amounts negated so that the
//     lines add up to the totals) go to the national block of the line.
//   - BT-151, BT-152 Line VAT category code and rate: P_12. 23, 22, 8, 7, 5,
//     4 and 3 are the standard rate (S); 0 KR zero rated (Z); 0 WDT an
//     intra-Community supply (K); 0 EX an export (G); zw exempt (E); oo the
//     domestic reverse charge (AE); np I out of scope (O); np II a service
//     taxed in another member state, where the buyer accounts for the VAT
//     (AE, the code staying in the national block). P_12_XII, the rate of
//     another member state under the one-stop shop procedure, is the
//     standard rate. A line under the margin scheme, without rate, is
//     exempt (E).
//   - BG-23 VAT breakdown: the totals by group, P_13_x (BT-116) and P_14_x
//     (BT-117). Groups 1 to 4 are the standard rate, the rate of their
//     lines, else 23, 8, 5 and 4; group 5 the one-stop shop (S); 6_1 zero
//     rated (Z); 6_2 the intra-Community supplies (K, VATEX-EU-IC); 6_3 the
//     exports (G, VATEX-EU-G); 7 exempt (E, whose reason, BT-120, is the
//     legal basis of the exemption); 8 out of scope (O, VATEX-EU-O); 9 the
//     services taxed in another member state and 10 the domestic reverse
//     charge (AE, VATEX-EU-AE); 11 the margin scheme (E, VATEX-EU-D, -F, -I
//     or -J for travel agents, second-hand goods, works of art and
//     antiques). The group stays in the national block when the category
//     and rate do not give it.
//   - BG-22 Document totals: BT-112 P_15. BT-106 is the sum of the line net
//     amounts, BT-109 and BT-110 the sums of the VAT breakdown. BT-113
//     Paid amount: P_15 when the invoice is paid (Zaplacono), whose date
//     (DataZaplaty) goes to the national block; BT-115 is the rest.
//   - BG-16 Payment instructions: BT-81 the form of payment
//     (FormaPlatnosci): cash 10, card 48, cheque 20, credit transfer 30,
//     mobile 68; voucher and credit ZZZ, kept in the national block; another
//     form (PlatnoscInna) ZZZ with its description as BT-82. Each bank
//     account (RachunekBankowy) is a payment means: BT-84 NrRB (an IBAN, or
//     an account number kept as a proprietary identifier), BT-86 SWIFT.
//     BT-9 Payment due date: Termin of each TerminPlatnosci.
//   - BG-1 Invoice note: StopkaFaktury of each Informacje of the footer
//     (Stopka), three at most.
//   - The annotations (Adnotacje): cash accounting (P_16), self-billing
//     (P_17), reverse charge (P_18), split payment (P_18A), simplified
//     triangular procedure (P_23), the exemption (Zwolnienie) and the margin
//     scheme (PMarzy) go to the national block. Marshal writes each
//     indicator from the national block or derives it: P_17 for a
//     self-billed invoice (389), P_18 for a domestic reverse charge, the
//     exemption from the reason of the exempt VAT breakdown, the margin
//     scheme from its exemption reason code.
//
// The registers of the footer (Rejestry), the additional descriptions
// (DodatkowyOpis), the partial payments, the discount for early payment
// (Skonto), the accounts of the factor, the conditions of the transaction
// other than the first contract and order (transport, delivery terms,
// batches…), the order of an advance invoice (Zamowienie), the settlement
// (Rozliczenie), the advances (ZaliczkaCzesciowa, FakturaZaliczkowa), the
// new means of transport and the data of the parties of a correction
// (Podmiot1K, Podmiot2K) stay as extensions.
//
// # FA_RR(1)
//
// A VAT RR invoice (faktura VAT RR, art. 116 of the VAT law) is issued by
// the buyer, a VAT taxpayer, for the products it buys from a flat-rate
// farmer, who does not charge VAT: the buyer pays the farmer a flat-rate
// refund of VAT (zryczałtowany zwrot podatku) of 6.5 or 7 % of the net
// amount, which it deducts. The ministry publishes no mapping to EN 16931
// either; the package maps it as a self-billed invoice whose seller is the
// farmer and whose VAT is the refund, and follows the documentation of the
// schema for the meaning of each element:
//
//   - BT-3: RodzajFaktury, kept in the national block. VAT_RR is 389, a
//     self-billed invoice, since the buyer issues it; KOR_VAT_RR, its
//     correction, is 384, with the correction block of FA(3) (BG-3 and
//     the national block). Marshal writes FA_RR(1) for these two kinds
//     only.
//   - BT-1 P_4C, BT-2 P_4B, its place P_1M, BT-72 P_4A; the date of
//     purchase of a line (P_4AA) is its line delivery date.
//   - BG-4 Seller: the farmer (Podmiot1, dostawca). BT-27 Nazwa, BT-32 its
//     NIP, BT-29 its number at the buyer (NrKontrahenta) without scheme,
//     BG-5 Adres, BG-6 the first DaneKontaktowe.
//   - BG-7 Buyer: the issuer (Podmiot2, nabywca). BT-44 Nazwa, its NIP as
//     its tax registration identifier, BG-8 Adres, BG-9 the first
//     DaneKontaktowe; its status (StatusInfoPodatnika) goes to the national
//     block of the party.
//   - BG-25 Invoice line: FakturaRRWiersz. BT-126 NrWierszaFa, BT-153 P_5,
//     BT-154 the grade or kind of the product (P_6C), BT-157 GTIN, BT-129
//     P_6B, BT-130 P_6A (the units of FA(3)), BT-146 P_7, BT-131 P_8. The
//     rate of the refund (P_9) is the VAT rate of the line, of category S;
//     the refund of the line (P_10) and the amount with the refund (P_11)
//     go to the national block of the line, which Marshal derives from the
//     net amount and the rate when they are not set. The UUID, PKWiU and CN
//     codes, the exchange rate and the line of the state before a
//     correction (StanPrzed, read negated) go to the national block, as in
//     FA(3).
//   - BG-23 VAT breakdown: category S at the rate of the lines, whose
//     taxable amount (BT-116) and VAT (BT-117) are the total net amount
//     (P_11_1) and the total refund (P_11_2); the sums of the lines of each
//     rate when the lines have both rates.
//   - BG-22 Document totals: BT-109 P_11_1, BT-110 P_11_2, BT-112 and
//     BT-115 P_12_1; BT-106 is the sum of the line net amounts. BT-6 and
//     BT-111: PLN and the refund in zlotys (P_11_2W) of an invoice in
//     another currency.
//   - BG-16 Payment instructions: a credit transfer (FormaPlatnosci 1,
//     the only form of FA_RR(1)) is 30; another form (PlatnoscInna) is ZZZ
//     with its description. Each account of the farmer (RachunekBankowy1)
//     is a payment means: BT-84 NrRB, BT-86 SWIFT.
//   - The footer (Stopka) is that of FA(3): BG-1 StopkaFaktury.
//
// The amount due in words (P_12_2), the totals in zlotys other than the
// refund (P_11_1W, P_12_1W), the documents of the payment
// (DokumentZaplaty), the additional descriptions (DodatkowyOpis), the
// settlement (Rozliczenie), the third parties (Podmiot3), the
// correspondence addresses (AdresKoresp), the accounts of the buyer
// (RachunekBankowy2), the payment identifier and link of the KSeF (IPKSeF,
// LinkDoPlatnosci) and the data of the parties of a correction (Podmiot1K,
// Podmiot2K) stay as extensions. P_12_2 is required: without an
// extension, Marshal writes the amount due in Polish words, the hundredths
// in digits over 100, followed by the declined word złoty, or by the code
// of another currency: "trzy tysiące czterdzieści dziewięć złotych 50/100".
//
// # Losses
//
// From FA(3) to EN 16931, the national blocks and the extensions keep
// everything that Parse reads, and Marshal writes it back: the examples of
// the ministry, read, written and read again, give the same invoice.
// Written in UBL or CII, the invoice loses its national blocks and its
// extensions, which cii.Marshal and ubl.Marshal report in strict mode.
//
// From EN 16931 to FA(3), Marshal omits, or reports by a *LossError with
// MarshalOptions.Strict, what FA(3) cannot carry: the type codes other than
// 380, 384, 386 and 389 (credit notes included, BT-3), the tax point date
// and code (BT-7, BT-8), a VAT accounting currency other than PLN (BT-6,
// BT-111), the buyer reference (BT-10), the project, sales order,
// receiving advice, tender and invoiced object references (BT-11, BT-14,
// BT-15, BT-17, BT-18), the buyer accounting reference (BT-19), the
// business process (BT-23), the note subjects (BT-21), the additional
// documents (BG-24), the invoicing period of an invoice that has a
// delivery date (BG-14), the trading names, legal registrations,
// additional legal information and electronic addresses of the parties
// (BT-28, BT-30, BT-33, BT-34, BT-45, BT-47, BT-49), a VAT identifier that
// is not that of the NIP (BT-31), the contact persons (BT-41, BT-56), the
// seller tax representative (BG-11), the delivery information (BG-13), the
// payment means texts and the codes after the first (BT-82, BT-81), the
// payment means without account after the first (BG-16), the account
// names (BT-85), the cards (BG-18), the direct debits (BT-89 to BT-91),
// the remittance information (BT-83), the payment terms text (BT-20), the
// rounding amount (BT-114), the document level allowances and charges
// (BG-20, BG-21), the charges collected on behalf of a third party (BG-34),
// the line notes, object identifiers, order line references and accounting
// references (BT-127, BT-128, BT-132, BT-133), the line periods (BG-26),
// the gross price, its discount and its base quantity (BT-147 to BT-150),
// the line charges and the reasons of the line allowances (BG-28, BT-139),
// the item descriptions, buyer identifiers, classifications, countries of
// origin and attributes (BT-154, BT-156, BT-158, BT-159, BG-32), the data
// of the EXTENDED profile, the national blocks of other countries and the
// extensions that the schema does not place.
//
// From EN 16931 to FA_RR(1), Marshal also omits, or reports, what FA_RR(1)
// cannot carry and FA(3) can: the type codes other than 384 and 389
// (BT-3), the VAT categories other than S and the rates other than 6.5
// and 7 (BT-118, BT-119, BT-151), the exemption reasons (BT-120, BT-121),
// the payee (BG-10), the payment terms (BT-9, BT-20), the forms of payment
// other than a credit transfer (BT-81, written as another form), the
// contract, order and despatch advice references (BT-12, BT-13, BT-16),
// the invoicing period (BG-14), the line allowances (BG-27), the VAT
// identifier of a party when it is not that of its NIP (BT-31, BT-48), the
// identifiers of the buyer and the national data of FA(3) (the
// annotations, the exemption, the margin scheme, the groups of the totals,
// the codes of the lines).
//
// # Limits
//
// FA(3) gives the NIP of the seller, its VAT identifier only with the
// optional prefix (PrefiksPodatnika): an invoice read from it whose seller
// has no prefix breaks BR-CO-26 once written in UBL or CII. An
// intra-Community supply gives no country of delivery: it breaks BR-IC-12.
// An advance invoice (ZAL) may have no lines, which breaks BR-16, and the
// lines of a settlement invoice (ROZ) give the whole order while its totals
// deduct the advances, which breaks BR-CO-13. A group of the totals holds a
// single rate: when its lines have two (23 and 22 %), the breakdown takes
// the first. The net amounts derived from the amounts with VAT may differ
// from the totals by a rounding. The settlement (Rozliczenie) does not
// change the amount due (BT-115), and the partial payments do not change
// the paid amount (BT-113).
//
// The farmer of a VAT RR invoice has a NIP but no VAT identifier: written
// in UBL or CII, an invoice without the number of the farmer at the buyer
// (NrKontrahenta, its identifier BT-29) breaks BR-CO-26. The refund is
// mapped as VAT of category S, which the EN 16931 rules check as such: its
// amount must be the rate applied to the net amount. The amount in words
// that Marshal writes is that of the amount due, without checking an
// amount in words read, which it writes back as read.
//
// Marshal writes a document even when a value that the schema requires is
// missing from the invoice (the NIP of the seller, a rate that FA(3) does
// not have): validate.XML checks the invoice against the schema and
// reports it, with the content rules of the brochure of the ministry that
// the data of the invoice decide (KSF-03 to KSF-20: the third parties, the
// total of each VAT rate, the flags of the VAT procedures, the corrected
// invoice, the settlement, the payments and the order of an advance
// invoice). The content rules of the brochure of the ministry on FA_RR(1)
// are not checked: validate.XML checks a VAT RR invoice against its schema
// only. The checks of the
// KSeF on reception (the authorization of the sender, the uniqueness of
// the invoice, the business validations of the ministry) are not run.
//
// # QR codes
//
// A visualization of an invoice of the KSeF, a PDF or a print, carries QR
// codes whose addresses lead to the service of verification of the KSeF.
// The code I (InvoiceQR, NewInvoiceQR) lets anyone check that the invoice
// is in the KSeF and unchanged, and download it: it holds the NIP of the
// seller, the issue date and the SHA-256 of the file of the invoice.
// NewInvoiceQR refuses a VAT RR invoice FA_RR(1): the documentation of the
// KSeF describes the code I with the issue date P_1 of FA(3) only, which
// FA_RR(1) does not have. An invoice issued offline, before it reaches the
// KSeF, also carries the code II (CertificateQR), which lets anyone check
// that the issuer holds a KSeF certificate and the right to issue the
// invoice: it holds the context of the issuer, the serial number of its
// certificate and a signature by its private key, in RSASSA-PSS or ECDSA
// P-256 (Sign, Verify). The symbols are encoded at error correction level
// M, the level of the client of the ministry, which the documentation does
// not name. What only the KSeF knows is not checked: that the invoice was
// received, that the certificate is a valid KSeF certificate and that its
// holder has the right to issue in the context.
//
// # Sources
//
// The schemas are those of the Ministry of Finance: the logical structures
// FA(3) (schemat_FA(3)_v1-0E.xsd, crd.gov.pl/wzor/2025/06/25/13775) and
// FA_RR(1) (schemat_FA_RR(1)_v1-1E.xsd, crd.gov.pl/wzor/2026/03/06/14189)
// and the domain types they import (StrukturyDanych, ElementarneTypyDanych
// and KodyKrajow v10-0E), from the repository github.com/CIRFMF/ksef-docs
// (commit dc1b4a2) under the MIT licence, compiled into the package by go
// generate in internal/schema (their SHA-256 is checked). The meaning of
// the elements follows the information brochure of the ministry,
// « Broszura informacyjna dotycząca struktury logicznej FA(3) » of
// September 2025. The example invoice of the PDF generator of the ministry
// (github.com/CIRFMF/ksef-pdf-generator, MIT licence) is copied into
// testdata with its licence, with fictitious invoices FA(3) and FA_RR(1);
// the tests read the
// examples of the ministry (« Przykładowe pliki dla struktury logicznej
// e-Faktury FA(3) », gov.pl) from the directory named by FX_KSEF (see
// conformance/fetch.sh).
//
// The QR codes follow the documentation of the ministry, « Kody
// weryfikujące QR » of 21 August 2025 (kody-qr.md of the same repository,
// commit dc1b4a2), whose two examples are tested; the identifiers of the
// contexts follow the patterns of its authentication schema
// (schemat_auth_v2-1.xsd), and the error correction level the client of
// the ministry (github.com/CIRFMF/ksef-client-csharp, MIT licence,
// QrCodeService: QRCoder at its default level, M).
package ksef
