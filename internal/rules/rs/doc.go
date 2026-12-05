// Package rs checks the requirements of the Serbian CIUS of EN 16931
// (CIUS-RS) and of its extension, which the electronic invoicing system of
// the Ministry of Finance (Sistem elektronskih faktura, SEF) applies to the
// invoices between Serbian taxable persons: mandatory in the public sector
// since 1 May 2022 and between businesses since 1 January 2023 (law on
// electronic invoicing, Zakon o elektronskom fakturisanju, Službeni glasnik
// RS 44/2021 and its amendments).
//
// # Sources
//
// The Ministry of Finance publishes on efaktura.gov.rs, in Serbian, the
// documents the rules of the package rewrite (read on 5 December 2026):
//
//   - the specification of the Serbian CIUS and of its extension,
//     "Спецификација српске CIUS и екстензије" of 22 August 2024 (file
//     spec-srbdt-ext-en16931-2024-08-22.1 - Copy (1).pdf, which reads
//     "Верзија од 06.06.2025.", SHA-256
//     235835269c5487562b8e93da3fef2de0e344fae13b307dab3f5dfe25e0e9b02f,
//     https://www.efaktura.gov.rs/extfile/en/5384/): the dictionary of the
//     business terms, with the cardinalities it restricts and its notes of
//     use, and the terms of the extension (BG-E1 to BG-E7, BT-E1 to
//     BT-E26);
//   - the VAT categories of the electronic invoices, "Пореске категорије за
//     електронске фактуре", version of 30 December 2022, in force from 1
//     January 2023 (https://www.efaktura.gov.rs/extfile/en/6294/), and the
//     codes of the exemption reasons by category, "Пореске категорије и
//     шифре од 1. септембра 2024." (https://www.efaktura.gov.rs/extfile/en/6287/);
//   - the documentation of the public API of the SEF of 31 July 2026
//     (https://www.efaktura.gov.rs/extfile/en/5376/), whose notes on the
//     import of a UBL document give the checks that version 3.14 of the SEF
//     added, with their error codes (InvoiceDeliveryDateMissing,
//     InvoicePeriodDescriptionCodeNotDefined,
//     InvoicePeriodDescriptionCodeNotNeeded), and which lists the other
//     error codes of the import.
//
// The ministry publishes neither a schematron nor a validator: its page on
// the validation of the UBL files points to the generic UBL 2.1 validator
// of ecosio, which checks the UBL schema only. The SEF publishes no XSD of
// the extension either. The documents carry no rule identifiers: the
// identifiers of the package (RS-*) are its own, and each rule cites the
// business term or the error code of the SEF it implements. The
// specification is identified by BT-24
// urn:cen.eu:en16931:2017#compliant#urn:mfin.gov.rs:srbdt:2022, followed by
// #conformant#urn:mfin.gov.rs:srbdtext:2022 when the invoice declares the
// extension (the note of the specification on BT-24 misspells "compliant").
//
// # Rules
//
// A requirement of the documents is an error; two of them, which the
// official examples of the SEF (version of 11 July 2025) do not meet, are
// warnings: the seller tax registration of scheme RS-VAT-STATUS (RS-20)
// and the buyer post code (RS-27).
//
//   - RS-01: the CIUS-RS is defined for the UBL 2.1 syntax only;
//   - RS-02: the specification identifier is one of the two above;
//   - RS-03: the type code is 380 (commercial invoice), 381 (credit note),
//     383 (debit note) or 386 (advance invoice);
//   - RS-04: the VAT point date (BT-7) is not used, the VAT point date code
//     (BT-8) replaces it;
//   - RS-05, RS-06: an invoice with a line at the standard rate (S) has the
//     VAT point date code 3, 35 or 432; a document without such a line has
//     none (SEF 3.14);
//   - RS-07: an advance invoice has its payment date in BT-9;
//   - RS-08, RS-09: the actual delivery date (BT-72) when BT-8 gives the
//     date of the supply (35) or the cash accounting (432 outside an
//     advance invoice), and on every invoice 380 (SEF 3.14);
//   - RS-10: the delivery date of an invoice and the payment date of an
//     advance invoice are not after the issue date (SEF 3.14);
//   - RS-11: a buyer reference (BT-10) that starts with JN-JBKJS: names the
//     public buyer that ran the procurement by the five digits of its
//     JBKJS;
//   - RS-12: a preceding invoice reference (BG-3) has its issue date (BT-26);
//   - RS-13: a credit or debit note refers to the invoices it corrects, or
//     gives the period of the invoices it corrects, not both;
//   - RS-14, RS-15: the JBKJS of a user of public funds, at most one per
//     party, is JBKJS: followed by five digits, without scheme;
//   - RS-16, RS-17: the legal registration identifier of a seller in
//     Serbia, of the buyer and of the payee, without scheme in Serbia: a
//     matični broj (eight digits) or a JMBG (thirteen digits);
//   - RS-18, RS-19: the VAT identifiers of the seller and of the buyer, RS
//     followed by the PIB (nine digits) or by a JMBG used as PIB;
//   - RS-20, RS-21: the VAT status of the seller, VAT or NO-VAT under the
//     tax scheme RS-VAT-STATUS (BT-32);
//   - RS-22 to RS-24: the electronic addresses of the seller and of the
//     buyer, of scheme 9948, are their PIB, the VAT identifier without RS;
//   - RS-25 to RS-28: the cities and post codes of the seller, of the buyer
//     and of the tax representative, and the VAT identifier of the latter;
//   - RS-29 to RS-32: the Serbian VAT categories (S, AE, Z, E, R, O, OE,
//     SS, N), the rate 10 or 20 of the categories S and AE (S10, S20, AE10,
//     AE20), the exemption reason codes of the ministry (PDV-RS-*) by
//     category, required for every category but S;
//   - RS-33, RS-34: an invoice in a currency other than RSD has its VAT in
//     RSD (BT-6) with a VAT breakdown in RSD (BG-E7 of the extension);
//   - RS-35: the first transfer of a new building is classified PDV-RS-OBJ
//     in the scheme GN (BT-158);
//   - RS-36: a remittance information (BT-83) that gives a model is written
//     "(modNN) reference";
//   - RS-37, RS-38: the advance invoices of the extension (BT-E1) are among
//     the preceding invoices, and the reduced total with VAT (BT-E13) is
//     the total with VAT less the paid amount.
//
// The rules run on the UBL document itself. A JMBG or a PIB has a check
// digit, whose algorithm none of these documents gives: only the number of
// digits is checked. What the SEF checks against its registers (that the
// parties have an account, that the JBKJS belongs to a user of public
// funds, that a preceding invoice was issued through the SEF, which BT-E26
// would otherwise identify, the prefix FISR: of the fiscal receipts in
// BT-122, the prefix BNKTR: of the bank fees in BT-156) is not. The code
// "PDV-RS-6-1-1 (BN)" of the category N is read as PDV-RS-6-1-1.
//
// # Deviations from EN 16931
//
// Some requirements of the CIUS-RS contradict the rules of EN 16931, which
// the EN 16931 rule set reports as the artefacts of CEN/TC 434 do: the
// categories R, OE, SS, N and the rates of AE outside the code list of
// EN 16931 (BR-CL-17, BR-CL-18, BR-AE-05 and the other rules of AE), the
// codes PDV-RS-* outside the VATEX list (BR-CL-22), the VAT breakdown in
// RSD of BG-E7, counted with the one in the invoice currency (BR-S-08 and
// the like), the VAT identifiers on an invoice of category O (BR-O-02 and
// the like). The SEF does not apply these rules.
package rs
