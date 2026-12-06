// Package eslog reads and writes Slovenian e-invoices in e-SLOG 2.0, the
// national standard of the Chamber of Commerce and Industry of Slovenia
// (GZS) and its e-commerce section ePOS: the XML form of the EDIFACT
// message INVOIC D01B, whose root is Invoice in the namespace
// urn:eslog:2.00 and which version 2.0 aligns on EN 16931. The package
// follows the documentation of August 2020 (part 1, the message and its
// national extensions; part 2, annex A, the correspondence with the business
// terms of EN 16931) and the schema eSLOG20_INVOIC_v200.xsd.
//
// e-SLOG is one of the formats that the Slovenian law on the exchange of
// electronic invoices and other electronic documents (ZIERDED, Uradni list
// RS 85/2025, in force since 6 December 2025) admits, with the syntaxes of
// EN 16931 (UBL and CII, packages ubl and cii): from 1 January 2028, the
// businesses established in Slovenia exchange their domestic invoices in
// one of them. The public administrations receive e-SLOG and EN 16931
// invoices through the single entry point of the Public Payments
// Administration (UJP) or Peppol (regulation of the minister of finance,
// Uradni list RS 2010/2026, in force from 8 December 2026).
//
// Parse turns an invoice into an invoice.Invoice, the model of packages cii
// and ubl, so that an invoice read from e-SLOG can be written in the other
// syntaxes, and validated against the EN 16931 rules once written in UBL or
// CII. The data that EN 16931 carries goes to the EN 16931 fields, as annex
// A maps it and as the list below gives it; the national extensions (the
// national business terms NBT and groups NBG of chapter 7 of part 1) go to
// the national blocks of the model (see invoice.Slovenia and
// invoice.SloveniaLine), so that cii.Marshal or ubl.Marshal write the
// invoice read, reporting the national data as lost in strict mode. Reading
// is tolerant: values are trimmed, segments are recognized in any order, a
// value that cannot be read is reported as an Issue while the rest of the
// invoice is still read, and the segments and elements that the model does
// not carry are kept as extensions (see invoice.Extension).
//
// Marshal writes an invoice as an e-SLOG 2.0 document, in the order of the
// schema, from its national blocks and its EN 16931 fields. The EN 16931
// data that e-SLOG cannot carry is dropped, or reported by a *LossError
// when MarshalOptions.Strict is set. An invoice read from a document that
// Marshal wrote is written back as it was.
//
// # Mapping
//
// e-SLOG names its elements after EDIFACT: segments S_ (S_DTM, S_RFF…),
// groups G_SG (G_SG26, a line), composites C_ and data elements D_, whose
// meaning is given by a qualifier (the D_2005 of a date, the D_1153 of a
// reference, the D_4451 of a free text, the D_3035 of a party…). The main
// correspondences, by segment and qualifier:
//
//   - S_UNH: the reference of the message (D_0062), the invoice number cut
//     to 14 characters, or Slovenia.MessageReference when it is another
//     one. S_BGM: BT-3 Invoice type code (D_1001) and BT-1 Invoice number
//     (D_1004).
//   - S_DTM of the invoice: BT-2 Issue date (137), BT-7 VAT point date
//     (131), BT-8 its code (3, 35 or 432 without date, converted to and from
//     the UNTDID 2475 codes of the model: 5, 29 and 72), BT-72 Actual
//     delivery date (35 with a date), BG-14 Invoicing period (167 and 168).
//   - S_FTX of the invoice, by subject: BT-20 Payment terms (AAB), BT-33
//     Seller additional legal information (REG), BT-23 Business process and
//     BT-24 Specification identifier (DOC, the code and the text), BT-82
//     Payment means text (AAT), BT-120 and BT-121 VAT exemption reason and
//     its code (AGM), BT-83 Remittance information (PMD), the fiscal data of
//     the invoice (TXD, NBG-02), the payment method (PAI, NBT-041) and the
//     purpose of the payment (ALQ, NBT-042). A free text of another subject
//     is an invoice note (BG-1), its subject the subject code (BT-21), GEN
//     giving none.
//   - G_SG1, the references of the invoice: BT-11 Project (AEP), BT-12
//     Contract (CT), BT-13 Purchase order (ON), BT-14 Sales order (VN),
//     BT-15 Receiving advice (ALO), BT-16 Despatch advice (AAK), BT-17
//     Tender or lot (GC), BG-3 Preceding invoice (OI, with its date, S_DTM
//     384), BT-83 Remittance information (PQ); a reference of another
//     qualifier is BT-18 Invoiced object identifier, the qualifier its
//     scheme (BT-18-1). BT-17 and BT-18 are additional documents (BG-24) of
//     type 50 and 130, as UBL carries them.
//   - G_SG2, the parties, by the function of their S_NAD: BG-4 Seller (SE),
//     BG-7 Buyer (BY), BG-10 Payee (PE), BG-11 Seller tax representative
//     (LC), BG-13 Deliver to (DP). Of S_NAD: the identifier and its scheme
//     (C_C082, BT-29, BT-46, BT-60, BT-71), the name and the trading name
//     (C_C080, BT-27 and BT-28, BT-44 and BT-45…) and the address (C_C059,
//     D_3164, C_C819, D_3251, D_3207: BG-5, BG-8, BG-12, BG-15). Of G_SG3:
//     the legal registration identifier (BT-30, BT-47, BT-61), VA the VAT
//     identifier (BT-31, BT-48, BT-63), AHP the tax registration identifier
//     of the seller (BT-32) and the tax number of the buyer (NBT-013), and
//     for the buyer CR BT-10 Buyer reference, AOU BT-19 Buyer accounting
//     reference, AVS BT-89 Mandate reference and AII BT-90 Bank assigned
//     creditor identifier. Of G_SG5: the electronic address (S_CTA IC, the
//     identifier and the scheme of its S_COM: BT-34, BT-49) and the contact
//     of the seller (SU, BG-6) and of the buyer (PD, BG-9), whose S_COM give
//     the telephone (TE) and the e-mail (EM).
//   - S_FII, the accounts: of the seller (RB) the payment accounts (BG-17:
//     the account, an IBAN or another identifier, its name and the BIC); of
//     the buyer the payment card (PB, BG-18), the debited account (BI,
//     BT-91) and the receiving account of the national extension (BB,
//     NBG-01).
//   - G_SG7: BT-5 Invoice currency (S_CUX 2) and BT-6 VAT accounting
//     currency (6). G_SG8: BT-9 Payment due date (S_DTM 13) and BT-81
//     Payment means type code (S_PAI).
//   - G_SG16, the document allowances and charges (BG-20, BG-21): S_ALC
//     (A or C, the reason and its code), the percentage (G_SG19), the
//     amount and the base amount (G_SG20, MOA 204 or 23 and 25) and the VAT
//     (G_SG22).
//   - G_SG26, an invoice line (BG-25): BT-126 Line identifier and BT-157
//     Item standard identifier (S_LIN), BT-155 and BT-156 Item seller's and
//     buyer's identifiers (S_PIA 5, SA and IN), BT-158 Item classification
//     (S_PIA 1), BT-153 Item name and BT-154 Item description (S_IMD F and
//     A), BT-129 and BT-130 Invoiced quantity and its unit (S_QTY 47),
//     BT-159 Item country of origin (S_ALI), BG-26 Line period (S_DTM 167
//     and 168), BT-127 Line note (S_FTX ACB), BG-32 Item attributes (S_FTX
//     ACF, the name and the value), BT-131 Line net amount (G_SG27 MOA 203),
//     BT-146 Item net price and BT-148 Item gross price with their base
//     quantity (G_SG29, S_PRI AAA and AAB), BT-128 Line object identifier,
//     BT-132 Referenced purchase order line and BT-133 Line buyer accounting
//     reference (G_SG30), BT-151 and BT-152 Line VAT category and rate
//     (G_SG34), BT-147 Item price discount (G_SG39 with only MOA 509) and
//     BG-27, BG-28 Line allowances and charges (G_SG39). The national
//     extension of the line (NBG-03: G_SG27 MOA 38 and G_SG34 MOA 125 and
//     124) goes to Line.Slovenia.
//   - G_SG50, the document totals (BG-22): BT-106 (MOA 79), BT-107 (260),
//     BT-108 (259), BT-109 (389), BT-110 (176), BT-111 (2), BT-112 (388),
//     BT-113 (113), BT-114 (366) and BT-115 (9).
//   - G_SG52, the VAT breakdown (BG-23): S_TAX VAT, its rate and category
//     (BT-119, BT-118), MOA 125 and 124 (BT-116, BT-117). A G_SG52 whose tax
//     is OTH is the reverse charge of article 76a of ZDDV-1 (NBG-05).
//
// The signature of the invoice (ds:Signature, which e-SLOG allows after
// M_INVOIC) is kept as an extension: the package does not verify it.
//
// # Choices
//
// Annex A leaves some correspondences open, or gives them in a way that the
// model cannot follow; the package decides as follows.
//
//   - A free text has five lines (D_4440 to D_4440_5) of at most 512
//     characters. Parse joins them with newlines, except after a line of 512
//     characters, which the next one continues; Marshal cuts a text at its
//     newlines and every 512 characters, drops the empty lines, and reports
//     the text as lost beyond five lines. The name and the description of
//     an item have two parts of 256 characters (D_7008 and D_7008_2), joined
//     without separator.
//   - The subjects that e-SLOG gives a meaning of its own (AAB, REG, DOC,
//     AAT, AGM, PMD, TXD, PAI, ALQ) cannot be the subject of a note: Marshal
//     writes such a note with the subject GEN, and reports BT-21 as lost.
//   - The remittance information (BT-83) goes to the reference PQ, of at
//     most 70 characters, a longer one to the free text PMD. Parse reads PMD
//     when there is no PQ, and keeps as an extension a PMD that gives
//     another value.
//   - The exemption reasons (S_FTX AGM) are those of the invoice, not of a
//     VAT breakdown: Parse gives them, in their order, to the VAT breakdowns
//     whose category is not S, and keeps those left over as extensions.
//     Marshal writes them in that order, and reports BT-120 as lost when a
//     reason cannot read back to its breakdown.
//   - The scheme of an invoiced object identifier (BT-18-1) is the
//     qualifier of its reference, ATS when it has none; that of a line
//     object identifier (BT-128-1) the qualifier of its G_SG30, AVE when it
//     has none. The scheme of a legal registration identifier is its
//     qualifier when it is a code of four digits of ISO/IEC 6523 (0199,
//     0088…), GN when it has none.
//   - The business process (BT-23) is a code of at most 17 characters
//     (D_4441, P1 to P12 in e-SLOG): Marshal does not write a longer one,
//     such as that of Peppol BIS, and reports BT-23 as lost. e-SLOG requires
//     the specification identifier (BT-24): Marshal writes that of the
//     profile of the invoice when it has none.
//   - The payment accounts of the seller after the first one, at most five,
//     share the payment means code of the first one (S_PAI of G_SG8).
//   - The amounts of the national extension of a line (NBG-03) and the
//     reverse charges (NBG-05) are read and written as the document gives
//     them: the package derives none of them.
//
// # Limits
//
// Marshal writes a document even when a value that the schema requires is
// missing from the invoice, or a value is longer than the schema admits:
// validate.XML checks an e-SLOG document against the schema
// eSLOG20_INVOIC_v200.xsd and reports it, but not the code lists nor the
// EN 16931 and national rules, which apply once the invoice is written in
// UBL or CII. The other messages of e-SLOG (orders, despatch advices,
// the delivery and content responses that the draft implementing
// regulation of ZIERDED provides), the verification of the signature,
// and the transmission of the invoices through UJP, the providers of
// e-routes (ponudniki e-poti) or Peppol are outside the package.
//
// The schema eSLOG20_INVOIC_v200.xsd is that of GZS, compiled into package
// internal/schema by go generate from the archive of the documentation
// published by ePOS (e-SLOG-2.0-08-2020-EN.zip, whose SHA-256 is checked).
// GZS allows the free use of its schemas for e-commerce but not the
// modification of their content: the schema and the examples of the
// documentation are not copied into this repository, the tests read them
// from the archive named by FX_ESLOG (see conformance/fetch.sh), and the
// test files of the package are fictitious.
package eslog
