// Package isdoc reads and writes Czech e-invoices in ISDOC 6 (Information
// System DOCument), the national format that Czech accounting software
// exchange: the invoice whose root is Invoice in the namespace
// http://isdoc.cz/namespace/2013, which versions 6.0.0 to 6.0.2 share, and
// its package .isdocx, a ZIP archive that joins the attached files to it.
// The package follows the specification and the schemas of version 6.0.2
// of 23 March 2022, maintained by the Ministry of the Interior of the Czech
// Republic (MVČR) after ICT UNIE and the Association for Information
// Society (SPIS), published on isdoc.cz.
//
// ISDOC is the most widespread format between Czech businesses, without
// obligation: no law makes e-invoicing mandatory between them. The public
// buyers receive EN 16931 invoices (act 134/2016 Sb. on public
// procurement), which packages cii and ubl write.
//
// Parse turns an invoice into an invoice.Invoice, the model of packages cii
// and ubl, so that an invoice read from ISDOC can be written in the other
// syntaxes, and validated against the EN 16931 rules once written in UBL or
// CII. The data that EN 16931 carries goes to the EN 16931 fields, as the
// list below gives it; the other data of ISDOC goes to the national blocks
// of the model (see invoice.Czechia), so that cii.Marshal or ubl.Marshal
// write the invoice read, reporting the national data as lost in strict
// mode. Reading is tolerant: values are trimmed, a value that cannot be read
// is reported as an Issue while the rest of the invoice is still read, and
// the elements and attributes that the model does not carry are kept as
// extensions (see invoice.Extension).
//
// Marshal writes an invoice as an ISDOC 6.0.2 document, in the order of the
// schema, from its national blocks and its EN 16931 fields, and derives the
// values that ISDOC requires and the model does not hold. The EN 16931
// data that ISDOC cannot carry is dropped, or reported by a *LossError
// when MarshalOptions.Strict is set. An invoice read from a document that
// Marshal wrote is written back as it was.
//
// ParseArchive and MarshalArchive read and write the package .isdocx: its
// manifest (manifest.xml), the invoice it names and the attached files that
// the invoice lists (SupplementsList), with their digest.
//
// # Mapping
//
// The main correspondences, by element of ISDOC:
//
//   - DocumentType: BT-3 Invoice type code. The types 1 (invoice) and 7
//     (simplified tax document) give 380, 2 (credit note) and 6 (credit
//     note of a tax document on an advance payment) 381, 3 (debit note)
//     383, 4 (advance invoice) and 5 (tax document on a received advance
//     payment) 386. Marshal writes the type that a code gives (2 for the
//     codes of credit notes, 3 for 383, 4 for 386, 1 otherwise) unless the
//     national block gives another one.
//   - ID: BT-1 Invoice number. IssueDate: BT-2. TaxPointDate: BT-7. Note:
//     the content of the first note (BG-1, BT-22).
//   - LocalCurrencyCode and ForeignCurrencyCode: BT-5 Invoice currency and
//     BT-6 VAT accounting currency. In an invoice in a foreign currency, BT-5
//     is the foreign currency, BT-6 the local one, and CurrencyExchange the
//     rate (CurrRate for RefCurrRate units).
//   - AccountingSupplierParty: BG-4 Seller. AccountingCustomerParty: BG-7
//     Buyer. Delivery/Party: BG-13 Deliver to. Of a party: the identifier
//     (PartyIdentification/ID, the IČO) is the legal registration
//     identifier (BT-30, BT-47), and the location identifier (BT-71) of the
//     delivery party; the name (PartyName/Name: BT-27, BT-44, BT-70); the
//     address (PostalAddress: BG-5, BG-8, BG-15), its street and building
//     number joined in BT-35, BT-50 or BT-75; the VAT identifier
//     (PartyTaxScheme of scheme VAT: BT-31, BT-48) and the tax registration
//     identifier of the seller (scheme TIN: BT-32); the preformatted entry
//     in the commercial register of the seller (RegisterIdentification:
//     BT-33); the contact (Contact: BG-6, BG-9).
//   - OrderReference, the first one: BT-14 Sales order reference
//     (SalesOrderID) and BT-13 Purchase order reference (ExternalOrderID).
//     DeliveryNoteReference, the first one: BT-16 Despatch advice reference.
//     OriginalDocumentReference: BG-3 Preceding invoice reference.
//     ContractReference, the first one: BT-12 Contract reference.
//   - InvoiceLine, an invoice line (BG-25): BT-126 Line identifier (ID),
//     BT-129 and BT-130 Invoiced quantity and its unit, BT-131 Line net
//     amount (LineExtensionAmount), BT-146 Item net price (UnitPrice),
//     BT-127 Line note (Note), BT-132 Referenced purchase order line
//     (OrderReference/LineID), BT-151 and BT-152 Line VAT category and rate
//     (ClassifiedTaxCategory), BT-153 Item name (Item/Description), BT-155
//     and BT-156 Item seller's and buyer's identifiers, BT-157 Item standard
//     identifier (CatalogueItemIdentification, a GTIN: scheme 0160).
//   - TaxSubTotal, the VAT breakdown (BG-23): BT-116 Taxable amount, BT-117
//     Tax amount, BT-118 and BT-119 VAT category and rate (TaxCategory).
//   - LegalMonetaryTotal (BG-22): BT-109 Total without VAT
//     (TaxExclusiveAmount), BT-112 Total with VAT (TaxInclusiveAmount),
//     BT-113 Paid amount (AlreadyClaimedTaxInclusiveAmount less
//     PaidDepositsAmount), BT-114 Rounding amount (PayableRoundingAmount),
//     BT-115 Amount due (PayableAmount). BT-106 Sum of line net amounts is
//     their sum, BT-110 Total VAT amount the sum of the TaxAmount of the VAT
//     breakdown, and BT-111, in an invoice in a foreign currency, that of
//     their amounts in the local currency.
//   - Payment, a means of payment (BG-16): BT-81 Payment means type code
//     (PaymentMeansCode), BT-84 Payment account identifier (IBAN, or ID, the
//     Czech account number), BT-86 Payment service provider identifier
//     (BIC). The first due date (PaymentDueDate) is BT-9 Payment due date,
//     the first variable symbol (VariableSymbol) BT-83 Remittance
//     information.
//   - Supplement, an attached file (BG-24): its name (Filename) is BT-122
//     Supporting document reference and BT-125-2 Attached document filename.
//
// The other data of ISDOC goes to the national blocks: of the invoice
// (Invoice.Czechia: the type of document that the type code does not give,
// the UUID, the data of the e-government, the issuing system, the exchange
// rate, the parties SellerSupplierParty, BuyerCustomerParty and
// AnonymousCustomerParty, the references after the first one and their
// other data, the deposits, the amounts in the local currency, the
// alternate bank accounts), of the parties (Party.Czechia), of the lines
// (Line.Czechia: the amounts with VAT, the method of calculation of the
// VAT, the domestic reverse charge, the store batches and serial numbers,
// the references to the documents of the invoice), of the VAT breakdowns
// (VATBreakdown.Czechia: the amounts already claimed on the deposits), of
// the payments (PaymentMeans.Czechia: the amount, the bank code, the
// constant and specific symbols) and of the attachments
// (AdditionalDocument.Czechia: the digest, the visual form). The
// signature of the invoice (ds:Signature) and the extensions of the user
// (Extensions) are kept as extensions; Marshal writes the extensions of the
// user back, and the package does not verify the signature.
//
// # Choices
//
// ISDOC gives values that EN 16931 derives, or derives values that EN 16931
// gives; the package decides as follows.
//
//   - The VAT category is not an element of ISDOC: Parse derives it from
//     the rate and the flags, O when the invoice or the amount is not
//     subject to VAT (VATApplicable false), AE under the domestic reverse
//     charge (LocalReverseCharge of a line, LocalReverseChargeFlag of a VAT
//     breakdown), S at a positive rate, E at a zero rate. Marshal writes the
//     categories that ISDOC does not distinguish (K, G, Z, L, M, B) at their
//     rate, and reports BT-118 or BT-151 as lost: they read back as E or S.
//   - The exemption reason of a VAT breakdown (BT-120) is the VAT note
//     (VATNote) of its lines: Parse gives the first note of the lines of a
//     breakdown whose category is not S to it, and Marshal writes it in
//     each of them. A note that is not that reason stays in the national
//     block of its line.
//   - In an invoice in a foreign currency, the amounts of ISDOC in the
//     local currency are the base elements and those in the foreign
//     currency the elements suffixed Curr, but the unit price (UnitPrice)
//     is in the local currency only: Parse derives BT-146 from the net
//     amount and the quantity of the line, with at most six decimals.
//     Marshal derives the amounts in the local currency at the rate, rounded
//     to the cent, unless the national block gives them; the rate is that
//     of the national block, else that of CurrencyExchange, else the ratio
//     of BT-111 to BT-110.
//   - The deposits that the invoice deducts are those of the national block:
//     the advances paid without a tax document (NonTaxedDeposits, their
//     total PaidDepositsAmount) and the tax documents on an advance payment
//     (TaxedDeposits, the amounts AlreadyClaimed of the VAT breakdowns and
//     the totals). The differences after the deposits (Difference*), and
//     the VAT of the invoice after them (TaxTotal/TaxAmount), are derived:
//     values that the document gives differently are kept as extensions.
//   - The amounts with VAT of a line, of a VAT breakdown and of the
//     invoice, the VAT of a line and the unit price with VAT are derived
//     from the amounts without VAT and the rates (the VAT rounded to the
//     cent); values that the document gives differently stay in the
//     national blocks.
//   - ISDOC requires a UUID: Marshal derives a name-based UUID (version 5)
//     from the seller, the number and the issue date of an invoice whose
//     national block gives none, so that the same invoice always gets the
//     same UUID.
//   - The payment means codes of ISDOC are 10, 20, 31, 42, 48, 49, 50 and
//     97, codes of UNTDID 4461 too: Marshal writes 30 and 58 as 42, 59 and
//     57 as 49, 54 and 55 as 48, 1 as 97, and the others as 42, and reports
//     BT-81 as lost.
//   - The amount of a payment (PaidAmount) is in the local currency: the
//     amount due (BT-115) of an invoice with a single payment, converted at
//     the rate in a foreign currency.
//   - ISDOC requires the date of a contract, the due date of the details of
//     an account, and the date of an entry in the commercial register given
//     in its parts: Marshal does not write a contract, an account or an
//     entry without it, and reports it as lost (BT-12, BT-84, BT-86…).
//   - The digest of an attached file is that of the national block, or the
//     SHA-256 digest that MarshalArchive computes from its content; Marshal,
//     which does not write the file, reports it as lost (BT-125), and
//     writes a Supplement only for an attachment whose digest it knows.
//
// # Limits
//
// Marshal writes a document even when a value that the schema requires is
// missing from the invoice: validate.XML checks an ISDOC document against
// the schema isdoc-invoice-6.0.2 and its identity constraints and reports
// it, but not the schematron of ISDOC (isdoc-6.0.2.sch) nor the code lists,
// nor the EN 16931 and national rules, which apply once the invoice is
// written in UBL or CII. The other documents of ISDOC (CommonDocument,
// ISDOC 5 and before in the namespace http://isdoc.cz/namespace/invoice),
// the invoice embedded in a PDF (ISDOC.PDF), the verification and the
// creation of the signature, the records of sales (EET 2.0) and the
// transmission of the invoices are outside the package.
//
// The schemas of ISDOC 6.0.2 are compiled into package internal/schema by
// go generate from the archive published on isdoc.cz (whose SHA-256 is
// checked), under their notice, which the tables carry. The examples of the
// tests come from the repositories of ISDOC on GitHub, under the Apache 2.0
// licence (see testdata/NOTICE).
package isdoc
