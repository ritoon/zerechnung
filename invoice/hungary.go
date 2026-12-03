package invoice

import (
	"reflect"
	"strconv"
	"strings"
)

// Hungary holds the invoice data of the Hungarian Online Számla 3.0 system
// (schema invoiceData.xsd of the NAV, the data that every domestic invoice
// is reported with) that the EN 16931 fields of the model do not carry. It
// is the national block of the invoice; Party.Hungary, Line.Hungary and
// VATBreakdown.Hungary hold the Online Számla data of these values. Package
// onlineszamla reads and writes these blocks; the other packages do not
// carry them (see NationalData).
//
// When a value of a national block is set, onlineszamla.Marshal writes it
// rather than the EN 16931 field that onlineszamla.Parse filled from it: the
// lists of ConventionalInfo, the product codes of a line or the detailed
// address of a party are written as they were read, whatever the purchase
// order reference (BT-13), the seller's item identifier (BT-155) or the
// address lines (BT-35 to BT-162) have become.
type Hungary struct {
	// CompletenessIndicator says that the data report is the electronic
	// invoice itself (completenessIndicator, section 2.6.2 of the interface
	// specification).
	CompletenessIndicator bool
	// BatchIndex is the position of the invoice in a document that modifies
	// several invoices (batchInvoice/batchIndex), from 1; 0 for a document
	// that holds a single invoice (invoiceMain/invoice).
	BatchIndex int
	// ModifyWithoutMaster and ModificationIndex come with the reference to
	// the modified invoice (invoiceReference), whose number is the first
	// preceding invoice reference (BT-25): the modified invoice was not
	// reported (modifyWithoutMaster) and the sequence number of the
	// modification (modificationIndex, from 1).
	ModifyWithoutMaster bool
	ModificationIndex   int
	// Category is the type of the invoice (invoiceCategory): NORMAL,
	// SIMPLIFIED or AGGREGATE. onlineszamla.Marshal writes NORMAL when it is
	// empty.
	Category string
	// Appearance is the form of the invoice (invoiceAppearance): PAPER,
	// ELECTRONIC, EDI or UNKNOWN. onlineszamla.Marshal writes ELECTRONIC
	// when it is empty.
	Appearance string
	// AccountingDeliveryDate is the date of supply for accounting purposes
	// (invoiceAccountingDeliveryDate).
	AccountingDeliveryDate Date
	// PeriodicalSettlement, SmallBusiness, UtilitySettlement and
	// CashAccounting are the indicators of a periodic settlement
	// (periodicalSettlement), of a small business taxpayer
	// (smallBusinessIndicator), of a settlement of a public utility
	// (utilitySettlementIndicator) and of the cash accounting scheme
	// (cashAccountingIndicator).
	PeriodicalSettlement bool
	SmallBusiness        bool
	UtilitySettlement    bool
	CashAccounting       bool
	// SelfBilling says that the invoice is self-billed (selfBillingIndicator)
	// when its type code (BT-3) does not say so: the modification (384) of a
	// self-billed invoice.
	SelfBilling bool
	// PaymentMethod is the method of payment (paymentMethod) when the type
	// code of the first payment means (BT-81) does not give it: VOUCHER,
	// which shares the code ZZZ with OTHER.
	PaymentMethod string
	// ConventionalInfo holds the references of the invoice
	// (conventionalInvoiceInfo); the first order, delivery note, contract
	// and project numbers are also BT-13, BT-16, BT-12 and BT-11.
	ConventionalInfo *HungaryConventionalInfo
	// AdditionalData are the additional data of the invoice
	// (additionalInvoiceData).
	AdditionalData []HungaryData
	// MergedItems says that the lines merge several items
	// (mergedItemIndicator).
	MergedItems bool
	// NetAmountHUF and GrossAmountHUF are the total without VAT
	// (invoiceNetAmountHUF) and the total with VAT (invoiceGrossAmountHUF)
	// in forints, kept when they are not the totals themselves (BT-109 and
	// BT-112 of an invoice in HUF). The VAT total in forints of an invoice
	// in another currency is BT-111.
	NetAmountHUF   Decimal
	GrossAmountHUF Decimal
}

// HungaryConventionalInfo holds the references of an invoice
// (conventionalInvoiceInfo) or of a line (conventionalLineInfo), each a list
// of values, in the order of the schema.
type HungaryConventionalInfo struct {
	OrderNumbers                []string // orderNumbers/orderNumber
	DeliveryNotes               []string // deliveryNotes/deliveryNote
	ShippingDates               []string // shippingDates/shippingDate
	ContractNumbers             []string // contractNumbers/contractNumber
	SupplierCompanyCodes        []string // supplierCompanyCodes/supplierCompanyCode
	CustomerCompanyCodes        []string // customerCompanyCodes/customerCompanyCode
	DealerCodes                 []string // dealerCodes/dealerCode
	CostCenters                 []string // costCenters/costCenter
	ProjectNumbers              []string // projectNumbers/projectNumber
	GeneralLedgerAccountNumbers []string // generalLedgerAccountNumbers/generalLedgerAccountNumber
	SupplierGLNs                []string // glnNumbersSupplier/glnNumber
	CustomerGLNs                []string // glnNumbersCustomer/glnNumber
	MaterialNumbers             []string // materialNumbers/materialNumber
	ItemNumbers                 []string // itemNumbers/itemNumber
	EkaerIDs                    []string // ekaerIds/ekaerId
}

// HungaryData is an additional data of an invoice (additionalInvoiceData)
// or of a line (additionalLineData).
type HungaryData struct {
	Name        string // dataName, such as X00001_MJ
	Description string // dataDescription
	Value       string // dataValue
}

// HungaryParty holds the Online Számla data of a party that the EN 16931
// fields do not carry. The Hungarian tax number of a party
// (supplierTaxNumber, customerTaxNumber, fiscalRepresentativeTaxNumber) is
// its tax registration identifier (Party.TaxRegistrationID, BT-32 for the
// seller), written 12345678-2-41 (see FormatHungarianTaxNumber).
type HungaryParty struct {
	// GroupMemberTaxNumber is the tax number of the member of a VAT group
	// (groupMemberTaxNumber), written like the tax number.
	GroupMemberTaxNumber string
	// VATStatus is the VAT status of the buyer (customerVatStatus):
	// DOMESTIC, OTHER or PRIVATE_PERSON.
	VATStatus string
	// ThirdStateTaxID is the tax identifier of a buyer of a country outside
	// the European Union (thirdStateTaxId).
	ThirdStateTaxID string
	// BankAccount is the bank account of the buyer
	// (customerBankAccountNumber) or of the fiscal representative
	// (fiscalRepresentativeBankAccountNumber); that of the seller is the
	// payment account of the payment means (BT-84).
	BankAccount string
	// Address holds the parts of a detailed address (detailedAddress),
	// which the address lines of the EN 16931 address join.
	Address *HungaryAddress
	// IndividualExemption says that the seller has the individual tax
	// exemption (individualExemption); ExciseLicence is its excise licence
	// number (exciseLicenceNum).
	IndividualExemption bool
	ExciseLicence       string
}

// HungaryAddress holds the parts of a detailed address (detailedAddress)
// that the city, the postal code, the region and the country of the EN 16931
// address do not give.
type HungaryAddress struct {
	StreetName          string // streetName
	PublicPlaceCategory string // publicPlaceCategory: utca, út, tér…
	Number              string // number
	Building            string // building
	Staircase           string // staircase
	Floor               string // floor
	Door                string // door
	LotNumber           string // lotNumber
}

// HungaryVATRate is the part of a VAT rate of Online Számla (VatRateType)
// that the VAT category code and rate of EN 16931 do not give: the VAT
// content of a simplified invoice, the case of an exemption, of a
// transaction out of scope or of a VAT amount mismatch, the margin scheme
// and the absence of VAT charge.
type HungaryVATRate struct {
	// Content is the VAT content of a gross amount (vatContent, 0.2126 for
	// the rate of 27 %), the rate of a simplified invoice.
	Content Decimal
	// Case is the case of the exemption (vatExemption/case: AAM, TAM,
	// KBAET, KBAUK, EAM, NAM), of the transaction out of the scope of VAT
	// (vatOutOfScope/case: ATK, EUFAD37, EUFADE, EUE, HO) or of the VAT
	// amount mismatch (vatAmountMismatch/case: REFUNDABLE_VAT,
	// NONREFUNDABLE_VAT), or UNKNOWN.
	Case string
	// Reason is the reason of the exemption or of the transaction out of
	// scope of a line (vatExemption/reason, vatOutOfScope/reason); that of
	// a VAT breakdown is its exemption reason (BT-120).
	Reason string
	// MarginScheme is the margin scheme (marginSchemeIndicator):
	// TRAVEL_AGENCY, SECOND_HAND, ARTWORK or ANTIQUES.
	MarginScheme string
	// AmountMismatch says that the VAT rate is that of a VAT amount that
	// does not follow from the taxable amount (vatAmountMismatch/vatRate).
	AmountMismatch bool
	// NoVATCharge says that no VAT is charged (noVatCharge).
	NoVATCharge bool
}

// HungaryVAT holds the Online Számla data of a VAT breakdown
// (summaryByVatRate, or summarySimplified for a simplified invoice).
type HungaryVAT struct {
	// VAT is the part of the VAT rate (vatRate) that the VAT category code
	// and rate (BT-118, BT-119) do not give; its reason is the exemption
	// reason (BT-120).
	VAT HungaryVATRate
	// GrossAmount is the amount with VAT of the rate (vatRateGrossAmount, or
	// vatContentGrossAmount for a simplified invoice).
	GrossAmount Decimal
	// NetAmountHUF, VATAmountHUF and GrossAmountHUF are the amounts in
	// forints (vatRateNetAmountHUF, vatRateVatAmountHUF,
	// vatRateGrossAmountHUF or vatContentGrossAmountHUF), kept when they
	// are not the amounts themselves (invoice in HUF).
	NetAmountHUF   Decimal
	VATAmountHUF   Decimal
	GrossAmountHUF Decimal
}

// HungaryLine holds the Online Számla data of a line (line).
type HungaryLine struct {
	// ModifiedLine and LineOperation reference the line that a modification
	// changes (lineModificationReference: lineNumberReference, and
	// lineOperation, CREATE or MODIFY).
	ModifiedLine  string
	LineOperation string
	// OtherLines are the lines this one refers to
	// (referencesToOtherLines/referenceToOtherLine).
	OtherLines []string
	// Advance says that the line is an advance payment, or the deduction of
	// one (advanceData/advanceIndicator); AdvanceInvoice,
	// AdvancePaymentDate and AdvanceExchangeRate are the invoice, the date
	// and the exchange rate of the deducted advance payment
	// (advancePaymentData).
	Advance             bool
	AdvanceInvoice      string
	AdvancePaymentDate  Date
	AdvanceExchangeRate Decimal
	// ProductCodes are the product codes of the line (productCodes); the
	// first own code (OWN) is also the seller's item identifier (BT-155).
	ProductCodes []HungaryProductCode
	// NoExpression says that the line has no natural unit of measure
	// (lineExpressionIndicator false): quantity, unit and unit price are
	// not given.
	NoExpression bool
	// Nature is the nature of the line (lineNatureIndicator): PRODUCT,
	// SERVICE or OTHER.
	Nature string
	// UnitOfMeasureOwn is the unit of measure of the invoice when it is
	// none of the units of the schema (unitOfMeasureOwn, with
	// unitOfMeasure OWN).
	UnitOfMeasureOwn string
	// UnitPrice is the unit price with VAT of a line of a simplified invoice
	// (unitPrice), whose net price (BT-146) is derived; UnitPriceHUF is the
	// unit price in forints (unitPriceHUF), kept when it is not the unit
	// price itself.
	UnitPrice    Decimal
	UnitPriceHUF Decimal
	// VAT is the part of the VAT rate of the line (lineVatRate) that the
	// VAT category code and rate (BT-151, BT-152) do not give.
	VAT HungaryVATRate
	// VATAmount and GrossAmount are the VAT amount (lineVatAmount) and the
	// amount with VAT (lineGrossAmountNormal, or lineGrossAmountSimplified
	// for a simplified invoice) of the line.
	VATAmount   Decimal
	GrossAmount Decimal
	// NetAmountHUF, VATAmountHUF and GrossAmountHUF are the amounts of the
	// line in forints (lineNetAmountHUF, lineVatAmountHUF and
	// lineGrossAmountNormalHUF or lineGrossAmountSimplifiedHUF), kept when
	// they are not the amounts themselves.
	NetAmountHUF   Decimal
	VATAmountHUF   Decimal
	GrossAmountHUF Decimal
	// Intermediated says that the line is a service of an intermediary
	// (intermediatedService).
	Intermediated bool
	// ExchangeRate is the exchange rate of a line of an aggregate invoice
	// (aggregateInvoiceLineData/lineExchangeRate), whose date of supply is
	// Line.DeliveryDate.
	ExchangeRate Decimal
	// ConventionalInfo holds the references of the line
	// (conventionalLineInfo).
	ConventionalInfo *HungaryConventionalInfo
	// AdditionalData are the additional data of the line
	// (additionalLineData).
	AdditionalData []HungaryData
}

// HungaryProductCode is a product code of a line (productCode).
type HungaryProductCode struct {
	// Category is the code list (productCodeCategory): VTSZ, SZJ, KN, AHK,
	// CSK, KT, EJ, TESZOR, OWN or OTHER.
	Category string
	Value    string // productCodeValue
	OwnValue string // productCodeOwnValue
}

// FormatHungarianTaxNumber writes a Hungarian tax number from its parts:
// the taxpayer identifier (taxpayerId, 8 digits), the VAT code (vatCode, 1
// digit) and the county code (countyCode, 2 digits), as 12345678-2-41. The
// missing trailing parts are left out (12345678, 12345678-2); a missing VAT
// code before a county code leaves its place empty (12345678--41).
func FormatHungarianTaxNumber(taxpayerID, vatCode, countyCode string) string {
	switch {
	case countyCode != "":
		return taxpayerID + "-" + vatCode + "-" + countyCode
	case vatCode != "":
		return taxpayerID + "-" + vatCode
	}
	return taxpayerID
}

// SplitHungarianTaxNumber splits a Hungarian tax number written as
// FormatHungarianTaxNumber writes it, or as its 8 or 11 digits, or as a
// Hungarian VAT identifier (HU12345678, the taxpayer identifier alone). ok is
// false when s is none of these.
func SplitHungarianTaxNumber(s string) (taxpayerID, vatCode, countyCode string, ok bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "HU")
	digits := func(v string, n int) bool {
		if len(v) != n {
			return false
		}
		for i := range len(v) {
			if v[i] < '0' || v[i] > '9' {
				return false
			}
		}
		return true
	}
	if strings.Contains(s, "-") {
		parts := strings.Split(s, "-")
		if len(parts) > 3 || !digits(parts[0], 8) {
			return "", "", "", false
		}
		taxpayerID = parts[0]
		if len(parts) > 1 && parts[1] != "" {
			if !digits(parts[1], 1) {
				return "", "", "", false
			}
			vatCode = parts[1]
		}
		if len(parts) > 2 {
			if !digits(parts[2], 2) {
				return "", "", "", false
			}
			countyCode = parts[2]
		}
		return taxpayerID, vatCode, countyCode, true
	}
	switch {
	case digits(s, 8):
		return s, "", "", true
	case digits(s, 11):
		return s[:8], s[8:9], s[9:], true
	}
	return "", "", "", false
}

// nationalHungary appends to out the data of the Hungarian blocks, as
// NationalData lists it.
func (inv *Invoice) nationalHungary(out []string) []string {
	add := func(prefix string, v any) {
		out = appendSet(out, "EXT "+prefix+".", reflect.ValueOf(v).Elem())
	}
	if inv.Hungary != nil {
		add("Hungary", inv.Hungary)
	}
	for _, p := range []struct {
		role  string
		party *Party
	}{
		{"Seller", &inv.Seller}, {"Buyer", &inv.Buyer}, {"SellerTaxRepresentative", inv.SellerTaxRepresentative},
	} {
		if p.party != nil && p.party.Hungary != nil {
			add(p.role+".Hungary", p.party.Hungary)
		}
	}
	for i := range inv.Lines {
		if h := inv.Lines[i].Hungary; h != nil {
			add("Lines["+strconv.Itoa(i)+"].Hungary", h)
		}
	}
	for i := range inv.VATBreakdown {
		if h := inv.VATBreakdown[i].Hungary; h != nil {
			add("VATBreakdown["+strconv.Itoa(i)+"].Hungary", h)
		}
	}
	return out
}
