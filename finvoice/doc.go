// Package finvoice reads and writes invoices in Finvoice, the Finnish XML
// format of Finanssiala (Finance Finland, versions 3.0 and 2.01 of its
// schema): the format of the e-invoices that Finnish banks and operators
// exchange, for companies and for consumers.
//
// Parse turns a Finvoice document into an invoice.Invoice, the model of
// packages cii and ubl, so that an invoice read from one syntax can be
// written in the others, and validated against the EN 16931 rules once
// written in UBL or CII. The data that EN 16931 carries goes to the
// EN 16931 fields, following the column EN16931 of the Finvoice 3.0 data
// list of Finanssiala (Finvoice_def_3_0.xls, DATA LIST 17.12.2020) and the
// list below; the type of the document, the transmission details of the
// message and the payment instruction go to the national block of the
// model (see invoice.Finland), so that cii.Marshal or ubl.Marshal write the
// invoice read, reporting the national data as lost in strict mode. Reading
// is tolerant: values are trimmed, elements are recognized in any order, a
// value that cannot be read is reported as an Issue while the rest of the
// document is still read, and the elements and attributes that the model
// does not carry are kept as extensions (see invoice.Extension).
//
// Marshal writes an invoice as a Finvoice 3.0 document, encoded in
// ISO-8859-15 as the implementation guidelines of Finanssiala require, in
// the order of the schema, from its national block and its EN 16931 fields.
// The EN 16931 data that Finvoice cannot carry is dropped, or reported by a
// *LossError when MarshalOptions.Strict is set. An invoice read from
// Finvoice 3.0 is written back as it was read; one read from version 2.01
// is written in version 3.0.
//
// # Mapping
//
// The correspondences of the data list, by the local names of the
// elements:
//
//   - BT-1 Invoice number: InvoiceNumber. BT-2 Issue date: InvoiceDate.
//     BT-3 Invoice type code: InvoiceTypeCodeUN. BT-5 Invoice currency
//     code: the attribute AmountCurrencyIdentifier of
//     InvoiceTotalVatIncludedAmount. BT-7, BT-8 VAT point date and its
//     code: VatPointDate and VatPointDateCode.
//   - BT-10 Buyer reference: BuyerReferenceIdentifier. BT-11
//     ProjectReferenceIdentifier, BT-12 AgreementIdentifier, BT-13
//     OrderIdentifier, BT-14 SellerReferenceIdentifier, BT-17
//     TenderReference, BT-18 InvoicedObjectID, BT-19 AccountDimensionText.
//   - BG-1 Invoice note: InvoiceFreeText, and DefinitionDetails, whose
//     attribute DefinitionCode is the subject code (BT-21) and whose
//     DefinitionValue is the note (BT-22).
//   - BG-3 Preceding invoice reference: OriginalInvoiceNumber and
//     OriginalInvoiceDate, and OriginalInvoiceReference (BT-25, BT-26).
//   - BT-23 Business process: ImplementationCode. BT-24 Specification
//     identifier: SpecificationIdentifier. BT-34, BT-49 Electronic
//     addresses: FromIdentifier and ToIdentifier, with their attribute
//     SchemeID. They are part of MessageTransmissionDetails.
//   - BG-4 Seller: SellerPartyDetails. BT-27 SellerOrganisationName, BT-28
//     SellerOrganisationTradingName, BT-29 SellerCode, BT-30
//     SellerPartyIdentifier, BT-31 SellerOrganisationTaxCode, BG-5 the
//     postal address (BT-35, BT-36 and BT-162 the street names, BT-37
//     town, BT-38 post code, BT-39 subdivision, BT-40 CountryCode), BT-41
//     SellerContactPersonName, BT-42 and BT-43 the phone and e-mail of
//     SellerCommunicationDetails, BT-32 SellerTaxRegistrationText, BT-33
//     SellerAdditionalLegalInfo.
//   - BG-7 Buyer: BuyerPartyDetails, likewise: BT-44 name, BT-45 trading
//     name, BT-46 BuyerCode and SellersBuyerIdentifier, BT-47
//     BuyerPartyIdentifier, BT-48 tax code, BG-8 address, BT-56 contact,
//     BT-57 and BT-58 phone and e-mail.
//   - BG-10 Payee and BG-11 Seller tax representative: AnyPartyDetails
//     whose AnyPartyCode is PaymentReceiver (AnyPartyText MUU
//     MAKSUNSAAJA) and SellerTaxRepr (VEROEDUSTAJA): BT-59 and BT-62 the
//     name, BT-61 AnyPartyIdentifier, BT-63 the tax code, BG-12 the
//     address of the tax representative. The other parties of
//     AnyPartyDetails are kept as extensions.
//   - BG-13 Delivery information: DeliveryPartyDetails, with BT-70 the
//     name and BG-15 the address; BT-71 FinalDestinationName, BT-72
//     DeliveryDate, BT-15 WaybillIdentifier and BT-16
//     DeliveryNoteIdentifier, from DeliveryDetails. BG-14 Invoicing period:
//     InvoicingPeriodStartDate and InvoicingPeriodEndDate.
//   - BG-16 Payment instructions: BT-81 and BT-82 EpiPaymentMeansCode and
//     EpiPaymentMeansText, BT-83 EpiRemittanceInfoIdentifier, BG-17 one
//     payment means per SellerAccountDetails (BT-84 SellerAccountID, BT-85
//     SellerAccountName, BT-86 SellerBic), BG-18 PaymentCardInfo (BT-87,
//     BT-88), BG-19 DirectDebitInfo (BT-89 MandateReference, BT-90
//     CreditorIdentifier, BT-91 DebitedAccountID).
//   - BT-9 Payment due date and BT-20 Payment terms: InvoiceDueDate and
//     PaymentTermsFreeText of PaymentTermsDetails.
//   - BG-20, BG-21 Document allowances and charges: DiscountDetails and
//     ChargeDetails.
//   - BG-22 Document totals: BT-106 RowsTotalVatExcludedAmount, BT-107
//     DiscountsTotalVatExcludedAmount, BT-108
//     ChargesTotalVatExcludedAmount, BT-109 InvoiceTotalVatExcludedAmount,
//     BT-110 InvoiceTotalVatAmount, BT-111 InvoiceTotalVatAccountingAmount
//     (BT-6, its currency), BT-112 InvoiceTotalVatIncludedAmount, BT-113
//     InvoicePaidAmount, BT-114 InvoiceTotalRoundoffAmount, BT-115
//     EpiInstructedAmount.
//   - BG-23 VAT breakdown: VatSpecificationDetails: BT-116 VatBaseAmount,
//     BT-117 VatRateAmount, BT-118 VatCode, BT-119 VatRatePercent, BT-120
//     VatFreeText, BT-121 VatExemptionReasonCode.
//   - BG-25 Invoice line: InvoiceRow. BT-126 RowPositionIdentifier, BT-127
//     RowFreeText, BT-128 InvoicedObjectID, BT-129 InvoicedQuantity and
//     BT-130 its attribute QuantityUnitCodeUN, BT-131 RowVatExcludedAmount,
//     BT-132 RowOrderPositionIdentifier, BT-133 RowAccountDimensionText,
//     BG-26 StartDate and EndDate (BT-134, BT-135), BG-27 the RowDiscount
//     elements and RowProgressiveDiscountDetails, BG-28 RowChargeDetails,
//     BT-146 UnitPriceNetAmount, BT-147 UnitPriceDiscountAmount, BT-148
//     UnitPriceAmount, BT-149 UnitPriceBaseQuantity, BT-151 RowVatCode,
//     BT-152 RowVatRatePercent, BT-153 ArticleName, BT-154
//     ArticleDescription, BT-155 ArticleIdentifier, BT-156
//     BuyerArticleIdentifier, BT-157 EanCode, BT-158
//     ArticleGroupIdentifier, BT-159 CNOriginCountryCode, BG-32
//     RowDefinitionDetails (BT-160, BT-161).
//   - BT-124 External document location: InvoiceUrlText.
//
// Where the data list says nothing, or something the model cannot hold,
// the package decides:
//
//   - BT-150 Item price base quantity unit of measure code: the attribute
//     QuantityUnitCodeUN of UnitPriceAmount, else of UnitPriceNetAmount. The
//     data list gives UnitPriceUnitCode, a free text (kWh/kk), and the code
//     of UnitPriceVatIncludedAmount, a price with VAT that EN 16931 does
//     not know. A price per the unit of the invoiced quantity, without base
//     quantity, leaves BT-150 empty, as UBL cannot write it without BT-149.
//   - BT-3 is INV02 (credit note, 381) or INV01 (invoice, 380) when
//     InvoiceTypeCodeUN is absent, as in version 2.01. A copy (OriginCode
//     Copy) sets Invoice.CopyIndicator.
//   - BT-81 goes to every account of the seller; BT-82, which UBL admits
//     once, to the first one.
//   - BT-123 Supporting document description: the InvoiceUrlNameText at the
//     position of the InvoiceUrlText (section 15 of the guidelines).
//   - An EanCode without SchemeID is a GTIN (scheme 0160).
//   - The date of payment of the instruction (EpiDateOptionDate) is the
//     payment due date (BT-9), as the data list describes it, and the date
//     of the instruction (EpiDate) the issue date. The technical reference
//     of the instruction (EpiReference, "not in use in Finland") is the
//     invoice number, the account (EpiAccountID, EpiBfiIdentifier) the
//     first account of the seller, the beneficiary (EpiNameAddressDetails,
//     EpiBei) the seller: the national block holds them only when they
//     differ.
//   - The line identifier that a row does not give is its position; the net
//     price that it does not give, the price less the discount on the
//     price.
//
// # Limits
//
// Finvoice 1.3 and 2.0 are not supported: Parse returns ErrNotFinvoice for
// a document of these versions, and validate.XML does not recognize it.
// TEAPPSXML 3.0, the format of Tieto that the Finnish operators also
// exchange, is read and written by package teappsxml, which shares the
// national block: Marshal writes the data that TEAPPSXML shares with
// Finvoice (Finland.InvoiceTypeText, Finland.Message,
// Finland.Epi.InstructionID) and reports the TEAPPSXML data of the block
// (Finland.TEAPPSXML) as lost. The SOAP and ebXML envelopes of the transmission
// between banks and operators, and the rendering of the invoice by the XSL
// style sheets of Finanssiala, are outside the package.
//
// Finvoice carries data that EN 16931 does not know, and lacks some that it
// requires: the UBL or CII written from an invoice read in Finvoice breaks
// the EN 16931 rules when the source does. The rows made only of
// SubInvoiceRow elements (summary rows of the electricity invoices) are
// kept as extensions, which Marshal loses. A row that gives only prices and
// amounts with VAT (UnitPriceVatIncludedAmount, RowAmount), as the
// invoices to consumers do, has no line net amount (BT-131). The codes of
// DefinitionCode are those of the business sectors, not the subject codes
// of UNTDID 4451 (BR-CL-08), and the links have no supporting document
// reference (BT-122, BR-52). Version 2.01 gives no code of unit, of
// country or of means of payment: its free units are kept as extensions.
//
// Marshal writes MessageTransmissionDetails only from Finland.Message: the
// operators of the sender and of the receiver, which the schema requires
// there, are not EN 16931 data; without them, the electronic addresses,
// the business process and the specification (BT-34, BT-49, BT-23, BT-24)
// are lost. The payment instruction (EpiDetails) is mandatory: an invoice
// without account of the seller (BT-84) gives a document that the schema
// rejects. Marshal cuts the free texts to the lengths of the schema (notes,
// payment terms, VAT exemption reasons, line notes, item names and
// descriptions), reporting the cut ones; another value longer than the
// schema admits is written as it is, and validate.XML checks a Finvoice
// document against the schema of its version and reports it. The
// characters outside ISO-8859-15 are written as character references.
//
// The schemas are those of Finanssiala (www.finanssiala.fi/en/topics/
// finvoice-standard/, whose materials "are freely usable"), compiled into
// the package by go generate in internal/schema (their SHA-256 is checked).
// The official examples, in version 2.01 of Finanssiala and in version 3.0
// of the application guide of Energiateollisuus for electricity invoices,
// are not copied into this repository, as the licence of the latter is not
// stated: the tests read them from the directory named by FX_FINVOICE (see
// conformance/fetch.sh).
package finvoice
