// Package ubltr reads, writes and seals Turkish invoices in UBL-TR 1.2.1: the
// customization of UBL 2.1 of the Turkish Revenue Administration (Gelir
// İdaresi Başkanlığı, GİB) for the e-Fatura, the invoice exchanged between
// taxpayers registered with the GİB, and the e-Arşiv, the invoice to the
// other buyers. The package follows the UBL-TR 1.2.1 package of the GİB
// (UBL-TR1.2.1_Paketi.zip: schemas, examples and style sheets), its
// guides (UBLTR_1.2.1_Kilavuzlar.zip, code lists version 1.43 of 27 July
// 2026) and its e-Fatura package (e-FaturaPaketi (29).zip: schematron and
// signed examples).
//
// UBL-TR keeps the namespaces and the element names of UBL 2.1 and
// restricts them in place: an invoice is an Invoice of UBL 2.1 whose
// customization identifier (cbc:CustomizationID) is TR1.2, which IsUBLTR
// looks for. Package ubl reads it too, as a UBL invoice; package ubltr reads
// it as UBL-TR understands it. Parse turns it into an invoice.Invoice, the
// model of packages cii and ubl, so that an invoice read from UBL-TR can be
// written in the other syntaxes, and validated against the EN 16931 rules
// once written in UBL or CII. The data that EN 16931 carries goes to the EN
// 16931 fields, following the syntax binding of EN 16931 to UBL where UBL-TR
// keeps its elements, and the list below; the rest goes to the national
// blocks of the model (see invoice.Turkey), so that cii.Marshal or
// ubl.Marshal write the invoice read, reporting the national data as lost in
// strict mode. Reading is tolerant: values are trimmed, elements are
// recognized in any order, a value that cannot be read is reported as an
// Issue while the rest of the document is still read, and the elements and
// attributes that the model does not carry are kept as extensions (see
// invoice.Extension).
//
// Marshal writes an invoice as UBL-TR, in the order of the schema, from its
// national blocks and its EN 16931 fields. The EN 16931 data that UBL-TR
// cannot carry is dropped, or reported by a *LossError when
// MarshalOptions.Strict is set. A UBL-TR invoice is written back as it was
// read, in the layout of Marshal, but for its extensions.
//
// # Scenarios and types
//
// The scenario of the invoice (cbc:ProfileID) is TEMELFATURA (basic
// invoice), TICARIFATURA (commercial invoice, which the buyer accepts or
// rejects), EARSIVFATURA (e-Arşiv), IHRACAT (export), YOLCUBERABERFATURA
// (tax-free sale to a traveller), KAMU (public administration), OZELFATURA,
// HKS, ENERJI, ILAC_TIBBICIHAZ, YATIRIMTESVIK or IDIS; the type of invoice
// (cbc:InvoiceTypeCode) is SATIS (sale), IADE (return), TEVKIFAT (with VAT
// withholding), TEVKIFATIADE, ISTISNA (exempt), OZELMATRAH (special tax
// base), IHRACKAYITLI (sale for export), SGK, KOMISYONCU, HKSSATIS,
// HKSKOMISYONCU, KONAKLAMAVERGISI, SARJ, SARJANLIK, TEKNOLOJIDESTEK or one
// of the YTB types of the investment incentive (YTBSATIS…). UBL-TR has no
// credit note: the return of goods is an invoice of type IADE of the party
// that returns them. The invoice type code (BT-3) is 381 for a return (IADE,
// TEVKIFATIADE, YTBIADE, YTBTEVKIFATIADE) and 380 otherwise; Marshal writes
// IADE for 381 and SATIS for the other codes when the national block holds
// no type, and TEMELFATURA when it holds no scenario.
//
// # Amounts
//
// UBL-TR gives the amounts of the invoice as the examples of the GİB do:
// the total of the lines (cac:LegalMonetaryTotal/cbc:LineExtensionAmount)
// before their allowances and charges, the totals of the allowances and
// charges (cbc:AllowanceTotalAmount, cbc:ChargeTotalAmount) of the lines
// and of the document, the percentage of an allowance or a charge as a
// fraction (cbc:MultiplierFactorNumeric 0.05 for 5 %). The total without
// VAT (BT-109) is cbc:TaxExclusiveAmount; the sum of the net amounts of the
// lines (BT-106), the sums of the allowances and charges of the document
// (BT-107, BT-108) and the total VAT (BT-110) are derived.
//
// The taxes of the invoice (cac:TaxTotal) hold a subtotal per tax and rate:
// those of VAT (KDV, tax type 0015) are the VAT breakdown (BG-23), as are
// those without tax type, as two examples of the GİB give them, which
// Marshal writes back without it (see invoice.TurkeyVAT); the
// others (the special consumption tax ÖTV, 0071, the special communication
// tax ÖİV, 4080…) go to the national block, as do the withholdings
// (cac:WithholdingTaxTotal: the VAT withheld by the buyer of a TEVKIFAT
// invoice, codes 601 to 627…). UBL-TR counts the other taxes in the total
// with taxes (BT-112) and deducts the withholdings from the amount due
// (BT-115), which EN 16931 does not foresee: such an invoice, once written
// in UBL or CII, breaks the EN 16931 rules on the totals (BR-CO-15,
// BR-CO-16). The VAT category of a subtotal (BT-118, BT-151), which UBL-TR
// does not give, is S when it has a rate or a tax, E otherwise; the code of
// its exemption reason is that of the UBL-TR list (301, 351…), not a VATEX
// code (BT-121), and goes to the national block.
//
// # Mapping
//
// The main correspondences between EN 16931 and UBL-TR, by the names of
// the elements:
//
//   - BT-1 Invoice number: cbc:ID. BT-2 Issue date: cbc:IssueDate, and its
//     time cbc:IssueTime. BT-3: see above. The UUID of the invoice (ETTN,
//     cbc:UUID), which Marshal derives, when the national block has none,
//     from the seller, the number and the date of the invoice. The copy
//     indicator: cbc:CopyIndicator.
//   - BT-5 Invoice currency code: cbc:DocumentCurrencyCode. BT-6 VAT
//     accounting currency: cbc:TaxCurrencyCode. The exchange rate of the
//     invoice (cac:PricingExchangeRate): CurrencyExchange.
//   - BG-1 Invoice note: cbc:Note. BT-12 Contract reference: the first
//     cac:ContractDocumentReference. BT-13 and BT-14 Purchase order and
//     sales order references: cac:OrderReference, its cbc:ID and
//     cbc:SalesOrderID. BT-15 Receiving advice reference and BT-16 Despatch
//     advice reference: the first cac:ReceiptDocumentReference and
//     cac:DespatchDocumentReference. UBL-TR requires the date of each of
//     these documents, which goes to the national block when it is not the
//     issue date of the invoice, which Marshal writes otherwise. BT-19 Buyer
//     accounting reference: cbc:AccountingCost. BG-3 Preceding invoice
//     reference: cac:BillingReference/cac:InvoiceDocumentReference. BG-24
//     Additional supporting documents, with the tender reference (BT-17,
//     type 50) and the invoiced object (BT-18, type 130):
//     cac:AdditionalDocumentReference, its type (cbc:DocumentTypeCode), its
//     first description, its attachment or its URI; the date of a document
//     without date is the issue date of the invoice. BG-14 Invoicing period:
//     cac:InvoicePeriod; its times (cbc:StartTime, cbc:EndTime), which
//     UBL-TR requires for the charging of an electric vehicle, go to the
//     national block.
//   - BG-4 Seller and BG-7 Buyer: cac:AccountingSupplierParty and
//     cac:AccountingCustomerParty. BG-11 Seller tax representative:
//     cac:TaxRepresentativeParty. BT-27, BT-44 Names: cac:PartyName, or the
//     first and family names of cac:Person. BT-32 Tax registration
//     identifier: the identifier of scheme VKN (tax number) or TCKN
//     (identity number), which every party has; the other identifiers
//     (MERSISNO, TICARETSICILNO…) are the party identifiers (BT-29, BT-46),
//     with their scheme. BT-31, BT-48 VAT identifiers:
//     cac:PartyTaxScheme/cbc:CompanyID; its tax scheme is the tax office of
//     the party. BT-30, BT-47 Legal registration identifiers:
//     cac:PartyLegalEntity/cbc:CompanyID. BT-34, BT-49 Electronic
//     addresses: cbc:EndpointID. BG-6, BG-9 Contacts: cac:Contact. BG-5,
//     BG-8 Postal addresses: cac:PostalAddress, the street being the first
//     address line, the city or province (il) the city, the region the
//     country subdivision; the district (ilçe), the building, the door
//     number… go to the national block, and the name of the country,
//     which UBL-TR requires, is Türkiye for the country code TR and the
//     code itself for the other countries, unless the national block gives
//     it. The other data of cac:Person, its nationality, its bank account
//     and its identity document (the passport and the account to which the
//     VAT is refunded of the traveller of a tax-free sale, the buyer
//     cac:BuyerCustomerParty), goes to the national block.
//   - BG-13 Delivery information: the first cac:Delivery, its date (BT-72),
//     its address (cac:DeliveryAddress) and its party (cac:DeliveryParty);
//     an Incoterms code (cac:DeliveryTerms/cbc:ID of scheme INCOTERMS) is
//     the delivery terms of the invoice.
//   - BG-16 Payment instructions: cac:PaymentMeans, its code (BT-81), its
//     note (BT-82), the account of the payee (BT-84) and that of the payer
//     (BT-91); the currency, the bank and the branch of the account go to
//     the national block. BT-20 Payment terms and BT-9 Due date:
//     cac:PaymentTerms, its note and cbc:PaymentDueDate.
//   - BG-20, BG-21 Allowances and charges of the document, and BG-27, BG-28
//     those of the lines: cac:AllowanceCharge, its reason, its amount, its
//     base amount and its percentage. UBL-TR gives them no VAT category nor
//     reason code.
//   - BG-22 Totals: cbc:TaxExclusiveAmount (BT-109), cbc:TaxInclusiveAmount
//     (BT-112), cbc:PayableRoundingAmount (BT-114) and cbc:PayableAmount
//     (BT-115).
//   - BG-25 Invoice line: cac:InvoiceLine, its identifier, its notes, its
//     quantity and unit (BT-129, BT-130), its net amount (BT-131), the line
//     of the order (BT-132) and its price (BT-146). Its VAT subtotal gives
//     its rate (BT-152); Marshal writes it from the net amount and the rate
//     of the line. BG-31 Item: its name, description, identifiers of the
//     seller and of the buyer, its standard identifier (BT-157, the first
//     cac:AdditionalItemIdentification, with its scheme), its classification
//     (BT-158) and its country of origin (BT-159); its brand, model and
//     manufacturer's identifier, its instances (cac:ItemInstance: the
//     serial numbers of a machine of the investment incentive or of a
//     charging unit, a lot…), and the delivery of the goods of an export
//     invoice (address, Incoterms, customs tariff number, mode of transport,
//     packages), go to the national block.
//
// The signature of the invoice (cac:Signature, which UBL-TR requires) is
// derived from the seller (see invoice.TurkeySignature). Marshal writes the
// UBL extension that receives the XML signature of the invoice empty: the
// schema of UBL-TR, which requires an element there, reports it until the
// invoice is signed.
//
// Package validate checks a UBL-TR invoice against the schema of the UBL-TR
// package and against the UBL-TR schematron of the GİB (rule set
// validate.Turkey, applied to every UBL-TR invoice), which also checks the
// form of the XAdES signature placed in the UBL extension, and verifies
// that signature as VerifySignature does.
//
// # Seal
//
// An e-Fatura or e-Arşiv invoice is sealed with the financial electronic
// seal (mali mühür) of the taxpayer, whose certificate Kamu SM, the
// certification authority of TÜBİTAK, issues with the tax number (VKN) of
// the taxpayer as serial number of its subject, or of the private
// integrator that issues the invoice for it; a sole proprietor may sign it
// with its qualified electronic signature (nitelikli elektronik imza),
// whose certificate gives its identity number (TCKN). The seal is an
// enveloped XAdES-BES signature in the first UBL extension, which
// cac:Signature refers to by its Id. Sign writes it as the signed examples
// of the e-Fatura package of the GİB show it and as the UBL-TR schematron
// requires it (one transform per reference, xades:SigningTime and
// xades:SigningCertificate, no RSA-SHA1); ReadSignature checks it and
// describes it; VerifySignature checks it, the signer that cac:Signature
// names and the certificate, against the roots and the revocation data it
// is given, and reports each problem under a TR-SIG rule (see
// SignatureRules). Signed is how package validate tells a signed invoice.
//
// UBL-TR has no element for the subject code of a note (BT-21), the VAT
// point date (BT-7, BT-8), the buyer reference (BT-10), the project
// reference (BT-11), the business process (BT-23), whose place the scenario
// takes, the trading names (BT-28, BT-45), the second and third address
// lines (BT-36, BT-162…), the payee (BG-10), the remittance information
// (BT-83), the name and the BIC of the account of the payee (BT-85, BT-86),
// the payment cards (BG-18), the mandate and the creditor reference (BT-89,
// BT-90), the VAT total in accounting currency (BT-111), the amount already
// paid (BT-113), the VAT categories and reason codes of the allowances and
// charges, the VATEX code of an exemption (BT-121), the charges collected
// on behalf of a third party (BG-34), the period of a line (BG-26), its
// object identifier (BT-128) and accounting reference (BT-133), the gross
// price and the base quantity of the price (BT-147 to BT-150) and the
// attributes of an item (BG-32): Marshal drops them, or reports them in
// strict mode, as it does for a VAT category other than the one it derives
// (BT-118, BT-151) and for the totals that differ from those that Parse
// derives (BT-106 to BT-108, BT-110).
package ubltr
