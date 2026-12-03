package finvoice

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// The Finvoice versions that the package reads: the value of the attribute
// Version of the root element Finvoice.
const (
	Version30  = "3.0"
	Version201 = "2.01"
)

// ErrNotFinvoice is returned (wrapped) by Parse when the document is
// well-formed XML but not a Finvoice 3.0 or 2.01 invoice, for example a UBL
// invoice or a Finvoice 1.3 document.
var ErrNotFinvoice = errors.New("finvoice: not a Finvoice 3.0 or 2.01 invoice")

// Issue is a value that could not be read: a malformed amount or date. The
// corresponding field of the invoice is left empty.
type Issue struct {
	Path    string // location of the element, as given by xmltree.Node.Path
	Line    int    // line of the element in the document, 1-based
	Message string
}

// String formats the issue as "line <Line>: <Path>: <Message>".
func (i Issue) String() string {
	return "line " + strconv.Itoa(i.Line) + ": " + i.Path + ": " + i.Message
}

// IssuesError is the error returned by Parse, together with the invoice,
// when some values could not be read. Everything else was read: a caller
// that tolerates incomplete data can use the invoice and inspect Issues with
// errors.As.
type IssuesError struct {
	Issues []Issue
}

// Error gives the number of issues and the first one.
func (e *IssuesError) Error() string {
	if len(e.Issues) == 1 {
		return "finvoice: unreadable value at " + e.Issues[0].String()
	}
	return "finvoice: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// Version returns the Finvoice version of the document whose root element
// is root: "3.0" or "2.01", or "" when root is not the element Finvoice, in
// no namespace, with one of these versions in its attribute Version.
func Version(root *xmltree.Node) string {
	if !isRoot(root) {
		return ""
	}
	switch v, _ := root.LookupAttr("Version"); strings.TrimSpace(v) {
	case Version30:
		return Version30
	case Version201:
		return Version201
	}
	return ""
}

// isRoot reports whether root is the element Finvoice in no namespace.
func isRoot(root *xmltree.Node) bool {
	return root != nil && root.Name == "Finvoice" && root.Space == ""
}

// IsFinvoice reports whether root is the root element of a Finvoice 3.0 or
// 2.01 invoice.
func IsFinvoice(root *xmltree.Node) bool { return Version(root) != "" }

// Parse reads a Finvoice 3.0 or 2.01 invoice, in any of the encodings that
// package xmltree reads, ISO-8859-15 (the encoding of Finvoice) among them.
//
// It fails, with a nil invoice, only when data is not well-formed XML or its
// root is not Finvoice with the version 3.0 or 2.01 (the error then wraps
// ErrNotFinvoice). When some values cannot be read, Parse returns the
// invoice with the corresponding fields empty and an *IssuesError listing
// them.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as the column
// EN16931 of the Finvoice 3.0 data list of Finanssiala gives it and as the
// documentation of the package describes it, and the Finvoice type of the
// document, its transmission details and its payment instruction to the
// national block (see invoice.Finland). The invoice has the EN 16931
// profile (invoice.ProfileEN16931). The amounts are read as written, with
// their sign: a Finvoice credit note (INV02) gives negative amounts. The
// totals that the document does not give (only the total with VAT, BT-112,
// is mandatory) are derived from the lines, the allowances and charges and
// the VAT breakdown.
//
// Nothing is dropped, except the values that Marshal derives (see
// invoice.Finland): the elements and attributes that the model does not
// carry, the rows made of SubInvoiceRow elements, which EN 16931 does not
// know, and the content of ExternalSpecificationDetails are kept as
// extensions (see invoice.Extension), in the Extensions field of the value
// that encloses them (the invoice, a party, a line…), with paths made of the
// local names of the elements ("DeliveryDetails/DeliveryMethodText").
// Invoice.Unmodeled lists them.
func Parse(data []byte) (*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("finvoice: %w", err)
	}
	if err := checkRoot(root); err != nil {
		return nil, err
	}
	inv, issues := ParseTree(root)
	if len(issues) > 0 {
		return inv, &IssuesError{Issues: issues}
	}
	return inv, nil
}

// ParseTree reads a Finvoice invoice from an already parsed tree (see
// Parse). If root is not a Finvoice 3.0 or 2.01 invoice, it returns no
// invoice and a single issue that says why.
func ParseTree(root *xmltree.Node) (*invoice.Invoice, []Issue) {
	if err := checkRoot(root); err != nil {
		is := Issue{Message: err.Error()}
		if root != nil {
			is.Path, is.Line = root.Path(), root.Line
		}
		return nil, []Issue{is}
	}
	inv := &invoice.Invoice{Profile: invoice.ProfileEN16931, Finland: new(invoice.Finland)}
	r := &reader{version: Version(root), inv: inv, fi: inv.Finland, currency: documentCurrency(root)}
	inv.Currency = r.currency
	h := r.hold(root, &inv.Extensions, "Version")
	r.children(root, rootMulti, r.document)
	r.release(h)
	r.finish()
	return inv, r.issues
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotFinvoice
	case Version(root) != "":
		return nil
	case isRoot(root):
		v, _ := root.LookupAttr("Version")
		return fmt.Errorf("%w: Finvoice version %q", ErrNotFinvoice, v)
	}
	return fmt.Errorf("%w: root element is <%s>", ErrNotFinvoice, root.Name)
}

// documentCurrency returns the invoice currency code (BT-5): the attribute
// AmountCurrencyIdentifier of InvoiceDetails/InvoiceTotalVatIncludedAmount.
func documentCurrency(root *xmltree.Node) string {
	for _, c := range root.Children {
		if c.Name != "InvoiceDetails" || c.Space != "" {
			continue
		}
		for _, k := range c.Children {
			if k.Name == "InvoiceTotalVatIncludedAmount" && k.Space == "" {
				v, _ := k.LookupAttr("AmountCurrencyIdentifier")
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

// reader maps a Finvoice tree to the model.
//
// Every element and attribute of the document is either read into a field of
// the model or kept as an extension: each container function handles the
// children it knows and passes the others to unread. Extensions go to the
// value being read whose Extensions field is ext, with a path relative to the
// element of that value (path holds the names of the elements).
type reader struct {
	version string
	issues  []Issue

	ext  *[]invoice.Extension
	path []string

	inv      *invoice.Invoice
	fi       *invoice.Finland
	currency string // invoice currency code (BT-5)

	means                []invoice.PaymentMeans // one per SellerAccountDetails
	meansCode, meansText string                 // EpiPaymentMeansCode, EpiPaymentMeansText (BT-81, BT-82)
	card                 *invoice.PaymentMeans  // PaymentCardInfo (BG-18)
	debited              string                 // DirectDebitInfo/DebitedAccountID (BT-91)
	mandate              string                 // DirectDebitInfo/MandateReference (BT-89)
	urlNames, urls       []string               // InvoiceUrlNameText, InvoiceUrlText
	typeCode             string                 // InvoiceTypeCode
	typeText             string                 // InvoiceTypeText
	messageID            string                 // MessageIdentifier
	epi                  epiData

	buf []byte
}

// epiData holds the values of the payment instruction (EpiDetails) until
// finish compares them with the values Marshal derives.
type epiData struct {
	date      invoice.Date
	reference string
	bic       string
	name      string
	bei       string
	account   string
	scheme    string
	charge    string
	due       invoice.Date
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// attr returns the trimmed value of the unqualified attribute name of n.
func (r *reader) attr(n *xmltree.Node, name string) string {
	for _, a := range n.Attrs {
		if a.Name == name && a.Prefix == "" {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

// holder is the state saved by hold.
type holder struct {
	ext  *[]invoice.Extension
	path []string
}

// hold makes the value whose Extensions field is ext the receiver of the
// extensions found until release, with paths relative to n, its element.
// The attributes of n itself, but the known ones, are kept with an empty
// path.
func (r *reader) hold(n *xmltree.Node, ext *[]invoice.Extension, known ...string) holder {
	h := holder{r.ext, r.path}
	r.ext, r.path = ext, r.path[len(r.path):]
	r.keepAttrs(n, "", known)
	return h
}

func (r *reader) release(h holder) { r.ext, r.path = h.ext, h.path }

// enter starts reading the children of the container n: its attributes,
// but the known ones, are kept as extensions and its name extends the path.
func (r *reader) enter(n *xmltree.Node, known []string) {
	r.keepAttrs(n, r.attrPath(n), known)
	r.path = append(r.path, qname(n))
}

func (r *reader) leave() { r.path = r.path[:len(r.path)-1] }

// unread keeps n, a child of the current container, as an extension.
func (r *reader) unread(n *xmltree.Node) {
	r.buf = appendElement(r.buf[:0], n)
	*r.ext = append(*r.ext, invoice.Extension{Path: strings.Join(r.path, "/"), XML: string(r.buf)})
}

// keepAttrs keeps the attributes of n but the known ones, whose location is
// path (see attrPath). Qualified attributes (xsi:noNamespaceSchemaLocation…)
// are not part of the data.
func (r *reader) keepAttrs(n *xmltree.Node, path string, known []string) {
	for _, a := range n.Attrs {
		if a.Prefix != "" || slices.Contains(known, a.Name) {
			continue
		}
		*r.ext = append(*r.ext, invoice.Extension{Path: path, Attr: a.Name, Value: a.Value})
	}
}

// attrPath returns the location of n, a child of the current container:
// the current path followed by the name of n, with its occurrence number
// when it is not the first child of that name.
func (r *reader) attrPath(n *xmltree.Node) string {
	name := qname(n)
	if p := n.Parent; p != nil {
		k := 0
		for _, s := range p.Children {
			if s == n {
				break
			}
			if s.Name == n.Name && s.Space == n.Space {
				k++
			}
		}
		if k > 0 {
			name += "[" + strconv.Itoa(k+1) + "]"
		}
	}
	if len(r.path) == 0 {
		return name
	}
	return strings.Join(r.path, "/") + "/" + name
}

// qname returns the name of n, with its prefix when it is an element of a
// namespace (Finvoice has none).
func qname(n *xmltree.Node) string {
	if n.Prefix != "" {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// appendElement appends n serialized as XML: the elements of Finvoice, in
// no namespace, are written with their name alone, the other elements keep
// their prefix and get a namespace declaration. The qualified attributes
// (xsi:…) are not kept, but xml:lang and the like.
func appendElement(b []byte, n *xmltree.Node) []byte {
	name, decl := qname(n), ""
	if n.Space != "" && (n.Parent == nil || n.Parent.Space != n.Space || n.Parent.Prefix != n.Prefix) {
		if n.Prefix != "" {
			decl = "xmlns:" + n.Prefix + `="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		} else {
			decl = `xmlns="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		}
	} else if n.Space == "" && n.Parent != nil && n.Parent.Space != "" && n.Parent.Prefix == "" {
		decl = `xmlns=""`
	}
	b = append(b, '<')
	b = append(b, name...)
	if decl != "" {
		b = append(b, ' ')
		b = append(b, decl...)
	}
	for _, a := range n.Attrs {
		if a.Prefix != "" && a.Prefix != "xml" {
			continue
		}
		b = append(b, ' ')
		if a.Prefix != "" {
			b = append(b, a.Prefix...)
			b = append(b, ':')
		}
		b = append(b, a.Name...)
		b = append(b, '=', '"')
		b = xmlenc.AppendEscaped(b, a.Value, true)
		b = append(b, '"')
	}
	b = append(b, '>')
	if len(n.Children) == 0 {
		b = xmlenc.AppendEscaped(b, n.Text, false)
	} else {
		for _, c := range n.Children {
			b = appendElement(b, c)
		}
	}
	b = append(b, '<', '/')
	b = append(b, name...)
	return append(b, '>')
}

// names returns the set of names.
func names(s ...string) map[string]bool {
	m := make(map[string]bool, len(s))
	for _, n := range s {
		m[n] = true
	}
	return m
}

// The elements that may repeat in a container, which children reads each
// time they appear.
var (
	rootMulti     = names("AnyPartyDetails", "InvoiceRow", "InvoiceUrlNameText", "InvoiceUrlText")
	partyMulti    = names("SellerOrganisationName", "SellerCode", "BuyerOrganisationName", "DeliveryOrganisationName", "AnyPartyOrganisationName")
	addressMulti  = names("SellerStreetName", "BuyerStreetName", "DeliveryStreetName", "AnyPartyStreetName")
	sellerMulti   = names("SellerAccountDetails")
	deliveryMulti = names("FinalDestinationName")
	detailsMulti  = names("OriginalInvoiceReference", "DefinitionDetails", "VatSpecificationDetails", "InvoiceFreeText",
		"PaymentTermsDetails", "DiscountDetails", "ChargeDetails")
	termsMulti = names("PaymentTermsFreeText")
	vatMulti   = names("VatFreeText")
	rowMulti   = names("ArticleGroupIdentifier", "RowDefinitionDetails", "RowFreeText", "RowProgressiveDiscountDetails", "RowChargeDetails")
)

// children reads the children of n, whose element is the current
// container or the element of the value held: f handles each element of
// Finvoice (in no namespace) the first time it appears, or each time when
// multi holds its name, and returns false for an element it does not take.
// The other elements are kept as extensions.
func (r *reader) children(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool) {
	seen := map[string]bool{}
	for _, c := range n.Children {
		if c.Space != "" || seen[c.Name] && !multi[c.Name] || !f(c) {
			r.unread(c)
			continue
		}
		seen[c.Name] = true
	}
}

// fields reads the children of the container n with f (see children). The
// attributes of n but the known ones are kept as extensions.
func (r *reader) fields(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool, known ...string) {
	r.enter(n, known)
	r.children(n, multi, f)
	r.leave()
}

// text returns the trimmed text of the leaf n and keeps its attributes but
// the known ones, and its child elements.
func (r *reader) text(n *xmltree.Node, known ...string) string {
	r.keepAttrs(n, r.attrPath(n), known)
	if len(n.Children) > 0 {
		r.path = append(r.path, qname(n))
		for _, k := range n.Children {
			r.unread(k)
		}
		r.leave()
	}
	return strings.TrimSpace(n.Text)
}

// amount reads an amount, whose attribute AmountCurrencyIdentifier is
// dropped when it is the invoice currency and kept as an extension
// otherwise.
func (r *reader) amount(n *xmltree.Node, known ...string) invoice.Decimal {
	if r.attr(n, "AmountCurrencyIdentifier") == r.currency {
		known = append(known, "AmountCurrencyIdentifier")
	}
	return r.parseDecimal(n, r.text(n, known...))
}

// decimal reads a percentage, a quantity or an exchange rate.
func (r *reader) decimal(n *xmltree.Node, known ...string) invoice.Decimal {
	return r.parseDecimal(n, r.text(n, known...))
}

// parseDecimal reads a number with a decimal comma, as Finvoice writes
// them ("1234,50"), or a decimal point.
func (r *reader) parseDecimal(n *xmltree.Node, s string) invoice.Decimal {
	if s == "" {
		return invoice.Decimal{}
	}
	d, err := invoice.ParseDecimal(strings.Replace(s, ",", ".", 1))
	if err != nil || strings.Contains(s, ",") && strings.Contains(s, ".") {
		r.issue(n, fmt.Sprintf("invalid number %q", s))
		return invoice.Decimal{}
	}
	return d
}

// date reads a date (CCYYMMDD, attribute Format="CCYYMMDD").
func (r *reader) date(n *xmltree.Node) invoice.Date {
	var known []string
	if r.attr(n, "Format") == "CCYYMMDD" {
		known = formatAttr
	}
	s := r.text(n, known...)
	if s == "" {
		return invoice.Date{}
	}
	d, err := invoice.ParseDate(s, "102")
	if err != nil {
		r.issue(n, err.Error())
		return invoice.Date{}
	}
	return d
}

var formatAttr = []string{"Format"}

// document reads a child of the root element.
func (r *reader) document(c *xmltree.Node) bool {
	inv := r.inv
	switch c.Name {
	case "MessageTransmissionDetails":
		r.message(c)
	case "SellerPartyDetails":
		r.party(c, "Seller", &inv.Seller, sellerFields)
	case "SellerContactPersonName":
		contact(&inv.Seller).PersonName = r.text(c)
	case "SellerContactPersonDepartment":
		contact(&inv.Seller).DepartmentName = r.text(c)
	case "SellerCommunicationDetails":
		r.communication(c, "Seller", &inv.Seller)
	case "SellerInformationDetails":
		r.sellerInformation(c)
	case "BuyerPartyDetails":
		r.party(c, "Buyer", &inv.Buyer, buyerFields)
	case "BuyerContactPersonName":
		contact(&inv.Buyer).PersonName = r.text(c)
	case "BuyerContactPersonDepartment":
		contact(&inv.Buyer).DepartmentName = r.text(c)
	case "BuyerCommunicationDetails":
		r.communication(c, "Buyer", &inv.Buyer)
	case "DeliveryPartyDetails":
		r.party(c, "Delivery", shipTo(inv), deliveryFields)
	case "DeliveryDetails":
		r.deliveryDetails(c)
	case "AnyPartyDetails":
		return r.anyParty(c)
	case "InvoiceDetails":
		r.details(c)
	case "PaymentCardInfo":
		r.cardInfo(c)
	case "DirectDebitInfo":
		r.directDebit(c)
	case "InvoiceRow":
		return r.row(c)
	case "EpiDetails":
		r.epiDetails(c)
	case "InvoiceUrlNameText":
		r.urlNames = append(r.urlNames, r.text(c))
	case "InvoiceUrlText":
		r.urls = append(r.urls, r.text(c))
	default:
		return false
	}
	return true
}

// message reads MessageTransmissionDetails.
func (r *reader) message(n *xmltree.Node) {
	inv := r.inv
	m := &invoice.FinlandMessage{}
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "MessageSenderDetails":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "FromIdentifier":
					inv.Seller.ElectronicAddress = r.identifier(k)
				case "FromIntermediator":
					m.FromIntermediator = r.text(k)
				default:
					return false
				}
				return true
			})
		case "MessageReceiverDetails":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "ToIdentifier":
					inv.Buyer.ElectronicAddress = r.identifier(k)
				case "ToIntermediator":
					m.ToIntermediator = r.text(k)
				default:
					return false
				}
				return true
			})
		case "MessageDetails":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "MessageIdentifier":
					r.messageID = r.text(k)
				case "MessageTimeStamp":
					m.TimeStamp = r.text(k)
				case "RefToMessageIdentifier":
					m.RefToMessageID = r.text(k)
				case "ImplementationCode":
					inv.BusinessProcess = r.text(k)
				case "SpecificationIdentifier":
					inv.SpecificationID = r.text(k)
				default:
					return false
				}
				return true
			})
		default:
			return false
		}
		return true
	})
	r.fi.Message = m
}

// identifier reads an identifier with its attribute SchemeID.
func (r *reader) identifier(n *xmltree.Node) invoice.Identifier {
	return invoice.Identifier{Scheme: r.attr(n, "SchemeID"), ID: r.text(n, "SchemeID")}
}

// partyFields says which elements of the party details of a role carry
// EN 16931 data: the others are kept as extensions.
type partyFields struct {
	legal, trading, vat, code, address bool
}

var (
	sellerFields   = partyFields{legal: true, trading: true, vat: true, code: true, address: true}
	buyerFields    = sellerFields
	deliveryFields = partyFields{address: true}
	payeeFields    = partyFields{legal: true}
	taxRepFields   = partyFields{vat: true, address: true}
)

// party reads the party details of a role (SellerPartyDetails…), whose
// elements start with prefix: Seller, Buyer, Delivery or AnyParty.
func (r *reader) party(n *xmltree.Node, prefix string, p *invoice.Party, f partyFields) {
	h := r.hold(n, &p.Extensions)
	named := false
	r.children(n, partyMulti, func(c *xmltree.Node) bool {
		switch strings.TrimPrefix(c.Name, prefix) {
		case "PartyIdentifier", "Identifier":
			if !f.legal || c.Name != prefix+"PartyIdentifier" && c.Name != "AnyPartyIdentifier" {
				return false
			}
			p.LegalRegistration = r.identifier(c)
		case "OrganisationName":
			if named {
				return false
			}
			p.Name, named = r.text(c), true
		case "OrganisationTradingName":
			if !f.trading {
				return false
			}
			p.TradingName = r.text(c)
		case "OrganisationTaxCode":
			if !f.vat {
				return false
			}
			p.VATID = r.text(c)
		case "Code":
			if !f.code || prefix == "Buyer" && len(p.IDs) > 0 {
				return false
			}
			p.IDs = append(p.IDs, r.identifier(c))
		case "PostalAddressDetails":
			if !f.address {
				return false
			}
			r.address(c, prefix, &p.Address)
		default:
			return false
		}
		return true
	})
	r.release(h)
}

// address reads the postal address details of a role.
func (r *reader) address(n *xmltree.Node, prefix string, a *invoice.Address) {
	streets := 0
	r.fields(n, addressMulti, func(c *xmltree.Node) bool {
		switch strings.TrimPrefix(c.Name, prefix) {
		case "StreetName":
			switch streets {
			case 0:
				a.Line1 = r.text(c)
			case 1:
				a.Line2 = r.text(c)
			case 2:
				a.Line3 = r.text(c)
			default:
				return false
			}
			streets++
		case "TownName":
			a.City = r.text(c)
		case "PostCodeIdentifier":
			a.PostCode = r.text(c)
		case "CountrySubdivision":
			a.CountrySubdivision = r.text(c)
		case "CountryCode":
			a.CountryCode = r.text(c)
		default:
			return false
		}
		return true
	})
}

// contact returns the contact of p, which it creates when needed.
func contact(p *invoice.Party) *invoice.Contact {
	if p.Contact == nil {
		p.Contact = new(invoice.Contact)
	}
	return p.Contact
}

// shipTo returns the deliver-to party of inv, which it creates when needed.
func shipTo(inv *invoice.Invoice) *invoice.Party {
	if inv.ShipTo == nil {
		inv.ShipTo = new(invoice.Party)
	}
	return inv.ShipTo
}

// communication reads the communication details of the seller or of the
// buyer: phone (BT-42, BT-57) and e-mail (BT-43, BT-58).
func (r *reader) communication(n *xmltree.Node, prefix string, p *invoice.Party) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch strings.TrimPrefix(c.Name, prefix) {
		case "PhoneNumberIdentifier":
			contact(p).Phone = r.text(c)
		case "EmailaddressIdentifier":
			contact(p).Email = r.text(c)
		default:
			return false
		}
		return true
	})
}

// sellerInformation reads SellerInformationDetails: the tax registration
// (BT-32), the additional legal information (BT-33) and the accounts of
// the seller (BG-17).
func (r *reader) sellerInformation(n *xmltree.Node) {
	s := &r.inv.Seller
	r.fields(n, sellerMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "SellerTaxRegistrationText":
			s.TaxRegistrationID = r.text(c)
		case "SellerAdditionalLegalInfo":
			s.Description = r.text(c)
		case "SellerAccountDetails":
			r.account(c)
		default:
			return false
		}
		return true
	})
}

// account reads a SellerAccountDetails as a means of payment (BG-16, BG-17).
func (r *reader) account(n *xmltree.Node) {
	pm := invoice.PaymentMeans{}
	h := r.hold(n, &pm.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "SellerAccountID":
			switch scheme := r.attr(c, "IdentificationSchemeName"); scheme {
			case "IBAN":
				pm.PayeeIBAN = r.text(c, "IdentificationSchemeName")
			case "BBAN":
				pm.PayeeProprietaryID = r.text(c, "IdentificationSchemeName")
			default:
				pm.PayeeProprietaryID = r.text(c)
			}
		case "SellerBic":
			pm.PayeeBIC = r.text(c, bicAttr(r.attr(c, "IdentificationSchemeName"))...)
		case "SellerAccountName":
			pm.PayeeAccountName = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	r.means = append(r.means, pm)
}

// bicAttr returns the known attribute of a BIC: IdentificationSchemeName
// when it is BIC, its only value.
func bicAttr(scheme string) []string {
	if scheme == "BIC" {
		return schemeAttr
	}
	return nil
}

var schemeAttr = []string{"IdentificationSchemeName"}

// deliveryDetails reads DeliveryDetails: the delivery date (BT-72), the
// waybill (BT-15) and delivery note (BT-16) identifiers and the deliver-to
// location identifier (BT-71).
func (r *reader) deliveryDetails(n *xmltree.Node) {
	inv := r.inv
	r.fields(n, deliveryMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "DeliveryDate":
			inv.DeliveryDate = r.date(c)
		case "WaybillIdentifier":
			inv.ReceivingAdviceReference = r.text(c)
		case "DeliveryNoteIdentifier":
			inv.DespatchAdviceReference = r.text(c)
		case "FinalDestinationName":
			if p := shipTo(inv); len(p.IDs) == 0 {
				p.IDs = append(p.IDs, r.identifier(c))
				return true
			}
			return false
		default:
			return false
		}
		return true
	})
}

// The codes of AnyPartyDetails that the data list gives for the payee
// (BG-10) and the seller tax representative (BG-11), and the texts of
// AnyPartyText that Marshal writes for them, the names the data list gives
// these parties.
const (
	payeeCode    = "PaymentReceiver"
	taxRepCode   = "SellerTaxRepr"
	payeeText    = "MUU MAKSUNSAAJA"
	taxRepText   = "VEROEDUSTAJA"
	anyPartyAttr = "AnyPartyCode"
)

// anyParty reads an AnyPartyDetails of the payee or of the seller tax
// representative; it returns false for the other parties, kept as
// extensions.
func (r *reader) anyParty(n *xmltree.Node) bool {
	var label *xmltree.Node
	for _, c := range n.Children {
		if c.Name == "AnyPartyText" && c.Space == "" {
			label = c
			break
		}
	}
	if label == nil {
		return false
	}
	var (
		p    **invoice.Party
		f    partyFields
		text string
	)
	switch r.attr(label, anyPartyAttr) {
	case payeeCode:
		p, f, text = &r.inv.Payee, payeeFields, payeeText
	case taxRepCode:
		p, f, text = &r.inv.SellerTaxRepresentative, taxRepFields, taxRepText
	default:
		return false
	}
	if *p != nil {
		return false
	}
	*p = new(invoice.Party)
	r.party(n, "AnyParty", *p, f)
	// The label is part of the extensions of the party, unless it is the
	// one Marshal writes.
	if ext := &(*p).Extensions; len(*ext) > 0 {
		for i, e := range *ext {
			if e.Path == "" && strings.HasPrefix(e.XML, "<AnyPartyText ") {
				if label.Text == text && len(label.Attrs) == 1 && len(label.Children) == 0 {
					*ext = slices.Delete(*ext, i, i+1)
				}
				break
			}
		}
	}
	return true
}

// details reads InvoiceDetails.
func (r *reader) details(n *xmltree.Node) {
	inv, t := r.inv, &r.inv.Totals
	var precedingNumber string
	var precedingDate invoice.Date
	r.fields(n, detailsMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "InvoiceTypeCode":
			r.typeCode = r.text(c)
		case "InvoiceTypeCodeUN":
			inv.TypeCode = r.text(c)
		case "InvoiceTypeText":
			r.typeText = r.text(c)
		case "OriginCode":
			switch r.text(c) {
			case "Original":
			case "Copy":
				inv.CopyIndicator = true
			case "Cancel":
				r.fi.Cancel = true
			default:
				return false
			}
		case "InvoicedObjectID":
			inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{
				TypeCode: "130", ReferenceTypeCode: r.attr(c, "SchemeID"), ID: r.text(c, "SchemeID"),
			})
		case "InvoiceNumber":
			inv.Number = r.text(c)
		case "InvoiceDate":
			inv.IssueDate = r.date(c)
		case "OriginalInvoiceNumber":
			precedingNumber = r.text(c)
		case "OriginalInvoiceDate":
			precedingDate = r.date(c)
		case "OriginalInvoiceReference":
			ref := invoice.DocumentReference{}
			h := r.hold(c, &ref.Extensions)
			r.children(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "InvoiceNumber":
					ref.ID = r.text(k)
				case "InvoiceDate":
					ref.IssueDate = r.date(k)
				default:
					return false
				}
				return true
			})
			r.release(h)
			inv.PrecedingInvoices = append(inv.PrecedingInvoices, ref)
		case "InvoicingPeriodStartDate":
			inv.InvoicingPeriod.Start = r.date(c)
		case "InvoicingPeriodEndDate":
			inv.InvoicingPeriod.End = r.date(c)
		case "SellerReferenceIdentifier":
			inv.SalesOrderReference = r.text(c)
		case "SellersBuyerIdentifier":
			if id := r.identifier(c); !slices.Contains(inv.Buyer.IDs, id) {
				inv.Buyer.IDs = append(inv.Buyer.IDs, id)
			}
		case "OrderIdentifier":
			inv.PurchaseOrderReference = r.text(c)
		case "AgreementIdentifier":
			inv.ContractReference = r.text(c)
		case "BuyerReferenceIdentifier":
			inv.BuyerReference = r.text(c)
		case "ProjectReferenceIdentifier":
			inv.ProjectReference = r.text(c)
		case "DefinitionDetails":
			r.definition(c)
		case "RowsTotalVatExcludedAmount":
			t.LineTotal = r.amount(c)
		case "DiscountsTotalVatExcludedAmount":
			t.AllowanceTotal = r.amount(c)
		case "ChargesTotalVatExcludedAmount":
			t.ChargeTotal = r.amount(c)
		case "InvoiceTotalVatExcludedAmount":
			t.TaxBasisTotal = r.amount(c)
		case "InvoiceTotalVatAmount":
			t.TaxTotal = r.amount(c)
		case "InvoiceTotalVatAccountingAmount":
			inv.TaxCurrency = r.attr(c, "AmountCurrencyIdentifier")
			t.TaxTotalInTaxCurrency = r.decimal(c, "AmountCurrencyIdentifier")
		case "InvoiceTotalVatIncludedAmount":
			t.GrandTotal = r.amount(c)
		case "InvoiceTotalRoundoffAmount":
			t.RoundingAmount = r.amount(c)
		case "InvoicePaidAmount":
			t.PaidAmount = r.amount(c)
		case "AccountDimensionText":
			inv.BuyerAccountingReference = r.text(c)
		case "VatPoint":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "VatPointDate":
					inv.TaxPointDate = r.date(k)
				case "VatPointDateCode":
					inv.TaxPointDateCode = r.text(k)
				default:
					return false
				}
				return true
			})
		case "VatSpecificationDetails":
			return r.vat(c)
		case "InvoiceFreeText":
			inv.Notes = append(inv.Notes, invoice.Note{Content: r.text(c)})
		case "PaymentTermsDetails":
			r.terms(c)
		case "DiscountDetails":
			inv.AllowancesCharges = append(inv.AllowancesCharges, r.charge(c, false))
		case "ChargeDetails":
			inv.AllowancesCharges = append(inv.AllowancesCharges, r.charge(c, true))
		case "TenderReference":
			inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{TypeCode: "50", ID: r.text(c)})
		default:
			return false
		}
		return true
	})
	if precedingNumber != "" || !precedingDate.IsZero() {
		inv.PrecedingInvoices = slices.Insert(inv.PrecedingInvoices, 0, invoice.DocumentReference{ID: precedingNumber, IssueDate: precedingDate})
	}
}

// definition reads a DefinitionDetails as an invoice note: the code of its
// header is the subject code (BT-21), its value the note (BT-22). The text
// of the header, which EN 16931 does not carry, is kept as an extension of
// the note.
func (r *reader) definition(n *xmltree.Node) {
	note := invoice.Note{}
	h := r.hold(n, &note.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "DefinitionHeaderText":
			note.SubjectCode = r.attr(c, "DefinitionCode")
			if c.Text != "" || len(c.Children) > 0 || len(c.Attrs) > 1 || note.SubjectCode == "" {
				return false
			}
		case "DefinitionValue":
			note.Content = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	r.inv.Notes = append(r.inv.Notes, note)
}

// vat reads a VatSpecificationDetails as a VAT breakdown (BG-23). It
// returns false, keeping it as an extension, when its amounts are in
// another currency than the invoice currency: the breakdown of EN 16931 is
// in the invoice currency.
func (r *reader) vat(n *xmltree.Node) bool {
	for _, c := range n.Children {
		if c.Name == "VatBaseAmount" || c.Name == "VatRateAmount" {
			if r.attr(c, "AmountCurrencyIdentifier") != r.currency {
				return false
			}
		}
	}
	v := invoice.VATBreakdown{}
	var texts []string
	h := r.hold(n, &v.Extensions)
	r.children(n, vatMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "VatBaseAmount":
			v.TaxableAmount = r.amount(c)
		case "VatRatePercent":
			v.Rate = r.decimal(c)
		case "VatCode":
			v.CategoryCode = r.text(c)
		case "VatRateAmount":
			v.TaxAmount = r.amount(c)
		case "VatFreeText":
			texts = append(texts, r.text(c))
		case "VatExemptionReasonCode":
			v.ExemptionReasonCode = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	v.ExemptionReason = strings.Join(texts, "\n")
	r.inv.VATBreakdown = append(r.inv.VATBreakdown, v)
	return true
}

// terms reads a PaymentTermsDetails: the payment terms (BT-20) and the
// due date (BT-9).
func (r *reader) terms(n *xmltree.Node) {
	pt := invoice.PaymentTerms{}
	var texts []string
	h := r.hold(n, &pt.Extensions)
	r.children(n, termsMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "PaymentTermsFreeText":
			texts = append(texts, r.text(c))
		case "InvoiceDueDate":
			pt.DueDate = r.date(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	pt.Description = strings.Join(texts, "\n")
	r.inv.PaymentTerms = append(r.inv.PaymentTerms, pt)
}

// charge reads a document level allowance (DiscountDetails, BG-20) or
// charge (ChargeDetails, BG-21), or a line charge (RowChargeDetails,
// BG-28).
func (r *reader) charge(n *xmltree.Node, charge bool) invoice.AllowanceCharge {
	ac := invoice.AllowanceCharge{Charge: charge}
	h := r.hold(n, &ac.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "FreeText", "ReasonText":
			ac.Reason = r.text(c)
		case "ReasonCode":
			ac.ReasonCode = r.text(c)
		case "Percent":
			ac.Percentage = r.decimal(c)
		case "Amount":
			ac.Amount = r.amount(c)
		case "BaseAmount":
			ac.BaseAmount = r.amount(c)
		case "VatCategoryCode":
			ac.VATCategoryCode = r.text(c)
		case "VatRatePercent":
			ac.VATRate = r.decimal(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	return ac
}

// cardInfo reads PaymentCardInfo (BG-18).
func (r *reader) cardInfo(n *xmltree.Node) {
	pm := &invoice.PaymentMeans{}
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "PrimaryAccountNumber":
			pm.CardID = r.text(c)
		case "CardHolderName":
			pm.CardholderName = r.text(c)
		default:
			return false
		}
		return true
	})
	r.card = pm
}

// directDebit reads DirectDebitInfo (BG-19).
func (r *reader) directDebit(n *xmltree.Node) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "MandateReference":
			r.mandate = r.text(c)
		case "CreditorIdentifier":
			r.inv.CreditorReferenceID = r.text(c)
		case "DebitedAccountID":
			if r.attr(c, "IdentificationSchemeName") != "IBAN" {
				return false
			}
			r.debited = r.text(c, "IdentificationSchemeName")
		default:
			return false
		}
		return true
	})
}

// row reads an InvoiceRow as an invoice line (BG-25). It returns false,
// keeping the row as an extension of the invoice, for a row made of
// SubInvoiceRow elements, the summary rows that EN 16931 does not know.
func (r *reader) row(n *xmltree.Node) bool {
	sub := false
	for _, c := range n.Children {
		if c.Name != "SubInvoiceRow" || c.Space != "" {
			sub = false
			break
		}
		sub = true
	}
	if sub {
		return false
	}
	l := invoice.Line{}
	h := r.hold(n, &l.Extensions)
	var (
		discount   invoice.AllowanceCharge
		discounted bool
		texts      []string
		gross      invoice.Decimal
		net        bool
	)
	it := &l.Item
	r.children(n, rowMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "InvoicedObjectID":
			l.ObjectIdentifier = r.identifier(c)
		case "ArticleIdentifier":
			it.SellerID = r.text(c)
		case "ArticleGroupIdentifier":
			cl := invoice.Classification{ListID: r.attr(c, "SchemeID"), ListVersionID: r.attr(c, "SchemeVersion")}
			hc := r.hold(c, &cl.Extensions, "SchemeID", "SchemeVersion")
			cl.Code = r.text(c, "SchemeID", "SchemeVersion")
			r.release(hc)
			it.Classifications = append(it.Classifications, cl)
		case "ArticleName":
			it.Name = r.text(c)
		case "ArticleDescription":
			it.Description = r.text(c)
		case "BuyerArticleIdentifier":
			it.BuyerID = r.text(c)
		case "EanCode":
			it.GlobalID = r.identifier(c)
			if it.GlobalID.Scheme == "" {
				it.GlobalID.Scheme = schemeGTIN
			}
		case "RowDefinitionDetails":
			r.attribute(c, it)
		case "InvoicedQuantity":
			l.UnitCode = r.attr(c, "QuantityUnitCodeUN")
			l.Quantity = r.decimal(c, "QuantityUnitCodeUN")
		case "StartDate":
			l.Period.Start = r.date(c)
		case "EndDate":
			l.Period.End = r.date(c)
		case "UnitPriceAmount":
			l.PriceBaseQuantityUnit = r.attr(c, "QuantityUnitCodeUN")
			gross = r.amount(c, "QuantityUnitCodeUN")
			l.GrossPrice = gross
		case "UnitPriceDiscountAmount":
			l.PriceDiscount = r.amount(c)
		case "UnitPriceNetAmount":
			if l.PriceBaseQuantityUnit == "" {
				l.PriceBaseQuantityUnit = r.attr(c, "QuantityUnitCodeUN")
				l.NetPrice, net = r.amount(c, "QuantityUnitCodeUN"), true
				break
			}
			l.NetPrice, net = r.amount(c), true
		case "UnitPriceBaseQuantity":
			l.PriceBaseQuantity = r.decimal(c)
		case "RowOrderPositionIdentifier":
			l.OrderLineReference = r.text(c)
		case "RowPositionIdentifier":
			l.ID = r.text(c)
		case "RowDeliveryDetails":
			r.rowDelivery(c, it)
		case "RowAccountDimensionText":
			l.AccountingReference = r.text(c)
		case "RowFreeText":
			texts = append(texts, r.text(c))
		case "RowDiscountPercent":
			discount.Percentage, discounted = r.decimal(c), true
		case "RowDiscountAmount":
			discount.Amount, discounted = r.amount(c), true
		case "RowDiscountBaseAmount":
			discount.BaseAmount, discounted = r.amount(c), true
		case "RowDiscountTypeCode":
			discount.ReasonCode, discounted = r.text(c), true
		case "RowDiscountTypeText":
			discount.Reason, discounted = r.text(c), true
		case "RowProgressiveDiscountDetails":
			l.AllowancesCharges = append(l.AllowancesCharges, r.rowDiscount(c))
		case "RowChargeDetails":
			l.AllowancesCharges = append(l.AllowancesCharges, r.charge(c, true))
		case "RowVatRatePercent":
			l.VATRate = r.decimal(c)
		case "RowVatCode":
			l.VATCategoryCode = r.text(c)
		case "RowVatExcludedAmount":
			l.NetAmount = r.amount(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	if discounted {
		l.AllowancesCharges = slices.Insert(l.AllowancesCharges, 0, discount)
	}
	l.Note = strings.Join(texts, "\n")
	// The net price (BT-146) that the row does not give is the price less
	// the discount on the price.
	if !net && gross.IsSet() {
		l.NetPrice = gross
		if l.PriceDiscount.IsSet() {
			l.NetPrice = gross.Sub(l.PriceDiscount)
		}
	}
	// A price per the unit of the invoiced quantity, without base quantity,
	// is what EN 16931 means when BT-149 and BT-150 are absent: BT-150 is
	// left empty, as UBL cannot carry it without BT-149, and Marshal writes
	// the unit back on the price.
	if !l.PriceBaseQuantity.IsSet() && l.PriceBaseQuantityUnit == l.UnitCode {
		l.PriceBaseQuantityUnit = ""
	}
	r.inv.Lines = append(r.inv.Lines, l)
	return true
}

// schemeGTIN is the ISO 6523 scheme of a GTIN, the identifier an EanCode
// without SchemeID holds.
const schemeGTIN = "0160"

// attribute reads a RowDefinitionDetails as an item attribute (BG-32).
func (r *reader) attribute(n *xmltree.Node, it *invoice.Item) {
	a := invoice.ItemAttribute{}
	h := r.hold(n, &a.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "RowDefinitionHeaderText":
			a.TypeCode = r.attr(c, "DefinitionCode")
			a.Name = r.text(c, "DefinitionCode")
		case "RowDefinitionValue":
			a.Value = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	it.Attributes = append(it.Attributes, a)
}

// rowDelivery reads RowDeliveryDetails: the country of origin of the item
// (RowCustomsInfo/CNOriginCountryCode, BT-159).
func (r *reader) rowDelivery(n *xmltree.Node, it *invoice.Item) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		if c.Name != "RowCustomsInfo" {
			return false
		}
		r.fields(c, nil, func(k *xmltree.Node) bool {
			if k.Name != "CNOriginCountryCode" {
				return false
			}
			it.OriginCountry = r.text(k)
			return true
		})
		return true
	})
}

// rowDiscount reads a RowProgressiveDiscountDetails as a line allowance
// (BG-27).
func (r *reader) rowDiscount(n *xmltree.Node) invoice.AllowanceCharge {
	ac := invoice.AllowanceCharge{}
	h := r.hold(n, &ac.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "RowDiscountPercent":
			ac.Percentage = r.decimal(c)
		case "RowDiscountAmount":
			ac.Amount = r.amount(c)
		case "RowDiscountBaseAmount":
			ac.BaseAmount = r.amount(c)
		case "RowDiscountTypeCode":
			ac.ReasonCode = r.text(c)
		case "RowDiscountTypeText":
			ac.Reason = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	return ac
}

// epiDetails reads EpiDetails, the payment instruction: the remittance
// information (BT-83), the amount due (BT-115) and the means of payment
// (BT-81, BT-82), the rest until finish compares it with the values
// Marshal derives.
func (r *reader) epiDetails(n *xmltree.Node) {
	inv, e := r.inv, &r.epi
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "EpiIdentificationDetails":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "EpiDate":
					e.date = r.date(k)
				case "EpiReference":
					e.reference = r.text(k)
				default:
					return false
				}
				return true
			})
		case "EpiPartyDetails":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "EpiBfiPartyDetails":
					r.fields(k, nil, func(b *xmltree.Node) bool {
						switch b.Name {
						case "EpiBfiIdentifier":
							e.bic = r.text(b, bicAttr(r.attr(b, "IdentificationSchemeName"))...)
						case "EpiBfiName":
							r.fi.Epi.BankName = r.text(b)
						default:
							return false
						}
						return true
					})
				case "EpiBeneficiaryPartyDetails":
					r.fields(k, nil, func(b *xmltree.Node) bool {
						switch b.Name {
						case "EpiNameAddressDetails":
							e.name = r.text(b)
						case "EpiBei":
							e.bei = r.text(b)
						case "EpiAccountID":
							e.scheme = r.attr(b, "IdentificationSchemeName")
							e.account = r.text(b, "IdentificationSchemeName")
						default:
							return false
						}
						return true
					})
				default:
					return false
				}
				return true
			})
		case "EpiPaymentInstructionDetails":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "EpiPaymentInstructionId":
					r.fi.Epi.InstructionID = r.text(k)
				case "EpiRemittanceInfoIdentifier":
					ref := k.Text
					var known []string
					if r.attr(k, "IdentificationSchemeName") == remittanceScheme(strings.TrimSpace(ref)) {
						known = schemeAttr
					}
					inv.RemittanceInformation = r.text(k, known...)
				case "EpiInstructedAmount":
					inv.Totals.DuePayable = r.amount(k)
				case "EpiCharge":
					if t := strings.TrimSpace(k.Text); t != "" && t != r.attr(k, "ChargeOption") {
						return false
					}
					e.charge = r.attr(k, "ChargeOption")
					r.text(k, "ChargeOption")
				case "EpiDateOptionDate":
					e.due = r.date(k)
				case "EpiPaymentMeansCode":
					r.meansCode = r.text(k)
				case "EpiPaymentMeansText":
					r.meansText = r.text(k)
				default:
					return false
				}
				return true
			})
		default:
			return false
		}
		return true
	})
}

// remittanceScheme returns the type of a reference (attribute
// IdentificationSchemeName of EpiRemittanceInfoIdentifier): ISO for an
// international reference (RF…), SPY for the reference of Finance Finland.
func remittanceScheme(ref string) string {
	if strings.HasPrefix(ref, "RF") {
		return "ISO"
	}
	return "SPY"
}

// typeTexts gives the texts of InvoiceTypeText that the Finvoice 3.0
// implementation guidelines give for the type codes INV01 to INV09 (10.5,
// Invoice Type Codes and Texts).
var typeTexts = map[string]string{
	"INV01": "INVOICE", "INV02": "CREDIT NOTE", "INV03": "INTEREST NOTE", "INV04": "INTERNAL INVOICE",
	"INV05": "COLLECT NOTE", "INV06": "PRO FORMA INVOICE", "INV07": "SELFBILLING", "INV08": "REMINDER INVOICE",
	"INV09": "DIRECT PAYMENT",
}

// typeCodeOf returns the Finvoice type code that Marshal derives from the
// invoice type code (BT-3): INV02 for a credit note, INV01 otherwise.
func typeCodeOf(code string) string {
	if invoice.IsCreditNoteType(code) {
		return "INV02"
	}
	return "INV01"
}

// finish completes the invoice once the document is read.
func (r *reader) finish() {
	inv, fi := r.inv, r.fi
	// The invoice type code (BT-3) that the document does not give is the
	// one of its Finvoice type code: a credit note for INV02, an invoice
	// otherwise.
	if inv.TypeCode == "" {
		inv.TypeCode = invoice.TypeCommercialInvoice
		if r.typeCode == "INV02" {
			inv.TypeCode = invoice.TypeCreditNote
		}
	}
	if r.typeCode != typeCodeOf(inv.TypeCode) {
		fi.InvoiceTypeCode = r.typeCode
	}
	if r.typeText != typeTexts[r.typeCode] {
		fi.InvoiceTypeText = r.typeText
	}
	if m := fi.Message; m != nil && r.messageID != inv.Number {
		m.ID = r.messageID
	}
	// The means of payment: the accounts of the seller, with the means of
	// the payment instruction, the card and the debited account.
	means := r.means
	if len(means) == 0 && (r.meansCode != "" || r.meansText != "" || r.card != nil || r.debited != "") {
		means = []invoice.PaymentMeans{{}}
	}
	// The code of the means of payment (BT-81) goes to every account; its
	// text (BT-82), which UBL admits once (UBL-SR-46), to the first one.
	for i := range means {
		means[i].TypeCode = r.meansCode
	}
	if len(means) > 0 {
		means[0].Information = r.meansText
		if r.card != nil {
			means[0].CardID, means[0].CardholderName = r.card.CardID, r.card.CardholderName
		}
		means[0].PayerIBAN = r.debited
	}
	inv.PaymentMeans = means
	if r.mandate != "" {
		if len(inv.PaymentTerms) == 0 {
			inv.PaymentTerms = []invoice.PaymentTerms{{}}
		}
		inv.PaymentTerms[0].DirectDebitMandateID = r.mandate
	}
	// The links of the invoice, with their names.
	for i, u := range r.urls {
		d := invoice.AdditionalDocument{URI: u}
		if i < len(r.urlNames) {
			d.Description = r.urlNames[i]
		}
		inv.AdditionalDocuments = append(inv.AdditionalDocuments, d)
	}
	for i := len(r.urls); i < len(r.urlNames); i++ {
		r.buf = appendLeaf(r.buf[:0], "InvoiceUrlNameText", r.urlNames[i])
		inv.Extensions = append(inv.Extensions, invoice.Extension{XML: string(r.buf)})
	}
	r.finishEpi()
	// The identifiers of the lines that the rows do not give.
	for i := range inv.Lines {
		if l := &inv.Lines[i]; l.ID == "" {
			l.ID = strconv.Itoa(i + 1)
		}
	}
	r.totals()
	if isZero(fi) {
		inv.Finland = nil
	}
}

// appendLeaf appends the element name with the text s.
func appendLeaf(b []byte, name, s string) []byte {
	b = append(b, '<')
	b = append(b, name...)
	b = append(b, '>')
	b = xmlenc.AppendEscaped(b, s, false)
	b = append(b, '<', '/')
	b = append(b, name...)
	return append(b, '>')
}

// finishEpi keeps in the national block the data of the payment
// instruction that Marshal does not derive.
func (r *reader) finishEpi() {
	inv, e, fe := r.inv, &r.epi, &r.fi.Epi
	if e.date != inv.IssueDate {
		fe.Date = e.date
	}
	if e.reference != epiReference(inv.Number) {
		fe.Reference = e.reference
	}
	var first invoice.PaymentMeans
	if len(inv.PaymentMeans) > 0 {
		first = inv.PaymentMeans[0]
	}
	if e.bic != first.PayeeBIC {
		fe.BIC = e.bic
	}
	if e.name != inv.Seller.Name {
		fe.Beneficiary = e.name
	}
	if e.bei != inv.Seller.LegalRegistration.ID {
		fe.BEI = e.bei
	}
	account, scheme := first.PayeeIBAN, "IBAN"
	if account == "" {
		account, scheme = first.PayeeProprietaryID, "BBAN"
	}
	if e.account != account || e.scheme != scheme {
		fe.AccountID, fe.AccountScheme = e.account, e.scheme
	}
	if e.charge != "SHA" {
		fe.ChargeOption = e.charge
	}
	if e.due != epiDueDate(inv) {
		fe.DueDate = e.due
	}
}

// epiDueDate returns the date of payment of the payment instruction
// (EpiDateOptionDate, mandatory) that Marshal derives: the first payment due
// date (BT-9), else the issue date (BT-2).
func epiDueDate(inv *invoice.Invoice) invoice.Date {
	return orDate(dueDate(inv), inv.IssueDate)
}

// dueDate returns the first payment due date (BT-9) of inv.
func dueDate(inv *invoice.Invoice) invoice.Date {
	for i := range inv.PaymentTerms {
		if d := inv.PaymentTerms[i].DueDate; !d.IsZero() {
			return d
		}
	}
	return invoice.Date{}
}

// totals derives the totals that the document does not give: the sum of
// the line net amounts (BT-106), of the allowances and charges (BT-107,
// BT-108), the total without VAT (BT-109) and the total VAT (BT-110).
func (r *reader) totals() {
	inv, t := r.inv, &r.inv.Totals
	zero := invoice.NewDecimal(0, 2)
	if !t.LineTotal.IsSet() {
		t.LineTotal = zero
		for i := range inv.Lines {
			t.LineTotal = invoice.Sum(t.LineTotal, inv.Lines[i].NetAmount)
		}
	}
	var allowances, charges []invoice.Decimal
	for i := range inv.AllowancesCharges {
		if ac := &inv.AllowancesCharges[i]; ac.Charge {
			charges = append(charges, ac.Amount)
		} else {
			allowances = append(allowances, ac.Amount)
		}
	}
	if !t.AllowanceTotal.IsSet() && len(allowances) > 0 {
		t.AllowanceTotal = invoice.Sum(append(allowances, zero)...)
	}
	if !t.ChargeTotal.IsSet() && len(charges) > 0 {
		t.ChargeTotal = invoice.Sum(append(charges, zero)...)
	}
	if !t.TaxBasisTotal.IsSet() {
		t.TaxBasisTotal = t.LineTotal
		if t.AllowanceTotal.IsSet() {
			t.TaxBasisTotal = t.TaxBasisTotal.Sub(t.AllowanceTotal)
		}
		if t.ChargeTotal.IsSet() {
			t.TaxBasisTotal = t.TaxBasisTotal.Add(t.ChargeTotal)
		}
	}
	if !t.TaxTotal.IsSet() {
		t.TaxTotal = zero
		for i := range inv.VATBreakdown {
			t.TaxTotal = invoice.Sum(t.TaxTotal, inv.VATBreakdown[i].TaxAmount)
		}
	}
}

// isZero reports whether the value v points to is the zero value.
func isZero[T any](v *T) bool { return reflect.ValueOf(v).Elem().IsZero() }
