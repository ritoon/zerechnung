package eslog

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// Namespace is the namespace of the elements of an e-SLOG 2.0 invoice.
const Namespace = "urn:eslog:2.00"

// ErrNotESLOG is returned (wrapped) by Parse when the document is
// well-formed XML but not an e-SLOG 2.0 invoice: its root element is not
// Invoice in the namespace urn:eslog:2.00.
var ErrNotESLOG = errors.New("eslog: not an e-SLOG 2.0 invoice (root element Invoice in namespace urn:eslog:2.00)")

// Issue is a value that could not be read: a malformed amount, rate,
// quantity or date. The corresponding field of the invoice is left empty.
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
			return "eslog: " + e.Issues[0].Message
		}
		return "eslog: unreadable value at " + e.Issues[0].String()
	}
	return "eslog: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// IsESLOG reports whether root is the root element of an e-SLOG 2.0
// invoice: Invoice in the namespace urn:eslog:2.00.
func IsESLOG(root *xmltree.Node) bool {
	return root != nil && root.Name == "Invoice" && root.Space == Namespace
}

// Parse reads an e-SLOG 2.0 invoice.
//
// It fails, with a nil invoice, only when data is not well-formed XML or its
// root is not Invoice in the namespace urn:eslog:2.00 (the error then wraps
// ErrNotESLOG). When some values cannot be read, Parse returns the invoice
// with the corresponding fields empty and an *IssuesError listing them.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as annex A of
// part 2 of the documentation of e-SLOG 2.0 maps it and the documentation of
// the package describes it, and the national extensions to the national
// blocks of the model (see invoice.Slovenia). The invoice has the EN 16931
// profile (invoice.ProfileEN16931).
//
// Nothing is dropped, except the values that Marshal writes the same way
// (the message type of the message header, INVOIC D 01B UN, the reference
// of the message when it is the invoice number cut to 14 characters, the
// section control D and the attribute Id="data" of M_INVOIC): the segments
// and groups that the model does not carry, those whose qualifier it does
// not know, those that repeat a value already read, and the elements that
// the segments read do not use, are kept as extensions (see
// invoice.Extension), in the Extensions field of the value that encloses
// them (the invoice, a party, a line, an allowance or charge, a VAT
// breakdown, a note), with paths made of the names of the elements relative
// to the element of that value ("M_INVOIC/G_SG1" for the invoice, "S_NAD"
// for a party). Invoice.Unmodeled lists them. The signature of the invoice
// (ds:Signature) is kept that way.
func Parse(data []byte) (*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("eslog: %w", err)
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

// ParseTree reads an e-SLOG 2.0 invoice from an already parsed tree (see
// Parse). If root is not an e-SLOG 2.0 invoice, it returns no invoice and a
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
	r := &reader{inv: inv, sl: &invoice.Slovenia{}, state: map[*xmltree.Node]uint8{}}
	if msg := find(root, "M_INVOIC"); msg != nil {
		r.msg = msg
		r.message(msg)
		r.finish()
	}
	r.rest(root, &inv.Extensions, "")
	if !isZero(r.sl) {
		inv.Slovenia = r.sl
	}
	return inv, r.issues
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotESLOG
	case IsESLOG(root):
		return nil
	case root.Name == "Invoice":
		return fmt.Errorf("%w: root element <%s> in namespace %q", ErrNotESLOG, root.Name, root.Space)
	}
	return fmt.Errorf("%w: root element is <%s>", ErrNotESLOG, root.Name)
}

// The states of the nodes of the document (reader.state).
const (
	used    uint8 = 1 << iota // the value of the element is read
	touched                   // the value of a descendant is read
	done                      // the element is the element of a value whose extensions are kept
)

// reader maps an e-SLOG 2.0 invoice to the model.
//
// Every element of the document is either read into a field of the model
// or kept as an extension. The functions that read a segment or a group
// look at its qualifiers with peek, and read the elements it takes with val,
// dec or date, which mark them as read (used) and their ancestors as
// touched. rest then keeps what was not read: the elements neither read nor
// touched, whole, and the content of the touched ones that was not read.
// The groups whose value has an Extensions field of its own (a party, a
// line…) are kept by rest into that field as soon as they are read, and
// marked done for the rest of the invoice.
type reader struct {
	issues []Issue
	state  map[*xmltree.Node]uint8
	buf    []byte

	inv *invoice.Invoice
	sl  *invoice.Slovenia
	msg *xmltree.Node // M_INVOIC

	msgRef string          // S_UNH/D_0062
	pmd    *xmltree.Node   // S_FTX PMD, read by finish
	agm    []*xmltree.Node // S_FTX AGM, read by finish
	seen   map[string]bool // the segments and groups read once
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// once reports whether the value key is read for the first time, and marks
// it read.
func (r *reader) once(key string) bool {
	if r.seen[key] {
		return false
	}
	if r.seen == nil {
		r.seen = map[string]bool{}
	}
	r.seen[key] = true
	return true
}

// find returns the descendant of n that path names, each element the first
// child of its name in the e-SLOG namespace, or nil.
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

// children returns the children of n of the given name in the e-SLOG
// namespace.
func children(n *xmltree.Node, name string) []*xmltree.Node {
	var out []*xmltree.Node
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Name == name && c.Space == Namespace {
			out = append(out, c)
		}
	}
	return out
}

// peek returns the trimmed text of the element that path names below n,
// without marking it read: to look at a qualifier before taking a segment.
func peek(n *xmltree.Node, path ...string) string {
	if c := find(n, path...); c != nil {
		return strings.TrimSpace(c.Text)
	}
	return ""
}

// use marks n read, and its ancestors touched.
func (r *reader) use(n *xmltree.Node) {
	r.state[n] |= used
	for p := n.Parent; p != nil && r.state[p]&touched == 0; p = p.Parent {
		r.state[p] |= touched
	}
}

// val reads the text of the element that path names below n: "" when it is
// absent.
func (r *reader) val(n *xmltree.Node, path ...string) string {
	c := find(n, path...)
	if c == nil {
		return ""
	}
	r.use(c)
	return strings.TrimSpace(c.Text)
}

// dec reads an amount, a rate or a quantity (xs:decimal).
func (r *reader) dec(n *xmltree.Node, path ...string) invoice.Decimal {
	c := find(n, path...)
	if c == nil {
		return invoice.Decimal{}
	}
	r.use(c)
	s := strings.TrimSpace(c.Text)
	if s == "" {
		return invoice.Decimal{}
	}
	d, err := invoice.ParseDecimal(s)
	if err != nil {
		r.issue(c, err.Error())
		return invoice.Decimal{}
	}
	return d
}

// date reads a date (xs:date, 2006-01-02).
func (r *reader) date(n *xmltree.Node, path ...string) invoice.Date {
	c := find(n, path...)
	if c == nil {
		return invoice.Date{}
	}
	r.use(c)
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

// text reads the free text of the segment FTX n (C_C108): its lines,
// D_4440 to D_4440_5, joined as joinLines does.
func (r *reader) text(n *xmltree.Node) string {
	for _, name := range ftxNames {
		if c := find(n, "C_C108", name); c != nil {
			r.use(c)
		}
	}
	return joinLines(ftxLines(n))
}

// rest keeps as extensions in *ext what was not read of the content of n,
// whose path relative to the element of the value that holds the
// extensions is base: the children neither read nor touched, whole, the
// attributes of the others and, inside the touched ones, what was not read.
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
		for _, a := range c.Attrs {
			if a.Prefix != "" || c == r.msg && a.Name == "Id" && a.Value == "data" {
				continue
			}
			at := name
			if k := count[c.Space+" "+c.Name]; k > 1 {
				at += "[" + strconv.Itoa(k) + "]"
			}
			*ext = append(*ext, invoice.Extension{Path: join(base, at), Attr: a.Name, Value: a.Value})
		}
		r.rest(c, ext, join(base, name))
	}
}

// keep keeps what was not read of the group n into *ext, the extensions of
// the value read from n, and marks n done.
func (r *reader) keep(n *xmltree.Node, ext *[]invoice.Extension) {
	for _, a := range n.Attrs {
		if a.Prefix == "" {
			*ext = append(*ext, invoice.Extension{Attr: a.Name, Value: a.Value})
		}
	}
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
// e-SLOG namespace and has one.
func qname(n *xmltree.Node) string {
	if n.Prefix != "" && n.Space != Namespace {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// appendElement appends n serialized as XML: the elements of the e-SLOG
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

// message reads the message M_INVOIC.
func (r *reader) message(n *xmltree.Node) {
	for _, c := range n.Children {
		if c.Space != Namespace {
			continue
		}
		switch c.Name {
		case "S_UNH":
			if r.once("UNH") {
				r.header(c)
			}
		case "S_BGM":
			if r.once("BGM") {
				r.inv.TypeCode = r.val(c, "C_C002", "D_1001")
				r.inv.Number = r.val(c, "C_C106", "D_1004")
			}
		case "S_DTM":
			r.dtm(c)
		case "S_FTX":
			r.ftx(c)
		case "G_SG1":
			r.reference(c)
		case "G_SG2":
			r.party(c)
		case "G_SG7":
			r.currency(c)
		case "G_SG8":
			r.paymentTerms(c)
		case "G_SG16":
			if k := peek(c, "S_ALC", "D_5463"); k == "A" || k == "C" {
				ac := r.charge(c, k == "C", "G_SG19", "G_SG20", "G_SG22")
				r.inv.AllowancesCharges = append(r.inv.AllowancesCharges, ac)
			}
		case "G_SG26":
			r.line(c)
		case "S_UNS":
			if peek(c, "D_0081") == "D" && r.once("UNS") {
				r.val(c, "D_0081")
			}
		case "G_SG50":
			r.total(c)
		case "G_SG52":
			r.tax(c)
		}
	}
}

// header reads the message header S_UNH: the reference of the message, and
// its type when it is the one Marshal writes (INVOIC D 01B UN).
func (r *reader) header(n *xmltree.Node) {
	r.msgRef = r.val(n, "D_0062")
	if t := find(n, "C_S009"); t != nil && peek(t, "D_0065") == "INVOIC" && peek(t, "D_0052") == "D" &&
		peek(t, "D_0054") == "01B" && peek(t, "D_0051") == "UN" {
		for _, name := range [...]string{"D_0065", "D_0052", "D_0054", "D_0051"} {
			r.val(t, name)
		}
	}
}

// taxPointCodes maps the qualifiers of the S_DTM without date that give the
// VAT point date code (BT-8, UNTDID 2005) to the codes of the model.
var taxPointCodes = map[string]string{
	"3":   invoice.TaxPointInvoiceDate,
	"35":  invoice.TaxPointDeliveryDate,
	"432": invoice.TaxPointPaymentDate,
}

// dtm reads a date of the invoice (S_DTM).
func (r *reader) dtm(n *xmltree.Node) {
	q := peek(n, "C_C507", "D_2005")
	hasDate := peek(n, "C_C507", "D_2380") != ""
	var d *invoice.Date
	inv := r.inv
	switch {
	case q == "137":
		d = &inv.IssueDate
	case q == "131":
		d = &inv.TaxPointDate
	case q == "35" && hasDate:
		d = &inv.DeliveryDate
	case q == "167":
		d = &inv.InvoicingPeriod.Start
	case q == "168":
		d = &inv.InvoicingPeriod.End
	case taxPointCodes[q] != "" && !hasDate && inv.TaxPointDateCode == "":
		r.val(n, "C_C507", "D_2005")
		r.val(n, "C_C507", "D_2380")
		inv.TaxPointDateCode = taxPointCodes[q]
		return
	default:
		return
	}
	if d.IsZero() && r.once("DTM "+q) {
		r.val(n, "C_C507", "D_2005")
		*d = r.date(n, "C_C507", "D_2380")
	}
}

// ftx reads a free text of the invoice (S_FTX).
func (r *reader) ftx(n *xmltree.Node) {
	q := peek(n, "D_4451")
	inv := r.inv
	switch q {
	case "AAB", "REG", "DOC", "AAT", "TXD", "PAI", "ALQ":
		if !r.once("FTX " + q) {
			return
		}
		r.val(n, "D_4451")
		switch q {
		case "AAB":
			r.terms().Description = r.text(n)
		case "REG":
			inv.Seller.Description = r.text(n)
		case "DOC":
			inv.BusinessProcess = r.val(n, "C_C107", "D_4441")
			inv.SpecificationID = r.text(n)
		case "AAT":
			r.means().Information = r.text(n)
		case "TXD":
			sl := r.sl
			sl.IssueDateTime = r.val(n, "C_C108", "D_4440")
			sl.Operator = r.val(n, "C_C108", "D_4440_2")
			sl.EOR = r.val(n, "C_C108", "D_4440_3")
			sl.ZOI = r.val(n, "C_C108", "D_4440_4")
			sl.FiscalCode = r.val(n, "C_C108", "D_4440_5")
		case "PAI":
			r.sl.PaymentMethod = r.val(n, "C_C108", "D_4440")
		case "ALQ":
			r.sl.PaymentPurpose = r.val(n, "C_C108", "D_4440")
		}
	case "AGM":
		r.agm = append(r.agm, n)
	case "PMD":
		if r.pmd == nil {
			r.pmd = n
		}
	default:
		// GEN, the note without subject code, and the notes of the other
		// subjects.
		subject := r.val(n, "D_4451")
		if subject == "GEN" {
			subject = ""
		}
		note := invoice.Note{SubjectCode: subject, Content: r.text(n)}
		r.keep(n, &note.Extensions)
		inv.Notes = append(inv.Notes, note)
	}
}

// terms returns the first payment terms of the invoice, which it adds when
// there are none.
func (r *reader) terms() *invoice.PaymentTerms {
	if len(r.inv.PaymentTerms) == 0 {
		r.inv.PaymentTerms = append(r.inv.PaymentTerms, invoice.PaymentTerms{})
	}
	return &r.inv.PaymentTerms[0]
}

// means returns the first payment means of the invoice, which it adds when
// there are none.
func (r *reader) means() *invoice.PaymentMeans {
	if len(r.inv.PaymentMeans) == 0 {
		r.inv.PaymentMeans = append(r.inv.PaymentMeans, invoice.PaymentMeans{})
	}
	return &r.inv.PaymentMeans[0]
}

// reference reads a reference of the invoice (G_SG1).
func (r *reader) reference(n *xmltree.Node) {
	rff := find(n, "S_RFF", "C_C506")
	q := peek(rff, "D_1153")
	inv := r.inv
	var v *string
	switch q {
	case "":
		return
	case "AEP":
		v = &inv.ProjectReference
	case "CT":
		v = &inv.ContractReference
	case "ON":
		v = &inv.PurchaseOrderReference
	case "VN":
		v = &inv.SalesOrderReference
	case "ALO":
		v = &inv.ReceivingAdviceReference
	case "AAK":
		v = &inv.DespatchAdviceReference
	case "PQ":
		v = &inv.RemittanceInformation
	case "GC":
		if inv.TenderReference() != "" {
			return
		}
		r.val(rff, "D_1153")
		inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{TypeCode: "50", ID: r.val(rff, "D_1154")})
		return
	case "OI":
		ref := invoice.DocumentReference{ID: r.val(rff, "D_1154")}
		r.val(rff, "D_1153")
		for _, d := range children(n, "S_DTM") {
			if peek(d, "C_C507", "D_2005") == "384" && ref.IssueDate.IsZero() {
				r.val(d, "C_C507", "D_2005")
				ref.IssueDate = r.date(d, "C_C507", "D_2380")
			}
		}
		inv.PrecedingInvoices = append(inv.PrecedingInvoices, ref)
		return
	default:
		// The invoiced object identifier (BT-18), whose qualifier is the
		// scheme (BT-18-1), ATS when none.
		if !inv.InvoicedObject().IsZero() {
			return
		}
		scheme := r.val(rff, "D_1153")
		if scheme == objectScheme {
			scheme = ""
		}
		inv.AdditionalDocuments = append(inv.AdditionalDocuments, invoice.AdditionalDocument{
			TypeCode: "130", ID: r.val(rff, "D_1154"), ReferenceTypeCode: scheme,
		})
		return
	}
	if *v == "" && r.once("RFF "+q) {
		r.val(rff, "D_1153")
		*v = r.val(rff, "D_1154")
	}
}

// The qualifiers of the references whose scheme is not given: the invoiced
// object identifier (BT-18), the object identifier of a line (BT-128) and
// the legal registration identifier of a party (BT-30, BT-47, BT-61).
const (
	objectScheme     = "ATS"
	lineObjectScheme = "AVE"
	legalScheme      = "GN"
)

// party reads a party (G_SG2), by the function of its NAD segment: the
// seller (SE), the buyer (BY), the payee (PE), the seller tax
// representative (LC) and the deliver-to party (DP).
func (r *reader) party(n *xmltree.Node) {
	nad := find(n, "S_NAD")
	role := peek(nad, "D_3035")
	inv := r.inv
	var p *invoice.Party
	switch role {
	case "SE", "BY", "PE", "LC", "DP":
		if !r.once("NAD " + role) {
			return
		}
		p = &invoice.Party{}
	default:
		return
	}
	r.val(nad, "D_3035")
	if find(nad, "C_C082") != nil {
		p.IDs = append(p.IDs, invoice.Identifier{ID: r.val(nad, "C_C082", "D_3039"), Scheme: r.val(nad, "C_C082", "D_1131")})
	}
	p.Name = r.val(nad, "C_C080", "D_3036")
	p.TradingName = r.val(nad, "C_C080", "D_3036_2")
	a := &p.Address
	a.Line1 = r.val(nad, "C_C059", "D_3042")
	a.Line2 = r.val(nad, "C_C059", "D_3042_2")
	a.Line3 = r.val(nad, "C_C059", "D_3042_3")
	a.City = r.val(nad, "D_3164")
	a.CountrySubdivision = r.val(nad, "C_C819", "D_3228")
	a.PostCode = r.val(nad, "D_3251")
	a.CountryCode = r.val(nad, "D_3207")
	for _, f := range children(n, "S_FII") {
		r.account(f, role)
	}
	for _, g := range children(n, "G_SG3") {
		r.partyReference(g, role, p)
	}
	for _, g := range children(n, "G_SG5") {
		r.contact(g, role, p)
	}
	r.keep(n, &p.Extensions)
	switch role {
	case "SE":
		p.Description = inv.Seller.Description // read from S_FTX REG
		inv.Seller = *p
	case "BY":
		inv.Buyer = *p
	case "PE":
		inv.Payee = p
	case "LC":
		inv.SellerTaxRepresentative = p
	case "DP":
		inv.ShipTo = p
	}
}

// account reads a financial institution account of a party (S_FII): the
// payment accounts of the seller (RB, BG-17), the payment card (PB, BG-18)
// and the debited account (BI, BT-91) of the buyer, and the receiving
// account of the buyer (BB, NBG-01).
func (r *reader) account(n *xmltree.Node, role string) {
	q := peek(n, "D_3035")
	switch {
	case role == "SE" && q == "RB":
		r.val(n, "D_3035")
		m := r.means()
		if m.PayeeIBAN != "" || m.PayeeProprietaryID != "" || m.PayeeAccountName != "" || m.PayeeBIC != "" {
			r.inv.PaymentMeans = append(r.inv.PaymentMeans, invoice.PaymentMeans{})
			m = &r.inv.PaymentMeans[len(r.inv.PaymentMeans)-1]
		}
		if id := r.val(n, "C_C078", "D_3194"); iban(id) {
			m.PayeeIBAN = id
		} else {
			m.PayeeProprietaryID = id
		}
		m.PayeeAccountName = r.val(n, "C_C078", "D_3192")
		m.PayeeBIC = r.val(n, "C_C088", "D_3433")
	case role == "BY" && q == "PB" && r.once("FII PB"):
		r.val(n, "D_3035")
		m := r.means()
		m.CardID = r.val(n, "C_C078", "D_3194")
		m.CardholderName = r.val(n, "C_C078", "D_3192")
	case role == "BY" && q == "BI" && r.once("FII BI"):
		r.val(n, "D_3035")
		r.means().PayerIBAN = r.val(n, "C_C078", "D_3194")
	case role == "BY" && q == "BB" && r.once("FII BB"):
		r.val(n, "D_3035")
		r.sl.ReceivingIBAN = r.val(n, "C_C078", "D_3194")
		r.sl.ReceivingAccountName = r.val(n, "C_C078", "D_3192")
		r.sl.ReceivingBIC = r.val(n, "C_C088", "D_3433")
	}
}

// partyReference reads a reference of a party (G_SG3).
func (r *reader) partyReference(n *xmltree.Node, role string, p *invoice.Party) {
	rff := find(n, "S_RFF", "C_C506")
	q := peek(rff, "D_1153")
	inv := r.inv
	var v *string
	switch {
	case q == "VA":
		v = &p.VATID
	case q == "AHP" && role == "BY":
		v = &r.sl.BuyerTaxNumber
	case q == "AHP":
		v = &p.TaxRegistrationID
	case q == "CR" && role == "BY":
		v = &inv.BuyerReference
	case q == "AOU" && role == "BY":
		v = &inv.BuyerAccountingReference
	case q == "AVS" && role == "BY":
		if len(inv.PaymentTerms) > 0 && inv.PaymentTerms[0].DirectDebitMandateID != "" {
			return
		}
		r.val(rff, "D_1153")
		r.terms().DirectDebitMandateID = r.val(rff, "D_1154")
		return
	case q == "AII" && role == "BY":
		v = &inv.CreditorReferenceID
	case (q == legalScheme || icd(q)) && p.LegalRegistration.IsZero():
		r.val(rff, "D_1153")
		if q == legalScheme {
			q = ""
		}
		p.LegalRegistration = invoice.Identifier{ID: r.val(rff, "D_1154"), Scheme: q}
		return
	default:
		return
	}
	if *v == "" {
		r.val(rff, "D_1153")
		*v = r.val(rff, "D_1154")
	}
}

// icd reports whether q is a code of ISO 6523 ICD: four digits.
func icd(q string) bool {
	if len(q) != 4 {
		return false
	}
	for i := range len(q) {
		if q[i] < '0' || q[i] > '9' {
			return false
		}
	}
	return true
}

// contact reads a contact of a party (G_SG5): its electronic address (IC)
// or, for the seller (SU) and the buyer (PD), its contact point.
func (r *reader) contact(n *xmltree.Node, role string, p *invoice.Party) {
	cta := find(n, "S_CTA")
	q := peek(cta, "D_3139")
	switch {
	case q == "IC" && p.ElectronicAddress.IsZero():
		r.val(cta, "D_3139")
		if com := find(n, "S_COM"); com != nil {
			p.ElectronicAddress = invoice.Identifier{ID: r.val(com, "C_C076", "D_3148"), Scheme: r.val(com, "C_C076", "D_3155")}
		}
	case (q == "SU" && role == "SE" || q == "PD" && role == "BY") && p.Contact == nil:
		r.val(cta, "D_3139")
		c := &invoice.Contact{PersonName: r.val(cta, "C_C056", "D_3412")}
		for _, com := range children(n, "S_COM") {
			var v *string
			switch peek(com, "C_C076", "D_3155") {
			case "TE":
				v = &c.Phone
			case "EM":
				v = &c.Email
			default:
				continue
			}
			if *v == "" {
				r.val(com, "C_C076", "D_3155")
				*v = r.val(com, "C_C076", "D_3148")
			}
		}
		p.Contact = c
	}
}

// currency reads a currency of the invoice (G_SG7): the invoice currency
// (2, BT-5) or the VAT accounting currency (6, BT-6).
func (r *reader) currency(n *xmltree.Node) {
	c := find(n, "S_CUX", "C_C504")
	var v *string
	switch peek(c, "D_6347") {
	case "2":
		v = &r.inv.Currency
	case "6":
		v = &r.inv.TaxCurrency
	default:
		return
	}
	if *v == "" {
		r.val(c, "D_6347")
		*v = r.val(c, "D_6345")
	}
}

// paymentTerms reads the payment terms (G_SG8 whose terms are 1): the due
// date (BT-9) and the payment means code (BT-81).
func (r *reader) paymentTerms(n *xmltree.Node) {
	if peek(n, "S_PAT", "D_4279") != "1" || !r.once("PAT") {
		return
	}
	r.val(n, "S_PAT", "D_4279")
	for _, d := range children(n, "S_DTM") {
		if peek(d, "C_C507", "D_2005") == "13" && (len(r.inv.PaymentTerms) == 0 || r.inv.PaymentTerms[0].DueDate.IsZero()) {
			r.val(d, "C_C507", "D_2005")
			r.terms().DueDate = r.date(d, "C_C507", "D_2380")
		}
	}
	if pai := find(n, "S_PAI", "C_C534", "D_4461"); pai != nil {
		r.means().TypeCode = r.val(pai)
	}
}

// charge reads an allowance or a charge (G_SG16 of the invoice, G_SG39 of a
// line) from its segment ALC and its groups of percentage (pcd), amounts
// (moa) and VAT (tax, "" for a line).
func (r *reader) charge(n *xmltree.Node, charge bool, pcd, moa, tax string) invoice.AllowanceCharge {
	ac := invoice.AllowanceCharge{Charge: charge}
	alc := find(n, "S_ALC")
	r.val(alc, "D_5463")
	ac.Reason = r.val(alc, "C_C552", "D_1230")
	percent, amount := "1", "204"
	if charge {
		ac.ReasonCode = r.val(alc, "C_C214", "D_7161")
		percent, amount = "2", "23"
	} else {
		ac.ReasonCode = r.val(alc, "C_C552", "D_5189")
	}
	for _, g := range n.Children {
		if g.Space != Namespace {
			continue
		}
		switch g.Name {
		case pcd:
			c := find(g, "S_PCD", "C_C501")
			if peek(c, "D_5245") == percent && !ac.Percentage.IsSet() {
				r.val(c, "D_5245")
				ac.Percentage = r.dec(c, "D_5482")
			}
		case moa:
			c := find(g, "S_MOA", "C_C516")
			var v *invoice.Decimal
			switch peek(c, "D_5025") {
			case amount:
				v = &ac.Amount
			case "25":
				v = &ac.BaseAmount
			default:
				continue
			}
			if !v.IsSet() {
				r.val(c, "D_5025")
				*v = r.dec(c, "D_5004")
			}
		case tax:
			t := find(g, "S_TAX")
			if peek(t, "D_5283") == "7" && peek(t, "C_C241", "D_5153") == "VAT" && ac.VATCategoryCode == "" && !ac.VATRate.IsSet() {
				r.val(t, "D_5283")
				r.val(t, "C_C241", "D_5153")
				ac.VATRate = r.dec(t, "C_C243", "D_5278")
				ac.VATCategoryCode = r.val(t, "D_5305")
			}
		}
	}
	r.keep(n, &ac.Extensions)
	return ac
}

// line reads an invoice line (G_SG26).
func (r *reader) line(n *xmltree.Node) {
	var l invoice.Line
	var sl invoice.SloveniaLine
	it := &l.Item
	lin := find(n, "S_LIN")
	l.ID = r.val(lin, "D_1082")
	if find(lin, "C_C212") != nil {
		it.GlobalID = invoice.Identifier{ID: r.val(lin, "C_C212", "D_7140"), Scheme: r.val(lin, "C_C212", "D_7143")}
	}
	for _, c := range n.Children {
		if c.Space != Namespace {
			continue
		}
		switch c.Name {
		case "S_PIA":
			r.product(c, it)
		case "S_IMD":
			var v *string
			switch peek(c, "D_7077") {
			case "F":
				v = &it.Name
			case "A":
				v = &it.Description
			default:
				continue
			}
			if *v == "" {
				r.val(c, "D_7077")
				*v = r.val(c, "C_C273", "D_7008") + r.val(c, "C_C273", "D_7008_2")
			}
		case "S_QTY":
			q := find(c, "C_C186")
			if peek(q, "D_6063") == "47" && !l.Quantity.IsSet() && l.UnitCode == "" {
				r.val(q, "D_6063")
				l.Quantity = r.dec(q, "D_6060")
				l.UnitCode = r.val(q, "D_6411")
			}
		case "S_ALI":
			if it.OriginCountry == "" {
				it.OriginCountry = r.val(c, "D_3239")
			}
		case "S_DTM":
			var d *invoice.Date
			switch peek(c, "C_C507", "D_2005") {
			case "167":
				d = &l.Period.Start
			case "168":
				d = &l.Period.End
			default:
				continue
			}
			if d.IsZero() {
				r.val(c, "C_C507", "D_2005")
				*d = r.date(c, "C_C507", "D_2380")
			}
		case "S_FTX":
			switch peek(c, "D_4451") {
			case "ACB":
				if l.Note == "" {
					r.val(c, "D_4451")
					l.Note = r.text(c)
				}
			case "ACF":
				r.val(c, "D_4451")
				it.Attributes = append(it.Attributes, invoice.ItemAttribute{
					Name: r.val(c, "C_C108", "D_4440"), Value: r.val(c, "C_C108", "D_4440_2"),
				})
			}
		case "G_SG27":
			m := find(c, "S_MOA", "C_C516")
			var v *invoice.Decimal
			switch peek(m, "D_5025") {
			case "203":
				v = &l.NetAmount
			case "38":
				v = &sl.AmountWithVAT
			default:
				continue
			}
			if !v.IsSet() {
				r.val(m, "D_5025")
				*v = r.dec(m, "D_5004")
			}
		case "G_SG29":
			r.price(c, &l)
		case "G_SG30":
			r.lineReference(c, &l)
		case "G_SG34":
			t := find(c, "S_TAX")
			if peek(t, "D_5283") != "7" || peek(t, "C_C241", "D_5153") != "VAT" || l.VATCategoryCode != "" || l.VATRate.IsSet() {
				continue
			}
			r.val(t, "D_5283")
			r.val(t, "C_C241", "D_5153")
			l.VATRate = r.dec(t, "C_C243", "D_5278")
			l.VATCategoryCode = r.val(t, "D_5305")
			for _, s := range children(c, "S_MOA") {
				m := find(s, "C_C516")
				var v *invoice.Decimal
				switch peek(m, "D_5025") {
				case "125":
					v = &sl.VATTaxableAmount
				case "124":
					v = &sl.VATAmount
				default:
					continue
				}
				if !v.IsSet() {
					r.val(m, "D_5025")
					*v = r.dec(m, "D_5004")
				}
			}
		case "G_SG39":
			r.lineCharge(c, &l)
		}
	}
	if sl != (invoice.SloveniaLine{}) {
		l.Slovenia = &sl
	}
	r.keep(n, &l.Extensions)
	r.inv.Lines = append(r.inv.Lines, l)
}

// product reads an additional identification of the item of a line
// (S_PIA): the identifiers of the seller (5 SA, BT-155) and of the buyer (5
// IN, BT-156), and the classifications (1, BT-158).
func (r *reader) product(n *xmltree.Node, it *invoice.Item) {
	id := find(n, "C_C212")
	switch q, t := peek(n, "D_4347"), peek(id, "D_7143"); {
	case q == "5" && t == "SA" && it.SellerID == "":
		r.val(n, "D_4347")
		r.val(id, "D_7143")
		it.SellerID = r.val(id, "D_7140")
	case q == "5" && t == "IN" && it.BuyerID == "":
		r.val(n, "D_4347")
		r.val(id, "D_7143")
		it.BuyerID = r.val(id, "D_7140")
	case q == "1" && id != nil:
		r.val(n, "D_4347")
		it.Classifications = append(it.Classifications, invoice.Classification{Code: r.val(id, "D_7140"), ListID: r.val(id, "D_7143")})
	}
}

// price reads a price of a line (G_SG29): the net price (AAA, BT-146) or the
// gross price (AAB, BT-148), with the base quantity and its unit (BT-149,
// BT-150) that both give.
func (r *reader) price(n *xmltree.Node, l *invoice.Line) {
	p := find(n, "S_PRI", "C_C509")
	var v *invoice.Decimal
	switch peek(p, "D_5125") {
	case "AAA":
		v = &l.NetPrice
	case "AAB":
		v = &l.GrossPrice
	default:
		return
	}
	if v.IsSet() {
		return
	}
	r.val(p, "D_5125")
	*v = r.dec(p, "D_5118")
	// The base quantity and its unit, once for both prices: those of the
	// second price that differ are kept as extensions.
	if b := find(p, "D_5284"); b != nil {
		d, err := invoice.ParseDecimal(peek(p, "D_5284"))
		switch {
		case !l.PriceBaseQuantity.IsSet():
			l.PriceBaseQuantity = r.dec(p, "D_5284")
		case err == nil && d.Equal(l.PriceBaseQuantity):
			r.use(b)
		}
	}
	if u := find(p, "D_6411"); u != nil {
		switch s := peek(p, "D_6411"); {
		case l.PriceBaseQuantityUnit == "":
			l.PriceBaseQuantityUnit = r.val(p, "D_6411")
		case s == l.PriceBaseQuantityUnit:
			r.use(u)
		}
	}
}

// lineReference reads a reference of a line (G_SG30): its object
// identifier (BT-128), whose qualifier is the scheme (BT-128-1, AVE when
// none), the referenced purchase order line (ON, BT-132) and the accounting
// reference of the buyer (AWQ, BT-133).
func (r *reader) lineReference(n *xmltree.Node, l *invoice.Line) {
	rff := find(n, "S_RFF", "C_C506")
	switch q := peek(rff, "D_1153"); q {
	case "":
	case "ON":
		if l.OrderReference == "" && l.OrderLineReference == "" {
			r.val(rff, "D_1153")
			l.OrderReference = r.val(rff, "D_1154")
			l.OrderLineReference = r.val(rff, "D_1156")
		}
	case "AWQ":
		if l.AccountingReference == "" {
			r.val(rff, "D_1153")
			l.AccountingReference = r.val(rff, "D_1154")
		}
	default:
		if l.ObjectIdentifier.IsZero() {
			r.val(rff, "D_1153")
			if q == lineObjectScheme {
				q = ""
			}
			l.ObjectIdentifier = invoice.Identifier{ID: r.val(rff, "D_1154"), Scheme: q}
		}
	}
}

// lineCharge reads an allowance or a charge of a line (G_SG39), or the price
// discount of the item (BT-147), an allowance whose amount is 509.
func (r *reader) lineCharge(n *xmltree.Node, l *invoice.Line) {
	k := peek(n, "S_ALC", "D_5463")
	if k != "A" && k != "C" {
		return
	}
	other := false // the group holds an allowance or a charge
	for _, g := range n.Children {
		switch {
		case g.Space == Namespace && g.Name == "S_ALC":
			other = other || len(g.Children) > 1
		case g.Space == Namespace && g.Name == "G_SG42" && k == "A" && peek(g, "S_MOA", "C_C516", "D_5025") == "509" && !l.PriceDiscount.IsSet():
			m := find(g, "S_MOA", "C_C516")
			r.val(m, "D_5025")
			l.PriceDiscount = r.dec(m, "D_5004")
		default:
			other = true
		}
	}
	if !other && l.PriceDiscount.IsSet() && r.state[n]&touched != 0 {
		r.val(n, "S_ALC", "D_5463")
		return
	}
	l.AllowancesCharges = append(l.AllowancesCharges, r.charge(n, k == "C", "G_SG41", "G_SG42", ""))
}

// totalField returns the field of the totals t that the amount of
// qualifier q of the totals (G_SG50) gives, nil for another qualifier.
func totalField(t *invoice.Totals, q string) *invoice.Decimal {
	switch q {
	case "79":
		return &t.LineTotal
	case "260":
		return &t.AllowanceTotal
	case "259":
		return &t.ChargeTotal
	case "389":
		return &t.TaxBasisTotal
	case "176":
		return &t.TaxTotal
	case "2":
		return &t.TaxTotalInTaxCurrency
	case "388":
		return &t.GrandTotal
	case "113":
		return &t.PaidAmount
	case "366":
		return &t.RoundingAmount
	case "9":
		return &t.DuePayable
	}
	return nil
}

// total reads an amount of the totals (G_SG50).
func (r *reader) total(n *xmltree.Node) {
	m := find(n, "S_MOA", "C_C516")
	if v := totalField(&r.inv.Totals, peek(m, "D_5025")); v != nil && !v.IsSet() && r.once("MOA "+peek(m, "D_5025")) {
		r.val(m, "D_5025")
		*v = r.dec(m, "D_5004")
	}
}

// tax reads a tax of the invoice (G_SG52): a VAT breakdown (VAT, BG-23) or
// the reverse charge of article 76a of ZDDV-1 (OTH, NBG-05).
func (r *reader) tax(n *xmltree.Node) {
	t := find(n, "S_TAX")
	if peek(t, "D_5283") != "7" {
		return
	}
	amounts := func(taxable, tax *invoice.Decimal) {
		for _, s := range children(n, "S_MOA") {
			m := find(s, "C_C516")
			var v *invoice.Decimal
			switch peek(m, "D_5025") {
			case "125":
				v = taxable
			case "124":
				v = tax
			default:
				continue
			}
			if !v.IsSet() {
				r.val(m, "D_5025")
				*v = r.dec(m, "D_5004")
			}
		}
	}
	switch peek(t, "C_C241", "D_5153") {
	case "VAT":
		r.val(t, "D_5283")
		r.val(t, "C_C241", "D_5153")
		b := invoice.VATBreakdown{Rate: r.dec(t, "C_C243", "D_5278"), CategoryCode: r.val(t, "D_5305")}
		amounts(&b.TaxableAmount, &b.TaxAmount)
		r.keep(n, &b.Extensions)
		r.inv.VATBreakdown = append(r.inv.VATBreakdown, b)
	case "OTH":
		r.val(t, "D_5283")
		r.val(t, "C_C241", "D_5153")
		rc := invoice.SloveniaReverseCharge{Rate: r.dec(t, "C_C243", "D_5278")}
		amounts(&rc.TaxableAmount, &rc.TaxAmount)
		r.sl.ReverseCharges = append(r.sl.ReverseCharges, rc)
	}
}

// finish reads, once the invoice is read, the values that depend on others:
// the reference of the message, the remittance information of S_FTX PMD and
// the exemption reasons of S_FTX AGM.
func (r *reader) finish() {
	inv := r.inv
	if r.msgRef != cut(inv.Number, 14) {
		r.sl.MessageReference = r.msgRef
	}
	// PMD gives the remittance information (BT-83) when RFF PQ does not:
	// kept as an extension when it gives another one.
	if n := r.pmd; n != nil {
		switch s := joinLines(ftxLines(n)); {
		case inv.RemittanceInformation == "":
			r.val(n, "D_4451")
			inv.RemittanceInformation = r.text(n)
		case s == inv.RemittanceInformation:
			r.val(n, "D_4451")
			r.text(n)
		}
	}
	// The exemption reasons go, in their order, to the VAT breakdowns whose
	// category is not S; those left over are kept as extensions.
	k := 0
	for i := range inv.VATBreakdown {
		b := &inv.VATBreakdown[i]
		if b.CategoryCode == invoice.VATStandard || k == len(r.agm) {
			continue
		}
		n := r.agm[k]
		k++
		r.val(n, "D_4451")
		b.ExemptionReasonCode = r.val(n, "C_C107", "D_4441")
		b.ExemptionReason = r.text(n)
	}
	// The payment accounts of the seller after the first one share the
	// payment means code of the first one.
	for i := 1; i < len(inv.PaymentMeans); i++ {
		if inv.PaymentMeans[i].TypeCode == "" {
			inv.PaymentMeans[i].TypeCode = inv.PaymentMeans[0].TypeCode
		}
	}
}

// ftxLines returns the lines of the free text of the segment FTX n, as
// they are, without reading them.
func ftxLines(n *xmltree.Node) []string {
	var lines []string
	for _, name := range ftxNames {
		if c := find(n, "C_C108", name); c != nil {
			lines = append(lines, c.Text)
		}
	}
	return lines
}

// joinLines joins the lines of a free text, trimmed, with newlines, except
// after a line of textSize characters, the size of D_4440: Marshal cuts the
// longer lines of a text there, and the next line continues it, untrimmed.
func joinLines(lines []string) string {
	var b strings.Builder
	for i, l := range lines {
		full := i+1 < len(lines) && utf8.RuneCountInString(l) == textSize
		if i == 0 || utf8.RuneCountInString(lines[i-1]) != textSize {
			if i > 0 {
				b.WriteByte('\n')
			}
			l = strings.TrimLeftFunc(l, unicode.IsSpace)
		}
		if !full {
			l = strings.TrimRightFunc(l, unicode.IsSpace)
		}
		b.WriteString(l)
	}
	return b.String()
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

// isZero reports whether the value v points to is the zero value.
func isZero[T any](v *T) bool { return reflect.ValueOf(v).Elem().IsZero() }
