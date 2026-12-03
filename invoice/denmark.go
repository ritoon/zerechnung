package invoice

import (
	"reflect"
	"strconv"
	"strings"
)

// Denmark holds the data of an OIOUBL 2.1 invoice or credit note, the
// Danish format of NemHandel, that the EN 16931 fields of the model do not
// carry. It is the national block of the invoice; Line.Denmark and
// PaymentMeans.Denmark hold the OIOUBL data of these values. Package ubl
// reads these blocks in an invoice whose specification identifier (BT-24)
// declares OIOUBL (see IsOIOUBL); no package writes them (see
// NationalData).
//
// The OIOUBL data that EN 16931 carries goes to the other fields of the
// model, as OIOUBL defines it (guidelines of Erhvervsstyrelsen, the Danish
// Business Authority, on the repository openebusiness/common of
// git.erst.dk): the VAT of the document to the VAT breakdown (BG-23) and
// to the invoice total VAT amount (BT-110), the VAT categories translated
// to UNTDID 5305 (see VATCategoryFromOIOUBL), the VAT of a line to its VAT
// category and rate (BT-151, BT-152).
type Denmark struct {
	// OtherTaxes are the taxes of the document other than VAT: the
	// subtotals of the cac:TaxTotal whose tax scheme is not VAT (63, Moms),
	// such as the Danish excise duties (punktafgifter) on spirits, mineral
	// water, fuels or tobacco. OIOUBL counts them in the total of the taxes
	// (cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount) and in the total with
	// taxes (BT-112), which EN 16931 does not foresee.
	OtherTaxes []DenmarkTax
}

// DenmarkTax is a tax subtotal of OIOUBL (cac:TaxSubtotal): of VAT or of
// another tax, at document level or on a line.
type DenmarkTax struct {
	TaxableAmount Decimal // cbc:TaxableAmount
	TaxAmount     Decimal // cbc:TaxAmount
	// CategoryCode is the tax category as OIOUBL writes it
	// (cac:TaxCategory/cbc:ID, code list urn:oioubl:id:taxcategoryid):
	// StandardRated, ZeroRated or ReverseCharge for VAT, Excise or the code
	// of an excise duty (3010 for spirits…) for another tax.
	CategoryCode string
	Rate         Decimal // cac:TaxCategory/cbc:Percent
	// PerUnitAmount is the amount of the tax per unit
	// (cac:TaxCategory/cbc:PerUnitAmount), for the quantity BaseUnitMeasure
	// in the unit BaseUnitCode (cac:TaxCategory/cbc:BaseUnitMeasure and its
	// unitCode).
	PerUnitAmount   Decimal
	BaseUnitMeasure Decimal
	BaseUnitCode    string
	// SchemeID and SchemeName are the tax scheme
	// (cac:TaxCategory/cac:TaxScheme/cbc:ID and cbc:Name, code list
	// urn:oioubl:id:taxschemeid): 63 and Moms for VAT, another code for an
	// excise duty.
	SchemeID   string
	SchemeName string
	// TaxTypeCode says whether VAT applies to a tax other than VAT
	// (cac:TaxScheme/cbc:TaxTypeCode: StandardRated, ZeroRated or
	// ReverseCharge).
	TaxTypeCode string
}

// DenmarkLine is the OIOUBL data of an invoice line: the taxes of the line
// (cac:TaxTotal), which OIOUBL requires on each line and EN 16931 does not
// give. The VAT category and the rate of the line go to BT-151 and BT-152
// too, when the item has no cac:ClassifiedTaxCategory.
type DenmarkLine struct {
	TaxAmount Decimal      // the tax amount of the line (cac:TaxTotal/cbc:TaxAmount)
	Taxes     []DenmarkTax // the tax subtotals of the line, VAT and other taxes
}

// DenmarkPayment is the OIOUBL data of a means of payment.
type DenmarkPayment struct {
	// Channel is the payment channel (cbc:PaymentChannelCode, code list
	// urn:oioubl:codelist:paymentchannelcode): DK:BANK for a Danish bank
	// account, DK:FIK for an inpayment form (FI-kort), DK:GIRO, IBAN,
	// DK:NEMKONTO…
	Channel string
}

// OIOUBLPrefix starts the customization identifier (cbc:CustomizationID,
// BT-24) of an OIOUBL document: OIOUBL-2.1, or OIOUBL-2.01 and OIOUBL-2.02
// that the OIOUBL schematron also accepts.
const OIOUBLPrefix = "OIOUBL-"

// IsOIOUBL reports whether a specification identifier (BT-24), white space
// trimmed, declares OIOUBL: it starts with OIOUBLPrefix.
func IsOIOUBL(specificationID string) bool {
	return strings.HasPrefix(strings.TrimSpace(specificationID), OIOUBLPrefix)
}

// VATCategoryFromOIOUBL returns the UNTDID 5305 code of a VAT category of
// OIOUBL (cac:TaxCategory/cbc:ID of the VAT scheme, code list
// urn:oioubl:id:taxcategoryid), and false for a code that has none:
//
//   - StandardRated (normal moms, the standard rate) is S;
//   - ZeroRated (momsfri, no VAT) is Z, the zero rate: OIOUBL has a single
//     category for the supplies without VAT, which it writes with a rate
//     of 0, and has no category for an exemption;
//   - ReverseCharge (omvendt betalingspligt) is AE;
//   - B, M, L, K, O and G, which version 1.4 of the code list takes from
//     UNTDID 5305 (OIOUBL schematron 1.17, change NHD-348), are themselves.
//
// Excise and the codes of the excise duties are not VAT categories.
func VATCategoryFromOIOUBL(code string) (string, bool) {
	switch code {
	case "StandardRated":
		return VATStandard, true
	case "ZeroRated":
		return VATZeroRated, true
	case "ReverseCharge":
		return VATReverseCharge, true
	case "B", "M", "L", "K", "O", "G":
		return code, true
	}
	return "", false
}

// nationalDenmark appends to out the data of the Danish blocks, as
// NationalData lists it.
func (inv *Invoice) nationalDenmark(out []string) []string {
	add := func(prefix string, v any) {
		out = appendSet(out, "EXT "+prefix+".", reflect.ValueOf(v).Elem())
	}
	if inv.Denmark != nil {
		add("Denmark", inv.Denmark)
	}
	for i := range inv.Lines {
		if d := inv.Lines[i].Denmark; d != nil {
			add("Lines["+strconv.Itoa(i)+"].Denmark", d)
		}
	}
	for i := range inv.PaymentMeans {
		if d := inv.PaymentMeans[i].Denmark; d != nil {
			add("PaymentMeans["+strconv.Itoa(i)+"].Denmark", d)
		}
	}
	return out
}
