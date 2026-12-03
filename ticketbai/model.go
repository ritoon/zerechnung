package ticketbai

import (
	"github.com/ritoon/zerechnung/invoice"
)

// The namespaces of the root elements: that of the schema of the invoice
// file (TicketBai, ticketBaiV1-2-2.xsd) and that of the schema of the
// cancellation file (AnulaTicketBai, Anula_ticketBaiV1-2-2.xsd). Their
// other elements are in no namespace: the schemas declare them local and
// unqualified.
const (
	NamespaceInvoice      = "urn:ticketbai:emision"
	NamespaceCancellation = "urn:ticketbai:anulacion"
)

// Version is the version of the files, the only value of IDVersionTBAI in
// the schemas 1.2.2.
const Version = "1.2"

// File is a TicketBAI file: an *Invoice or a *Cancellation.
type File interface {
	// Check reports the values of the file that its schema does not admit.
	Check() error
	// Signature returns the value of the signature of the file
	// (ds:SignatureValue), "" when the file is not signed.
	Signature() string

	file()
}

// Issuer is the issuer of the invoice (Emisor): its NIF and its name.
type Issuer struct {
	NIF  string // NIF: 9 characters
	Name string // ApellidosNombreRazonSocial: 120 characters at most
}

// OtherID is the identifier of a person or entity without a Spanish NIF
// (IDOtro).
type OtherID struct {
	Country string // CodigoPais: a code of the list of the schema (CountryType2)
	Type    string // IDType: 02 (NIF-IVA), 03 (passport), 04 (official document of the country of residence), 05 (certificate of residence), 06 (other document)
	ID      string // ID: 20 characters at most
}

// Recipient is a recipient of the invoice (IDDestinatario): its NIF or
// another identifier, its name and its address.
type Recipient struct {
	NIF        string   // NIF: 9 characters
	Other      *OtherID // IDOtro: instead of NIF
	Name       string   // ApellidosNombreRazonSocial: 120 characters at most
	PostalCode string   // CodigoPostal: 20 characters at most
	Address    string   // Direccion: 250 characters at most
}

// Corrective describes a corrective invoice (FacturaRectificativa).
type Corrective struct {
	Code   string            // Codigo: R1 to R5
	Type   string            // Tipo: S (substitution) or I (differences)
	Amount *CorrectionAmount // ImporteRectificacionSustitutiva: for a correction by substitution
}

// CorrectionAmount is the amount corrected by a corrective invoice by
// substitution (ImporteRectificacionSustitutivaType).
type CorrectionAmount struct {
	Base      invoice.Decimal // BaseRectificada
	Tax       invoice.Decimal // CuotaRectificada
	Surcharge invoice.Decimal // CuotaRecargoRectificada
}

// InvoiceRef identifies an invoice of the same issuer: an invoice corrected
// or replaced (IDFacturaRectificadaSustituida).
type InvoiceRef struct {
	Series string       // SerieFactura: 20 characters at most
	Number string       // NumFactura: 20 characters at most
	Date   invoice.Date // FechaExpedicionFactura: written DD-MM-YYYY
}

// Line is a line of the invoice (IDDetalleFactura). The amounts have 12
// digits at most before the point and 8 after it.
type Line struct {
	Description string          // DescripcionDetalle: 250 characters at most
	Quantity    invoice.Decimal // Cantidad
	UnitPrice   invoice.Decimal // ImporteUnitario
	Discount    invoice.Decimal // Descuento
	Total       invoice.Decimal // ImporteTotal
}

// Breakdown is a tax breakdown (DesgloseFacturaType, and the
// PrestacionServicios and Entrega of DesgloseTipoOperacion): the amounts
// subject and exempt, subject and not exempt, and not subject.
type Breakdown struct {
	Exempt     []Exempt     // Sujeta/Exenta/DetalleExenta: 7 at most
	NotExempt  []NotExempt  // Sujeta/NoExenta/DetalleNoExenta: 2 at most
	NotSubject []NotSubject // NoSujeta/DetalleNoSujeta: 4 at most
}

// Exempt is an amount subject and exempt (DetalleExenta).
type Exempt struct {
	Cause string          // CausaExencion: E1 to E6
	Base  invoice.Decimal // BaseImponible
}

// NotExempt is the amounts subject and not exempt of one kind
// (DetalleNoExenta).
type NotExempt struct {
	Type string // TipoNoExenta: S1 (without reverse charge) or S2 (reverse charge)
	VAT  []VAT  // DesgloseIVA/DetalleIVA: 1 to 12 lines
}

// VAT is a line of the VAT breakdown (DetalleIVA).
type VAT struct {
	Base          invoice.Decimal // BaseImponible
	Rate          invoice.Decimal // TipoImpositivo: in percent, 3 digits at most before the point and 2 after it
	Tax           invoice.Decimal // CuotaImpuesto
	SurchargeRate invoice.Decimal // TipoRecargoEquivalencia
	Surcharge     invoice.Decimal // CuotaRecargoEquivalencia
	// SurchargeOrSimplified is S when the operation falls under the
	// equivalence surcharge or the simplified regime
	// (OperacionEnRecargoDeEquivalenciaORegimenSimplificado), S or N.
	SurchargeOrSimplified string
}

// NotSubject is an amount not subject (DetalleNoSujeta).
type NotSubject struct {
	Cause  string          // Causa: OT, RL, VT or IE
	Amount invoice.Decimal // Importe
}

// OperationBreakdown is the breakdown by kind of operation
// (DesgloseTipoOperacion), for an invoice whose recipient is a foreign
// entity: the services and the deliveries of goods.
type OperationBreakdown struct {
	Services *Breakdown // PrestacionServicios
	Goods    *Breakdown // Entrega
}

// Link is the reference that an invoice holds to the previous invoice of
// its issuer (EncadenamientoFacturaAnterior): its series, number, issue
// date, and the beginning of the value of its signature.
type Link struct {
	Series string       // SerieFacturaAnterior: 20 characters at most
	Number string       // NumFacturaAnterior: 20 characters at most
	Date   invoice.Date // FechaExpedicionFacturaAnterior
	// Signature is the first 100 characters of the SignatureValue of the
	// file of the previous invoice (SignatureValueFirmaFacturaAnterior).
	Signature string
}

// Software identifies the TicketBAI software, as it is entered in the
// register of the software of the territory (Software).
type Software struct {
	License        string   // LicenciaTBAI: the licence that the register gives, 20 characters at most
	DeveloperNIF   string   // EntidadDesarrolladora/NIF
	DeveloperOther *OtherID // EntidadDesarrolladora/IDOtro: a developer without a Spanish NIF
	Name           string   // Nombre: 120 characters at most
	Version        string   // Version: 20 characters at most
}

// Invoice is the file of an invoice (fichero de alta, TicketBai): the file
// that the TicketBAI software generates and signs before the invoice is
// issued. The comment of each field gives its element; the codes are those
// of the lists of the schema.
type Invoice struct {
	Version           string      // Cabecera/IDVersionTBAI: 1.2 (Version)
	Issuer            Issuer      // Sujetos/Emisor
	Recipients        []Recipient // Sujetos/Destinatarios: 100 at most
	SeveralRecipients string      // Sujetos/VariosDestinatarios: S or N
	IssuedBy          string      // Sujetos/EmitidaPorTercerosODestinatario: N (the issuer), T (a third party) or D (the recipient)

	Series             string       // CabeceraFactura/SerieFactura: 20 characters at most
	Number             string       // CabeceraFactura/NumFactura: 20 characters at most
	Date               invoice.Date // CabeceraFactura/FechaExpedicionFactura: written DD-MM-YYYY
	Time               string       // CabeceraFactura/HoraExpedicionFactura: HH:MM:SS
	Simplified         string       // CabeceraFactura/FacturaSimplificada: S or N
	ReplacesSimplified string       // CabeceraFactura/FacturaEmitidaSustitucionSimplificada: S or N
	Corrective         *Corrective  // CabeceraFactura/FacturaRectificativa
	Corrected          []InvoiceRef // CabeceraFactura/FacturasRectificadasSustituidas: 100 at most

	OperationDate invoice.Date    // DatosFactura/FechaOperacion
	Description   string          // DatosFactura/DescripcionFactura: 250 characters at most
	Lines         []Line          // DatosFactura/DetallesFactura: 1000 at most
	Total         invoice.Decimal // DatosFactura/ImporteTotalFactura
	Withholding   invoice.Decimal // DatosFactura/RetencionSoportada
	CostBase      invoice.Decimal // DatosFactura/BaseImponibleACoste
	Regimes       []string        // DatosFactura/Claves: 1 to 3 ClaveRegimenIvaOpTrascendencia, 01 to 54

	// The tax breakdown (TipoDesglose): Breakdown for that of the invoice
	// (DesgloseFactura), or ByOperation for that by kind of operation
	// (DesgloseTipoOperacion).
	Breakdown   *Breakdown
	ByOperation *OperationBreakdown

	Previous     *Link    // HuellaTBAI/EncadenamientoFacturaAnterior: nil for the first invoice
	Software     Software // HuellaTBAI/Software
	DeviceSerial string   // HuellaTBAI/NumSerieDispositivo: 30 characters at most

	// SignatureValue is the value of the signature of the file
	// (ds:SignatureValue), its white space removed: Parse reads it, Marshal
	// does not write it (Sign signs the document). The identifier of the
	// invoice and the link of the next invoice are made of its beginning.
	SignatureValue string

	read lexical // the text of the values as Parse read them
}

// Cancellation is the file of the cancellation of an invoice (fichero de
// anulación, AnulaTicketBai).
type Cancellation struct {
	Version      string       // Cabecera/IDVersionTBAI: 1.2 (Version)
	Issuer       Issuer       // IDFactura/Emisor
	Series       string       // IDFactura/CabeceraFactura/SerieFactura: 20 characters at most
	Number       string       // IDFactura/CabeceraFactura/NumFactura: 20 characters at most
	Date         invoice.Date // IDFactura/CabeceraFactura/FechaExpedicionFactura
	Software     Software     // HuellaTBAI/Software
	DeviceSerial string       // HuellaTBAI/NumSerieDispositivo: 30 characters at most

	SignatureValue string // ds:SignatureValue, as for an Invoice
}

// Signature returns the value of the signature of the file.
func (inv *Invoice) Signature() string { return inv.SignatureValue }

// Signature returns the value of the signature of the file.
func (c *Cancellation) Signature() string { return c.SignatureValue }

func (*Invoice) file()      {}
func (*Cancellation) file() {}

// lexical keeps the text of ImporteTotalFactura when Parse read it in
// another form than the one Marshal writes (+12.30, 12.): the parameter i
// of the QR code holds the total in the form of the file.
type lexical struct {
	total     invoice.Decimal
	totalText string
}

// totalText returns the text of the total of inv: the text read when the
// value has not changed since, else the text of the value.
func (inv *Invoice) totalText() string {
	if inv.read.totalText != "" && inv.read.total == inv.Total {
		return inv.read.totalText
	}
	return inv.Total.String()
}

// formatDate writes a date of the schemas, DD-MM-YYYY (FechaType).
func formatDate(d invoice.Date) string {
	if d.IsZero() {
		return ""
	}
	b := make([]byte, 0, 10)
	b = append2(b, d.Day())
	b = append(b, '-')
	b = append2(b, int(d.Month()))
	b = append(b, '-')
	y := d.Year()
	b = append(b, byte('0'+y/1000%10), byte('0'+y/100%10), byte('0'+y/10%10), byte('0'+y%10))
	return string(b)
}

func append2(b []byte, n int) []byte { return append(b, byte('0'+n/10%10), byte('0'+n%10)) }
