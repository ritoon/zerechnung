package ksef

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ritoon/zerechnung/internal/xmlenc"
	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// Namespaces of the structured invoice FA(3): the namespace of the root
// element Faktura and of every element, and the namespace of the domain
// types of the Ministry of Finance, which holds no element of the invoice.
const (
	Namespace      = "http://crd.gov.pl/wzor/2025/06/25/13775/"
	NamespaceTypes = "http://crd.gov.pl/xml/schematy/dziedzinowe/mf/2022/01/05/eD/DefinicjeTypy/"
)

// SchemaVersion is the version of the logical structure that Parse reads
// and Marshal writes.
const SchemaVersion = "FA(3)"

// The constants of the header (Naglowek) of an invoice FA(3): the form code
// and its attributes, and the variant of the form.
const (
	formCode      = "FA"
	systemCode    = "FA (3)"
	schemaVariant = "1-0E"
	formVariant   = "3"
)

// ErrNotFaktura is returned (wrapped) by Parse when the document is
// well-formed XML but neither a structured invoice FA(3) nor a VAT RR
// invoice FA_RR(1), for example an invoice FA(2), whose namespace differs.
var ErrNotFaktura = errors.New("ksef: not a structured invoice FA(3) or FA_RR(1) of the KSeF (Faktura)")

// Issue is a value that could not be read: a malformed amount, date or
// indicator. The corresponding field of the invoice is left empty.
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
		return "ksef: unreadable value at " + e.Issues[0].String()
	}
	return "ksef: " + strconv.Itoa(len(e.Issues)) + " unreadable values, first at " + e.Issues[0].String()
}

// IsFaktura reports whether root is the root element of a structured
// invoice of the KSeF: Faktura in the namespace Namespace (FA(3)) or
// NamespaceRR (FA_RR(1)). Version tells them apart.
func IsFaktura(root *xmltree.Node) bool {
	return Version(root) != ""
}

// Version returns the logical structure of root, the root element of a
// structured invoice of the KSeF: SchemaVersion (FA(3)) or SchemaVersionRR
// (FA_RR(1)), "" for another element.
func Version(root *xmltree.Node) string {
	if root == nil || root.Name != "Faktura" {
		return ""
	}
	switch root.Space {
	case Namespace:
		return SchemaVersion
	case NamespaceRR:
		return SchemaVersionRR
	}
	return ""
}

// Parse reads a structured invoice FA(3), or a VAT RR invoice FA_RR(1),
// whose mapping the documentation of the package describes apart.
//
// It fails, with a nil invoice, only when data is not well-formed XML or its
// root is not Faktura in the namespace of FA(3) or of FA_RR(1) (the error
// then wraps ErrNotFaktura). When some values cannot be read, Parse returns
// the invoice with the corresponding fields empty and an *IssuesError
// listing them.
//
// The data that EN 16931 carries goes to the EN 16931 fields, as the
// documentation of the package describes it, and the rest to the national
// blocks of the model (see invoice.Poland). The invoice has the EN 16931
// profile (invoice.ProfileEN16931). The VAT breakdown comes from the totals
// by group of rates (P_13_x and P_14_x), the total with VAT (BT-112) from
// P_15; the sums of the line net amounts (BT-106), of the taxable amounts
// (BT-109) and of the VAT (BT-110), and the amount due (BT-115), which FA(3)
// does not give, are derived.
//
// Nothing is dropped: the elements that the model does not carry (the
// authorized party, the third parties other than a factor, the
// attachment, the settlement, the order of an advance invoice…) and the
// elements of other namespaces are kept as extensions (see
// invoice.Extension), in the Extensions field of the value that encloses
// them (the invoice, a party, a line, a corrected invoice), with paths made
// of the local names of the elements ("Fa/Rozliczenie"). Marshal writes
// back those that the schema places; Invoice.Unmodeled lists them.
func Parse(data []byte) (*invoice.Invoice, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("ksef: %w", err)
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

// ParseTree reads an already parsed tree as Parse reads a document. If root
// is neither a structured invoice FA(3) nor a VAT RR invoice FA_RR(1), it
// returns no invoice and a single issue that says why.
func ParseTree(root *xmltree.Node) (*invoice.Invoice, []Issue) {
	if err := checkRoot(root); err != nil {
		is := Issue{Message: err.Error()}
		if root != nil {
			is.Path, is.Line = root.Path(), root.Line
		}
		return nil, []Issue{is}
	}
	inv := &invoice.Invoice{Profile: invoice.ProfileEN16931, Poland: new(invoice.Poland)}
	r := &reader{ns: root.Space, inv: inv, pl: inv.Poland, totals: map[string]invoice.Decimal{}}
	r.ext = &inv.Extensions
	r.keepAttrs(root, "")
	if root.Space == NamespaceRR {
		r.readRR(root)
		return inv, r.issues
	}
	r.children(root, names("Podmiot3"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "Naglowek":
			r.header(c)
		case "Podmiot1":
			r.party(c, &inv.Seller, roleSeller)
		case "Podmiot2":
			r.party(c, &inv.Buyer, roleBuyer)
		case "Podmiot3":
			if inv.Payee != nil || !r.isFactor(c) {
				return false
			}
			inv.Payee = new(invoice.Party)
			r.party(c, inv.Payee, rolePayee)
		case "Fa":
			r.fa(c)
		case "Stopka":
			r.footer(c)
		default:
			// PodmiotUpowazniony and Zalacznik.
			return false
		}
		return true
	})
	r.finish()
	return inv, r.issues
}

func checkRoot(root *xmltree.Node) error {
	switch {
	case root == nil:
		return ErrNotFaktura
	case IsFaktura(root):
		return nil
	}
	return fmt.Errorf("%w: root element <%s> in namespace %q", ErrNotFaktura, root.Name, root.Space)
}

// reader maps the tree of the invoice to the model.
//
// Every element of the document is either read into a field of the model or
// kept as an extension: each container function handles the children it
// knows and passes the others to unread. Extensions go to the value being
// read whose Extensions field is ext, with a path relative to the element of
// that value (path holds the names of the elements).
type reader struct {
	issues []Issue
	ns     string // namespace of the elements of the format: Namespace or NamespaceRR

	ext  *[]invoice.Extension
	path []string

	inv *invoice.Invoice
	pl  *invoice.Poland

	// The data of the invoice that finish turns into EN 16931 fields.
	totals    map[string]invoice.Decimal // P_13_x, P_14_x and P_14_xW by name
	paid      bool                       // Platnosc/Zaplacono
	form      string                     // Platnosc/FormaPlatnosci
	other     bool                       // Platnosc/PlatnoscInna
	otherText string                     // Platnosc/OpisPlatnosci
	accounts  []invoice.PaymentMeans     // Platnosc/RachunekBankowy

	buf []byte
}

func (r *reader) issue(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

// format reports whether c is an element of the format, in the namespace of
// FA(3) or of FA_RR(1), as the root.
func (r *reader) format(c *xmltree.Node) bool { return c.Space == r.ns }

// holder is the state saved by hold.
type holder struct {
	ext  *[]invoice.Extension
	path []string
}

// hold makes the value whose Extensions field is ext the receiver of the
// extensions found until release, with paths relative to n, its element.
func (r *reader) hold(n *xmltree.Node, ext *[]invoice.Extension) holder {
	h := holder{r.ext, r.path}
	r.ext, r.path = ext, nil
	r.keepAttrs(n, "")
	return h
}

func (r *reader) release(h holder) { r.ext, r.path = h.ext, h.path }

// enter starts reading the children of the container n: its attributes are
// kept as extensions and its name extends the path.
func (r *reader) enter(n *xmltree.Node) {
	r.keepAttrs(n, r.attrPath(n))
	r.path = append(r.path, r.qname(n))
}

func (r *reader) leave() { r.path = r.path[:len(r.path)-1] }

// unread keeps n, a child of the current container, as an extension.
func (r *reader) unread(n *xmltree.Node) {
	r.buf = appendElement(r.buf[:0], n, r.ns)
	*r.ext = append(*r.ext, invoice.Extension{Path: strings.Join(r.path, "/"), XML: string(r.buf)})
}

// keepAttrs keeps the unqualified attributes of n, whose location is path
// (see attrPath): the schema declares none outside the header and the
// attachment. Attributes in another namespace (xsi:schemaLocation…) are not
// part of the data.
func (r *reader) keepAttrs(n *xmltree.Node, path string) {
	for _, a := range n.Attrs {
		if a.Prefix != "" {
			continue
		}
		*r.ext = append(*r.ext, invoice.Extension{Path: path, Attr: a.Name, Value: a.Value})
	}
}

// attrPath returns the location of n, a child of the current container:
// the current path followed by the name of n, with its occurrence number
// when it is not the first child of that name.
func (r *reader) attrPath(n *xmltree.Node) string {
	name := r.qname(n)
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
// another namespace than the one of the format.
func (r *reader) qname(n *xmltree.Node) string {
	if n.Prefix != "" && !r.format(n) {
		return n.Prefix + ":" + n.Name
	}
	return n.Name
}

// appendElement appends n serialized as XML with the conventions of
// Marshal: the elements of ns, the namespace of the format, are written
// with their name alone, the other elements keep their prefix and get a
// namespace declaration. The attributes of other namespaces (xsi:…) are
// not kept.
func appendElement(b []byte, n *xmltree.Node, ns string) []byte {
	name, decl := n.Name, ""
	switch {
	case n.Space == ns:
	case n.Space != "":
		if n.Prefix != "" {
			name = n.Prefix + ":" + n.Name
			decl = "xmlns:" + n.Prefix + `="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		} else {
			decl = `xmlns="` + string(xmlenc.AppendEscaped(nil, n.Space, true)) + `"`
		}
	default:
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
			b = appendElement(b, c, ns)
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

// children reads the children of n, whose element is the current container
// or the element of the value held: f handles each element of the format
// the first time it appears, or each time when multi holds its name, and
// returns false for an element it does not take. The other elements are
// kept as extensions.
func (r *reader) children(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool) {
	var seen map[string]bool
	for _, c := range n.Children {
		if !r.format(c) || seen[c.Name] && !multi[c.Name] || !f(c) {
			r.unread(c)
			continue
		}
		if seen == nil {
			seen = map[string]bool{}
		}
		seen[c.Name] = true
	}
}

// fields reads the children of the container n with f (see children).
func (r *reader) fields(n *xmltree.Node, multi map[string]bool, f func(c *xmltree.Node) bool) {
	r.enter(n)
	r.children(n, multi, f)
	r.leave()
}

// text returns the trimmed text of the leaf n, and keeps its attributes and
// its child elements.
func (r *reader) text(n *xmltree.Node) string {
	r.keepAttrs(n, r.attrPath(n))
	if len(n.Children) > 0 {
		r.path = append(r.path, r.qname(n))
		for _, k := range n.Children {
			r.unread(k)
		}
		r.leave()
	}
	return strings.TrimSpace(n.Text)
}

// decimal reads an amount, a rate or a quantity (xs:decimal).
func (r *reader) decimal(n *xmltree.Node) invoice.Decimal {
	s := r.text(n)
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

// flag reads an indicator whose only value is 1 (TWybor1): an empty
// element reads as unset.
func (r *reader) flag(n *xmltree.Node) bool {
	switch s := r.text(n); s {
	case "1":
		return true
	case "":
		return false
	default:
		r.issue(n, strconv.Quote(s)+" is not 1")
		return false
	}
}

// choice reads an indicator 1 (yes) or 2 (no) (TWybor1_2).
func (r *reader) choice(n *xmltree.Node) bool {
	switch s := r.text(n); s {
	case "1":
		return true
	case "2", "":
		return false
	default:
		r.issue(n, strconv.Quote(s)+" is neither 1 nor 2")
		return false
	}
}

// header reads the header (Naglowek). The form code, its attributes and the
// variant of the form are constants of FA(3), checked by the schema, which
// Marshal writes back.
func (r *reader) header(n *xmltree.Node) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "KodFormularza", "WariantFormularza":
		case "DataWytworzeniaFa":
			r.pl.Created = r.text(c)
		case "SystemInfo":
			r.pl.SystemInfo = r.text(c)
		default:
			return false
		}
		return true
	})
}

// Roles of the parties that party reads.
const (
	roleSeller = "Seller" // Podmiot1
	roleBuyer  = "Buyer"  // Podmiot2
	rolePayee  = "Payee"  // the factor, a Podmiot3 of role 1
)

// roleFactor is the role of the third party (TRolaPodmiotu3) read as the
// payee: the factor, to whom the invoice is paid.
const roleFactor = "1"

// isFactor reports whether the third party n (Podmiot3) is a factor that
// the payee (BG-10) carries: its role is 1, and it has no internal
// identifier (IDWew) nor share (Udzial).
func (r *reader) isFactor(n *xmltree.Node) bool {
	factor := false
	for _, c := range n.Children {
		if !r.format(c) {
			continue
		}
		switch c.Name {
		case "Rola":
			factor = strings.TrimSpace(c.Text) == roleFactor && len(c.Children) == 0
		case "Udzial", "RolaInna", "OpisRoli":
			return false
		case "DaneIdentyfikacyjne":
			for _, k := range c.Children {
				if k.Name == "IDWew" {
					return false
				}
			}
		}
	}
	return factor
}

// party reads a party: the seller (Podmiot1), the buyer (Podmiot2) or the
// factor (Podmiot3), into p.
func (r *reader) party(n *xmltree.Node, p *invoice.Party, role string) {
	pp := new(invoice.PolandParty)
	h := r.hold(n, &p.Extensions)
	var prefix string
	contact := false
	r.children(n, names("DaneKontaktowe"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "PrefiksPodatnika":
			if role != roleSeller {
				return false
			}
			prefix = r.text(c)
		case "NrEORI":
			pp.EORI = r.text(c)
		case "DaneIdentyfikacyjne":
			r.identification(c, p, pp)
		case "Adres":
			r.address(c, p)
		case "DaneKontaktowe":
			if contact {
				return false
			}
			contact = true
			r.contact(c, p)
		case "StatusInfoPodatnika":
			if role != roleSeller {
				return false
			}
			pp.Status = r.text(c)
		case "NrKlienta":
			if role == roleSeller {
				return false
			}
			pp.CustomerNumber = r.text(c)
		case "IDNabywcy":
			if role == roleSeller {
				return false
			}
			pp.BuyerID = r.text(c)
		case "JST":
			if role != roleBuyer {
				return false
			}
			pp.LocalGovernment = r.choice(c)
		case "GV":
			if role != roleBuyer {
				return false
			}
			pp.VATGroup = r.choice(c)
		case "Rola":
			// The role of the factor, read as the payee.
			if role != rolePayee {
				return false
			}
			r.text(c)
		default:
			// AdresKoresp.
			return false
		}
		return true
	})
	r.release(h)
	if prefix != "" {
		p.VATID = prefix + p.TaxRegistrationID
	}
	if *pp != (invoice.PolandParty{}) {
		p.Poland = pp
	}
}

// identification reads the identification data of a party
// (DaneIdentyfikacyjne): the Polish tax identifier (NIP), the EU VAT
// identifier (KodUE and NrVatUE), another tax identifier (KodKraju and
// NrID), the absence of identifier (BrakID) and the name.
func (r *reader) identification(n *xmltree.Node, p *invoice.Party, pp *invoice.PolandParty) {
	var euCode, euNumber string
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "NIP":
			p.TaxRegistrationID = r.text(c)
		case "KodUE":
			euCode = r.text(c)
		case "NrVatUE":
			euNumber = r.text(c)
		case "KodKraju":
			pp.IDCountry = r.text(c)
		case "NrID":
			p.IDs = append(p.IDs, invoice.Identifier{ID: r.text(c)})
		case "BrakID":
			pp.NoID = r.flag(c)
		case "Nazwa":
			p.Name = r.text(c)
		default:
			return false
		}
		return true
	})
	if euCode != "" || euNumber != "" {
		p.VATID = euCode + euNumber
	}
}

// schemeGLN is the ISO 6523 scheme of a Global Location Number.
const schemeGLN = "0088"

// address reads the address of a party (Adres): the country, two lines and
// the GLN, an identifier of the party.
func (r *reader) address(n *xmltree.Node, p *invoice.Party) {
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "KodKraju":
			p.Address.CountryCode = r.text(c)
		case "AdresL1":
			p.Address.Line1 = r.text(c)
		case "AdresL2":
			p.Address.Line2 = r.text(c)
		case "GLN":
			p.IDs = append(p.IDs, invoice.Identifier{ID: r.text(c), Scheme: schemeGLN})
		default:
			return false
		}
		return true
	})
}

// contact reads the first contact data of a party (DaneKontaktowe).
func (r *reader) contact(n *xmltree.Node, p *invoice.Party) {
	c := new(invoice.Contact)
	r.fields(n, nil, func(k *xmltree.Node) bool {
		switch k.Name {
		case "Email":
			c.Email = r.text(k)
		case "Telefon":
			c.Phone = r.text(k)
		default:
			return false
		}
		return true
	})
	if *c != (invoice.Contact{}) {
		p.Contact = c
	}
}

// fa reads the data of the invoice (Fa).
func (r *reader) fa(n *xmltree.Node) {
	inv, pl := r.inv, r.pl
	r.fields(n, names("WZ", "DaneFaKorygowanej", "FaWiersz"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "KodWaluty":
			inv.Currency = r.text(c)
		case "P_1":
			inv.IssueDate = r.date(c)
		case "P_1M":
			pl.IssuePlace = r.text(c)
		case "P_2":
			inv.Number = r.text(c)
		case "WZ":
			if inv.DespatchAdviceReference != "" {
				return false
			}
			inv.DespatchAdviceReference = r.text(c)
		case "P_6":
			inv.DeliveryDate = r.date(c)
		case "OkresFa":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "P_6_Od":
					inv.InvoicingPeriod.Start = r.date(k)
				case "P_6_Do":
					inv.InvoicingPeriod.End = r.date(k)
				default:
					return false
				}
				return true
			})
		case "P_15":
			inv.Totals.GrandTotal = r.decimal(c)
		case "KursWalutyZ":
			pl.AdvanceExchangeRate = r.decimal(c)
		case "Adnotacje":
			r.annotations(c)
		case "RodzajFaktury":
			pl.Kind = r.text(c)
		case "PrzyczynaKorekty":
			pl.CorrectionReason = r.text(c)
		case "TypKorekty":
			pl.CorrectionType = r.text(c)
		case "DaneFaKorygowanej":
			r.corrected(c)
		case "OkresFaKorygowanej":
			pl.CorrectedPeriod = r.text(c)
		case "NrFaKorygowany":
			pl.CorrectedNumber = r.text(c)
		case "FP":
			pl.ReceiptInvoice = r.flag(c)
		case "TP":
			pl.RelatedParties = r.flag(c)
		case "FaWiersz":
			r.line(c)
		case "Platnosc":
			r.payment(c)
		case "WarunkiTransakcji":
			r.transaction(c)
		default:
			if !isTotal(c.Name) {
				// Podmiot1K, Podmiot2K, P_15ZK, KursWalutyZK,
				// ZaliczkaCzesciowa, DodatkowyOpis, FakturaZaliczkowa,
				// ZwrotAkcyzy, Rozliczenie and Zamowienie.
				return false
			}
			r.totals[c.Name] = r.decimal(c)
		}
		return true
	})
}

// annotations reads the annotations (Adnotacje). The new means of
// transport (NoweSrodkiTransportu with P_22) are kept as an extension;
// without them (P_22N), Marshal writes P_22N back.
func (r *reader) annotations(n *xmltree.Node) {
	pl := r.pl
	r.fields(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "P_16":
			pl.CashAccounting = r.choice(c)
		case "P_17":
			pl.SelfBilling = r.choice(c)
		case "P_18":
			pl.ReverseCharge = r.choice(c)
		case "P_18A":
			pl.SplitPayment = r.choice(c)
		case "Zwolnienie":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "P_19":
					if r.flag(k) && pl.Exemption == nil {
						pl.Exemption = new(invoice.PolandExemption)
					}
				case "P_19A", "P_19B", "P_19C":
					if pl.Exemption == nil {
						pl.Exemption = new(invoice.PolandExemption)
					}
					pl.Exemption.Basis = k.Name[len("P_19"):]
					pl.Exemption.Text = r.text(k)
				case "P_19N":
					r.flag(k)
				default:
					return false
				}
				return true
			})
		case "NoweSrodkiTransportu":
			for _, k := range c.Children {
				if k.Name != "P_22N" {
					return false
				}
			}
			r.fields(c, nil, func(k *xmltree.Node) bool {
				r.flag(k)
				return true
			})
		case "P_23":
			pl.Triangulation = r.choice(c)
		case "PMarzy":
			r.fields(c, nil, func(k *xmltree.Node) bool {
				switch k.Name {
				case "P_PMarzy", "P_PMarzyN":
					r.flag(k)
				case "P_PMarzy_2", "P_PMarzy_3_1", "P_PMarzy_3_2", "P_PMarzy_3_3":
					if r.flag(k) {
						pl.Margin = k.Name[len("P_PMarzy_"):]
					}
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

// corrected reads the data of a corrected invoice (DaneFaKorygowanej) as a
// preceding invoice reference (BG-3).
func (r *reader) corrected(n *xmltree.Node) {
	var ref invoice.DocumentReference
	h := r.hold(n, &ref.Extensions)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "DataWystFaKorygowanej":
			ref.IssueDate = r.date(c)
		case "NrFaKorygowanej":
			ref.ID = r.text(c)
		case "NrKSeF", "NrKSeFN":
			r.flag(c)
		case "NrKSeFFaKorygowanej":
			ref.Poland = &invoice.PolandReference{KSeFNumber: r.text(c)}
		default:
			return false
		}
		return true
	})
	r.release(h)
	r.inv.PrecedingInvoices = append(r.inv.PrecedingInvoices, ref)
}

// line reads an invoice line (FaWiersz).
func (r *reader) line(n *xmltree.Node) {
	var l invoice.Line
	pl := new(invoice.PolandLine)
	h := r.hold(n, &l.Extensions)
	var (
		code, unit       string
		hasCode, hasNet  bool
		hasPrice, hasOSS bool
		oss              invoice.Decimal
	)
	r.children(n, nil, func(c *xmltree.Node) bool {
		switch c.Name {
		case "NrWierszaFa":
			l.ID = r.text(c)
		case "UU_ID":
			pl.UUID = r.text(c)
		case "P_6A":
			l.DeliveryDate = r.date(c)
		case "P_7":
			l.Item.Name = r.text(c)
		case "Indeks":
			l.Item.SellerID = r.text(c)
		case "GTIN":
			l.Item.GlobalID = invoice.Identifier{ID: r.text(c), Scheme: schemeGTIN}
		case "PKWiU":
			pl.PKWiU = r.text(c)
		case "CN":
			pl.CN = r.text(c)
		case "PKOB":
			pl.PKOB = r.text(c)
		case "P_8A":
			unit = r.text(c)
		case "P_8B":
			l.Quantity = r.decimal(c)
		case "P_9A":
			l.NetPrice, hasPrice = r.decimal(c), true
		case "P_9B":
			pl.GrossPrice = r.decimal(c)
		case "P_10":
			l.AllowancesCharges = append(l.AllowancesCharges, invoice.AllowanceCharge{Amount: r.decimal(c), ReasonCode: reasonDiscount})
		case "P_11":
			l.NetAmount, hasNet = r.decimal(c), true
		case "P_11A":
			pl.GrossAmount = r.decimal(c)
		case "P_11Vat":
			pl.VATAmount = r.decimal(c)
		case "P_12":
			code, hasCode = r.text(c), true
		case "P_12_XII":
			if hasCode {
				// A rate of another member state with a Polish rate
				// code: the model has a single rate.
				return false
			}
			oss, hasOSS = r.decimal(c), true
		case "P_12_Zal_15":
			pl.Annex15 = r.flag(c)
		case "KwotaAkcyzy":
			pl.Excise = r.decimal(c)
		case "GTU":
			pl.GTU = r.text(c)
		case "Procedura":
			pl.Procedure = r.text(c)
		case "KursWaluty":
			pl.ExchangeRate = r.decimal(c)
		case "StanPrzed":
			pl.Before = r.flag(c)
		default:
			return false
		}
		return true
	})
	r.release(h)
	if unit != "" {
		l.UnitCode = unitCodes[strings.ToLower(unit)]
		if unitTexts[l.UnitCode] != unit {
			pl.Unit = unit
		}
	}
	switch {
	case hasCode:
		cat, rate, ok := rateOf(code)
		l.VATCategoryCode, l.VATRate = cat, rate
		if !ok || code != rateCode(cat, rate) {
			pl.RateCode = code
		}
	case hasOSS:
		l.VATCategoryCode, l.VATRate, pl.OSS = invoice.VATStandard, oss, true
	case r.pl.Margin != "":
		l.VATCategoryCode, l.VATRate, pl.Margin = invoice.VATExempt, zero, true
	}
	if !hasPrice && pl.GrossPrice.IsSet() {
		l.NetPrice, pl.PriceFromGross = netOf(pl.GrossPrice, l.VATCategoryCode, l.VATRate, invoice.Decimal{}, max(2, pl.GrossPrice.Scale())), true
	}
	if !hasNet && pl.GrossAmount.IsSet() {
		l.NetAmount, pl.AmountFromGross = netOf(pl.GrossAmount, l.VATCategoryCode, l.VATRate, pl.VATAmount, 2), true
	}
	if pl.Before {
		negateLine(&l)
	}
	if *pl != (invoice.PolandLine{}) {
		l.Poland = pl
	}
	r.inv.Lines = append(r.inv.Lines, l)
}

// negateLine negates the quantity, the net amount and the allowances of a
// line that gives the state before a correction (StanPrzed), so that the
// lines of a correction add up to its totals; Marshal negates them back.
func negateLine(l *invoice.Line) {
	neg := func(d *invoice.Decimal) {
		if d.IsSet() {
			*d = d.Neg()
		}
	}
	neg(&l.Quantity)
	neg(&l.NetAmount)
	for i := range l.AllowancesCharges {
		neg(&l.AllowancesCharges[i].Amount)
	}
}

// schemeGTIN is the ISO 6523 scheme of a GTIN.
const schemeGTIN = "0160"

var zero = invoice.DecimalFromInt(0)

// netOf returns the net value of gross, a unit price or an amount with VAT,
// rounded to scale decimals: gross less vat when vat is set, otherwise
// gross less the VAT it contains at rate for the standard category, gross
// for the others.
func netOf(gross invoice.Decimal, category string, rate, vat invoice.Decimal, scale int) invoice.Decimal {
	switch {
	case vat.IsSet():
		return gross.Sub(vat)
	case category != invoice.VATStandard || !rate.IsSet() || rate.IsZero():
		return gross
	}
	hundred := invoice.DecimalFromInt(100)
	return gross.Mul(hundred).Div(hundred.Add(rate), scale+2).Round(scale)
}

// Rate codes of FA(3) (TStawkaPodatku) that are not a percentage.
const (
	codeZeroDomestic  = "0 KR"
	codeZeroIntraEU   = "0 WDT"
	codeZeroExport    = "0 EX"
	codeExempt        = "zw"
	codeReverseCharge = "oo"
	codeOutOfScope    = "np I"
	codeServicesEU    = "np II"
)

// standardRates are the rates of FA(3) (TStawkaPodatku) that are a
// percentage, of the standard category.
var standardRates = []string{"23", "22", "8", "7", "5", "4", "3"}

// rateOf returns the VAT category and rate of a rate code of a line (P_12),
// as the documentation of the package describes it. ok is false for a code
// that FA(3) does not have, whose category is then empty.
func rateOf(code string) (category string, rate invoice.Decimal, ok bool) {
	switch code {
	case codeZeroDomestic:
		return invoice.VATZeroRated, zero, true
	case codeZeroIntraEU:
		return invoice.VATIntraCommunity, zero, true
	case codeZeroExport:
		return invoice.VATExport, zero, true
	case codeExempt:
		return invoice.VATExempt, zero, true
	case codeReverseCharge, codeServicesEU:
		return invoice.VATReverseCharge, zero, true
	case codeOutOfScope:
		return invoice.VATOutOfScope, invoice.Decimal{}, true
	}
	for _, s := range standardRates {
		if code == s {
			d, _ := invoice.ParseDecimal(s)
			return invoice.VATStandard, d, true
		}
	}
	return "", invoice.Decimal{}, false
}

// rateCode returns the rate code (P_12) of a VAT category and rate: the
// rate of the standard category, written without decimals when it has
// none, and the code of each other category that FA(3) has; "" for the
// categories it has not (L, M, B).
func rateCode(category string, rate invoice.Decimal) string {
	switch category {
	case invoice.VATStandard:
		if !rate.IsSet() {
			return ""
		}
		return trimZeros(rate).String()
	case invoice.VATZeroRated:
		return codeZeroDomestic
	case invoice.VATIntraCommunity:
		return codeZeroIntraEU
	case invoice.VATExport:
		return codeZeroExport
	case invoice.VATExempt:
		return codeExempt
	case invoice.VATReverseCharge:
		return codeReverseCharge
	case invoice.VATOutOfScope:
		return codeOutOfScope
	}
	return ""
}

// trimZeros removes the trailing zeros of the decimals of d.
func trimZeros(d invoice.Decimal) invoice.Decimal {
	for s := d.Scale(); s > 0; s-- {
		r := d.Round(s - 1)
		if r.Cmp(d) != 0 {
			break
		}
		d = r
	}
	return d
}

// units gives the unit of measure codes (UN/ECE Recommendation 20) of the
// usual Polish units (P_8A, compared in lower case); the first text of a
// code is the one that Marshal writes.
var units = []struct{ text, code string }{
	{"szt.", "H87"}, {"szt", "H87"}, {"kg", "KGM"}, {"g", "GRM"}, {"t", "TNE"},
	{"l", "LTR"}, {"m", "MTR"}, {"m2", "MTK"}, {"m3", "MTQ"}, {"km", "KMT"},
	{"godz.", "HUR"}, {"h", "HUR"}, {"dzień", "DAY"}, {"mies.", "MON"},
	{"kwh", "KWH"}, {"mwh", "MWH"}, {"usł.", "E48"}, {"kpl.", "SET"},
	{"op.", "PK"}, {"para", "PR"},
}

// unitCodes and unitTexts index units by text and by code.
var unitCodes, unitTexts = func() (map[string]string, map[string]string) {
	codes, texts := map[string]string{}, map[string]string{}
	for _, u := range units {
		codes[u.text] = u.code
		if _, ok := texts[u.code]; !ok {
			texts[u.code] = u.text
		}
	}
	texts["KWH"], texts["MWH"] = "kWh", "MWh"
	codes["kWh"], codes["MWh"] = "KWH", "MWH"
	return codes, texts
}()

// payment reads the payment data (Platnosc).
func (r *reader) payment(n *xmltree.Node) {
	r.fields(n, names("TerminPlatnosci", "RachunekBankowy"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "Zaplacono":
			r.paid = r.flag(c)
		case "DataZaplaty":
			r.pl.PaidDate = r.date(c)
		case "TerminPlatnosci":
			var t invoice.PaymentTerms
			h := r.hold(c, &t.Extensions)
			r.children(c, nil, func(k *xmltree.Node) bool {
				if k.Name != "Termin" {
					// TerminOpis.
					return false
				}
				t.DueDate = r.date(k)
				return true
			})
			r.release(h)
			r.inv.PaymentTerms = append(r.inv.PaymentTerms, t)
		case "FormaPlatnosci":
			r.form = r.text(c)
		case "PlatnoscInna":
			r.other = r.flag(c)
		case "OpisPlatnosci":
			r.otherText = r.text(c)
		case "RachunekBankowy":
			r.account(c)
		default:
			// ZnacznikZaplatyCzesciowej, ZaplataCzesciowa,
			// RachunekBankowyFaktora, Skonto, LinkDoPlatnosci and IPKSeF.
			return false
		}
		return true
	})
}

// account reads a bank account of the payee (TRachunekBankowy) as payment
// means: its number and its SWIFT code; the other data are kept as
// extensions.
func (r *reader) account(n *xmltree.Node) {
	var pm invoice.PaymentMeans
	h := r.hold(n, &pm.Extensions)
	r.children(n, nil, func(k *xmltree.Node) bool {
		switch k.Name {
		case "NrRB":
			if s := r.text(k); iban.MatchString(s) {
				pm.PayeeIBAN = s
			} else {
				pm.PayeeProprietaryID = s
			}
		case "SWIFT":
			pm.PayeeBIC = r.text(k)
		default:
			// RachunekWlasnyBanku, NazwaBanku and OpisRachunku.
			return false
		}
		return true
	})
	r.release(h)
	r.accounts = append(r.accounts, pm)
}

// iban matches an IBAN; a Polish account number of 26 digits (NRB), the
// IBAN without its country code, is a proprietary identifier.
var iban = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[0-9A-Za-z]{11,30}$`)

// transaction reads the terms of the transaction (WarunkiTransakcji): the
// number of the first contract (Umowy) and of the first order (Zamowienia)
// that give one are the contract and purchase order references (BT-12,
// BT-13); their dates, the other contracts and orders and the other terms
// are kept as extensions.
func (r *reader) transaction(n *xmltree.Node) {
	inv := r.inv
	reference := func(c *xmltree.Node, number string, ref *string) bool {
		if *ref != "" || !r.hasChild(c, number) {
			return false
		}
		r.fields(c, nil, func(k *xmltree.Node) bool {
			if k.Name != number {
				return false
			}
			*ref = r.text(k)
			return true
		})
		return *ref != ""
	}
	r.fields(n, names("Umowy", "Zamowienia"), func(c *xmltree.Node) bool {
		switch c.Name {
		case "Umowy":
			return reference(c, "NrUmowy", &inv.ContractReference)
		case "Zamowienia":
			return reference(c, "NrZamowienia", &inv.PurchaseOrderReference)
		}
		return false
	})
}

// hasChild reports whether n has a child element of the format named name
// with a value.
func (r *reader) hasChild(n *xmltree.Node, name string) bool {
	for _, c := range n.Children {
		if c.Name == name && r.format(c) && strings.TrimSpace(c.Text) != "" && len(c.Children) == 0 {
			return true
		}
	}
	return false
}

// footer reads the footer of the invoice (Stopka): each information
// (Informacje/StopkaFaktury) is a note (BG-1); the registers (Rejestry) are
// kept as extensions.
func (r *reader) footer(n *xmltree.Node) {
	r.fields(n, names("Informacje"), func(c *xmltree.Node) bool {
		if c.Name != "Informacje" {
			return false
		}
		var note invoice.Note
		h := r.hold(c, &note.Extensions)
		r.children(c, nil, func(k *xmltree.Node) bool {
			if k.Name != "StopkaFaktury" {
				return false
			}
			note.Content = r.text(k)
			return true
		})
		r.release(h)
		r.inv.Notes = append(r.inv.Notes, note)
		return true
	})
}

// group is a group of the totals of FA(3) by VAT rate: the suffix of its
// elements, its net amount (P_13_x), VAT amount (P_14_x) and VAT amount in
// zlotys (P_14_xW), its VAT category and the rates of its lines, the first
// one being the rate of the group when no line gives it.
type group struct {
	id, net, vat, vatPLN string
	category             string
	rates                []string
	reason               string // exemption reason code (VATEX)
}

// groups lists the groups of the totals in the order of the schema.
var groups = []group{
	{"1", "P_13_1", "P_14_1", "P_14_1W", invoice.VATStandard, []string{"23", "22"}, ""},
	{"2", "P_13_2", "P_14_2", "P_14_2W", invoice.VATStandard, []string{"8", "7"}, ""},
	{"3", "P_13_3", "P_14_3", "P_14_3W", invoice.VATStandard, []string{"5"}, ""},
	{"4", "P_13_4", "P_14_4", "P_14_4W", invoice.VATStandard, []string{"4", "3"}, ""},
	{"5", "P_13_5", "P_14_5", "", invoice.VATStandard, nil, ""},
	{"6_1", "P_13_6_1", "", "", invoice.VATZeroRated, nil, ""},
	{"6_2", "P_13_6_2", "", "", invoice.VATIntraCommunity, nil, vatexIntraEU},
	{"6_3", "P_13_6_3", "", "", invoice.VATExport, nil, vatexExport},
	{"7", "P_13_7", "", "", invoice.VATExempt, nil, ""},
	{"8", "P_13_8", "", "", invoice.VATOutOfScope, nil, vatexOutOfScope},
	{"9", "P_13_9", "", "", invoice.VATReverseCharge, nil, vatexReverseCharge},
	{"10", "P_13_10", "", "", invoice.VATReverseCharge, nil, vatexReverseCharge},
	{"11", "P_13_11", "", "", invoice.VATExempt, nil, ""},
}

// Exemption reason codes (VATEX) of the groups whose category requires
// one in EN 16931, and of the margin schemes (PMarzy).
const (
	vatexIntraEU       = "VATEX-EU-IC"
	vatexExport        = "VATEX-EU-G"
	vatexOutOfScope    = "VATEX-EU-O"
	vatexReverseCharge = "VATEX-EU-AE"
)

// reasonDiscount is the allowance reason code (UNTDID 5189) of the discount
// of a line (P_10): Discount.
const reasonDiscount = "95"

// marginReasons gives the exemption reason code (VATEX) of each margin
// scheme (invoice.Poland.Margin): travel agents, second-hand goods, works
// of art, collectors' items and antiques.
var marginReasons = map[string]string{"2": "VATEX-EU-D", "3_1": "VATEX-EU-F", "3_2": "VATEX-EU-I", "3_3": "VATEX-EU-J"}

// isTotal reports whether name is an element of the totals by VAT rate.
func isTotal(name string) bool {
	for _, g := range groups {
		if name == g.net || name == g.vat || name == g.vatPLN && name != "" {
			return true
		}
	}
	return false
}

// paymentForms gives the payment means type code (UNTDID 4461) of each form
// of payment (TFormaPlatnosci): cash, card, voucher, cheque, credit, credit
// transfer and mobile payment.
var paymentForms = map[string]string{"1": "10", "2": "48", "3": "ZZZ", "4": "20", "5": "ZZZ", "6": "30", "7": "68"}

// currencyPLN is the currency of the amounts in zlotys.
const currencyPLN = "PLN"

// finish derives the EN 16931 data of the invoice from what was read: the
// type code, the VAT breakdown, the totals and the payment means.
func (r *reader) finish() {
	inv, pl := r.inv, r.pl
	inv.TypeCode = typeCodes[pl.Kind]
	if inv.TypeCode == invoice.TypeCommercialInvoice && pl.Kind == kindVAT && pl.SelfBilling {
		inv.TypeCode = invoice.TypeSelfBilledInvoice
	}
	var net, vat, vatPLN invoice.Decimal
	add := func(sum *invoice.Decimal, d invoice.Decimal) {
		if d.IsSet() {
			*sum = sum.Add(d)
		}
	}
	for _, g := range groups {
		gn, gv := r.totals[g.net], r.totals[g.vat]
		if !gn.IsSet() && !gv.IsSet() {
			continue
		}
		vb := invoice.VATBreakdown{CategoryCode: g.category, TaxableAmount: gn, TaxAmount: gv, ExemptionReasonCode: g.reason}
		if !vb.TaxAmount.IsSet() {
			vb.TaxAmount = zero
		}
		switch g.category {
		case invoice.VATStandard:
			vb.Rate = r.groupRate(g)
		case invoice.VATOutOfScope:
		default:
			vb.Rate = zero
		}
		switch {
		case g.id == "7" && pl.Exemption != nil:
			vb.ExemptionReason = pl.Exemption.Text
		case g.id == "11":
			vb.ExemptionReasonCode = marginReasons[pl.Margin]
		}
		pv := new(invoice.PolandVAT)
		if g.vatPLN != "" {
			pv.TaxAmountPLN = r.totals[g.vatPLN]
			add(&vatPLN, pv.TaxAmountPLN)
		}
		if groupOf(&vb) != g.id {
			pv.Group = g.id
		}
		if *pv != (invoice.PolandVAT{}) {
			vb.Poland = pv
		}
		add(&net, vb.TaxableAmount)
		add(&vat, vb.TaxAmount)
		inv.VATBreakdown = append(inv.VATBreakdown, vb)
	}
	t := &inv.Totals
	if len(inv.Lines) > 0 {
		for i := range inv.Lines {
			add(&t.LineTotal, inv.Lines[i].NetAmount)
		}
	} else {
		t.LineTotal = net
	}
	if len(inv.VATBreakdown) > 0 {
		t.TaxBasisTotal, t.TaxTotal = net, vat
	}
	if vatPLN.IsSet() && inv.Currency != currencyPLN {
		inv.TaxCurrency, t.TaxTotalInTaxCurrency = currencyPLN, vatPLN
	}
	if r.paid && t.GrandTotal.IsSet() {
		t.PaidAmount = t.GrandTotal
	}
	if t.GrandTotal.IsSet() {
		t.DuePayable = t.GrandTotal
		if t.PaidAmount.IsSet() {
			t.DuePayable = t.GrandTotal.Sub(t.PaidAmount)
		}
	}
	r.paymentMeans(paymentForms)
}

// paymentMeans sets the payment means of the invoice from the form of
// payment, coded by forms, and the bank accounts read: one per bank
// account, or one for the form of payment alone.
func (r *reader) paymentMeans(forms map[string]string) {
	inv, pl := r.inv, r.pl
	code, info := forms[r.form], ""
	if code == "ZZZ" {
		pl.PaymentForm = r.form
	}
	if r.other {
		code, info = "ZZZ", r.otherText
	}
	switch {
	case len(r.accounts) > 0:
		for i := range r.accounts {
			r.accounts[i].TypeCode = code
		}
		r.accounts[0].Information = info
		inv.PaymentMeans = r.accounts
	case code != "" || info != "":
		inv.PaymentMeans = []invoice.PaymentMeans{{TypeCode: code, Information: info}}
	}
}

// groupRate returns the rate of the group g of the standard category: the
// rate of its first line, otherwise its first rate. The group of the
// one-stop shop takes the rate of its first line (P_12_XII), none without.
func (r *reader) groupRate(g group) invoice.Decimal {
	for i := range r.inv.Lines {
		l := &r.inv.Lines[i]
		if l.VATCategoryCode != invoice.VATStandard {
			continue
		}
		oss := l.Poland != nil && l.Poland.OSS
		if g.id == "5" {
			if oss {
				return l.VATRate
			}
			continue
		}
		if oss {
			continue
		}
		for _, s := range g.rates {
			if rateCode(invoice.VATStandard, l.VATRate) == s {
				return l.VATRate
			}
		}
	}
	if len(g.rates) == 0 {
		return invoice.Decimal{}
	}
	d, _ := invoice.ParseDecimal(g.rates[0])
	return d
}

// groupOf returns the group of the totals of a VAT breakdown: the one of
// its national block when it has one, otherwise the one of its category,
// rate and exemption reason code; "" for a category that FA(3) does not
// have.
func groupOf(vb *invoice.VATBreakdown) string {
	if vb.Poland != nil && vb.Poland.Group != "" {
		return vb.Poland.Group
	}
	switch vb.CategoryCode {
	case invoice.VATStandard:
		code := rateCode(vb.CategoryCode, vb.Rate)
		for _, g := range groups[:4] {
			for _, s := range g.rates {
				if code == s {
					return g.id
				}
			}
		}
		return "1"
	case invoice.VATExempt:
		for _, c := range marginReasons {
			if vb.ExemptionReasonCode == c {
				return "11"
			}
		}
		return "7"
	case invoice.VATReverseCharge:
		return "10"
	}
	for _, g := range groups[5:] {
		if g.category == vb.CategoryCode {
			return g.id
		}
	}
	return ""
}

// Kinds of invoice (TRodzajFaktury).
const (
	kindVAT         = "VAT"
	kindCorrection  = "KOR"
	kindAdvance     = "ZAL"
	kindSettlement  = "ROZ"
	kindSimplified  = "UPR"
	kindAdvanceCorr = "KOR_ZAL"
	kindSettleCorr  = "KOR_ROZ"
)

// typeCodes gives the invoice type code (BT-3) of each kind of invoice.
var typeCodes = map[string]string{
	kindVAT: invoice.TypeCommercialInvoice, kindCorrection: invoice.TypeCorrectedInvoice,
	kindAdvance: invoice.TypePrepaymentInvoice, kindSettlement: invoice.TypeCommercialInvoice,
	kindSimplified: invoice.TypeCommercialInvoice, kindAdvanceCorr: invoice.TypeCorrectedInvoice,
	kindSettleCorr: invoice.TypeCorrectedInvoice,
}
