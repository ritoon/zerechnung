package isdoc

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// Namespace is the namespace of the elements of an ISDOC 6 invoice, which
// the versions 6.0.0, 6.0.1 and 6.0.2 share.
const Namespace = "http://isdoc.cz/namespace/2013"

// ErrNotISDOC is returned (wrapped) by Parse when the document is
// well-formed XML but not an ISDOC 6 invoice: its root element is not
// Invoice in the namespace http://isdoc.cz/namespace/2013.
var ErrNotISDOC = errors.New("isdoc: not an ISDOC 6 invoice (root element Invoice in namespace " + Namespace + ")")

// Issue is a value that could not be read: a malformed amount, rate,
// quantity, date or flag. The corresponding field of the invoice is left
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
// that tolerates incomplete data can use the invoice and inspect Issues with
// errors.As.
type IssuesError struct {
	Issues []Issue
}

// Error gives the number of issues and the first one.
func (e *IssuesError) Error() string {
	if len(e.Issues) == 1 {
		if e.Issues[0].Path == "" {
			return "isdoc: " + e.Issues[0].Message
		}
		return "isdoc: unreadable value at " + e.Issues[0].String()
	}
	return "isdoc: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// IsISDOC reports whether root is the root element of an ISDOC 6 invoice:
// Invoice in the namespace http://isdoc.cz/namespace/2013.
func IsISDOC(root *xmltree.Node) bool {
	return root != nil && root.Name == "Invoice" && root.Space == Namespace
}

// Parse reads an ISDOC 6 invoice (a file .isdoc; ParseArchive reads a
// package .isdocx).
//
// It fails, with a nil invoice, only when data is not well-formed XML or its
// root is not Invoice in the namespace http://isdoc.cz/namespace/2013 (the
// error then wraps ErrNotISDOC). When some values cannot be read, Parse
// returns the invoice with the corresponding fields empty and an
// *IssuesError listing them.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as the
// documentation of the package describes it, and the other data of ISDOC to
// the national blocks of the model (see invoice.Czechia). The invoice has
// the EN 16931 profile (invoice.ProfileEN16931).
//
// Nothing is dropped, except the values that Marshal writes the same way
// and the version of the document (the attribute version, which Marshal
// writes 6.0.2): the elements that the model does not carry (the
// extensions of the user, Extensions, the signature, ds:Signature), the
// attributes that the package does not read (languageID…), and the derived
// values that the document gives differently (the differences after the
// deposits, the VAT of the invoice after them), are kept as extensions (see
// invoice.Extension), in the Extensions field of the value that encloses
// them (the invoice, a party, a line, a VAT breakdown, a payment, an
// attachment), with paths made of the names of the elements relative to the
// element of that value ("InvoiceLines/InvoiceLine[2]" is not used: a line
// keeps its own). Invoice.Unmodeled lists them. An empty element is the
// absence of its value.
func Parse(data []byte) (*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("isdoc: %w", err)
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

// ParseTree reads an ISDOC 6 invoice from an already parsed tree (see
// Parse). If root is not an ISDOC 6 invoice, it returns no invoice and a
// single issue that says why.
func ParseTree(root *xmltree.Node) (*invoice.Invoice, []Issue) {
	if err := checkRoot(root); err != nil {
		is := Issue{Message: err.Error()}
		if root != nil {
			is.Path, is.Line = root.Path(), root.Line
		}
		return nil, []Issue{is}
	}
	inv := &invoice.Invoice{Profile: invoice.ProfileEN16931}
	r := &reader{
		inv: inv, cz: &invoice.Czechia{},
		state: map[*xmltree.Node]uint8{}, attrs: map[attrKey]bool{},
	}
	r.readAttr(root, "version")
	r.document(root)
	r.restAttrs(root, &inv.Extensions, "")
	r.rest(root, &inv.Extensions, "")
	if !isZero(r.cz) {
		inv.Czechia = r.cz
	}
	return inv, r.issues
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotISDOC
	case IsISDOC(root):
		return nil
	case root.Name == "Invoice":
		return fmt.Errorf("%w: root element <%s> in namespace %q", ErrNotISDOC, root.Name, root.Space)
	}
	return fmt.Errorf("%w: root element is <%s>", ErrNotISDOC, root.Name)
}

// The states of the nodes of the document (reader.state).
const (
	used    uint8 = 1 << iota // the value of the element is read
	touched                   // the value of a descendant is read
	done                      // the element is the element of a value whose extensions are kept
)

// attrKey names an attribute of an element.
type attrKey struct {
	n    *xmltree.Node
	name string
}

// reader maps an ISDOC 6 invoice to the model.
//
// Every element of the document is either read into a field of the model
// or kept as an extension. The functions that read an element read its
// children with val, dec, date or flag, which mark them as read (used) and
// their ancestors as touched, and its attributes with readAttr. rest then
// keeps what was not read: the elements neither read nor touched, whole,
// the attributes not read, and the content of the touched elements that was
// not read. The elements whose value has an Extensions field of its own (a
// party, a line…) are kept by keep into that field as soon as they are
// read, and marked done for the rest of the invoice. A derived value that
// the document gives as Marshal derives it is marked read with check; one
// that it gives otherwise is left unread, and kept.
type reader struct {
	issues []Issue
	state  map[*xmltree.Node]uint8
	attrs  map[attrKey]bool
	buf    []byte

	inv        *invoice.Invoice
	cz         *invoice.Czechia
	conv       rates
	applicable bool     // VATApplicable of the invoice
	vatNotes   []string // VATNote of the lines, by index
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// find returns the descendant of n that path names, each element the first
// child of its name in the ISDOC namespace, or nil.
func find(n *xmltree.Node, path ...string) *xmltree.Node {
	for _, name := range path {
		if n == nil {
			return nil
		}
		var next *xmltree.Node
		for _, c := range n.Children {
			if c.Name == name && c.Space == Namespace {
				next = c
				break
			}
		}
		n = next
	}
	return n
}

// children returns the children of n of the given name in the ISDOC
// namespace.
func children(n *xmltree.Node, name string) []*xmltree.Node {
	if n == nil {
		return nil
	}
	var out []*xmltree.Node
	for _, c := range n.Children {
		if c.Name == name && c.Space == Namespace {
			out = append(out, c)
		}
	}
	return out
}

// use marks n read, and its ancestors touched.
func (r *reader) use(n *xmltree.Node) {
	r.state[n] |= used
	for p := n.Parent; p != nil && r.state[p]&touched == 0; p = p.Parent {
		r.state[p] |= touched
	}
}

// node returns the element that path names below n, marked read, or nil.
func (r *reader) node(n *xmltree.Node, path ...string) *xmltree.Node {
	c := find(n, path...)
	if c != nil {
		r.use(c)
	}
	return c
}

// val reads the text of the element that path names below n: "" when it is
// absent.
func (r *reader) val(n *xmltree.Node, path ...string) string {
	if c := r.node(n, path...); c != nil {
		return strings.TrimSpace(c.Text)
	}
	return ""
}

// readAttr reads the attribute name of n: "" when it is absent.
func (r *reader) readAttr(n *xmltree.Node, name string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attrs {
		if a.Prefix == "" && a.Name == name {
			r.attrs[attrKey{n, name}] = true
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

// parseDec parses the text of n as an xs:decimal, reporting an issue when
// it cannot: an absent value when it is empty or malformed.
func (r *reader) parseDec(n *xmltree.Node) invoice.Decimal {
	s := strings.TrimSpace(n.Text)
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

// dec reads an amount, a rate or a quantity (xs:decimal).
func (r *reader) dec(n *xmltree.Node, path ...string) invoice.Decimal {
	if c := r.node(n, path...); c != nil {
		return r.parseDec(c)
	}
	return invoice.Decimal{}
}

// date reads a date (xs:date, 2006-01-02).
func (r *reader) date(n *xmltree.Node, path ...string) invoice.Date {
	c := r.node(n, path...)
	if c == nil {
		return invoice.Date{}
	}
	s := strings.TrimSpace(c.Text)
	if s == "" {
		return invoice.Date{}
	}
	d, err := invoice.ParseISODate(s)
	if err != nil {
		r.issue(c, err.Error())
		return invoice.Date{}
	}
	return d
}

// flag reads a boolean (true or false): ok is false when the element is
// absent or empty.
func (r *reader) flag(n *xmltree.Node, path ...string) (v, ok bool) {
	c := r.node(n, path...)
	if c == nil {
		return false, false
	}
	switch s := strings.TrimSpace(c.Text); s {
	case "":
		return false, false
	case "true", "1":
		return true, true
	case "false", "0":
		return false, true
	default:
		r.issue(c, "invalid boolean "+strconv.Quote(s))
		return false, false
	}
}

// pair reads the amount name of n in the currency of the invoice and, for an
// invoice in a foreign currency, in the local currency: the element name+Curr
// and the element name, or the element name alone.
func (r *reader) pair(n *xmltree.Node, name string) (amount, local invoice.Decimal) {
	if !r.conv.foreign {
		return r.dec(n, name), invoice.Decimal{}
	}
	return r.dec(n, name+"Curr"), r.dec(n, name)
}

// localIf returns local, the amount in the local currency of an invoice in
// a foreign currency, unless it is amount converted at the exchange rate.
func (r *reader) localIf(local, amount invoice.Decimal) invoice.Decimal {
	if !r.conv.foreign || local.Equal(r.conv.local(amount)) && local.IsSet() == amount.IsSet() {
		return invoice.Decimal{}
	}
	return local
}

// differs returns v, a value that Marshal derives as derived, unless it is
// derived: an absent value then.
func differs(v, derived invoice.Decimal) invoice.Decimal {
	if v.IsSet() && derived.IsSet() && v.Equal(derived) || !v.IsSet() && !derived.IsSet() {
		return invoice.Decimal{}
	}
	return v
}

// check marks the element name of n read when its value is derived; it is
// otherwise kept as an extension.
func (r *reader) check(n *xmltree.Node, name string, derived invoice.Decimal) {
	c := find(n, name)
	if c == nil {
		return
	}
	if v := r.parseDec(c); v.IsSet() && v.Equal(derived) {
		r.use(c)
	}
}

// checkPair checks the derived amount name of n in the currency of the
// invoice and, for an invoice in a foreign currency, in the local currency.
func (r *reader) checkPair(n *xmltree.Node, name string, amount, local invoice.Decimal) {
	if !r.conv.foreign {
		r.check(n, name, amount)
		return
	}
	r.check(n, name+"Curr", amount)
	r.check(n, name, local)
}

// rest keeps as extensions in *ext what was not read of the content of n,
// whose path relative to the element of the value that holds the
// extensions is base: the children neither read nor touched, whole, the
// attributes not read of the others and, inside the touched ones, what was
// not read.
func (r *reader) rest(n *xmltree.Node, ext *[]invoice.Extension, base string) {
	count := map[string]int{}
	for _, c := range n.Children {
		count[c.Space+" "+c.Name]++
		st := r.state[c]
		if st&done != 0 {
			continue
		}
		if st == 0 {
			r.buf = appendElement(r.buf[:0], c, Namespace)
			*ext = append(*ext, invoice.Extension{Path: base, XML: string(r.buf)})
			continue
		}
		name := qname(c)
		if k := count[c.Space+" "+c.Name]; k > 1 {
			name += "[" + strconv.Itoa(k) + "]"
		}
		r.restAttrs(c, ext, join(base, name))
		r.rest(c, ext, join(base, name))
	}
}

// restAttrs keeps the attributes of n that were not read.
func (r *reader) restAttrs(n *xmltree.Node, ext *[]invoice.Extension, path string) {
	for _, a := range n.Attrs {
		if a.Prefix != "" || r.attrs[attrKey{n, a.Name}] {
			continue
		}
		*ext = append(*ext, invoice.Extension{Path: path, Attr: a.Name, Value: a.Value})
	}
}

// keep keeps what was not read of the element n into *ext, the extensions
// of the value read from n, and marks n done.
func (r *reader) keep(n *xmltree.Node, ext *[]invoice.Extension) {
	r.restAttrs(n, ext, "")
	r.rest(n, ext, "")
	r.state[n] |= done
	r.use(n)
}

func join(base, name string) string {
	if base == "" {
		return name
	}
	return base + "/" + name
}

// qname returns the name of n, with its prefix when it is outside the
// ISDOC namespace and has one.
func qname(n *xmltree.Node) string {
	if n.Prefix != "" && n.Space != Namespace {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// appendElement appends n serialized as XML: the elements of the ISDOC
// namespace are written with their name alone, the others keep their prefix
// and get a namespace declaration where their namespace differs from outer,
// that of their parent. The qualified attributes (xsi:…) are not kept,
// except xml:lang and the like.
func appendElement(b []byte, n *xmltree.Node, outer string) []byte {
	name, decl := qname(n), ""
	switch {
	case n.Space == Namespace || n.Space == outer:
	case n.Prefix != "":
		decl = "xmlns:" + n.Prefix + `="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
	default:
		decl = `xmlns="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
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
			b = appendElement(b, c, n.Space)
		}
	}
	b = append(b, '<', '/')
	b = append(b, name...)
	return append(b, '>')
}

// document reads the root element Invoice.
func (r *reader) document(n *xmltree.Node) {
	inv, cz := r.inv, r.cz
	if dt := r.val(n, "DocumentType"); dt != "" {
		inv.TypeCode = documentTypeCodes[dt]
		if inv.TypeCode == "" || documentType(inv.TypeCode) != dt {
			cz.DocumentType = dt
		}
	}
	cz.SubDocumentType = r.val(n, "SubDocumentType")
	cz.SubDocumentTypeOrigin = r.val(n, "SubDocumentTypeOrigin")
	cz.TargetConsolidator = r.val(n, "TargetConsolidator")
	cz.ClientOnTargetConsolidator = r.val(n, "ClientOnTargetConsolidator")
	cz.ClientBankAccount = r.val(n, "ClientBankAccount")
	inv.Number = r.val(n, "ID")
	cz.UUID = r.val(n, "UUID")
	cz.EgovFlag, _ = r.flag(n, "EgovFlag")
	cz.ISDSID = r.val(n, "ISDS_ID")
	cz.FileReference = r.val(n, "FileReference")
	cz.ReferenceNumber = r.val(n, "ReferenceNumber")
	for _, c := range children(r.node(n, "EgovClassifiers"), "EgovClassifier") {
		r.use(c)
		cz.EgovClassifiers = append(cz.EgovClassifiers, strings.TrimSpace(c.Text))
	}
	cz.IssuingSystem = r.val(n, "IssuingSystem")
	inv.IssueDate = r.date(n, "IssueDate")
	inv.TaxPointDate = r.date(n, "TaxPointDate")
	r.applicable = true
	if v, ok := r.flag(n, "VATApplicable"); ok {
		r.applicable = v
	}
	cz.AgreementReference = r.val(n, "ElectronicPossibilityAgreementReference")
	if note := r.val(n, "Note"); note != "" {
		inv.Notes = []invoice.Note{{Content: note}}
	}
	r.currencies(n)

	inv.Seller = r.party(find(n, "AccountingSupplierParty", "Party"), roleSeller)
	if p := find(n, "SellerSupplierParty", "Party"); p != nil {
		cz.SellerSupplier = ptr(r.party(p, roleOther))
	}
	if p := find(n, "AccountingCustomerParty", "Party"); p != nil {
		inv.Buyer = r.party(p, roleBuyer)
	}
	if a := r.node(n, "AnonymousCustomerParty"); a != nil {
		cz.AnonymousCustomer = &invoice.CzechiaAnonymousCustomer{ID: r.val(a, "ID"), IDScheme: r.val(a, "IDScheme")}
	}
	if p := find(n, "BuyerCustomerParty", "Party"); p != nil {
		cz.BuyerCustomer = ptr(r.party(p, roleOther))
	}
	r.orders(find(n, "OrderReferences"))
	r.deliveryNotes(find(n, "DeliveryNoteReferences"))
	r.originalDocuments(find(n, "OriginalDocumentReferences"))
	r.contracts(find(n, "ContractReferences"))
	if p := find(n, "Delivery", "Party"); p != nil {
		inv.ShipTo = ptr(r.party(p, roleDelivery))
	}
	lines := children(find(n, "InvoiceLines"), "InvoiceLine")
	r.vatNotes = make([]string, len(lines))
	for i, l := range lines {
		r.line(l, i)
	}
	r.deposits(n)
	r.taxes(find(n, "TaxTotal"))
	r.totals(find(n, "LegalMonetaryTotal"))
	r.payments(find(n, "PaymentMeans"))
	r.supplements(find(n, "SupplementsList"))
	r.vatNotesToBreakdowns()
}

// currencies reads the currencies and the exchange rate of the invoice.
func (r *reader) currencies(n *xmltree.Node) {
	inv, cz := r.inv, r.cz
	local := r.val(n, "LocalCurrencyCode")
	foreign := r.val(n, "ForeignCurrencyCode")
	curr, ref := r.dec(n, "CurrRate"), r.dec(n, "RefCurrRate")
	r.conv = rates{foreign: foreign != "", curr: one, ref: one}
	if curr.IsSet() && !curr.IsZero() {
		r.conv.curr = curr
	}
	if ref.IsSet() && !ref.IsZero() {
		r.conv.ref = ref
	}
	if !r.conv.foreign {
		inv.Currency = local
		if curr.IsSet() && !curr.Equal(one) || ref.IsSet() && !ref.Equal(one) {
			cz.CurrRate, cz.RefCurrRate = curr, ref
		}
		return
	}
	inv.Currency, inv.TaxCurrency = foreign, local
	rate := curr
	if ref.IsSet() && !ref.Equal(one) {
		cz.CurrRate, cz.RefCurrRate = curr, ref
		rate = trim(r.conv.curr.Div(r.conv.ref, 10))
	}
	inv.CurrencyExchange = &invoice.CurrencyExchange{SourceCurrency: foreign, TargetCurrency: local, Rate: rate}
}

// The roles of the parties, for the fields their data goes to.
const (
	roleSeller   = iota // AccountingSupplierParty
	roleBuyer           // AccountingCustomerParty
	roleDelivery        // Delivery
	roleOther           // SellerSupplierParty, BuyerCustomerParty
)

// party reads a party (PartyType).
func (r *reader) party(n *xmltree.Node, role int) invoice.Party {
	var p invoice.Party
	if n == nil {
		return p
	}
	c := &invoice.CzechiaParty{}
	id := find(n, "PartyIdentification")
	c.UserID = r.val(id, "UserID")
	c.CatalogFirmID = r.val(id, "CatalogFirmIdentification")
	if v := r.val(id, "ID"); v != "" {
		if role == roleDelivery {
			p.IDs = []invoice.Identifier{{ID: v}}
		} else {
			p.LegalRegistration.ID = v
		}
	}
	p.Name = r.val(n, "PartyName", "Name")
	if a := find(n, "PostalAddress"); a != nil {
		street, number := r.val(a, "StreetName"), r.val(a, "BuildingNumber")
		p.Address.Line1 = strings.TrimSpace(street + " " + number)
		c.BuildingNumber = number
		p.Address.City = r.val(a, "CityName")
		p.Address.PostCode = r.val(a, "PostalZone")
		p.Address.CountryCode = r.val(a, "Country", "IdentificationCode")
		c.CountryName = r.val(a, "Country", "Name")
	}
	for _, t := range children(n, "PartyTaxScheme") {
		r.use(t)
		id, scheme := r.val(t, "CompanyID"), r.val(t, "TaxScheme")
		switch {
		case id == "":
		case scheme == "VAT" && p.VATID == "" && role != roleDelivery:
			p.VATID = id
		case scheme == "TIN" && role == roleSeller && p.TaxRegistrationID == "":
			p.TaxRegistrationID = id
		default:
			c.TaxSchemes = append(c.TaxSchemes, invoice.CzechiaTaxScheme{CompanyID: id, TaxScheme: scheme})
		}
	}
	if reg := r.node(n, "RegisterIdentification"); reg != nil {
		rg := invoice.CzechiaRegister{
			KeptAt: r.val(reg, "RegisterKeptAt"), FileRef: r.val(reg, "RegisterFileRef"),
			Date: r.date(reg, "RegisterDate"),
		}
		if pre := r.val(reg, "Preformatted"); role == roleSeller {
			p.Description = pre
		} else {
			rg.Preformatted = pre
		}
		if rg != (invoice.CzechiaRegister{}) {
			c.Register = &rg
		}
	}
	if ct := r.node(n, "Contact"); ct != nil {
		contact := invoice.Contact{PersonName: r.val(ct, "Name"), Phone: r.val(ct, "Telephone"), Email: r.val(ct, "ElectronicMail")}
		if contact != (invoice.Contact{}) {
			p.Contact = &contact
		}
	}
	if !isZero(c) {
		p.Czechia = c
	}
	r.keep(n, &p.Extensions)
	return p
}

func ptr[T any](v T) *T { return &v }

// orders reads the orders of the invoice (OrderReferences).
func (r *reader) orders(n *xmltree.Node) {
	var out []invoice.CzechiaOrder
	for i, o := range children(n, "OrderReference") {
		r.use(o)
		ord := invoice.CzechiaOrder{
			SalesOrderID: r.val(o, "SalesOrderID"), ExternalOrderID: r.val(o, "ExternalOrderID"),
			IssueDate: r.date(o, "IssueDate"), ExternalOrderIssueDate: r.date(o, "ExternalOrderIssueDate"),
			UUID: r.val(o, "UUID"), ISDSID: r.val(o, "ISDS_ID"), FileReference: r.val(o, "FileReference"),
			ReferenceNumber: r.val(o, "ReferenceNumber"), RefID: r.readAttr(o, "id"),
		}
		if i == 0 {
			r.inv.SalesOrderReference, r.inv.PurchaseOrderReference = ord.SalesOrderID, ord.ExternalOrderID
			ord.SalesOrderID, ord.ExternalOrderID = "", ""
		}
		out = append(out, ord)
	}
	r.cz.Orders = trimZero(out)
}

// deliveryNotes reads the delivery notes of the invoice
// (DeliveryNoteReferences).
func (r *reader) deliveryNotes(n *xmltree.Node) {
	var out []invoice.CzechiaDocument
	for i, d := range children(n, "DeliveryNoteReference") {
		doc := r.reference(d)
		if i == 0 {
			r.inv.DespatchAdviceReference, doc.ID = doc.ID, ""
		}
		out = append(out, doc)
	}
	r.cz.DeliveryNotes = trimZero(out)
}

// originalDocuments reads the documents that the invoice corrects
// (OriginalDocumentReferences): the preceding invoices (BG-3).
func (r *reader) originalDocuments(n *xmltree.Node) {
	var out []invoice.CzechiaDocument
	for _, d := range children(n, "OriginalDocumentReference") {
		doc := r.reference(d)
		r.inv.PrecedingInvoices = append(r.inv.PrecedingInvoices, invoice.DocumentReference{ID: doc.ID, IssueDate: doc.IssueDate})
		doc.ID, doc.IssueDate = "", invoice.Date{}
		out = append(out, doc)
	}
	r.cz.OriginalDocuments = trimZero(out)
}

// reference reads a reference to a document (DeliveryNoteReference,
// OriginalDocumentReference).
func (r *reader) reference(n *xmltree.Node) invoice.CzechiaDocument {
	r.use(n)
	return invoice.CzechiaDocument{
		ID: r.val(n, "ID"), IssueDate: r.date(n, "IssueDate"), UUID: r.val(n, "UUID"), RefID: r.readAttr(n, "id"),
	}
}

// contracts reads the contracts of the invoice (ContractReferences).
func (r *reader) contracts(n *xmltree.Node) {
	var out []invoice.CzechiaContract
	for i, c := range children(n, "ContractReference") {
		r.use(c)
		ct := invoice.CzechiaContract{
			ID: r.val(c, "ID"), UUID: r.val(c, "UUID"), IssueDate: r.date(c, "IssueDate"),
			LastValidDate: r.date(c, "LastValidDate"), ISDSID: r.val(c, "ISDS_ID"),
			FileReference: r.val(c, "FileReference"), ReferenceNumber: r.val(c, "ReferenceNumber"),
			RefID: r.readAttr(c, "id"),
		}
		if u := r.node(c, "LastValidDateUnbounded"); u != nil {
			ct.Unbounded = true
		}
		if i == 0 {
			r.inv.ContractReference, ct.ID = ct.ID, ""
		}
		out = append(out, ct)
	}
	r.cz.Contracts = trimZero(out)
}

// trimZero drops the zero values at the end of s, and returns nil when
// they all are.
func trimZero[T any](s []T) []T {
	for len(s) > 0 && reflect.ValueOf(s[len(s)-1]).IsZero() {
		s = s[:len(s)-1]
	}
	if len(s) == 0 {
		return nil
	}
	return s
}

// line reads an invoice line (InvoiceLine), the i-th.
func (r *reader) line(n *xmltree.Node, i int) {
	var l invoice.Line
	c := &invoice.CzechiaLine{}
	l.ID = r.val(n, "ID")
	if o := r.node(n, "OrderReference"); o != nil {
		c.OrderRef = r.readAttr(o, "ref")
		l.OrderLineReference = r.val(o, "LineID")
	}
	c.DeliveryNote = r.lineReference(r.node(n, "DeliveryNoteReference"), "LineID")
	c.OriginalDocument = r.lineReference(r.node(n, "OriginalDocumentReference"), "LineID")
	c.Contract = r.lineReference(r.node(n, "ContractReference"), "ParagraphID")
	c.EgovClassifier = r.val(n, "EgovClassifier")
	if q := r.node(n, "InvoicedQuantity"); q != nil {
		l.Quantity = r.parseDec(q)
		l.UnitCode = r.readAttr(q, "unitCode")
	}

	// The VAT category, from which the amounts with VAT derive.
	tc := find(n, "ClassifiedTaxCategory")
	rate := r.dec(tc, "Percent")
	if m := r.val(tc, "VATCalculationMethod"); m != "0" {
		c.CalculationMethod = m
	}
	applicable := r.applicable
	if v, ok := r.flag(tc, "VATApplicable"); ok && !v {
		applicable = false
	}
	c.ReverseCharge = r.reverseCharge(r.node(tc, "LocalReverseCharge"))
	l.VATCategoryCode = category(applicable, c.ReverseCharge != nil, rate)
	if l.VATCategoryCode != "O" {
		l.VATRate = rate
	}

	net, localNet := r.pair(n, "LineExtensionAmount")
	l.NetAmount = net
	c.LocalNetAmount = r.localIf(localNet, net)
	c.AmountBeforeDiscount = r.dec(n, "LineExtensionAmountBeforeDiscount")
	incl, localIncl := r.pair(n, "LineExtensionAmountTaxInclusive")
	c.TaxInclusiveAmount = differs(incl, withVAT(net, l.VATRate))
	c.LocalTaxInclusiveAmount = r.localIf(localIncl, incl)
	c.TaxInclusiveAmountBeforeDiscount = r.dec(n, "LineExtensionAmountTaxInclusiveBeforeDiscount")
	tax := r.dec(n, "LineExtensionTaxAmount")
	if r.conv.foreign {
		c.TaxAmount = differs(tax, sub(localIncl, localNet))
	} else {
		c.TaxAmount = differs(tax, sub(incl, net))
	}
	price := r.dec(n, "UnitPrice")
	if r.conv.foreign {
		l.NetPrice = unitPrice(net, l.Quantity)
		c.LocalUnitPrice = differs(price, r.conv.localPrice(l.NetPrice))
	} else {
		l.NetPrice = price
	}
	c.UnitPriceTaxInclusive = differs(r.dec(n, "UnitPriceTaxInclusive"), priceWithVAT(price, l.VATRate))
	if tc != nil {
		r.use(tc)
	}

	l.Note = r.val(n, "Note")
	r.vatNotes[i] = r.val(n, "VATNote")
	if it := r.node(n, "Item"); it != nil {
		l.Item.Name = r.val(it, "Description")
		if id := r.val(it, "CatalogueItemIdentification", "ID"); id != "" {
			l.Item.GlobalID = invoice.Identifier{ID: id, Scheme: "0160"}
		}
		l.Item.SellerID = r.val(it, "SellersItemIdentification", "ID")
		c.SecondarySellerID = r.val(it, "SecondarySellersItemIdentification", "ID")
		c.TertiarySellerID = r.val(it, "TertiarySellersItemIdentification", "ID")
		l.Item.BuyerID = r.val(it, "BuyersItemIdentification", "ID")
		for _, b := range children(r.node(it, "StoreBatches"), "StoreBatch") {
			r.use(b)
			sb := invoice.CzechiaStoreBatch{
				Name: r.val(b, "Name"), Note: r.val(b, "Note"), ExpirationDate: r.date(b, "ExpirationDate"),
				Specification: r.val(b, "Specification"), BatchOrSerialNumber: r.val(b, "BatchOrSerialNumber"),
				SealSeriesID: r.val(b, "SealSeriesID"),
			}
			if q := r.node(b, "Quantity"); q != nil {
				sb.Quantity = r.parseDec(q)
				sb.UnitCode = r.readAttr(q, "unitCode")
			}
			c.StoreBatches = append(c.StoreBatches, sb)
		}
	}
	if !isZero(c) {
		l.Czechia = c
	}
	r.keep(n, &l.Extensions)
	r.inv.Lines = append(r.inv.Lines, l)
}

// sub returns a-b, absent when a is absent.
func sub(a, b invoice.Decimal) invoice.Decimal {
	if !a.IsSet() {
		return a
	}
	return trim(a.Sub(zero(b)))
}

// lineReference reads the reference of a line to a document of the
// invoice, whose line is the child line.
func (r *reader) lineReference(n *xmltree.Node, line string) *invoice.CzechiaLineReference {
	if n == nil {
		return nil
	}
	ref := invoice.CzechiaLineReference{Ref: r.readAttr(n, "ref"), LineID: r.val(n, line)}
	if ref == (invoice.CzechiaLineReference{}) {
		return nil
	}
	return &ref
}

// reverseCharge reads the domestic reverse charge of an amount
// (LocalReverseCharge).
func (r *reader) reverseCharge(n *xmltree.Node) *invoice.CzechiaReverseCharge {
	if n == nil {
		return nil
	}
	rc := &invoice.CzechiaReverseCharge{Code: r.val(n, "LocalReverseChargeCode")}
	if q := r.node(n, "LocalReverseChargeQuantity"); q != nil {
		rc.Quantity = r.parseDec(q)
		rc.UnitCode = r.readAttr(q, "unitCode")
	}
	return rc
}

// taxCategory reads the VAT category of an advance (ClassifiedTaxCategory).
func (r *reader) taxCategory(n *xmltree.Node) invoice.CzechiaTaxCategory {
	tc := invoice.CzechiaTaxCategory{Rate: r.dec(n, "Percent"), CalculationMethod: r.val(n, "VATCalculationMethod")}
	if v, ok := r.flag(n, "VATApplicable"); ok && !v {
		tc.NotApplicable = true
	}
	tc.ReverseCharge = r.reverseCharge(r.node(n, "LocalReverseCharge"))
	return tc
}

// deposits reads the advances that the invoice deducts (NonTaxedDeposits,
// TaxedDeposits).
func (r *reader) deposits(n *xmltree.Node) {
	for _, d := range children(find(n, "NonTaxedDeposits"), "NonTaxedDeposit") {
		r.use(d)
		dep := invoice.CzechiaDeposit{ID: r.val(d, "ID"), VariableSymbol: r.val(d, "VariableSymbol")}
		var local invoice.Decimal
		dep.Amount, local = r.pair(d, "DepositAmount")
		dep.LocalAmount = r.localIf(local, dep.Amount)
		r.cz.NonTaxedDeposits = append(r.cz.NonTaxedDeposits, dep)
	}
	for _, d := range children(find(n, "TaxedDeposits"), "TaxedDeposit") {
		r.use(d)
		dep := invoice.CzechiaTaxedDeposit{ID: r.val(d, "ID"), VariableSymbol: r.val(d, "VariableSymbol")}
		var local invoice.Decimal
		dep.TaxableAmount, local = r.pair(d, "TaxableDepositAmount")
		dep.LocalTaxableAmount = r.localIf(local, dep.TaxableAmount)
		dep.TaxInclusiveAmount, local = r.pair(d, "TaxInclusiveDepositAmount")
		dep.LocalTaxInclusiveAmount = r.localIf(local, dep.TaxInclusiveAmount)
		dep.Category = r.taxCategory(r.node(d, "ClassifiedTaxCategory"))
		r.cz.TaxedDeposits = append(r.cz.TaxedDeposits, dep)
	}
}

// taxes reads the VAT breakdown (TaxTotal).
func (r *reader) taxes(n *xmltree.Node) {
	if n == nil {
		return
	}
	inv := r.inv
	var total, totalLocal, due, dueLocal invoice.Decimal
	for _, s := range children(n, "TaxSubTotal") {
		r.use(s)
		var b invoice.VATBreakdown
		c := &invoice.CzechiaVAT{}
		tc := find(s, "TaxCategory")
		rate := r.dec(tc, "Percent")
		c.TaxScheme = r.val(tc, "TaxScheme")
		applicable := r.applicable
		if v, ok := r.flag(tc, "VATApplicable"); ok && !v {
			applicable = false
		}
		reverse, _ := r.flag(tc, "LocalReverseChargeFlag")
		b.CategoryCode = category(applicable, reverse, rate)
		if b.CategoryCode != "O" {
			b.Rate = rate
		}
		var local, localTax, localIncl invoice.Decimal
		b.TaxableAmount, local = r.pair(s, "TaxableAmount")
		c.LocalTaxableAmount = r.localIf(local, b.TaxableAmount)
		b.TaxAmount, localTax = r.pair(s, "TaxAmount")
		c.LocalTaxAmount = r.localIf(localTax, b.TaxAmount)
		var incl invoice.Decimal
		incl, localIncl = r.pair(s, "TaxInclusiveAmount")
		c.TaxInclusiveAmount = differs(incl, sum(b.TaxableAmount, b.TaxAmount))
		c.LocalTaxInclusiveAmount = r.localIf(localIncl, incl)

		var claimed [3]invoice.Decimal
		var claimedLocal [3]invoice.Decimal
		for k, name := range []string{"AlreadyClaimedTaxableAmount", "AlreadyClaimedTaxAmount", "AlreadyClaimedTaxInclusiveAmount"} {
			claimed[k], claimedLocal[k] = r.pair(s, name)
		}
		c.AlreadyClaimedTaxableAmount = nonZero(claimed[0])
		c.AlreadyClaimedTaxAmount = nonZero(claimed[1])
		c.AlreadyClaimedTaxInclusiveAmount = nonZero(claimed[2])
		c.LocalAlreadyClaimedTaxableAmount = r.localIf(claimedLocal[0], claimed[0])
		c.LocalAlreadyClaimedTaxAmount = r.localIf(claimedLocal[1], claimed[1])
		c.LocalAlreadyClaimedTaxInclusiveAmount = r.localIf(claimedLocal[2], claimed[2])
		if !r.conv.foreign {
			local, localTax, localIncl = b.TaxableAmount, b.TaxAmount, incl
		}
		r.checkPair(s, "DifferenceTaxableAmount", sub(b.TaxableAmount, claimed[0]), sub(local, claimedLocal[0]))
		r.checkPair(s, "DifferenceTaxAmount", sub(b.TaxAmount, claimed[1]), sub(localTax, claimedLocal[1]))
		r.checkPair(s, "DifferenceTaxInclusiveAmount", sub(incl, claimed[2]), sub(localIncl, claimedLocal[2]))
		if tc != nil {
			r.use(tc)
		}

		total = sum(total, b.TaxAmount)
		totalLocal = sum(totalLocal, localTax)
		due = sum(due, sub(b.TaxAmount, claimed[1]))
		dueLocal = sum(dueLocal, sub(localTax, claimedLocal[1]))
		if !isZero(c) {
			b.Czechia = c
		}
		r.keep(s, &b.Extensions)
		inv.VATBreakdown = append(inv.VATBreakdown, b)
	}
	inv.Totals.TaxTotal = total
	if r.conv.foreign {
		inv.Totals.TaxTotalInTaxCurrency = totalLocal
	}
	r.checkPair(n, "TaxAmount", zero(due), zero(dueLocal))
	r.use(n)
}

// nonZero returns d, or an absent value when it is zero.
func nonZero(d invoice.Decimal) invoice.Decimal {
	if d.IsZero() {
		return invoice.Decimal{}
	}
	return d
}

// totals reads the totals of the invoice (LegalMonetaryTotal).
func (r *reader) totals(n *xmltree.Node) {
	inv, cz := r.inv, r.cz
	t := &inv.Totals
	for i := range inv.Lines {
		t.LineTotal = sum(t.LineTotal, inv.Lines[i].NetAmount)
	}
	if n == nil {
		return
	}
	var local [7]invoice.Decimal
	t.TaxBasisTotal, local[0] = r.pair(n, "TaxExclusiveAmount")
	t.GrandTotal, local[1] = r.pair(n, "TaxInclusiveAmount")
	var claimedExcl, claimedIncl invoice.Decimal
	claimedExcl, local[2] = r.pair(n, "AlreadyClaimedTaxExclusiveAmount")
	claimedIncl, local[3] = r.pair(n, "AlreadyClaimedTaxInclusiveAmount")
	cz.AlreadyClaimedTaxExclusiveAmount = nonZero(claimedExcl)
	cz.AlreadyClaimedTaxInclusiveAmount = nonZero(claimedIncl)
	t.RoundingAmount, local[4] = r.pair(n, "PayableRoundingAmount")
	var paid invoice.Decimal
	paid, local[5] = r.pair(n, "PaidDepositsAmount")
	t.DuePayable, local[6] = r.pair(n, "PayableAmount")
	if !claimedIncl.IsZero() || !paid.IsZero() {
		t.PaidAmount = zero(claimedIncl).Sub(zero(paid))
	}
	cz.LocalTaxExclusiveAmount = r.localIf(local[0], t.TaxBasisTotal)
	cz.LocalTaxInclusiveAmount = r.localIf(local[1], t.GrandTotal)
	cz.LocalAlreadyClaimedTaxExclusiveAmount = r.localIf(local[2], claimedExcl)
	cz.LocalAlreadyClaimedTaxInclusiveAmount = r.localIf(local[3], claimedIncl)
	cz.LocalPayableRoundingAmount = r.localIf(local[4], t.RoundingAmount)
	cz.LocalPaidDepositsAmount = r.localIf(local[5], paid)
	cz.LocalPayableAmount = r.localIf(local[6], t.DuePayable)
	if !r.conv.foreign {
		local[0], local[1], local[2], local[3] = t.TaxBasisTotal, t.GrandTotal, claimedExcl, claimedIncl
	}
	r.checkPair(n, "DifferenceTaxExclusiveAmount", sub(t.TaxBasisTotal, claimedExcl), sub(local[0], local[2]))
	r.checkPair(n, "DifferenceTaxInclusiveAmount", sub(t.GrandTotal, claimedIncl), sub(local[1], local[3]))
	r.use(n)
}

// payments reads the payments of the invoice (PaymentMeans).
func (r *reader) payments(n *xmltree.Node) {
	if n == nil {
		return
	}
	inv, cz := r.inv, r.cz
	pays := children(n, "Payment")
	dueLocal := inv.Totals.DuePayable
	if r.conv.foreign {
		dueLocal = cz.LocalPayableAmount
		if !dueLocal.IsSet() {
			dueLocal = r.conv.local(inv.Totals.DuePayable)
		}
	}
	for _, p := range pays {
		pm := invoice.PaymentMeans{TypeCode: r.val(p, "PaymentMeansCode")}
		c := &invoice.CzechiaPayment{PartialPayment: r.readAttr(p, "partialPayment")}
		amount := r.dec(p, "PaidAmount")
		if len(pays) > 1 {
			c.Amount = amount
		} else {
			c.Amount = differs(amount, dueLocal)
		}
		if d := r.node(p, "Details"); d != nil {
			c.DocumentID = r.val(d, "DocumentID")
			c.IssueDate = r.date(d, "IssueDate")
			if due := r.date(d, "PaymentDueDate"); !due.IsZero() {
				if len(inv.PaymentTerms) == 0 {
					inv.PaymentTerms = []invoice.PaymentTerms{{DueDate: due}}
				} else if due != inv.PaymentTerms[0].DueDate {
					c.DueDate = due
				}
			}
			pm.PayeeProprietaryID = r.val(d, "ID")
			c.BankCode = r.val(d, "BankCode")
			c.BankName = r.val(d, "Name")
			pm.PayeeIBAN = r.val(d, "IBAN")
			pm.PayeeBIC = r.val(d, "BIC")
			if vs := r.val(d, "VariableSymbol"); vs != "" {
				if inv.RemittanceInformation == "" {
					inv.RemittanceInformation = vs
				} else if vs != inv.RemittanceInformation {
					c.VariableSymbol = vs
				}
			}
			c.ConstantSymbol = r.val(d, "ConstantSymbol")
			c.SpecificSymbol = r.val(d, "SpecificSymbol")
		}
		if !isZero(c) {
			pm.Czechia = c
		}
		r.keep(p, &pm.Extensions)
		inv.PaymentMeans = append(inv.PaymentMeans, pm)
	}
	for _, a := range children(find(n, "AlternateBankAccounts"), "AlternateBankAccount") {
		r.use(a)
		cz.AlternateBankAccounts = append(cz.AlternateBankAccounts, invoice.CzechiaBankAccount{
			ID: r.val(a, "ID"), BankCode: r.val(a, "BankCode"), Name: r.val(a, "Name"),
			IBAN: r.val(a, "IBAN"), BIC: r.val(a, "BIC"),
		})
	}
	r.use(n)
}

// supplements reads the attachments of the invoice (SupplementsList): their
// files are in the package .isdocx (see ParseArchive).
func (r *reader) supplements(n *xmltree.Node) {
	for _, s := range children(n, "Supplement") {
		name := r.val(s, "Filename")
		d := invoice.AdditionalDocument{ID: name, AttachmentFilename: name}
		c := &invoice.CzechiaAttachment{
			DigestMethod: r.readAttr(r.node(s, "DigestMethod"), "Algorithm"),
			DigestValue:  r.val(s, "DigestValue"),
		}
		switch v, _ := s.LookupAttr("preview"); strings.TrimSpace(v) {
		case "true", "1":
			c.Preview = true
			r.readAttr(s, "preview")
		case "false", "0":
			r.readAttr(s, "preview")
		}
		if !isZero(c) {
			d.Czechia = c
		}
		r.keep(s, &d.Extensions)
		r.inv.AdditionalDocuments = append(r.inv.AdditionalDocuments, d)
	}
	if n != nil {
		r.use(n)
	}
}

// vatNotesToBreakdowns gives the VAT notes of the lines (VATNote) to the
// VAT breakdowns: the first note of the lines of a breakdown whose category
// is not S is its exemption reason (BT-120); a line whose note is not that
// reason keeps it in its national block.
func (r *reader) vatNotesToBreakdowns() {
	inv := r.inv
	for i, note := range r.vatNotes {
		if note == "" {
			continue
		}
		l := &inv.Lines[i]
		b := breakdownOf(inv, l)
		if b != nil && b.CategoryCode != "S" && b.ExemptionReason == "" {
			b.ExemptionReason = note
		}
		if b == nil || b.ExemptionReason != note {
			if l.Czechia == nil {
				l.Czechia = &invoice.CzechiaLine{}
			}
			l.Czechia.VATNote = note
		}
	}
}

// breakdownOf returns the VAT breakdown of the category and the rate of the
// line l, or nil.
func breakdownOf(inv *invoice.Invoice, l *invoice.Line) *invoice.VATBreakdown {
	for i := range inv.VATBreakdown {
		b := &inv.VATBreakdown[i]
		if b.CategoryCode == l.VATCategoryCode && b.Rate.Equal(l.VATRate) && b.Rate.IsSet() == l.VATRate.IsSet() {
			return b
		}
	}
	return nil
}

func isZero[T any](v *T) bool { return reflect.ValueOf(v).Elem().IsZero() }
