package cdar

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/validate"
)

// Reasons (MDT-113) of a status 213 Rejetée that RejectReason gives to the
// errors of a validation report. They are codes of the list of the status
// 213 in the schematron BR-FR-CDV (BR-FR-CDV-CL-09_MDT-113_213), described
// in annex A of the standard XP Z12-012 v1.4.
const (
	// ReasonSemantic is the reason of an invoice that breaks the rules of
	// its format or of the reform (REJ_SEMAN, "Rejet pour erreur
	// sémantique"), unless another reason below describes the error.
	ReasonSemantic = "REJ_SEMAN"
	// ReasonTotal is the reason of an invoice one of whose totals is wrong,
	// such as the amount due (MONTANTTOTAL_ERR, "Montant total erroné").
	ReasonTotal = "MONTANTTOTAL_ERR"
	// ReasonCalculation is the reason of an invoice whose other
	// calculations are wrong (CALCUL_ERR, "Erreur de calcul de la
	// facture").
	ReasonCalculation = "CALCUL_ERR"
	// ReasonAddress is the reason of an invoice whose electronic address of
	// the recipient (BT-49, or BT-34) is missing or wrong (ADR_ERR,
	// "L'adresse de facturation électronique erronée").
	ReasonAddress = "ADR_ERR"
	// ReasonB2G is the reason of an invoice to the public sector that fails
	// the checks of Chorus Pro, such as its engagement number
	// (REJ_CONT_B2G, "Rejet sur contrôles métier B2G").
	ReasonB2G = "REJ_CONT_B2G"
)

// vatCategories name the VAT categories (BT-118) in the rules BR-xx-08 and
// BR-xx-09 of EN 16931 on the VAT breakdown: S, Z, E, AE, K (IC), G, O, L
// (IGIC, AF) and M (IPSI, AG).
var vatCategories = []string{"S", "Z", "E", "AE", "IC", "G", "O", "AF", "AG"}

// RejectReason returns the reason code (MDT-113) of the status 213 Rejetée
// for f, an error of a validation report:
//   - REJ_CONT_B2G (ReasonB2G) for the Chorus Pro checks (CPRO-*);
//   - MONTANTTOTAL_ERR (ReasonTotal) for the totals of the invoice (BG-22):
//     BR-CO-10 to BR-CO-16, and their versions in the schematrons
//     EXTENDED-CTC-FR of the FNFE-MPE (BR-FREXT-CO-*) and Factur-X
//     EXTENDED (BR-FXEXT-CO-*);
//   - CALCUL_ERR (ReasonCalculation) for the calculations of the VAT
//     breakdown (BG-23): BR-CO-17, BR-S-08, BR-S-09, BR-Z-08… and their
//     versions in the same schematrons (BR-FREXT-S-08ini,
//     BR-FXEXT-S-09b…);
//   - ADR_ERR (ReasonAddress) for the electronic addresses of the seller
//     and of the buyer (BT-34, BT-49): BR-62, BR-63, BR-CL-25 and the
//     French rules on them (BR-FR-12, BR-FR-13, BR-FR-21 to BR-FR-23,
//     BR-FR-25);
//   - REJ_SEMAN (ReasonSemantic) for any other error: the schema, the rules
//     of EN 16931 and of the profile, the French rules, the PDF container.
//
// The other reasons of the status 213 need what a validation report does
// not hold, and are the platform's to give: DOUBLON and REJ_UNI the
// invoices it already received, DEST_INC and REJ_ADR the directory,
// REJ_COH the reference data, REJ_REF_PJ and REJ_ASS_PJ the processing of
// the attachments. The list of the status 213 holds neither NON_CONFORME
// nor TX_TVA_ERR, reasons of the status 210 Refusée, nor SIRET_ERR, a
// reason of the statuses 206 to 208: the buyer gives them.
func RejectReason(f validate.Finding) string {
	if f.Source == validate.SourceChorusPro {
		return ReasonB2G
	}
	switch id := f.Rule; {
	case id == "BR-62" || id == "BR-63" || id == "BR-CL-25":
		return ReasonAddress
	case strings.HasPrefix(id, "BR-FR-") && (strings.HasSuffix(id, "_BT-34") || strings.HasSuffix(id, "_BT-49")):
		return ReasonAddress
	}
	// The rules of EN 16931, and their versions in the schematrons
	// EXTENDED-CTC-FR and Factur-X EXTENDED.
	rest, ok := strings.CutPrefix(f.Rule, "BR-")
	if !ok {
		return ReasonSemantic
	}
	if r, ok := strings.CutPrefix(rest, "FREXT-"); ok {
		rest = r
	} else {
		rest = strings.TrimPrefix(rest, "FXEXT-")
	}
	switch rest {
	case "CO-10", "CO-11", "CO-12", "CO-13", "CO-14", "CO-15", "CO-16":
		return ReasonTotal
	case "CO-17":
		return ReasonCalculation
	}
	// BR-S-08, BR-FREXT-S-08ini, BR-FXEXT-S-08rev, BR-FXEXT-AE-08b…
	if cat, n, ok := strings.Cut(rest, "-"); ok && slices.Contains(vatCategories, cat) {
		for _, suffix := range []string{"ini", "rev", "b"} {
			n = strings.TrimSuffix(n, suffix)
		}
		if n == "08" || n == "09" {
			return ReasonCalculation
		}
	}
	return ReasonSemantic
}

// Status codes of the transmission phase (MDT-88, BR-FR-CDV-CL-05) of the
// statuses that Deposited and Rejected build, as in the examples of
// France_RFE.
const (
	statusCodeDeposited = "10"
	statusCodeRejected  = "8"
)

// BuildOptions are the options of Deposited and Rejected.
type BuildOptions struct {
	// ID is the identifier of the message (MDT-4). When empty, it is made
	// of the invoice number, the status code, the time of reception, the
	// invoice type and the invoice date, as in the examples of France_RFE:
	// F202500003_200_20250701151000#380_20250701.
	ID string
	// Time is the time of creation of the message (MDT-8): time.Now, to the
	// second, when zero. Marshal writes its wall clock in its location.
	Time time.Time
	// Received is the time at which the platform received the invoice
	// (MDT-95), which is also the time of the status (MDT-78): Time when
	// zero.
	Received time.Time
	// BusinessProcess is the business process of the invoice (MDT-2):
	// ProcessRegulated when empty. A status for the PPF alone has none.
	BusinessProcess string
	// Platform is the approved platform that emits the status, the sender
	// and the issuer of the message (role WK), with its registration number
	// (scheme 0238) and its name. When it has no identifier and no name,
	// the sender and the issuer only carry the role, as in the examples of
	// France_RFE.
	Platform Party
	// ToBuyer adds the buyer to the recipients of the status, with its
	// SIREN, name and electronic address: the platform of the buyer
	// informs it of the rejection of an invoice it received.
	ToBuyer bool
	// PPF builds the version of the status that the platform sends to the
	// PPF alone (profile GuidelinePPF): the PPF is its only recipient, and
	// the business process is left out.
	PPF bool
}

// Deposited builds the status 200 Déposée of an invoice, which the platform
// of the seller emits once it accepted the invoice: a status of the
// transmission phase (305) sent to the seller and to the PPF, or to the PPF
// alone (BuildOptions.PPF).
func Deposited(inv *invoice.Invoice, opts *BuildOptions) (*Message, error) {
	if inv == nil {
		return nil, errors.New("cdar: nil invoice")
	}
	return build(inv, opts, StatusDeposited, statusCodeDeposited, nil), nil
}

// Rejected builds the status 213 Rejetée of an invoice from its validation
// report: a status of the transmission phase (305), sent to the seller and
// to the PPF, or to the PPF alone (BuildOptions.PPF), with one detail per
// error of the report, in the order of the report, whose reason is the one
// RejectReason gives (REJ_SEMAN, MONTANTTOTAL_ERR, CALCUL_ERR, ADR_ERR or
// REJ_CONT_B2G) and whose label gives the rule and its message. It fails
// when the report holds no error. An approved platform validates the
// invoice with validate.Options.Platform before.
func Rejected(inv *invoice.Invoice, rep *validate.Report, opts *BuildOptions) (*Message, error) {
	if inv == nil {
		return nil, errors.New("cdar: nil invoice")
	}
	var details []Detail
	if rep != nil {
		for _, f := range rep.Findings {
			if f.Severity != validate.Error {
				continue
			}
			details = append(details, Detail{
				ReasonCode: RejectReason(f),
				Reason:     f.Rule + " : " + f.Message,
				Sequence:   len(details) + 1,
			})
		}
	}
	if len(details) == 0 {
		return nil, errors.New("cdar: the validation report holds no error to reject the invoice for")
	}
	return build(inv, opts, StatusRejected, statusCodeRejected, details), nil
}

// build builds a status of the transmission phase of inv.
func build(inv *invoice.Invoice, opts *BuildOptions, code, statusCode string, details []Detail) *Message {
	var o BuildOptions
	if opts != nil {
		o = *opts
	}
	if o.Time.IsZero() {
		o.Time = time.Now().Truncate(time.Second)
	}
	if o.Received.IsZero() {
		o.Received = o.Time
	}
	m := &Message{
		ID:        o.ID,
		IssueTime: o.Time,
		Sender:    platform(o.Platform),
		Issuer:    platform(o.Platform),
	}
	if m.ID == "" {
		m.ID = inv.Number + "_" + code + "_" + o.Received.Format(dateTimeFormat) + "#" + inv.TypeCode + "_" + inv.IssueDate.Format102()
	}
	ppf := Party{IDs: []invoice.Identifier{{ID: PPFID, Scheme: SchemePlatform}}, Name: "PPF", Role: RolePPF}
	st := Status{
		InvoiceID:   inv.Number,
		StatusCode:  statusCode,
		InvoiceType: inv.TypeCode,
		ReceiptTime: o.Received,
		InvoiceDate: inv.IssueDate,
		Code:        code,
		Label:       Label(code),
		Seller:      &Party{IDs: legalIDs(&inv.Seller)},
		Details:     details,
	}
	if o.PPF {
		m.Guideline = GuidelinePPF
		m.Recipients = []Party{ppf}
		st.ReferenceType = GuidelinePPF
	} else {
		m.Guideline = GuidelineInvoice
		m.BusinessProcess = o.BusinessProcess
		if m.BusinessProcess == "" {
			m.BusinessProcess = ProcessRegulated
		}
		m.Recipients = append(m.Recipients, recipient(&inv.Seller, RoleSeller))
		if o.ToBuyer {
			m.Recipients = append(m.Recipients, recipient(&inv.Buyer, RoleBuyer))
		}
		m.Recipients = append(m.Recipients, ppf)
	}
	m.Acknowledgements = []Acknowledgement{{TypeCode: PhaseTransmission, IssueTime: o.Received, Invoices: []Status{st}}}
	return m
}

// platform returns the sender or issuer of a status: the platform p, with
// the role WK.
func platform(p Party) *Party {
	c := p
	c.IDs = append([]invoice.Identifier(nil), p.IDs...)
	c.Role = RolePlatform
	return &c
}

// recipient returns a party of the invoice as a recipient of its status:
// its legal identifiers, name and electronic address, with role.
func recipient(p *invoice.Party, role string) Party {
	return Party{IDs: legalIDs(p), Name: p.Name, Role: role, Address: p.ElectronicAddress}
}

// legalIDs returns the identifiers of a party of the invoice that a status
// gives: its legal registration identifier (BT-30, BT-47, the SIREN of
// scheme 0002 in France), else its identifiers of scheme 0002.
func legalIDs(p *invoice.Party) []invoice.Identifier {
	if p.LegalRegistration.ID != "" {
		return []invoice.Identifier{p.LegalRegistration}
	}
	var ids []invoice.Identifier
	for _, id := range p.IDs {
		if id.Scheme == invoice.SchemeSIREN {
			ids = append(ids, id)
		}
	}
	return ids
}
