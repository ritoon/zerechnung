package verifactu

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/invoice"
)

// FieldError reports a value that the specification does not admit: an
// element of a record, by its path in the record (IDFactura/NumSerieFactura),
// or a parameter of the URL of the QR code (nif, numserie, fecha, importe).
type FieldError struct {
	Field string // path of the element or name of the parameter; "" for the URL of the QR code as a whole
	// Code is, for the QR code, the code of the error that the service of
	// the AEAT returns for the same fault (section 10 of the specification
	// of the QR code: 1001 to 1004, 2001 to 2006), "" when it lists none.
	Code string
	Msg  string
}

// Error returns the field, the code and what is wrong.
func (e *FieldError) Error() string {
	s := "verifactu: "
	if e.Field != "" {
		s += e.Field + ": "
	}
	if e.Code != "" {
		s += "[" + e.Code + "] "
	}
	return s + e.Msg
}

// The codes of the lists of SuministroInformacion.xsd.
var (
	invoiceTypes    = []string{"F1", "F2", "R1", "R2", "R3", "R4", "R5", "F3"}                                                             // ClaveTipoFacturaType
	correctiveTypes = []string{"S", "I"}                                                                                                   // ClaveTipoRectificativaType
	regimes         = []string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "14", "15", "17", "18", "19", "20", "21"} // IdOperacionesTrascendenciaTributariaType
	qualifications  = []string{"S1", "S2", "N1", "N2"}                                                                                     // CalificacionOperacionType
	exemptions      = []string{"E1", "E2", "E3", "E4", "E5", "E6", "E7", "E8"}                                                             // OperacionExentaType
	taxes           = []string{"01", "02", "03", "05"}                                                                                     // ImpuestoType
	idTypes         = []string{"02", "03", "04", "05", "06", "07"}                                                                         // PersonaFisicaJuridicaIDTypeType
	yesNo           = []string{"S", "N"}                                                                                                   // SiNoType and the other S/N lists
)

// Check reports the values of a that SuministroInformacion.xsd does not
// admit, as a *FieldError each, joined: a mandatory element without value,
// a text longer than its type allows, a code out of its list, an amount
// with more than 12 digits before the point or 2 after it
// (ImporteSgn12.2Type), a rate with more than 3 digits before the point
// (Tipo2.2Type), a NIF that has not 9 characters, a breakdown without line
// or with more than 12, a line that has both or neither a
// CalificacionOperacion and an OperacionExenta, a hash that is not 64
// hexadecimal digits in capitals (section 5 of the specification of the
// hash). Check does not compare the hash with the content of the record,
// nor the record with the previous one: Verify does. Nor does it apply the
// business rules of the AEAT between the values (which corrective invoice
// needs TipoRectificativa, ImporteTotal against the breakdown…), nor the
// control character of the NIF.
func (a *Alta) Check() error {
	var c checker
	c.version(a.Version)
	c.invoiceID("IDFactura", "", a.ID)
	c.text("RefExterna", a.ExternalRef, 60, false)
	c.text("NombreRazonEmisor", a.IssuerName, 120, true)
	c.code("Subsanacion", a.Correction, yesNo, false)
	c.code("RechazoPrevio", a.PreviousRejection, []string{"N", "S", "X"}, false)
	c.code("TipoFactura", a.Type, invoiceTypes, true)
	c.code("TipoRectificativa", a.CorrectiveType, correctiveTypes, false)
	c.ids("FacturasRectificadas/IDFacturaRectificada", a.Corrected)
	c.ids("FacturasSustituidas/IDFacturaSustituida", a.Replaced)
	if r := a.CorrectionAmount; r != nil {
		c.amount("ImporteRectificacion/BaseRectificada", r.Base, true)
		c.amount("ImporteRectificacion/CuotaRectificada", r.Tax, true)
		c.amount("ImporteRectificacion/CuotaRecargoRectificado", r.Surcharge, false)
	}
	c.date("FechaOperacion", a.OperationDate, false)
	c.text("DescripcionOperacion", a.Description, 500, true)
	c.code("FacturaSimplificadaArt7273", a.Simplified, yesNo, false)
	c.code("FacturaSinIdentifDestinatarioArt61d", a.NoRecipient, yesNo, false)
	c.code("Macrodato", a.Macrodato, yesNo, false)
	c.code("EmitidaPorTerceroODestinatario", a.IssuedBy, []string{"D", "T"}, false)
	if a.ThirdParty != nil {
		c.party("Tercero", *a.ThirdParty, false)
	}
	if len(a.Recipients) > 1000 {
		c.fail("Destinatarios", "%d recipients, 1000 at most", len(a.Recipients))
	}
	for i, p := range a.Recipients {
		c.party(indexed("Destinatarios/IDDestinatario", i, len(a.Recipients)), p, false)
	}
	c.code("Cupon", a.Coupon, yesNo, false)
	switch n := len(a.Breakdown); {
	case n == 0:
		c.fail("Desglose", "missing: the breakdown has 1 to 12 lines (DetalleDesglose)")
	case n > 12:
		c.fail("Desglose", "%d lines, 12 at most", n)
	}
	for i := range a.Breakdown {
		c.detail(indexed("Desglose/DetalleDesglose", i, len(a.Breakdown)), &a.Breakdown[i])
	}
	c.amount("CuotaTotal", a.TaxTotal, true)
	c.amount("ImporteTotal", a.Total, true)
	c.chain(a.Previous)
	c.system(&a.System)
	c.generated(a.Generated)
	c.text("NumRegistroAcuerdoFacturacion", a.AgreementNumber, 15, false)
	c.text("IdAcuerdoSistemaInformatico", a.SystemAgreementID, 16, false)
	c.hash(a.HashType, a.Hash)
	return errors.Join(c.errs...)
}

// Check reports the values of a that SuministroInformacion.xsd does not
// admit, as Alta.Check does.
func (a *Anulacion) Check() error {
	var c checker
	c.version(a.Version)
	c.invoiceID("IDFactura", "Anulada", a.ID)
	c.text("RefExterna", a.ExternalRef, 60, false)
	c.code("SinRegistroPrevio", a.NoPreviousRecord, yesNo, false)
	c.code("RechazoPrevio", a.PreviousRejection, yesNo, false)
	c.code("GeneradoPor", a.GeneratedBy, []string{"E", "D", "T"}, false)
	if a.Generator != nil {
		c.party("Generador", *a.Generator, false)
	}
	c.chain(a.Previous)
	c.system(&a.System)
	c.generated(a.Generated)
	c.hash(a.HashType, a.Hash)
	return errors.Join(c.errs...)
}

// Check reports the values of h that SuministroInformacion.xsd does not
// admit, as Alta.Check does.
func (h *Header) Check() error {
	var c checker
	c.party("Cabecera/ObligadoEmision", h.Taxpayer, true)
	if h.Representative != nil {
		c.party("Cabecera/Representante", *h.Representative, true)
	}
	if v := h.Voluntary; v != nil {
		c.date("Cabecera/RemisionVoluntaria/FechaFinVeriFactu", v.EndDate, false)
		c.code("Cabecera/RemisionVoluntaria/Incidencia", v.Incident, yesNo, false)
	}
	if r := h.Requirement; r != nil {
		c.text("Cabecera/RemisionRequerimiento/RefRequerimiento", r.Ref, 18, true)
		c.code("Cabecera/RemisionRequerimiento/FinRequerimiento", r.End, yesNo, false)
	}
	return errors.Join(c.errs...)
}

// indexed returns path with the position of the element, from 1, when the
// element can repeat.
func indexed(path string, i, n int) string {
	if n <= 1 {
		return path
	}
	return path + "[" + strconv.Itoa(i+1) + "]"
}

type checker struct{ errs []error }

func (c *checker) fail(field, format string, args ...any) {
	c.errs = append(c.errs, &FieldError{Field: field, Msg: fmt.Sprintf(format, args...)})
}

func (c *checker) version(v string) {
	if v != "" && v != Version {
		c.fail("IDVersion", "%q is not 1.0, the version of the record designs", v)
	}
}

// text checks a text of at most size characters.
func (c *checker) text(field, v string, size int, required bool) bool {
	switch n := utf8.RuneCountInString(v); {
	case trim(v) == "":
		if required {
			c.fail(field, "missing: the element is mandatory")
		}
		return false
	case !utf8.ValidString(v):
		c.fail(field, "%q is not UTF-8", v)
	case n > size:
		c.fail(field, "%q has %d characters, %d at most", v, n, size)
	default:
		return true
	}
	return false
}

func (c *checker) code(field, v string, list []string, required bool) {
	switch {
	case v == "":
		if required {
			c.fail(field, "missing: the element is mandatory")
		}
	case !slices.Contains(list, v):
		c.fail(field, "%q is not one of the codes %v", v, list)
	}
}

func (c *checker) nif(field, v string) {
	if !c.text(field, v, 9, true) {
		return
	}
	if len(v) != 9 {
		c.fail(field, "%q is not a NIF: 9 characters (NIFType)", v)
		return
	}
	for i := 0; i < len(v); i++ {
		if !isDigit(v[i]) && (v[i] < 'A' || v[i] > 'Z') {
			c.fail(field, "%q is not a NIF: digits and capital letters", v)
			return
		}
	}
}

func (c *checker) date(field string, d invoice.Date, required bool) {
	switch {
	case d.IsZero():
		if required {
			c.fail(field, "missing: the element is mandatory")
		}
	case !d.Valid() || d.Year() < 1000 || d.Year() > 9999:
		c.fail(field, "%s is not a date DD-MM-YYYY", formatDate(d))
	}
}

// amount checks an amount of ImporteSgn12.2Type: a sign, 12 digits at most
// before the point and 2 after it.
func (c *checker) amount(field string, d invoice.Decimal, required bool) {
	switch {
	case !d.IsSet():
		if required {
			c.fail(field, "missing: the element is mandatory")
		}
	case d.Scale() > 2:
		c.fail(field, "%s has %d decimals, 2 at most (ImporteSgn12.2Type)", d, d.Scale())
	case integerDigits(d) > 12:
		c.fail(field, "%s has %d digits before the point, 12 at most (ImporteSgn12.2Type)", d, integerDigits(d))
	}
}

// rate checks a rate of Tipo2.2Type: no sign, 3 digits at most before the
// point and 2 after it.
func (c *checker) rate(field string, d invoice.Decimal) {
	switch {
	case !d.IsSet():
	case d.Sign() < 0:
		c.fail(field, "%s is negative (Tipo2.2Type)", d)
	case d.Scale() > 2:
		c.fail(field, "%s has %d decimals, 2 at most (Tipo2.2Type)", d, d.Scale())
	case integerDigits(d) > 3:
		c.fail(field, "%s has %d digits before the point, 3 at most (Tipo2.2Type)", d, integerDigits(d))
	}
}

// integerDigits returns the number of digits of d before the point.
func integerDigits(d invoice.Decimal) int {
	s := d.Abs().String()
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	return len(s)
}

func (c *checker) invoiceID(path, suffix string, id InvoiceID) {
	c.nif(path+"/IDEmisorFactura"+suffix, id.Issuer)
	c.text(path+"/NumSerieFactura"+suffix, id.Number, 60, true)
	c.date(path+"/FechaExpedicionFactura"+suffix, id.Date, true)
}

func (c *checker) ids(path string, ids []InvoiceID) {
	if len(ids) > 1000 {
		c.fail(path, "%d invoices, 1000 at most", len(ids))
	}
	for i, id := range ids {
		c.invoiceID(indexed(path, i, len(ids)), "", id)
	}
}

// party checks a party; nifOnly is set for PersonaFisicaJuridicaESType,
// which has no IDOtro.
func (c *checker) party(path string, p Party, nifOnly bool) {
	c.text(path+"/NombreRazon", p.Name, 120, true)
	c.identity(path, p.NIF, p.Other, nifOnly)
}

// identity checks the choice of a NIF or an IDOtro.
func (c *checker) identity(path, nif string, other *OtherID, nifOnly bool) {
	switch {
	case nifOnly && other != nil:
		c.fail(path+"/IDOtro", "only a NIF identifies this party")
		c.nif(path+"/NIF", nif)
	case nif != "" && other != nil:
		c.fail(path, "both a NIF and an IDOtro: one or the other")
	case other != nil:
		if other.Country != "" && !isCapitals(other.Country, 2) {
			c.fail(path+"/IDOtro/CodigoPais", "%q is not an ISO 3166-1 alpha-2 country code", other.Country)
		}
		c.code(path+"/IDOtro/IDType", other.Type, idTypes, true)
		c.text(path+"/IDOtro/ID", other.ID, 20, true)
	default:
		c.nif(path+"/NIF", nif)
	}
}

func (c *checker) detail(path string, d *Detail) {
	c.code(path+"/Impuesto", d.Tax, taxes, false)
	c.code(path+"/ClaveRegimen", d.Regime, regimes, false)
	switch {
	case d.Qualification != "" && d.Exemption != "":
		c.fail(path, "both CalificacionOperacion and OperacionExenta: one or the other")
	case d.Qualification == "" && d.Exemption == "":
		c.fail(path, "missing: CalificacionOperacion or OperacionExenta is mandatory")
	}
	c.code(path+"/CalificacionOperacion", d.Qualification, qualifications, false)
	c.code(path+"/OperacionExenta", d.Exemption, exemptions, false)
	c.rate(path+"/TipoImpositivo", d.Rate)
	c.amount(path+"/BaseImponibleOimporteNoSujeto", d.Base, true)
	c.amount(path+"/BaseImponibleACoste", d.CostBase, false)
	c.amount(path+"/CuotaRepercutida", d.TaxAmount, false)
	c.rate(path+"/TipoRecargoEquivalencia", d.SurchargeRate)
	c.amount(path+"/CuotaRecargoEquivalencia", d.Surcharge, false)
}

func (c *checker) chain(l *Link) {
	if l == nil {
		return
	}
	const path = "Encadenamiento/RegistroAnterior"
	c.nif(path+"/IDEmisorFactura", l.Issuer)
	c.text(path+"/NumSerieFactura", l.Number, 60, true)
	c.date(path+"/FechaExpedicionFactura", l.Date, true)
	if c.text(path+"/Huella", l.Hash, 64, true) && !isHash(trim(l.Hash)) {
		c.fail(path+"/Huella", "%q is not a SHA-256 hash: 64 hexadecimal digits in capitals (section 5 of the specification of the hash)", l.Hash)
	}
}

func (c *checker) system(s *System) {
	const path = "SistemaInformatico"
	c.text(path+"/NombreRazon", s.Producer, 120, true)
	c.identity(path, s.ProducerNIF, s.ProducerOther, false)
	c.text(path+"/NombreSistemaInformatico", s.Name, 30, true)
	c.text(path+"/IdSistemaInformatico", s.ID, 2, true)
	c.text(path+"/Version", s.Version, 50, true)
	c.text(path+"/NumeroInstalacion", s.InstallationNumber, 100, true)
	c.code(path+"/TipoUsoPosibleSoloVerifactu", s.OnlyVeriFactu, yesNo, true)
	c.code(path+"/TipoUsoPosibleMultiOT", s.MultipleTaxpayers, yesNo, true)
	c.code(path+"/IndicadorMultiplesOT", s.SeveralTaxpayers, yesNo, true)
}

func (c *checker) generated(t time.Time) {
	if t.IsZero() {
		c.fail("FechaHoraHusoGenRegistro", "missing: the element is mandatory")
	}
}

func (c *checker) hash(typ, h string) {
	if typ != HashSHA256 {
		if typ == "" {
			c.fail("TipoHuella", "missing: the element is mandatory (Seal sets it)")
		} else {
			c.fail("TipoHuella", "%q is not 01 (SHA-256), the only code of list L12 of the annex of Orden HAC/1177/2024", typ)
		}
	}
	switch {
	case h == "":
		c.fail("Huella", "missing: the element is mandatory (Seal sets it)")
	case !isHash(h):
		c.fail("Huella", "%q is not a SHA-256 hash: 64 hexadecimal digits in capitals (section 5 of the specification of the hash)", h)
	}
}

// isHash reports whether s is 64 hexadecimal digits in capitals.
func isHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) && (s[i] < 'A' || s[i] > 'F') {
			return false
		}
	}
	return true
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// isCapitals reports whether s is n capital letters of ASCII.
func isCapitals(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < n; i++ {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}
