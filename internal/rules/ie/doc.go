// Package ie checks the rules that the Core Invoice Usage Specification
// (CIUS) of the Irish local government adds to Peppol BIS Billing 3.0.
//
// Ireland has no mandate yet: since S.I. 258/2019, its public bodies must
// receive and process electronic invoices that comply with EN 16931, which
// they receive over Peppol. The eInvoicing Country Sheet 2026 of the
// European Commission (20 October 2026) names Peppol BIS Billing 3.0 as the
// CIUS used at national level and, on top of it, a CIUS of the local
// government, a CIUS of the National Shared Services Office (NSSO, central
// government) and requirements of the Education and Training Boards
// (ETBs) on the identification of schools. Of these, only the CIUS of the
// local government is published.
//
// The rules of this package restate it: "Electronic invoicing – Core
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
// The CIUS of the local government for invoices without purchase order
// (utility bills, version 1.3 of 2019-08) is not implemented: its rules
// repeat those of the NLCIUS with Dutch identifiers (BR-IE-10 asks an
// Irish buyer for a KvK or OIN number) and contradict its own lists
// (BR-IE-11 requires the payment instructions, BG-16, that it lists as not
// used; BR-IE-23 discourages the business process type, BT-23, that
// Peppol BIS requires). Neither are the requirements that the Irish
// eInvoice Guideline for Shared Services (NSAI Technical Committee 002/SC
// 12, published by the Office of Government Procurement on 9 March 2022)
// sums up for each shared service: the guideline is "not a definitive list
// but a summary of the common requirements", without rule identifiers, and
// refers to the CIUS of the NSSO, which is not published, and to the codes
// of the ETB sites for BT-19, a list of the ETBs.
//
// The rule set does not apply by itself: BT-24 does not tell an invoice to
// an Irish local authority from another Peppol invoice, nor BT-40 a buyer
// that is one. Revenue, which makes the electronic invoice mandatory
// between businesses from 1 November 2028, has not published its technical
// specifications nor its validation rules yet; if they come as national
// rules of Peppol BIS, they belong to the Peppol rule set.
//
// The rules run on the CII view of a UBL invoice and locate their findings
// in the UBL document.
package ie
