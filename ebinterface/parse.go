package ebinterface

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

// Namespaces of the ebInterface versions: the namespace of the root element
// Invoice and of its children.
const (
	Namespace43 = "http://www.ebinterface.at/schema/4p3/"
	Namespace50 = "http://www.ebinterface.at/schema/5p0/"
	Namespace60 = "http://www.ebinterface.at/schema/6p0/"
	Namespace61 = "http://www.ebinterface.at/schema/6p1/"
	// NamespaceDS is the namespace of the XML signature (dsig:Signature of
	// version 4.3).
	NamespaceDS = "http://www.w3.org/2000/09/xmldsig#"
)

// namespacePrefix starts the namespaces of all the ebInterface versions.
const namespacePrefix = "http://www.ebinterface.at/schema/"

// versions gives the version of each ebInterface namespace.
var versions = map[string]string{Namespace43: "4.3", Namespace50: "5.0", Namespace60: "6.0", Namespace61: "6.1"}

// ErrNotEbInterface is returned (wrapped) by Parse when the document is
// well-formed XML but not an ebInterface 4.3, 5.0, 6.0 or 6.1 invoice, for
// example a UBL invoice or an ebInterface 7.0 document.
var ErrNotEbInterface = errors.New("ebinterface: not an ebInterface 4.3, 5.0, 6.0 or 6.1 invoice")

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
		return "ebinterface: unreadable value at " + e.Issues[0].String()
	}
	return "ebinterface: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// Version returns the ebInterface version of the document whose root
// element is root: "4.3", "5.0", "6.0" or "6.1", or "" when root is not the
// element Invoice in the namespace of one of these versions.
func Version(root *xmltree.Node) string {
	if root == nil || root.Name != "Invoice" {
		return ""
	}
	return versions[root.Space]
}

// IsEbInterface reports whether root is the root element of an ebInterface
// 4.3, 5.0, 6.0 or 6.1 invoice.
func IsEbInterface(root *xmltree.Node) bool { return Version(root) != "" }

// Parse reads an ebInterface invoice.
//
// It fails, with a nil invoice, only when data is not well-formed XML or its
// root is not Invoice in the namespace of version 4.3, 5.0, 6.0 or 6.1 (the
// error then wraps ErrNotEbInterface). When some values cannot be read,
// Parse returns the invoice with the corresponding fields empty and an
// *IssuesError listing them.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as the
// documentation of the package describes it, and the rest to the national
// blocks of the model (see invoice.Austria). The invoice has the EN 16931
// profile (invoice.ProfileEN16931). The total with VAT (BT-112), the paid
// amount (BT-113), the rounding amount (BT-114) and the amount due (BT-115)
// are read as ebInterface gives them; the other totals of EN 16931, which it
// does not give, are derived from the lines, the allowances and charges and
// the VAT breakdown.
//
// Nothing is dropped, except the XML signature of version 4.3 and the
// values that Marshal derives (the taxable amount of the tax of a line or of
// an allowance or charge when it is its amount): the elements and attributes
// that the model does not carry, the elements of other namespaces and the
// content of the Extension elements are kept as extensions (see
// invoice.Extension), in the Extensions field of the value that encloses
// them (the invoice, a party, a line…), with paths made of the local names
// of the elements ("Delivery/Description"). Invoice.Unmodeled lists them.
func Parse(data []byte) (*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("ebinterface: %w", err)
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

// ParseTree reads an ebInterface invoice from an already parsed tree (see
// Parse). If root is not an ebInterface invoice, it returns no invoice and a
// single issue that says why.
func ParseTree(root *xmltree.Node) (*invoice.Invoice, []Issue) {
	if err := checkRoot(root); err != nil {
		is := Issue{Message: err.Error()}
		if root != nil {
			is.Path, is.Line = root.Path(), root.Line
		}
		return nil, []Issue{is}
	}
	inv := &invoice.Invoice{Profile: invoice.ProfileEN16931, Austria: new(invoice.Austria)}
	r := &reader{ns: root.Space, version: versions[root.Space], inv: inv, at: inv.Austria}
	h := r.hold(root, &inv.Extensions, rootAttrs...)
	r.rootAttrs(root)
	r.children(root, invoiceMulti, r.document)
	r.release(h)
	r.finish()
	return inv, r.issues
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotEbInterface
	case Version(root) != "":
		return nil
	case strings.HasPrefix(root.Space, namespacePrefix):
		return fmt.Errorf("%w: root element <%s> in namespace %q", ErrNotEbInterface, root.Name, root.Space)
	}
	return fmt.Errorf("%w: root element is <%s>", ErrNotEbInterface, root.Name)
}

// reader maps an ebInterface tree to the model.
//
// Every element and attribute of the document is either read into a field of
// the model or kept as an extension: each container function handles the
// children it knows and passes the others to unread. Extensions go to the
// value being read whose Extensions field is ext, with a path relative to the
// element of that value (path holds the names of the elements).
type reader struct {
	ns      string // namespace of the root element
	version string
	issues  []Issue

	ext  *[]invoice.Extension
	path []string

	inv *invoice.Invoice
	at  *invoice.Austria

	accounting invoice.Decimal // sum of the AccountingCurrencyAmount of the VAT breakdown
	accCode    string          // their currency
	exemption  string          // reason of the first tax exemption of a line (4.3)

	buf []byte
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// format reports whether c is an element of the format: in the namespace of
// the root.
func (r *reader) format(c *xmltree.Node) bool { return c.Space == r.ns }

// dataAttr reports whether a is an attribute of the format: unqualified, or
// qualified with the namespace of the root, as version 4.3 writes them.
func (r *reader) dataAttr(a xmltree.Attr) bool { return a.Prefix == "" || a.Space == r.ns }

// attr returns the trimmed value of the attribute name of n.
func (r *reader) attr(n *xmltree.Node, name string) string {
	for _, a := range n.Attrs {
		if a.Name == name && r.dataAttr(a) {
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
	r.buf = r.appendElement(r.buf[:0], n)
	*r.ext = append(*r.ext, invoice.Extension{Path: strings.Join(r.path, "/"), XML: string(r.buf)})
}

// unreadIn keeps n, a child of the child sub of the current container, as
// an extension.
func (r *reader) unreadIn(sub string, n *xmltree.Node) {
	r.path = append(r.path, sub)
	r.unread(n)
	r.leave()
}

// keepAttrs keeps the attributes of n but the known ones, whose location is
// path (see attrPath). Attributes in another namespace (xsi:schemaLocation…)
// are not part of the data.
func (r *reader) keepAttrs(n *xmltree.Node, path string, known []string) {
	for _, a := range n.Attrs {
		if !r.dataAttr(a) || slices.Contains(known, a.Name) {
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

// qname returns the name of n, with its prefix when it is an element of
// another namespace than the ones of ebInterface.
func qname(n *xmltree.Node) string {
	if n.Prefix != "" && !versionSpace(n.Space) {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// versionSpace reports whether ns is the namespace of an ebInterface
// version.
func versionSpace(ns string) bool { _, ok := versions[ns]; return ok }

// appendElement appends n serialized as XML: the elements of the ebInterface
// namespaces are written with their name alone, the other elements keep
// their prefix and get a namespace declaration. The attributes of other
// namespaces (xsi:…) are not kept, the qualified attributes of version 4.3
// are written without prefix.
func (r *reader) appendElement(b []byte, n *xmltree.Node) []byte {
	name, decl := qname(n), ""
	if n.Space != "" && !versionSpace(n.Space) {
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
		prefix := a.Prefix
		switch {
		case prefix == "xml":
		case prefix != "" && a.Space == r.ns:
			prefix = ""
		case prefix != "":
			continue
		}
		b = append(b, ' ')
		if prefix != "" {
			b = append(b, prefix...)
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
			b = r.appendElement(b, c)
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
	invoiceMulti    = names("RelatedDocument")
	partyMulti      = names("FurtherIdentification")
	addressMulti    = names("AddressIdentifier", "Phone", "Email", "AddressExtension", "AdditionalInformation")
	contactMulti    = names("Phone", "Email")
	detailsMulti    = names("ItemList", "BelowTheLineItem")
	itemListMulti   = names("ListLineItem")
	lineMulti       = names("Description", "ArticleNumber", "Classification", "AdditionalInformation")
	chargesMulti    = names("Reduction", "Surcharge", "ReductionListLineItem", "SurchargeListLineItem")
	taxMulti        = names("TaxItem", "OtherTax", "VATItem")
	transferMulti   = names("BeneficiaryAccount")
	conditionsMulti = names("Discount")
	extra43Multi    = names("SerialNumber", "ChargeNumber", "Classification")
)

// children reads the children of n, whose element is the current
// container or the element of the value held: f handles each element of the
// format the first time it appears, or each time when multi holds its name,
// and returns false for an element it does not take. The other elements are
// kept as extensions.
func (r *reader) children(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool) {
	seen := map[string]bool{}
	for _, c := range n.Children {
		if c.Space == NamespaceDS && c.Name == "Signature" && n.Parent == nil {
			continue
		}
		if !r.format(c) || seen[c.Name] && !multi[c.Name] || !f(c) {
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

// decimal reads an amount, a rate or a quantity (xs:decimal).
func (r *reader) decimal(n *xmltree.Node, known ...string) invoice.Decimal {
	return r.parseDecimal(n, r.text(n, known...))
}

func (r *reader) parseDecimal(n *xmltree.Node, s string) invoice.Decimal {
	if s == "" {
		return invoice.Decimal{}
	}
	d, err := invoice.ParseDecimal(s)
	if err != nil {
		r.issue(n, err.Error())
		return invoice.Decimal{}
	}
	return d
}

// date reads a date (xs:date, 2006-01-02).
func (r *reader) date(n *xmltree.Node) invoice.Date {
	return r.parseDate(n, r.text(n))
}

func (r *reader) parseDate(n *xmltree.Node, s string) invoice.Date {
	if s == "" {
		return invoice.Date{}
	}
	d, err := invoice.ParseISODate(s)
	if err != nil {
		r.issue(n, err.Error())
		return invoice.Date{}
	}
	return d
}

// boolean reads an xs:boolean.
func boolean(s string) bool { return s == "true" || s == "1" }

// period reads a PeriodType: FromDate and ToDate.
func (r *reader) period(n *xmltree.Node) invoice.Period {
	var p invoice.Period
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "FromDate":
			p.Start = r.date(c)
		case "ToDate":
			p.End = r.date(c)
		default:
			return false
		}
		return true
	})
	return p
}

// rootAttrs are the attributes of the root element that the model carries.
var rootAttrs = []string{"GeneratingSystem", "DocumentType", "InvoiceCurrency", "ManualProcessing", "DocumentTitle", "Language", "IsDuplicate"}

// rootAttrs reads the attributes of the root element.
func (r *reader) rootAttrs(root *xmltree.Node) {
	inv, at := r.inv, r.at
	at.GeneratingSystem = r.attr(root, "GeneratingSystem")
	dt := r.attr(root, "DocumentType")
	inv.TypeCode = typeCodes[dt]
	if dt != documentType(inv.TypeCode) {
		at.DocumentType = dt
	}
	inv.Currency = r.attr(root, "InvoiceCurrency")
	at.ManualProcessing = boolean(r.attr(root, "ManualProcessing"))
	at.DocumentTitle = r.attr(root, "DocumentTitle")
	if lang := r.attr(root, "Language"); len(lang) == 2 {
		inv.Language = strings.ToLower(lang)
	} else if l := languages[strings.ToLower(lang)]; l != "" {
		inv.Language = l
	} else {
		at.Language = lang
	}
	inv.CopyIndicator = boolean(r.attr(root, "IsDuplicate"))
}

// typeCodes gives the invoice type code (BT-3, UNTDID 1001) of each
// ebInterface document type.
var typeCodes = map[string]string{
	"Invoice":                   invoice.TypeCommercialInvoice,
	"FinalSettlement":           invoice.TypeCommercialInvoice,
	"CreditMemo":                invoice.TypeCreditNote,
	"SubsequentCredit":          invoice.TypeCreditNote,
	"SubsequentDebit":           "383",
	"InvoiceForAdvancePayment":  invoice.TypePrepaymentInvoice,
	"InvoiceForPartialDelivery": invoice.TypePartialInvoice,
	"SelfBilling":               invoice.TypeSelfBilledInvoice,
}

// documentType returns the ebInterface document type of an invoice type
// code: the one whose type code it is, CreditMemo for the other credit note
// codes, Invoice for the other codes.
func documentType(code string) string {
	switch code {
	case "383":
		return "SubsequentDebit"
	case invoice.TypePrepaymentInvoice:
		return "InvoiceForAdvancePayment"
	case invoice.TypePartialInvoice:
		return "InvoiceForPartialDelivery"
	case invoice.TypeSelfBilledInvoice:
		return "SelfBilling"
	}
	if invoice.IsCreditNoteType(code) {
		return "CreditMemo"
	}
	return "Invoice"
}

// languages gives the ISO 639-1 code of the ISO 639-2 codes of the
// languages of the European Union, which versions 4.3 and 5.0 use.
var languages = map[string]string{
	"bul": "bg", "ces": "cs", "cze": "cs", "dan": "da", "deu": "de", "ger": "de", "ell": "el", "gre": "el",
	"eng": "en", "spa": "es", "est": "et", "fin": "fi", "fra": "fr", "fre": "fr", "gle": "ga", "hrv": "hr",
	"hun": "hu", "ita": "it", "lit": "lt", "lav": "lv", "mlt": "mt", "nld": "nl", "dut": "nl", "pol": "pl",
	"por": "pt", "ron": "ro", "rum": "ro", "slk": "sk", "slo": "sk", "slv": "sl", "swe": "sv",
}

// document reads a child of the root element.
func (r *reader) document(c *xmltree.Node) bool {
	inv := r.inv
	switch c.Name {
	case "InvoiceNumber":
		inv.Number = r.text(c)
	case "InvoiceDate":
		inv.IssueDate = r.date(c)
	case "CancelledOriginalDocument":
		r.reference(c, true)
	case "RelatedDocument":
		r.reference(c, false)
	case "CurrencyExchangeInformation":
		r.exchange(c)
	case "Delivery":
		r.delivery(c)
	case "Biller":
		r.party(c, &inv.Seller, true)
	case "InvoiceRecipient":
		r.party(c, &inv.Buyer, false)
	case "Details":
		r.details(c)
	case "ReductionAndSurchargeDetails":
		r.fields(c, chargesMulti, func(k *xmltree.Node) bool {
			if k.Name != "Reduction" && k.Name != "Surcharge" {
				return false
			}
			inv.AllowancesCharges = append(inv.AllowancesCharges, r.charge(k))
			return true
		})
	case "Tax":
		r.tax(c)
	case "TotalGrossAmount":
		inv.Totals.GrandTotal = r.decimal(c)
	case "PrepaidAmount":
		inv.Totals.PaidAmount = r.decimal(c)
	case "RoundingAmount":
		inv.Totals.RoundingAmount = r.decimal(c)
	case "PayableAmount":
		inv.Totals.DuePayable = r.decimal(c)
	case "PaymentMethod":
		r.paymentMethod(c)
	case "PaymentConditions":
		r.paymentConditions(c)
	case "Comment":
		inv.Notes = append(inv.Notes, invoice.Note{Content: r.text(c)})
	default:
		return false
	}
	return true
}

// reference reads a CancelledOriginalDocument (cancelled) or a
// RelatedDocument as a preceding invoice reference (BG-3).
func (r *reader) reference(n *xmltree.Node, cancelled bool) {
	ref := invoice.DocumentReference{}
	a := &invoice.AustriaReference{Cancelled: cancelled}
	h := r.hold(n, &ref.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "InvoiceNumber":
			ref.ID = r.text(c)
		case "InvoiceDate":
			ref.IssueDate = r.date(c)
		case "DocumentType":
			dt := r.text(c)
			ref.TypeCode = typeCodes[dt]
			if dt != documentType(ref.TypeCode) {
				a.DocumentType = dt
			}
		case "Comment":
			a.Comment = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	if *a != (invoice.AustriaReference{}) {
		ref.Austria = a
	}
	r.inv.PrecedingInvoices = append(r.inv.PrecedingInvoices, ref)
}

// exchange reads the CurrencyExchangeInformation (version 6.0 and later):
// the VAT accounting currency (BT-6) and its exchange rate.
func (r *reader) exchange(n *xmltree.Node) {
	ce := &invoice.CurrencyExchange{}
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Currency":
			ce.TargetCurrency = r.text(c)
		case "ExchangeRate":
			ce.Rate = r.decimal(c)
		case "ExchangeRateDate":
			ce.Date = r.date(c)
		default:
			return false
		}
		return true
	})
	r.inv.TaxCurrency = ce.TargetCurrency
	r.inv.CurrencyExchange = ce
}

// delivery reads the Delivery of the invoice: the despatch advice (BT-16),
// the delivery date (BT-72) or period (BG-14) and the deliver-to party
// (BG-13), with its contact.
func (r *reader) delivery(n *xmltree.Node) {
	inv := r.inv
	p := new(invoice.Party)
	ap := new(invoice.AustriaParty)
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "DeliveryID":
			inv.DespatchAdviceReference = r.text(c)
		case "Date":
			inv.DeliveryDate = r.date(c)
		case "Period":
			inv.InvoicingPeriod = r.period(c)
		case "Address":
			h := r.hold(c, &p.Extensions)
			r.address(c, p, ap, false)
			r.release(h)
		case "Contact":
			r.contact(c, p, ap)
		default:
			return false
		}
		return true
	})
	if !isZero(ap) {
		p.Austria = ap
	}
	if !p.IsZero() {
		inv.ShipTo = p
	}
}

// noVATID is the VAT identification number of a party that has none.
const noVATID = "00000000"

// party reads the Biller (biller) or the InvoiceRecipient.
func (r *reader) party(n *xmltree.Node, p *invoice.Party, biller bool) {
	ap := new(invoice.AustriaParty)
	h := r.hold(n, &p.Extensions)
	r.children(n, partyMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "VATIdentificationNumber":
			if v := r.text(c); v != noVATID {
				p.VATID = v
			}
		case "FurtherIdentification":
			typ := r.attr(c, "IdentificationType")
			id := r.text(c, "IdentificationType")
			if typ == "FN" && p.LegalRegistration.IsZero() {
				p.LegalRegistration.ID = id
			} else {
				ap.FurtherIDs = append(ap.FurtherIDs, invoice.AustriaID{Type: typ, ID: id})
			}
		case "OrderReference":
			r.fields(c, nil, func(o *xmltree.Node) bool {
				switch o.Name {
				case "OrderID":
					if biller {
						r.inv.SalesOrderReference = r.text(o)
					} else {
						r.inv.BuyerReference = r.text(o)
					}
				case "ReferenceDate":
					ap.OrderDate = r.date(o)
				case "Description":
					ap.OrderDescription = r.text(o)
				default:
					return false
				}
				return true
			})
		case "Address":
			r.address(c, p, ap, true)
		case "Contact":
			r.contact(c, p, ap)
		case "InvoiceRecipientsBillerID":
			if !biller {
				return false
			}
			p.IDs = append(p.IDs, invoice.Identifier{ID: r.text(c)})
		case "BillersInvoiceRecipientID":
			if biller {
				return false
			}
			p.IDs = append(p.IDs, invoice.Identifier{ID: r.text(c)})
		case "AccountingArea":
			ap.AccountingArea = r.text(c)
		case "SubOrganizationID":
			ap.SubOrganizationID = r.text(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	if !isZero(ap) {
		p.Austria = ap
	}
}

// address reads an AddressType into p and ap: as a container (enter) or
// as the element of the value held.
func (r *reader) address(n *xmltree.Node, p *invoice.Party, ap *invoice.AustriaParty, enter bool) {
	var lines []string
	f := func(c *xmltree.Node) bool {
		switch c.Name {
		case "AddressIdentifier":
			typ := r.attr(c, "AddressIdentifierType")
			id := r.text(c, "AddressIdentifierType")
			if scheme := addressSchemes[typ]; scheme != "" {
				p.IDs = append(p.IDs, invoice.Identifier{ID: id, Scheme: scheme})
			} else {
				ap.AddressIDs = append(ap.AddressIDs, invoice.AustriaID{Type: typ, ID: id})
			}
		case "Salutation":
			ap.Salutation = r.text(c)
		case "Name":
			p.Name = r.text(c)
		case "TradingName":
			p.TradingName = r.text(c)
		case "Street":
			p.Address.Line1 = r.text(c)
		case "POBox":
			ap.POBox = r.text(c)
		case "Town":
			p.Address.City = r.text(c)
		case "ZIP":
			p.Address.PostCode = r.text(c)
		case "Country":
			p.Address.CountryCode = r.attr(c, "CountryCode")
			ap.CountryName = r.text(c, "CountryCode")
		case "Phone":
			if ap.Phone != "" {
				return false
			}
			ap.Phone = r.text(c)
		case "Email":
			if !p.ElectronicAddress.IsZero() {
				return false
			}
			p.ElectronicAddress = invoice.Identifier{ID: r.text(c), Scheme: invoice.SchemeEmail}
		case "Contact":
			// The contact person of version 4.3.
			if p.Contact != nil {
				return false
			}
			p.Contact = &invoice.Contact{PersonName: r.text(c)}
		case "AddressExtension", "AdditionalInformation":
			if len(lines) == 2 || r.attr(c, "Key") != "" {
				return false
			}
			lines = append(lines, r.text(c))
		default:
			return false
		}
		return true
	}
	if enter {
		r.fields(n, addressMulti, f)
	} else {
		r.children(n, addressMulti, f)
	}
	for i, l := range lines {
		*[]*string{&p.Address.Line2, &p.Address.Line3}[i] = l
	}
}

// addressSchemes gives the scheme of the party identifiers (ISO 6523 ICD) of
// the types of address identifier that have one.
var addressSchemes = map[string]string{"GLN": invoice.SchemeGLN, "DUNS": "0060"}

// contact reads the Contact of a party (version 5.0 and later).
func (r *reader) contact(n *xmltree.Node, p *invoice.Party, ap *invoice.AustriaParty) {
	c := p.Contact
	if c == nil {
		c = new(invoice.Contact)
	}
	r.fields(n, contactMulti, func(k *xmltree.Node) bool {
		switch k.Name {
		case "Salutation":
			ap.Salutation = r.text(k)
		case "Name":
			c.PersonName = r.text(k)
		case "Phone":
			if c.Phone != "" {
				return false
			}
			c.Phone = r.text(k)
		case "Email":
			if c.Email != "" {
				return false
			}
			c.Email = r.text(k)
		default:
			return false
		}
		return true
	})
	if *c != (invoice.Contact{}) {
		p.Contact = c
	}
}

// details reads the Details: the lines and the charges below the line.
func (r *reader) details(n *xmltree.Node) {
	r.fields(n, detailsMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "HeaderDescription":
			r.at.HeaderDescription = r.text(c)
		case "FooterDescription":
			r.at.FooterDescription = r.text(c)
		case "ItemList":
			r.fields(c, itemListMulti, func(k *xmltree.Node) bool {
				if k.Name != "ListLineItem" {
					return false
				}
				r.line(k)
				return true
			})
		case "BelowTheLineItem":
			r.belowTheLine(c)
		default:
			return false
		}
		return true
	})
}

// belowTheLine reads a BelowTheLineItem as a charge collected on behalf of
// a third party (BG-34).
func (r *reader) belowTheLine(n *xmltree.Node) {
	tc := invoice.ThirdPartyCharge{}
	h := r.hold(n, &tc.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Description":
			tc.Reason = r.text(c)
		case "LineItemAmount":
			tc.Amount = r.decimal(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	r.inv.ThirdPartyCharges = append(r.inv.ThirdPartyCharges, tc)
}

// line reads a ListLineItem.
func (r *reader) line(n *xmltree.Node) {
	l := invoice.Line{}
	it := &l.Item
	h := r.hold(n, &l.Extensions)
	descriptions := 0
	var taxable *xmltree.Node
	r.children(n, lineMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "PositionNumber":
			l.ID = r.text(c)
		case "Description":
			switch descriptions {
			case 0:
				it.Name = r.text(c)
			case 1:
				it.Description = r.text(c)
			default:
				return false
			}
			descriptions++
		case "ArticleNumber":
			return r.articleNumber(c, it)
		case "Quantity":
			l.UnitCode = r.attr(c, "Unit")
			l.Quantity = r.decimal(c, "Unit")
		case "UnitPrice":
			bq := r.attr(c, "BaseQuantity")
			l.NetPrice = r.decimal(c, "BaseQuantity")
			l.PriceBaseQuantity = r.parseDecimal(c, bq)
		case "ReductionAndSurchargeListLineItemDetails":
			r.fields(c, chargesMulti, func(k *xmltree.Node) bool {
				if k.Name != "ReductionListLineItem" && k.Name != "SurchargeListLineItem" {
					return false
				}
				l.AllowancesCharges = append(l.AllowancesCharges, r.charge(k))
				return true
			})
		case "Delivery":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "Date":
					l.DeliveryDate = r.date(k)
				case "Period":
					l.Period = r.period(k)
				default:
					return false
				}
				return true
			})
		case "InvoiceRecipientsOrderReference":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "OrderID":
					l.OrderReference = r.text(k)
				case "OrderPositionNumber":
					l.OrderLineReference = r.text(k)
				default:
					return false
				}
				return true
			})
		case "Classification":
			it.Classifications = append(it.Classifications, invoice.Classification{
				ListID: r.attr(c, "ClassificationSchema"),
				Code:   r.text(c, "ClassificationSchema"),
			})
		case "AdditionalInformation":
			if r.version == "4.3" {
				r.extra43(c, it)
			} else {
				it.Attributes = append(it.Attributes, invoice.ItemAttribute{Name: r.attr(c, "Key"), Value: r.text(c, "Key")})
			}
		case "TaxItem":
			taxable = r.taxItem(c, &l.VATCategoryCode, &l.VATRate)
		case "VATRate":
			// Version 4.3.
			l.VATRate = r.decimal(c)
			l.VATCategoryCode = categoryOfRate(l.VATRate)
		case "TaxExemption":
			// Version 4.3.
			l.VATCategoryCode, l.VATRate = invoice.VATExempt, invoice.NewDecimal(0, 2)
			if reason := r.text(c); r.exemption == "" {
				r.exemption = reason
			}
		case "LineItemAmount":
			l.NetAmount = r.decimal(c)
		default:
			return false
		}
		return true
	})
	r.derived(taxable, l.NetAmount)
	r.release(h)
	r.inv.Lines = append(r.inv.Lines, l)
}

// articleNumber reads an ArticleNumber into the identifiers of the item:
// the biller's article number (or a number without type) to BT-155, the
// recipient's to BT-156, the GTIN to BT-157. It returns false for another
// type or an identifier already set.
func (r *reader) articleNumber(n *xmltree.Node, it *invoice.Item) bool {
	var dst *string
	switch r.attr(n, "ArticleNumberType") {
	case "", "BillersArticleNumber":
		dst = &it.SellerID
	case "InvoiceRecipientsArticleNumber":
		dst = &it.BuyerID
	case "GTIN":
		if !it.GlobalID.IsZero() {
			return false
		}
		it.GlobalID = invoice.Identifier{ID: r.text(n, "ArticleNumberType"), Scheme: schemeGTIN}
		return true
	default:
		return false
	}
	if *dst != "" {
		return false
	}
	*dst = r.text(n, "ArticleNumberType")
	return true
}

// schemeGTIN is the scheme of a GTIN (ISO 6523 ICD 0160).
const schemeGTIN = "0160"

// extra43 reads the AdditionalInformation of a line of version 4.3: the
// classifications (BT-158) and the serial number, the charge number, the
// size, the number of boxes and the colour as item attributes (BG-32) named
// after their element.
func (r *reader) extra43(n *xmltree.Node, it *invoice.Item) {
	r.fields(n, extra43Multi, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Classification":
			it.Classifications = append(it.Classifications, invoice.Classification{
				ListID: r.attr(c, "ClassificationSchema"),
				Code:   r.text(c, "ClassificationSchema"),
			})
		case "SerialNumber", "ChargeNumber", "Size", "Boxes", "Color":
			it.Attributes = append(it.Attributes, invoice.ItemAttribute{Name: c.Name, Value: r.text(c)})
		default:
			return false
		}
		return true
	})
}

// categoryOfRate returns the VAT category of a VAT rate of version 4.3,
// which has no category: standard, or zero rated for the rate zero.
func categoryOfRate(rate invoice.Decimal) string {
	if rate.IsSet() && rate.IsZero() {
		return invoice.VATZeroRated
	}
	return invoice.VATStandard
}

// taxItem reads the TaxItem of a line or of an allowance or charge (version
// 5.0 and later): its category and its rate. It returns its TaxableAmount,
// which derived keeps when it is not the amount of the line or of the
// allowance or charge.
func (r *reader) taxItem(n *xmltree.Node, category *string, rate *invoice.Decimal) (taxable *xmltree.Node) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "TaxableAmount":
			taxable = c
		case "TaxPercent":
			*category = r.attr(c, "TaxCategoryCode")
			*rate = r.decimal(c, "TaxCategoryCode")
		default:
			return false
		}
		return true
	})
	return taxable
}

// derived keeps the TaxableAmount taxable, read by taxItem, as an extension
// when its value is not want.
func (r *reader) derived(taxable *xmltree.Node, want invoice.Decimal) {
	if taxable == nil {
		return
	}
	r.path = append(r.path, "TaxItem")
	if d := r.decimal(taxable); !d.IsSet() || !want.IsSet() || !d.Equal(want) {
		r.unread(taxable)
	}
	r.leave()
}

// charge reads a Reduction or a Surcharge, of the document or of a line.
func (r *reader) charge(n *xmltree.Node) invoice.AllowanceCharge {
	ac := invoice.AllowanceCharge{Charge: strings.HasPrefix(n.Name, "Surcharge")}
	h := r.hold(n, &ac.Extensions)
	var taxable *xmltree.Node
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "BaseAmount":
			ac.BaseAmount = r.decimal(c)
		case "Percentage":
			ac.Percentage = r.decimal(c)
		case "Amount":
			ac.Amount = r.decimal(c)
		case "Comment":
			ac.Reason = r.text(c)
		case "Classification":
			ac.ReasonCode = r.text(c)
		case "TaxItem":
			taxable = r.taxItem(c, &ac.VATCategoryCode, &ac.VATRate)
		case "VATRate":
			// Version 4.3.
			ac.VATRate = r.decimal(c)
			ac.VATCategoryCode = categoryOfRate(ac.VATRate)
		default:
			return false
		}
		return true
	})
	if !ac.Amount.IsSet() && ac.BaseAmount.IsSet() && ac.Percentage.IsSet() {
		// The amount is optional: it is then the percentage of the base.
		ac.Amount = ac.BaseAmount.Mul(ac.Percentage).Div(invoice.DecimalFromInt(100), 2)
	}
	r.derived(taxable, ac.Amount)
	r.release(h)
	return ac
}

// tax reads the Tax: the VAT breakdown (BG-23) and the other taxes.
func (r *reader) tax(n *xmltree.Node) {
	r.fields(n, taxMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "TaxItem":
			r.vat(c)
		case "VAT":
			// Version 4.3.
			r.fields(c, taxMulti, func(k *xmltree.Node) bool {
				if k.Name != "VATItem" {
					return false
				}
				r.vat(k)
				return true
			})
		case "OtherTax":
			r.otherTax(c)
		default:
			return false
		}
		return true
	})
}

// vat reads a TaxItem of the Tax, or a VATItem of version 4.3, as a VAT
// breakdown entry.
func (r *reader) vat(n *xmltree.Node) {
	v := invoice.VATBreakdown{}
	h := r.hold(n, &v.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "TaxableAmount", "TaxedAmount":
			v.TaxableAmount = r.decimal(c)
		case "TaxPercent":
			v.CategoryCode = r.attr(c, "TaxCategoryCode")
			v.Rate = r.decimal(c, "TaxCategoryCode")
		case "VATRate":
			v.Rate = r.decimal(c)
			v.CategoryCode = categoryOfRate(v.Rate)
		case "TaxExemption":
			v.CategoryCode, v.Rate = invoice.VATExempt, invoice.NewDecimal(0, 2)
			v.ExemptionReason = r.text(c)
		case "TaxAmount", "Amount":
			v.TaxAmount = r.decimal(c)
		case "AccountingCurrencyAmount":
			// The amounts in accounting currency make the VAT total in
			// that currency (BT-111) when it is not the currency of the
			// invoice.
			code := r.attr(c, "Currency")
			if code == r.inv.Currency {
				return false
			}
			r.accounting = invoice.Sum(r.accounting, r.decimal(c, "Currency"))
			if r.accCode == "" {
				r.accCode = code
			} else if code != r.accCode {
				r.issue(c, "currency "+strconv.Quote(code)+" differs from the one of the other amounts in accounting currency, "+strconv.Quote(r.accCode))
			}
		case "Comment":
			v.ExemptionReason = r.text(c)
		default:
			return false
		}
		return true
	})
	if !v.TaxAmount.IsSet() && v.TaxableAmount.IsSet() && v.Rate.IsSet() {
		// The tax amount is optional from version 6.0.
		v.TaxAmount = v.TaxableAmount.Mul(v.Rate).Div(invoice.DecimalFromInt(100), 2)
	}
	r.release(h)
	r.inv.VATBreakdown = append(r.inv.VATBreakdown, v)
}

// otherTax reads an OtherTax.
func (r *reader) otherTax(n *xmltree.Node) {
	t := invoice.AustriaTax{}
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "TaxableAmount":
			t.TaxableAmount = r.decimal(c)
		case "TaxPercent":
			t.CategoryCode = r.attr(c, "TaxCategoryCode")
			t.Rate = r.decimal(c, "TaxCategoryCode")
		case "TaxAmount", "Amount":
			t.Amount = r.decimal(c)
		case "Comment":
			t.Comment = r.text(c)
		default:
			return false
		}
		return true
	})
	r.at.OtherTaxes = append(r.at.OtherTaxes, t)
}

// paymentMethod reads the PaymentMethod: one payment means (BG-16) per
// account of a credit transfer, or the direct debit, the payment card or
// the other payment.
func (r *reader) paymentMethod(n *xmltree.Node) {
	inv := r.inv
	first := len(inv.PaymentMeans)
	var comment *xmltree.Node
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Comment":
			comment = c
		case "NoPayment":
			r.at.NoPayment = true
			r.text(c)
		case "DirectDebit":
			// Version 4.3.
			inv.PaymentMeans = append(inv.PaymentMeans, invoice.PaymentMeans{TypeCode: invoice.PaymentDirectDebit})
			r.text(c)
		case "OtherPayment":
			inv.PaymentMeans = append(inv.PaymentMeans, invoice.PaymentMeans{TypeCode: paymentOther})
			r.text(c)
		case "UniversalBankTransaction":
			r.transfer(c)
		case "SEPADirectDebit":
			r.directDebit(c)
		case "PaymentCard":
			pm := invoice.PaymentMeans{TypeCode: invoice.PaymentCard}
			h := r.hold(c, &pm.Extensions)
			r.children(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "PrimaryAccountNumber":
					pm.CardID = r.text(k)
				case "CardHolderName":
					pm.CardholderName = r.text(k)
				default:
					return false
				}
				return true
			})
			r.release(h)
			inv.PaymentMeans = append(inv.PaymentMeans, pm)
		default:
			return false
		}
		return true
	})
	if comment == nil {
		return
	}
	if len(inv.PaymentMeans) == first {
		r.unreadIn("PaymentMethod", comment)
		return
	}
	text := r.text(comment)
	for i := first; i < len(inv.PaymentMeans); i++ {
		inv.PaymentMeans[i].Information = text
	}
}

// paymentOther is the payment means type code of an OtherPayment (UNTDID
// 4461 ZZZ, mutually defined).
const paymentOther = "ZZZ"

// transfer reads a UniversalBankTransaction: one payment means per
// BeneficiaryAccount, a SEPA credit transfer (58) for an IBAN, a credit
// transfer (30) otherwise, and the payment reference (BT-83).
func (r *reader) transfer(n *xmltree.Node) {
	inv := r.inv
	accounts := 0
	r.fields(n, transferMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "BeneficiaryAccount":
			pm := invoice.PaymentMeans{}
			h := r.hold(c, &pm.Extensions)
			r.children(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "BIC":
					pm.PayeeBIC = r.text(k)
				case "BankAccountNr":
					pm.PayeeProprietaryID = r.text(k)
				case "IBAN":
					pm.PayeeIBAN = r.text(k)
				case "BankAccountOwner":
					pm.PayeeAccountName = r.text(k)
				default:
					return false
				}
				return true
			})
			r.release(h)
			pm.TypeCode = invoice.PaymentCreditTransfer
			if pm.PayeeIBAN != "" {
				pm.TypeCode = invoice.PaymentSEPACreditTransfer
			}
			inv.PaymentMeans = append(inv.PaymentMeans, pm)
			accounts++
		case "PaymentReference":
			r.at.PaymentReferenceCheckSum = r.attr(c, "CheckSum")
			inv.RemittanceInformation = r.text(c, "CheckSum")
		default:
			return false
		}
		return true
	}, "ConsolidatorPayable")
	r.at.ConsolidatorPayable = boolean(r.attr(n, "ConsolidatorPayable"))
	if accounts == 0 {
		inv.PaymentMeans = append(inv.PaymentMeans, invoice.PaymentMeans{TypeCode: invoice.PaymentCreditTransfer})
	}
}

// directDebit reads a SEPADirectDebit as a payment means (59).
func (r *reader) directDebit(n *xmltree.Node) {
	pm := invoice.PaymentMeans{TypeCode: invoice.PaymentSEPADirectDebit}
	h := r.hold(n, &pm.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Type":
			r.at.DirectDebitType = r.text(c)
		case "BIC":
			pm.PayerBIC = r.text(c)
		case "IBAN":
			pm.PayerIBAN = r.text(c)
		case "BankAccountOwner":
			pm.PayerAccountName = r.text(c)
		case "CreditorID":
			r.inv.CreditorReferenceID = r.text(c)
		case "MandateReference":
			r.terms().DirectDebitMandateID = r.text(c)
		case "DebitCollectionDate":
			r.at.DebitCollectionDate = r.date(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	r.inv.PaymentMeans = append(r.inv.PaymentMeans, pm)
}

// terms returns the payment terms of the invoice, added when it has none.
func (r *reader) terms() *invoice.PaymentTerms {
	if len(r.inv.PaymentTerms) == 0 {
		r.inv.PaymentTerms = append(r.inv.PaymentTerms, invoice.PaymentTerms{})
	}
	return &r.inv.PaymentTerms[0]
}

// paymentConditions reads the PaymentConditions: the due date (BT-9), the
// payment terms (BT-20) and the discounts.
func (r *reader) paymentConditions(n *xmltree.Node) {
	r.fields(n, conditionsMulti, func(c *xmltree.Node) bool {
		switch c.Name {
		case "DueDate":
			r.terms().DueDate = r.date(c)
		case "Discount":
			d := invoice.AustriaDiscount{}
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "PaymentDate":
					d.PaymentDate = r.date(k)
				case "BaseAmount":
					d.BaseAmount = r.decimal(k)
				case "Percentage":
					d.Percentage = r.decimal(k)
				case "Amount":
					d.Amount = r.decimal(k)
				case "Comment":
					d.Comment = r.text(k)
				default:
					return false
				}
				return true
			})
			r.at.Discounts = append(r.at.Discounts, d)
		case "MinimumPayment":
			r.at.MinimumPayment = r.decimal(c)
		case "Comment":
			r.terms().Description = r.text(c)
		default:
			return false
		}
		return true
	})
}

// finish derives the data that the invoice does not give.
func (r *reader) finish() {
	inv := r.inv
	if ce := inv.CurrencyExchange; ce != nil {
		ce.SourceCurrency = inv.Currency
	}
	if r.accounting.IsSet() {
		inv.Totals.TaxTotalInTaxCurrency = r.accounting
		if inv.TaxCurrency == "" {
			inv.TaxCurrency = r.accCode
		}
	}
	// A line that refers to the order of the invoice does not repeat it.
	for i := range inv.Lines {
		if l := &inv.Lines[i]; l.OrderReference != "" && l.OrderReference == inv.BuyerReference {
			l.OrderReference = ""
		}
	}
	// The exemption reason of the lines of version 4.3.
	for i := range inv.VATBreakdown {
		if v := &inv.VATBreakdown[i]; v.CategoryCode == invoice.VATExempt && v.ExemptionReason == "" {
			v.ExemptionReason = r.exemption
		}
	}
	// The totals that ebInterface does not give.
	t := &inv.Totals
	zero := invoice.NewDecimal(0, 2)
	t.LineTotal = zero
	for i := range inv.Lines {
		t.LineTotal = invoice.Sum(t.LineTotal, inv.Lines[i].NetAmount)
	}
	var allowances, charges []invoice.Decimal
	for i := range inv.AllowancesCharges {
		if ac := &inv.AllowancesCharges[i]; ac.Charge {
			charges = append(charges, ac.Amount)
		} else {
			allowances = append(allowances, ac.Amount)
		}
	}
	if len(allowances) > 0 {
		t.AllowanceTotal = invoice.Sum(append(allowances, zero)...)
	}
	if len(charges) > 0 {
		t.ChargeTotal = invoice.Sum(append(charges, zero)...)
	}
	t.TaxBasisTotal = t.LineTotal
	if t.AllowanceTotal.IsSet() {
		t.TaxBasisTotal = t.TaxBasisTotal.Sub(t.AllowanceTotal)
	}
	if t.ChargeTotal.IsSet() {
		t.TaxBasisTotal = t.TaxBasisTotal.Add(t.ChargeTotal)
	}
	t.TaxTotal = zero
	for i := range inv.VATBreakdown {
		t.TaxTotal = invoice.Sum(t.TaxTotal, inv.VATBreakdown[i].TaxAmount)
	}
	if isZero(r.at) {
		inv.Austria = nil
	}
}

// isZero reports whether the value v points to is the zero value.
func isZero[T any](v *T) bool { return reflect.ValueOf(v).Elem().IsZero() }
