// Package teappsxml reads and writes invoices in TEAPPSXML 3.0, the XML
// format of Tieto (Tieto Finland Oy, Value Networks) that the Finnish
// operators exchange besides Finvoice: a document (root INVOICE_CENTER, in
// no namespace) made of batches (CONTENT_FRAME) of invoices (INVOICE).
//
// ParseAll turns a TEAPPSXML document into invoice.Invoice values, the
// model of packages cii and ubl, one per INVOICE, so that an invoice read
// from TEAPPSXML can be written in the other syntaxes, and validated
// against the EN 16931 rules once written in UBL or CII; Parse reads a
// document that holds a single invoice. The data that EN 16931 carries
// goes to the EN 16931 fields, following the correlation table of Tieto
// between Finvoice 3.0, TEAPPSXML 3.0 and EN 16931 (version of 7.6.2021)
// and the list below; the TEAPPSXML type of the document, the data of the
// batch and the data that the table shares with Finvoice go to the
// national block of the model (see invoice.Finland and
// invoice.FinlandTEAPPSXML), so that cii.Marshal or ubl.Marshal write the
// invoice read, reporting the national data as lost in strict mode, and
// finvoice.Marshal writes the shared data. Reading is tolerant: values are
// trimmed, elements are recognized in any order, a value that cannot be
// read is reported as an Issue while the rest of the document is still
// read, and the elements and attributes that the model does not carry are
// kept as extensions (see invoice.Extension).
//
// Marshal writes an invoice as a TEAPPSXML 3.0 document, encoded in
// ISO-8859-1 as the schema requires, in the order of the schema, from its
// EN 16931 fields and its national block; MarshalAll writes several
// invoices in one batch. The data that TEAPPSXML cannot carry is dropped,
// or reported by a *LossError when MarshalOptions.Strict is set.
//
// # Mapping
//
// The correspondences of the correlation table, by the paths of the
// elements in INVOICE:
//
//   - BT-1 Invoice number: HEADER/INVOICE_ID. BT-2 Issue date:
//     HEADER/INVOICE_DATE. BT-3 Invoice type code: the attribute
//     UNTDID_CODE of HEADER/INVOICE_TYPE. BT-5 Invoice currency code:
//     HEADER/CURRENCY/CODE. BT-7, BT-8 VAT point date and its code:
//     HEADER/TAX_POINT_DATE, its DATE or its DATE_CODE. BT-9 Payment due
//     date: HEADER/DUE_DATE. BT-20 Payment terms: HEADER/TERMS_OF_PAYMENT.
//   - BT-10 Buyer reference: HEADER/ORDER_INFORMATION (ORDER_TYPE CO)
//     /ORDER_REFERENCE. BT-11 Project reference: HEADER/PROJECT_INFORMATION
//     /PROJECT_NUMBER. BT-12 Contract reference: HEADER
//     /CONTRACT_INFORMATION/CONTRACT_NUMBER. BT-13 Purchase order
//     reference: HEADER/ORDER_INFORMATION (CO)/ORDER_NUMBER. BT-14 Sales
//     order reference: HEADER/ORDER_INFORMATION (ORDER_TYPE VN)
//     /ORDER_NUMBER. BT-15 Receiving advice reference: HEADER
//     /TRANSPORT_INFORMATION/TRANSPORT_NOTE. BT-16 Despatch advice
//     reference: HEADER/NOTE_NUMBER. BT-17 Tender or lot reference: HEADER
//     /OFFER_REFERENCE. BT-18 Invoiced object identifier: HEADER
//     /INVOICED_OBJECT and its attribute SCHEME_ID. BT-19 Buyer accounting
//     reference: HEADER/PAYER_POSTING_GROUP_DEFAULTS/POSTING_DEFAULT
//     /ACCOUNT_REFERENCE.
//   - BG-1 Invoice note: HEADER/HEADER_INFO, whose attribute INFO_TYPE of
//     TITLE is the subject code (BT-21) and whose CONTENT is the note
//     (BT-22), and HEADER/FREE_TEXT, a note without subject code.
//   - BG-3 Preceding invoice reference: HEADER/CREDIT_INVOICE_NUMBER and
//     CREDIT_INVOICE_DATE, then SUMMARY/PRECEDING_INVOICE_INFORMATION
//     (BT-25, BT-26).
//   - BT-23 Business process: HEADER/BUSINESS_PROCESS_TYPE. BT-24
//     Specification identifier: HEADER/SPECIFICATION_ID.
//   - BG-4 Seller: PAYEE/CUSTOMER_INFORMATION: BT-27 CUSTOMER_NAME, BT-28
//     TRADING_NAME, BT-29 PARTY_IDENTIFICATION_ID, BT-30
//     ORGANIZATION_NUMBER, BT-31 VAT_NUMBER, BG-5 ADDRESS (BT-35, BT-36 and
//     BT-162 STREET_ADDRESS1 to 3, BT-37 POST_OFFICE, BT-38 POSTAL_CODE, BT-39
//     SUBDIVISION, BT-40 COUNTRY_CODE), BG-6 CONTACT_INFORMATION (BT-41
//     CONTACT_PERSON, or DEPARTMENT, BT-42 TELEPHONE_NUMBER, BT-43
//     E-MAIL_ADDRESS); BT-32 PAYEE/PRELIMINARY_TAX_REGISTERED, BT-33
//     PAYEE/ADDITIONAL_LEGAL_INFO, BT-34 PAYEE/NET_SERVICE_ID and its
//     scheme PAYEE/EADDRESS_SCHEME_ID_CODE.
//   - BG-7 Buyer: RECEIVER/CUSTOMER_INFORMATION likewise (BT-44 to BT-58),
//     BT-49 RECEIVER/NET_SERVICE_ID and RECEIVER/EADDRESS_SCHEME_ID_CODE.
//   - BG-10 Payee and BG-11 Seller tax representative: OTHER_PARTNER whose
//     attribute PARTNER_TYPE is PaymentReceiver and SellerTaxRepr, with
//     their CUSTOMER_INFORMATION: BT-59 and BT-62 the name, BT-60
//     PARTY_IDENTIFICATION_ID, BT-61 ORGANIZATION_NUMBER, BT-63 the VAT
//     number and BG-12 the address of the tax representative. The other
//     partners are kept as extensions.
//   - BG-13 Delivery information: DELIVERY_PARTY, with BT-70 the name and
//     BG-15 the address; BT-71 HEADER/TRANSPORT_INFORMATION
//     /FINAL_DESTINATION and its attribute SCHEME_ID, BT-72 HEADER
//     /DELIVERY_DATE. BG-14 Invoicing period: HEADER/START_PERIOD and
//     END_PERIOD.
//   - BG-16 Payment instructions: BT-81 and BT-82 PAYEE/PAYMENT_MEANS, its
//     attribute PAYMENT_MEANS_CODE and its text, BT-83 PAYEE
//     /DETAILS_OF_PAYMENT/FI_PAYMENT_REFERENCE or IPI_REFERENCE, BG-17 one
//     payment means per PAYEE/BANKS (BT-84 IBAN_ACCOUNT_NUMBER or
//     BANK_ACCOUNT_NUMBER, BT-85 BANK_NAME, BT-86 SWIFT_CODE), BG-18
//     HEADER/PAYMENT_CARD_INFORMATION (BT-87 PRIMARY_ACCOUNT_NUMBER, BT-88
//     PAYMENT_CARD_HOLDER), BG-19 HEADER/DIRECT_DEBIT_INFO (BT-89
//     MANDATE_REFERENCE, BT-90 CREDITOR_ID, BT-91 DEBITED_ACCOUNT
//     /IBAN_ACCOUNT_NUMBER).
//   - BG-20, BG-21 Document allowances and charges: SUMMARY/DISCOUNT and
//     SUMMARY/CHARGES (the name, PER_CENT, the base amount, the amount,
//     the VAT category and rate, the attribute TYPE as reason code).
//   - BG-22 Document totals: BT-106 SUMMARY/ROWS_TOTAL, BT-107
//     DISCOUNTS_TOTAL, BT-108 CHARGES_TOTAL, BT-109 INVOICE_TOTAL without
//     VAT (attribute VAT EXCLUDED of AMOUNT), BT-110 VAT_TOTAL, BT-111 and
//     BT-6 VAT_TOTAL_IN_OTHER_CURRENCY (its AMOUNT and CURRENCY/CODE),
//     BT-112 INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT with VAT, BT-113
//     ADVANCE_PAYMENT, BT-114 ROUNDINGS, BT-115 INVOICE_TOTAL with VAT.
//   - BG-23 VAT breakdown: SUMMARY/VAT_SUMMARY: BT-116 ACCORDING, BT-117
//     VAT_RATE_TOTAL, BT-118 the attribute VAT_TYPE, BT-119 RATE, BT-120
//     VAT_DESCRIPTION, BT-121 EXEMPTION_REASON_CODE.
//   - BG-25 Invoice line: ROWS/ROW. BT-126 ROW_NUMBER, BT-127 FREE_TEXT,
//     BT-128 INVOICED_OBJECT, BT-129 QUANTITY/CHARGED and BT-130 its
//     attribute Q_UNIT_UNECE_CODE, BT-131 ROW_TOTAL without VAT, BT-132
//     ORDER_INFORMATION (CO)/ORDER_POSITION, BT-133 DEFAULT_ROW_POSTING
//     /ACCOUNT_REFERENCE, BG-26 START_PERIOD and END_PERIOD, BG-27 DISCOUNT,
//     BG-28 ROW_CHARGE, BT-146 PRICE_PER_UNIT_NET, BT-147
//     DISCOUNT_FROM_PRICE_PER_UNIT, BT-148 PRICE_PER_UNIT without VAT, BT-149
//     and BT-150 its attributes PR_QTY and PR_UNIT_UNECE_CODE, BT-151 the
//     attribute VAT_TYPE of VAT, BT-152 VAT/RATE, BT-153 ARTICLE
//     /ARTICLE_NAME, BT-154 ARTICLE/FREE_TEXT, BT-155 ARTICLE/ARTICLE_ID,
//     BT-156 RECEIVER_PRODUCT_CODE, BT-157 ARTICLE/EAN_CODE, BT-158
//     ARTICLE/PRODUCT_GROUP, BT-159 CN/COUNTRY_OF_ORIGIN_CODE, BG-32
//     ARTICLE/ARTICLE_DESCRIPTIONS (BT-160 DESCRIPTION_TYPE, BT-161
//     DESCRIPTION_VALUE).
//
// The table also shares some data with Finvoice, which goes to the
// national block as package finvoice reads it: HEADER/SUBJECT (the type of
// the document printed on the invoice, Finland.InvoiceTypeText), the
// operators of the seller and of the buyer (PAYEE/INTERMEDIATOR and
// RECEIVER/INTERMEDIATOR, Finland.Message) and HEADER
// /PAYMENT_INSTRUCTION_IDENTIFIER (Finland.Epi.InstructionID).
//
// Where the table says nothing, or something the model cannot hold, the
// package decides:
//
//   - BT-3 is 381 (credit note) for the TEAPPSXML types of credits (01,
//     04, 05 and 07) and 380 (commercial invoice) for the others when
//     INVOICE_TYPE has no attribute UNTDID_CODE. Marshal writes the type
//     01 for a credit note and 00 for the other type codes, unless the
//     national block gives another one (FinlandTEAPPSXML.InvoiceType).
//   - The VAT point date code (BT-8, TAX_POINT_DATE/DATE_CODE) has the
//     values of UNTDID 2005 that EN 16931 gives (3, 35 and 432), as in UBL;
//     the model holds those of UNTDID 2475 (5, 29 and 72), as in CII.
//   - The amounts have their sign in the attribute SIGN ("-" for a
//     negative amount): Parse reads them signed, Marshal writes the
//     absolute value and the sign. A credit note is read with the signs
//     of its document, and written with the signs of the model: one read
//     from UBL or CII, whose amounts are positive, keeps positive amounts.
//   - INVOICE_TOTAL with VAT is the amount due (BT-115), which the table
//     gives; the total with VAT (BT-112), when
//     INVOICE_TOTAL_WITHOUT_ADVANCE_PAYMENT does not give it, is derived
//     as EN 16931 relates them (BT-115 + BT-113 - BT-114). The other
//     document totals that the document does not give are derived from the
//     lines, the allowances and charges and the VAT breakdown.
//   - BT-81 goes to every account of the seller; BT-82, which UBL admits
//     once, to the first one, as the card (BG-18) and the debited account
//     (BT-91). An empty BANKS, which Marshal writes for an invoice without
//     account as the schema requires one, gives no means of payment.
//   - The scheme of an electronic address (BT-34, BT-49) is the code of
//     EADDRESS_SCHEME_ID_CODE; EADDRESS_SCHEME_ID, which gives the list of
//     the code (EAS), is dropped when it is EAS and kept as an extension
//     otherwise. A remittance information (BT-83) that starts with RF, a
//     creditor reference of ISO 11649, is written in IPI_REFERENCE, the
//     others in FI_PAYMENT_REFERENCE.
//   - OTHER_PARTNER gives the payee and the tax representative by the
//     values of PARTNER_TYPE that the table gives; their PARTNER_TEXT,
//     mandatory in the schema, is dropped when it is the name that
//     Finvoice gives these parties (MUU MAKSUNSAAJA, VEROEDUSTAJA), which
//     Marshal writes.
//   - An EAN_CODE without attribute SCHEME_ID is a GTIN (scheme 0160).
//   - The rows of the type SPECIFICATION are the invoice lines of a group
//     of rows (attribute ROW_ID); the MAIN row of a group, which heads it,
//     and the rows of the types SUBTOTAL and INFO are not invoice lines and
//     are kept as extensions. A row without type, or MAIN without
//     SPECIFICATION rows, is an invoice line.
//   - The line identifier that a row does not give is its position; the net
//     price that it does not give, the price less the discount on the
//     price. A price per the unit of the invoiced quantity, without base
//     quantity, leaves BT-150 empty, as UBL cannot write it without BT-149.
//   - The data of the batch (CONTENT_FRAME) is not invoice data: its sender
//     (NET_SERVICE_ID), its identifier (BLOCK_ID) and its time (TIMESTAMP)
//     go to the national block only when they are not the values that
//     Marshal derives (the electronic address of the seller, the invoice
//     number, the issue date at midnight); the constants of BLOCK_RULES
//     are dropped when they are those that Marshal writes; the other data
//     of the batch and of the root is kept by the first invoice of the
//     batch, or of the document, as extensions.
//
// # Limits
//
// TEAPPSXML 2.x, the older versions of the format, are not supported:
// Parse returns ErrNotTEAPPSXML for a document that gives another version
// in FORMAT_VERSION, and validate.XML does not recognize it. The other
// messages of TEAPPSXML (orders, despatch advices…), the transport frames
// of the operators (TRANSPORT_FRAME, kept as extensions) and the SOAP and
// ebXML envelopes are outside the package.
//
// TEAPPSXML carries data that EN 16931 does not know, and lacks some that
// it requires: the UBL or CII written from an invoice read in TEAPPSXML
// breaks the EN 16931 rules when the source does. The amounts with VAT of
// the lines and of the prices (attribute VAT INCLUDED), the attachments
// and links (LINKS, INVOICE_APPENDIX_SERVICE: BT-124 has no counterpart in
// the table), the payment instruction (EpiDetails) and the other data
// without counterpart in EN 16931 are kept as extensions, which Marshal
// loses. A row that gives only prices and amounts with VAT, as the
// invoices to consumers do, has no line net amount (BT-131). A VAT
// breakdown in another currency than the invoice currency
// (VAT_SUMMARY/CURRENCY_CODE) is kept as an extension.
//
// Marshal writes every mandatory element of the schema, empty when the
// invoice has no value for it, so that validate.XML reports the missing
// value; an invoice without account of the seller (BT-84) gives an empty
// BANKS. A value longer than the schema admits is written as it is, but
// the free texts (notes, line notes, item descriptions), cut at the 1024
// characters of FREE_TEXT, and a note with a subject code longer than the
// 100 characters of HEADER_INFO/CONTENT, written as a FREE_TEXT whose
// subject code (BT-21) is reported as lost; validate.XML checks a
// TEAPPSXML document against the schema and reports the others. The
// characters outside ISO-8859-1 are written as character references.
//
// The schema (teappsxmlv30_schema_invoices.xsd, of 26.3.2018 updated
// 30.9.2019) is compiled into the module by go generate in
// internal/schema, which downloads it from the site of Tieto and checks
// its SHA-256. It bears "Copyright Tieto Finland Oy, Value Networks"
// without stating a licence: neither it nor the examples of the guide are
// copied into this repository, and the test invoices of the package are
// fictitious. The tests that need the schema read it from the directory
// named by FX_TEAPPSXML (see conformance/fetch.sh).
package teappsxml
