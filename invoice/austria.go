package invoice

import (
	"reflect"
	"strconv"
)

// Austria holds the data of the Austrian ebInterface format (versions 4.3
// to 6.1 of the AUSTRIAPRO schemas) that the EN 16931 fields of the model do
// not carry. It is the national block of the invoice; Party.Austria and
// DocumentReference.Austria hold the ebInterface data of these values.
// Package ebinterface reads and writes these blocks; the other packages do
// not carry them (see NationalData).
//
// The ebInterface data that EN 16931 carries goes to the other fields of the
// model, as the mapping of AUSTRIAPRO (Business Terms - Mapping
// ebInterface5p0, version 1.1) gives it: the order reference of the invoice
// recipient to the buyer reference (BT-10), the delivery to BT-72, BG-14 and
// BG-13, the payment conditions to BT-9 and BT-20, and the duplicate flag
// to CopyIndicator.
type Austria struct {
	// GeneratingSystem names the software that made the document (attribute
	// GeneratingSystem, mandatory). ebinterface.Marshal writes
	// "ZeRechnung" when it is empty.
	GeneratingSystem string
	// DocumentType is the ebInterface document type (attribute
	// DocumentType) when the invoice type code (BT-3) does not give it: the
	// final settlement (FinalSettlement, type code 380) and the subsequent
	// credit (SubsequentCredit, type code 381).
	DocumentType string
	// DocumentTitle is the title of the document (attribute DocumentTitle).
	DocumentTitle string
	// ManualProcessing asks the recipient to process the invoice by hand
	// (attribute ManualProcessing).
	ManualProcessing bool
	// Language is the language of the document (attribute Language) when it
	// has no ISO 639-1 code for Language: versions 4.3 and 5.0 give an ISO
	// 639-2 code, which is read as its ISO 639-1 code when it has one.
	Language string

	// HeaderDescription and FooterDescription are the texts before and
	// after the lines of the invoice (Details/HeaderDescription and
	// Details/FooterDescription).
	HeaderDescription string
	FooterDescription string

	// OtherTaxes are the taxes other than VAT (Tax/OtherTax), such as a
	// local tax: they are part of the total with VAT (BT-112) that
	// ebInterface gives, which EN 16931 does not foresee.
	OtherTaxes []AustriaTax

	// NoPayment says that nothing is to be paid (PaymentMethod/NoPayment).
	NoPayment bool
	// DirectDebitType and DebitCollectionDate are the scheme of the SEPA
	// direct debit (SEPADirectDebit/Type: B2C or B2B) and the date of the
	// debit (SEPADirectDebit/DebitCollectionDate).
	DirectDebitType     string
	DebitCollectionDate Date
	// ConsolidatorPayable says that the amount is paid to the consolidator
	// (attribute ConsolidatorPayable of UniversalBankTransaction).
	ConsolidatorPayable bool
	// PaymentReferenceCheckSum is the check digit of the payment reference
	// (BT-83, attribute CheckSum of PaymentReference).
	PaymentReferenceCheckSum string

	// Discounts are the discounts for early payment (Skonto,
	// PaymentConditions/Discount).
	Discounts []AustriaDiscount
	// MinimumPayment is the minimum amount of a partial payment
	// (PaymentConditions/MinimumPayment).
	MinimumPayment Decimal
}

// AustriaTax is a tax other than VAT (OtherTax).
type AustriaTax struct {
	TaxableAmount Decimal // TaxableAmount (from version 6.0)
	Rate          Decimal // TaxPercent (from version 6.0)
	// CategoryCode is the category of the tax (attribute TaxCategoryCode of
	// TaxPercent).
	CategoryCode string
	Amount       Decimal // TaxAmount (Amount before version 6.0)
	Comment      string  // Comment, the name of the tax
}

// AustriaDiscount is a discount for early payment (Skonto, Discount).
type AustriaDiscount struct {
	// PaymentDate is the last day of payment that gives the discount.
	PaymentDate Date
	BaseAmount  Decimal // the amount the percentage applies to
	Percentage  Decimal
	Amount      Decimal
	Comment     string // from version 5.0
}

// AustriaParty is the ebInterface data of a party: the biller (seller), the
// invoice recipient (buyer) or the deliver-to party.
type AustriaParty struct {
	// Salutation is the salutation of the contact (Contact/Salutation, in
	// the address in version 4.3).
	Salutation string
	// POBox is the post office box of the address (Address/POBox).
	POBox string
	// CountryName is the name of the country of the address (text of
	// Address/Country, whose attribute CountryCode goes to the country code
	// of the address).
	CountryName string
	// Phone is the phone number of the address (Address/Phone), which is
	// not the phone of the contact.
	Phone string

	// OrderDate and OrderDescription are the date and the description of
	// the order of the party (OrderReference/ReferenceDate and Description),
	// whose identifier goes to the buyer reference (BT-10) for the invoice
	// recipient and to the sales order reference (BT-14) for the biller.
	OrderDate        Date
	OrderDescription string

	// FurtherIDs are the identifiers of the party other than its company
	// register number (FurtherIdentification of a type other than FN, which
	// goes to the legal registration identifier).
	FurtherIDs []AustriaID
	// AddressIDs are the identifiers of the address other than a GLN or a
	// DUNS number (AddressIdentifier of a type other than GLN and DUNS, which
	// go to the party identifiers with the schemes 0088 and 0060).
	AddressIDs []AustriaID

	// AccountingArea and SubOrganizationID are the accounting area and the
	// sub-organization of the invoice recipient (AccountingArea,
	// SubOrganizationID).
	AccountingArea    string
	SubOrganizationID string
}

// AustriaID is an identifier with its type (FurtherIdentification with the
// attribute IdentificationType, AddressIdentifier with the attribute
// AddressIdentifierType).
type AustriaID struct {
	Type string
	ID   string
}

// AustriaReference is the ebInterface data of a preceding invoice reference
// (BG-3): the cancelled original document (CancelledOriginalDocument) or a
// related document (RelatedDocument).
type AustriaReference struct {
	// Cancelled says that the reference is the cancelled original document
	// (CancelledOriginalDocument): the invoice cancels it. A related
	// document otherwise.
	Cancelled bool
	// DocumentType is the ebInterface document type of the referenced
	// document (DocumentType) when its type code does not give it (see
	// Austria.DocumentType).
	DocumentType string
	// Comment is the comment on the reference (Comment).
	Comment string
}

// nationalAustria appends to out the data of the Austrian blocks, as
// NationalData lists it.
func (inv *Invoice) nationalAustria(out []string) []string {
	add := func(prefix string, v any) {
		out = appendSet(out, "EXT "+prefix+".", reflect.ValueOf(v).Elem())
	}
	if inv.Austria != nil {
		add("Austria", inv.Austria)
	}
	for _, p := range []struct {
		role  string
		party *Party
	}{
		{"Seller", &inv.Seller}, {"Buyer", &inv.Buyer}, {"ShipTo", inv.ShipTo},
	} {
		if p.party != nil && p.party.Austria != nil {
			add(p.role+".Austria", p.party.Austria)
		}
	}
	for i := range inv.PrecedingInvoices {
		if a := inv.PrecedingInvoices[i].Austria; a != nil {
			add("PrecedingInvoices["+strconv.Itoa(i)+"].Austria", a)
		}
	}
	return out
}
