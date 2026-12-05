// Package al checks the requirements that the Albanian electronic invoice
// adds to EN 16931.
//
// Under law 87/2019 "on the invoice and the turnover monitoring system",
// the electronic invoice is exchanged through the central invoice platform
// (CIS) of the General Directorate of Taxes (Drejtoria e Përgjithshme e
// Tatimeve, DPT), after the fiscalisation of the invoice, which precedes
// its exchange (article 13 of the instruction below). Instruction no. 20 of
// 1 June 2020 of the Minister of Finance and Economy "on the basic and
// technical elements, the issue and the exchange of electronic invoices and
// accompanying invoices" (Fletorja Zyrtare no. 103 of 4 June 2020, file
// published by the DPT at
// https://tatime.gov.al/wp-content/uploads/2026/01/UDHEZIM-Nr.-20-date-1.6.2020-PER-ELEMENTET-BAZE-DHE-TEKNIKE-LESHIMIN-DHE-SHKEMBIMIN-E-FATURAVE-ELEKTRONIKE-DHE-FATURAVE-SHOQERUESE.pdf,
// SHA-256 7f2ced5dac54a5625173348eef36560fdd328fb89cf3ba94524f61f453010aaf)
// requires an invoice that complies with EN 16931 (article 2), in UBL 2.1
// or CII D16B, and lists in its article 4 the elements it shall contain,
// each tied to a business term. The DPT details them in its base
// specification, "European standard EN 16931 – Specification of basic
// e-invoice usage – ISO/IEC 19845:2015 (UBL 2.1)" (English version, file of
// 29 June 2020), which gives the specification identifier
// urn:cen.eu:en16931:2017#compliant#urn:akshi.al:2019:1.0 (BT-24, see
// SpecificationID; an invoice may also give urn:cen.eu:en16931:2017) and
// the business processes P1 to P12 (BT-23). Since the redesign of
// tatime.gov.al in October 2026, the page of the fiscalisation still lists
// it, but its files (and those of the specifications of the e-invoice
// service) answer 404: the base specification is read from a copy in the
// public repository github.com/mariksel/Fiscalization-project (commit
// 760ec8b of 2 February 2021, SHA-256
// 83372b887eb18a9e9ca03d44e07f996345093e97bd689deee57518b13d79498f), with
// the technical specification of the e-invoice service, version 3 (January
// 2021, SHA-256
// 294da7be2e6ae4c99c8ebb301011627f20249d5eae605789282025b72c8c6446), whose
// annex 6 maps the business terms of the invoice to the fields of the
// fiscalisation message. The technical specification of the fiscalisation
// service, version 9 (May 2021, still served by the DPT, SHA-256
// 4b56ff66a60e8e833b47079d1cd5cb1534b08e9365bc3be6d096298404c37f97), gives
// the format of the NUIS and of the invoice number.
//
// The base specification is a translation of the Croatian one: it states
// the rules of EN 16931 only, without rule identifiers of its own, and its
// examples keep Croatian data (HRK, eleven-digit tax numbers, the labels
// JIR and ZKI of the Croatian fiscalisation). The rules of this package
// restate what instruction no. 20 and the specifications require beyond
// EN 16931; their identifiers (AL-*) are specific to the package:
//
//   - AL-01: the business process type (BT-23), article 4(1)(q);
//   - AL-02, a warning: BT-23 is one of P1 to P12, which the base
//     specification recommends (chapter 3.2 and BT-23);
//   - AL-03: the invoice number (BT-1) is the one of the fiscalisation,
//     the ordinal number of the invoice and the year of issue (InvNum,
//     section 3.7.1.11 of the fiscalisation service), as annex 6 maps BT-1
//     to it and the e-invoice service requires the data of the
//     fiscalisation message (functional specification, version 2, 3.2);
//   - AL-04, AL-05: the seller identifier (BT-29) and electronic address
//     (BT-34), article 4(1)(d) and (s);
//   - AL-06: the buyer identifier (BT-46), article 4(1)(g), required when
//     the buyer is a taxpayer or a legal person: an error when the invoice
//     gives a buyer VAT identifier (BT-48) or legal registration identifier
//     (BT-47), a warning otherwise;
//   - AL-07: the buyer electronic address (BT-49), article 4(1)(t);
//   - AL-08: the payment instructions (BG-16), article 4(1)(n);
//   - AL-09: invoice notes (BG-1), which carry the time of issue, the
//     operator code, the business unit code, the NIVF (FIC) and the NSLF
//     (IIC), article 4(1)(b), (h), (i), (o) and (p) and annex 6;
//   - AL-10: a self-billed invoice (BT-3 = 389, 261 or 527) has a note with
//     the text "Vetëfaturim", article 4(3)(h);
//   - AL-11: an Albanian VAT identifier (BT-31, BT-48, BT-63) is AL
//     followed by the NUIS, one letter, eight digits, one letter (annex 6,
//     BT-31, and the type NUISSType of the fiscalisation service).
//
// Not checked, as the texts fix no syntax for them, contradict each other
// or depend on facts the invoice does not tell:
//
//   - the content of the notes: the base specification gives the
//     fiscalisation data as free notes, with examples only, so their
//     presence is checked (AL-09), not their labels nor their values; the
//     same holds for the exchange rate of an invoice in a currency other
//     than ALL (article 4(1)(m));
//   - the format of BT-29, BT-46 and of the electronic addresses: the
//     examples of the base specification give "9923:" followed by eleven
//     digits, a Croatian tax number, not a NUIS;
//   - the texts of article 4(2) that depend on the regime of the supply
//     (payment in advance, margin schemes, article 153 of the VAT law), or
//     that the texts give in contradictory places (bad debt: a reference
//     to the NIVF in the notes for the instruction, to the IIC in BT-25 for
//     annex 6); reverse charge is told by the VAT category code AE, which
//     EN 16931 checks;
//   - the conditions (i) to (iv) of article 4(1)(g) when the invoice gives
//     no identifier of the buyer: AL-06 is then a warning.
//
// The rules run on the CII view of a UBL invoice and locate their findings
// in the UBL document. The fiscalisation, the signature of the invoice and
// its exchange through the CIS are outside the package.
package al
