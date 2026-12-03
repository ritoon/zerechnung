package ticketbai

import (
	"errors"

	"github.com/ritoon/zerechnung/internal/xmlenc"
)

// MarshalOptions are the options of Marshal.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces. The
	// signature covers the white space between the elements: indent the
	// document before signing it, never after.
	Indent bool
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// prefix is the prefix of the namespace of the root element, that of the
// examples of the three territories.
const prefix = "T"

// Marshal writes a file as a document: an *Invoice as TicketBai in the
// namespace of ticketBaiV1-2-2.xsd, a *Cancellation as AnulaTicketBai in
// the namespace of Anula_ticketBaiV1-2-2.xsd, the other elements in no
// namespace and in the order of the schema.
//
// The model follows the schema field by field. Mandatory elements are
// always written, empty when the file has no value for them, so that Check
// or a validator reports the missing value; an optional element is written
// when it holds a value. Both branches of a choice are written when both
// are set (Breakdown and ByOperation, a NIF and an IDOtro): Check reports
// them, and nothing set is lost. IDVersionTBAI is written 1.2 when Version is
// empty. The dates are written DD-MM-YYYY, the amounts with the decimals
// they were read or built with. Marshal does not check the values (Check
// does), and the document has no signature: Sign signs it, as the
// TicketBAI software must before the invoice is issued.
func Marshal(f File, opts *MarshalOptions) ([]byte, error) {
	w := &writer{b: make([]byte, 0, 4096), indent: opts != nil && opts.Indent}
	w.b = append(w.b, xmlDeclaration...)
	switch f := f.(type) {
	case *Invoice:
		if f == nil {
			return nil, errors.New("ticketbai: nil file")
		}
		w.root("TicketBai", NamespaceInvoice)
		w.invoice(f)
		w.endRoot("TicketBai")
	case *Cancellation:
		if f == nil {
			return nil, errors.New("ticketbai: nil file")
		}
		w.root("AnulaTicketBai", NamespaceCancellation)
		w.cancellation(f)
		w.endRoot("AnulaTicketBai")
	default:
		return nil, errors.New("ticketbai: nil file")
	}
	if w.indent {
		w.b = append(w.b, '\n')
	}
	return w.b, nil
}

// writer writes the elements of a document.
type writer struct {
	b      []byte
	depth  int
	indent bool
}

// indentation is sliced to write a newline followed by the indentation of
// the current depth.
const indentation = "\n                                                  "

func (w *writer) newline() {
	if w.indent && w.depth > 0 {
		w.b = append(w.b, indentation[:min(1+2*w.depth, len(indentation))]...)
	}
}

func (w *writer) root(name, ns string) {
	w.b = append(w.b, '<')
	w.b = append(w.b, prefix...)
	w.b = append(w.b, ':')
	w.b = append(w.b, name...)
	w.b = append(w.b, " xmlns:"...)
	w.b = append(w.b, prefix...)
	w.b = append(w.b, `="`...)
	w.b = append(w.b, ns...)
	w.b = append(w.b, `">`...)
	w.depth++
}

func (w *writer) endRoot(name string) {
	w.depth--
	if w.indent {
		w.b = append(w.b, '\n')
	}
	w.b = append(w.b, "</"...)
	w.b = append(w.b, prefix...)
	w.b = append(w.b, ':')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// start writes the start tag of an aggregate.
func (w *writer) start(name string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
	w.depth++
}

// end writes the end tag of an aggregate.
func (w *writer) end(name string) {
	w.depth--
	w.newline()
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// leafReq writes a leaf element, even when value is empty.
func (w *writer) leafReq(name, value string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
	w.b = xmlenc.AppendEscaped(w.b, value, false)
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// leaf writes a leaf element when value is not empty.
func (w *writer) leaf(name, value string) {
	if value != "" {
		w.leafReq(name, value)
	}
}

func (w *writer) header(version string) {
	if version == "" {
		version = Version
	}
	w.start("Cabecera")
	w.leafReq("IDVersionTBAI", version)
	w.end("Cabecera")
}

func (w *writer) issuer(name string, is *Issuer) {
	w.start(name)
	w.leafReq("NIF", is.NIF)
	w.leafReq("ApellidosNombreRazonSocial", is.Name)
	w.end(name)
}

func (w *writer) invoice(inv *Invoice) {
	w.header(inv.Version)

	w.start("Sujetos")
	w.issuer("Emisor", &inv.Issuer)
	if len(inv.Recipients) > 0 {
		w.start("Destinatarios")
		for i := range inv.Recipients {
			r := &inv.Recipients[i]
			w.start("IDDestinatario")
			w.identity(r.NIF, r.Other)
			w.leafReq("ApellidosNombreRazonSocial", r.Name)
			w.leaf("CodigoPostal", r.PostalCode)
			w.leaf("Direccion", r.Address)
			w.end("IDDestinatario")
		}
		w.end("Destinatarios")
	}
	w.leaf("VariosDestinatarios", inv.SeveralRecipients)
	w.leaf("EmitidaPorTercerosODestinatario", inv.IssuedBy)
	w.end("Sujetos")

	w.start("Factura")
	w.start("CabeceraFactura")
	w.leaf("SerieFactura", inv.Series)
	w.leafReq("NumFactura", inv.Number)
	w.leafReq("FechaExpedicionFactura", formatDate(inv.Date))
	w.leafReq("HoraExpedicionFactura", inv.Time)
	w.leaf("FacturaSimplificada", inv.Simplified)
	w.leaf("FacturaEmitidaSustitucionSimplificada", inv.ReplacesSimplified)
	if c := inv.Corrective; c != nil {
		w.start("FacturaRectificativa")
		w.leafReq("Codigo", c.Code)
		w.leafReq("Tipo", c.Type)
		if a := c.Amount; a != nil {
			w.start("ImporteRectificacionSustitutiva")
			w.leafReq("BaseRectificada", a.Base.String())
			w.leafReq("CuotaRectificada", a.Tax.String())
			w.leaf("CuotaRecargoRectificada", a.Surcharge.String())
			w.end("ImporteRectificacionSustitutiva")
		}
		w.end("FacturaRectificativa")
	}
	if len(inv.Corrected) > 0 {
		w.start("FacturasRectificadasSustituidas")
		for _, ref := range inv.Corrected {
			w.start("IDFacturaRectificadaSustituida")
			w.leaf("SerieFactura", ref.Series)
			w.leafReq("NumFactura", ref.Number)
			w.leafReq("FechaExpedicionFactura", formatDate(ref.Date))
			w.end("IDFacturaRectificadaSustituida")
		}
		w.end("FacturasRectificadasSustituidas")
	}
	w.end("CabeceraFactura")

	w.start("DatosFactura")
	w.leaf("FechaOperacion", formatDate(inv.OperationDate))
	w.leafReq("DescripcionFactura", inv.Description)
	if len(inv.Lines) > 0 {
		w.start("DetallesFactura")
		for i := range inv.Lines {
			l := &inv.Lines[i]
			w.start("IDDetalleFactura")
			w.leafReq("DescripcionDetalle", l.Description)
			w.leafReq("Cantidad", l.Quantity.String())
			w.leafReq("ImporteUnitario", l.UnitPrice.String())
			w.leaf("Descuento", l.Discount.String())
			w.leafReq("ImporteTotal", l.Total.String())
			w.end("IDDetalleFactura")
		}
		w.end("DetallesFactura")
	}
	w.leafReq("ImporteTotalFactura", inv.totalText())
	w.leaf("RetencionSoportada", inv.Withholding.String())
	w.leaf("BaseImponibleACoste", inv.CostBase.String())
	w.start("Claves")
	for _, k := range inv.Regimes {
		w.start("IDClave")
		w.leafReq("ClaveRegimenIvaOpTrascendencia", k)
		w.end("IDClave")
	}
	w.end("Claves")
	w.end("DatosFactura")

	w.start("TipoDesglose")
	if inv.Breakdown != nil {
		w.breakdown("DesgloseFactura", inv.Breakdown)
	}
	if o := inv.ByOperation; o != nil {
		w.start("DesgloseTipoOperacion")
		if o.Services != nil {
			w.breakdown("PrestacionServicios", o.Services)
		}
		if o.Goods != nil {
			w.breakdown("Entrega", o.Goods)
		}
		w.end("DesgloseTipoOperacion")
	}
	w.end("TipoDesglose")
	w.end("Factura")

	w.start("HuellaTBAI")
	if l := inv.Previous; l != nil {
		w.start("EncadenamientoFacturaAnterior")
		w.leaf("SerieFacturaAnterior", l.Series)
		w.leafReq("NumFacturaAnterior", l.Number)
		w.leafReq("FechaExpedicionFacturaAnterior", formatDate(l.Date))
		w.leafReq("SignatureValueFirmaFacturaAnterior", l.Signature)
		w.end("EncadenamientoFacturaAnterior")
	}
	w.software(&inv.Software)
	w.leaf("NumSerieDispositivo", inv.DeviceSerial)
	w.end("HuellaTBAI")
}

func (w *writer) cancellation(c *Cancellation) {
	w.header(c.Version)
	w.start("IDFactura")
	w.issuer("Emisor", &c.Issuer)
	w.start("CabeceraFactura")
	w.leaf("SerieFactura", c.Series)
	w.leafReq("NumFactura", c.Number)
	w.leafReq("FechaExpedicionFactura", formatDate(c.Date))
	w.end("CabeceraFactura")
	w.end("IDFactura")
	w.start("HuellaTBAI")
	w.software(&c.Software)
	w.leaf("NumSerieDispositivo", c.DeviceSerial)
	w.end("HuellaTBAI")
}

// identity writes the NIF, the IDOtro, or both when both are set, which
// Check reports.
func (w *writer) identity(nif string, other *OtherID) {
	if nif != "" || other == nil {
		w.leafReq("NIF", nif)
	}
	if other == nil {
		return
	}
	w.start("IDOtro")
	w.leaf("CodigoPais", other.Country)
	w.leafReq("IDType", other.Type)
	w.leafReq("ID", other.ID)
	w.end("IDOtro")
}

func (w *writer) software(s *Software) {
	w.start("Software")
	w.leafReq("LicenciaTBAI", s.License)
	w.start("EntidadDesarrolladora")
	w.identity(s.DeveloperNIF, s.DeveloperOther)
	w.end("EntidadDesarrolladora")
	w.leafReq("Nombre", s.Name)
	w.leafReq("Version", s.Version)
	w.end("Software")
}

// breakdown writes a DesgloseFacturaType: Sujeta, then NoSujeta.
func (w *writer) breakdown(name string, b *Breakdown) {
	w.start(name)
	if len(b.Exempt) > 0 || len(b.NotExempt) > 0 {
		w.start("Sujeta")
		if len(b.Exempt) > 0 {
			w.start("Exenta")
			for _, e := range b.Exempt {
				w.start("DetalleExenta")
				w.leafReq("CausaExencion", e.Cause)
				w.leafReq("BaseImponible", e.Base.String())
				w.end("DetalleExenta")
			}
			w.end("Exenta")
		}
		if len(b.NotExempt) > 0 {
			w.start("NoExenta")
			for i := range b.NotExempt {
				ne := &b.NotExempt[i]
				w.start("DetalleNoExenta")
				w.leafReq("TipoNoExenta", ne.Type)
				w.start("DesgloseIVA")
				for j := range ne.VAT {
					v := &ne.VAT[j]
					w.start("DetalleIVA")
					w.leafReq("BaseImponible", v.Base.String())
					w.leaf("TipoImpositivo", v.Rate.String())
					w.leaf("CuotaImpuesto", v.Tax.String())
					w.leaf("TipoRecargoEquivalencia", v.SurchargeRate.String())
					w.leaf("CuotaRecargoEquivalencia", v.Surcharge.String())
					w.leaf("OperacionEnRecargoDeEquivalenciaORegimenSimplificado", v.SurchargeOrSimplified)
					w.end("DetalleIVA")
				}
				w.end("DesgloseIVA")
				w.end("DetalleNoExenta")
			}
			w.end("NoExenta")
		}
		w.end("Sujeta")
	}
	if len(b.NotSubject) > 0 {
		w.start("NoSujeta")
		for _, ns := range b.NotSubject {
			w.start("DetalleNoSujeta")
			w.leafReq("Causa", ns.Cause)
			w.leafReq("Importe", ns.Amount.String())
			w.end("DetalleNoSujeta")
		}
		w.end("NoSujeta")
	}
	w.end(name)
}
