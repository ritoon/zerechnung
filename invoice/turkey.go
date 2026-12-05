package invoice

import (
	"reflect"
	"strconv"
)

// Turkey holds the data of a Turkish invoice in UBL-TR 1.2.1, the
// customization of UBL 2.1 of the Turkish Revenue Administration (Gelir
// İdaresi Başkanlığı, GİB) for the e-Fatura and e-Arşiv invoices, that the
// EN 16931 fields of the model do not carry. It is the national block of the
// invoice; Party.Turkey, Line.Turkey, VATBreakdown.Turkey,
// PaymentMeans.Turkey and AdditionalDocument.Turkey hold the UBL-TR data of
// these values. Package
// ubltr reads and writes these blocks; the other packages do not carry them
// (see NationalData).
//
// UBL-TR requires values that the EN 16931 fields give, or from which they
// are derived: the type of invoice (SATIS, IADE) from the type code (BT-3),
// the signature of the invoice from the seller, the totals of the taxes
// from the VAT breakdown, the totals of the lines from the lines. Package
// ubltr writes them from the EN 16931 fields when the block leaves them
// empty, and reads them into the block only when the document gives
// another value, so that an invoice written by ubltr.Marshal reads back to
// the same invoice.
type Turkey struct {
	// ProfileID is the scenario of the invoice (cbc:ProfileID):
	// TEMELFATURA (basic invoice), TICARIFATURA (commercial invoice, which
	// the buyer accepts or rejects), EARSIVFATURA (e-Arşiv invoice, to a
	// buyer outside e-Fatura), IHRACAT (export), YOLCUBERABERFATURA (tax-free
	// sale to a traveller), KAMU (public administration), OZELFATURA, HKS,
	// ENERJI, ILAC_TIBBICIHAZ, YATIRIMTESVIK or IDIS. ubltr.Marshal writes
	// TEMELFATURA when it is empty.
	ProfileID string
	// TypeCode is the type of invoice (cbc:InvoiceTypeCode) when it is not
	// the one that ubltr.Marshal derives from the type code (BT-3), SATIS
	// (sale) or IADE (return): TEVKIFAT (with VAT withholding),
	// TEVKIFATIADE, ISTISNA (exempt), OZELMATRAH (special tax base),
	// IHRACKAYITLI (sale for export), SGK (to the social security),
	// KOMISYONCU, HKSSATIS, KONAKLAMAVERGISI, SARJ, TEKNOLOJIDESTEK,
	// YTBSATIS…
	TypeCode string
	// UUID is the universally unique identifier of the invoice (cbc:UUID,
	// the ETTN). ubltr.Marshal derives one from the seller, the number and
	// the issue date of the invoice when it is empty.
	UUID string
	// IssueTime is the time of issue (cbc:IssueTime), as written
	// (xs:time, 14:42:00).
	IssueTime string
	// PeriodStartTime and PeriodEndTime are the times of the start and of
	// the end of the invoicing period (cac:InvoicePeriod/cbc:StartTime and
	// cbc:EndTime), as written (xs:time, 06:00:00), whose dates are BT-73
	// and BT-74. UBL-TR requires them, with the dates, for the charging of
	// an electric vehicle (types SARJ and SARJANLIK).
	PeriodStartTime string
	PeriodEndTime   string
	// CustomizationID is the customization identifier
	// (cbc:CustomizationID) when it is not TR1.2, which ubltr.Marshal
	// writes otherwise.
	CustomizationID string
	// PricingCurrency, PaymentCurrency and PaymentAlternativeCurrency are the
	// currencies of the prices, of the payment and of an alternative
	// payment (cbc:PricingCurrencyCode, cbc:PaymentCurrencyCode,
	// cbc:PaymentAlternativeCurrencyCode).
	PricingCurrency            string
	PaymentCurrency            string
	PaymentAlternativeCurrency string
	// TaxExchange, PaymentExchange and PaymentAlternativeExchange are the
	// exchange rates cac:TaxExchangeRate, cac:PaymentExchangeRate and
	// cac:PaymentAlternativeExchangeRate. cac:PricingExchangeRate, which
	// UBL-TR requires for an invoice in a currency other than the Turkish
	// lira, goes to CurrencyExchange.
	TaxExchange                *CurrencyExchange
	PaymentExchange            *CurrencyExchange
	PaymentAlternativeExchange *CurrencyExchange
	// OrderDate is the date of the order (cac:OrderReference/cbc:IssueDate),
	// which UBL-TR requires with its identifier (BT-13). Package ubltr
	// writes the issue date of the invoice when it is empty, and leaves it
	// empty when it reads that date.
	OrderDate Date
	// DespatchDate, ReceiptDate and ContractDate are the dates of the
	// despatch advice, the receipt advice and the contract (the
	// cbc:IssueDate of the first cac:DespatchDocumentReference,
	// cac:ReceiptDocumentReference and cac:ContractDocumentReference, whose
	// identifiers are BT-16, BT-15 and BT-12), which UBL-TR requires, as
	// OrderDate.
	DespatchDate Date
	ReceiptDate  Date
	ContractDate Date
	// ContractScheme is the scheme of the contract identifier (the schemeID
	// of BT-12): YTBNO for the number of an investment incentive
	// certificate (YATIRIMTESVIK).
	ContractScheme string
	// Signatures are the signatures of the invoice (cac:Signature), which
	// UBL-TR requires, when they are not the one that ubltr.Marshal derives
	// from the seller (see TurkeySignature).
	Signatures []TurkeySignature
	// BuyerCustomer and SellerSupplier are the parties
	// cac:BuyerCustomerParty, the buyer abroad of an export invoice or the
	// traveller of a tax-free sale, and cac:SellerSupplierParty.
	BuyerCustomer  *Party
	SellerSupplier *Party
	// Taxes are the taxes of the invoice other than VAT: the subtotals of
	// cac:TaxTotal whose tax type is not 0015, such as the special
	// consumption tax (ÖTV, 0071), the special communication tax (ÖİV,
	// 4080) or the accommodation tax (0059). UBL-TR counts them in the
	// total with taxes (BT-112), which EN 16931 does not foresee.
	Taxes []TurkeyTax
	// Withholding are the taxes that the buyer withholds
	// (cac:WithholdingTaxTotal), such as the VAT withholding (KDV
	// tevkifatı, codes 601 to 627) of a TEVKIFAT invoice. UBL-TR deducts
	// them from the amount due for payment (BT-115).
	Withholding []TurkeyTax
	// TaxAmount is the total of the taxes (cac:TaxTotal/cbc:TaxAmount) when
	// it is not the one that ubltr.Marshal derives: the VAT (BT-110) and the
	// other taxes, less the VAT withheld.
	TaxAmount Decimal
	// WithholdingAmount is the total of the withholdings
	// (cac:WithholdingTaxTotal/cbc:TaxAmount) when it is not their sum.
	WithholdingAmount Decimal
	// LineExtensionAmount, AllowanceTotal and ChargeTotal are the totals of
	// cac:LegalMonetaryTotal (cbc:LineExtensionAmount,
	// cbc:AllowanceTotalAmount, cbc:ChargeTotalAmount) when they are not the
	// ones that ubltr.Marshal derives. UBL-TR gives there, as the examples
	// of the GİB do, the sum of the amounts of the lines before their
	// allowances and charges, and the sums of all the allowances and
	// charges, of the lines and of the document, where EN 16931 gives the
	// sum of the net amounts of the lines (BT-106) and the sums of the
	// allowances and charges of the document (BT-107, BT-108).
	LineExtensionAmount Decimal
	AllowanceTotal      Decimal
	ChargeTotal         Decimal
}

// TurkeySignature is a signature of a UBL-TR invoice (cac:Signature): the
// signatory and the reference of the XML signature that the invoice
// carries in its UBL extensions. ubltr.Marshal derives it from the seller
// when the invoice has none: the identifier of the seller (its tax
// registration identifier, BT-32) of scheme VKN_TCKN, the seller as the
// signatory party, with that identifier and its postal address, and the
// reference #Signature.
type TurkeySignature struct {
	ID       string // cbc:ID, the VKN or TCKN of the signatory
	IDScheme string // its schemeID: VKN_TCKN
	// Party is the signatory party (cac:SignatoryParty): its tax
	// registration identifier (BT-32) or other identifiers and its postal
	// address.
	Party *Party
	// URI is the reference of the XML signature
	// (cac:DigitalSignatureAttachment/cac:ExternalReference/cbc:URI):
	// #Signature, the identifier of the ds:Signature element.
	URI string
}

// TurkeyTax is a tax subtotal of UBL-TR (cac:TaxSubtotal): of a tax other
// than VAT, or of a withholding.
type TurkeyTax struct {
	TaxableAmount Decimal // cbc:TaxableAmount
	TaxAmount     Decimal // cbc:TaxAmount
	// CalculationSequence is the order in which the tax is calculated
	// (cbc:CalculationSequenceNumeric).
	CalculationSequence Decimal
	// Percent is the rate of the tax (cbc:Percent), the share withheld for
	// a withholding (90 for nine tenths).
	Percent Decimal
	// PerUnitAmount is the amount of the tax per unit (cbc:PerUnitAmount),
	// for the quantity BaseUnitMeasure in the unit BaseUnitCode
	// (cbc:BaseUnitMeasure and its unitCode).
	PerUnitAmount   Decimal
	BaseUnitMeasure Decimal
	BaseUnitCode    string
	// CategoryName is the name of the tax category (cac:TaxCategory/cbc:Name).
	CategoryName string
	// ExemptionReasonCode and ExemptionReason are the exemption reason
	// (cac:TaxCategory/cbc:TaxExemptionReasonCode and
	// cbc:TaxExemptionReason), of the UBL-TR code list.
	ExemptionReasonCode string
	ExemptionReason     string
	// TypeCode and Name are the tax (cac:TaxScheme/cbc:TaxTypeCode and
	// cbc:Name): 0071 and ÖTV 1. liste, 4080 and ÖİV… for a tax, 601 to 627
	// (VAT withholding) or 801 to 825 for a withholding.
	TypeCode string
	Name     string
}

// TurkeyVAT is the UBL-TR data of a VAT subtotal of the invoice (a
// cac:TaxSubtotal of tax type 0015, KDV), whose amounts, rate and exemption
// reason text are those of the VAT breakdown (BT-116, BT-117, BT-119,
// BT-120).
type TurkeyVAT struct {
	// ExemptionReasonCode is the code of the exemption reason
	// (cac:TaxCategory/cbc:TaxExemptionReasonCode), of the UBL-TR code
	// list: 301 for the export of goods, 351 for a supply not exempt…
	ExemptionReasonCode string
	// CalculationSequence is the order in which the VAT is calculated
	// (cbc:CalculationSequenceNumeric).
	CalculationSequence Decimal
	// CategoryName is the name of the tax category (cac:TaxCategory/cbc:Name).
	CategoryName string
	// Name is the name of the tax (cac:TaxScheme/cbc:Name) when it is not
	// KDV, which ubltr.Marshal writes otherwise: Katma Değer Vergisi…
	Name string
	// NoTypeCode reports that the subtotal gives no tax type
	// (cac:TaxScheme/cbc:TaxTypeCode), as two examples of exempt invoices
	// of the GİB do: ubltr.Marshal then writes neither the tax type 0015
	// nor the name KDV, but Name when it is set.
	NoTypeCode bool
}

// TurkeyParty is the UBL-TR data of a party.
type TurkeyParty struct {
	// TaxOffice is the tax office of the party
	// (cac:PartyTaxScheme/cac:TaxScheme/cbc:Name), which UBL-TR requires for
	// the seller.
	TaxOffice string
	// TaxIDScheme is the scheme of the tax registration identifier of the
	// party (BT-32) when it is not the one its length gives: VKN for the ten
	// digits of the tax number of a company, TCKN for the eleven of the
	// identity number of a person.
	TaxIDScheme string
	// WebsiteURI is the web site of the party (cbc:WebsiteURI).
	WebsiteURI string
	// IndustryClassificationCode is the industry of the party
	// (cbc:IndustryClassificationCode).
	IndustryClassificationCode string
	// Fax is the fax number of the contact (cac:Contact/cbc:Telefax).
	Fax string
	// RegistrationName is the registered name of the party
	// (cac:PartyLegalEntity/cbc:RegistrationName), whose company identifier
	// (cbc:CompanyID) is the legal registration identifier (BT-30, BT-47).
	RegistrationName string
	// Person is the person of a party without company (cac:Person), whose
	// first and family names give the name of the party (BT-27, BT-44)
	// when it has no cac:PartyName.
	Person *TurkeyPerson
	// Address holds the parts of the postal address that the address of
	// EN 16931 does not carry.
	Address TurkeyAddress
}

// TurkeyPerson is a person (cac:Person).
type TurkeyPerson struct {
	FirstName     string // cbc:FirstName
	FamilyName    string // cbc:FamilyName
	Title         string // cbc:Title
	MiddleName    string // cbc:MiddleName
	NameSuffix    string // cbc:NameSuffix
	NationalityID string // cbc:NationalityID
	// Account is the bank account of the person (cac:FinancialAccount):
	// that of the traveller of a tax-free sale (YOLCUBERABERFATURA), to
	// which the VAT is refunded.
	Account *TurkeyAccount
	// IdentityDocument is the identity document of the person
	// (cac:IdentityDocumentReference): the passport of the traveller of a
	// tax-free sale, which UBL-TR requires for the buyer of type TAXFREE
	// (cac:BuyerCustomerParty, see Turkey.BuyerCustomer).
	IdentityDocument *TurkeyIdentityDocument
}

// TurkeyAccount is a bank account (cac:FinancialAccount).
type TurkeyAccount struct {
	ID       string // cbc:ID, the number or the IBAN of the account
	Currency string // cbc:CurrencyCode, the currency of the account
	// Note is a note on the account (cbc:PaymentNote).
	Note string
	// BranchName and BankName are the names of the branch and of the bank
	// that keep the account (cac:FinancialInstitutionBranch/cbc:Name and
	// its cac:FinancialInstitution/cbc:Name).
	BranchName string
	BankName   string
}

// TurkeyIdentityDocument is an identity document of a person
// (cac:IdentityDocumentReference): its number and its date of issue, which
// the schema requires, its type and the code of its type.
type TurkeyIdentityDocument struct {
	ID        string // cbc:ID, the number of the document
	IssueDate Date   // cbc:IssueDate
	TypeCode  string // cbc:DocumentTypeCode
	Type      string // cbc:DocumentType
}

// Name returns the first, middle and family names of the person, separated
// by spaces.
func (p *TurkeyPerson) Name() string {
	s := p.FirstName
	for _, n := range []string{p.MiddleName, p.FamilyName} {
		if n == "" {
			continue
		}
		if s != "" {
			s += " "
		}
		s += n
	}
	return s
}

// TurkeyAddress holds the parts of a UBL-TR postal address that the
// address of EN 16931 does not carry: the street (cbc:StreetName) is the
// first address line (BT-35…), the city or province (il, cbc:CityName) the
// city (BT-37…), the postal code (cbc:PostalZone) the post code (BT-38…),
// the region (cbc:Region) the country subdivision (BT-39…) and the code of
// the country (cac:Country/cbc:IdentificationCode) the country code
// (BT-40…).
type TurkeyAddress struct {
	ID             string // cbc:ID
	Postbox        string // cbc:Postbox
	Room           string // cbc:Room, the door number
	BlockName      string // cbc:BlockName
	BuildingName   string // cbc:BuildingName
	BuildingNumber string // cbc:BuildingNumber
	// CitySubdivision is the district (ilçe, cbc:CitySubdivisionName),
	// which UBL-TR requires.
	CitySubdivision string
	District        string // cbc:District, the neighbourhood
	// CountryName is the name of the country (cac:Country/cbc:Name), which
	// UBL-TR requires, when it is not Türkiye for the code TR, nor the code
	// of the country, which ubltr.Marshal writes otherwise.
	CountryName string
}

// IsZero reports whether the address holds no data.
func (a TurkeyAddress) IsZero() bool { return a == TurkeyAddress{} }

// TurkeyLine is the UBL-TR data of an invoice line.
type TurkeyLine struct {
	// Notes are the notes of the line after the first one (BT-127).
	Notes []string
	// VAT is the VAT subtotal of the line (the cac:TaxSubtotal of type 0015
	// of its cac:TaxTotal) when it is not the one that ubltr.Marshal
	// derives: the net amount of the line (BT-131) as the taxable amount,
	// its VAT rate (BT-152), and the VAT amount at that rate, rounded to
	// two decimals.
	VAT *TurkeyTax
	// Taxes are the taxes of the line other than VAT (ÖTV, ÖİV…).
	Taxes []TurkeyTax
	// TaxAmount is the total of the taxes of the line
	// (cac:TaxTotal/cbc:TaxAmount) when it is not the sum of its VAT and
	// other taxes.
	TaxAmount Decimal
	// Withholding are the taxes withheld on the line
	// (cac:WithholdingTaxTotal), and WithholdingAmount their total when it
	// is not their sum.
	Withholding       []TurkeyTax
	WithholdingAmount Decimal
	// Keyword, BrandName and ModelName describe the item (cbc:Keyword,
	// cbc:BrandName, cbc:ModelName).
	Keyword   string
	BrandName string
	ModelName string
	// ManufacturerID is the identifier of the item at its manufacturer
	// (cac:ManufacturersItemIdentification/cbc:ID).
	ManufacturerID string
	// OriginCountryName is the name of the country of origin of the item
	// (cac:OriginCountry/cbc:Name, which UBL-TR requires with its code,
	// BT-159), when it is not the code itself, which ubltr.Marshal writes
	// otherwise.
	OriginCountryName string
	// Instances are the instances of the item (cac:Item/cac:ItemInstance):
	// the sequence number and the identifier of a machine, which an
	// invoice of the investment incentive requires for the expenditure type
	// 01 (YATIRIMTESVIK), the serial number of the charging unit of an
	// electric vehicle (type SARJANLIK)…
	Instances []TurkeyItemInstance
	// Delivery is the delivery of the goods of the line (cac:Delivery),
	// which an export invoice (IHRACAT) gives line by line.
	Delivery *TurkeyDelivery
}

// TurkeyItemInstance is an instance of an item (cac:ItemInstance): a
// machine, a unit, a lot of goods.
type TurkeyItemInstance struct {
	// ProductTraceID is the trace identifier of the instance
	// (cbc:ProductTraceID): the sequence number of a machine of the
	// investment incentive (makine teçhizat sıra no).
	ProductTraceID  string
	ManufactureDate Date   // cbc:ManufactureDate
	ManufactureTime string // cbc:ManufactureTime, as written (xs:time)
	BestBeforeDate  Date   // cbc:BestBeforeDate
	RegistrationID  string // cbc:RegistrationID
	// SerialID is the serial number of the instance (cbc:SerialID): the
	// identifier of a machine of the investment incentive (makine ID).
	SerialID string
	// LotNumberID and LotExpiryDate are the number and the expiry date of
	// the lot of the instance (cac:LotIdentification/cbc:LotNumberID and
	// cbc:ExpiryDate).
	LotNumberID   string
	LotExpiryDate Date
}

// TurkeyDelivery is the delivery of the goods of a line (cac:Delivery of
// cac:InvoiceLine), which an export invoice gives: where the goods are
// delivered, under what delivery terms, with their customs tariff number,
// the mode of transport and the packages.
type TurkeyDelivery struct {
	// Address and AddressTR are the delivery address
	// (cac:DeliveryAddress): its parts that the address of EN 16931 carries,
	// and the others.
	Address   Address
	AddressTR TurkeyAddress
	// Terms is the code of the delivery terms
	// (cac:DeliveryTerms/cbc:ID of scheme INCOTERMS): CIF, FOB, EXW…
	Terms string
	// CustomsID is the customs tariff number of the goods (GTİP,
	// cac:Shipment/cac:GoodsItem/cbc:RequiredCustomsID).
	CustomsID string
	// TransportModeCode is the mode of transport
	// (cac:Shipment/cac:ShipmentStage/cbc:TransportModeCode, UN/ECE
	// Recommendation 19: 1 sea, 3 road, 4 air…).
	TransportModeCode string
	// Packages are the packages of the goods
	// (cac:Shipment/cac:TransportHandlingUnit/cac:ActualPackage).
	Packages []TurkeyPackage
}

// TurkeyPackage is a package of goods (cac:ActualPackage).
type TurkeyPackage struct {
	ID       string  // cbc:ID, the number of the package or of the container
	Quantity Decimal // cbc:Quantity
	TypeCode string  // cbc:PackagingTypeCode (UN/ECE Recommendation 21: CN container, BX box…)
}

// TurkeyPayment is the UBL-TR data of a means of payment
// (cac:PaymentMeans).
type TurkeyPayment struct {
	// DueDate is the due date of the payment by this means
	// (cbc:PaymentDueDate); the due date of the invoice (BT-9) is that of
	// the payment terms.
	DueDate Date
	// ChannelCode is the payment channel (cbc:PaymentChannelCode).
	ChannelCode string
	// AccountCurrency is the currency of the account of the payee
	// (cac:PayeeFinancialAccount/cbc:CurrencyCode).
	AccountCurrency string
	// AccountNote is a note on the account of the payee
	// (cac:PayeeFinancialAccount/cbc:PaymentNote): the bank, the branch, the
	// currency of the account…
	AccountNote string
	// BranchName and BankName are the names of the branch and of the bank
	// that keep the account of the payee
	// (cac:FinancialInstitutionBranch/cbc:Name and its
	// cac:FinancialInstitution/cbc:Name).
	BranchName string
	BankName   string
}

// TurkeyAttachment is the UBL-TR data of an additional document
// (cac:AdditionalDocumentReference).
type TurkeyAttachment struct {
	// DocumentType is the type of the document (cbc:DocumentType): XSLT
	// for the style sheet that presents the invoice.
	DocumentType string
	// EncodingCode and CharacterSetCode are the encoding (Base64) and the
	// character set (UTF-8) of the attached document (the attributes
	// encodingCode and characterSetCode of
	// cbc:EmbeddedDocumentBinaryObject), which the GİB gives for the style
	// sheet of the invoice.
	EncodingCode     string
	CharacterSetCode string
}

// nationalTurkey appends to out the fields of the Turkish blocks that are
// set (see NationalData).
func (inv *Invoice) nationalTurkey(out []string) []string {
	add := func(prefix string, v any) {
		out = appendSet(out, "EXT "+prefix+".", reflect.ValueOf(v).Elem())
	}
	if inv.Turkey != nil {
		add("Turkey", inv.Turkey)
	}
	for _, p := range []struct {
		role  string
		party *Party
	}{
		{"Seller", &inv.Seller}, {"Buyer", &inv.Buyer}, {"SellerTaxRepresentative", inv.SellerTaxRepresentative},
		{"ShipTo", inv.ShipTo},
	} {
		if p.party != nil && p.party.Turkey != nil {
			add(p.role+".Turkey", p.party.Turkey)
		}
	}
	for i := range inv.PaymentMeans {
		if t := inv.PaymentMeans[i].Turkey; t != nil {
			add("PaymentMeans["+strconv.Itoa(i)+"].Turkey", t)
		}
	}
	for i := range inv.AdditionalDocuments {
		if t := inv.AdditionalDocuments[i].Turkey; t != nil {
			add("AdditionalDocuments["+strconv.Itoa(i)+"].Turkey", t)
		}
	}
	for i := range inv.Lines {
		if t := inv.Lines[i].Turkey; t != nil {
			add("Lines["+strconv.Itoa(i)+"].Turkey", t)
		}
	}
	for i := range inv.VATBreakdown {
		if t := inv.VATBreakdown[i].Turkey; t != nil {
			add("VATBreakdown["+strconv.Itoa(i)+"].Turkey", t)
		}
	}
	return out
}
