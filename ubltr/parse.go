package ubltr

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ubl"
)

// Namespaces of UBL 2.1, which UBL-TR keeps.
const (
	nsInvoice = ubl.NamespaceInvoice
	nsCAC     = ubl.NamespaceCAC
	nsCBC     = ubl.NamespaceCBC
	nsEXT     = ubl.NamespaceEXT
)

// CustomizationID is the customization identifier (cbc:CustomizationID) of
// UBL-TR 1.2, that Marshal writes and that IsUBLTR looks for.
const CustomizationID = "TR1.2"

// SchemaVersion is the version of the UBL-TR package of the GİB whose
// schemas package validate compiles.
const SchemaVersion = "1.2.1"

const (
	ublVersion      = "2.1"
	profileBasic    = "TEMELFATURA"
	typeSale        = "SATIS"
	typeReturn      = "IADE"
	taxVAT          = "0015"
	nameVAT         = "KDV"
	schemeVKN       = "VKN"
	schemeTCKN      = "TCKN"
	schemeSignature = "VKN_TCKN"
	signatureURI    = "#Signature"
	schemeIncoterms = "INCOTERMS"
	countryTR       = "TR"
	nameTR          = "Türkiye"
)

// ErrNotUBLTR is returned (wrapped) by Parse when the document is
// well-formed XML but not a UBL-TR invoice: a UBL 2.1 Invoice whose
// customization identifier is TR1.2.
var ErrNotUBLTR = errors.New("ubltr: not a UBL-TR invoice (UBL 2.1 Invoice whose cbc:CustomizationID is TR1.2)")

// Issue is a value that could not be read: a malformed amount, date,
// indicator or attached file. The corresponding field of the invoice is left
// empty.
type Issue struct {
	Path    string // location of the element, as given by xmltree.Node.Path
	Line    int    // line of the element in the document, 1-based
	Message string
}

// String formats the issue as "line <Line>: <Path>: <Message>", or as its
// message alone for an issue of the whole document.
func (i Issue) String() string {
	if i.Path == "" {
		return i.Message
	}
	return "line " + strconv.Itoa(i.Line) + ": " + i.Path + ": " + i.Message
}

// IssuesError is the error returned by Parse, together with the invoice,
// when some values could not be read. Everything else was read: a caller
// that tolerates incomplete data can use the invoice and inspect Issues
// with errors.As.
type IssuesError struct {
	Issues []Issue
}

// Error gives the number of issues and the first one.
func (e *IssuesError) Error() string {
	if len(e.Issues) == 1 {
		if e.Issues[0].Path == "" {
			return "ubltr: " + e.Issues[0].Message
		}
		return "ubltr: unreadable value at " + e.Issues[0].String()
	}
	return "ubltr: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// IsUBLTR reports whether root is the root element of a UBL-TR invoice: an
// Invoice in the namespace of UBL 2.1 whose customization identifier
// (cbc:CustomizationID) starts with TR1.2. Package ubl reads such a document
// too, as a UBL invoice: callers that dispatch on the format check IsUBLTR
// first.
func IsUBLTR(root *xmltree.Node) bool {
	return root != nil && root.Name == "Invoice" && root.Space == nsInvoice &&
		strings.HasPrefix(customization(root), CustomizationID)
}

// customization returns the customization identifier of the UBL document
// root.
func customization(root *xmltree.Node) string {
	for _, c := range root.Children {
		if c.Name == "CustomizationID" && c.Space == nsCBC {
			return strings.TrimSpace(c.Text)
		}
	}
	return ""
}

// Version returns the customization identifier of the UBL-TR invoice whose
// root element is root (TR1.2), or "" when root is not a UBL-TR invoice.
func Version(root *xmltree.Node) string {
	if !IsUBLTR(root) {
		return ""
	}
	return customization(root)
}

// Profile returns the scenario of the UBL-TR invoice whose root element is
// root (cbc:ProfileID: TEMELFATURA, TICARIFATURA, EARSIVFATURA…), or ""
// when root is not a UBL-TR invoice or has none.
func Profile(root *xmltree.Node) string {
	if !IsUBLTR(root) {
		return ""
	}
	for _, c := range root.Children {
		if c.Name == "ProfileID" && c.Space == nsCBC {
			return strings.TrimSpace(c.Text)
		}
	}
	return ""
}

// Parse reads a UBL-TR invoice (e-Fatura or e-Arşiv).
//
// It fails, with a nil invoice, only when data is not well-formed XML or is
// not a UBL-TR invoice (the error then wraps ErrNotUBLTR). When some values
// cannot be read, Parse returns the invoice with the corresponding fields
// empty and an *IssuesError listing them.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as the
// documentation of the package describes it, and the rest to the national
// blocks of the model (see invoice.Turkey). The invoice has the EN 16931
// profile (invoice.ProfileEN16931). The totals of EN 16931 that UBL-TR does
// not give are derived: the sum of the net amounts of the lines (BT-106),
// the sums of the allowances and charges of the document (BT-107, BT-108)
// and the total VAT (BT-110), the sum of the VAT subtotals.
//
// Nothing is dropped, except the values that Marshal derives when they are
// the values it would write (the UBL version, the line count, the type of
// invoice and the signature when they follow from the EN 16931 fields, the
// totals of the taxes and of the lines, the empty UBL extension that
// receives the signature…): the elements and attributes that the model
// does not carry are kept as extensions (see invoice.Extension), in the
// Extensions field of the value that encloses them (the invoice, a party, a
// line…), with paths made of the names of the elements, prefixed with cac,
// cbc or ext ("cac:Delivery/cac:Shipment"). Invoice.Unmodeled lists them.
func Parse(data []byte) (*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("ubltr: %w", err)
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

// ParseTree reads a UBL-TR invoice from an already parsed tree (see Parse).
// If root is not a UBL-TR invoice, it returns a nil invoice and a single
// issue that says why.
func ParseTree(root *xmltree.Node) (*invoice.Invoice, []Issue) {
	if err := checkRoot(root); err != nil {
		is := Issue{Message: err.Error()}
		if root != nil {
			is.Path, is.Line = root.Path(), root.Line
		}
		return nil, []Issue{is}
	}
	inv := &invoice.Invoice{Profile: invoice.ProfileEN16931}
	r := &reader{inv: inv, tr: &invoice.Turkey{}}
	r.invoice(root)
	return inv, r.issues
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotUBLTR
	case IsUBLTR(root):
		return nil
	case root.Name == "Invoice" && root.Space == nsInvoice:
		return fmt.Errorf("%w: customization identifier %q", ErrNotUBLTR, customization(root))
	}
	return fmt.Errorf("%w: root element <%s> in namespace %q", ErrNotUBLTR, root.Name, root.Space)
}

// reader maps a UBL-TR invoice to the model.
//
// Every element and attribute of the document is either read into a field of
// the model or kept as an extension: each container function handles the
// children it knows and passes the others to unread. Extensions go to the
// value being read whose Extensions field is ext, with a path relative to the
// element of that value (path holds the names of the elements). The values
// that Marshal derives are checked once the invoice is read (see later).
type reader struct {
	issues []Issue
	buf    []byte

	ext  *[]invoice.Extension
	path []string

	inv *invoice.Invoice
	tr  *invoice.Turkey

	uuid       string
	signatures []invoice.TurkeySignature
	lineTypes  map[int]bool // lines whose rate comes from their own VAT subtotal

	taxAmount, withholdingAmount         invoice.Decimal
	lineExtension, allowances, charges   invoice.Decimal
	hasTaxAmount, hasWithholding, hasLEA bool

	pending []func()
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// attr returns the trimmed value of the unqualified attribute name of n.
func attr(n *xmltree.Node, name string) string {
	for _, a := range n.Attrs {
		if a.Name == name && a.Prefix == "" {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

// key returns the name of n with the prefix of its namespace in UBL (cac,
// cbc or ext), or "" when n is in another namespace.
func key(n *xmltree.Node) string {
	switch n.Space {
	case nsCBC:
		return "cbc:" + n.Name
	case nsCAC:
		return "cac:" + n.Name
	case nsEXT:
		return "ext:" + n.Name
	}
	return ""
}

// pathName returns the name of n in the paths of the extensions: its name
// with the prefix of its namespace in UBL, or with the prefix it has in the
// document for another namespace.
func pathName(n *xmltree.Node) string {
	if k := key(n); k != "" {
		return k
	}
	if n.Prefix != "" {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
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
	r.path = append(r.path, pathName(n))
}

func (r *reader) leave() { r.path = r.path[:len(r.path)-1] }

// unread keeps n, a child of the current container, as an extension.
func (r *reader) unread(n *xmltree.Node) {
	r.buf = appendElement(r.buf[:0], n)
	*r.ext = append(*r.ext, invoice.Extension{Path: strings.Join(r.path, "/"), XML: string(r.buf)})
}

// keepAttrs keeps the attributes of n but the known ones, whose location is
// path (see attrPath). Qualified attributes (xsi:schemaLocation…) are not
// part of the data.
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
	name := pathName(n)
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

// later runs f once the invoice is read, with the location and the
// receiver of the extensions of now: to check a value that Marshal derives
// against the values read after it.
func (r *reader) later(f func()) {
	path, ext := slices.Clone(r.path), r.ext
	r.pending = append(r.pending, func() {
		p, e := r.path, r.ext
		r.path, r.ext = path, ext
		f()
		r.path, r.ext = p, e
	})
}

// appendElement appends n serialized as XML: the elements in a namespace
// keep their prefix and get a namespace declaration. The qualified
// attributes (xsi:…) are not kept, except xml:lang and the like.
func appendElement(b []byte, n *xmltree.Node) []byte {
	name := n.Name
	if n.Prefix != "" {
		name = n.Prefix + ":" + n.Name
	}
	decl := ""
	switch {
	case n.Space != "" && n.Prefix != "":
		decl = "xmlns:" + n.Prefix + `="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
	case n.Space != "":
		decl = `xmlns="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
	case n.Parent != nil && n.Parent.Space != "" && n.Parent.Prefix == "":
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

// children reads the children of n, whose element is the current
// container or the element of the value held: f handles each element of
// UBL, given with its key (cbc:ID), the first time it appears, or each time
// when multi holds its key, and returns false for an element it does not
// take. The other elements are kept as extensions.
func (r *reader) children(n *xmltree.Node, multi map[string]bool, f func(k string, c *xmltree.Node) bool) {
	seen := map[string]bool{}
	for _, c := range n.Children {
		k := key(c)
		if k == "" || seen[k] && !multi[k] || !f(k, c) {
			r.unread(c)
			continue
		}
		seen[k] = true
	}
}

// fields reads the children of the container n with f (see children). The
// attributes of n but the known ones are kept as extensions.
func (r *reader) fields(n *xmltree.Node, multi map[string]bool, f func(k string, c *xmltree.Node) bool, known ...string) {
	r.enter(n, known)
	r.children(n, multi, f)
	r.leave()
}

// text returns the trimmed text of the leaf n and keeps its attributes but
// the known ones, and its child elements.
func (r *reader) text(n *xmltree.Node, known ...string) string {
	r.keepAttrs(n, r.attrPath(n), known)
	if len(n.Children) > 0 {
		r.path = append(r.path, pathName(n))
		for _, k := range n.Children {
			r.unread(k)
		}
		r.leave()
	}
	return strings.TrimSpace(n.Text)
}

// leaf reports whether n is a leaf without attributes, whose text alone
// is its value.
func leaf(n *xmltree.Node) bool { return noAttrs(n) && len(n.Children) == 0 }

// noAttrs reports whether n has no unqualified attribute.
func noAttrs(n *xmltree.Node, but ...string) bool {
	for _, a := range n.Attrs {
		if a.Prefix == "" && !slices.Contains(but, a.Name) {
			return false
		}
	}
	return true
}

// ident reads an identifier and its scheme (schemeID).
func (r *reader) ident(n *xmltree.Node) (id, scheme string) {
	return r.text(n, "schemeID"), attr(n, "schemeID")
}

// decimal reads a rate, a numeric or a quantity without unit (xs:decimal).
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

// amount reads an amount, whose currency (currencyID) is the invoice
// currency (BT-5) that Marshal writes; another currency is kept as an
// extension.
func (r *reader) amount(n *xmltree.Node) invoice.Decimal {
	if r.inv.Currency != "" && attr(n, "currencyID") == r.inv.Currency {
		return r.decimal(n, "currencyID")
	}
	return r.decimal(n)
}

// date reads a date (xs:date, 2006-01-02).
func (r *reader) date(n *xmltree.Node) invoice.Date {
	s := r.text(n)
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

// indicator reads an indicator (xs:boolean).
func (r *reader) indicator(n *xmltree.Node) bool {
	switch s := r.text(n); s {
	case "true", "1":
		return true
	case "false", "0", "":
		return false
	default:
		r.issue(n, "invalid indicator "+strconv.Quote(s)+": want true or false")
		return false
	}
}

// binary reads a file encoded in base64 (xs:base64Binary), ignoring white
// space.
func (r *reader) binary(n *xmltree.Node, known ...string) []byte {
	s := strings.Map(func(c rune) rune {
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			return -1
		}
		return c
	}, r.text(n, known...))
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		r.issue(n, "invalid base64: "+err.Error())
		return nil
	}
	return b
}

// sameText checks the leaf n, which holds the value want that Marshal
// derives: it is kept as an extension when it gives another value.
func (r *reader) sameText(n *xmltree.Node, want string) {
	if !leaf(n) || strings.TrimSpace(n.Text) != want {
		r.unread(n)
	}
}

// invoice reads the root element.
func (r *reader) invoice(n *xmltree.Node) {
	inv, tr := r.inv, r.tr
	r.ext = &inv.Extensions
	r.keepAttrs(n, "", nil)
	var lineCount *xmltree.Node
	var despatch, receipt, contract, delivery bool
	r.children(n, names("cbc:Note", "cac:BillingReference", "cac:DespatchDocumentReference", "cac:ReceiptDocumentReference",
		"cac:ContractDocumentReference", "cac:AdditionalDocumentReference", "cac:Signature", "cac:Delivery", "cac:PaymentMeans",
		"cac:AllowanceCharge", "cac:InvoiceLine"), func(k string, c *xmltree.Node) bool {
		switch k {
		case "ext:UBLExtensions":
			if !emptyExtensions(c) {
				r.unread(c)
			}
		case "cbc:UBLVersionID":
			r.sameText(c, ublVersion)
		case "cbc:CustomizationID":
			if s := r.text(c); s != CustomizationID {
				tr.CustomizationID = s
			}
		case "cbc:ProfileID":
			if s := r.text(c); s != profileBasic {
				tr.ProfileID = s
			}
		case "cbc:ID":
			inv.Number = r.text(c)
		case "cbc:CopyIndicator":
			inv.CopyIndicator = r.indicator(c)
		case "cbc:UUID":
			r.uuid = r.text(c)
		case "cbc:IssueDate":
			inv.IssueDate = r.date(c)
		case "cbc:IssueTime":
			tr.IssueTime = r.text(c)
		case "cbc:InvoiceTypeCode":
			if strings.TrimSpace(c.Text) == "" {
				return false
			}
			code := r.text(c)
			inv.TypeCode = typeCodeOf(code)
			if code != typeOf(inv.TypeCode) {
				tr.TypeCode = code
			}
		case "cbc:Note":
			inv.Notes = append(inv.Notes, invoice.Note{Content: r.text(c)})
		case "cbc:DocumentCurrencyCode":
			inv.Currency = r.text(c)
		case "cbc:TaxCurrencyCode":
			inv.TaxCurrency = r.text(c)
		case "cbc:PricingCurrencyCode":
			tr.PricingCurrency = r.text(c)
		case "cbc:PaymentCurrencyCode":
			tr.PaymentCurrency = r.text(c)
		case "cbc:PaymentAlternativeCurrencyCode":
			tr.PaymentAlternativeCurrency = r.text(c)
		case "cbc:AccountingCost":
			inv.BuyerAccountingReference = r.text(c)
		case "cbc:LineCountNumeric":
			lineCount = c
			r.later(func() { r.sameText(lineCount, strconv.Itoa(len(inv.Lines))) })
		case "cac:InvoicePeriod":
			r.period(c)
		case "cac:OrderReference":
			r.order(c)
		case "cac:BillingReference":
			r.billing(c)
		case "cac:DespatchDocumentReference":
			if despatch {
				return false
			}
			despatch = true
			r.reference(c, &inv.DespatchAdviceReference, &tr.DespatchDate, nil)
		case "cac:ReceiptDocumentReference":
			if receipt {
				return false
			}
			receipt = true
			r.reference(c, &inv.ReceivingAdviceReference, &tr.ReceiptDate, nil)
		case "cac:ContractDocumentReference":
			if contract {
				return false
			}
			contract = true
			r.reference(c, &inv.ContractReference, &tr.ContractDate, &tr.ContractScheme)
		case "cac:AdditionalDocumentReference":
			inv.AdditionalDocuments = append(inv.AdditionalDocuments, r.additionalDocument(c))
			// The issue date of the invoice, which Marshal writes when the
			// document has none.
			i := len(inv.AdditionalDocuments) - 1
			r.later(func() { r.dropIssueDate(&inv.AdditionalDocuments[i].IssueDate) })
		case "cac:Signature":
			r.signature(c)
		case "cac:AccountingSupplierParty":
			r.partyOf(c, &inv.Seller)
		case "cac:AccountingCustomerParty":
			r.partyOf(c, &inv.Buyer)
		case "cac:BuyerCustomerParty":
			tr.BuyerCustomer = new(invoice.Party)
			r.partyOf(c, tr.BuyerCustomer)
		case "cac:SellerSupplierParty":
			tr.SellerSupplier = new(invoice.Party)
			r.partyOf(c, tr.SellerSupplier)
		case "cac:TaxRepresentativeParty":
			inv.SellerTaxRepresentative = new(invoice.Party)
			r.party(c, inv.SellerTaxRepresentative, false)
		case "cac:Delivery":
			if delivery {
				return false
			}
			delivery = true
			r.delivery(c)
		case "cac:PaymentMeans":
			inv.PaymentMeans = append(inv.PaymentMeans, r.paymentMeans(c))
		case "cac:PaymentTerms":
			r.paymentTerms(c)
		case "cac:AllowanceCharge":
			inv.AllowancesCharges = append(inv.AllowancesCharges, r.allowanceCharge(c))
		case "cac:TaxExchangeRate":
			tr.TaxExchange = r.exchangeRate(c)
		case "cac:PricingExchangeRate":
			inv.CurrencyExchange = r.exchangeRate(c)
		case "cac:PaymentExchangeRate":
			tr.PaymentExchange = r.exchangeRate(c)
		case "cac:PaymentAlternativeExchangeRate":
			tr.PaymentAlternativeExchange = r.exchangeRate(c)
		case "cac:TaxTotal":
			r.taxTotal(c)
		case "cac:WithholdingTaxTotal":
			r.withholdingTotal(c)
		case "cac:LegalMonetaryTotal":
			r.monetaryTotal(c)
		case "cac:InvoiceLine":
			r.line(c)
		default:
			return false
		}
		return true
	})
	r.finish()
}

// emptyExtensions reports whether n, the UBL extensions of the invoice, is
// the empty extension that Marshal writes to receive the signature.
func emptyExtensions(n *xmltree.Node) bool {
	if !noAttrs(n) || len(n.Children) != 1 {
		return false
	}
	e := n.Children[0]
	if key(e) != "ext:UBLExtension" || !noAttrs(e) || len(e.Children) != 1 {
		return false
	}
	c := e.Children[0]
	return key(c) == "ext:ExtensionContent" && leaf(c) && strings.TrimSpace(c.Text) == ""
}

// returned reports whether the type of invoice (cbc:InvoiceTypeCode) is a
// return, which the type code 381 stands for.
func returned(code string) bool {
	switch code {
	case typeReturn, "TEVKIFATIADE", "YTBIADE", "YTBTEVKIFATIADE":
		return true
	}
	return false
}

// typeCodeOf returns the invoice type code (BT-3) of the type of invoice
// code: 381 for a return, 380 otherwise.
func typeCodeOf(code string) string {
	if returned(code) {
		return invoice.TypeCreditNote
	}
	return invoice.TypeCommercialInvoice
}

// typeOf returns the type of invoice that Marshal derives from the invoice
// type code (BT-3): IADE for a credit note, SATIS otherwise.
func typeOf(code string) string {
	if code == invoice.TypeCreditNote {
		return typeReturn
	}
	return typeSale
}

// period reads the invoicing period (cac:InvoicePeriod, BG-14) and its
// times.
func (r *reader) period(n *xmltree.Node) {
	p, tr := &r.inv.InvoicingPeriod, r.tr
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:StartDate":
			p.Start = r.date(c)
		case "cbc:StartTime":
			tr.PeriodStartTime = r.text(c)
		case "cbc:EndDate":
			p.End = r.date(c)
		case "cbc:EndTime":
			tr.PeriodEndTime = r.text(c)
		case "cbc:Description":
			p.Description = r.text(c)
		default:
			return false
		}
		return true
	})
}

// order reads the order reference (BT-13, BT-14 and the date of the order).
func (r *reader) order(n *xmltree.Node) {
	inv := r.inv
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ID":
			inv.PurchaseOrderReference = r.text(c)
		case "cbc:SalesOrderID":
			inv.SalesOrderReference = r.text(c)
		case "cbc:IssueDate":
			r.tr.OrderDate = r.date(c)
		default:
			return false
		}
		return true
	})
	if inv.PurchaseOrderReference != "" || inv.SalesOrderReference != "" {
		r.later(func() { r.dropIssueDate(&r.tr.OrderDate) })
	}
}

// dropIssueDate empties *date, the date of a document that the invoice
// refers to, when it is the issue date of the invoice, which Marshal writes
// for a document without date.
func (r *reader) dropIssueDate(date *invoice.Date) {
	if !date.IsZero() && date.Compare(r.inv.IssueDate) == 0 {
		*date = invoice.Date{}
	}
}

// billing reads a billing reference: the reference of a preceding invoice
// (BG-3).
func (r *reader) billing(n *xmltree.Node) {
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		if k != "cac:InvoiceDocumentReference" {
			return false
		}
		var ref invoice.DocumentReference
		h := r.hold(c, &ref.Extensions)
		r.children(c, nil, func(k string, c *xmltree.Node) bool {
			switch k {
			case "cbc:ID":
				ref.ID = r.text(c)
			case "cbc:IssueDate":
				ref.IssueDate = r.date(c)
			case "cbc:DocumentTypeCode":
				ref.TypeCode = r.text(c)
			default:
				return false
			}
			return true
		})
		r.release(h)
		r.inv.PrecedingInvoices = append(r.inv.PrecedingInvoices, ref)
		return true
	})
}

// reference reads the identifier, the date and, when scheme is not nil,
// the scheme of the identifier of a document reference.
func (r *reader) reference(n *xmltree.Node, id *string, date *invoice.Date, scheme *string) {
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ID":
			if scheme == nil {
				*id = r.text(c)
			} else {
				*id, *scheme = r.ident(c)
			}
		case "cbc:IssueDate":
			*date = r.date(c)
		default:
			return false
		}
		return true
	})
	if *id != "" || scheme != nil && *scheme != "" {
		r.later(func() { r.dropIssueDate(date) })
	}
}

// additionalDocument reads an additional document reference (BG-24, BT-17,
// BT-18).
func (r *reader) additionalDocument(n *xmltree.Node) invoice.AdditionalDocument {
	var d invoice.AdditionalDocument
	var ta invoice.TurkeyAttachment
	h := r.hold(n, &d.Extensions)
	r.children(n, names("cbc:DocumentDescription"), func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ID":
			d.ID, d.ReferenceTypeCode = r.ident(c)
		case "cbc:IssueDate":
			d.IssueDate = r.date(c)
		case "cbc:DocumentTypeCode":
			d.TypeCode = r.text(c)
		case "cbc:DocumentType":
			ta.DocumentType = r.text(c)
		case "cbc:DocumentDescription":
			if d.Description != "" {
				return false
			}
			d.Description = r.text(c)
		case "cac:Attachment":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:EmbeddedDocumentBinaryObject":
					d.Attachment = r.binary(c, "mimeCode", "filename", "encodingCode", "characterSetCode")
					d.AttachmentMimeCode, d.AttachmentFilename = attr(c, "mimeCode"), attr(c, "filename")
					ta.EncodingCode, ta.CharacterSetCode = attr(c, "encodingCode"), attr(c, "characterSetCode")
				case "cac:ExternalReference":
					r.fields(c, nil, func(k string, c *xmltree.Node) bool {
						if k != "cbc:URI" {
							return false
						}
						d.URI = r.text(c)
						return true
					})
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
	r.release(h)
	if ta != (invoice.TurkeyAttachment{}) {
		d.Turkey = &ta
	}
	return d
}

// signature reads a signature of the invoice (cac:Signature).
func (r *reader) signature(n *xmltree.Node) {
	var s invoice.TurkeySignature
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ID":
			s.ID, s.IDScheme = r.ident(c)
		case "cac:SignatoryParty":
			s.Party = new(invoice.Party)
			r.party(c, s.Party, false)
		case "cac:DigitalSignatureAttachment":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cac:ExternalReference" {
					return false
				}
				r.fields(c, nil, func(k string, c *xmltree.Node) bool {
					if k != "cbc:URI" {
						return false
					}
					s.URI = r.text(c)
					return true
				})
				return true
			})
		default:
			return false
		}
		return true
	})
	r.signatures = append(r.signatures, s)
}

// signatureOf returns the signature that Marshal derives from the seller.
func signatureOf(seller *invoice.Party) invoice.TurkeySignature {
	p := &invoice.Party{TaxRegistrationID: seller.TaxRegistrationID, Address: seller.Address}
	if t := seller.Turkey; t != nil && (t.TaxIDScheme != "" || !t.Address.IsZero()) {
		p.Turkey = &invoice.TurkeyParty{TaxIDScheme: t.TaxIDScheme, Address: t.Address}
	}
	return invoice.TurkeySignature{ID: seller.TaxRegistrationID, IDScheme: schemeSignature, Party: p, URI: signatureURI}
}

// partyOf reads a party wrapper (cac:AccountingSupplierParty…): its
// cac:Party.
func (r *reader) partyOf(n *xmltree.Node, p *invoice.Party) {
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		if k != "cac:Party" {
			return false
		}
		r.party(c, p, false)
		return true
	})
}

// taxScheme returns the scheme that Marshal writes for the tax
// registration identifier id: VKN for the ten digits of a tax number, TCKN
// for the eleven of an identity number.
func taxScheme(id string) string {
	if len(id) == 11 {
		return schemeTCKN
	}
	return schemeVKN
}

// party reads a party (cac:Party and the other elements of PartyType).
// For the deliver-to party (shipTo), the postal address repeats the
// delivery address read before it.
func (r *reader) party(n *xmltree.Node, p *invoice.Party, shipTo bool) {
	tp := p.Turkey
	if tp == nil {
		tp = new(invoice.TurkeyParty)
	}
	h := r.hold(n, &p.Extensions)
	r.children(n, names("cac:PartyIdentification", "cac:PartyLegalEntity"), func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:WebsiteURI":
			tp.WebsiteURI = r.text(c)
		case "cbc:EndpointID":
			p.ElectronicAddress.ID, p.ElectronicAddress.Scheme = r.ident(c)
		case "cbc:IndustryClassificationCode":
			tp.IndustryClassificationCode = r.text(c)
		case "cac:PartyIdentification":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cbc:ID" {
					return false
				}
				id, scheme := r.ident(c)
				switch {
				case id == "" && scheme == "":
				case (scheme == schemeVKN || scheme == schemeTCKN) && p.TaxRegistrationID == "":
					p.TaxRegistrationID = id
					if scheme != taxScheme(id) {
						tp.TaxIDScheme = scheme
					}
				default:
					p.IDs = append(p.IDs, invoice.Identifier{ID: id, Scheme: scheme})
				}
				return true
			})
		case "cac:PartyName":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cbc:Name" {
					return false
				}
				p.Name = r.text(c)
				return true
			})
		case "cac:PostalAddress":
			if shipTo && !(p.Address.IsZero() && tp.Address.IsZero()) {
				return r.sameAddress(c, &p.Address, &tp.Address)
			}
			r.address(c, &p.Address, &tp.Address)
		case "cac:PartyTaxScheme":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:CompanyID":
					p.VATID = r.text(c)
				case "cac:TaxScheme":
					r.fields(c, nil, func(k string, c *xmltree.Node) bool {
						if k != "cbc:Name" {
							return false
						}
						tp.TaxOffice = r.text(c)
						return true
					})
				default:
					return false
				}
				return true
			})
		case "cac:PartyLegalEntity":
			if tp.RegistrationName != "" || !p.LegalRegistration.IsZero() {
				return false
			}
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:RegistrationName":
					tp.RegistrationName = r.text(c)
				case "cbc:CompanyID":
					p.LegalRegistration.ID, p.LegalRegistration.Scheme = r.ident(c)
				default:
					return false
				}
				return true
			})
		case "cac:Contact":
			ct := new(invoice.Contact)
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:Name":
					ct.PersonName = r.text(c)
				case "cbc:Telephone":
					ct.Phone = r.text(c)
				case "cbc:Telefax":
					tp.Fax = r.text(c)
				case "cbc:ElectronicMail":
					ct.Email = r.text(c)
				default:
					return false
				}
				return true
			})
			if *ct != (invoice.Contact{}) {
				p.Contact = ct
			}
		case "cac:Person":
			ps := new(invoice.TurkeyPerson)
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:FirstName":
					ps.FirstName = r.text(c)
				case "cbc:FamilyName":
					ps.FamilyName = r.text(c)
				case "cbc:Title":
					ps.Title = r.text(c)
				case "cbc:MiddleName":
					ps.MiddleName = r.text(c)
				case "cbc:NameSuffix":
					ps.NameSuffix = r.text(c)
				case "cbc:NationalityID":
					ps.NationalityID = r.text(c)
				case "cac:FinancialAccount":
					ps.Account = new(invoice.TurkeyAccount)
					r.account(c, ps.Account)
				case "cac:IdentityDocumentReference":
					d := new(invoice.TurkeyIdentityDocument)
					r.fields(c, nil, func(k string, c *xmltree.Node) bool {
						switch k {
						case "cbc:ID":
							d.ID = r.text(c)
						case "cbc:IssueDate":
							d.IssueDate = r.date(c)
						case "cbc:DocumentTypeCode":
							d.TypeCode = r.text(c)
						case "cbc:DocumentType":
							d.Type = r.text(c)
						default:
							return false
						}
						return true
					})
					ps.IdentityDocument = d
				default:
					return false
				}
				return true
			})
			tp.Person = ps
		default:
			return false
		}
		return true
	})
	r.release(h)
	// The name of a person without company is the name of the party.
	if p.Name == "" && tp.Person != nil {
		p.Name = tp.Person.Name()
	}
	p.Turkey = nil
	if !reflect.ValueOf(tp).Elem().IsZero() {
		p.Turkey = tp
	}
}

// address reads a postal address (AddressType).
func (r *reader) address(n *xmltree.Node, a *invoice.Address, ta *invoice.TurkeyAddress) {
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ID":
			ta.ID = r.text(c)
		case "cbc:Postbox":
			ta.Postbox = r.text(c)
		case "cbc:Room":
			ta.Room = r.text(c)
		case "cbc:StreetName":
			a.Line1 = r.text(c)
		case "cbc:BlockName":
			ta.BlockName = r.text(c)
		case "cbc:BuildingName":
			ta.BuildingName = r.text(c)
		case "cbc:BuildingNumber":
			ta.BuildingNumber = r.text(c)
		case "cbc:CitySubdivisionName":
			ta.CitySubdivision = r.text(c)
		case "cbc:CityName":
			a.City = r.text(c)
		case "cbc:PostalZone":
			a.PostCode = r.text(c)
		case "cbc:Region":
			a.CountrySubdivision = r.text(c)
		case "cbc:District":
			ta.District = r.text(c)
		case "cac:Country":
			var name string
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:IdentificationCode":
					a.CountryCode = r.text(c)
				case "cbc:Name":
					name = r.text(c)
				default:
					return false
				}
				return true
			})
			if a.CountryCode == "" && turkey(name) {
				a.CountryCode = countryTR
			}
			if name != countryName(a.CountryCode) {
				ta.CountryName = name
			}
		default:
			return false
		}
		return true
	})
}

// turkey reports whether the name of a country is that of Turkey.
func turkey(name string) bool {
	switch strings.ToUpper(name) {
	case "TÜRKIYE", "TÜRKİYE", "TURKIYE", "TURKEY":
		return true
	}
	return false
}

// countryName returns the name of the country that Marshal writes for the
// country code: Türkiye for TR, the code itself otherwise.
func countryName(code string) string {
	if code == countryTR {
		return nameTR
	}
	return code
}

// sameAddress reads the postal address n of the deliver-to party, which
// repeats the delivery address a, ta: it reports false, to keep n as an
// extension, when it gives another address.
func (r *reader) sameAddress(n *xmltree.Node, a *invoice.Address, ta *invoice.TurkeyAddress) bool {
	var b invoice.Address
	var tb invoice.TurkeyAddress
	var ext []invoice.Extension
	issues := len(r.issues)
	h := r.hold(n, &ext)
	r.path = append(r.path, pathName(n))
	r.address(n, &b, &tb)
	r.release(h)
	if b == *a && tb == *ta && len(ext) == 0 && len(r.issues) == issues {
		return true
	}
	r.issues = r.issues[:issues]
	return false
}

// delivery reads the delivery of the invoice (BT-72, BG-13, the delivery
// terms).
func (r *reader) delivery(n *xmltree.Node) {
	inv := r.inv
	shipTo := func() (*invoice.Party, *invoice.TurkeyParty) {
		if inv.ShipTo == nil {
			inv.ShipTo = new(invoice.Party)
		}
		if inv.ShipTo.Turkey == nil {
			inv.ShipTo.Turkey = new(invoice.TurkeyParty)
		}
		return inv.ShipTo, inv.ShipTo.Turkey
	}
	terms := false
	r.fields(n, names("cac:DeliveryTerms"), func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ActualDeliveryDate":
			inv.DeliveryDate = r.date(c)
		case "cac:DeliveryAddress":
			p, tp := shipTo()
			r.address(c, &p.Address, &tp.Address)
		case "cac:DeliveryParty":
			p, _ := shipTo()
			r.party(c, p, true)
		case "cac:DeliveryTerms":
			if terms {
				return false
			}
			code, ok := r.deliveryTerms(c)
			if !ok {
				return false
			}
			terms = true
			inv.DeliveryTerms = &invoice.DeliveryTerms{Code: code}
		default:
			return false
		}
		return true
	})
	if p := inv.ShipTo; p != nil && p.Turkey != nil && reflect.ValueOf(p.Turkey).Elem().IsZero() {
		p.Turkey = nil
	}
}

// deliveryTerms reads delivery terms made of an Incoterms code alone
// (cac:DeliveryTerms/cbc:ID of scheme INCOTERMS), and reports false for
// other terms, which are kept as an extension.
func (r *reader) deliveryTerms(n *xmltree.Node) (string, bool) {
	if len(n.Children) != 1 || !noAttrs(n) {
		return "", false
	}
	c := n.Children[0]
	if key(c) != "cbc:ID" || attr(c, "schemeID") != schemeIncoterms || !noAttrs(c, "schemeID") || len(c.Children) > 0 {
		return "", false
	}
	return strings.TrimSpace(c.Text), true
}

// paymentMeans reads a means of payment (BG-16).
func (r *reader) paymentMeans(n *xmltree.Node) invoice.PaymentMeans {
	var m invoice.PaymentMeans
	var tp invoice.TurkeyPayment
	h := r.hold(n, &m.Extensions)
	r.children(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:PaymentMeansCode":
			m.TypeCode = r.text(c)
		case "cbc:PaymentDueDate":
			tp.DueDate = r.date(c)
		case "cbc:PaymentChannelCode":
			tp.ChannelCode = r.text(c)
		case "cbc:InstructionNote":
			m.Information = r.text(c)
		case "cac:PayerFinancialAccount":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cbc:ID" {
					return false
				}
				m.PayerIBAN = r.text(c)
				return true
			})
		case "cac:PayeeFinancialAccount":
			var a invoice.TurkeyAccount
			r.account(c, &a)
			if iban(a.ID) {
				m.PayeeIBAN = a.ID
			} else {
				m.PayeeProprietaryID = a.ID
			}
			tp.AccountCurrency, tp.AccountNote, tp.BranchName, tp.BankName = a.Currency, a.Note, a.BranchName, a.BankName
		default:
			return false
		}
		return true
	})
	r.release(h)
	if tp != (invoice.TurkeyPayment{}) {
		m.Turkey = &tp
	}
	return m
}

// account reads a bank account (FinancialAccountType).
func (r *reader) account(n *xmltree.Node, a *invoice.TurkeyAccount) {
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ID":
			a.ID = r.text(c)
		case "cbc:CurrencyCode":
			a.Currency = r.text(c)
		case "cbc:PaymentNote":
			a.Note = r.text(c)
		case "cac:FinancialInstitutionBranch":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:Name":
					a.BranchName = r.text(c)
				case "cac:FinancialInstitution":
					r.fields(c, nil, func(k string, c *xmltree.Node) bool {
						if k != "cbc:Name" {
							return false
						}
						a.BankName = r.text(c)
						return true
					})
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

// iban reports whether the account a looks like an IBAN: two letters, two
// digits, then letters and digits.
func iban(a string) bool {
	if len(a) < 15 || len(a) > 34 {
		return false
	}
	for i := range len(a) {
		c := a[i]
		switch {
		case i < 2 && 'A' <= c && c <= 'Z':
		case i >= 2 && i < 4 && '0' <= c && c <= '9':
		case i >= 4 && ('0' <= c && c <= '9' || 'A' <= c && c <= 'Z'):
		default:
			return false
		}
	}
	return true
}

// paymentTerms reads the payment terms (BT-20, BT-9).
func (r *reader) paymentTerms(n *xmltree.Node) {
	var t invoice.PaymentTerms
	h := r.hold(n, &t.Extensions)
	r.children(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:Note":
			t.Description = r.text(c)
		case "cbc:PaymentDueDate":
			t.DueDate = r.date(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	if !t.IsZero() {
		r.inv.PaymentTerms = append(r.inv.PaymentTerms, t)
	}
}

// allowanceCharge reads an allowance or a charge (BG-20, BG-21, BG-27,
// BG-28).
func (r *reader) allowanceCharge(n *xmltree.Node) invoice.AllowanceCharge {
	var ac invoice.AllowanceCharge
	h := r.hold(n, &ac.Extensions)
	r.children(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ChargeIndicator":
			ac.Charge = r.indicator(c)
		case "cbc:AllowanceChargeReason":
			ac.Reason = r.text(c)
		case "cbc:MultiplierFactorNumeric":
			if d := r.decimal(c); d.IsSet() {
				ac.Percentage = percentOf(d)
			}
		case "cbc:Amount":
			ac.Amount = r.amount(c)
		case "cbc:BaseAmount":
			ac.BaseAmount = r.amount(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	return ac
}

// percentOf returns the percentage of the multiplier factor f, a fraction
// in UBL-TR (0.05 for 5 %), shifting its decimal point.
func percentOf(f invoice.Decimal) invoice.Decimal {
	if s := f.Scale(); s >= 2 {
		return invoice.NewDecimal(f.Coef(), s-2)
	}
	return f.Mul(invoice.DecimalFromInt(100)).Round(0)
}

// factorOf returns the multiplier factor of the percentage p (see
// percentOf).
func factorOf(p invoice.Decimal) invoice.Decimal {
	if p.Scale() <= 16 {
		return invoice.NewDecimal(p.Coef(), p.Scale()+2)
	}
	return p.Div(invoice.DecimalFromInt(100), 18)
}

// exchangeRate reads an exchange rate.
func (r *reader) exchangeRate(n *xmltree.Node) *invoice.CurrencyExchange {
	x := new(invoice.CurrencyExchange)
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:SourceCurrencyCode":
			x.SourceCurrency = r.text(c)
		case "cbc:TargetCurrencyCode":
			x.TargetCurrency = r.text(c)
		case "cbc:CalculationRate":
			x.Rate = r.decimal(c)
		case "cbc:Date":
			x.Date = r.date(c)
		default:
			return false
		}
		return true
	})
	return x
}

// isVAT reports whether the tax subtotal n is one of VAT (tax type 0015, or
// none, as in some examples of the GİB), without the amount per unit of an
// excise duty.
func isVAT(n *xmltree.Node) bool {
	code := strings.TrimSpace(n.Value("TaxCategory/TaxScheme/TaxTypeCode"))
	return (code == taxVAT || code == "") && n.Elem("PerUnitAmount") == nil && n.Elem("BaseUnitMeasure") == nil
}

// subtotal reads a tax subtotal (cac:TaxSubtotal).
func (r *reader) subtotal(n *xmltree.Node, t *invoice.TurkeyTax) {
	r.children(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:TaxableAmount":
			t.TaxableAmount = r.amount(c)
		case "cbc:TaxAmount":
			t.TaxAmount = r.amount(c)
		case "cbc:CalculationSequenceNumeric":
			t.CalculationSequence = r.decimal(c)
		case "cbc:Percent":
			t.Percent = r.decimal(c)
		case "cbc:BaseUnitMeasure":
			t.BaseUnitMeasure, t.BaseUnitCode = r.decimal(c, "unitCode"), attr(c, "unitCode")
		case "cbc:PerUnitAmount":
			t.PerUnitAmount = r.amount(c)
		case "cac:TaxCategory":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:Name":
					t.CategoryName = r.text(c)
				case "cbc:TaxExemptionReasonCode":
					t.ExemptionReasonCode = r.text(c)
				case "cbc:TaxExemptionReason":
					t.ExemptionReason = r.text(c)
				case "cac:TaxScheme":
					r.fields(c, nil, func(k string, c *xmltree.Node) bool {
						switch k {
						case "cbc:Name":
							t.Name = r.text(c)
						case "cbc:TaxTypeCode":
							t.TypeCode = r.text(c)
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
		default:
			return false
		}
		return true
	})
}

// taxTotal reads the taxes of the invoice (cac:TaxTotal): the VAT
// breakdown (BG-23) and the other taxes.
func (r *reader) taxTotal(n *xmltree.Node) {
	r.fields(n, names("cac:TaxSubtotal"), func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:TaxAmount":
			r.taxAmount, r.hasTaxAmount = r.amount(c), true
		case "cac:TaxSubtotal":
			if !isVAT(c) {
				var t invoice.TurkeyTax
				r.path = append(r.path, pathName(c))
				r.keepAttrs(c, strings.Join(r.path, "/"), nil)
				r.subtotal(c, &t)
				r.leave()
				r.tr.Taxes = append(r.tr.Taxes, t)
				return true
			}
			var vb invoice.VATBreakdown
			var t invoice.TurkeyTax
			h := r.hold(c, &vb.Extensions)
			r.subtotal(c, &t)
			r.release(h)
			vb.TaxableAmount, vb.TaxAmount, vb.Rate, vb.ExemptionReason = t.TaxableAmount, t.TaxAmount, t.Percent, t.ExemptionReason
			tv := invoice.TurkeyVAT{ExemptionReasonCode: t.ExemptionReasonCode, CalculationSequence: t.CalculationSequence, CategoryName: t.CategoryName}
			// Marshal writes the tax type 0015 and the name KDV, but for a
			// subtotal without tax type, whose name it writes as read.
			tv.NoTypeCode = t.TypeCode == ""
			if t.Name != nameVAT || tv.NoTypeCode {
				tv.Name = t.Name
			}
			if !reflect.ValueOf(tv).IsZero() {
				vb.Turkey = &tv
			}
			r.inv.VATBreakdown = append(r.inv.VATBreakdown, vb)
		default:
			return false
		}
		return true
	})
}

// withholdingTotal reads the withholdings of the invoice
// (cac:WithholdingTaxTotal).
func (r *reader) withholdingTotal(n *xmltree.Node) {
	if r.hasWithholding {
		r.unread(n)
		return
	}
	r.withholding(n, &r.tr.Withholding, &r.withholdingAmount)
	r.hasWithholding = true
}

// withholding reads withheld taxes (cac:WithholdingTaxTotal) into ts, and
// their total into total.
func (r *reader) withholding(n *xmltree.Node, ts *[]invoice.TurkeyTax, total *invoice.Decimal) {
	r.fields(n, names("cac:TaxSubtotal"), func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:TaxAmount":
			*total = r.amount(c)
		case "cac:TaxSubtotal":
			var t invoice.TurkeyTax
			r.path = append(r.path, pathName(c))
			r.keepAttrs(c, strings.Join(r.path, "/"), nil)
			r.subtotal(c, &t)
			r.leave()
			*ts = append(*ts, t)
		default:
			return false
		}
		return true
	})
}

// monetaryTotal reads the totals of the invoice (cac:LegalMonetaryTotal).
func (r *reader) monetaryTotal(n *xmltree.Node) {
	t := &r.inv.Totals
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:LineExtensionAmount":
			r.lineExtension, r.hasLEA = r.amount(c), true
		case "cbc:TaxExclusiveAmount":
			t.TaxBasisTotal = r.amount(c)
		case "cbc:TaxInclusiveAmount":
			t.GrandTotal = r.amount(c)
		case "cbc:AllowanceTotalAmount":
			r.allowances = r.amount(c)
		case "cbc:ChargeTotalAmount":
			r.charges = r.amount(c)
		case "cbc:PayableRoundingAmount":
			t.RoundingAmount = r.amount(c)
		case "cbc:PayableAmount":
			t.DuePayable = r.amount(c)
		default:
			return false
		}
		return true
	})
}

// line reads an invoice line (BG-25).
func (r *reader) line(n *xmltree.Node) {
	var l invoice.Line
	tl := new(invoice.TurkeyLine)
	h := r.hold(n, &l.Extensions)
	var vat *invoice.TurkeyTax
	var noted, orderLine, delivery, withholding bool
	r.children(n, names("cbc:Note", "cac:OrderLineReference", "cac:Delivery", "cac:AllowanceCharge", "cac:WithholdingTaxTotal"),
		func(k string, c *xmltree.Node) bool {
			switch k {
			case "cbc:ID":
				l.ID = r.text(c)
			case "cbc:Note":
				if s := r.text(c); !noted {
					l.Note, noted = s, true
				} else {
					tl.Notes = append(tl.Notes, s)
				}
			case "cbc:InvoicedQuantity":
				l.Quantity, l.UnitCode = r.decimal(c, "unitCode"), attr(c, "unitCode")
			case "cbc:LineExtensionAmount":
				l.NetAmount = r.amount(c)
			case "cac:OrderLineReference":
				if orderLine {
					return false
				}
				orderLine = true
				r.fields(c, nil, func(k string, c *xmltree.Node) bool {
					if k != "cbc:LineID" {
						return false
					}
					l.OrderLineReference = r.text(c)
					return true
				})
			case "cac:Delivery":
				if delivery {
					return false
				}
				delivery = true
				tl.Delivery = r.lineDelivery(c)
			case "cac:AllowanceCharge":
				l.AllowancesCharges = append(l.AllowancesCharges, r.allowanceCharge(c))
			case "cac:TaxTotal":
				vat = r.lineTax(c, tl)
			case "cac:WithholdingTaxTotal":
				if withholding {
					return false
				}
				withholding = true
				r.withholding(c, &tl.Withholding, &tl.WithholdingAmount)
				if tl.WithholdingAmount.Equal(sumTaxes(tl.Withholding)) {
					tl.WithholdingAmount = invoice.Decimal{}
				}
			case "cac:Item":
				r.item(c, &l, tl)
			case "cac:Price":
				r.fields(c, nil, func(k string, c *xmltree.Node) bool {
					if k != "cbc:PriceAmount" {
						return false
					}
					l.NetPrice = r.amount(c)
					return true
				})
			default:
				return false
			}
			return true
		})
	r.release(h)
	if vat != nil {
		if vat.Percent.IsSet() {
			l.VATRate = vat.Percent
			l.VATCategoryCode = categoryOf(vat.Percent, vat.TaxAmount)
		}
		if d := lineVAT(&l); vat.Percent.IsSet() && sameTax(vat, &d) {
			vat = nil
		}
		tl.VAT = vat
		if r.lineTypes == nil {
			r.lineTypes = map[int]bool{}
		}
		r.lineTypes[len(r.inv.Lines)] = l.VATRate.IsSet()
	}
	if tl.TaxAmount.IsSet() && tl.TaxAmount.Equal(lineTaxAmount(&l, tl)) {
		tl.TaxAmount = invoice.Decimal{}
	}
	if !reflect.ValueOf(tl).Elem().IsZero() {
		l.Turkey = tl
	}
	r.inv.Lines = append(r.inv.Lines, l)
}

// lineTax reads the taxes of a line (cac:TaxTotal): its VAT subtotal,
// returned, and its other taxes.
func (r *reader) lineTax(n *xmltree.Node, tl *invoice.TurkeyLine) *invoice.TurkeyTax {
	var vat *invoice.TurkeyTax
	r.fields(n, names("cac:TaxSubtotal"), func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:TaxAmount":
			tl.TaxAmount = r.amount(c)
		case "cac:TaxSubtotal":
			var t invoice.TurkeyTax
			r.path = append(r.path, pathName(c))
			r.keepAttrs(c, strings.Join(r.path, "/"), nil)
			r.subtotal(c, &t)
			r.leave()
			if vat == nil && isVAT(c) {
				vat = &t
			} else {
				tl.Taxes = append(tl.Taxes, t)
			}
		default:
			return false
		}
		return true
	})
	return vat
}

// categoryOf returns the VAT category code (BT-118, BT-151) of a VAT
// subtotal of the rate rate and the amount tax: S when there is a tax, E
// otherwise.
func categoryOf(rate, tax invoice.Decimal) string {
	if rate.IsSet() && rate.Sign() > 0 || !rate.IsSet() && tax.Sign() > 0 {
		return "S"
	}
	return "E"
}

// lineVAT returns the VAT subtotal that Marshal derives for the line l: the
// net amount of the line as the taxable amount, its rate, and the VAT at
// that rate, rounded to two decimals.
func lineVAT(l *invoice.Line) invoice.TurkeyTax {
	tax := invoice.Decimal{}
	if l.NetAmount.IsSet() && l.VATRate.IsSet() {
		tax = factorOf(l.NetAmount.Mul(l.VATRate)).Round(2)
	}
	return invoice.TurkeyTax{TaxableAmount: l.NetAmount, TaxAmount: tax, Percent: l.VATRate, TypeCode: taxVAT, Name: nameVAT}
}

// sameTax reports whether the VAT subtotal t, read, is the subtotal d that
// Marshal derives, which writes the tax type 0015 and the name KDV when t
// has none.
func sameTax(t, d *invoice.TurkeyTax) bool {
	return equal(t.TaxableAmount, d.TaxableAmount) && equal(t.TaxAmount, d.TaxAmount) && equal(t.Percent, d.Percent) &&
		!t.CalculationSequence.IsSet() && !t.PerUnitAmount.IsSet() && !t.BaseUnitMeasure.IsSet() && t.BaseUnitCode == "" &&
		t.CategoryName == "" && t.ExemptionReasonCode == "" && t.ExemptionReason == "" &&
		(t.TypeCode == "" || t.TypeCode == taxVAT) && (t.Name == "" || t.Name == nameVAT)
}

// equal reports whether two decimals are both unset or both set and equal.
func equal(a, b invoice.Decimal) bool {
	if !a.IsSet() || !b.IsSet() {
		return a.IsSet() == b.IsSet()
	}
	return a.Equal(b)
}

// sumTaxes returns the sum of the tax amounts of ts.
func sumTaxes(ts []invoice.TurkeyTax) invoice.Decimal {
	s := invoice.Decimal{}
	for i := range ts {
		s = sum(s, ts[i].TaxAmount)
	}
	return s
}

// sum adds b to a, unset values counting as zero; the sum is unset when
// both are.
func sum(a, b invoice.Decimal) invoice.Decimal {
	switch {
	case !b.IsSet():
		return a
	case !a.IsSet():
		return b
	}
	return a.Add(b)
}

// lineTaxAmount returns the total of the taxes of the line that Marshal
// derives: its VAT and its other taxes.
func lineTaxAmount(l *invoice.Line, tl *invoice.TurkeyLine) invoice.Decimal {
	vat := invoice.Decimal{}
	switch {
	case tl != nil && tl.VAT != nil:
		vat = tl.VAT.TaxAmount
	case l.VATRate.IsSet():
		vat = lineVAT(l).TaxAmount
	}
	if tl == nil {
		return vat
	}
	return sum(vat, sumTaxes(tl.Taxes))
}

// lineDelivery reads the delivery of the goods of a line (cac:Delivery).
func (r *reader) lineDelivery(n *xmltree.Node) *invoice.TurkeyDelivery {
	d := new(invoice.TurkeyDelivery)
	terms := false
	r.fields(n, names("cac:DeliveryTerms"), func(k string, c *xmltree.Node) bool {
		switch k {
		case "cac:DeliveryAddress":
			r.address(c, &d.Address, &d.AddressTR)
		case "cac:DeliveryTerms":
			if terms {
				return false
			}
			code, ok := r.deliveryTerms(c)
			if !ok {
				return false
			}
			terms = true
			d.Terms = code
		case "cac:Shipment":
			r.shipment(c, d)
		default:
			return false
		}
		return true
	})
	return d
}

// shipment reads the shipment of the goods of a line (cac:Shipment).
func (r *reader) shipment(n *xmltree.Node, d *invoice.TurkeyDelivery) {
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ID":
			// The empty identifier that the schema requires.
			if !leaf(c) || strings.TrimSpace(c.Text) != "" {
				return false
			}
		case "cac:GoodsItem":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cbc:RequiredCustomsID" {
					return false
				}
				d.CustomsID = r.text(c)
				return true
			})
		case "cac:ShipmentStage":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cbc:TransportModeCode" {
					return false
				}
				d.TransportModeCode = r.text(c)
				return true
			})
		case "cac:TransportHandlingUnit":
			r.fields(c, names("cac:ActualPackage"), func(k string, c *xmltree.Node) bool {
				if k != "cac:ActualPackage" {
					return false
				}
				var p invoice.TurkeyPackage
				r.fields(c, nil, func(k string, c *xmltree.Node) bool {
					switch k {
					case "cbc:ID":
						p.ID = r.text(c)
					case "cbc:Quantity":
						p.Quantity = r.decimal(c)
					case "cbc:PackagingTypeCode":
						p.TypeCode = r.text(c)
					default:
						return false
					}
					return true
				})
				d.Packages = append(d.Packages, p)
				return true
			})
		default:
			return false
		}
		return true
	})
}

// item reads the item of a line (BG-31).
func (r *reader) item(n *xmltree.Node, l *invoice.Line, tl *invoice.TurkeyLine) {
	it := &l.Item
	global := false
	r.fields(n, names("cac:AdditionalItemIdentification", "cac:CommodityClassification", "cac:ItemInstance"), func(k string, c *xmltree.Node) bool {
		id := func() string {
			s := ""
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cbc:ID" {
					return false
				}
				s = r.text(c)
				return true
			})
			return s
		}
		switch k {
		case "cbc:Description":
			it.Description = r.text(c)
		case "cbc:Name":
			it.Name = r.text(c)
		case "cbc:Keyword":
			tl.Keyword = r.text(c)
		case "cbc:BrandName":
			tl.BrandName = r.text(c)
		case "cbc:ModelName":
			tl.ModelName = r.text(c)
		case "cac:BuyersItemIdentification":
			it.BuyerID = id()
		case "cac:SellersItemIdentification":
			it.SellerID = id()
		case "cac:ManufacturersItemIdentification":
			tl.ManufacturerID = id()
		case "cac:AdditionalItemIdentification":
			if global {
				return false
			}
			global = true
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cbc:ID" {
					return false
				}
				it.GlobalID.ID, it.GlobalID.Scheme = r.ident(c)
				return true
			})
		case "cac:OriginCountry":
			var name string
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:IdentificationCode":
					it.OriginCountry = r.text(c)
				case "cbc:Name":
					name = r.text(c)
				default:
					return false
				}
				return true
			})
			if name != countryName(it.OriginCountry) {
				tl.OriginCountryName = name
			}
		case "cac:CommodityClassification":
			var cl invoice.Classification
			h := r.hold(c, &cl.Extensions)
			r.children(c, nil, func(k string, c *xmltree.Node) bool {
				if k != "cbc:ItemClassificationCode" {
					return false
				}
				cl.Code = r.text(c, "listID", "listVersionID")
				cl.ListID, cl.ListVersionID = attr(c, "listID"), attr(c, "listVersionID")
				return true
			})
			r.release(h)
			it.Classifications = append(it.Classifications, cl)
		case "cac:ItemInstance":
			tl.Instances = append(tl.Instances, r.itemInstance(c))
		default:
			return false
		}
		return true
	})
}

// itemInstance reads an instance of an item (cac:ItemInstance).
func (r *reader) itemInstance(n *xmltree.Node) invoice.TurkeyItemInstance {
	var in invoice.TurkeyItemInstance
	r.fields(n, nil, func(k string, c *xmltree.Node) bool {
		switch k {
		case "cbc:ProductTraceID":
			in.ProductTraceID = r.text(c)
		case "cbc:ManufactureDate":
			in.ManufactureDate = r.date(c)
		case "cbc:ManufactureTime":
			in.ManufactureTime = r.text(c)
		case "cbc:BestBeforeDate":
			in.BestBeforeDate = r.date(c)
		case "cbc:RegistrationID":
			in.RegistrationID = r.text(c)
		case "cbc:SerialID":
			in.SerialID = r.text(c)
		case "cac:LotIdentification":
			r.fields(c, nil, func(k string, c *xmltree.Node) bool {
				switch k {
				case "cbc:LotNumberID":
					in.LotNumberID = r.text(c)
				case "cbc:ExpiryDate":
					in.LotExpiryDate = r.date(c)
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
	return in
}

// finish checks the values that Marshal derives against the invoice read,
// and derives the totals of EN 16931 that UBL-TR does not give.
func (r *reader) finish() {
	inv, tr := r.inv, r.tr
	// The rate of the VAT breakdown that the document does not give, and
	// the rate of the lines without VAT subtotal, when there is a single
	// one.
	if len(inv.VATBreakdown) == 1 {
		vb := &inv.VATBreakdown[0]
		if !vb.Rate.IsSet() {
			var rate invoice.Decimal
			one := true
			for i := range inv.Lines {
				if l := &inv.Lines[i]; r.lineTypes[i] {
					if rate.IsSet() && !rate.Equal(l.VATRate) {
						one = false
					}
					rate = l.VATRate
				}
			}
			if one {
				vb.Rate = rate
			}
		}
		for i := range inv.Lines {
			if l := &inv.Lines[i]; !l.VATRate.IsSet() && l.VATCategoryCode == "" {
				l.VATRate, l.VATCategoryCode = vb.Rate, categoryOf(vb.Rate, vb.TaxAmount)
				if tl := l.Turkey; tl != nil && tl.TaxAmount.IsSet() && tl.TaxAmount.Equal(lineTaxAmount(l, tl)) {
					tl.TaxAmount = invoice.Decimal{}
				}
			}
		}
	}
	for i := range inv.VATBreakdown {
		vb := &inv.VATBreakdown[i]
		vb.CategoryCode = categoryOf(vb.Rate, vb.TaxAmount)
	}
	// The totals of EN 16931.
	var lineAllowances, lineCharges, docAllowances, docCharges invoice.Decimal
	t := &inv.Totals
	for i := range inv.Lines {
		l := &inv.Lines[i]
		t.LineTotal = sum(t.LineTotal, l.NetAmount)
		for j := range l.AllowancesCharges {
			if ac := &l.AllowancesCharges[j]; ac.Charge {
				lineCharges = sum(lineCharges, ac.Amount)
			} else {
				lineAllowances = sum(lineAllowances, ac.Amount)
			}
		}
	}
	for i := range inv.AllowancesCharges {
		if ac := &inv.AllowancesCharges[i]; ac.Charge {
			docCharges = sum(docCharges, ac.Amount)
			t.ChargeTotal = sum(t.ChargeTotal, ac.Amount)
		} else {
			docAllowances = sum(docAllowances, ac.Amount)
			t.AllowanceTotal = sum(t.AllowanceTotal, ac.Amount)
		}
	}
	for i := range inv.VATBreakdown {
		t.TaxTotal = sum(t.TaxTotal, inv.VATBreakdown[i].TaxAmount)
	}
	if len(inv.VATBreakdown) > 0 && !t.TaxTotal.IsSet() {
		t.TaxTotal = invoice.DecimalFromInt(0)
	}
	// The totals of UBL-TR that differ from the ones Marshal derives.
	if r.hasLEA && !equal(r.lineExtension, lineExtensionOf(inv)) {
		tr.LineExtensionAmount = r.lineExtension
	}
	if d := sum(docAllowances, lineAllowances); r.allowances.IsSet() && !zeroEqual(r.allowances, d) {
		tr.AllowanceTotal = r.allowances
	}
	if d := sum(docCharges, lineCharges); r.charges.IsSet() && !zeroEqual(r.charges, d) {
		tr.ChargeTotal = r.charges
	}
	if r.hasTaxAmount && !zeroEqual(r.taxAmount, taxAmountOf(inv, tr)) {
		tr.TaxAmount = r.taxAmount
	}
	if r.hasWithholding && !zeroEqual(r.withholdingAmount, sumTaxes(tr.Withholding)) {
		tr.WithholdingAmount = r.withholdingAmount
	}
	for _, f := range r.pending {
		f()
	}
	if len(r.signatures) != 1 || !reflect.DeepEqual(r.signatures[0], signatureOf(&inv.Seller)) {
		tr.Signatures = r.signatures
	}
	if r.uuid != uuidOf(inv) {
		tr.UUID = r.uuid
	}
	if !reflect.ValueOf(tr).Elem().IsZero() {
		inv.Turkey = tr
	}
}

// zeroEqual reports whether two decimals are equal, unset values counting
// as zero.
func zeroEqual(a, b invoice.Decimal) bool {
	return sum(a, invoice.DecimalFromInt(0)).Equal(sum(b, invoice.DecimalFromInt(0)))
}

// lineExtensionOf returns the total of the lines of UBL-TR that Marshal
// derives: the sum of their net amounts (BT-106) before their allowances and
// charges.
func lineExtensionOf(inv *invoice.Invoice) invoice.Decimal {
	s := invoice.Decimal{}
	for i := range inv.Lines {
		l := &inv.Lines[i]
		s = sum(s, l.NetAmount)
		for j := range l.AllowancesCharges {
			if ac := &l.AllowancesCharges[j]; ac.Charge {
				s = sum(s, ac.Amount.Neg())
			} else {
				s = sum(s, ac.Amount)
			}
		}
	}
	return s
}

// taxAmountOf returns the total of the taxes of the invoice that Marshal
// derives: the VAT (BT-110) and the other taxes, less the withholdings.
func taxAmountOf(inv *invoice.Invoice, tr *invoice.Turkey) invoice.Decimal {
	s := invoice.DecimalFromInt(0)
	for i := range inv.VATBreakdown {
		s = sum(s, inv.VATBreakdown[i].TaxAmount)
	}
	if tr == nil {
		return s
	}
	s = sum(s, sumTaxes(tr.Taxes))
	if w := sumTaxes(tr.Withholding); w.IsSet() {
		s = s.Sub(w)
	}
	return s
}

// uuidNamespace is the namespace of the name-based UUIDs that Marshal
// derives (RFC 9562, the namespace for URLs).
var uuidNamespace = [16]byte{0x6b, 0xa7, 0xb8, 0x11, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}

// uuidOf returns the UUID that Marshal derives for an invoice without
// one: a name-based UUID (version 5) of the tax registration identifier of
// the seller (BT-32), the number (BT-1) and the issue date (BT-2) of the
// invoice, in capitals.
func uuidOf(inv *invoice.Invoice) string {
	h := sha1.New()
	h.Write(uuidNamespace[:])
	h.Write([]byte("urn:zerechnung:ubltr:" + inv.Seller.TaxRegistrationID + ":" + inv.Number + ":" + inv.IssueDate.String()))
	s := h.Sum(nil)[:16]
	s[6] = s[6]&0x0f | 0x50
	s[8] = s[8]&0x3f | 0x80
	x := strings.ToUpper(hex.EncodeToString(s))
	return x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:]
}
