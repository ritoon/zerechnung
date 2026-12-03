// Package onlineszamla reads and writes the invoice data of Online Számla
// 3.0, the Hungarian system of the NAV (Nemzeti Adó- és Vámhivatal, the tax
// and customs administration) to which sellers report the data of every
// invoice they issue: the InvoiceData document of the schema
// invoiceData.xsd.
//
// Online Számla is not a syntax of EN 16931: it is the schema of the data
// that a Hungarian seller reports, not an invoice exchanged with the buyer,
// and its data differ from those of EN 16931 (amounts in forints, VAT
// content of the simplified invoices, line VAT amounts, references to the
// modified invoice and lines). Parse turns the invoice data into an
// invoice.Invoice, the model of packages cii and ubl, following the mapping
// below: the data that EN 16931 carries goes to the EN 16931 fields, the
// rest to the national blocks of the model (see invoice.Hungary), so that
// the invoice can be written in UBL or CII and validated against the
// EN 16931 rules, cii.Marshal and ubl.Marshal reporting the Hungarian data
// as lost in strict mode. Marshal writes an invoice.Invoice as invoice
// data, from its national blocks and its EN 16931 fields, so that an
// invoice read from UBL or CII can be reported.
//
// Reading is tolerant: any namespace prefix is accepted (the namespaces are
// checked), values are trimmed, a value that cannot be read is reported as
// an Issue while the rest of the document is still read, and the elements
// that the model does not carry are kept as extensions (see
// invoice.Extension), which Marshal writes back where the schema places
// them. A document that modifies several invoices (invoiceMain/batchInvoice)
// gives one invoice per modified invoice: ParseAll reads them all, Parse the
// first one.
//
// Nothing is sent to the NAV: the requests of its API (manageInvoice,
// queryInvoiceData…), their authentication, their signature and the
// encoding of the data in them are outside the package, as are the
// annulment of an invoice (InvoiceAnnulment, invoiceAnnulment.xsd) and the
// eÁFA (the VAT return drafted by the NAV).
//
// # Mapping
//
// The main correspondences between EN 16931 and the invoice data, by the
// local names of the elements:
//
//   - BT-1 Invoice number: invoiceNumber. BT-2 Issue date:
//     invoiceIssueDate. The completeness indicator (the data are the
//     invoice itself) goes to the national block.
//   - BT-3 Invoice type code: Online Számla has none. A document with an
//     invoiceReference (a modification of an earlier invoice) is read as a
//     corrected invoice (384), an invoice with selfBillingIndicator as a
//     self-billed invoice (389), an invoice whose lines are all advance
//     payments (advanceIndicator) as an advance invoice (386), any other
//     invoice as 380. Marshal writes invoiceReference for 384 and for a
//     credit note (381 and the other codes of invoice.IsCreditNoteType),
//     whose quantities and amounts it writes negative, as Online Számla
//     reports a reduction; it writes selfBillingIndicator for 389.
//   - BG-3 Preceding invoice reference: invoiceReference. BT-25
//     originalInvoiceNumber; modifyWithoutMaster and modificationIndex go to
//     the national block. Online Számla has no date of the preceding
//     invoice (BT-26) and a single reference.
//   - BT-5 Invoice currency code: currencyCode, and exchangeRate the rate
//     to the forint (invoice.CurrencyExchange; 1 for an invoice in forints).
//     BT-6 VAT accounting currency and BT-111 VAT total in accounting
//     currency: HUF and invoiceVatAmountHUF, for an invoice in another
//     currency. The other amounts in forints (unitPriceHUF,
//     lineNetAmountHUF…) go to the national blocks; Marshal computes those
//     that the invoice does not give from the amounts and the exchange rate.
//   - BT-72 Actual delivery date: invoiceDeliveryDate (written from BT-72,
//     else from BT-74). BG-14 Invoicing period:
//     invoiceDeliveryPeriodStart and invoiceDeliveryPeriodEnd.
//   - BT-9 Payment due date: paymentDate. BT-81 Payment means type code:
//     paymentMethod, TRANSFER (30; written for 30, 31, 42 and 58), CASH
//     (10), CARD (48; written for 48, 54 and 55), VOUCHER and OTHER (ZZZ;
//     OTHER written for any other code). BT-84 Payment account identifier:
//     supplierBankAccountNumber, an IBAN or a Hungarian account number
//     (8-8 or 8-8-8 digits, kept as a proprietary identifier).
//   - BT-11 Project reference, BT-12 Contract reference, BT-13 Purchase
//     order reference and BT-16 Despatch advice reference: the first
//     projectNumber, contractNumber, orderNumber and deliveryNote of
//     conventionalInvoiceInfo, whose lists stay whole in the national block.
//   - BG-4 Seller: supplierInfo. BT-27 supplierName. BT-32 Seller tax
//     registration identifier: supplierTaxNumber, the Hungarian tax number
//     (taxpayerId, vatCode and countyCode, written 12345678-2-41, see
//     invoice.FormatHungarianTaxNumber). BT-31 Seller VAT identifier:
//     communityVatNumber. BG-5 Seller postal address: supplierAddress.
//   - BG-7 Buyer: customerInfo. customerVatStatus (DOMESTIC, OTHER,
//     PRIVATE_PERSON) goes to the national block; without one, Marshal
//     writes DOMESTIC for a buyer with a Hungarian tax number, OTHER for a
//     buyer with another identifier, PRIVATE_PERSON otherwise. BT-44
//     customerName. The Hungarian tax number of the buyer
//     (customerTaxNumber) goes to its tax registration identifier, as that
//     of the seller; BT-48 Buyer VAT identifier: communityVatNumber; the tax
//     number of a buyer outside the Union (thirdStateTaxId) goes to the
//     national block. BG-8 Buyer postal address: customerAddress. As
//     section 2.1.4.1 of the interface specification requires, the name and
//     the address of a private person are not reported: Marshal does not
//     write them.
//   - BG-11 Seller tax representative party: fiscalRepresentativeInfo,
//     whose tax number gives BT-63 (HU and the taxpayer identifier).
//   - The addresses: simpleAddress, whose additionalAddressDetail is BT-35,
//     or detailedAddress, whose street, public place category and number
//     give BT-35, building, staircase, floor and door BT-36, and lot number
//     BT-162, the parts staying in the national block of the party (see
//     invoice.HungaryAddress); countryCode, region (the country
//     subdivision), postalCode and city. Marshal writes the detailed address of the national block, or a
//     simple address that joins the address lines. The postal code 0000,
//     that of an address without one (section 2.1.3), is read as none and
//     written for none.
//   - BG-25 Invoice line: line. BT-126 lineNumber, BT-153 lineDescription,
//     BT-129 quantity, BT-130 unitOfMeasure (PIECE H87, KILOGRAM KGM, TON
//     TNE, KWH, DAY, HOUR HUR, MINUTE MIN, MONTH MON, LITER LTR, KILOMETER
//     KMT, CUBIC_METER MTQ, METER MTR, LINEAR_METER LM, CARTON CT, PACK PK;
//     unitOfMeasureOwn, OWN, in the national block, and written for a code
//     outside this list), BT-146 Item net price unitPrice (the price with
//     VAT on a simplified invoice: the net price is then derived), BT-131
//     lineNetAmount, BG-27 the lineDiscountData (BT-136 discountValue,
//     BT-138 discountRate, BT-139 discountDescription), BT-155 the
//     productCodeOwnValue or productCodeValue of category OWN. The
//     lineDeliveryDate of an aggregate invoice goes to the line delivery
//     date of the model, a term of the EXTENDED profile. The other product codes (VTSZ, SZJ, KN…), the nature
//     of the line, the advance payment data, the reference to a modified
//     line, the line VAT and gross amounts go to the national block of the
//     line.
//   - BG-23 VAT breakdown: summaryByVatRate (summarySimplified of a
//     simplified invoice). BT-116 vatRateNetAmount, BT-117
//     vatRateVatAmount, BT-118 and BT-119 the vatRate, BT-120 the reason of
//     its exemption or of its case out of scope.
//   - BT-118, BT-119, BT-151, BT-152 VAT category code and rate: the
//     vatRate of a line or of the breakdown. vatPercentage, a fraction
//     (0.27), gives the standard rate (S; zero rated, Z, for 0); the
//     vatContent of a simplified invoice, the share of VAT in the price with
//     VAT, gives the rate it comes from (0.2126 gives 27); vatExemption the
//     exempt category (E), with the rate 0, intra-Community (K) for the
//     cases KBAET and KBAUK, export (G) for EAM; vatOutOfScope and
//     noVatCharge the category out of scope (O); vatDomesticReverseCharge
//     the reverse charge (AE, rate 0); marginSchemeIndicator the exempt
//     category, rate 0, the margin scheme staying in the national block;
//     vatAmountMismatch the rate it gives. Marshal writes S and Z as
//     vatPercentage (vatContent on a simplified invoice), AE as
//     vatDomesticReverseCharge, E, K and G as vatExemption whose case is
//     that of the national block or TAM, KBAET and EAM, O as vatOutOfScope
//     whose case is that of the national block or ATK, with the exemption
//     reason (BT-120, else BT-121); the other categories (L, M, B) are
//     written as their rate, their category lost.
//   - BG-22 Document totals: BT-109 invoiceNetAmount, BT-110
//     invoiceVatAmount, BT-112 invoiceGrossAmount; the sum of the line net
//     amounts (BT-106) and the amount due (BT-115), which Online Számla does
//     not give, are derived, and so are the net amounts of a simplified
//     invoice, whose amounts include VAT: the VAT is the gross amount times
//     the VAT content, rounded to two decimals.
//   - BG-20, BG-21 Document allowances and charges: Online Számla has none.
//     Marshal writes each as a line without quantity
//     (lineExpressionIndicator false) after the invoice lines, with the
//     reason as description and a negative net amount for an allowance.
//
// The category of the invoice (NORMAL, SIMPLIFIED, AGGREGATE), its form
// (PAPER, ELECTRONIC, EDI, UNKNOWN), the accounting delivery date, the
// indicators of periodical settlement, small business, utility settlement
// and cash accounting, the merged item indicator, the named data
// (additionalInvoiceData), the lists of conventionalInvoiceInfo, the group
// member tax numbers, the individual exemption and the excise licence
// number have no EN 16931 term: they stay in the national blocks. Marshal
// writes NORMAL and ELECTRONIC when the national block gives no category
// or form. The product fee data (productFeeSummary, lineProductFeeContent),
// the new means of transport and the purchase of diesel oil stay as
// extensions.
//
// # Losses
//
// From Online Számla to EN 16931, the national blocks and the extensions
// keep everything that Parse reads, and Marshal writes it back: the
// examples of the NAV, read, written and read again, give the same
// invoice. Written in UBL or CII, the invoice loses its national blocks,
// its exchange rate and the tax number of the buyer, which cii.Marshal and
// ubl.Marshal report in strict mode.
//
// From EN 16931 to Online Számla, Marshal omits, or reports by a *LossError
// with MarshalOptions.Strict, what the invoice data cannot carry: the type
// codes other than 380, 384, 386 and 389 (credit notes included), the notes
// (BG-1), the tax point date and code (BT-7, BT-8), the buyer reference
// (BT-10), the sales order, receiving advice, tender and invoiced object
// references (BT-14, BT-15, BT-17, BT-18), the additional documents
// (BG-24), the buyer accounting reference (BT-19), the business process
// (BT-23), a VAT accounting currency other than HUF (BT-6, BT-111), the
// date of the preceding invoice and the references after the first (BT-26,
// BG-3), the trading names, identifiers, legal registrations, electronic
// addresses and contacts of the seller and of the buyer (BT-28 to BT-30,
// BT-33, BT-34, BG-6, BT-45 to BT-47, BT-49, BG-9), the payee (BG-10), the
// delivery information (BG-13), the payment means after the first and their
// texts, account names, BIC, cards and direct debits (BG-16, BT-82, BT-85,
// BT-86, BG-18, BT-89 to BT-91), the remittance information (BT-83), the
// payment terms (BT-20), the amounts paid and rounded (BT-113, BT-114), the
// charges collected on behalf of a third party (BG-34), the line notes,
// object identifiers, order line references and accounting references
// (BT-127, BT-128, BT-132, BT-133), the line periods (BG-26), the gross
// price, its discount and its base quantity (BT-147 to BT-150), the line
// charges and the line allowances after the first (BG-28, BG-27), the item
// descriptions, buyer and standard identifiers, classifications, countries
// of origin and attributes (BT-154, BT-156 to BT-159, BG-32), the data of
// the EXTENDED profile, the national blocks of other countries and the
// extensions that the schema does not place.
//
// # Limits
//
// Online Számla gives the Hungarian tax number of the seller, not an
// identifier that EN 16931 accepts in its place: an invoice read from it
// whose seller has no community VAT number breaks BR-CO-26 once written in
// UBL or CII, and a line without unit price or quantity, which Online
// Számla admits (lineExpressionIndicator false), breaks BR-22, BR-23 or
// BR-26. Some examples of the NAV are not consistent themselves (a total
// with VAT that is not the sum of the net and VAT totals): Parse reads the
// totals as written.
//
// Marshal writes a document even when a value that the schema requires is
// missing from the invoice (the tax number of the seller, the exchange rate
// of an invoice in another currency): validate.XML checks the invoice data
// against the schema and reports it. The business validations that the NAV
// runs on reception (its ERROR and WARN messages: the check digit of a tax
// number, the sums of the amounts, the consistency of a modification with
// the modified invoice…) are not checked. Marshal writes a single invoice,
// in invoiceMain/invoice, or in a batchInvoice when the national block gives
// its index; it does not write a document that modifies several invoices.
//
// # Sources
//
// The schemas are those of the NAV: invoiceData.xsd and invoiceBase.xsd of
// its repository github.com/nav-gov-hu/Online-Invoice (commit cc7a775) and
// common.xsd of github.com/nav-gov-hu/Common (tag Common-1.0.RC3), under the
// MIT licence, compiled into the package by go generate in internal/schema
// (their SHA-256 is checked). The mapping follows the interface
// specification of the NAV (Online Invoice System, Invoice Data Reporting,
// Description of the REST API Interface, version 3.0 of 12 February 2026),
// chapter 2. Seven of the examples of the NAV (folder "sample/Data sample"
// of the same repository) are copied into testdata, with their licence;
// the tests read the others from the directory named by FX_ONLINESZAMLA
// (see conformance/fetch.sh).
package onlineszamla
