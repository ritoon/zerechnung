// Package earve reads and writes Estonian e-invoices (e-arve): the national
// XML format of the standard EVS 923, described by ITL (Eesti
// Infotehnoloogia ja Telekommunikatsiooni Liit) and prescribed by the e-arve
// guide of the Estonian Ministry of Finance (annex to regulation no 24 of
// 11 April 2017, as worded by regulation no 19 of 18 April 2019). The
// package follows version 1.2.EN of the description (28 August 2018), the
// version 1.2 to which an extension adds the data of EN 16931; it reads
// version 1.2 as well, which the schema 1.2.EN accepts.
//
// A file (E_Invoice) holds a header, one or more invoices and a footer.
// ParseAll turns each invoice into an invoice.Invoice, the model of packages
// cii and ubl, so that an invoice read from e-arve can be written in the
// other syntaxes, and validated against the EN 16931 rules once written in
// UBL or CII; Parse reads a file that holds a single invoice. The data that
// EN 16931 carries goes to the EN 16931 fields, following the syntax
// binding of ITL (Electronic invoicing: Syntax binding for EE e-invoice
// v1.2.EN and EN, technical specification of August 2018) and the list
// below; the rest goes to the national blocks of the model (see
// invoice.Estonia), so that cii.Marshal or ubl.Marshal write the invoice
// read, reporting the national data as lost in strict mode. Reading is
// tolerant: values are trimmed, elements are recognized in any order, a
// value that cannot be read is reported as an Issue while the rest of the
// file is still read, and the elements and attributes that the model does
// not carry are kept as extensions (see invoice.Extension).
//
// Marshal and MarshalAll write invoices as an e-arve file of version
// 1.2.EN, in the order of the schema, from their national blocks and their
// EN 16931 fields. The EN 16931 data that e-arve cannot carry is dropped,
// or reported by a *LossError when MarshalOptions.Strict is set. A file of
// version 1.2.EN is written back as it was read, in the layout of Marshal.
//
// # EN extension
//
// e-arve 1.2.EN carries the EN 16931 data that version 1.2 has no element
// for in extension records (Extension, Reference, ItemReserve,
// AdditionalInformation): the attribute extensionId names the block that
// the record holds in CustomContent (InvoiceInformationEN, PartyEN,
// MailAddressEN, VATEN, AdditionEN, ItemEntryEN…), and InformationContent,
// which the schema requires, the description that the binding gives to
// it. The schema does not check the blocks, whose element names are those
// of the binding; Parse reads each block from the record that the binding
// puts it in, and keeps any other record as an extension. ItemReserve
// records named AttributeEN are item attributes (BG-32): InformationName
// and InformationContent.
//
// # Mapping
//
// The main correspondences between EN 16931 and e-arve, by the local names
// of the elements (the EN blocks between brackets):
//
//   - BT-1 Invoice number: InvoiceNumber, repeated by the attribute
//     invoiceId and by PaymentId. BT-2 Issue date: InvoiceDate. BT-3
//     Invoice type code: [InvoiceInformationEN] InvoiceTypeCode, else the
//     attribute type of Type, DEB giving 380 and CRE 381. Marshal writes CRE
//     for a credit note code (81, 83, 261, 262, 296, 308, 381, 396, 420,
//     458, 532), DEB otherwise, and the document name (DocumentName) Arve or
//     Kreeditarve.
//   - BT-5 Invoice currency code: the Currency of InvoiceSumGroup, repeated
//     by that of PaymentInfo. BT-6 VAT accounting currency and BT-111 VAT
//     total in accounting currency: [InvoiceSumGroupEN]
//     InvoiceTotalVATSumInAccountingCurrency and its attribute currency.
//     The language of the invoice: the attribute languageId. The test flag
//     (TestIndicator): Test of the header.
//   - BT-7 VAT point date and BT-8 its code: [InvoiceInformationEN]
//     VATPointDate, whose code is of UNTDID 2005 (3, 35, 432), as in UBL,
//     converted to and from the UNTDID 2475 codes of the model (5, 29, 72).
//   - BT-10 Buyer reference: InvoiceContentCode. BT-11 Project reference:
//     ProjectRef. BT-12 Contract reference: ContractNumber. BT-13, BT-14,
//     BT-15, BT-16 Purchase order, sales order, receiving advice and
//     despatch advice references: PurchaseOrderRef, SalesOrderRef,
//     ReceivingAdviceRef, DespatchAdviceRef. BT-17 Tender reference:
//     TenderRef, and BT-18 Invoiced object identifier: ObjectId and its
//     attribute schemeId, both additional documents (BG-24) of type 50 and
//     130, as UBL carries them. BT-19 Buyer accounting reference: the
//     GeneralLedger of the Accounting of InvoiceSumGroup. BT-23 and BT-24
//     Business process and specification identifier: ProcessControl.
//     BT-72 Actual delivery date: ActualDeliveryDate. BG-14 Invoicing
//     period: Period, with PeriodName as its description.
//   - BG-1 Invoice note: InvoiceNote, with its SubjectCode. BG-3 Preceding
//     invoice reference: PrecedingInvoice; the SourceInvoice of a credit
//     note repeats the first one. BG-24 Additional supporting documents:
//     AdditionalDocument, its file in base64 (BinaryObject).
//   - BG-4, BG-7 Seller and buyer: SellerParty and BuyerParty. BG-10 Payee:
//     FactorParty, the factor to which the invoice is assigned. BG-11
//     Seller tax representative: the AdditionalInformation record
//     SellerTaxRepPartyEN. BG-13 Deliver to: DeliveryParty. The recipient of
//     the invoice (RecipientParty) and the payer (PayerParty) go to Invoicee
//     and Payer, outside EN 16931. Of a party: the name (BT-27, BT-44…),
//     RegNumber the legal registration identifier (BT-30, BT-47, BT-61),
//     repeated for the seller and the buyer by the attributes
//     sellerRegnumber and regNumber, VATRegNumber the VAT identifier
//     (BT-31, BT-48, BT-63), GLN an identifier of scheme 0088 (BT-29,
//     BT-46, BT-60), and [PartyEN] TradingName (BT-28, BT-45),
//     AdditionalLegalInfo (BT-33), PartyId and its schemeId (BT-29, BT-46,
//     BT-60), PartyElectronicAddress (BT-34, BT-49) and TaxRegId (BT-32).
//     The contact (BG-6, BG-9): ContactName, PhoneNumber and E-mailAddress
//     of ContactData. The address (BG-5, BG-8, BG-12, BG-15):
//     PostalAddress1, PostalAddress2, City and PostalCode of MailAddress,
//     with [MailAddressEN] PostalAddress3, CountrySubDivision and
//     CountryCode; the name of the country (Country) stays in the national
//     block of the party.
//   - BG-25 Invoice line: the ItemEntry of InvoiceItemGroup. BT-126 RowNo,
//     BT-153 Description, BT-155 and BT-156 SellerProductId and
//     BuyerProductId, BT-157 EAN, a GTIN (scheme 0160), BT-158 TaricCode
//     (scheme HS), BT-129, BT-130 and BT-146 ItemAmount, ItemUnit and
//     ItemPrice of ItemDetailInfo, BT-133 the GeneralLedger of its
//     Accounting, BG-27 and BG-28 its Addition, BT-151 and BT-152 its VAT,
//     BT-131 the SumBeforeVAT of that VAT; ItemSum, the amount before the
//     allowances and charges of the line, and ItemTotal, with VAT, are
//     derived from it. [ItemEntryEN] InfoText (BT-127),
//     ItemDetailedDescription (BT-154), ItemAdditionalId (BT-157, when EAN
//     is absent), ObjectId (BT-128), ItemClassification (BT-158),
//     ItemCountryOfOrigin (BT-159), Period (BG-26), ItemPriceInfo (BT-147
//     to BT-150) and PurchaseOrderLineRef (BT-132); the reason codes and
//     base amounts of the allowances and charges of the line are in its
//     Addition, or in the ItemReserve records AdditionEN.
//   - BG-20, BG-21 Document allowances and charges: the Addition of
//     InvoiceSumGroup, of addCode DSC or CHR, its AddContent the reason
//     and AddRate the percentage, with [AdditionEN] the reason code, the
//     base amount and the VAT category and rate, record by record.
//   - BG-23 VAT breakdown: the VAT of InvoiceSumGroup, with [VATEN]
//     CategoryCode, ExemptionReasonCode and ExemptionReasonText. Without
//     VATEN, the category follows the attribute vatId: TAXEX exempt (E),
//     NOTTAX not subject to VAT (O), TAX standard rated (S), or zero rated
//     (Z) at the rate 0. Marshal writes vatId from the category.
//   - BG-22 Document totals: BT-106 InvoiceSum, BT-110 TotalVATSum, BT-112
//     TotalSum, BT-114 Rounding, BT-115 TotalToPay, repeated by the
//     PaymentTotalSum of PaymentInfo, and [InvoiceSumGroupEN] BT-107
//     AllowanceSum, BT-108 ChargeSum, BT-109 InvoiceTotalSumWithoutVAT and
//     BT-113 PrepaidAmount. The totals that a file of version 1.2 does not
//     give are computed from the others.
//   - BG-16 Payment instructions: PaymentInfo. BT-84 PayToAccount, an IBAN
//     or another account identifier, BT-86 PayToBIC, BT-83 Remittance
//     information PaymentRefId, else PaymentDescription; [PaymentInfoEN]
//     BT-81 PaymentMethodCode, BT-85 PaymentAccountName and the card
//     (BT-87, BT-88). BT-82 Payment means text: PaymentMethod. BT-90 Bank
//     assigned creditor identifier: DirectDebitPayeeContractNumber, BT-89
//     Mandate reference: DirectDebitPayerNumber. BT-9 Payment due date:
//     DueDate, repeated by PayDueDate. BT-20 Payment terms: PaymentTerm.
//
// The header of the file, the attributes of the invoice outside EN 16931
// (serviceId, channelId, factoring, presentment…), the factoring contract,
// the description of the content, the penalty rate, the attached file
// (AttachmentFile), the codes of a party in the systems of the parties
// (UniqueCode, TransactionPartnerCode, which the binding does not map, its
// section 4.3.1), its department, its legal address and its bank accounts
// (AccountInfo) go to the national blocks. The second InvoiceSumGroup, in
// another currency, the groups of lines with their totals (GroupEntry and
// the sums of InvoiceItemGroup), the balance (Balance), the penalty
// (PenaltySum) and the deliverer of the invoice (InvoiceDeliverer) have no
// EN 16931 term nor field: they are kept as extensions.
//
// # Choices
//
// The binding leaves some correspondences open, or gives them in a way that
// the model cannot follow; the package decides as follows.
//
//   - e-arve repeats several values (the invoice number in the attribute
//     invoiceId and in PaymentId, the registration codes in the attributes,
//     the name of the buyer in PayerName, the totals of the lines, of the
//     VAT and of the file, the currency, the due date…). Marshal writes them
//     from the EN 16931 value. Parse reads a repeated value that gives
//     another value into the national block when the model has a field for
//     it (InvoiceID, PayerName…), and keeps it as an extension otherwise (a
//     line total that does not match the line), so that nothing is lost and
//     a file written by Marshal reads back to the same invoice.
//   - PaymentInfo requires a payment reference (PaymentRefId, of digits
//     only, at most 20) or a payment description. A remittance information
//     (BT-83) of digits only is written as PaymentRefId, another as
//     PaymentDescription; without one, the description of the payment is
//     the invoice number, as the binding maps PaymentDescription to BT-1.
//     The name of the beneficiary (PayToName) is that of the payee (BT-59),
//     else of the seller (BT-27): another name goes to the national block,
//     and does not create a payee.
//   - The binding maps TaricCode to BT-157 with the scheme HS, but HS is a
//     code list of item classifications (UNTDID 7143), not a scheme of item
//     identifiers: TaricCode is read as an item classification (BT-158) of
//     list HS, and EAN, which the binding gives the scheme "EN", as a GTIN
//     (BT-157, scheme 0160).
//   - The bank accounts of a party (AccountInfo) are not payment
//     instructions: BT-84 and BT-86 come from PaymentInfo only. Marshal
//     writes the payment accounts of the credit transfers after the first
//     one in the accounts of the seller, and the debited account (BT-91) in
//     those of the buyer.
//   - The payment means type code (BT-81) has no element in version 1.2: an
//     invoice read from a file without PaymentInfoEN has none, which the
//     EN 16931 rules report once it is written in UBL or CII.
//
// # Limits
//
// Marshal writes a file even when a value that the schema requires is
// missing from the invoice (the registration code of the seller, a payment
// account…): validate.XML checks an e-arve file against the schema 1.2.EN
// and reports it. The blocks of the EN extension are not checked by the
// schema. The bank files of e-arve (the e-invoice transport file of the
// banks and its responses) and the operators that carry the invoices are
// outside the package, as is the XBRL GL VAT declaration that Estonia
// plans from 2027.
//
// The schema e-invoice_ver1.2.EN.xsd is that of ITL, compiled into the
// package by go generate in internal/schema (its SHA-256 is checked). ITL
// states no licence for the schema nor for its examples (EE_einvoice_1.2.zip):
// the examples are not copied into this repository, the tests read them
// from the directory named by FX_EARVE (see conformance/fetch.sh), and the
// test files of the package are fictitious.
package earve
