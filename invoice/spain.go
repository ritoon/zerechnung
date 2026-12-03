package invoice

import (
	"reflect"
	"strconv"
	"strings"
)

// Spain holds the data of the Spanish Facturae format (versions 3.2 to
// 3.2.2) that the EN 16931 fields of the model do not carry. It is the
// national block of the invoice; Party.Spain, Line.Spain, VATBreakdown.Spain,
// PaymentMeans.Spain and AdditionalDocument.Spain hold the Facturae data of
// these values. Package facturae reads and writes these blocks; package cii
// does not carry them (see NationalData).
//
// The national blocks also hold the Spanish data of the UBL invoices of the
// public solution of electronic invoicing of the AEAT (annex I of Orden
// HAC/1028/2026, see SPFEExtension): the business terms BT-ES and the groups
// BG-ES that EN 16931 does not have, and the values that annex I gives to
// some EN 16931 terms (the entries of BG-24 and BG-32 it qualifies). Package
// ubl reads and writes them in an invoice whose specification identifier
// declares the public solution; a field whose meaning is that of a Facturae
// field is shared: the third party that issues the invoice (ThirdParty,
// BG-ES-1) and the taxes withheld (Withholdings, BG-ES-4). The copy
// indicator (BT-ES-1) is Invoice.CopyIndicator. The other fields of the
// annex are PaymentDate, QR, QRType, Authorizations and Rectification in
// this block, AllowanceCharge.Spain (BG-ES-2, BT-ES-22) and the Regimes and
// Property of Line.Spain (BT-ES-23, BT-ES-24); package facturae does not
// write them.
//
// The Facturae data that EN 16931 carries goes to the other fields of the
// model (package facturae documents the correspondence): the invoice number
// (BT-1) is the series (InvoiceSeriesCode) followed by the number
// (InvoiceNumber), the tax identification number of a party is its VAT
// identifier (BT-31, BT-48), with the prefix ES for a party resident in
// Spain, the value added tax (IVA), the Canary Islands general indirect tax
// (IGIC) and the tax on production, services and imports of Ceuta and
// Melilla (IPSI) are the VAT breakdown (categories S, Z, E, O, L and M), the
// discounts and charges are allowances and charges… The national blocks only
// hold the rest: the taxes withheld (IRPF), the equivalence surcharge
// (recargo de equivalencia), the taxes other than VAT, the subsidies, the
// administrative centres of a public buyer (DIR3 codes)… An invoice built
// from EN 16931 data alone needs no national block: package facturae
// derives each Facturae value from the EN 16931 fields.
type Spain struct {
	// File header (FileHeader).

	// Modality is the Modality when it is not I (a file holding a single
	// invoice): L for a batch.
	Modality string
	// IssuerType is the InvoiceIssuerType when it is not the one derived
	// from the invoice: EM (issued by the seller), RE (by the buyer) for a
	// self-billed invoice (BT-3 389), TE (by a third party) when ThirdParty
	// is set.
	IssuerType string
	// ThirdParty is the third party that issues the invoice on behalf of
	// the seller (ThirdParty): its tax identification number (VATID or
	// Spain.TaxID), its name and its address. In the UBL of the AEAT, it
	// is the group BG-ES-1 (cac:ServiceProviderParty of the seller, of
	// service type FacturaciónPorTercero, BT-ES-5): its name (BT-ES-3) and
	// its NIF (BT-ES-4), TaxRegistrationID for a NIF (tax scheme LOC) or
	// VATID for another identifier (tax scheme VAT).
	ThirdParty *Party
	// BatchID is the BatchIdentifier when it is not the seller's tax
	// identification number followed by the invoice number (BT-1).
	BatchID string
	// BatchTotalEuros, BatchOutstandingEuros and BatchExecutableEuros are
	// the EquivalentInEuros of the totals of the batch (TotalInvoicesAmount,
	// TotalOutstandingAmount, TotalExecutableAmount), for an invoice in
	// another currency.
	BatchTotalEuros       Decimal
	BatchOutstandingEuros Decimal
	BatchExecutableEuros  Decimal

	// Invoice header (InvoiceHeader) and issue data (InvoiceIssueData).

	// SeriesCode is the InvoiceSeriesCode: the invoice number (BT-1) is the
	// series followed by the InvoiceNumber.
	SeriesCode string
	// DocumentType is the InvoiceDocumentType when it is not derived: FC
	// (complete invoice) by default, AF (self-billing) for BT-3 389; FA is
	// an abbreviated invoice.
	DocumentType string
	// Class is the InvoiceClass when it is not derived from BT-3 (OO, an
	// original invoice, and OR, a corrective invoice, see
	// SpanishClassOfTypeCode): OC (summary), CO, CR and CC (copies).
	Class string
	// Corrective holds the data of a corrective invoice (Corrective) that
	// the preceding invoice reference (BG-3) does not carry.
	Corrective   *Corrective
	PlaceOfIssue *PlaceOfIssue // PlaceOfIssue

	// Taxes (TaxesOutputs, TaxesWithheld).

	// Taxes are the taxes of TaxesOutputs other than the VAT breakdown
	// (BG-23): those of tax type 05 to 29 (excise duties, insurance premium
	// tax…). Their amounts are part of the total tax outputs
	// (TotalTaxOutputs), not of the VAT total (BT-110).
	Taxes []SpainTax
	// Withholdings are the taxes withheld (TaxesWithheld): the personal
	// income tax (IRPF, type 04) of a professional, for example. They are
	// deducted from the invoice total (InvoiceTotal). In the UBL of the
	// AEAT, they are the withholdings applied (BG-ES-4, the
	// cac:TaxSubtotal of cac:WithholdingTaxTotal, whose amount is their
	// sum, BT-ES-17): the base (BT-ES-18), the amount (BT-ES-19), the rate
	// (BT-ES-20) and the concept (BT-ES-21, SpainTax.Concept); the UBL of
	// the AEAT has no tax type.
	Withholdings []SpainTax

	// Invoice totals (InvoiceTotals) beyond EN 16931.

	Subsidies []Subsidy // Subsidies
	// PaymentsOnAccount are the payments on account (PaymentsOnAccount):
	// their total is the paid amount (BT-113).
	PaymentsOnAccount    []PaymentOnAccount
	ReimbursableExpenses []ReimbursableExpense // ReimbursableExpenses (suplidos)
	// ReimbursableTotal is the TotalReimbursableExpenses when it is not the
	// sum of the ReimbursableExpenses.
	ReimbursableTotal Decimal
	FinancialExpenses Decimal         // TotalFinancialExpenses
	AmountWithheld    *AmountWithheld // AmountsWithheld: retention as a guarantee
	PaymentInKind     *PaymentInKind  // PaymentInKind (3.2.2)
	// InvoiceTotal, OutstandingAmount and ExecutableAmount are the
	// InvoiceTotal, TotalOutstandingAmount and TotalExecutableAmount when
	// they are not the ones derived from the EN 16931 totals and the data
	// above, as the Facturae schemas define them.
	InvoiceTotal      Decimal
	OutstandingAmount Decimal
	ExecutableAmount  Decimal

	// Additional data (AdditionalData).

	RelatedInvoice string // RelatedInvoice

	// UBL of the public solution of the AEAT (annex I of Orden
	// HAC/1028/2026).

	// PaymentDate is the effective date of payment of an invoice paid on
	// or before its issue date (BT-ES-2, cac:PrepaidPayment/cbc:PaidDate).
	PaymentDate Date
	// QR is the content of the QR code of the invoice (BT-ES-25, the
	// cbc:UUID of the BG-24 QR FISCAL): the URL of the service of
	// verification of the AEAT for a VERI*FACTU invoice, which package
	// verifactu builds (verifactu.QR) and checks (verifactu.ParseQR), or
	// that of a TicketBAI invoice. QRType is the type of the code (BT-123):
	// VERIFACTU or TICKETBAI.
	QR     string
	QRType string
	// Authorizations are the invoicing authorizations granted to the
	// seller by the tax administration (BG-24 AUTORIZACIÓN DE
	// FACTURACIÓN).
	Authorizations []InvoicingAuthorization
	// Rectification holds the type, the mode and the corrected amounts of
	// a corrective invoice (BG-24 TIPO DE FACTURA RECTIFICATIVA, MODALIDAD
	// DE FACTURA RECTIFICATIVA and IMPORTES RECTIFICADOS). Corrective holds
	// the Facturae data of a corrective invoice, whose codes differ.
	Rectification *Rectification
}

// InvoicingAuthorization is an invoicing authorization granted to the seller
// (BG-24 AUTORIZACIÓN DE FACTURACIÓN of the UBL of the AEAT, an
// AdditionalDocumentReference whose cbc:ID is
// urn:aeat:names:specification:schema:AUT).
type InvoicingAuthorization struct {
	Reference   string // BT-ES-26 reference number of the authorization (cbc:UUID)
	Description string // BT-123 description of the authorization (cbc:DocumentDescription)
}

// Rectification holds the data of a corrective invoice of the UBL of the
// AEAT that the preceding invoice reference (BG-3) does not carry: three
// groups BG-24, AdditionalDocumentReference elements whose cbc:ID is
// urn:aeat:names:specification:schema: followed by RECT:TIPO,
// RECT:MODALIDAD and RECT:IMPORTES. Its codes are those of the corrective
// invoices of VERI*FACTU (see package verifactu).
type Rectification struct {
	// Type is the type of the corrective invoice (BT-ES-27, list L2.A): R1
	// (error founded in law and article 80 One, Two and Six of the VAT
	// law), R2 (article 80.3), R3 (article 80.4) or R4 (the other cases).
	// TypeDescription is its description (BT-123).
	Type            string
	TypeDescription string
	// Mode is the mode of the correction (BT-ES-28, list L2.B): I (by
	// differences) or S (by substitution). ModeDescription is its
	// description (BT-123).
	Mode            string
	ModeDescription string
	// Amounts are the amounts of the corrected invoice (IMPORTES
	// RECTIFICADOS, three at most), given when a correction by
	// substitution is a single invoice with the right amounts.
	Amounts []RectifiedAmount
}

// RectifiedAmount is an amount of the corrected invoice (BG-24 IMPORTES
// RECTIFICADOS of the UBL of the AEAT).
type RectifiedAmount struct {
	// Code says which amount it is (BT-ES-29, list L2.C): Base (the taxable
	// base), Cuota (the VAT) or CuotaRecargo (the equivalence surcharge).
	Code string
	// Amount is the amount (BT-123, cbc:DocumentDescription).
	Amount Decimal
}

// SpainChargeTax is a tax other than VAT invoiced as a charge, in the UBL of
// the AEAT: the tax of a document level charge (BG-ES-2, the
// cac:TaxTotal of the charge) or the type of tax of a line charge (BT-ES-22,
// the cac:TaxCategory of the charge, which has no other field).
type SpainChargeTax struct {
	// Type is the code of the tax (BT-ES-9, BT-ES-22, list L9): IEH
	// (hydrocarbons), IEE (electricity), IMPTAS, RESTO…
	Type        string
	TaxableBase Decimal // BT-ES-6 base of the tax
	Rate        Decimal // BT-ES-7 rate of the tax
	// Amount is the amount of the tax (BT-ES-8), which annex I writes
	// twice: in the cac:TaxTotal of the charge and in its cac:TaxSubtotal.
	Amount Decimal
}

// SpainRegime is a key of the regime of an invoice line in the UBL of the
// AEAT (BG-32 CLAVE DE RÉGIMEN: a cac:AdditionalItemProperty named
// urn:aeat:names:specification:schema:lin:REGI).
type SpainRegime struct {
	// Tax is the national tax the line is subject to (BT-ES-24,
	// cbc:ValueQualifier): IVA, IGIC or IPSI.
	Tax string
	// Code is the key of the regime (BT-161), in list L3A for IVA, L3B for
	// IGIC and L3C for IPSI: 01 for the general regime, 02 for an export,
	// 07 for cash accounting…
	Code string
}

// SpainProperty is the property an invoice line relates to in the UBL of
// the AEAT (BG-32 REFERENCIA CATASTRAL: a cac:AdditionalItemProperty named
// urn:aeat:names:specification:schema:lin:RCAT).
type SpainProperty struct {
	Reference string // BT-161 cadastral reference of the property
	// Situation is the situation of the property (BT-ES-23,
	// cbc:ValueQualifier, list L6): 01 (with a cadastral reference, outside
	// the Basque Country and Navarre), 02 (in the Basque Country or
	// Navarre), 03 (without cadastral reference) or 04 (abroad).
	Situation string
}

// Corrective holds the data of a corrective invoice (Corrective). The number
// of the corrected invoice and its date (3.2.2) are the preceding invoice
// reference (BG-3): the series (InvoiceSeriesCode) followed by the number.
type Corrective struct {
	// SeriesCode is the InvoiceSeriesCode of the corrected invoice, which
	// the preceding invoice reference (BT-25) begins with.
	SeriesCode string
	// ReasonCode is the ReasonCode: 01 to 16 (a correction of the data of
	// the invoice) or 80 to 85 (a correction of the taxable base).
	ReasonCode string
	// ReasonDescription is the ReasonDescription when it is not the one of
	// ReasonCode (see CorrectiveReason).
	ReasonDescription string
	TaxPeriod         Period // TaxPeriod: the tax period of the corrected invoice
	// Method is the CorrectionMethod: 01 (full items), 02 (corrected items
	// only), 03 (bulk deal in a given period), 04 (authorized by the tax
	// agency).
	Method string
	// MethodDescription is the CorrectionMethodDescription when it is not
	// the one of Method (see CorrectionMethodName).
	MethodDescription string
	AdditionalReason  string // AdditionalReasonDescription
}

// PlaceOfIssue is the place where an invoice is issued (PlaceOfIssue).
type PlaceOfIssue struct {
	PostCode    string // PostCode
	Description string // PlaceOfIssueDescription
}

// SpainTax is a tax of a Facturae invoice or line that is not in the VAT
// breakdown: a tax of TaxesOutputs of type 05 to 29, or a tax withheld.
type SpainTax struct {
	// Type is the TaxTypeCode: 04 (IRPF, personal income tax), 05 (other),
	// 06 to 29.
	Type         string
	Rate         Decimal // TaxRate
	TaxableBase  Decimal // TaxableBase/TotalAmount
	TaxableEuros Decimal // TaxableBase/EquivalentInEuros
	Amount       Decimal // TaxAmount/TotalAmount
	AmountEuros  Decimal // TaxAmount/EquivalentInEuros
	// Output holds the special taxable base and the equivalence surcharge
	// of a tax of TaxesOutputs.
	Output *SpainVAT
	// Concept is the concept of a withholding of the UBL of the AEAT
	// (BT-ES-21, list L5): 01 to 07 for the cases of article 75 of the
	// regulation of the personal income tax (01 for professional
	// activities), 08 to 10 for those of article 60 of the regulation of the
	// corporate tax, 11 for the others.
	Concept string
}

// Subsidy is a subsidy deducted from the invoice total (Subsidy).
type Subsidy struct {
	Description string  // SubsidyDescription
	Rate        Decimal // SubsidyRate
	Amount      Decimal // SubsidyAmount
}

// PaymentOnAccount is a payment on account (PaymentOnAccount).
type PaymentOnAccount struct {
	Date   Date    // PaymentOnAccountDate
	Amount Decimal // PaymentOnAccountAmount
}

// ReimbursableExpense is an expense paid on behalf of the buyer and invoiced
// to it (ReimbursableExpenses, suplido).
type ReimbursableExpense struct {
	Seller     *TaxIdentification // ReimbursableExpensesSellerParty
	Buyer      *TaxIdentification // ReimbursableExpensesBuyerParty
	IssueDate  Date               // IssueDate of the invoice of the expense
	Number     string             // InvoiceNumber
	SeriesCode string             // InvoiceSeriesCode
	Amount     Decimal            // ReimbursableExpensesAmount
}

// TaxIdentification is the tax identification of a party
// (TaxIdentification), as written.
type TaxIdentification struct {
	PersonType    string // PersonTypeCode: F (natural person) or J (legal person)
	ResidenceType string // ResidenceTypeCode: R (resident in Spain), U (in another member state), E (foreigner)
	Number        string // TaxIdentificationNumber
}

// AmountWithheld is an amount withheld from the payment as a guarantee
// (AmountsWithheld).
type AmountWithheld struct {
	Reason string  // WithholdingReason
	Rate   Decimal // WithholdingRate
	Amount Decimal // WithholdingAmount
}

// PaymentInKind is a payment in kind (PaymentInKind).
type PaymentInKind struct {
	Reason string  // PaymentInKindReason
	Amount Decimal // PaymentInKindAmount
}

// SpainParty holds the Facturae data of a party that EN 16931 does not
// carry.
type SpainParty struct {
	// PersonType is the PersonTypeCode when it is not derived: F (natural
	// person) for a party with a given name or a surname, J (legal person)
	// otherwise.
	PersonType string
	// ResidenceType is the ResidenceTypeCode when it is not derived from the
	// country of the party: R (resident in Spain), U (resident in another
	// member state of the European Union), E (foreigner).
	ResidenceType string
	// TaxID is the TaxIdentificationNumber when it is not derived from the
	// VAT identifier (BT-31, BT-48) or the legal registration identifier
	// (BT-30, BT-47), as package facturae documents it.
	TaxID string
	// GivenName, FirstSurname and SecondSurname are the Name, FirstSurname
	// and SecondSurname of a natural person (Individual), whose name (BT-27,
	// BT-44) is their concatenation (see SpanishName).
	GivenName     string
	FirstSurname  string
	SecondSurname string
	Registration  *Registration // RegistrationData of a legal person
	Fax           string        // ContactDetails/TeleFax
	Web           string        // ContactDetails/WebAddress
	CNAE          string        // ContactDetails/CnoCnae: activity code
	INETownCode   string        // ContactDetails/INETownCode
	OtherContact  string        // ContactDetails/AdditionalContactDetails
	// Centres are the administrative centres of the party
	// (AdministrativeCentres): for a public buyer, the accounting office
	// (role 01), the managing body (02) and the processing unit (03),
	// identified by their DIR3 codes.
	Centres []AdministrativeCentre
}

// Registration is the registration of a company in the commercial register
// (RegistrationData).
type Registration struct {
	Book       string // Book
	Location   string // RegisterOfCompaniesLocation
	Sheet      string // Sheet
	Folio      string // Folio
	Section    string // Section
	Volume     string // Volume
	Additional string // AdditionalRegistrationData
}

// AdministrativeCentre is an administrative centre of a party
// (AdministrativeCentre).
type AdministrativeCentre struct {
	Code string // CentreCode: a DIR3 code for a public administration
	// Role is the RoleTypeCode: 01 (fiscal; for FACe, the accounting
	// office), 02 (receiver; the managing body), 03 (payer; the processing
	// unit), 04 (buyer) to 09 (issuer).
	Role          string
	Name          string   // Name
	FirstSurname  string   // FirstSurname
	SecondSurname string   // SecondSurname
	Address       Address  // AddressInSpain or OverseasAddress
	Contact       *Contact // ContactDetails: Telephone, ElectronicMail and ContactPersons
	Fax           string   // ContactDetails/TeleFax
	Web           string   // ContactDetails/WebAddress
	CNAE          string   // ContactDetails/CnoCnae
	INETownCode   string   // ContactDetails/INETownCode
	OtherContact  string   // ContactDetails/AdditionalContactDetails
	PhysicalGLN   string   // PhysicalGLN
	LogicalPoint  string   // LogicalOperationalPoint
	Description   string   // CentreDescription
}

// SpainLine holds the Facturae data of an invoice line that EN 16931 does
// not carry.
type SpainLine struct {
	IssuerContract        string // IssuerContractReference
	IssuerContractDate    Date   // IssuerContractDate
	IssuerTransaction     string // IssuerTransactionReference
	IssuerTransactionDate Date   // IssuerTransactionDate
	ReceiverContract      string // ReceiverContractReference
	ReceiverContractDate  Date   // ReceiverContractDate
	// ReceiverTransactionDate is the ReceiverTransactionDate: the date of
	// the buyer's order, whose reference is the order of the line
	// (Line.OrderReference).
	ReceiverTransactionDate Date
	File                    string // FileReference
	FileDate                Date   // FileDate
	// DeliveryNotes are the delivery notes of the line after the first,
	// which is Line.DeliveryNote (DeliveryNotesReferences).
	DeliveryNotes []DocumentReference
	// UnitOfMeasure is the UnitOfMeasure when the unit code (BT-130) does
	// not give it (see UnitOfMeasureOfCode): 05 (other), 14 (Tetra Briks),
	// 27 (6-packs), 29 (portions).
	UnitOfMeasure string
	// TotalCost is the TotalCost when it is not the quantity (BT-129) times
	// the unit price (BT-146).
	TotalCost Decimal
	// VAT holds the Facturae data of the VAT of the line (the first tax of
	// its TaxesOutputs) that the VAT category and rate (BT-151, BT-152) do
	// not give.
	VAT *SpainVAT
	// Taxes are the taxes of TaxesOutputs of the line after its VAT;
	// Withholdings are its taxes withheld (TaxesWithheld).
	Taxes        []SpainTax
	Withholdings []SpainTax
	// SpecialEvent is the SpecialTaxableEventCode when the VAT category of
	// the line does not give it (see SpecialEventOfCategory).
	// SpecialEventReason is the SpecialTaxableEventReason when it is not
	// the exemption reason (BT-120, BT-121) of the category.
	SpecialEvent       string
	SpecialEventReason string
	TransactionDate    Date // TransactionDate

	// Regimes are the keys of the regime of the line in the UBL of the
	// AEAT (BG-32 CLAVE DE RÉGIMEN, one or two, which annex I requires on
	// every line); Property is the property it relates to (BG-32
	// REFERENCIA CATASTRAL). Package facturae does not write them.
	Regimes  []SpainRegime
	Property *SpainProperty
}

// SpainVAT holds the Facturae data of a tax of TaxesOutputs that EN 16931
// does not carry: of the VAT breakdown (VATBreakdown.Spain), of the VAT of a
// line (SpainLine.VAT) or of another tax (SpainTax.Output).
type SpainVAT struct {
	// TaxableBase and TaxAmount are the TaxableBase and the TaxAmount of the
	// VAT of a line, which EN 16931 does not give, when they are not its net
	// amount (BT-131) and the base times the rate (BT-152).
	TaxableBase   Decimal
	TaxAmount     Decimal
	TaxableEuros  Decimal // TaxableBase/EquivalentInEuros
	TaxEuros      Decimal // TaxAmount/EquivalentInEuros
	SpecialBase   Decimal // SpecialTaxableBase/TotalAmount
	SpecialAmount Decimal // SpecialTaxAmount/TotalAmount
	// SurchargeRate and SurchargeAmount are the equivalence surcharge
	// (recargo de equivalencia) of a retailer: EquivalenceSurcharge and
	// EquivalenceSurchargeAmount. The surcharge is part of the total tax
	// outputs (TotalTaxOutputs), not of the VAT total (BT-110).
	SurchargeRate      Decimal
	SurchargeAmount    Decimal
	SpecialBaseEuros   Decimal // SpecialTaxableBase/EquivalentInEuros
	SpecialAmountEuros Decimal // SpecialTaxAmount/EquivalentInEuros
	SurchargeEuros     Decimal // EquivalenceSurchargeAmount/EquivalentInEuros
}

// SpainPayment holds the Facturae data of an installment (Installment) that
// EN 16931 does not carry. Each installment is a payment means of the model,
// whose type code (BT-81) is read from the PaymentMeans (see
// TypeCodeOfSpanishPaymentMeans).
type SpainPayment struct {
	// Means is the PaymentMeans when BT-81 does not give it (see
	// SpanishPaymentMeansOfTypeCode).
	Means string
	// DueDate is the InstallmentDueDate when it is not the payment due date
	// (BT-9).
	DueDate Date
	// Amount is the InstallmentAmount when it is not the amount due for
	// payment (BT-115).
	Amount Decimal
	// CreditBank, CreditBranch and CreditBranchAddress are the BankCode,
	// BranchCode and branch address of the AccountToBeCredited.
	CreditBank          string
	CreditBranch        string
	CreditBranchAddress *Address
	// DebitAccount is the AccountNumber of the AccountToBeDebited, which is
	// not an IBAN (BT-91); DebitBank, DebitBranch and DebitBranchAddress are
	// its BankCode, BranchCode and branch address.
	DebitAccount       string
	DebitBank          string
	DebitBranch        string
	DebitBranchAddress *Address
	// Reconciliation is the PaymentReconciliationReference when it is not
	// the remittance information (BT-83).
	Reconciliation      string
	CollectionInfo      string // CollectionAdditionalInformation
	RegulatoryReporting string // RegulatoryReportingData
	DebitReconciliation string // DebitReconciliationReference
}

// SpainAttachment holds the Facturae data of an attachment (Attachment)
// that EN 16931 does not carry.
type SpainAttachment struct {
	// Compression is the AttachmentCompressionAlgorithm: ZIP, GZIP or NONE.
	// A compressed attachment is kept as written (BT-125).
	Compression string
	// Encoding is the AttachmentEncoding, when the attachment gives it:
	// BASE64, BER, DER or NONE. The attachment (BT-125) is the decoded
	// AttachmentData for BASE64 (and when no encoding is given), its text
	// otherwise.
	Encoding string
	// Format is the AttachmentFormat when the MIME code (BT-125-1) does not
	// give it.
	Format string
}

// Invoice classes (InvoiceClass).
const (
	SpanishOriginal   = "OO" // original invoice
	SpanishCorrective = "OR" // corrective invoice (factura rectificativa)
)

// SpanishClassOfTypeCode returns the Facturae invoice class (InvoiceClass)
// of an invoice type code (BT-3): OR (corrective invoice) for a corrected
// invoice (384), a corrective self-billed invoice (471) and a credit note
// (381 and the other credit note codes), OO (original) otherwise.
func SpanishClassOfTypeCode(code string) string {
	if code = strings.TrimSpace(code); code == "384" || code == "471" || IsCreditNoteType(code) {
		return SpanishCorrective
	}
	return SpanishOriginal
}

// IsCreditNoteType reports whether an invoice type code (BT-3) is a credit
// note code of UNTDID 1001: 381 and the codes that EN 16931 writes as UBL
// CreditNote documents.
func IsCreditNoteType(code string) bool {
	switch strings.TrimSpace(code) {
	case "381", "81", "83", "261", "262", "296", "308", "396", "420", "458", "532":
		return true
	}
	return false
}

// correctiveReasons gives the ReasonDescription of each ReasonCode, as the
// Facturae schemas enumerate them.
var correctiveReasons = map[string]string{
	"01": "Número de la factura",
	"02": "Serie de la factura",
	"03": "Fecha expedición",
	"04": "Nombre y apellidos/Razón Social-Emisor",
	"05": "Nombre y apellidos/Razón Social-Receptor",
	"06": "Identificación fiscal Emisor/obligado",
	"07": "Identificación fiscal Receptor",
	"08": "Domicilio Emisor/Obligado",
	"09": "Domicilio Receptor",
	"10": "Detalle Operación",
	"11": "Porcentaje impositivo a aplicar",
	"12": "Cuota tributaria a aplicar",
	"13": "Fecha/Periodo a aplicar",
	"14": "Clase de factura",
	"15": "Literales legales",
	"16": "Base imponible",
	"80": "Cálculo de cuotas repercutidas",
	"81": "Cálculo de cuotas retenidas",
	"82": "Base imponible modificada por devolución de envases / embalajes",
	"83": "Base imponible modificada por descuentos y bonificaciones",
	"84": "Base imponible modificada por resolución firme, judicial o administrativa",
	"85": "Base imponible modificada cuotas repercutidas no satisfechas. Auto de declaración de concurso",
}

// CorrectiveReason returns the ReasonDescription of a Facturae ReasonCode
// (01 to 16, 80 to 85), or "" for an unknown code.
func CorrectiveReason(code string) string { return correctiveReasons[code] }

// correctionMethods gives the CorrectionMethodDescription of each
// CorrectionMethod.
var correctionMethods = map[string]string{
	"01": "Rectificación íntegra",
	"02": "Rectificación por diferencias",
	"03": "Rectificación por descuento por volumen de operaciones durante un periodo",
	"04": "Autorizadas por la Agencia Tributaria",
}

// CorrectionMethodName returns the CorrectionMethodDescription of a Facturae
// CorrectionMethod (01 to 04), or "" for an unknown method.
func CorrectionMethodName(method string) string { return correctionMethods[method] }

// Tax types (TaxTypeCode) of the VAT breakdown, and of the personal income
// tax.
const (
	SpanishVAT  = "01" // IVA: value added tax
	SpanishIPSI = "02" // IPSI: tax on production, services and imports of Ceuta and Melilla
	SpanishIGIC = "03" // IGIC: Canary Islands general indirect tax
	SpanishIRPF = "04" // IRPF: personal income tax, withheld
)

// IsSpanishVAT reports whether a Facturae tax type (TaxTypeCode) is in the
// VAT breakdown of the model: 01 (IVA), 02 (IPSI) or 03 (IGIC).
func IsSpanishVAT(taxType string) bool {
	return taxType == SpanishVAT || taxType == SpanishIPSI || taxType == SpanishIGIC
}

// SpanishTaxTypeOfCategory returns the Facturae tax type (TaxTypeCode) of a
// VAT category code (BT-118, BT-151): 03 (IGIC) for L, 02 (IPSI) for M, 01
// (IVA) for the others.
func SpanishTaxTypeOfCategory(category string) string {
	switch strings.TrimSpace(category) {
	case VATCanaryIslands:
		return SpanishIGIC
	case VATCeutaAndMelilla:
		return SpanishIPSI
	}
	return SpanishVAT
}

// CategoryOfSpanishTax returns the VAT category code (BT-118, BT-151) of a
// Facturae tax of type 01 (IVA), 02 (IPSI) or 03 (IGIC) with the given rate
// and special taxable event (SpecialTaxableEventCode): L for IGIC and M for
// IPSI; for IVA, S when the rate is not zero, E for an exempt operation
// (01), O for an operation not subject to VAT (02), Z otherwise. It returns
// "" for the other tax types, which are not VAT.
func CategoryOfSpanishTax(taxType string, rate Decimal, event string) string {
	switch taxType {
	case SpanishIGIC:
		return VATCanaryIslands
	case SpanishIPSI:
		return VATCeutaAndMelilla
	case SpanishVAT:
	default:
		return ""
	}
	if rate.IsSet() && !rate.IsZero() {
		return VATStandard
	}
	switch event {
	case "01":
		return VATExempt
	case "02":
		return VATOutOfScope
	}
	return VATZeroRated
}

// SpecialEventOfCategory returns the Facturae special taxable event
// (SpecialTaxableEventCode) of a VAT category: 01 (taxable and exempt) for
// E, K (intra-community supply) and G (export), 02 (not subject) for O and
// AE (reverse charge, where the seller charges no VAT), and "" for the other
// categories.
func SpecialEventOfCategory(category string) string {
	switch strings.TrimSpace(category) {
	case VATExempt, VATIntraCommunity, VATExport:
		return "01"
	case VATOutOfScope, VATReverseCharge:
		return "02"
	}
	return ""
}

// unitsOfMeasure gives, for each Facturae UnitOfMeasure, the unit code of
// UN/ECE recommendations 20 and 21 (BT-130) that the Facturae schemas give
// it, with the prefix X that EN 16931 puts before the packaging codes of
// recommendation 21; 01 (units) is C62 and 18 (dozens) DZN. The units 05
// (other), 14 (Tetra Briks), 27 (6-packs) and 29 (portions) have none.
var unitsOfMeasure = map[string]string{
	"01": "C62", "02": "HUR", "03": "KGM", "04": "LTR", "06": "XBX", "07": "XDS", "08": "XBA",
	"09": "XJY", "10": "XBG", "11": "XCO", "12": "XBO", "13": "XCI", "15": "CLT", "16": "CMT",
	"17": "XBI", "18": "DZN", "19": "XCS", "20": "XDJ", "21": "GRM", "22": "KMT", "23": "XCA",
	"24": "XBH", "25": "MTR", "26": "MMT", "28": "XPK", "30": "XRO", "31": "XEN", "32": "XTB",
	"33": "MTQ", "34": "SEC", "35": "WTT", "36": "KWH",
}

// UnitCodeOfUnitOfMeasure returns the unit code (BT-130) of a Facturae
// UnitOfMeasure (01…), or "" when the unit has none (see unitsOfMeasure) or
// is unknown.
func UnitCodeOfUnitOfMeasure(unit string) string { return unitsOfMeasure[unit] }

// UnitOfMeasureOfCode returns the Facturae UnitOfMeasure of a unit code
// (BT-130), or "" when Facturae has no unit for it.
func UnitOfMeasureOfCode(code string) string {
	code = strings.TrimSpace(code)
	for u, c := range unitsOfMeasure {
		if c == code {
			return u
		}
	}
	return ""
}

// spanishPaymentMeans gives, for each Facturae PaymentMeans, the payment
// means type code (BT-81, UNTDID 4461) read from it.
var spanishPaymentMeans = map[string]string{
	"01": "10",  // in cash
	"02": "49",  // direct debit
	"03": "1",   // receipt: instrument not defined
	"04": "30",  // credit transfer
	"05": "70",  // accepted bill of exchange: bill drawn by the creditor on the debtor
	"06": "1",   // documentary credit
	"07": "1",   // contract award
	"08": "21",  // bill of exchange: banker's draft
	"09": "60",  // transferable promissory note: promissory note
	"10": "61",  // non transferable promissory note: promissory note signed by the debtor
	"11": "20",  // cheque
	"12": "1",   // open account reimbursement
	"13": "ZZZ", // special payment: mutually defined
	"14": "97",  // set-off by reciprocal credits: clearing between partners
	"15": "1",   // payment by postgiro
	"16": "25",  // certified cheque
	"17": "1",   // banker's draft
	"18": "1",   // cash on delivery
	"19": "48",  // payment by card
}

// TypeCodeOfSpanishPaymentMeans returns the payment means type code (BT-81)
// read from a Facturae PaymentMeans (01 to 19): 10 for cash, 49 for a direct
// debit, 30 for a credit transfer, 20 for a cheque, 48 for a card…, 1
// (instrument not defined) for the means that UNTDID 4461 does not name. It
// returns "" for an unknown means.
func TypeCodeOfSpanishPaymentMeans(means string) string { return spanishPaymentMeans[means] }

// SpanishPaymentMeansOfTypeCode returns the Facturae PaymentMeans of a
// payment means type code (BT-81): 04 (credit transfer) for 30, 31, 42 and
// 58, 02 (direct debit) for 49 and 59, 19 (card) for 48, 54 and 55, the means
// whose type code it is for 10, 20, 21, 25, 60, 61, 70, 97 and ZZZ, and 13
// (special payment) otherwise.
func SpanishPaymentMeansOfTypeCode(code string) string {
	switch code = strings.TrimSpace(code); code {
	case "30", "31", "42", "58":
		return "04"
	case "49", "59":
		return "02"
	case "48", "54", "55":
		return "19"
	case "10":
		return "01"
	case "20":
		return "11"
	case "21":
		return "08"
	case "25":
		return "16"
	case "60":
		return "09"
	case "61":
		return "10"
	case "70":
		return "05"
	case "97":
		return "14"
	}
	return "13"
}

// SpanishName returns the name of a natural person as Facturae gives it:
// the given name, the first surname and the second surname, separated by a
// space.
func SpanishName(given, first, second string) string {
	var b strings.Builder
	for _, s := range [...]string{given, first, second} {
		if s == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(s)
	}
	return b.String()
}

// nationalSpain appends to out the data of the Spanish blocks of inv, as
// NationalData lists it.
func (inv *Invoice) nationalSpain(out []string) []string {
	add := func(prefix string, v any) {
		out = appendSet(out, "EXT "+prefix+".", reflect.ValueOf(v).Elem())
	}
	if inv.Spain != nil {
		add("Spain", inv.Spain)
	}
	for _, p := range []struct {
		role  string
		party *Party
	}{
		{"Seller", &inv.Seller}, {"Buyer", &inv.Buyer}, {"SellerTaxRepresentative", inv.SellerTaxRepresentative},
		{"Payee", inv.Payee}, {"ShipTo", inv.ShipTo},
	} {
		if p.party != nil && p.party.Spain != nil {
			add(p.role+".Spain", p.party.Spain)
		}
	}
	for i := range inv.AllowancesCharges {
		if s := inv.AllowancesCharges[i].Spain; s != nil {
			add("AllowancesCharges["+strconv.Itoa(i)+"].Spain", s)
		}
	}
	for i := range inv.Lines {
		l := &inv.Lines[i]
		if s := l.Spain; s != nil {
			add("Lines["+strconv.Itoa(i)+"].Spain", s)
		}
		for j := range l.AllowancesCharges {
			if s := l.AllowancesCharges[j].Spain; s != nil {
				add("Lines["+strconv.Itoa(i)+"].AllowancesCharges["+strconv.Itoa(j)+"].Spain", s)
			}
		}
	}
	for i := range inv.VATBreakdown {
		if s := inv.VATBreakdown[i].Spain; s != nil {
			add("VATBreakdown["+strconv.Itoa(i)+"].Spain", s)
		}
	}
	for i := range inv.PaymentMeans {
		if s := inv.PaymentMeans[i].Spain; s != nil {
			add("PaymentMeans["+strconv.Itoa(i)+"].Spain", s)
		}
	}
	for i := range inv.AdditionalDocuments {
		if s := inv.AdditionalDocuments[i].Spain; s != nil {
			add("AdditionalDocuments["+strconv.Itoa(i)+"].Spain", s)
		}
	}
	return out
}
