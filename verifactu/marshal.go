package verifactu

import (
	"errors"
	"fmt"

	"github.com/ritoon/zerechnung/internal/xmlenc"
)

// MarshalOptions are the options of Marshal and MarshalBatch.
type MarshalOptions struct {
	// Indent writes one element per line, indented with two spaces.
	Indent bool
}

const xmlDeclaration = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"

// The prefixes of the namespaces, those of the examples of the AEAT.
const (
	prefixRecord = "sum1" // NamespaceRecord
	prefixBatch  = "sum"  // NamespaceBatch
)

// Marshal writes a record as the root element of a document: RegistroAlta
// or RegistroAnulacion, in the namespace of SuministroInformacion.xsd, its
// elements in the order of the schema.
//
// The model follows the schema field by field. Mandatory elements are
// always written, empty when the record has no value for them, so that
// Check or a validator reports the missing value; an optional element is
// written when it holds a value. IDVersion is written 1.0 when Version is
// empty, PrimerRegistro S when Previous is nil. The dates are written
// DD-MM-YYYY, FechaHoraHusoGenRegistro as an xs:dateTime to the second with
// the offset of its time zone, the amounts with the decimals they were read
// or built with: the text of the hashed values is the one that HashInput
// uses, so that the hash still matches the record written. Marshal neither
// checks the values (Check does) nor computes the hash (Seal does). The
// signature of the record (ds:Signature) is not written.
func Marshal(r Record, opts *MarshalOptions) ([]byte, error) {
	w := newWriter(opts)
	if err := w.record(r, true); err != nil {
		return nil, err
	}
	return w.finish(), nil
}

// MarshalBatch writes a submission (RegFactuSistemaFacturacion of
// SuministroLR.xsd): the header, then each record in a RegistroFactura, as
// Marshal writes them.
func MarshalBatch(b *Batch, opts *MarshalOptions) ([]byte, error) {
	if b == nil {
		return nil, errors.New("verifactu: nil batch")
	}
	w := newWriter(opts)
	w.open(prefixBatch, "RegFactuSistemaFacturacion")
	w.attr("xmlns:"+prefixBatch, NamespaceBatch)
	w.attr("xmlns:"+prefixRecord, NamespaceRecord)
	w.b = append(w.b, '>')
	w.depth++
	w.ns = prefixBatch
	w.start("Cabecera")
	w.ns = prefixRecord
	h := &b.Header
	w.party("ObligadoEmision", &h.Taxpayer, true)
	if h.Representative != nil {
		w.party("Representante", h.Representative, true)
	}
	if v := h.Voluntary; v != nil {
		w.start("RemisionVoluntaria")
		w.leaf("FechaFinVeriFactu", formatDate(v.EndDate))
		w.leaf("Incidencia", v.Incident)
		w.end("RemisionVoluntaria")
	}
	if r := h.Requirement; r != nil {
		w.start("RemisionRequerimiento")
		w.leafReq("RefRequerimiento", r.Ref)
		w.leaf("FinRequerimiento", r.End)
		w.end("RemisionRequerimiento")
	}
	w.ns = prefixBatch
	w.end("Cabecera")
	for i, r := range b.Records {
		w.ns = prefixBatch
		w.start("RegistroFactura")
		if err := w.record(r, false); err != nil {
			return nil, fmt.Errorf("verifactu: record %d: %w", i+1, err)
		}
		w.ns = prefixBatch
		w.end("RegistroFactura")
	}
	w.end("RegFactuSistemaFacturacion")
	return w.finish(), nil
}

// writer writes the elements of a document.
type writer struct {
	b      []byte
	depth  int
	indent bool
	ns     string // prefix of the elements written
}

func newWriter(opts *MarshalOptions) *writer {
	w := &writer{b: make([]byte, 0, 2048), indent: opts != nil && opts.Indent}
	w.b = append(w.b, xmlDeclaration...)
	return w
}

func (w *writer) finish() []byte {
	if w.indent {
		w.b = append(w.b, '\n')
	}
	return w.b
}

// indentation is sliced to write a newline followed by the indentation of
// the current depth.
const indentation = "\n                                                  "

func (w *writer) newline() {
	if w.indent && len(w.b) > len(xmlDeclaration) {
		w.b = append(w.b, indentation[:min(1+2*w.depth, len(indentation))]...)
	}
}

// open writes the start of the start tag of prefix:name, left open for
// attributes.
func (w *writer) open(prefix, name string) {
	w.newline()
	w.b = append(w.b, '<')
	w.b = append(w.b, prefix...)
	w.b = append(w.b, ':')
	w.b = append(w.b, name...)
}

func (w *writer) attr(name, value string) {
	w.b = append(w.b, ' ')
	w.b = append(w.b, name...)
	w.b = append(w.b, '=', '"')
	w.b = xmlenc.AppendEscaped(w.b, value, true)
	w.b = append(w.b, '"')
}

// start writes the start tag of an aggregate.
func (w *writer) start(name string) {
	w.open(w.ns, name)
	w.b = append(w.b, '>')
	w.depth++
}

// end writes the end tag of an aggregate.
func (w *writer) end(name string) {
	w.depth--
	w.newline()
	w.closeTag(name)
}

func (w *writer) closeTag(name string) {
	w.b = append(w.b, '<', '/')
	w.b = append(w.b, w.ns...)
	w.b = append(w.b, ':')
	w.b = append(w.b, name...)
	w.b = append(w.b, '>')
}

// leafReq writes a leaf element, even when value is empty.
func (w *writer) leafReq(name, value string) {
	w.open(w.ns, name)
	w.b = append(w.b, '>')
	w.b = xmlenc.AppendEscaped(w.b, value, false)
	w.closeTag(name)
}

// leaf writes a leaf element when value is not empty.
func (w *writer) leaf(name, value string) {
	if value != "" {
		w.leafReq(name, value)
	}
}

// record writes r; root is set when r is the root element of the document,
// which then declares the namespace.
func (w *writer) record(r Record, root bool) error {
	w.ns = prefixRecord
	var name string
	switch r := r.(type) {
	case *Alta:
		if r == nil {
			return errors.New("verifactu: nil record")
		}
		name = "RegistroAlta"
		w.rootStart(name, root)
		w.alta(r)
	case *Anulacion:
		if r == nil {
			return errors.New("verifactu: nil record")
		}
		name = "RegistroAnulacion"
		w.rootStart(name, root)
		w.anulacion(r)
	default:
		return errors.New("verifactu: nil record")
	}
	w.end(name)
	return nil
}

func (w *writer) rootStart(name string, root bool) {
	if !root {
		w.start(name)
		return
	}
	w.open(w.ns, name)
	w.attr("xmlns:"+prefixRecord, NamespaceRecord)
	w.b = append(w.b, '>')
	w.depth++
}

func (w *writer) alta(a *Alta) {
	w.version(a.Version)
	w.start("IDFactura")
	w.invoiceID(a.ID, "")
	w.end("IDFactura")
	w.leaf("RefExterna", a.ExternalRef)
	w.leafReq("NombreRazonEmisor", a.IssuerName)
	w.leaf("Subsanacion", a.Correction)
	w.leaf("RechazoPrevio", a.PreviousRejection)
	w.leafReq("TipoFactura", a.Type)
	w.leaf("TipoRectificativa", a.CorrectiveType)
	w.ids("FacturasRectificadas", "IDFacturaRectificada", a.Corrected)
	w.ids("FacturasSustituidas", "IDFacturaSustituida", a.Replaced)
	if r := a.CorrectionAmount; r != nil {
		w.start("ImporteRectificacion")
		w.leafReq("BaseRectificada", r.Base.String())
		w.leafReq("CuotaRectificada", r.Tax.String())
		w.leaf("CuotaRecargoRectificado", r.Surcharge.String())
		w.end("ImporteRectificacion")
	}
	w.leaf("FechaOperacion", formatDate(a.OperationDate))
	w.leafReq("DescripcionOperacion", a.Description)
	w.leaf("FacturaSimplificadaArt7273", a.Simplified)
	w.leaf("FacturaSinIdentifDestinatarioArt61d", a.NoRecipient)
	w.leaf("Macrodato", a.Macrodato)
	w.leaf("EmitidaPorTerceroODestinatario", a.IssuedBy)
	if a.ThirdParty != nil {
		w.party("Tercero", a.ThirdParty, false)
	}
	if len(a.Recipients) > 0 {
		w.start("Destinatarios")
		for i := range a.Recipients {
			w.party("IDDestinatario", &a.Recipients[i], false)
		}
		w.end("Destinatarios")
	}
	w.leaf("Cupon", a.Coupon)
	w.start("Desglose")
	for i := range a.Breakdown {
		w.detail(&a.Breakdown[i])
	}
	w.end("Desglose")
	w.leafReq("CuotaTotal", a.read.taxTotal.format(a.TaxTotal))
	w.leafReq("ImporteTotal", a.read.total.format(a.Total))
	w.chain(a.Previous)
	w.system(&a.System)
	w.leafReq("FechaHoraHusoGenRegistro", a.read.generated.format(a.Generated))
	w.leaf("NumRegistroAcuerdoFacturacion", a.AgreementNumber)
	w.leaf("IdAcuerdoSistemaInformatico", a.SystemAgreementID)
	w.leafReq("TipoHuella", a.HashType)
	w.leafReq("Huella", a.Hash)
}

func (w *writer) anulacion(a *Anulacion) {
	w.version(a.Version)
	w.start("IDFactura")
	w.invoiceID(a.ID, "Anulada")
	w.end("IDFactura")
	w.leaf("RefExterna", a.ExternalRef)
	w.leaf("SinRegistroPrevio", a.NoPreviousRecord)
	w.leaf("RechazoPrevio", a.PreviousRejection)
	w.leaf("GeneradoPor", a.GeneratedBy)
	if a.Generator != nil {
		w.party("Generador", a.Generator, false)
	}
	w.chain(a.Previous)
	w.system(&a.System)
	w.leafReq("FechaHoraHusoGenRegistro", a.read.generated.format(a.Generated))
	w.leafReq("TipoHuella", a.HashType)
	w.leafReq("Huella", a.Hash)
}

func (w *writer) version(v string) {
	if v == "" {
		v = Version
	}
	w.leafReq("IDVersion", v)
}

func (w *writer) invoiceID(id InvoiceID, suffix string) {
	w.leafReq("IDEmisorFactura"+suffix, id.Issuer)
	w.leafReq("NumSerieFactura"+suffix, id.Number)
	w.leafReq("FechaExpedicionFactura"+suffix, formatDate(id.Date))
}

func (w *writer) ids(list, item string, ids []InvoiceID) {
	if len(ids) == 0 {
		return
	}
	w.start(list)
	for _, id := range ids {
		w.start(item)
		w.invoiceID(id, "")
		w.end(item)
	}
	w.end(list)
}

// party writes a party; nifOnly is set for PersonaFisicaJuridicaESType,
// whose NIF is written even when empty.
func (w *writer) party(name string, p *Party, nifOnly bool) {
	w.start(name)
	w.leafReq("NombreRazon", p.Name)
	w.identity(p.NIF, p.Other, nifOnly)
	w.end(name)
}

// identity writes the NIF or, when there is no NIF, the IDOtro.
func (w *writer) identity(nif string, other *OtherID, nifOnly bool) {
	if nif != "" || other == nil || nifOnly {
		w.leafReq("NIF", nif)
		return
	}
	w.start("IDOtro")
	w.leaf("CodigoPais", other.Country)
	w.leafReq("IDType", other.Type)
	w.leafReq("ID", other.ID)
	w.end("IDOtro")
}

func (w *writer) detail(d *Detail) {
	w.start("DetalleDesglose")
	w.leaf("Impuesto", d.Tax)
	w.leaf("ClaveRegimen", d.Regime)
	if d.Exemption != "" && d.Qualification == "" {
		w.leaf("OperacionExenta", d.Exemption)
	} else {
		w.leafReq("CalificacionOperacion", d.Qualification)
	}
	w.leaf("TipoImpositivo", d.Rate.String())
	w.leafReq("BaseImponibleOimporteNoSujeto", d.Base.String())
	w.leaf("BaseImponibleACoste", d.CostBase.String())
	w.leaf("CuotaRepercutida", d.TaxAmount.String())
	w.leaf("TipoRecargoEquivalencia", d.SurchargeRate.String())
	w.leaf("CuotaRecargoEquivalencia", d.Surcharge.String())
	w.end("DetalleDesglose")
}

func (w *writer) chain(l *Link) {
	w.start("Encadenamiento")
	if l == nil {
		w.leafReq("PrimerRegistro", "S")
	} else {
		w.start("RegistroAnterior")
		w.leafReq("IDEmisorFactura", l.Issuer)
		w.leafReq("NumSerieFactura", l.Number)
		w.leafReq("FechaExpedicionFactura", formatDate(l.Date))
		w.leafReq("Huella", l.Hash)
		w.end("RegistroAnterior")
	}
	w.end("Encadenamiento")
}

func (w *writer) system(s *System) {
	w.start("SistemaInformatico")
	w.leafReq("NombreRazon", s.Producer)
	w.identity(s.ProducerNIF, s.ProducerOther, false)
	w.leafReq("NombreSistemaInformatico", s.Name)
	w.leafReq("IdSistemaInformatico", s.ID)
	w.leafReq("Version", s.Version)
	w.leafReq("NumeroInstalacion", s.InstallationNumber)
	w.leafReq("TipoUsoPosibleSoloVerifactu", s.OnlyVeriFactu)
	w.leafReq("TipoUsoPosibleMultiOT", s.MultipleTaxpayers)
	w.leafReq("IndicadorMultiplesOT", s.SeveralTaxpayers)
	w.end("SistemaInformatico")
}
