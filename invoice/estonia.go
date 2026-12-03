package invoice

import "reflect"

// Estonia holds the data of an Estonian e-invoice (e-arve, description
// 1.2.EN of ITL, the format of EVS 923) that the EN 16931 fields of the
// model do not carry. It is the national block of the invoice; Party.Estonia
// holds the e-arve data of a party. Package earve reads and writes these
// blocks; the other packages do not carry them (see NationalData).
//
// The e-arve data that EN 16931 carries goes to the other fields of the
// model, as the syntax binding of ITL (E-invoicing - syntax binding for EE
// and EN, version 1.2.EN of August 2018) gives it. Several e-arve elements
// repeat an EN 16931 value: the attribute invoiceId and PaymentInfo/PaymentId
// the invoice number (BT-1), the attributes regNumber and sellerRegnumber
// the legal registration identifiers of the buyer and the seller (BT-47,
// BT-30), PaymentInfo/PayerName the name of the buyer (BT-44)… package earve
// writes them from that value, and the block holds them only when the
// document gives another value.
type Estonia struct {
	// FileDate, FileID, AppID, SenderID, ReceiverID and ContractID are the
	// header of the file (Header/Date, FileId, AppId, SenderId,
	// ReceiverId, ContractId), common to its invoices. earve.Marshal writes
	// the issue date (BT-2) and the invoice number (its first 20 bytes) for
	// the mandatory date and identifier of the file when they are empty,
	// and package earve reads them only when they differ. Header/Test goes
	// to TestIndicator.
	FileDate   Date
	FileID     string
	AppID      string
	SenderID   string
	ReceiverID string
	ContractID string
	// PayeeAccountNumber is the account of the payee of all the invoices
	// of the file (Header/PayeeAccountNumber).
	PayeeAccountNumber string

	// InvoiceID is the identifier of the invoice (attribute invoiceId) when
	// it is not the invoice number (BT-1).
	InvoiceID string
	// BuyerRegNumber and SellerRegNumber are the registration codes of the
	// buyer and the seller (attributes regNumber and sellerRegnumber) when
	// they are not their legal registration identifiers (BT-47, BT-30).
	BuyerRegNumber  string
	SellerRegNumber string
	// ServiceID is the identifier of the service of the buyer that the
	// invoice is for, such as a contract or customer number (attribute
	// serviceId).
	ServiceID string
	// ChannelID and ChannelAddress are the channel through which the invoice
	// is delivered and the address in that channel (attributes channelId and
	// channelAddress).
	ChannelID      string
	ChannelAddress string
	// Factoring says that the invoice is assigned to a factor (attribute
	// factoring).
	Factoring bool
	// TemplateID is the template of the presentation of the invoice
	// (attribute templateId).
	TemplateID string
	// Presentment asks the bank of the buyer to present the invoice
	// (attribute presentment).
	Presentment bool
	// GlobalID is the globally unique identifier of the invoice (attribute
	// invoiceGlobUniqId).
	GlobalID string
	// SellerContractID is the identifier of the contract of the seller with
	// its bank or operator (attribute sellerContractId).
	SellerContractID string

	// DocumentName is the name of the document (InvoiceInformation/
	// DocumentName, mandatory) when it is not the one earve.Marshal writes:
	// Arve for an invoice, Kreeditarve for a credit note.
	DocumentName string
	// FactorContractNumber is the number of the factoring contract
	// (InvoiceInformation/FactorContractNumber).
	FactorContractNumber string
	// ContentText is the description of the content of the invoice
	// (InvoiceInformation/InvoiceContentText).
	ContentText string
	// PaymentReferenceNumber is the payment reference of the invoice
	// information (InvoiceInformation/PaymentReferenceNumber) when it is not
	// the remittance information (BT-83) of PaymentInfo/PaymentRefId.
	PaymentReferenceNumber string
	// FineRatePerDay is the rate of the penalty for late payment, per day
	// (InvoiceInformation/FineRatePerDay).
	FineRatePerDay Decimal

	// Payable says whether the invoice is to be paid (PaymentInfo/Payable:
	// YES or NO) when the amount due for payment (BT-115) does not say it:
	// earve.Marshal writes YES when that amount is positive, NO otherwise.
	Payable string
	// PaymentDescription is the description of the payment
	// (PaymentInfo/PaymentDescription) of an invoice whose remittance
	// information (BT-83) is the payment reference (PaymentRefId).
	PaymentDescription string
	// PaymentID, PayerName and PayToName are the invoice number, the name
	// of the payer and that of the beneficiary of the payment information
	// (PaymentInfo/PaymentId, PayerName and PayToName) when they are not the
	// invoice number (BT-1), the name of the buyer (BT-44) and that of the
	// payee (BT-59) or, without one, of the seller (BT-27).
	PaymentID string
	PayerName string
	PayToName string

	// AttachmentName and Attachment are the file attached to the invoice
	// (AttachmentFile/FileName and FileBase64), such as its image as a PDF.
	AttachmentName string
	Attachment     []byte
}

// EstoniaParty is the e-arve data of a party: the seller, the buyer, the
// recipient of the invoice (Invoicee), the deliver-to party (ShipTo), the
// payer, the factor (Payee) or the tax representative of the seller.
type EstoniaParty struct {
	// UniqueCode and TransactionPartnerCode are the code of the party in the
	// systems of the parties (UniqueCode) and its code of transaction
	// partner (TransactionPartnerCode, seller only), which the binding of
	// ITL does not map to EN 16931 (section 4.3.1: neither has a scheme).
	UniqueCode             string
	TransactionPartnerCode string
	// DepID is the department or structural unit of the party (DepId).
	DepID string
	// ContactPersonCode, Fax and URL are the personal code of the contact,
	// the fax number and the web site of the contact data
	// (ContactData/ContactPersonCode, FaxNumber, URL).
	ContactPersonCode string
	Fax               string
	URL               string
	// CountryName is the name of the country of the postal address
	// (MailAddress/Country), whose code is in the EN extension
	// (MailAddressEN/CountryCode, BT-40).
	CountryName string
	// LegalAddress is the legal address of the party
	// (ContactData/LegalAddress), which is not its postal address.
	LegalAddress *EstoniaAddress
	// Accounts are the bank accounts of the party (AccountInfo). The account
	// to pay the invoice to is the payment account of the payment
	// instructions (BT-84, PaymentInfo/PayToAccount).
	Accounts []EstoniaAccount
}

// EstoniaAddress is an address of e-arve (AddressRecord).
type EstoniaAddress struct {
	Line1    string // PostalAddress1
	Line2    string // PostalAddress2
	City     string
	PostCode string
	Country  string // the name of the country
}

// EstoniaAccount is a bank account of a party (AccountDataRecord).
type EstoniaAccount struct {
	Number   string // AccountNumber
	IBAN     string
	BIC      string
	BankName string
}

// nationalEstonia appends to out the data of the Estonian blocks, as
// NationalData lists it.
func (inv *Invoice) nationalEstonia(out []string) []string {
	add := func(prefix string, v any) {
		out = appendSet(out, "EXT "+prefix+".", reflect.ValueOf(v).Elem())
	}
	if inv.Estonia != nil {
		add("Estonia", inv.Estonia)
	}
	for _, p := range []struct {
		role  string
		party *Party
	}{
		{"Seller", &inv.Seller}, {"Buyer", &inv.Buyer}, {"SellerTaxRepresentative", inv.SellerTaxRepresentative},
		{"Payee", inv.Payee}, {"ShipTo", inv.ShipTo}, {"Invoicee", inv.Invoicee}, {"Payer", inv.Payer},
	} {
		if p.party != nil && p.party.Estonia != nil {
			add(p.role+".Estonia", p.party.Estonia)
		}
	}
	return out
}
