// Package ebinterface reads and writes invoices in ebInterface, the
// Austrian XML format of AUSTRIAPRO (versions 4.3, 5.0, 6.0 and 6.1 of its
// schema): one of the formats that the Austrian federal administration
// receives through e-Rechnung.gv.at, where its suppliers have had to send
// electronic invoices since 2014.
//
// Parse turns an ebInterface document into an invoice.Invoice, the model of
// packages cii and ubl, so that an invoice read from one syntax can be
// written in the others, and validated against the EN 16931 rules once
// written in UBL or CII. The data that EN 16931 carries goes to the
// EN 16931 fields, following the mapping that AUSTRIAPRO publishes
// (Business Terms - Mapping ebInterface5p0, version 1.1) and the list
// below; the rest goes to the national blocks of the model (see
// invoice.Austria), so that cii.Marshal or ubl.Marshal write the invoice
// read, reporting the national data as lost in strict mode. Reading is
// tolerant: any namespace prefix is accepted (the namespace of the root
// element is checked and gives the version), values are trimmed, elements
// are recognized in any order, a value that cannot be read is reported as
// an Issue while the rest of the document is still read, and the elements
// and attributes that the model does not carry are kept as extensions (see
// invoice.Extension). The attributes of version 4.3, qualified by its
// schema, are read with or without their prefix.
//
// Marshal writes an invoice as an ebInterface 6.1 document, in the order of
// the schema, from its national blocks and its EN 16931 fields. The
// EN 16931 data that ebInterface cannot carry is dropped, or reported by a
// *LossError when MarshalOptions.Strict is set. An invoice read from
// ebInterface 6.1 is written back as it was read; one read from an older
// version is written in version 6.1.
//
// # Mapping
//
// The main correspondences between EN 16931 and ebInterface, by the local
// names of the elements:
//
//   - BT-1 Invoice number: InvoiceNumber. BT-2 Issue date: InvoiceDate.
//   - BT-3 Invoice type code: the attribute DocumentType. Invoice and
//     FinalSettlement give 380, CreditMemo and SubsequentCredit 381,
//     SubsequentDebit 383, InvoiceForAdvancePayment 386,
//     InvoiceForPartialDelivery 326 and SelfBilling 389; the national block
//     keeps FinalSettlement and SubsequentCredit. Another credit note code
//     is written as CreditMemo, any other code as Invoice.
//   - BT-5 Invoice currency code: the attribute InvoiceCurrency. BT-6 VAT
//     accounting currency: CurrencyExchangeInformation, with its exchange
//     rate (from version 6.0). BT-111 VAT total in accounting currency: the
//     AccountingCurrencyAmount of the VAT breakdown.
//   - The language of the invoice: the attribute Language, an ISO 639-2
//     code before version 6.0, read as its ISO 639-1 code. The duplicate
//     flag: the attribute IsDuplicate.
//   - BG-1 Invoice note: Comment. The notes are written as one Comment.
//   - BG-3 Preceding invoice reference: CancelledOriginalDocument, the
//     invoice that this one cancels, and RelatedDocument, with the type
//     code of their DocumentType.
//   - BT-10 Buyer reference: OrderID of the OrderReference of the
//     InvoiceRecipient, the order reference that the federal administration
//     requires. BT-14 Sales order reference: OrderID of the OrderReference
//     of the Biller.
//   - BT-16 Despatch advice reference: DeliveryID. BT-72 Actual delivery
//     date: Date of the Delivery, else BG-14 Invoicing period: its Period.
//     BG-13 Deliver to: its Address and Contact.
//   - BG-4, BG-7 Seller and buyer: Biller and InvoiceRecipient. BT-31,
//     BT-48 VAT identifier: VATIdentificationNumber, whose value 00000000
//     says that the party has none. BT-30 Legal registration identifier:
//     the FurtherIdentification of type FN (Firmenbuch). BT-29, BT-46 Party
//     identifiers: InvoiceRecipientsBillerID and BillersInvoiceRecipientID,
//     without scheme, and the AddressIdentifier of type GLN (scheme 0088)
//     or DUNS (0060). The name (BT-27, BT-44), the address (BG-5, BG-8:
//     Street, AddressExtension or AdditionalInformation, Town, ZIP and the
//     attribute CountryCode of Country) and the electronic address (BT-34,
//     BT-49: Email, scheme EM) come from the Address, the contact (BG-6,
//     BG-9) from Contact, or from the Contact of the Address in version
//     4.3.
//   - BG-25 Invoice line: ListLineItem. BT-126 PositionNumber, BT-153 and
//     BT-154 the first Description and the next one, BT-155, BT-156 and
//     BT-157 the ArticleNumber of the biller, of the recipient and the GTIN
//     (scheme 0160), BT-129 and BT-130 Quantity and its attribute Unit,
//     BT-146 and BT-149 UnitPrice and its attribute BaseQuantity, BG-27 and
//     BG-28 the ReductionListLineItem and SurchargeListLineItem, BG-26 the
//     Period of the Delivery of the line, BT-132 the OrderPositionNumber of
//     InvoiceRecipientsOrderReference, BT-158 Classification, BG-32
//     AdditionalInformation with a Key, BT-151 and BT-152 the TaxPercent of
//     TaxItem and its attribute TaxCategoryCode, BT-131 LineItemAmount.
//     Version 4.3 gives a VATRate, standard rated (zero rated for 0), or a
//     TaxExemption, exempt (E).
//   - BG-20, BG-21 Document allowances and charges: Reduction and Surcharge
//     of ReductionAndSurchargeDetails.
//   - BG-23 VAT breakdown: the TaxItem of Tax (VATItem of VAT before
//     version 6.0). BT-120 VAT exemption reason: its Comment (the
//     TaxExemption of version 4.3).
//   - BG-22 Document totals: BT-112 TotalGrossAmount, BT-113 PrepaidAmount,
//     BT-114 RoundingAmount, BT-115 PayableAmount; BT-106 to BT-110 are
//     computed from the lines, the allowances and charges and the VAT
//     breakdown.
//   - BG-16 Payment instructions: PaymentMethod. UniversalBankTransaction
//     gives one payment means per BeneficiaryAccount, SEPA credit transfer
//     (58) with an IBAN, credit transfer (30) otherwise: BT-84 IBAN or
//     BankAccountNr, BT-85 BankAccountOwner, BT-86 BIC, BT-83 Remittance
//     information PaymentReference. SEPADirectDebit gives a SEPA direct
//     debit (59): BT-91 IBAN, BT-90 CreditorID, BT-89 MandateReference.
//     PaymentCard gives a payment card (48): BT-87 PrimaryAccountNumber,
//     BT-88 CardHolderName. OtherPayment gives the code ZZZ. BT-82 Payment
//     means text: Comment.
//   - BT-9 Payment due date: DueDate of PaymentConditions. BT-20 Payment
//     terms: its Comment.
//   - BG-34 Charges collected on behalf of a third party (EXTENDED from
//     Factur-X 1.09): BelowTheLineItem (version 6.1).
//
// The discounts for early payment (Skonto), the taxes other than VAT
// (OtherTax), the descriptions before and after the lines, the accounting
// area of the recipient, the further identifiers of a party, the post
// office box and the phone of an address and the absence of payment
// (NoPayment) have no EN 16931 term: they stay in the national blocks.
//
// # Limits
//
// ebInterface 7.0 is not supported: Parse returns ErrNotEbInterface for a
// document of its namespace (http://www.ebinterface.at/schema/7p0/), and
// validate.XML does not recognize it. Reading remains limited to versions
// 4.3, 5.0, 6.0 and 6.1, and Marshal writes version 6.1.
//
// Issue #125 tracks version 7.0 as in preparation and aligned with
// EN 16931-1:2026, according to the sources recorded in that issue, not a
// fresh verification: https://github.com/ritoon/zerechnung/issues/125.
// Reassessing support requires a published, versioned specification and
// XSD, the mapping to EN 16931-1:2026, and usable examples with their
// licensing status established. A future implementation must pin and
// verify those artefacts and add the corresponding validation and tests
// before claiming support. No release date or automatic monitoring is
// promised.
//
// The taxes other than VAT are part of the total with VAT that ebInterface
// gives, unlike EN 16931: an invoice
// that has some breaks the EN 16931 rules on the totals once written in UBL
// or CII. Marshal writes a document even when a value that the schema
// requires is missing from the invoice: validate.XML checks an ebInterface
// document against the schema of its version and reports it. The XML
// signature of version 4.3 is not read nor checked, and the content of the
// extension elements is kept but not checked. The transmission of the
// invoices to the federal administration (e-Rechnung.gv.at, through USP or
// its web service) is outside the package.
//
// The schemas are those of AUSTRIAPRO, from its repository
// github.com/austriapro/ebinterface-standards, compiled into the package
// by go generate in internal/schema (their SHA-256 is checked). The
// official examples of that repository are not copied into this one, as
// it states no licence: the tests read them from the directory named by
// FX_EBINTERFACE (see conformance/fetch.sh).
package ebinterface
