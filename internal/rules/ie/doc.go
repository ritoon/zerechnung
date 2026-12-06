// Package ie checks the rules that the two Core Invoice Usage
// Specifications (CIUS) of the Irish local government add to Peppol BIS
// Billing 3.0: Check those of its CIUS for purchase order based invoices,
// CheckNonPO those of its CIUS for invoices without purchase order.
//
// Ireland has no mandate yet: since S.I. 258/2019, its public bodies must
// receive and process electronic invoices that comply with EN 16931, which
// they receive over Peppol. The eInvoicing Country Sheet 2026 of the
// European Commission (20 October 2026) names Peppol BIS Billing 3.0 as the
// CIUS used at national level and, on top of it, a CIUS of the local
// government, a CIUS of the National Shared Services Office (NSSO, central
// government) and requirements of the Education and Training Boards
// (ETBs) on the identification of schools. Of these, only the CIUS of the
// local government are published.
//
// Check restates the first: "Electronic invoicing – Core
// Invoice Usage Specification, Local Government Ireland – Purchase Order
// based eInvoicing", version 1.5 (2019-08), written by the Irish Local
// Government eInvoice Project of the Local Government Management Agency
// (LGMA, funded by CEF) and listed in the Registry of CIUS of the European
// Commission. Its site, localgov.einvoicingireland-project.eu, is offline;
// the file Local_Government_CIUS_Ireland_for_Purchase_Order_based_invoicing_v1.5.pdf
// is archived by the Internet Archive (snapshot of 1 October 2023, SHA-256
// 82be1f82c9f89b0cbfd5c7304e5fd5ca802a825d7d4aa207dc19b42fe51661ec). The
// CIUS applies "as an additional restriction on top of the PEPPOL
// restrictions": an invoice to an Irish local authority declares Peppol
// BIS in BT-24, gets the Peppol rules, and the local authority checks the
// additional requirements after receiving it. The CIUS has no schematron;
// the rules keep its identifiers and levels, and their messages its text,
// in the names of EN 16931 where its translation from the Dutch NLCIUS
// (its template) uses others ("placename vendor" for the city):
//
//   - BR-IE-2, BR-IE-3, BR-IE-4 and BR-IE-8, its business rules (table 12),
//     are errors: the purchase order number (BT-13); the address line 1,
//     post code and city of the seller (BT-35, BT-38, BT-37); those of the
//     buyer (BT-50, BT-53, BT-52) when both parties are in Ireland; a
//     credit note of type 381 only (a UBL CreditNote, or for a CII invoice
//     a type code of the credit notes of EN 16931);
//   - BR-IE-19, BR-IE-20, BR-IE-21, BR-IE-24, BR-IE-25, BR-IE-28, BR-IE-32,
//     BR-IE-33, BR-IE-34 and BR-IE-35, its recommendations (table 13), are
//     warnings: they report the elements that the CIUS discourages (BT-6,
//     BT-7, BT-8, BT-26, BT-32, the country subdivisions, the allowance and
//     charge reason codes, BT-111, BT-121), once per element. The CIUS
//     says of BR-IE-33 "on line items", which its template BR-NL-33 does
//     not: BT-111 only exists on the document level.
//
// The rest of the CIUS is not checked:
//
//   - BR-IE-1 asks Irish suppliers that are limited companies or registered
//     business names for their number at the Companies Registration Office
//     in BT-30 "with Scheme id = 190": the invoice does not tell whether the
//     supplier is one, and 0190 is the ISO 6523 scheme of the Dutch OIN,
//     taken from BR-NL-1 of the NLCIUS, not of a CRO number;
//   - the tables that restate rules of EN 16931 (integrity, conditions, VAT
//     exempt, reverse charge, intra-community supply) are checked by the
//     EN 16931 rule set;
//   - the VAT categories (S, Z, E, AE, K, O) and units (EA, M4) of its
//     section 6.3 have no rule identifier, and the CIUS presents the VAT
//     categories as the Peppol list, which admits more;
//   - the elements it lists as "not used" (payment terms and instructions,
//     allowances, BT-19…) "may be included but will not be processed".
//
// CheckNonPO restates the second: "Electronic invoicing – Core Invoice
// Usage Specification, Local Government Ireland – Utility companies",
// version 1.3 (2019-08), of the same project, for the invoices that the
// local authorities receive without purchase order: utility, mobile phone
// and landline bills, subscriptions. The file
// Local_Government_CIUS_Ireland_for_NON_PO_v1.3.pdf is archived by the
// Internet Archive (snapshot of 18 May 2021, SHA-256
// a8abc78ac5818c12fadfd11f21f78114bdf4fbbcc56c6850c45dc25dc6a9453c). It
// applies on top of Peppol BIS too, and comes from the NLCIUS too, in a
// rougher translation ("BT-40 = en", "the KvK number"): its rules keep
// their identifiers and levels, and their messages its text, in the names
// of EN 16931 and with the meaning of the rule of the NLCIUS they
// translate (BR-NL-2 to BR-NL-35, see package internal/rules/nl):
//
//   - BR-IE-2, BR-IE-3, BR-IE-4, BR-IE-5, BR-IE-7, BR-IE-8, BR-IE-9 and
//     BR-IE-12, its business rules (table 24), are errors: for an Irish
//     seller, the purchase order number (BT-13) or, "if a Utility Company",
//     the MPRN, which the CIUS puts in the invoiced object identifier
//     (BT-18) – the invoice does not tell a utility company from another
//     supplier, so any BT-18 will do, as the CIUS puts the telephone number
//     of a telephone bill there too; the address line 1, post code and city
//     of an Irish seller, of an Irish buyer and of an Irish tax
//     representative (BT-64, BT-67, BT-66); the invoice type codes 380,
//     384, 389 and 381; for a UBL invoice, the CreditNote syntax for the
//     type code 381 and the Invoice syntax for the others (a CII invoice has
//     a single syntax); for an Irish seller, the preceding invoice
//     reference (BT-25) of a corrected invoice (384) and the payment means
//     type codes 58, 59, 57, 49, 30 and 48;
//   - BR-IE-19, BR-IE-20, BR-IE-21, BR-IE-22, BR-IE-24, BR-IE-25, BR-IE-28
//     and BR-IE-35, its recommendations (table 25), are warnings: those of
//     the first CIUS, in the same words, plus the invoice note subject code
//     (BT-21), without the allowance and charge reason codes nor BT-111.
//
// The two CIUS share their identifiers; BR-IE-2, BR-IE-3 and BR-IE-8 do
// not say the same in both. Their rule sets are separate (validate.LGMA and
// validate.LGMANonPO), and the findings of CheckNonPO carry the source
// rules.SourceIENonPO. In both CIUS, the column of BR-IE-2 names BT-10
// with BT-13, as BR-NL-2 admits the buyer reference; the rules follow
// their text, which does not. The rest of the second CIUS is not checked:
//
//   - BR-IE-1 asks an Irish seller for its registration number in BT-30
//     under scheme 106, that of the Dutch KvK, or for its CRO number under
//     scheme 190, that of the Dutch OIN, and BR-IE-10 an Irish buyer for
//     "the KvK number" or "the OIN number" in BT-47;
//   - BR-IE-11 asks an Irish seller for the payment instructions (BG-16)
//     "if the payment of the customer goes to the supplier", which the
//     invoice does not tell, and which the CIUS lists as not used;
//   - BR-IE-23 discourages the business process type (BT-23) "unless a
//     value is required by the transmission community", which Peppol BIS
//     does;
//   - the elements it lists as mandatory without a rule (BT-18, the invoice
//     note BT-22 with the address of the meter, the image of the invoice
//     BT-125, BT-27, BT-35, BT-37, BT-44, BT-50, BT-52, the invoicing period
//     BG-14), its code lists (section 6.3) and the tables that restate
//     rules of EN 16931, as for the first CIUS.
//
// Neither are the requirements that the Irish eInvoice Guideline for
// Shared Services (NSAI Technical Committee 002/SC 12, published by the
// Office of Government Procurement on 9 March 2022) sums up for each shared
// service: the guideline is "not a definitive list but a summary of the
// common requirements", without rule identifiers, and refers to the CIUS of
// the NSSO, which is not published, and to the codes of the ETB sites for
// BT-19, a list of the ETBs.
//
// The rule sets do not apply by themselves: BT-24 does not tell an invoice
// to an Irish local authority from another Peppol invoice, nor BT-40 a
// buyer that is one. Revenue, which makes the electronic invoice mandatory
// between businesses from 1 November 2028, has not published its technical
// specifications nor its validation rules yet: its draft regulations of
// October 2026 only require a valid Peppol format. If its rules come as
// national rules of Peppol BIS, they belong to the Peppol rule set.
//
// The rules run on the CII view of a UBL invoice and locate their findings
// in the UBL document.
package ie
