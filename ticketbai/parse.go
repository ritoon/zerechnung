package ticketbai

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ritoon/zerechnung/internal/xmltree"
	"github.com/ritoon/zerechnung/invoice"
)

// ErrNotTicketBAI is wrapped by the error of Parse when the root element of
// the document is neither TicketBai nor AnulaTicketBai in its namespace.
var ErrNotTicketBAI = errors.New("ticketbai: not a TicketBAI file")

// namespaceSignature is the namespace of XML Signature, that of the
// signature of a file (ds:Signature).
const namespaceSignature = "http://www.w3.org/2000/09/xmldsig#"

// Issue is a part of a document that Parse could not read: a value that
// does not have the format of its element, or an element or attribute that
// the schemas do not define.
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

// IssuesError is the error returned by Parse, with what it read, when some
// parts of the document could not be read. Everything else was read: a
// value that cannot be read leaves its field empty.
type IssuesError struct {
	Issues []Issue
}

// Error gives the number of issues and the first one.
func (e *IssuesError) Error() string {
	if len(e.Issues) == 1 {
		return "ticketbai: unread part at " + e.Issues[0].String()
	}
	return "ticketbai: " + strconv.Itoa(len(e.Issues)) + " unread parts, first at " + e.Issues[0].String()
}

// Parse reads a TicketBAI file: an *Invoice for a document whose root
// element is TicketBai, a *Cancellation for AnulaTicketBai, each in the
// namespace of its schema.
//
// It fails, with a nil file, only when data is not well-formed XML or its
// root is not a TicketBAI file (the error then wraps ErrNotTicketBAI). When
// some values cannot be read, or the document holds elements or attributes
// that the schemas do not define, Parse returns the file with the
// corresponding fields empty and an *IssuesError listing them.
//
// Reading is tolerant: any prefix is accepted for the namespace of the
// root, elements are recognized in any order, values are trimmed, and a
// single element that occurs more than once is read once, the others being
// reported. The elements under the root must be in no namespace, as the
// schemas declare them. The dates are read DD-MM-YYYY, the amounts as
// decimals that keep their decimals, and the text of ImporteTotalFactura is
// kept when Marshal would write it otherwise (+12.30, 12.), since the QR
// code holds it as the file does. Of the signature (ds:Signature), Parse
// reads only the value, SignatureValue, its white space removed; a file
// without signature is read without issue. ReadSignature verifies the
// signature.
func Parse(data []byte) (File, error) {
	root, err := xmltree.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("ticketbai: %w", err)
	}
	var r reader
	var f File
	switch {
	case root.Space == NamespaceInvoice && root.Name == "TicketBai":
		f = r.invoice(root)
	case root.Space == NamespaceCancellation && root.Name == "AnulaTicketBai":
		f = r.cancellation(root)
	default:
		return nil, fmt.Errorf("%w: the root element is %s in namespace %q, not TicketBai in namespace %q or AnulaTicketBai in namespace %q",
			ErrNotTicketBAI, root.Name, root.Space, NamespaceInvoice, NamespaceCancellation)
	}
	if len(r.issues) > 0 {
		return f, &IssuesError{Issues: r.issues}
	}
	return f, nil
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

// elems reads the child elements of n, which must be in no namespace but
// the signature under the root, with f, which returns false for an element
// it does not know. An element that f does not know or that is in a
// namespace, and the second occurrence of an element that is not one of the
// repeatable ones (many), are reported and not read. So are the attributes
// of n other than those of the XML Schema instance, and its text.
func (r *reader) elems(n *xmltree.Node, f func(c *xmltree.Node) bool, many ...string) {
	r.attrs(n)
	if trim(n.Text) != "" {
		r.undefined(n, n.Name+" holds elements, not text: its text is not read")
	}
	var seen []string
	for _, c := range n.Children {
		name := c.Name
		switch {
		case c.Space == "":
		case n.Parent == nil && c.Space == namespaceSignature && c.Name == "Signature":
			name = "ds:Signature"
		default:
			r.undefined(c, "element "+c.Name+" in namespace "+strconv.Quote(c.Space)+" is not an element of "+n.Name+
				", whose elements are in no namespace: it is not read")
			continue
		}
		if !slices.Contains(many, name) {
			if slices.Contains(seen, name) {
				r.undefined(c, name+" occurs more than once in "+n.Name+", where the schema allows it once: only the first is read")
				continue
			}
			seen = append(seen, name)
		}
		if !f(c) {
			r.undefined(c, c.Name+" is not an element of "+n.Name+": it is not read")
		}
	}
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

func trim(s string) string { return strings.Trim(s, " \t\r\n") }

// date reads a date DD-MM-YYYY (FechaType).
func (r *reader) date(n *xmltree.Node) invoice.Date {
	s := r.text(n)
	d, ok := parseDate(s)
	if !ok {
		r.invalid(n, "invalid date "+strconv.Quote(s)+": the format is DD-MM-YYYY (FechaType)")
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

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return s != ""
}

// isDecimal reports whether s has the form of the amounts and rates of the
// schemas: a sign when signed is set, digits, then a point followed by
// digits or not (ImporteSgn12.2Type, ImporteSgn12.8Type, Tipo3.2Type).
func isDecimal(s string, signed bool) bool {
	if signed && s != "" && (s[0] == '+' || s[0] == '-') {
		s = s[1:]
	}
	whole, frac, dot := strings.Cut(s, ".")
	return isDigits(whole) && (!dot || frac == "" || isDigits(frac))
}

// decimal reads an amount (signed) or a rate; text is the text read when
// the value would be written otherwise.
func (r *reader) decimal(n *xmltree.Node, signed bool) (d invoice.Decimal, text string) {
	s := r.text(n)
	if s == "" {
		return invoice.Decimal{}, ""
	}
	if !isDecimal(s, signed) {
		if signed {
			r.invalid(n, "invalid amount "+strconv.Quote(s)+": the format is digits, a point and decimals, with a sign or not")
		} else {
			r.invalid(n, "invalid rate "+strconv.Quote(s)+": the format is digits, a point and decimals, without sign (Tipo3.2Type)")
		}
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
	d, _ := r.decimal(n, true)
	return d
}

func (r *reader) rate(n *xmltree.Node) invoice.Decimal {
	d, _ := r.decimal(n, false)
	return d
}

// signature reads the value of the signature of the file, its white space
// removed.
func (r *reader) signature(n *xmltree.Node) string {
	v := n.Elem("SignatureValue")
	if v == nil || v.Space != namespaceSignature {
		r.invalid(n, "the signature has no SignatureValue: its value is not read")
		return ""
	}
	return strings.Map(func(c rune) rune {
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			return -1
		}
		return c
	}, v.Text)
}

func (r *reader) version(n *xmltree.Node) string {
	var v string
	r.elems(n, func(c *xmltree.Node) bool {
		if c.Name != "IDVersionTBAI" {
			return false
		}
		v = r.text(c)
		return true
	})
	return v
}

func (r *reader) issuer(n *xmltree.Node) Issuer {
	var is Issuer
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "NIF":
			is.NIF = r.text(c)
		case "ApellidosNombreRazonSocial":
			is.Name = r.text(c)
		default:
			return false
		}
		return true
	})
	return is
}

func (r *reader) invoice(n *xmltree.Node) *Invoice {
	inv := &Invoice{}
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Cabecera":
			inv.Version = r.version(c)
		case "Sujetos":
			r.subjects(c, inv)
		case "Factura":
			r.elems(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "CabeceraFactura":
					r.invoiceHeader(c, inv)
				case "DatosFactura":
					r.invoiceData(c, inv)
				case "TipoDesglose":
					r.elems(c, func(c *xmltree.Node) bool {
						switch c.Name {
						case "DesgloseFactura":
							inv.Breakdown = r.breakdown(c)
						case "DesgloseTipoOperacion":
							inv.ByOperation = &OperationBreakdown{}
							r.elems(c, func(c *xmltree.Node) bool {
								switch c.Name {
								case "PrestacionServicios":
									inv.ByOperation.Services = r.breakdown(c)
								case "Entrega":
									inv.ByOperation.Goods = r.breakdown(c)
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
		case "HuellaTBAI":
			r.elems(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "EncadenamientoFacturaAnterior":
					inv.Previous = r.link(c)
				case "Software":
					inv.Software = r.software(c)
				case "NumSerieDispositivo":
					inv.DeviceSerial = r.text(c)
				default:
					return false
				}
				return true
			})
		case "Signature":
			if c.Space != namespaceSignature {
				return false
			}
			inv.SignatureValue = r.signature(c)
		default:
			return false
		}
		return true
	})
	return inv
}

func (r *reader) subjects(n *xmltree.Node, inv *Invoice) {
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Emisor":
			inv.Issuer = r.issuer(c)
		case "Destinatarios":
			r.elems(c, func(c *xmltree.Node) bool {
				if c.Name != "IDDestinatario" {
					return false
				}
				inv.Recipients = append(inv.Recipients, r.recipient(c))
				return true
			}, "IDDestinatario")
		case "VariosDestinatarios":
			inv.SeveralRecipients = r.text(c)
		case "EmitidaPorTercerosODestinatario":
			inv.IssuedBy = r.text(c)
		default:
			return false
		}
		return true
	})
}

func (r *reader) recipient(n *xmltree.Node) Recipient {
	var rc Recipient
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "NIF":
			rc.NIF = r.text(c)
		case "IDOtro":
			rc.Other = r.otherID(c)
		case "ApellidosNombreRazonSocial":
			rc.Name = r.text(c)
		case "CodigoPostal":
			rc.PostalCode = r.text(c)
		case "Direccion":
			rc.Address = r.text(c)
		default:
			return false
		}
		return true
	})
	return rc
}

func (r *reader) otherID(n *xmltree.Node) *OtherID {
	o := &OtherID{}
	r.elems(n, func(c *xmltree.Node) bool {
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

func (r *reader) invoiceHeader(n *xmltree.Node, inv *Invoice) {
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "SerieFactura":
			inv.Series = r.text(c)
		case "NumFactura":
			inv.Number = r.text(c)
		case "FechaExpedicionFactura":
			inv.Date = r.date(c)
		case "HoraExpedicionFactura":
			inv.Time = r.text(c)
		case "FacturaSimplificada":
			inv.Simplified = r.text(c)
		case "FacturaEmitidaSustitucionSimplificada":
			inv.ReplacesSimplified = r.text(c)
		case "FacturaRectificativa":
			inv.Corrective = r.corrective(c)
		case "FacturasRectificadasSustituidas":
			r.elems(c, func(c *xmltree.Node) bool {
				if c.Name != "IDFacturaRectificadaSustituida" {
					return false
				}
				inv.Corrected = append(inv.Corrected, r.invoiceRef(c))
				return true
			}, "IDFacturaRectificadaSustituida")
		default:
			return false
		}
		return true
	})
}

func (r *reader) corrective(n *xmltree.Node) *Corrective {
	co := &Corrective{}
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Codigo":
			co.Code = r.text(c)
		case "Tipo":
			co.Type = r.text(c)
		case "ImporteRectificacionSustitutiva":
			a := &CorrectionAmount{}
			r.elems(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "BaseRectificada":
					a.Base = r.amount(c)
				case "CuotaRectificada":
					a.Tax = r.amount(c)
				case "CuotaRecargoRectificada":
					a.Surcharge = r.amount(c)
				default:
					return false
				}
				return true
			})
			co.Amount = a
		default:
			return false
		}
		return true
	})
	return co
}

func (r *reader) invoiceRef(n *xmltree.Node) InvoiceRef {
	var ref InvoiceRef
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "SerieFactura":
			ref.Series = r.text(c)
		case "NumFactura":
			ref.Number = r.text(c)
		case "FechaExpedicionFactura":
			ref.Date = r.date(c)
		default:
			return false
		}
		return true
	})
	return ref
}

func (r *reader) invoiceData(n *xmltree.Node, inv *Invoice) {
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "FechaOperacion":
			inv.OperationDate = r.date(c)
		case "DescripcionFactura":
			inv.Description = r.text(c)
		case "DetallesFactura":
			r.elems(c, func(c *xmltree.Node) bool {
				if c.Name != "IDDetalleFactura" {
					return false
				}
				inv.Lines = append(inv.Lines, r.line(c))
				return true
			}, "IDDetalleFactura")
		case "ImporteTotalFactura":
			var text string
			inv.Total, text = r.decimal(c, true)
			if text != "" {
				inv.read = lexical{total: inv.Total, totalText: text}
			}
		case "RetencionSoportada":
			inv.Withholding = r.amount(c)
		case "BaseImponibleACoste":
			inv.CostBase = r.amount(c)
		case "Claves":
			r.elems(c, func(c *xmltree.Node) bool {
				if c.Name != "IDClave" {
					return false
				}
				var k string
				r.elems(c, func(c *xmltree.Node) bool {
					if c.Name != "ClaveRegimenIvaOpTrascendencia" {
						return false
					}
					k = r.text(c)
					return true
				})
				inv.Regimes = append(inv.Regimes, k)
				return true
			}, "IDClave")
		default:
			return false
		}
		return true
	})
}

func (r *reader) line(n *xmltree.Node) Line {
	var l Line
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "DescripcionDetalle":
			l.Description = r.text(c)
		case "Cantidad":
			l.Quantity = r.amount(c)
		case "ImporteUnitario":
			l.UnitPrice = r.amount(c)
		case "Descuento":
			l.Discount = r.amount(c)
		case "ImporteTotal":
			l.Total = r.amount(c)
		default:
			return false
		}
		return true
	})
	return l
}

// breakdown reads a DesgloseFacturaType.
func (r *reader) breakdown(n *xmltree.Node) *Breakdown {
	b := &Breakdown{}
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Sujeta":
			r.elems(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "Exenta":
					r.elems(c, func(c *xmltree.Node) bool {
						if c.Name != "DetalleExenta" {
							return false
						}
						var e Exempt
						r.elems(c, func(c *xmltree.Node) bool {
							switch c.Name {
							case "CausaExencion":
								e.Cause = r.text(c)
							case "BaseImponible":
								e.Base = r.amount(c)
							default:
								return false
							}
							return true
						})
						b.Exempt = append(b.Exempt, e)
						return true
					}, "DetalleExenta")
				case "NoExenta":
					r.elems(c, func(c *xmltree.Node) bool {
						if c.Name != "DetalleNoExenta" {
							return false
						}
						b.NotExempt = append(b.NotExempt, r.notExempt(c))
						return true
					}, "DetalleNoExenta")
				default:
					return false
				}
				return true
			})
		case "NoSujeta":
			r.elems(c, func(c *xmltree.Node) bool {
				if c.Name != "DetalleNoSujeta" {
					return false
				}
				var ns NotSubject
				r.elems(c, func(c *xmltree.Node) bool {
					switch c.Name {
					case "Causa":
						ns.Cause = r.text(c)
					case "Importe":
						ns.Amount = r.amount(c)
					default:
						return false
					}
					return true
				})
				b.NotSubject = append(b.NotSubject, ns)
				return true
			}, "DetalleNoSujeta")
		default:
			return false
		}
		return true
	})
	return b
}

func (r *reader) notExempt(n *xmltree.Node) NotExempt {
	var ne NotExempt
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "TipoNoExenta":
			ne.Type = r.text(c)
		case "DesgloseIVA":
			r.elems(c, func(c *xmltree.Node) bool {
				if c.Name != "DetalleIVA" {
					return false
				}
				var v VAT
				r.elems(c, func(c *xmltree.Node) bool {
					switch c.Name {
					case "BaseImponible":
						v.Base = r.amount(c)
					case "TipoImpositivo":
						v.Rate = r.rate(c)
					case "CuotaImpuesto":
						v.Tax = r.amount(c)
					case "TipoRecargoEquivalencia":
						v.SurchargeRate = r.rate(c)
					case "CuotaRecargoEquivalencia":
						v.Surcharge = r.amount(c)
					case "OperacionEnRecargoDeEquivalenciaORegimenSimplificado":
						v.SurchargeOrSimplified = r.text(c)
					default:
						return false
					}
					return true
				})
				ne.VAT = append(ne.VAT, v)
				return true
			}, "DetalleIVA")
		default:
			return false
		}
		return true
	})
	return ne
}

func (r *reader) link(n *xmltree.Node) *Link {
	l := &Link{}
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "SerieFacturaAnterior":
			l.Series = r.text(c)
		case "NumFacturaAnterior":
			l.Number = r.text(c)
		case "FechaExpedicionFacturaAnterior":
			l.Date = r.date(c)
		case "SignatureValueFirmaFacturaAnterior":
			l.Signature = r.text(c)
		default:
			return false
		}
		return true
	})
	return l
}

func (r *reader) software(n *xmltree.Node) Software {
	var s Software
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "LicenciaTBAI":
			s.License = r.text(c)
		case "EntidadDesarrolladora":
			r.elems(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "NIF":
					s.DeveloperNIF = r.text(c)
				case "IDOtro":
					s.DeveloperOther = r.otherID(c)
				default:
					return false
				}
				return true
			})
		case "Nombre":
			s.Name = r.text(c)
		case "Version":
			s.Version = r.text(c)
		default:
			return false
		}
		return true
	})
	return s
}

func (r *reader) cancellation(n *xmltree.Node) *Cancellation {
	ca := &Cancellation{}
	r.elems(n, func(c *xmltree.Node) bool {
		switch c.Name {
		case "Cabecera":
			ca.Version = r.version(c)
		case "IDFactura":
			r.elems(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "Emisor":
					ca.Issuer = r.issuer(c)
				case "CabeceraFactura":
					ref := r.invoiceRef(c)
					ca.Series, ca.Number, ca.Date = ref.Series, ref.Number, ref.Date
				default:
					return false
				}
				return true
			})
		case "HuellaTBAI":
			r.elems(c, func(c *xmltree.Node) bool {
				switch c.Name {
				case "Software":
					ca.Software = r.software(c)
				case "NumSerieDispositivo":
					ca.DeviceSerial = r.text(c)
				default:
					return false
				}
				return true
			})
		case "Signature":
			if c.Space != namespaceSignature {
				return false
			}
			ca.SignatureValue = r.signature(c)
		default:
			return false
		}
		return true
	})
	return ca
}
