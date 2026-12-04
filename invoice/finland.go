package invoice

import "reflect"

// Finland holds the data of the Finnish Finvoice format (versions 3.0 and
// 2.01 of the schemas of Finanssiala, Finance Finland) that the EN 16931
// fields of the model do not carry: the Finvoice type of the document, the
// transmission details of the message and the payment instruction (EPI).
// It is the national block of the invoice. Package finvoice reads and
// writes it, and package teappsxml the part that TEAPPSXML 3.0 shares with
// Finvoice and its own data (see FinlandTEAPPSXML); the other packages do
// not carry it (see NationalData).
//
// The Finvoice data that EN 16931 carries goes to the other fields of the
// model, as the column EN16931 of the Finvoice 3.0 data list of Finanssiala
// gives it, and the data that neither carries is kept as extensions (see
// Extension). A field of the block is set only when finvoice.Marshal would
// not derive its value from the EN 16931 fields: the type code INV02 of a
// credit note, the date of the payment instruction when it is the issue
// date, its account when it is the one of the first means of payment… are
// left empty.
type Finland struct {
	// InvoiceTypeCode is the Finvoice type code of the document
	// (InvoiceTypeCode, such as INV03 for an interest note) when it is not
	// the one that finvoice.Marshal derives from the invoice type code
	// (BT-3): INV02 for a credit note (381), INV01 otherwise.
	InvoiceTypeCode string
	// InvoiceTypeText is the type of the document printed on the invoice
	// (InvoiceTypeText, mandatory, such as LASKU) when it is not the text
	// that the Finvoice implementation guidelines give for its type code
	// (INVOICE for INV01, CREDIT NOTE for INV02…).
	InvoiceTypeText string
	// Cancel says that the document cancels an invoice paid by direct
	// payment (OriginCode Cancel). A copy (OriginCode Copy) sets
	// Invoice.CopyIndicator instead.
	Cancel bool

	// Message holds the transmission details of the message
	// (MessageTransmissionDetails), which finvoice.Marshal writes only when
	// it is set: their intermediators, the operators of the sender and of
	// the receiver, are mandatory and EN 16931 does not carry them. The
	// electronic addresses of the seller and of the buyer (BT-34, BT-49),
	// the business process (BT-23) and the specification identifier (BT-24)
	// are part of these details.
	Message *FinlandMessage

	// Epi holds the data of the payment instruction (EpiDetails) that
	// finvoice.Marshal does not derive from the EN 16931 fields.
	Epi FinlandEpi

	// TEAPPSXML holds the data of a TEAPPSXML 3.0 document, the format of
	// Tieto, that teappsxml.Marshal does not derive from the EN 16931
	// fields. finvoice.Marshal does not carry it.
	TEAPPSXML *FinlandTEAPPSXML
}

// FinlandTEAPPSXML holds the data of a TEAPPSXML 3.0 document (root
// INVOICE_CENTER) that neither the EN 16931 fields of the model nor the
// Finvoice data of the block carry, and that teappsxml.Marshal does not
// derive. Package teappsxml also reads into the block the data that the
// correlation table of Tieto shares with Finvoice: the subject of the
// document (HEADER/SUBJECT, Finland.InvoiceTypeText), the operators of the
// seller and of the buyer (PAYEE/INTERMEDIATOR and RECEIVER/INTERMEDIATOR,
// Finland.Message) and the identifier of the payment instruction
// (HEADER/PAYMENT_INSTRUCTION_IDENTIFIER, Finland.Epi.InstructionID).
type FinlandTEAPPSXML struct {
	// InvoiceType is the TEAPPSXML type of the document (HEADER/INVOICE_TYPE,
	// two digits, such as 06 for an interest invoice) when it is not the one
	// that teappsxml.Marshal derives from the invoice type code (BT-3): 01
	// for a credit note, 00 otherwise.
	InvoiceType string
	// SenderID is the e-invoice address of the sender of the batch
	// (CONTENT_FRAME/NET_SERVICE_ID) when it is not the electronic address
	// of the seller (BT-34).
	SenderID string
	// BlockID is the identifier of the batch (CONTENT_FRAME/BLOCK_ID) when
	// it is not the invoice number (BT-1).
	BlockID string
	// TimeStamp is the time of the batch (CONTENT_FRAME/TIMESTAMP, as
	// written: yyyymmddhhmmss followed by optional fractions of a second)
	// when it is not the issue date (BT-2) at midnight.
	TimeStamp string
}

// FinlandMessage holds the transmission details of a Finvoice message
// (MessageTransmissionDetails).
type FinlandMessage struct {
	// FromIntermediator and ToIntermediator identify the operators of the
	// sender and of the receiver (MessageSenderDetails/FromIntermediator,
	// MessageReceiverDetails/ToIntermediator).
	FromIntermediator string
	ToIntermediator   string
	// ID is the identifier of the message (MessageIdentifier) when it is
	// not the invoice number (BT-1), which finvoice.Marshal writes then.
	ID string
	// TimeStamp is the time of the message (MessageTimeStamp), as written:
	// an xs:dateTime in version 3.0. finvoice.Marshal writes the issue
	// date at midnight when it is empty.
	TimeStamp string
	// RefToMessageID is the identifier of the message the message refers
	// to (RefToMessageIdentifier).
	RefToMessageID string
}

// FinlandEpi holds the data of the payment instruction of a Finvoice
// invoice (EpiDetails, after the EPI of the European Committee for Banking
// Standards) that finvoice.Marshal does not derive. Its remittance
// information, amount and means of payment are the EN 16931 ones (BT-83,
// BT-115, BT-81, BT-82).
type FinlandEpi struct {
	// Date is the date the instruction was made (EpiDate) when it is not
	// the issue date (BT-2).
	Date Date
	// Reference is the technical reference of the instruction
	// (EpiReference, "not in use in Finland" according to the data list)
	// when it is not the invoice number (BT-1).
	Reference string
	// BIC and BankName are the bank of the beneficiary
	// (EpiBfiPartyDetails/EpiBfiIdentifier and EpiBfiName), the BIC when it
	// is not the one of the first means of payment (BT-86).
	BIC      string
	BankName string
	// Beneficiary is the name of the beneficiary (EpiNameAddressDetails)
	// when it is not the name of the seller (BT-27).
	Beneficiary string
	// BEI is the business identifier of the beneficiary (EpiBei) when it is
	// not the legal registration identifier of the seller (BT-30).
	BEI string
	// AccountID is the account of the beneficiary (EpiAccountID) when it is
	// not the one of the first means of payment (BT-84); AccountScheme is
	// its type (attribute IdentificationSchemeName): IBAN or BBAN.
	AccountID     string
	AccountScheme string
	// ChargeOption is the sharing of the bank charges (attribute ChargeOption
	// of EpiCharge: OUR, BEN or SLEV) when it is not SHA.
	ChargeOption string
	// DueDate is the date of payment of the instruction (EpiDateOptionDate,
	// mandatory) when it is not the payment due date (BT-9), the only value
	// the data list admits in Finland, or the issue date (BT-2) when the
	// invoice has no due date.
	DueDate Date
	// InstructionID is the identifier of the payment instruction
	// (EpiPaymentInstructionId), which the e-invoices of consumers need.
	InstructionID string
}

// nationalFinland appends to out the data of the Finnish block, as
// NationalData lists it.
func (inv *Invoice) nationalFinland(out []string) []string {
	if inv.Finland != nil {
		out = appendSet(out, "EXT Finland.", reflect.ValueOf(inv.Finland).Elem())
	}
	return out
}
