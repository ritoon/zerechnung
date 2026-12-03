package verifactu

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// ErrNotRecord is wrapped by the error of ParseRecord and ParseBatch when
// the root element of the document is not the one they read.
var ErrNotRecord = errors.New("verifactu: not a VERI*FACTU record")

// namespaceSignature is the namespace of XML Signature, that of the
// signature of a record (ds:Signature).
const namespaceSignature = "http://www.w3.org/2000/09/xmldsig#"

// Issue is a part of a document that ParseRecord or ParseBatch could not
// read: a value that does not have the format of its element, or an element
// or attribute that the schemas do not define.
type Issue struct {
	Path    string // location of the element, as given by xmltree.Node.Path
	Line    int    // line of the element in the document, 1-based
	Message string
	// Undefined is set when the part is not defined by the schemas: an
	// element, an attribute, text, or an element repeated more often than
	// the schemas allow. It is unset for a value that cannot be read.
	Undefined bool
}

// String formats the issue as "line <Line>: <Path>: <Message>".
func (i Issue) String() string {
	return "line " + strconv.Itoa(i.Line) + ": " + i.Path + ": " + i.Message
}

// IssuesError is the error returned by ParseRecord and ParseBatch, with what
// they read, when some parts of the document could not be read. Everything
// else was read: a value that cannot be read leaves its field empty.
type IssuesError struct {
	Issues []Issue
}

// Error gives the number of issues and the first one.
func (e *IssuesError) Error() string {
	if len(e.Issues) == 1 {
		return "verifactu: unread part at " + e.Issues[0].String()
	}
	return "verifactu: " + strconv.Itoa(len(e.Issues)) + " unread parts, first at " + e.Issues[0].String()
}

// ParseRecord reads a document whose root element is a record:
// RegistroAlta or RegistroAnulacion, in the namespace of
// SuministroInformacion.xsd.
//
// It fails, with a nil record, only when data is not well-formed XML or its
// root is not a record (the error then wraps ErrNotRecord). When some values
// cannot be read, or the document holds elements or attributes that the
// schema does not define, ParseRecord returns the record with the
// corresponding fields empty and an *IssuesError listing them.
//
// Reading is tolerant: any namespace prefix is accepted, elements are
// recognized in any order, values are trimmed, and a single element that
// occurs more than once is read once, the others being reported. The dates
// are read DD-MM-YYYY, FechaHoraHusoGenRegistro as an xs:dateTime with its
// time zone, the amounts as decimals that keep their decimals. The text of
// CuotaTotal, ImporteTotal and FechaHoraHusoGenRegistro is kept when Marshal
// would write the value otherwise (+12.30, 2024-01-01T18:20:30Z…), so that
// HashInput and Marshal give the text read. The signature of the record
// (ds:Signature) is reported, not read: the package neither signs nor
// verifies the records.
func ParseRecord(data []byte) (Record, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("verifactu: %w", err)
	}
	if root.Space != NamespaceRecord || root.Name != "RegistroAlta" && root.Name != "RegistroAnulacion" {
		return nil, notRecord(root, "RegistroAlta or RegistroAnulacion", NamespaceRecord)
	}
	var r reader
	rec := r.record(root)
	if len(r.issues) > 0 {
		return rec, &IssuesError{Issues: r.issues}
	}
	return rec, nil
}

// ParseBatch reads a submission of records: a document whose root element is
// RegFactuSistemaFacturacion, in the namespace of SuministroLR.xsd. It reads
// the header and the records in the order of the document, as ParseRecord
// reads them, and fails or reports the parts it cannot read as ParseRecord
// does.
func ParseBatch(data []byte) (*Batch, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("verifactu: %w", err)
	}
	if root.Space != NamespaceBatch || root.Name != "RegFactuSistemaFacturacion" {
		return nil, notRecord(root, "RegFactuSistemaFacturacion", NamespaceBatch)
	}
	var r reader
	b := &Batch{}
	r.elems(root, NamespaceBatch, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Cabecera":
			r.header(c, &b.Header)
		case "RegistroFactura":
			r.elems(c, NamespaceRecord, func(c *xmltree.Node) bool {
				if c.Name != "RegistroAlta" && c.Name != "RegistroAnulacion" {
					return false
				}
				b.Records = append(b.Records, r.record(c))
				return true
			})
		default:
			return false
		}
		return true
	}, "RegistroFactura")
	if len(r.issues) > 0 {
		return b, &IssuesError{Issues: r.issues}
	}
	return b, nil
}

func notRecord(root *xmltree.Node, want, ns string) error {
	return fmt.Errorf("%w: the root element is %s in namespace %q, not %s in namespace %q", ErrNotRecord, root.Name, root.Space, want, ns)
}

// reader reads a document and collects the issues.
type reader struct {
	issues []Issue
}

func (r *reader) invalid(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg})
}

func (r *reader) undefined(n *xmltree.Node, msg string) {
	r.issues = append(r.issues, Issue{Path: n.Path(), Line: n.Line, Message: msg, Undefined: true})
}

// elems reads the child elements of n, which must be in namespace ns, with
// f, which returns false for an element it does not know. An element that f
// does not know or that is in another namespace, and the second occurrence
// of an element that is not one of the repeatable ones (many), are reported
// and not read. So are the attributes of n other than those of the XML
// Schema instance, and its text.
func (r *reader) elems(n *xmltree.Node, ns string, f func(c *xmltree.Node) bool, many ...string) {
	r.attrs(n)
	if trim(n.Text) != "" {
		r.undefined(n, n.Name+" holds elements, not text: its text is not read")
	}
	var seen []string
	for _, c := range n.Children {
		switch {
		case c.Space == namespaceSignature && c.Name == "Signature":
			r.undefined(c, "the signature of the record is not read: package verifactu neither signs nor verifies the records (Orden HAC/1177/2024, article 14)")
			continue
		case c.Space != ns:
			r.undefined(c, "element "+c.Name+" in namespace "+strconv.Quote(c.Space)+" is not an element of "+n.Name+": it is not read")
			continue
		}
		if !slices.Contains(many, c.Name) {
			if slices.Contains(seen, c.Name) {
				r.undefined(c, c.Name+" occurs more than once in "+n.Name+", where the schema allows it once: only the first is read")
				continue
			}
			seen = append(seen, c.Name)
		}
		if !f(c) {
			r.undefined(c, c.Name+" is not an element of "+n.Name+": it is not read")
		}
	}
}

// fields reads the child elements of n, in the namespace of the records.
func (r *reader) fields(n *xmltree.Node, f func(c *xmltree.Node) bool, many ...string) {
	r.elems(n, NamespaceRecord, f, many...)
}

// attrs reports the attributes of n, which the schemas do not define, but
// those of the XML Schema instance (xsi:schemaLocation…), recognized by
// their conventional prefix.
func (r *reader) attrs(n *xmltree.Node) {
	for _, a := range n.Attrs {
		if a.Prefix == "xsi" {
			continue
		}
		name := a.Name
		if a.Prefix != "" {
			name = a.Prefix + ":" + a.Name
		}
		r.undefined(n, "attribute "+name+" of "+n.Name+" is not defined by the schema: it is not read")
	}
}

// text returns the trimmed text of the leaf n. Its attributes and child
// elements are reported.
func (r *reader) text(n *xmltree.Node) string {
	r.attrs(n)
	for _, c := range n.Children {
		r.undefined(c, "element "+c.Name+" in "+n.Name+", which holds a value: it is not read")
	}
	return trim(n.Text)
}

// date reads a date DD-MM-YYYY (type fecha).
func (r *reader) date(n *xmltree.Node) invoice.Date {
	s := r.text(n)
	d, ok := parseDate(s)
	if !ok {
		r.invalid(n, "invalid date "+strconv.Quote(s)+": the format is DD-MM-YYYY (type fecha)")
	}
	return d
}

// parseDate reads a date DD-MM-YYYY; an empty s gives the zero date.
func parseDate(s string) (invoice.Date, bool) {
	if s == "" {
		return invoice.Date{}, true
	}
	if len(s) != 10 || s[2] != '-' || s[5] != '-' || !isDigits(s[:2]) || !isDigits(s[3:5]) || !isDigits(s[6:]) {
		return invoice.Date{}, false
	}
	day, _ := strconv.Atoi(s[:2])
	month, _ := strconv.Atoi(s[3:5])
	year, _ := strconv.Atoi(s[6:])
	d := invoice.NewDate(year, time.Month(month), day)
	if !d.Valid() {
		return invoice.Date{}, false
	}
	return d, true
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return s != ""
}

// decimal reads an amount or a rate; text is the text read when the value
// would be written otherwise.
func (r *reader) decimal(n *xmltree.Node) (d invoice.Decimal, text string) {
	s := r.text(n)
	if s == "" {
		return invoice.Decimal{}, ""
	}
	d, err := invoice.ParseDecimal(s)
	if err != nil {
		r.invalid(n, "invalid amount "+strconv.Quote(s)+": "+err.Error())
		return invoice.Decimal{}, ""
	}
	if d.String() != s {
		text = s
	}
	return d, text
}

func (r *reader) amount(n *xmltree.Node) invoice.Decimal {
	d, _ := r.decimal(n)
	return d
}

func (r *reader) keptAmount(n *xmltree.Node, k *keptDecimal) invoice.Decimal {
	d, text := r.decimal(n)
	*k = keptDecimal{v: d, text: text}
	return d
}

// generated reads FechaHoraHusoGenRegistro, an xs:dateTime with its time
// zone.
func (r *reader) generated(n *xmltree.Node, k *keptTime) time.Time {
	s := r.text(n)
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		if _, err := time.Parse("2006-01-02T15:04:05.999999999", s); err == nil {
			r.invalid(n, "the date and time "+strconv.Quote(s)+" has no time zone, which the record holds (Orden HAC/1177/2024, article 13, 1, a), 8.º)")
		} else {
			r.invalid(n, "invalid date and time "+strconv.Quote(s)+": the format is an xs:dateTime with its time zone, such as 2024-01-01T19:20:30+01:00")
		}
		return time.Time{}
	}
	if formatTime(t) != s {
		*k = keptTime{v: t, text: s}
	}
	return t
}

func (r *reader) record(n *xmltree.Node) Record {
	if n.Name == "RegistroAnulacion" {
		return r.anulacion(n)
	}
	return r.alta(n)
}

func (r *reader) alta(n *xmltree.Node) *Alta {
	a := &Alta{}
	chained := false
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "IDVersion":
			a.Version = r.text(c)
		case "IDFactura":
			a.ID = r.invoiceID(c, "")
		case "RefExterna":
			a.ExternalRef = r.text(c)
		case "NombreRazonEmisor":
			a.IssuerName = r.text(c)
		case "Subsanacion":
			a.Correction = r.text(c)
		case "RechazoPrevio":
			a.PreviousRejection = r.text(c)
		case "TipoFactura":
			a.Type = r.text(c)
		case "TipoRectificativa":
			a.CorrectiveType = r.text(c)
		case "FacturasRectificadas":
			a.Corrected = r.ids(c, "IDFacturaRectificada")
		case "FacturasSustituidas":
			a.Replaced = r.ids(c, "IDFacturaSustituida")
		case "ImporteRectificacion":
			a.CorrectionAmount = r.correction(c)
		case "FechaOperacion":
			a.OperationDate = r.date(c)
		case "DescripcionOperacion":
			a.Description = r.text(c)
		case "FacturaSimplificadaArt7273":
			a.Simplified = r.text(c)
		case "FacturaSinIdentifDestinatarioArt61d":
			a.NoRecipient = r.text(c)
		case "Macrodato":
			a.Macrodato = r.text(c)
		case "EmitidaPorTerceroODestinatario":
			a.IssuedBy = r.text(c)
		case "Tercero":
			p := r.party(c)
			a.ThirdParty = &p
		case "Destinatarios":
			r.fields(c, func(c *xmltree.Node) bool {
				if c.Name != "IDDestinatario" {
					return false
				}
				a.Recipients = append(a.Recipients, r.party(c))
				return true
			}, "IDDestinatario")
		case "Cupon":
			a.Coupon = r.text(c)
		case "Desglose":
			r.fields(c, func(c *xmltree.Node) bool {
				if c.Name != "DetalleDesglose" {
					return false
				}
				a.Breakdown = append(a.Breakdown, r.detail(c))
				return true
			}, "DetalleDesglose")
		case "CuotaTotal":
			a.TaxTotal = r.keptAmount(c, &a.read.taxTotal)
		case "ImporteTotal":
			a.Total = r.keptAmount(c, &a.read.total)
		case "Encadenamiento":
			chained = true
			a.Previous = r.chain(c)
		case "SistemaInformatico":
			a.System = r.system(c)
		case "FechaHoraHusoGenRegistro":
			a.Generated = r.generated(c, &a.read.generated)
		case "NumRegistroAcuerdoFacturacion":
			a.AgreementNumber = r.text(c)
		case "IdAcuerdoSistemaInformatico":
			a.SystemAgreementID = r.text(c)
		case "TipoHuella":
			a.HashType = r.text(c)
		case "Huella":
			a.Hash = r.text(c)
		default:
			return false
		}
		return true
	})
	if !chained {
		r.invalid(n, "Encadenamiento is missing: the record is read as the first of its chain")
	}
	return a
}

func (r *reader) anulacion(n *xmltree.Node) *Anulacion {
	a := &Anulacion{}
	chained := false
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "IDVersion":
			a.Version = r.text(c)
		case "IDFactura":
			a.ID = r.invoiceID(c, "Anulada")
		case "RefExterna":
			a.ExternalRef = r.text(c)
		case "SinRegistroPrevio":
			a.NoPreviousRecord = r.text(c)
		case "RechazoPrevio":
			a.PreviousRejection = r.text(c)
		case "GeneradoPor":
			a.GeneratedBy = r.text(c)
		case "Generador":
			p := r.party(c)
			a.Generator = &p
		case "Encadenamiento":
			chained = true
			a.Previous = r.chain(c)
		case "SistemaInformatico":
			a.System = r.system(c)
		case "FechaHoraHusoGenRegistro":
			a.Generated = r.generated(c, &a.read.generated)
		case "TipoHuella":
			a.HashType = r.text(c)
		case "Huella":
			a.Hash = r.text(c)
		default:
			return false
		}
		return true
	})
	if !chained {
		r.invalid(n, "Encadenamiento is missing: the record is read as the first of its chain")
	}
	return a
}

func (r *reader) invoiceID(n *xmltree.Node, suffix string) InvoiceID {
	var id InvoiceID
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "IDEmisorFactura" + suffix:
			id.Issuer = r.text(c)
		case "NumSerieFactura" + suffix:
			id.Number = r.text(c)
		case "FechaExpedicionFactura" + suffix:
			id.Date = r.date(c)
		default:
			return false
		}
		return true
	})
	return id
}

func (r *reader) ids(n *xmltree.Node, item string) []InvoiceID {
	var ids []InvoiceID
	r.fields(n, func(c *xmltree.Node) bool {
		if c.Name != item {
			return false
		}
		ids = append(ids, r.invoiceID(c, ""))
		return true
	}, item)
	return ids
}

func (r *reader) correction(n *xmltree.Node) *CorrectionAmount {
	ca := &CorrectionAmount{}
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "BaseRectificada":
			ca.Base = r.amount(c)
		case "CuotaRectificada":
			ca.Tax = r.amount(c)
		case "CuotaRecargoRectificado":
			ca.Surcharge = r.amount(c)
		default:
			return false
		}
		return true
	})
	return ca
}

// party reads a party, its NIF or its IDOtro.
func (r *reader) party(n *xmltree.Node) Party {
	var p Party
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "NombreRazon":
			p.Name = r.text(c)
		case "NIF":
			p.NIF = r.text(c)
		case "IDOtro":
			p.Other = r.otherID(c)
		default:
			return false
		}
		return true
	})
	return p
}

func (r *reader) otherID(n *xmltree.Node) *OtherID {
	o := &OtherID{}
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "CodigoPais":
			o.Country = r.text(c)
		case "IDType":
			o.Type = r.text(c)
		case "ID":
			o.ID = r.text(c)
		default:
			return false
		}
		return true
	})
	return o
}

func (r *reader) detail(n *xmltree.Node) Detail {
	var d Detail
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Impuesto":
			d.Tax = r.text(c)
		case "ClaveRegimen":
			d.Regime = r.text(c)
		case "CalificacionOperacion":
			d.Qualification = r.text(c)
		case "OperacionExenta":
			d.Exemption = r.text(c)
		case "TipoImpositivo":
			d.Rate = r.amount(c)
		case "BaseImponibleOimporteNoSujeto":
			d.Base = r.amount(c)
		case "BaseImponibleACoste":
			d.CostBase = r.amount(c)
		case "CuotaRepercutida":
			d.TaxAmount = r.amount(c)
		case "TipoRecargoEquivalencia":
			d.SurchargeRate = r.amount(c)
		case "CuotaRecargoEquivalencia":
			d.Surcharge = r.amount(c)
		default:
			return false
		}
		return true
	})
	return d
}

// chain reads Encadenamiento: nil for PrimerRegistro.
func (r *reader) chain(n *xmltree.Node) *Link {
	var l *Link
	first := false
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "PrimerRegistro":
			first = true
			if v := r.text(c); v != "S" {
				r.invalid(c, "PrimerRegistro is "+strconv.Quote(v)+", not S, its only value: the record is read as the first of its chain")
			}
		case "RegistroAnterior":
			l = &Link{}
			r.fields(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "IDEmisorFactura":
					l.Issuer = r.text(c)
				case "NumSerieFactura":
					l.Number = r.text(c)
				case "FechaExpedicionFactura":
					l.Date = r.date(c)
				case "Huella":
					l.Hash = r.text(c)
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
	switch {
	case first && l != nil:
		r.invalid(n, "Encadenamiento holds both PrimerRegistro and RegistroAnterior: RegistroAnterior is read")
	case !first && l == nil:
		r.invalid(n, "Encadenamiento holds neither PrimerRegistro nor RegistroAnterior: the record is read as the first of its chain")
	}
	return l
}

func (r *reader) system(n *xmltree.Node) System {
	var s System
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "NombreRazon":
			s.Producer = r.text(c)
		case "NIF":
			s.ProducerNIF = r.text(c)
		case "IDOtro":
			s.ProducerOther = r.otherID(c)
		case "NombreSistemaInformatico":
			s.Name = r.text(c)
		case "IdSistemaInformatico":
			s.ID = r.text(c)
		case "Version":
			s.Version = r.text(c)
		case "NumeroInstalacion":
			s.InstallationNumber = r.text(c)
		case "TipoUsoPosibleSoloVerifactu":
			s.OnlyVeriFactu = r.text(c)
		case "TipoUsoPosibleMultiOT":
			s.MultipleTaxpayers = r.text(c)
		case "IndicadorMultiplesOT":
			s.SeveralTaxpayers = r.text(c)
		default:
			return false
		}
		return true
	})
	return s
}

func (r *reader) header(n *xmltree.Node, h *Header) {
	r.fields(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "ObligadoEmision":
			h.Taxpayer = r.party(c)
		case "Representante":
			p := r.party(c)
			h.Representative = &p
		case "RemisionVoluntaria":
			v := &Voluntary{}
			r.fields(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "FechaFinVeriFactu":
					v.EndDate = r.date(c)
				case "Incidencia":
					v.Incident = r.text(c)
				default:
					return false
				}
				return true
			})
			h.Voluntary = v
		case "RemisionRequerimiento":
			q := &Requirement{}
			r.fields(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "RefRequerimiento":
					q.Ref = r.text(c)
				case "FinRequerimiento":
					q.End = r.text(c)
				default:
					return false
				}
				return true
			})
			h.Requirement = q
		default:
			return false
		}
		return true
	})
}
