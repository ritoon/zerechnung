package ticketbai

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/invoice"
)

// FieldError reports a value that the specification does not admit: an
// element of a file, by its path in the file (Sujetos/Emisor/NIF), a part
// of the identifier of an invoice, or a parameter of the URL of its QR
// code (id, s, nf, i, cr).
type FieldError struct {
	Field string // path of the element, part or parameter; "" for the identifier or the URL as a whole
	Msg   string
}

// Error returns the field and what is wrong.
func (e *FieldError) Error() string {
	if e.Field == "" {
		return "ticketbai: " + e.Msg
	}
	return "ticketbai: " + e.Field + ": " + e.Msg
}

// The codes of the lists of ticketBaiV1-2-2.xsd, the same in the three
// territories.
var (
	idTypes         = []string{"02", "03", "04", "05", "06"}       // IDTypeType
	correctiveCodes = []string{"R1", "R2", "R3", "R4", "R5"}       // ClaveTipoFacturaType
	correctiveTypes = []string{"S", "I"}                           // ClaveTipoRectificativaType
	exemptCauses    = []string{"E1", "E2", "E3", "E4", "E5", "E6"} // CausaExencionType
	notExemptTypes  = []string{"S1", "S2"}                         // TipoOperacionSujetaNoExentaType
	issuedBy        = []string{"N", "T", "D"}                      // EmitidaPorTercerosType
	yesNo           = []string{"S", "N"}                           // SiNoType
	notSubject      = []string{"OT", "RL", "VT", "IE"}             // CausaNoSujetaType
	regimes         = []string{                                    // IdOperacionesTrascendenciaTributariaType
		"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12", "13", "14", "15", "17", "19", "51", "52", "53", "54"}
)

// countries is the list CountryType2 of the schemas: 254 codes, those of
// ISO 3166-1 alpha-2 and others of the tax administrations (QU, XB, XG,
// XN, XU).
const countries = "" +
	"AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ " +
	"BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM " +
	"DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS " +
	"GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN " +
	"KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ " +
	"MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM " +
	"PN PR PS PT PW PY QA QU RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST " +
	"SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG " +
	"VI VN VU WF WS XB XG XN XU YE YT ZA ZM ZW"

// isCountry reports whether s is a code of the list CountryType2.
func isCountry(s string) bool {
	if len(s) != 2 || s[0] < 'A' || s[0] > 'Z' || s[1] < 'A' || s[1] > 'Z' {
		return false
	}
	for i := 0; i < len(countries); i += 3 {
		if countries[i:i+2] == s {
			return true
		}
	}
	return false
}

// Check reports the values of inv that ticketBaiV1-2-2.xsd does not admit,
// as a *FieldError each, joined: a mandatory element without value, a text
// longer than its type allows, a code out of its list (CountryType2 for the
// countries), a NIF that does not have the form of NIFType, a date that is
// not DD-MM-YYYY, a time that is not HH:MM:SS, an amount with more than 12
// digits before the point or more decimals than its type allows (2, 8 for
// the lines of the invoice), a rate with a sign or more than 3 digits
// before the point, a list with more items than the schema allows (100
// recipients, 1000 lines, 3 regimes, 12 lines of VAT…), both or neither of
// the breakdowns of the invoice and that by kind of operation, or of a NIF
// and an IDOtro.
//
// Check does not compare the file with the previous invoice (VerifyChain
// does), nor verify the signature (ReadSignature does). Nor does it apply
// the validations of the territories between the values (the total
// against the breakdown, the address of the recipient that Gipuzkoa
// requires…), nor the control character of the NIF.
func (inv *Invoice) Check() error {
	var c checker
	c.version(inv.Version)
	c.issuer("Sujetos/Emisor", inv.Issuer)
	if len(inv.Recipients) > 100 {
		c.fail("Sujetos/Destinatarios", "%d recipients, 100 at most", len(inv.Recipients))
	}
	for i := range inv.Recipients {
		r := &inv.Recipients[i]
		path := indexed("Sujetos/Destinatarios/IDDestinatario", i, len(inv.Recipients))
		c.identity(path, r.NIF, r.Other)
		c.text(path+"/ApellidosNombreRazonSocial", r.Name, 120, false)
		c.text(path+"/CodigoPostal", r.PostalCode, 20, false)
		c.text(path+"/Direccion", r.Address, 250, false)
	}
	c.code("Sujetos/VariosDestinatarios", inv.SeveralRecipients, yesNo, false)
	c.code("Sujetos/EmitidaPorTercerosODestinatario", inv.IssuedBy, issuedBy, false)

	const header = "Factura/CabeceraFactura"
	c.text(header+"/SerieFactura", inv.Series, 20, false)
	c.text(header+"/NumFactura", inv.Number, 20, true)
	c.date(header+"/FechaExpedicionFactura", inv.Date, true)
	c.time(header+"/HoraExpedicionFactura", inv.Time)
	c.code(header+"/FacturaSimplificada", inv.Simplified, yesNo, false)
	c.code(header+"/FacturaEmitidaSustitucionSimplificada", inv.ReplacesSimplified, yesNo, false)
	if co := inv.Corrective; co != nil {
		const path = header + "/FacturaRectificativa"
		c.code(path+"/Codigo", co.Code, correctiveCodes, true)
		c.code(path+"/Tipo", co.Type, correctiveTypes, true)
		if a := co.Amount; a != nil {
			const path = path + "/ImporteRectificacionSustitutiva"
			c.amount(path+"/BaseRectificada", a.Base, 2, true)
			c.amount(path+"/CuotaRectificada", a.Tax, 2, true)
			c.amount(path+"/CuotaRecargoRectificada", a.Surcharge, 2, false)
		}
	}
	if len(inv.Corrected) > 100 {
		c.fail(header+"/FacturasRectificadasSustituidas", "%d invoices, 100 at most", len(inv.Corrected))
	}
	for i, ref := range inv.Corrected {
		path := indexed(header+"/FacturasRectificadasSustituidas/IDFacturaRectificadaSustituida", i, len(inv.Corrected))
		c.text(path+"/SerieFactura", ref.Series, 20, false)
		c.text(path+"/NumFactura", ref.Number, 20, true)
		c.date(path+"/FechaExpedicionFactura", ref.Date, true)
	}

	const data = "Factura/DatosFactura"
	c.date(data+"/FechaOperacion", inv.OperationDate, false)
	c.text(data+"/DescripcionFactura", inv.Description, 250, true)
	if len(inv.Lines) > 1000 {
		c.fail(data+"/DetallesFactura", "%d lines, 1000 at most", len(inv.Lines))
	}
	for i := range inv.Lines {
		l := &inv.Lines[i]
		path := indexed(data+"/DetallesFactura/IDDetalleFactura", i, len(inv.Lines))
		c.text(path+"/DescripcionDetalle", l.Description, 250, true)
		c.amount(path+"/Cantidad", l.Quantity, 8, true)
		c.amount(path+"/ImporteUnitario", l.UnitPrice, 8, true)
		c.amount(path+"/Descuento", l.Discount, 8, false)
		c.amount(path+"/ImporteTotal", l.Total, 8, true)
	}
	c.amount(data+"/ImporteTotalFactura", inv.Total, 2, true)
	c.amount(data+"/RetencionSoportada", inv.Withholding, 2, false)
	c.amount(data+"/BaseImponibleACoste", inv.CostBase, 2, false)
	switch n := len(inv.Regimes); {
	case n == 0:
		c.fail(data+"/Claves", "missing: 1 to 3 regimes (IDClave)")
	case n > 3:
		c.fail(data+"/Claves", "%d regimes, 3 at most", n)
	}
	for i, k := range inv.Regimes {
		c.code(indexed(data+"/Claves/IDClave", i, len(inv.Regimes))+"/ClaveRegimenIvaOpTrascendencia", k, regimes, true)
	}

	const breakdown = "Factura/TipoDesglose"
	switch {
	case inv.Breakdown != nil && inv.ByOperation != nil:
		c.fail(breakdown, "both DesgloseFactura and DesgloseTipoOperacion: one or the other")
	case inv.Breakdown == nil && inv.ByOperation == nil:
		c.fail(breakdown, "missing: DesgloseFactura or DesgloseTipoOperacion is mandatory")
	}
	if inv.Breakdown != nil {
		c.breakdown(breakdown+"/DesgloseFactura", inv.Breakdown)
	}
	if o := inv.ByOperation; o != nil {
		if o.Services != nil {
			c.breakdown(breakdown+"/DesgloseTipoOperacion/PrestacionServicios", o.Services)
		}
		if o.Goods != nil {
			c.breakdown(breakdown+"/DesgloseTipoOperacion/Entrega", o.Goods)
		}
	}

	if l := inv.Previous; l != nil {
		const path = "HuellaTBAI/EncadenamientoFacturaAnterior"
		c.text(path+"/SerieFacturaAnterior", l.Series, 20, false)
		c.text(path+"/NumFacturaAnterior", l.Number, 20, true)
		c.date(path+"/FechaExpedicionFacturaAnterior", l.Date, true)
		c.text(path+"/SignatureValueFirmaFacturaAnterior", l.Signature, 100, true)
	}
	c.software(&inv.Software)
	c.text("HuellaTBAI/NumSerieDispositivo", inv.DeviceSerial, 30, false)
	return errors.Join(c.errs...)
}

// Check reports the values of ca that Anula_ticketBaiV1-2-2.xsd does not
// admit, as Invoice.Check does.
func (ca *Cancellation) Check() error {
	var c checker
	c.version(ca.Version)
	c.issuer("IDFactura/Emisor", ca.Issuer)
	c.text("IDFactura/CabeceraFactura/SerieFactura", ca.Series, 20, false)
	c.text("IDFactura/CabeceraFactura/NumFactura", ca.Number, 20, true)
	c.date("IDFactura/CabeceraFactura/FechaExpedicionFactura", ca.Date, true)
	c.software(&ca.Software)
	c.text("HuellaTBAI/NumSerieDispositivo", ca.DeviceSerial, 30, false)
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
		c.fail("Cabecera/IDVersionTBAI", "%q is not 1.2, the version of the schemas 1.2.2 (IDVersionTicketBaiType)", v)
	}
}

// text checks a text of at most size characters; a required one holds a
// character other than white space (the types TextMax…ObligatorioType).
func (c *checker) text(field, v string, size int, required bool) bool {
	switch n := utf8.RuneCountInString(v); {
	case v == "" || required && strings.Trim(v, " \t\r\n") == "":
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

// nif checks a NIF of NIFType: a letter, 7 digits and a letter; 8 digits
// and a letter; or a letter and 8 digits.
func (c *checker) nif(field, v string) {
	switch {
	case v == "":
		c.fail(field, "missing: the element is mandatory")
	case !isNIF(v):
		c.fail(field, "%q is not a NIF: a letter, 7 digits and a letter, 8 digits and a letter, or a letter and 8 digits (NIFType)", v)
	}
}

// isNIF reports whether s has the form of NIFType.
func isNIF(s string) bool {
	if len(s) != 9 {
		return false
	}
	switch {
	case isLetter(s[0]) && isDigits(s[1:8]) && isLetter(s[8]):
	case isDigits(s[:8]) && isLetter(s[8]):
	case isLetter(s[0]) && isDigits(s[1:]):
	default:
		return false
	}
	return true
}

func isLetter(c byte) bool { return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' }

func (c *checker) date(field string, d invoice.Date, required bool) {
	switch {
	case d.IsZero():
		if required {
			c.fail(field, "missing: the element is mandatory")
		}
	case !d.Valid() || d.Year() < 1000 || d.Year() > 9999:
		c.fail(field, "%s is not a date DD-MM-YYYY (FechaType)", formatDate(d))
	}
}

// time checks HoraExpedicionFactura: HH:MM:SS (HoraType), a time of the
// day.
func (c *checker) time(field, v string) {
	switch {
	case v == "":
		c.fail(field, "missing: the element is mandatory")
	case !isTime(v):
		c.fail(field, "%q is not a time HH:MM:SS (HoraType)", v)
	}
}

func isTime(s string) bool {
	if len(s) != 8 || s[2] != ':' || s[5] != ':' || !isDigits(s[:2]) || !isDigits(s[3:5]) || !isDigits(s[6:]) {
		return false
	}
	return s[:2] < "24" && s[3:5] < "60" && s[6:] < "60"
}

// amount checks an amount of ImporteSgn12.2Type (scale 2) or
// ImporteSgn12.8Type (scale 8): a sign, 12 digits at most before the point
// and scale after it.
func (c *checker) amount(field string, d invoice.Decimal, scale int, required bool) {
	switch {
	case !d.IsSet():
		if required {
			c.fail(field, "missing: the element is mandatory")
		}
	case d.Scale() > scale:
		c.fail(field, "%s has %d decimals, %d at most (ImporteSgn12.%dType)", d, d.Scale(), scale, scale)
	case integerDigits(d) > 12:
		c.fail(field, "%s has %d digits before the point, 12 at most (ImporteSgn12.%dType)", d, integerDigits(d), scale)
	}
}

// rate checks a rate of Tipo3.2Type: no sign, 3 digits at most before the
// point and 2 after it.
func (c *checker) rate(field string, d invoice.Decimal) {
	switch {
	case !d.IsSet():
	case d.Sign() < 0:
		c.fail(field, "%s is negative (Tipo3.2Type)", d)
	case d.Scale() > 2:
		c.fail(field, "%s has %d decimals, 2 at most (Tipo3.2Type)", d, d.Scale())
	case integerDigits(d) > 3:
		c.fail(field, "%s has %d digits before the point, 3 at most (Tipo3.2Type)", d, integerDigits(d))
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

func (c *checker) issuer(path string, is Issuer) {
	c.nif(path+"/NIF", is.NIF)
	c.text(path+"/ApellidosNombreRazonSocial", is.Name, 120, true)
}

// identity checks the choice of a NIF or an IDOtro.
func (c *checker) identity(path, nif string, other *OtherID) {
	switch {
	case nif != "" && other != nil:
		c.fail(path, "both a NIF and an IDOtro: one or the other")
	case other != nil:
		if other.Country != "" && !isCountry(other.Country) {
			c.fail(path+"/IDOtro/CodigoPais", "%q is not a code of the list of the countries of the schema (CountryType2)", other.Country)
		}
		c.code(path+"/IDOtro/IDType", other.Type, idTypes, true)
		c.text(path+"/IDOtro/ID", other.ID, 20, false)
	default:
		c.nif(path+"/NIF", nif)
	}
}

func (c *checker) software(s *Software) {
	const path = "HuellaTBAI/Software"
	c.text(path+"/LicenciaTBAI", s.License, 20, true)
	c.identity(path+"/EntidadDesarrolladora", s.DeveloperNIF, s.DeveloperOther)
	c.text(path+"/Nombre", s.Name, 120, true)
	c.text(path+"/Version", s.Version, 20, true)
}

func (c *checker) breakdown(path string, b *Breakdown) {
	if len(b.Exempt) > 7 {
		c.fail(path+"/Sujeta/Exenta", "%d lines, 7 at most", len(b.Exempt))
	}
	for i, e := range b.Exempt {
		p := indexed(path+"/Sujeta/Exenta/DetalleExenta", i, len(b.Exempt))
		c.code(p+"/CausaExencion", e.Cause, exemptCauses, true)
		c.amount(p+"/BaseImponible", e.Base, 2, true)
	}
	if len(b.NotExempt) > 2 {
		c.fail(path+"/Sujeta/NoExenta", "%d lines, 2 at most", len(b.NotExempt))
	}
	for i := range b.NotExempt {
		ne := &b.NotExempt[i]
		p := indexed(path+"/Sujeta/NoExenta/DetalleNoExenta", i, len(b.NotExempt))
		c.code(p+"/TipoNoExenta", ne.Type, notExemptTypes, true)
		switch n := len(ne.VAT); {
		case n == 0:
			c.fail(p+"/DesgloseIVA", "missing: 1 to 12 lines (DetalleIVA)")
		case n > 12:
			c.fail(p+"/DesgloseIVA", "%d lines, 12 at most", n)
		}
		for j := range ne.VAT {
			v := &ne.VAT[j]
			q := indexed(p+"/DesgloseIVA/DetalleIVA", j, len(ne.VAT))
			c.amount(q+"/BaseImponible", v.Base, 2, true)
			c.rate(q+"/TipoImpositivo", v.Rate)
			c.amount(q+"/CuotaImpuesto", v.Tax, 2, false)
			c.rate(q+"/TipoRecargoEquivalencia", v.SurchargeRate)
			c.amount(q+"/CuotaRecargoEquivalencia", v.Surcharge, 2, false)
			c.code(q+"/OperacionEnRecargoDeEquivalenciaORegimenSimplificado", v.SurchargeOrSimplified, yesNo, false)
		}
	}
	if len(b.NotSubject) > 4 {
		c.fail(path+"/NoSujeta", "%d lines, 4 at most", len(b.NotSubject))
	}
	for i, ns := range b.NotSubject {
		p := indexed(path+"/NoSujeta/DetalleNoSujeta", i, len(b.NotSubject))
		c.code(p+"/Causa", ns.Cause, notSubject, true)
		c.amount(p+"/Importe", ns.Amount, 2, true)
	}
}
