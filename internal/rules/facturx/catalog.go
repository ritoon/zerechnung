package facturx

import (
	"sync"

	"github.com/ritoon/zerechnung/internal/rules"
)

// Profile masks of the rules: the profiles whose official schematron holds
// the rule. mExt stands for EXTENDED and EXTENDED-CTC-FR; only EXTENDED gets
// the BR-FXEXT rules of the EXTENDED schematron (the code list assertions
// only apply where the Factur-X schematron of the profile does, see Check);
// mOther for the other profiles (XRECHNUNG, PEPPOL), which only get the
// profile identification rules here.
const (
	mMin uint8 = 1 << iota
	mBWL
	mBasic
	mEN
	mExt
	mOther

	mLight = mMin | mBWL
	mAny   = mMin | mBWL | mBasic | mEN | mExt | mOther
)

// rule describes a rule of the package.
type rule struct {
	id   string
	sev  rules.Severity
	mask uint8
	fx   string // identifier of the assertion in the official Factur-X schematron, if any
	desc string
}

// table lists the rules. The identifiers are the business rule ones (BR-*,
// CII-SR-*) when the official assertion carries one, the identifier of the
// schematron assertion (FX-SCH-A-*) otherwise. The MINIMUM and BASIC WL
// schematrons of Factur-X 1.09.2 set no severity: all their assertions are
// errors.
var table = []rule{
	// Profile identification, all profiles.
	{"FX-PROFILE-01", rules.Error, mAny, "", "The specification identifier (BT-24) is present, so that the Factur-X profile can be determined."},
	{"FX-PROFILE-02", rules.Error, mAny, "", "The specification identifier (BT-24) is a known Factur-X, ZUGFeRD, XRechnung, Peppol, NLCIUS or CIUS-IT identifier."},
	{"FX-PROFILE-03", rules.Error, mAny, "", "The specification identifier (BT-24) uses an obsolete spelling of a known identifier: an error where the Factur-X schematron applies, whose code list of BT-24 holds the current identifiers only (FX-SCH-A-000026, 000418, 000493, 000556, 000636), a warning for an EN 16931 invoice checked against the CEN rules."},
	{"FX-SCH-A-000026", rules.Error, mAny, "FX-SCH-A-000026", "The specification identifier (BT-24) is exactly an identifier of the profile the invoice is checked against."},

	// Invoice level.
	{"BR-01", rules.Error, mLight, "", "An invoice has a specification identifier (BT-24)."},
	{"BR-02", rules.Error, mLight, "", "An invoice has an invoice number (BT-1)."},
	{"BR-03", rules.Error, mLight, "", "An invoice has an issue date (BT-2) in format 102."},
	{"BR-04", rules.Error, mLight, "", "An invoice has an invoice type code (BT-3)."},
	{"BR-05", rules.Error, mLight, "", "An invoice has an invoice currency code (BT-5)."},
	{"BR-06", rules.Error, mLight, "", "An invoice contains the seller name (BT-27)."},
	{"BR-07", rules.Error, mLight, "", "An invoice contains the buyer name (BT-44)."},
	{"BR-08", rules.Error, mLight, "", "An invoice contains the seller postal address (BG-5)."},
	{"BR-09", rules.Error, mLight, "", "The seller postal address contains a country code (BT-40)."},
	{"BR-10", rules.Error, mBWL, "", "An invoice contains the buyer postal address (BG-8)."},
	{"BR-11", rules.Error, mBWL, "", "The buyer postal address contains a country code (BT-55)."},
	{"BR-62", rules.Error, mBWL, "", "The seller electronic address (BT-34) has a scheme identifier."},
	{"BR-63", rules.Error, mBWL, "", "The buyer electronic address (BT-49) has a scheme identifier."},
	{"BR-CO-09", rules.Error, mLight, "", "VAT identifiers (BT-31, BT-48, BT-63) start with an ISO 3166-1 alpha-2 country prefix."},
	{"BR-CO-26", rules.Error, mLight, "", "The seller identifier (BT-29), legal registration identifier (BT-30) or VAT identifier (BT-31) is present."},

	// Document totals.
	{"BR-12", rules.Error, mBWL, "", "An invoice has the sum of invoice line net amounts (BT-106)."},
	{"BR-13", rules.Error, mLight, "", "An invoice has the invoice total amount without VAT (BT-109)."},
	{"BR-14", rules.Error, mLight, "", "An invoice has the invoice total amount with VAT (BT-112)."},
	{"BR-15", rules.Error, mLight, "", "An invoice has the amount due for payment (BT-115)."},
	{"BR-CO-11", rules.Error, mBWL, "", "The sum of allowances on document level (BT-107) is the sum of the document level allowance amounts (BT-92)."},
	{"BR-CO-12", rules.Error, mBWL, "", "The sum of charges on document level (BT-108) is the sum of the document level charge amounts (BT-99)."},
	{"BR-CO-13", rules.Error, mBWL, "", "The invoice total without VAT (BT-109) is the sum of line net amounts (BT-106) minus allowances (BT-107) plus charges (BT-108)."},
	{"BR-CO-14", rules.Error, mBWL, "", "The invoice total VAT amount (BT-110) is the sum of the VAT category tax amounts (BT-117)."},
	{"BR-CO-15", rules.Error, mBWL, "", "The invoice total with VAT (BT-112) is the total without VAT (BT-109) plus the total VAT amount (BT-110)."},
	{"BR-CO-16", rules.Error, mBWL, "", "The amount due for payment (BT-115) is the total with VAT (BT-112) minus the paid amount (BT-113) plus the rounding amount (BT-114)."},
	{"FX-MIN-CO-15", rules.Warning, mMin, "", "MINIMUM adaptation of BR-CO-15, not in the official MINIMUM schematron: the invoice total with VAT (BT-112) is the total without VAT (BT-109) plus the total VAT amount (BT-110)."},
	{"BR-53", rules.Error, mBWL, "", "When the VAT accounting currency code (BT-6) is present, the total VAT amount in accounting currency (BT-111) is provided, and BT-6 differs from the invoice currency."},
	{"BR-DEC-09", rules.Error, mBWL, "", "The sum of invoice line net amounts (BT-106) has at most 2 decimals."},
	{"BR-DEC-10", rules.Error, mBWL, "", "The sum of allowances on document level (BT-107) has at most 2 decimals."},
	{"BR-DEC-11", rules.Error, mBWL, "", "The sum of charges on document level (BT-108) has at most 2 decimals."},
	{"BR-DEC-12", rules.Error, mLight, "", "The invoice total amount without VAT (BT-109) has at most 2 decimals."},
	{"BR-DEC-13", rules.Error, mLight, "", "The invoice total VAT amount (BT-110) has at most 2 decimals."},
	{"BR-DEC-14", rules.Error, mLight, "", "The invoice total amount with VAT (BT-112) has at most 2 decimals."},
	{"BR-DEC-15", rules.Error, mBWL, "", "The invoice total VAT amount in accounting currency (BT-111) has at most 2 decimals."},
	{"BR-DEC-16", rules.Error, mBWL, "", "The paid amount (BT-113) has at most 2 decimals."},
	{"BR-DEC-17", rules.Error, mBWL, "", "The rounding amount (BT-114) has at most 2 decimals."},
	{"BR-DEC-18", rules.Error, mLight, "", "The amount due for payment (BT-115) has at most 2 decimals."},

	// VAT breakdown.
	{"BR-45", rules.Error, mBWL, "", "Each VAT breakdown (BG-23) has a VAT category taxable amount (BT-116)."},
	{"BR-46", rules.Error, mBWL, "", "Each VAT breakdown (BG-23) has a VAT category tax amount (BT-117)."},
	{"BR-47", rules.Error, mBWL, "", "Each VAT breakdown (BG-23) is defined by a VAT category code (BT-118)."},
	{"BR-48", rules.Error, mBWL, "", "Each VAT breakdown (BG-23) has a VAT category rate (BT-119), except for category O."},
	{"BR-CO-03", rules.Error, mBWL, "", "The VAT point date (BT-7) and the VAT point date code (BT-8) are mutually exclusive."},
	{"BR-CO-17", rules.Error, mBWL, "", "The VAT category tax amount (BT-117) is the taxable amount (BT-116) times the rate (BT-119), rounded to 2 decimals, within 1."},
	{"BR-DEC-19", rules.Error, mBWL, "", "The VAT category taxable amount (BT-116) has at most 2 decimals."},
	{"BR-DEC-20", rules.Error, mBWL, "", "The VAT category tax amount (BT-117) has at most 2 decimals."},
	{"BR-S-09", rules.Error, mBWL, "", "Standard rated: the tax amount (BT-117) is the taxable amount (BT-116) times the rate (BT-119), within 1."},
	{"BR-S-10", rules.Error, mBWL, "", "Standard rated: the VAT breakdown has no exemption reason (BT-120, BT-121)."},
	{"BR-Z-09", rules.Error, mBWL, "", "Zero rated: the VAT category tax amount (BT-117) is 0."},
	{"BR-Z-10", rules.Error, mBWL, "", "Zero rated: the VAT breakdown has no exemption reason (BT-120, BT-121)."},
	{"BR-E-09", rules.Error, mBWL, "", "Exempt from VAT: the VAT category tax amount (BT-117) is 0."},
	{"BR-E-10", rules.Error, mBWL, "", "Exempt from VAT: the VAT breakdown has an exemption reason (BT-120) or code (BT-121)."},
	{"BR-AE-09", rules.Error, mBWL, "", "Reverse charge: the VAT category tax amount (BT-117) is 0."},
	{"BR-AE-10", rules.Error, mBWL, "", "Reverse charge: the VAT breakdown has an exemption reason (BT-120) or code (BT-121)."},
	{"BR-G-09", rules.Error, mBWL, "", "Export outside the EU: the VAT category tax amount (BT-117) is 0."},
	{"BR-G-10", rules.Error, mBWL, "", "Export outside the EU: the VAT breakdown has an exemption reason (BT-120) or code (BT-121)."},
	{"BR-IC-09", rules.Error, mBWL, "", "Intra-community supply: the VAT category tax amount (BT-117) is 0."},
	{"BR-IC-10", rules.Error, mBWL, "", "Intra-community supply: the VAT breakdown has an exemption reason (BT-120) or code (BT-121)."},
	{"BR-IC-11", rules.Error, mBWL, "", "Intra-community supply: the actual delivery date (BT-72) or the invoicing period (BG-14) is present."},
	{"BR-IC-12", rules.Error, mBWL, "", "Intra-community supply: the deliver to country code (BT-80) is present."},
	{"BR-AF-10", rules.Error, mBWL, "", "IGIC (Canary Islands): the VAT breakdown has no exemption reason (BT-120, BT-121)."},
	{"BR-AG-10", rules.Error, mBWL, "", "IPSI (Ceuta and Melilla): the VAT breakdown has no exemption reason (BT-120, BT-121)."},
	{"BR-O-09", rules.Error, mBWL, "", "Not subject to VAT: the VAT category tax amount (BT-117) is 0."},
	{"BR-O-10", rules.Error, mBWL, "", "Not subject to VAT: the VAT breakdown has an exemption reason (BT-120) or code (BT-121)."},
	{"BR-O-11", rules.Error, mBWL, "", "Not subject to VAT: the invoice has no other VAT breakdown category."},
	{"BR-O-13", rules.Error, mBWL, "", "Not subject to VAT: no document level allowance has another VAT category."},
	{"BR-O-14", rules.Error, mBWL, "", "Not subject to VAT: no document level charge has another VAT category."},

	// Invoicing period.
	{"BR-29", rules.Error, mBWL, "", "The invoicing period end date (BT-74) is not before its start date (BT-73)."},
	{"BR-CO-19", rules.Error, mBWL, "", "An invoicing period (BG-14) has a start date (BT-73) or an end date (BT-74)."},

	// Document level allowances and charges.
	{"CII-SR-463", rules.Error, mBWL, "", "A document level allowance or charge has a charge indicator."},
	{"BR-31", rules.Error, mBWL, "", "A document level allowance (BG-20) has an amount (BT-92)."},
	{"BR-32", rules.Error, mBWL, "", "A document level allowance (BG-20) has a VAT category code (BT-95)."},
	{"BR-33", rules.Error, mBWL, "", "A document level allowance (BG-20) has a reason (BT-97) or a reason code (BT-98)."},
	{"BR-CO-21", rules.Error, mBWL, "", "A document level allowance (BG-20) has a reason (BT-97) or a reason code (BT-98)."},
	{"BR-DEC-01", rules.Error, mBWL, "", "The document level allowance amount (BT-92) has at most 2 decimals."},
	{"BR-DEC-02", rules.Error, mBWL, "", "The document level allowance base amount (BT-93) has at most 2 decimals."},
	{"BR-36", rules.Error, mBWL, "", "A document level charge (BG-21) has an amount (BT-99)."},
	{"BR-37", rules.Error, mBWL, "", "A document level charge (BG-21) has a VAT category code (BT-102)."},
	{"BR-38", rules.Error, mBWL, "", "A document level charge (BG-21) has a reason (BT-104) or a reason code (BT-105)."},
	{"BR-CO-22", rules.Error, mBWL, "", "A document level charge (BG-21) has a reason (BT-104) or a reason code (BT-105)."},
	{"BR-DEC-05", rules.Error, mBWL, "", "The document level charge amount (BT-99) has at most 2 decimals."},
	{"BR-DEC-06", rules.Error, mBWL, "", "The document level charge base amount (BT-100) has at most 2 decimals."},

	// VAT category of document level allowances (…-03, …-06) and charges (…-04, …-07).
	{"BR-S-03", rules.Error, mBWL, "", "Standard rated allowance: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-S-04", rules.Error, mBWL, "", "Standard rated charge: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-S-06", rules.Error, mBWL, "", "Standard rated allowance: the VAT rate (BT-96) is greater than 0."},
	{"BR-S-07", rules.Error, mBWL, "", "Standard rated charge: the VAT rate (BT-103) is greater than 0."},
	{"BR-Z-03", rules.Error, mBWL, "", "Zero rated allowance: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-Z-04", rules.Error, mBWL, "", "Zero rated charge: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-Z-06", rules.Error, mBWL, "", "Zero rated allowance: the VAT rate (BT-96) is 0."},
	{"BR-Z-07", rules.Error, mBWL, "", "Zero rated charge: the VAT rate (BT-103) is 0."},
	{"BR-E-03", rules.Error, mBWL, "", "Exempt allowance: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-E-04", rules.Error, mBWL, "", "Exempt charge: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-E-06", rules.Error, mBWL, "", "Exempt allowance: the VAT rate (BT-96) is 0."},
	{"BR-E-07", rules.Error, mBWL, "", "Exempt charge: the VAT rate (BT-103) is 0."},
	{"BR-AE-03", rules.Error, mBWL, "", "Reverse charge allowance: a seller VAT or tax identifier and the buyer VAT identifier or legal registration identifier are present."},
	{"BR-AE-04", rules.Error, mBWL, "", "Reverse charge charge: a seller VAT or tax identifier and the buyer VAT identifier or legal registration identifier are present."},
	{"BR-AE-06", rules.Error, mBWL, "", "Reverse charge allowance: the VAT rate (BT-96) is 0."},
	{"BR-AE-07", rules.Error, mBWL, "", "Reverse charge charge: the VAT rate (BT-103) is 0."},
	{"BR-G-03", rules.Error, mBWL, "", "Export allowance: the seller VAT identifier (BT-31) or tax representative VAT identifier (BT-63) is present."},
	{"BR-G-04", rules.Error, mBWL, "", "Export charge: the seller VAT identifier (BT-31) or tax representative VAT identifier (BT-63) is present."},
	{"BR-G-06", rules.Error, mBWL, "", "Export allowance: the VAT rate (BT-96) is 0."},
	{"BR-G-07", rules.Error, mBWL, "", "Export charge: the VAT rate (BT-103) is 0."},
	{"BR-IC-03", rules.Error, mBWL, "", "Intra-community allowance: the seller (or tax representative) and the buyer VAT identifiers are present."},
	{"BR-IC-04", rules.Error, mBWL, "", "Intra-community charge: the seller (or tax representative) and the buyer VAT identifiers are present."},
	{"BR-IC-06", rules.Error, mBWL, "", "Intra-community allowance: the VAT rate (BT-96) is 0."},
	{"BR-IC-07", rules.Error, mBWL, "", "Intra-community charge: the VAT rate (BT-103) is 0."},
	{"BR-AF-03", rules.Error, mBWL, "", "IGIC allowance: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-AF-04", rules.Error, mBWL, "", "IGIC charge: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-AF-06", rules.Error, mBWL, "", "IGIC allowance: the VAT rate (BT-96) is greater than 0."},
	{"BR-AF-07", rules.Error, mBWL, "", "IGIC charge: the VAT rate (BT-103) is greater than 0."},
	{"BR-AG-03", rules.Error, mBWL, "", "IPSI allowance: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-AG-04", rules.Error, mBWL, "", "IPSI charge: the seller VAT identifier (BT-31), tax registration (BT-32) or tax representative VAT identifier (BT-63) is present."},
	{"BR-AG-06", rules.Error, mBWL, "", "IPSI allowance: the VAT rate (BT-96) is 0 or greater."},
	{"BR-AG-07", rules.Error, mBWL, "", "IPSI charge: the VAT rate (BT-103) is 0 or greater."},
	{"BR-O-03", rules.Error, mBWL, "", "Not subject to VAT allowance: no seller, tax representative or buyer VAT identifier is present."},
	{"BR-O-04", rules.Error, mBWL, "", "Not subject to VAT charge: no seller, tax representative or buyer VAT identifier is present."},
	{"BR-O-06", rules.Error, mBWL, "", "Not subject to VAT allowance: no VAT rate (BT-96) is given."},
	{"BR-O-07", rules.Error, mBWL, "", "Not subject to VAT charge: no VAT rate (BT-103) is given."},

	// Parties.
	{"BR-17", rules.Error, mBWL, "", "The payee (BG-10) has a name (BT-59)."},
	{"BR-18", rules.Error, mBWL, "", "The seller tax representative (BG-11) has a name (BT-62) that is not blank."},
	{"BR-19", rules.Error, mBWL, "", "The seller tax representative (BG-11) has a postal address (BG-12)."},
	{"BR-20", rules.Error, mBWL, "", "The seller tax representative postal address has a country code (BT-69) that is not blank."},
	{"BR-56", rules.Error, mBWL, "", "The seller tax representative (BG-11) has a VAT identifier (BT-63)."},
	{"BR-57", rules.Error, mBWL, "", "The deliver to address (BG-15) has a country code (BT-80)."},
	{"CII-SR-465", rules.Error, mBWL, "", "The seller contact has a person name or a department name, not both."},
	{"CII-SR-466", rules.Error, mBWL, "", "The buyer contact has a person name or a department name, not both."},

	// Payment.
	{"BR-49", rules.Error, mBWL, "", "A payment instruction (BG-16) has a payment means type code (BT-81)."},
	{"BR-50", rules.Error, mBWL, "", "A credit transfer (codes 30, 58) has a payment account identifier (BT-84) that is not blank."},
	{"BR-61", rules.Error, mBWL, "", "A credit transfer (codes 30, 58) has a payment account identifier (BT-84)."},
	{"CII-SR-467", rules.Error, mBWL, "", "All the payment instructions (BG-16) have the same payment means type code (BT-81)."},
	{"CII-SR-470", rules.Error, mBWL, "", "A credit transfer (codes 30, 58) has either an IBAN or a proprietary account identifier (BT-84), not both."},
	{"BR-55", rules.Error, mBWL, "", "A preceding invoice reference (BG-3) has a preceding invoice number (BT-25)."},

	// Structural constraints of the schematrons that the schemas do not
	// express, one identifier per context.
	{"FX-SCH-A-000030", rules.Error, mLight, "FX-SCH-A-000030", "The buyer has exactly one name (BT-44)."},
	{"FX-SCH-A-000032", rules.Error, mLight, "FX-SCH-A-000032", "The seller has exactly one postal address (BG-5)."},
	{"FX-SCH-A-000033", rules.Error, mLight, "FX-SCH-A-000033", "The seller has at most one VAT identifier (scheme VA)."},
	{"FX-SCH-A-000034", rules.Error, mLight, "FX-SCH-A-000034", "The seller has at most one tax registration identifier (scheme FC)."},
	{"FX-SCH-A-000042", rules.Error, mLight, "FX-SCH-A-000042", "At most one invoice total VAT amount is given in the invoice currency."},
	{"FX-SCH-A-000163", rules.Error, mBWL, "FX-SCH-A-000163", "The buyer has at most one identifier (BT-46)."},
	{"FX-SCH-A-000164", rules.Error, mBWL, "FX-SCH-A-000164", "The buyer has at most one global identifier (BT-46)."},
	{"FX-SCH-A-000166", rules.Error, mBWL, "FX-SCH-A-000166", "The buyer has at most one tax registration."},
	{"FX-SCH-A-000169", rules.Error, mBWL, "FX-SCH-A-000169", "The seller tax representative has exactly one tax registration."},
	{"FX-SCH-A-000176", rules.Error, mBWL, "FX-SCH-A-000176", "Each VAT breakdown has exactly one tax amount."},
	{"FX-SCH-A-000177", rules.Error, mBWL, "FX-SCH-A-000177", "Each VAT breakdown has exactly one taxable amount."},
	{"FX-SCH-A-000192", rules.Error, mLight, "FX-SCH-A-000192", "At most one invoice total VAT amount is given in the VAT accounting currency."},
	{"FX-SCH-A-000408", rules.Error, mMin, "FX-SCH-A-000408", "The buyer legal organization has exactly one identifier (BT-47)."},
	{"FX-SCH-A-000409", rules.Error, mLight, "FX-SCH-A-000409", "The seller has exactly one name (BT-27)."},
	{"FX-SCH-A-000419", rules.Error, mBWL, "FX-SCH-A-000419", "The buyer has exactly one postal address (BG-8)."},
	{"FX-SCH-A-000420", rules.Error, mBWL, "FX-SCH-A-000420", "The global identifier of the buyer (BT-46) has a scheme identifier."},
	{"FX-SCH-A-000426", rules.Error, mBWL, "FX-SCH-A-000426", "The tax registration identifier of the buyer (BT-48) has a scheme identifier."},
	{"FX-SCH-A-000428", rules.Error, mBWL, "FX-SCH-A-000428", "The electronic address of the buyer (BT-49) has a scheme identifier."},
	{"FX-SCH-A-000431", rules.Error, mBWL, "FX-SCH-A-000431", "The seller tax representative has exactly one name (BT-62)."},
	{"FX-SCH-A-000432", rules.Error, mBWL, "FX-SCH-A-000432", "The seller tax representative has exactly one postal address (BG-12)."},
	{"FX-SCH-A-000437", rules.Error, mBWL, "FX-SCH-A-000437", "The tax registration identifier of the seller tax representative (BT-63) has a scheme identifier."},
	{"FX-SCH-A-000440", rules.Error, mBWL, "FX-SCH-A-000440", "The global identifier of the seller (BT-29) has a scheme identifier."},
	{"FX-SCH-A-000446", rules.Error, mBWL, "FX-SCH-A-000446", "The electronic address of the seller (BT-34) has a scheme identifier."},
	{"FX-SCH-A-000451", rules.Error, mBWL, "FX-SCH-A-000451", "The deliver to party has at most one identifier (BT-71)."},
	{"FX-SCH-A-000452", rules.Error, mBWL, "FX-SCH-A-000452", "The deliver to party has at most one global identifier (BT-71)."},
	{"FX-SCH-A-000453", rules.Error, mBWL, "FX-SCH-A-000453", "The global identifier of the deliver to party (BT-71) has a scheme identifier."},
	{"FX-SCH-A-000467", rules.Error, mBWL, "FX-SCH-A-000467", "The payee has at most one identifier (BT-60)."},
	{"FX-SCH-A-000468", rules.Error, mBWL, "FX-SCH-A-000468", "The payee has at most one global identifier (BT-60)."},
	{"FX-SCH-A-000469", rules.Error, mBWL, "FX-SCH-A-000469", "The payee has exactly one name (BT-59)."},
	{"FX-SCH-A-000470", rules.Error, mBWL, "FX-SCH-A-000470", "The global identifier of the payee (BT-60) has a scheme identifier."},

	// EXTENDED (BR-FXEXT, FeRD XSLT 1.09.2). The descriptions are the
	// official messages.
	{"BR-FXEXT-01", rules.Error, mExt, "", "If the Invoice Free Text subject Code (BT-21) is specified, either the coded message free text (BT-X-5) or the message free text (BT-22) must be specified, or both. If both BT-X-5 and BT-22 are specified, both must have the same meaning."},
	{"BR-FXEXT-02", rules.Error, mExt, "", "If the invoice line item free text subject code (BT-X-10) is specified, either the coded invoice line item free text (BT-X-9) or the invoice line item free text (BT-127) must be specified, or both. If both BT-X-9 and BT-127 are specified, both must have the same meaning."},
	{"BR-FXEXT-03", rules.Error, mExt, "", "Only a VAT registration ID may be provided for the following business partners: the line level Ship-To (BT-X-66), the line level Ultimate-Ship-To (BT-X-84), the Sales-Agent (BT-X-340), the Buyer-Tax-Representative (BT-X-367), the Product-Enduser (BT-X-144), the Buyer-Agent (BT-X-411), the document level Ship-To (BT-X-161), the document level Ultimate-Ship-To (BT-X-180), the Ship-From (BT-X-199), the Invoicer (BT-X-223), the Invoicee (BT-X-242), the document level Payee (BT-X-257), the Payer (BT-X-481), or the payment-term-specific Payee (BT-X-509)."},
	{"BR-FXEXT-04", rules.Warning, mExt, "", "To ensure automated processing of the article attributes without bilateral reconciliation, only values from the code list UNTDED 6313+Factur-X-Extension should be used."},
	{"BR-FXEXT-06", rules.Error, mExt, "", "For each item (BG-25), if the \"ID of the parent line\" (BT-X-304) is used, the \"Subtype of the invoice item\" (BT-X-8) must be specified."},
	{"BR-FXEXT-08", rules.Error, mExt, "", "If the \"Subtype of invoice item\" (BT-X-8) has the value \"Subtotal\" (GROUP) and the \"Net amount of the invoice item\" (BT-131) is specified, it must correspond to the sum of the BT-131 of the next lower levels for which the \"Subtype of the invoice item\" (BT-X-8) has the value \"Regular item (standard case)\" (DETAIL) or \"Subtotal\" (GROUP). As a consequence, all lower levels shall contain a BT-131 value, when BT-X-8 has the value DETAIL or GROUP."},
	{"BR-FXEXT-11", rules.Error, mExt, "", "Each \"ID of parent line\" (BT-X-304) must refer to an existing \"ID of invoice item\" (BT-126)."},
	{"BR-FXEXT-12", rules.Error, mExt, "", "If the \"Subtype of invoice line item\" (EXT-FR-FE-163 / BT-X-8) has the value \"GROUP\" and if the \"Invoice line net amount\" (BT-131) is specified, all lower levels which has \"Subtype of invoice line item\" (EXT-FR-FE-163) equal to \"GROUP\" MUST contain a \"Invoice line net amount\" (BT-131) value."},
	{"BR-FXEXT-BR-22", rules.Error, mExt, "", "Each invoice line item \"INVOICE LINE\" (BG-25) must contain the quantity of goods or services invoiced in the relevant line item as a line item \"Invoiced quantity\" (BT-129) if the \"Subtype of invoice line item\" (BT-X-8) has the value \"Normal line item (standard case)\" (DETAIL) or is not specified."},
	{"BR-FXEXT-BR-23", rules.Error, mExt, "", "An Invoice line (BG-25) shall have an Invoiced quantity unit of measure code (BT-130) if the \"Subtype of invoice line item\" (BT-X-8) has the value \"Normal line item (standard case)\" (DETAIL) or is not specified."},
	{"BR-FXEXT-BR-24", rules.Error, mExt, "", "Each Invoice line (BG-25) shall have an Invoice line net amount (BT-131), if the \"Subtype of invoice line item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-BR-26", rules.Error, mExt, "", "Each Invoice line (BG-25) shall contain the Item net price (BT-146) if the \"Subtype of invoice line item\" (BT-X-8) has the value \"Normal line item (standard case)\" (DETAIL) or is not specified."},
	{"BR-FXEXT-BR-38", rules.Error, mExt, "", "Each Document level charge or tax (BG-21) shall contain a Document level charge or tax reason (BT-104) or a Document level charge reason code (BT-105) or Document level non-VAT tax code (BT-177), or both reason and code."},
	{"BR-FXEXT-BR-44", rules.Error, mExt, "", "Each Invoice line charge or tax (BG-28) shall have an Invoice line charge or tax reason (BT-144), an Invoice line charge reason code (BT-145) or an Invoice line-level non-VAT tax type code (BT-193)."},
	{"BR-FXEXT-BR-54-1", rules.Error, mExt, "", "Each Item attribute (BG-32) shall contain an Item attribute name (BT-160) or an Item attribute code (BT-X-11), or both."},
	{"BR-FXEXT-BR-54-2", rules.Error, mExt, "", "Each Item attribute (BG-32) shall contain an Item attribute value (BT-161) or an Item attribute value with unit of measure (BT-X-12, with BT-X-12-0), but noth both."},
	{"BR-FXEXT-CII-DT-097a", rules.Error, mExt, "", "Date time string with format attribute 205 shall be YYYYMMDDHHMMSS."},
	{"BR-FXEXT-CO-04", rules.Error, mExt, "", "Each Invoice line (BG-25) shall be categorized with an Invoiced item VAT category code (BT-151) if the \"Subtype of invoice line item\" (BT-X-8) has the value \"Normal line item (standard case)\" (DETAIL) or is not specified."},
	{"BR-FXEXT-CO-10", rules.Error, mExt, "", "Absolute Value of (Sum of Invoice line net amount (BT-106) - Σ Invoice line net amounts (BT-131))<= 0,01 * Number of line net amounts (BT-131)."},
	{"BR-FXEXT-CO-11", rules.Error, mExt, "", "Absolute Value of (Sum of allowances on document level (BT-107) - Σ Document level allowance amounts (BT-92))<= 0,01 * Number of Document level allowance amounts (BT-92)."},
	{"BR-FXEXT-CO-12", rules.Error, mExt, "", "Absolute Value of (Sum of charges on document level (BT-108) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272))<= 0,01 * (Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272))."},
	{"BR-FXEXT-CO-13", rules.Error, mExt, "", "Absolute Value of (Invoice total amount without VAT (BT-109) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99)) <= 0,01 * (Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99))."},
	{"BR-FXEXT-CO-15", rules.Error, mExt, "", "If Invoice Total VAT amount (BT-110) ,where currency (BT-110-0) is equal to BT-5, is present, then the Absolute Value of (Invoice total amount with VAT (BT-112) - Invoice total amount without VAT (BT-109) - Invoice total VAT amount (BT-110)) <= 0,01 * (Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charges amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272). Else, Invoice total amount with VAT (BT-112) is equal to Invoice total amount without VAT (BT-109)."},
	{"BR-FXEXT-CO-16", rules.Error, mExt, "", "Amount due for payment (BT-115) = Invoice total amount with VAT (BT-112) -Paid amount (BT-113) + Rounding amount (BT-114) + Sum of Charge amount collected on behalf of a third party (BT-179)."},
	{"BR-FXEXT-S-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice line item\" (BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is “S” (\"Standard rated\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with “S” (\"Standard rated\")."},
	{"BR-FXEXT-Z-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is “Z” (\"Zero Rated\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with “Z” (\"Zero Rated\")."},
	{"BR-FXEXT-E-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice line item\" (EXT-FR-FE-163 / BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is \"E\" (\"Exempt from VAT\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with \"E\" (\"Exempt from VAT\")."},
	{"BR-FXEXT-AE-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice line item\" (EXT-FR-FE-163 / BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is “AE” (\"Reverse Charge\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with “AE” (\"Reverse Charge\")."},
	{"BR-FXEXT-IC-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice line item\" (BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is “K” (\"Intra-community supply\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with “K” (\"Intra-community supply\")."},
	{"BR-FXEXT-G-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice line item\" ( BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is “G” (\"Export outside the EU\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with “G” (\"Export outside the EU\")."},
	{"BR-FXEXT-O-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice line item\" (BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is “O” (\"Not subject to VAT\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with “O” (\"Not subject to VAT\")."},
	{"BR-FXEXT-AF-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice line item\" (BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is “L” (\"Canary Islands tax\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with “L” (\"Canary Islands tax\")."},
	{"BR-FXEXT-AG-01", rules.Error, mExt, "", "An Invoice that contains an Invoice line (BG-25) where the \"Subtype of invoice line item\" (BT-X-8) has the value \"DETAIL\" or is not specified, a Document level allowance (BG-20) or a Document level charge or tax (BG-21) or a Logistics Service Charge ( BG-X-42) where the VAT category code (BT-151, BT-95, BT-102, or BT-X-273) is “M” (\"Ceuta and Mellita tax\") shall contain in the VAT breakdown (BG-23) at least one VAT category code (BT-118) equal with “M” (\"Ceuta and Melilla tax\")."},
	{"BR-FXEXT-S08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23), for each different value of VAT rate (BT-119) where VAT category code (BT-118) is equal to “S” (\"Standard Rated\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Standard Rated\" (S), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified, or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176), and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},
	{"BR-FXEXT-S-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23), for each different value of VAT rate (BT-119), where VAT category code (BT-118) is equal to “S” (\"Standard Rated\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Standard Rated\" (S), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-S-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23), for each different value of VAT rate (BT-119), where VAT category code (BT-118) is equal to “S” (\"Standard Rated\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-X-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Standard Rated\" (S), and where applicable the VAT exemption reason and specification code (BT-195, BT-174 and BT-176 and BT-X-592) and the Exemption reason text (BT-194, BT-173 and BT-175 and BT-X-591) are identical with the VAT category VAT exemption reason and specification code (BT-121) and VAT exemption reason text (BT-120), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-Z-08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “Z” (\"Zero Rated\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-X-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Zero Rated\" (Z), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-Z-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “Z” (\"Zero Rated\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-X-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Zero Rated\" (Z), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-Z-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “Z” (\"Zero Rated\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-X-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Zero Rated\" (Z)."},
	{"BR-FXEXT-E-08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “E” (\"Exempt from VAT\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-X-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Exempt from VAT\" (E), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"\"DETAIL\" or is not specified or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176) and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},
	{"BR-FXEXT-E-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “E” (\"Exempt from VAT\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Exempt from VAT\" (E), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-E-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “E” (\"Exempt from VAT\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-X-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Exempt from VAT\" (E), and where applicable the VAT exemption reason and specification code (BT-195, BT-174 and BT-176 and BT-X-592) and the Exemption reason text (BT-194, BT-173 and BT-175 and BT-X-591) are identical with the VAT category VAT exemption reason and specification code (BT-121) and VAT exemption reason text (BT-120), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified"},
	{"BR-FXEXT-AE-08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “AE” (\"Reverse charge\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Reverse charge\" (AE), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176) and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},
	{"BR-FXEXT-AE-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “AE” (\"Reverse charge\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Reverse charge\" (AE), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"\"DETAIL\" or is not specified."},
	{"BR-FXEXT-AE-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “AE” (\"Reverse charge\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Reverse charge\" (AE), and where applicable the VAT exemption reason and specification code (BT-195, BT-174 and BT-176 and BT-X-592) and the Exemption reason text (BT-194, BT-173 and BT-175 and BT-X-591) are identical with the VAT category VAT exemption reason and specification code (BT-121) and VAT exemption reason text (BT-120), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-IC-08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “K” (\"Intra-community supply\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Intra-community supply\" (K), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176) and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},
	{"BR-FXEXT-IC-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “K” (\"Intra-community supply\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Intra-community supply\" (K), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-IC-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “K” (\"Intra-community supply\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-X-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Intra-community supply\" (K), and where applicable the VAT exemption reason and specification code (BT-195, BT-174 and BT-176 and BT-X-592) and the Exemption reason text (BT-194, BT-173 and BT-175 and BT-X-591) are identical with the VAT category VAT exemption reason and specification code (BT-121) and VAT exemption reason text (BT-120), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-G-08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “G” (\"Export outside the EU\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Export outside the EU\" (G), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176) and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},
	{"BR-FXEXT-G-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “G” (\"Export outside the EU\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-X-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Export outside the EU\" (G), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-G-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “G” (\"Export outside the EU\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Export outside the EU\" (G), and where applicable the VAT exemption reason and specification code (BT-195, BT-174 and BT-176 and BT-X-592) and the Exemption reason text (BT-194, BT-173 and BT-175 and BT-X-591) are identical with the VAT category VAT exemption reason and specification code (BT-121) and VAT exemption reason text (BT-120), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-O-08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “O” (\"Not subject to VAT\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Not subject to VAT\" (O), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176) and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},
	{"BR-FXEXT-O-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “O” (\"Not subject to VAT\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Not subject to VAT\" (O), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-O-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “O” (\"Not subject to VAT\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Not subject to VAT\" (O) and where applicable the VAT exemption reason and specification code (BT-195, BT-174 and BT-176 and BT-X-592) and the Exemption reason text (BT-194, BT-173 and BT-175 and BT-X-591) are identical with the VAT category VAT exemption reason and specification code (BT-121) and VAT exemption reason text (BT-120), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-AF-08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “L” (\"Canary Islands tax\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Canary Islands tax\" (L), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176) and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},
	{"BR-FXEXT-AF-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “L” (\"Canary Islands tax\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Canary Islands tax\" (L), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-AF-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “L” (\"Canary Islands tax\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Canary Islands tax\" (L), and where applicable the VAT exemption reason and specification code (BT-195, BT-174 and BT-176 and BT-X-592) and the Exemption reason text (BT-194, BT-173 and BT-175 and BT-X-591) are identical with the VAT category VAT exemption reason and specification code (BT-121) and VAT exemption reason text (BT-120), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-AG-08b", rules.Error, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “M” (\"Ceuta and Mellita tax\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Ceuta and Mellita tax\" (M), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176) and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},
	{"BR-FXEXT-AG-08ini", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “M” (\"Ceuta and Mellita tax\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Ceuta and Mellita tax\" (M), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-AG-08rev", rules.Warning, mExt, "", "In a VAT breakdown (BG-23) where VAT category code (BT-118) is equal to “M” (\"Ceuta and Mellita tax\"), Absolute Value of (VAT category taxable amount (BT-116) - ∑ Invoice line net amounts (BT-131) + Σ Document level allowance amounts (BT-92) - Σ Document level charge amounts (BT-99) - Σ Logistics Service fee amounts (BT-x-272)) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level charge amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \"Ceuta and Mellita tax\" (M), and where applicable the VAT exemption reason and specification code (BT-195, BT-174 and BT-176 and BT-X-592) and the Exemption reason text (BT-194, BT-173 and BT-175 and BT-X-591) are identical with the VAT category VAT exemption reason and specification code (BT-121) and VAT exemption reason text (BT-120), but only for lines where the \"Subtype of invoice item\" (BT-X-8) has the value \"DETAIL\" or is not specified."},
	{"BR-FXEXT-S-09b", rules.Error, mExt, "", "For each different value of VAT rate (BT-119) where the VAT category code (BT-118) is equal to “S” (\"Standard rated\"), Absolute Value of (VAT category tax amount (BT-117) - VAT category taxable amount (BT-116) multiplied by the VAT category rate (BT-119)/100) <= 0,01 * ((Number of line net amounts (BT-131) + Number of Document level allowance amounts (BT-92) + Number of Document level allowance amounts (BT-99) + Number of Logistics Service fee amounts (BT-X-272)), where the VAT category code (BT-151, BT-95, BT-102, BT-X-273) is \" Standard rated \" (S), and the VAT rate (BT-152, BT-96, BT-103, BT-X-274) equals the VAT category rate (BT-119), and only for lines where the \"Subtype of invoice line item\" (EXT-FR-FE-163 / BT-X-8) has the value \"DETAIL\" or is not specified or the same rule but also taking into account the exemption reasons in Text (BT-120) and Code (BT-121) in BG-23 and the exemption reasons on each line (BT-X-96 / BT-X-97), on Document level Allowances (BT-173 / BT-174) and on Document Level Charges (BT-175 / BT-176) and on Service logistic charges (BT-X-591 / BT-X-592). One of the two rules must be followed, bearing in mind that ultimately only the second one will have to be followed."},

	// Additions of this package.
	{"FX-DATE", rules.Error, mLight, "", "A date in format 102 is a valid calendar day written CCYYMMDD (the official schematron only checks the format code)."},
	{"FX-NOT-USED", rules.Warning, mLight, "", "The element or attribute is marked as not used in the profile by the official schematron: receivers ignore it."},
}

// catalog is the catalog of the rules, built on first use: table, then the
// code list assertions of the five profiles (see codedb.go).
var catalog = sync.OnceValue(func() (c struct {
	list []rules.RuleInfo
	byID map[string]*rule
}) {
	all := append(table[:len(table):len(table)], codeCatalog()...)
	c.byID = make(map[string]*rule, len(all))
	c.list = make([]rules.RuleInfo, 0, len(all))
	for i := range all {
		r := &all[i]
		if c.byID[r.id] != nil {
			panic("facturx: rule " + r.id + " listed twice")
		}
		c.byID[r.id] = r
		desc := r.desc
		if r.fx != "" && r.fx != r.id {
			desc += " (" + r.fx + ")"
		}
		c.list = append(c.list, rules.RuleInfo{ID: r.id, Severity: r.sev, Description: desc})
	}
	return c
})

// Catalog lists the rules implemented by this package: those of table, then
// the code list assertions of the five profiles (see codedb.go).
// The caller must not modify it.
func Catalog() []rules.RuleInfo { return catalog().list }

// byID returns the rule of identifier id, nil when there is none.
func byID(id string) *rule { return catalog().byID[id] }
