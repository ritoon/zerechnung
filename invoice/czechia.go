package invoice

import (
	"reflect"
	"strconv"
)

// Czechia holds the data of a Czech invoice in ISDOC 6.0.2, the national
// format of the Czech association ICT Unie, that the EN 16931 fields of the
// model do not carry. It is the national block of the invoice;
// Party.Czechia, Line.Czechia, VATBreakdown.Czechia, PaymentMeans.Czechia
// and AdditionalDocument.Czechia hold the ISDOC data of these values.
// Package isdoc reads and writes these blocks; the other packages do not
// carry them (see NationalData).
//
// ISDOC gives its amounts in the local currency of the issuer (the Czech
// crown, LocalCurrencyCode) and, for an invoice in a foreign currency
// (ForeignCurrencyCode), in that currency too, in the elements whose name
// ends with Curr. The EN 16931 fields hold the amounts in the currency of
// the invoice (BT-5): the foreign currency when there is one, the local one
// otherwise. The fields whose name starts with Local hold the amounts in the
// local currency of an invoice in a foreign currency.
//
// ISDOC requires values that the EN 16931 fields give, or from which they
// are derived: the type of document from the type code (BT-3), the amounts
// with VAT of the lines and of the VAT breakdown from their amounts without
// VAT, the amounts in the local currency from the exchange rate, the
// differences after the deposits from the amounts and the deposits. Package
// isdoc writes them from the EN 16931 fields when the blocks leave them
// empty, and reads them into the blocks only when the document gives
// another value, so that an invoice written by isdoc.Marshal reads back to
// the same invoice.
type Czechia struct {
	// DocumentType is the type of the document (DocumentType) when it is
	// not the one that isdoc.Marshal derives from the type code (BT-3): 1
	// invoice (380 and the other codes), 2 credit note (381), 3 debit note
	// (383), 4 proforma invoice without VAT (386), 5 tax document on a
	// received advance payment (daňový zálohový list), 6 credit note of such
	// a document, 7 simplified tax document.
	DocumentType string
	// SubDocumentType is a finer type of document (SubDocumentType), from
	// the code list of the maintainer SubDocumentTypeOrigin.
	SubDocumentType       string
	SubDocumentTypeOrigin string
	// TargetConsolidator, ClientOnTargetConsolidator and ClientBankAccount
	// identify the consolidator of the invoices of the buyer (a code of the
	// list of the Czech Banking Association), the buyer in the system of the
	// issuer and the account of the buyer, which issuers of many invoices to
	// consumers give.
	TargetConsolidator         string
	ClientOnTargetConsolidator string
	ClientBankAccount          string
	// UUID is the universally unique identifier of the invoice (UUID), which
	// ISDOC requires. isdoc.Marshal derives one from the seller, the number
	// and the issue date of the invoice when it is empty.
	UUID string
	// EgovFlag marks a document of the state administration (EgovFlag);
	// ISDSID, FileReference and ReferenceNumber are the identifier of the
	// message in the data boxes (ISDS_ID), the file number (spisová
	// značka) and the reference number (číslo jednací) of the document in
	// the records of the administration.
	EgovFlag        bool
	ISDSID          string
	FileReference   string
	ReferenceNumber string
	// EgovClassifiers are the classifiers of the accounting of the state
	// (EgovClassifiers/EgovClassifier).
	EgovClassifiers []string
	// IssuingSystem identifies the system that issued the invoice
	// (IssuingSystem).
	IssuingSystem string
	// AgreementReference is the reference of the agreement of the buyer to
	// receive electronic invoices (ElectronicPossibilityAgreementReference),
	// which ISDOC requires, possibly empty.
	AgreementReference string
	// CurrRate and RefCurrRate are the exchange rate of the foreign currency
	// and the quantity of that currency to which it applies (CurrRate,
	// RefCurrRate: 25.10 crowns for 1 euro) when they are not the ones that
	// the model gives: CurrencyExchange.Rate and 1 for an invoice in a
	// foreign currency, 1 and 1 otherwise.
	CurrRate    Decimal
	RefCurrRate Decimal
	// SellerSupplier and BuyerCustomer are the parties SellerSupplierParty
	// (the seller, when it is not the accounting supplier) and
	// BuyerCustomerParty (the buyer, when it is not the accounting
	// customer).
	SellerSupplier *Party
	BuyerCustomer  *Party
	// AnonymousCustomer is the anonymous buyer of a simplified tax document
	// (AnonymousCustomerParty), which replaces the buyer (BG-7).
	AnonymousCustomer *CzechiaAnonymousCustomer
	// Orders are the data of the orders (OrderReferences/OrderReference) that
	// the model does not carry, index by index: of the first one, whose
	// identifiers are BT-14 (SalesOrderID) and BT-13 (ExternalOrderID), the
	// other data; of the next ones, all their data.
	Orders []CzechiaOrder
	// DeliveryNotes are the data of the delivery notes
	// (DeliveryNoteReferences/DeliveryNoteReference), index by index: of the
	// first one, whose identifier is BT-16, the other data; of the next
	// ones, all their data.
	DeliveryNotes []CzechiaDocument
	// OriginalDocuments are the data of the documents that the invoice
	// corrects (OriginalDocumentReferences/OriginalDocumentReference) that
	// the preceding invoice references (BG-3) do not carry, index by index:
	// their UUID and the identifier that the lines reference.
	OriginalDocuments []CzechiaDocument
	// Contracts are the data of the contracts
	// (ContractReferences/ContractReference), index by index: of the first
	// one, whose identifier is BT-12, the other data; of the next ones, all
	// their data. ISDOC requires the issue date of a contract and its last
	// valid date, or that it has none.
	Contracts []CzechiaContract
	// NonTaxedDeposits are the paid advances without VAT (zálohové listy)
	// that the invoice deducts (NonTaxedDeposits/NonTaxedDeposit).
	NonTaxedDeposits []CzechiaDeposit
	// TaxedDeposits are the advances with VAT (daňové zálohové listy) that
	// the invoice deducts (TaxedDeposits/TaxedDeposit), whose amounts the
	// VAT breakdown gives as already claimed.
	TaxedDeposits []CzechiaTaxedDeposit
	// AlreadyClaimedTaxExclusiveAmount and AlreadyClaimedTaxInclusiveAmount
	// are the amounts without and with VAT of the advances with VAT that
	// the invoice deducts (LegalMonetaryTotal/AlreadyClaimedTaxExclusiveAmount
	// and AlreadyClaimedTaxInclusiveAmount). ISDOC gives the paid amount
	// (BT-113) as these advances with VAT and the advances without VAT
	// (PaidDepositsAmount).
	AlreadyClaimedTaxExclusiveAmount Decimal
	AlreadyClaimedTaxInclusiveAmount Decimal
	// The amounts of LegalMonetaryTotal in the local currency, for an
	// invoice in a foreign currency, when they are not the amounts in the
	// currency of the invoice converted at the exchange rate.
	LocalTaxExclusiveAmount               Decimal
	LocalTaxInclusiveAmount               Decimal
	LocalAlreadyClaimedTaxExclusiveAmount Decimal
	LocalAlreadyClaimedTaxInclusiveAmount Decimal
	LocalPayableRoundingAmount            Decimal
	LocalPaidDepositsAmount               Decimal
	LocalPayableAmount                    Decimal
	// AlternateBankAccounts are other accounts of the seller to which the
	// invoice can be paid (PaymentMeans/AlternateBankAccounts).
	AlternateBankAccounts []CzechiaBankAccount
}

// CzechiaAnonymousCustomer is the anonymous buyer of a simplified tax
// document (AnonymousCustomerParty).
type CzechiaAnonymousCustomer struct {
	ID       string // ID, the identifier of the buyer
	IDScheme string // IDScheme, the scheme of that identifier
}

// CzechiaOrder is an order of an ISDOC invoice (OrderReference).
type CzechiaOrder struct {
	// SalesOrderID and ExternalOrderID are the identifiers of the order at
	// the seller and at the buyer, which BT-14 and BT-13 give for the first
	// order.
	SalesOrderID    string
	ExternalOrderID string
	// IssueDate and ExternalOrderIssueDate are the dates of the order at the
	// seller and at the buyer.
	IssueDate              Date
	ExternalOrderIssueDate Date
	UUID                   string // UUID of the order
	ISDSID                 string // ISDS_ID, the identifier of the message in the data boxes
	FileReference          string // FileReference, the file number of the order
	ReferenceNumber        string // ReferenceNumber, its reference number
	// RefID is the identifier that the lines use to reference the order
	// (the attribute id, see CzechiaLine.OrderRef).
	RefID string
}

// CzechiaDocument is a delivery note or a corrected document of an ISDOC
// invoice (DeliveryNoteReference, OriginalDocumentReference).
type CzechiaDocument struct {
	ID        string // ID of the document
	IssueDate Date   // IssueDate of the document
	UUID      string // UUID of the document
	RefID     string // the attribute id, which the lines reference
}

// CzechiaContract is a contract of an ISDOC invoice (ContractReference).
type CzechiaContract struct {
	ID        string // ID of the contract
	UUID      string // UUID of the contract
	IssueDate Date   // IssueDate of the contract
	// LastValidDate is the last date of validity of the contract
	// (LastValidDate), Unbounded that it has none
	// (LastValidDateUnbounded).
	LastValidDate   Date
	Unbounded       bool
	ISDSID          string // ISDS_ID
	FileReference   string // FileReference
	ReferenceNumber string // ReferenceNumber
	RefID           string // the attribute id, which the lines reference
}

// CzechiaDeposit is a paid advance without VAT that an ISDOC invoice
// deducts (NonTaxedDeposit).
type CzechiaDeposit struct {
	ID             string  // ID of the advance invoice
	VariableSymbol string  // VariableSymbol under which it was paid
	Amount         Decimal // DepositAmount, in the currency of the invoice
	LocalAmount    Decimal // DepositAmount in the local currency, for an invoice in a foreign currency, when it is not converted
}

// CzechiaTaxedDeposit is an advance with VAT that an ISDOC invoice deducts
// (TaxedDeposit).
type CzechiaTaxedDeposit struct {
	ID                 string  // ID of the advance invoice
	VariableSymbol     string  // VariableSymbol under which it was paid
	TaxableAmount      Decimal // TaxableDepositAmount, in the currency of the invoice
	TaxInclusiveAmount Decimal // TaxInclusiveDepositAmount, in the currency of the invoice
	// LocalTaxableAmount and LocalTaxInclusiveAmount are these amounts in
	// the local currency, for an invoice in a foreign currency, when they
	// are not converted at the exchange rate.
	LocalTaxableAmount      Decimal
	LocalTaxInclusiveAmount Decimal
	// Category is the VAT of the advance (ClassifiedTaxCategory).
	Category CzechiaTaxCategory
}

// CzechiaTaxCategory is a VAT category of an ISDOC advance
// (ClassifiedTaxCategory).
type CzechiaTaxCategory struct {
	Rate Decimal // Percent
	// CalculationMethod is the method of calculation of the VAT
	// (VATCalculationMethod): 0 from the amount without VAT (zdola), 1 from
	// the amount with VAT (shora).
	CalculationMethod string
	// NotApplicable marks an amount outside the scope of VAT (VATApplicable
	// false).
	NotApplicable bool
	// ReverseCharge is the domestic reverse charge of the amount
	// (LocalReverseCharge).
	ReverseCharge *CzechiaReverseCharge
}

// CzechiaReverseCharge is the subject of a supply under the domestic
// reverse charge of the Czech VAT law (LocalReverseCharge, § 92a to § 92i
// of zákon o DPH).
type CzechiaReverseCharge struct {
	// Code is the subject of the supply (LocalReverseChargeCode): 1 gold, 2
	// emission allowances, 4 construction and assembly work, 5 waste,
	// or another code of the list of the Financial Administration.
	Code     string
	Quantity Decimal // LocalReverseChargeQuantity
	UnitCode string  // its unitCode
}

// CzechiaBankAccount is a bank account of an ISDOC invoice (the group
// BankAccount).
type CzechiaBankAccount struct {
	ID       string // ID, the number of the account
	BankCode string // BankCode, the code of the bank
	Name     string // Name, the name of the bank
	IBAN     string // IBAN
	BIC      string // BIC
}

// CzechiaParty is the ISDOC data of a party (PartyType).
type CzechiaParty struct {
	// UserID and CatalogFirmID are the number of the company or of its
	// establishment in the system of the user (PartyIdentification/UserID)
	// and its international number, such as a GLN
	// (PartyIdentification/CatalogFirmIdentification). The identifier of
	// the party (PartyIdentification/ID, its IČO) is its legal registration
	// identifier (BT-30, BT-47), or the location identifier (BT-71) of the
	// place of delivery.
	UserID        string
	CatalogFirmID string
	// BuildingNumber is the number of the building of the postal address
	// (BuildingNumber), which the first address line (BT-35, BT-50, BT-75)
	// gives after the street.
	BuildingNumber string
	// CountryName is the name of the country of the postal address
	// (Country/Name), which ISDOC requires.
	CountryName string
	// TaxSchemes are the tax identifiers of the party (PartyTaxScheme) that
	// are not its VAT identifier (TaxScheme VAT: BT-31, BT-48, BT-63) nor,
	// for the seller, its tax registration identifier (TaxScheme TIN,
	// BT-32).
	TaxSchemes []CzechiaTaxScheme
	// Register is the entry of the party in the commercial register
	// (RegisterIdentification). Its preformatted form (Preformatted) is the
	// additional legal information of the seller (BT-33).
	Register *CzechiaRegister
}

// CzechiaTaxScheme is a tax identifier of a party (PartyTaxScheme).
type CzechiaTaxScheme struct {
	CompanyID string // CompanyID, the identifier
	TaxScheme string // TaxScheme, its scheme (VAT, TIN…)
}

// CzechiaRegister is an entry in the commercial register
// (RegisterIdentification): its court, its number and its date, or its
// preformatted form.
type CzechiaRegister struct {
	KeptAt  string // RegisterKeptAt, the court that keeps the register
	FileRef string // RegisterFileRef, the number of the entry
	Date    Date   // RegisterDate, the date of the entry
	// Preformatted is the preformatted form of the entry (Preformatted) of
	// a party other than the seller, whose preformatted entry is BT-33.
	Preformatted string
}

// CzechiaLine is the ISDOC data of an invoice line (InvoiceLine).
type CzechiaLine struct {
	// TaxAmount is the VAT of the line in the local currency
	// (LineExtensionTaxAmount) when it is not the difference of its amounts
	// with and without VAT.
	TaxAmount Decimal
	// TaxInclusiveAmount is the amount of the line with VAT, in the currency
	// of the invoice (LineExtensionAmountTaxInclusive), when it is not its
	// net amount (BT-131) plus its VAT at its rate (BT-152), rounded to the
	// cent.
	TaxInclusiveAmount Decimal
	// UnitPriceTaxInclusive is the unit price with VAT in the local currency
	// (UnitPriceTaxInclusive) when it is not the unit price without VAT
	// plus its VAT at the rate of the line.
	UnitPriceTaxInclusive Decimal
	// LocalNetAmount, LocalTaxInclusiveAmount and LocalUnitPrice are the
	// amounts of the line without and with VAT and its unit price without
	// VAT in the local currency (LineExtensionAmount,
	// LineExtensionAmountTaxInclusive, UnitPrice), for an invoice in a
	// foreign currency, when they are not converted at the exchange rate.
	LocalNetAmount          Decimal
	LocalTaxInclusiveAmount Decimal
	LocalUnitPrice          Decimal
	// AmountBeforeDiscount and TaxInclusiveAmountBeforeDiscount are the
	// amounts of the line without and with VAT before its discount, in the
	// local currency (LineExtensionAmountBeforeDiscount,
	// LineExtensionAmountTaxInclusiveBeforeDiscount).
	AmountBeforeDiscount             Decimal
	TaxInclusiveAmountBeforeDiscount Decimal
	// CalculationMethod is the method of calculation of the VAT of the line
	// (VATCalculationMethod) when it is 1, from the amount with VAT
	// (shora); isdoc.Marshal writes 0, from the amount without VAT (zdola),
	// when it is empty.
	CalculationMethod string
	// ReverseCharge is the subject of the supply under the domestic reverse
	// charge (LocalReverseCharge), which makes the VAT category of the line
	// AE.
	ReverseCharge *CzechiaReverseCharge
	// VATNote is the provision of the law that exempts the line from VAT
	// (VATNote) when it is not the exemption reason (BT-120) of its VAT
	// breakdown.
	VATNote string
	// SecondarySellerID and TertiarySellerID are other identifiers of the
	// item by the seller (SecondarySellersItemIdentification,
	// TertiarySellersItemIdentification).
	SecondarySellerID string
	TertiarySellerID  string
	// StoreBatches are the batches or serial numbers of the item
	// (Item/StoreBatches/StoreBatch).
	StoreBatches []CzechiaStoreBatch
	// EgovClassifier is the classifier of the accounting of the state of
	// the line (EgovClassifier).
	EgovClassifier string
	// OrderRef is the identifier of the order of the line (the attribute
	// ref of OrderReference, see CzechiaOrder.RefID), whose line is BT-132.
	OrderRef string
	// DeliveryNote, OriginalDocument and Contract are the references of the
	// line to a delivery note, a corrected document and a contract, by the
	// identifier of their attribute id (DeliveryNoteReference,
	// OriginalDocumentReference, ContractReference).
	DeliveryNote     *CzechiaLineReference
	OriginalDocument *CzechiaLineReference
	Contract         *CzechiaLineReference
}

// CzechiaLineReference is the reference of a line to a document of the
// invoice: the attribute ref and the line of the document (LineID, or
// ParagraphID for a contract).
type CzechiaLineReference struct {
	Ref    string
	LineID string
}

// CzechiaStoreBatch is a batch or a serial number of an item (StoreBatch).
type CzechiaStoreBatch struct {
	Name           string  // Name
	Note           string  // Note
	ExpirationDate Date    // ExpirationDate
	Specification  string  // Specification
	Quantity       Decimal // Quantity
	UnitCode       string  // its unitCode
	// BatchOrSerialNumber is B for a batch, S for a serial number.
	BatchOrSerialNumber string
	SealSeriesID        string // SealSeriesID, the number of the duty stamp
}

// CzechiaVAT is the ISDOC data of a VAT breakdown (TaxSubTotal).
type CzechiaVAT struct {
	// TaxInclusiveAmount is the amount with VAT of the breakdown, in the
	// currency of the invoice, when it is not its taxable amount plus its
	// VAT (BT-116 plus BT-117).
	TaxInclusiveAmount Decimal
	// AlreadyClaimedTaxableAmount, AlreadyClaimedTaxAmount and
	// AlreadyClaimedTaxInclusiveAmount are the amounts of the advances with
	// VAT at the rate of the breakdown that the invoice deducts, in the
	// currency of the invoice.
	AlreadyClaimedTaxableAmount      Decimal
	AlreadyClaimedTaxAmount          Decimal
	AlreadyClaimedTaxInclusiveAmount Decimal
	// The amounts of the breakdown in the local currency, for an invoice in
	// a foreign currency, when they are not converted at the exchange rate.
	LocalTaxableAmount                    Decimal
	LocalTaxAmount                        Decimal
	LocalTaxInclusiveAmount               Decimal
	LocalAlreadyClaimedTaxableAmount      Decimal
	LocalAlreadyClaimedTaxAmount          Decimal
	LocalAlreadyClaimedTaxInclusiveAmount Decimal
	// TaxScheme is the tax scheme of the breakdown (TaxCategory/TaxScheme),
	// VAT when it is empty.
	TaxScheme string
}

// CzechiaPayment is the ISDOC data of a payment (Payment).
type CzechiaPayment struct {
	// Amount is the amount of the payment (PaidAmount), which ISDOC gives in
	// the local currency only, when it is not the amount due for payment of
	// the only payment of the invoice (BT-115, in the local currency for an
	// invoice in a foreign currency).
	Amount Decimal
	// PartialPayment is the attribute partialPayment, as written (true or
	// false): whether a partial payment is allowed.
	PartialPayment string
	// DocumentID and IssueDate are the receipt of a payment in cash or by
	// card (Details/DocumentID and IssueDate).
	DocumentID string
	IssueDate  Date
	// DueDate is the due date of the payment (Details/PaymentDueDate) when
	// it is not the payment due date of the invoice (BT-9).
	DueDate Date
	// BankCode and BankName are the code and the name of the bank of the
	// account of the payee (BankCode, Name).
	BankCode string
	BankName string
	// VariableSymbol is the variable symbol of the payment (VariableSymbol)
	// when it is not the remittance information (BT-83); ConstantSymbol and
	// SpecificSymbol are its constant and specific symbols.
	VariableSymbol string
	ConstantSymbol string
	SpecificSymbol string
}

// CzechiaAttachment is the ISDOC data of an attachment (Supplement).
type CzechiaAttachment struct {
	// Preview marks the attachment that shows the invoice (the attribute
	// preview), such as its PDF.
	Preview bool
	// DigestMethod and DigestValue are the digest of the attached file
	// (DigestMethod/@Algorithm, DigestValue, in base64) when the invoice
	// does not hold the file (BT-125), from which isdoc.Marshal computes
	// it.
	DigestMethod string
	DigestValue  string
}

// nationalCzechia appends to out the fields of the Czech blocks that are
// set (see NationalData).
func (inv *Invoice) nationalCzechia(out []string) []string {
	add := func(prefix string, v any) {
		out = appendSet(out, "EXT "+prefix+".", reflect.ValueOf(v).Elem())
	}
	if inv.Czechia != nil {
		add("Czechia", inv.Czechia)
	}
	for _, p := range []struct {
		role  string
		party *Party
	}{
		{"Seller", &inv.Seller}, {"Buyer", &inv.Buyer}, {"ShipTo", inv.ShipTo},
	} {
		if p.party != nil && p.party.Czechia != nil {
			add(p.role+".Czechia", p.party.Czechia)
		}
	}
	for i := range inv.PaymentMeans {
		if c := inv.PaymentMeans[i].Czechia; c != nil {
			add("PaymentMeans["+strconv.Itoa(i)+"].Czechia", c)
		}
	}
	for i := range inv.AdditionalDocuments {
		if c := inv.AdditionalDocuments[i].Czechia; c != nil {
			add("AdditionalDocuments["+strconv.Itoa(i)+"].Czechia", c)
		}
	}
	for i := range inv.Lines {
		if c := inv.Lines[i].Czechia; c != nil {
			add("Lines["+strconv.Itoa(i)+"].Czechia", c)
		}
	}
	for i := range inv.VATBreakdown {
		if c := inv.VATBreakdown[i].Czechia; c != nil {
			add("VATBreakdown["+strconv.Itoa(i)+"].Czechia", c)
		}
	}
	return out
}
