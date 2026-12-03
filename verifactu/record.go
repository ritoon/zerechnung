package verifactu

import (
	"time"

	"github.com/ritoon/zerechnung/invoice"
)

// The namespaces of the schemas of the AEAT: SuministroInformacion.xsd
// holds the records and their content, SuministroLR.xsd the submission
// that carries them (RegFactuSistemaFacturacion).
const (
	NamespaceRecord = "https://www2.agenciatributaria.gob.es/static_files/common/internet/dep/aplicaciones/es/aeat/tike/cont/ws/SuministroInformacion.xsd"
	NamespaceBatch  = "https://www2.agenciatributaria.gob.es/static_files/common/internet/dep/aplicaciones/es/aeat/tike/cont/ws/SuministroLR.xsd"
)

// Version is the version of the record designs, the only value of IDVersion
// in SuministroInformacion.xsd.
const Version = "1.0"

// HashSHA256 is the code of SHA-256 in TipoHuella (list L12 of section 6 of
// the annex of Orden HAC/1177/2024), the only algorithm admitted.
const HashSHA256 = "01"

// Record is a billing record (registro de facturación): an *Alta or an
// *Anulacion. The records of an invoicing system form a single chain, in
// the order of their generation, each holding the hash of the previous one
// (Orden HAC/1177/2024, article 7).
type Record interface {
	// Invoice returns the identification of the invoice that the record
	// registers or cancels.
	Invoice() InvoiceID
	// Chain returns the reference to the previous record, nil for the first
	// record of the chain.
	Chain() *Link
	// GeneratedAt returns the date, time and time zone of the generation
	// of the record.
	GeneratedAt() time.Time
	// Fingerprint returns the hash that the record holds (Huella).
	Fingerprint() string
	// HashInput returns the string whose SHA-256 is the hash of the record.
	HashInput() string
	// Check reports the values of the record that its schema does not
	// admit.
	Check() error

	link(prev Record)
	seal()
}

// InvoiceID identifies an invoice (IDFacturaExpedidaType, IDFacturaARType,
// and IDFacturaExpedidaBajaType for a cancellation, whose elements end in
// "Anulada").
type InvoiceID struct {
	Issuer string       // IDEmisorFactura: NIF of the issuer, 9 characters
	Number string       // NumSerieFactura: series and number of the invoice, 60 characters at most
	Date   invoice.Date // FechaExpedicionFactura: issue date, written DD-MM-YYYY
}

// Link is the reference that a record holds to the previous record of the
// chain (RegistroAnterior of Encadenamiento, EncadenamientoFacturaAnteriorType):
// the identification of its invoice and its hash (Orden HAC/1177/2024,
// article 7, a).
type Link struct {
	Issuer string       // IDEmisorFactura
	Number string       // NumSerieFactura
	Date   invoice.Date // FechaExpedicionFactura
	Hash   string       // Huella: the hash of the previous record
}

// Party is a person or an entity (PersonaFisicaJuridicaType): its name and
// its Spanish NIF or another identifier. In the header and as representative
// (PersonaFisicaJuridicaESType), only the NIF is admitted.
type Party struct {
	Name  string   // NombreRazon: 120 characters at most
	NIF   string   // NIF: 9 characters
	Other *OtherID // IDOtro: the identifier of a party without a Spanish NIF
}

// OtherID is the identifier of a party that has no Spanish NIF (IDOtroType).
type OtherID struct {
	Country string // CodigoPais: ISO 3166-1 alpha-2 code
	Type    string // IDType: 02 (NIF-IVA), 03 (passport), 04 (official document of the country of residence), 05 (certificate of residence), 06 (other document), 07 (not registered)
	ID      string // ID: 20 characters at most
}

// System identifies the invoicing system that generated the record
// (SistemaInformaticoType).
type System struct {
	Producer           string   // NombreRazon: name of the producer of the system
	ProducerNIF        string   // NIF of the producer
	ProducerOther      *OtherID // IDOtro: identifier of a producer without a Spanish NIF
	Name               string   // NombreSistemaInformatico: 30 characters at most
	ID                 string   // IdSistemaInformatico: 2 characters at most
	Version            string   // Version: 50 characters at most
	InstallationNumber string   // NumeroInstalacion: 100 characters at most
	OnlyVeriFactu      string   // TipoUsoPosibleSoloVerifactu: S or N
	MultipleTaxpayers  string   // TipoUsoPosibleMultiOT: S or N, whether the system can serve several taxpayers
	SeveralTaxpayers   string   // IndicadorMultiplesOT: S or N, whether it serves several taxpayers
}

// Detail is a line of the tax breakdown of a registration record
// (DetalleDesglose, DetalleType).
type Detail struct {
	Tax           string          // Impuesto: 01 (IVA, the default), 02 (IPSI of Ceuta and Melilla), 03 (IGIC of the Canary Islands), 05 (other)
	Regime        string          // ClaveRegimen: 01 to 21, the regime of the operation
	Qualification string          // CalificacionOperacion: S1, S2 (reverse charge), N1, N2 (not subject)
	Exemption     string          // OperacionExenta: E1 to E8, instead of Qualification
	Rate          invoice.Decimal // TipoImpositivo: rate in percent
	Base          invoice.Decimal // BaseImponibleOimporteNoSujeto: taxable amount or amount not subject
	CostBase      invoice.Decimal // BaseImponibleACoste: taxable amount at cost
	TaxAmount     invoice.Decimal // CuotaRepercutida: tax charged
	SurchargeRate invoice.Decimal // TipoRecargoEquivalencia: rate of the equivalence surcharge
	Surcharge     invoice.Decimal // CuotaRecargoEquivalencia: equivalence surcharge
}

// CorrectionAmount is the amount corrected by a corrective invoice by
// substitution (ImporteRectificacion, DesgloseRectificacionType).
type CorrectionAmount struct {
	Base      invoice.Decimal // BaseRectificada
	Tax       invoice.Decimal // CuotaRectificada
	Surcharge invoice.Decimal // CuotaRecargoRectificado
}

// Alta is a registration record (registro de facturación de alta,
// RegistroAlta, RegistroFacturacionAltaType): the record generated when an
// invoice is issued (Orden HAC/1177/2024, article 10). The comment of each
// field gives its element; the codes are those of the lists of the schema.
type Alta struct {
	Version           string            // IDVersion: 1.0 (Version)
	ID                InvoiceID         // IDFactura
	ExternalRef       string            // RefExterna: 60 characters at most
	IssuerName        string            // NombreRazonEmisor: 120 characters at most
	Correction        string            // Subsanacion: S when the record corrects a record already sent
	PreviousRejection string            // RechazoPrevio: N, S or X
	Type              string            // TipoFactura: F1, F2 (simplified), F3, R1 to R5 (corrective)
	CorrectiveType    string            // TipoRectificativa: S (substitution) or I (differences)
	Corrected         []InvoiceID       // FacturasRectificadas: the invoices corrected, 1000 at most
	Replaced          []InvoiceID       // FacturasSustituidas: the simplified invoices replaced, 1000 at most
	CorrectionAmount  *CorrectionAmount // ImporteRectificacion
	OperationDate     invoice.Date      // FechaOperacion
	Description       string            // DescripcionOperacion: 500 characters at most
	Simplified        string            // FacturaSimplificadaArt7273: S or N
	NoRecipient       string            // FacturaSinIdentifDestinatarioArt61d: S or N
	Macrodato         string            // Macrodato: S or N
	IssuedBy          string            // EmitidaPorTerceroODestinatario: T (third party) or D (recipient)
	ThirdParty        *Party            // Tercero
	Recipients        []Party           // Destinatarios: 1000 at most
	Coupon            string            // Cupon: S or N
	Breakdown         []Detail          // Desglose: 1 to 12 lines
	TaxTotal          invoice.Decimal   // CuotaTotal
	Total             invoice.Decimal   // ImporteTotal
	Previous          *Link             // Encadenamiento: nil for the first record (PrimerRegistro S)
	System            System            // SistemaInformatico
	Generated         time.Time         // FechaHoraHusoGenRegistro: date, time and time zone of the generation
	AgreementNumber   string            // NumRegistroAcuerdoFacturacion: 15 characters at most
	SystemAgreementID string            // IdAcuerdoSistemaInformatico: 16 characters at most
	HashType          string            // TipoHuella: 01 (HashSHA256)
	Hash              string            // Huella: 64 hexadecimal digits in capitals

	read lexical // the text of the values as Parse read them
}

// Anulacion is a cancellation record (registro de facturación de
// anulación, RegistroAnulacion, RegistroFacturacionAnulacionType): the
// record generated when an invoice registered by mistake is cancelled
// (Orden HAC/1177/2024, article 11).
type Anulacion struct {
	Version           string    // IDVersion: 1.0 (Version)
	ID                InvoiceID // IDFactura: IDEmisorFacturaAnulada, NumSerieFacturaAnulada, FechaExpedicionFacturaAnulada
	ExternalRef       string    // RefExterna: 60 characters at most
	NoPreviousRecord  string    // SinRegistroPrevio: S or N
	PreviousRejection string    // RechazoPrevio: S or N
	GeneratedBy       string    // GeneradoPor: E (issuer), D (recipient) or T (third party)
	Generator         *Party    // Generador
	Previous          *Link     // Encadenamiento: nil for the first record (PrimerRegistro S)
	System            System    // SistemaInformatico
	Generated         time.Time // FechaHoraHusoGenRegistro
	HashType          string    // TipoHuella: 01 (HashSHA256)
	Hash              string    // Huella: 64 hexadecimal digits in capitals

	read lexical
}

// Batch is a submission of records (RegFactuSistemaFacturacion of
// SuministroLR.xsd): a header and 1 to 1000 records, each a RegistroFactura.
type Batch struct {
	Header  Header
	Records []Record
}

// Header is the header of a submission (Cabecera, CabeceraType).
type Header struct {
	Taxpayer       Party        // ObligadoEmision: the taxpayer who issues the invoices, by name and NIF
	Representative *Party       // Representante: by name and NIF
	Voluntary      *Voluntary   // RemisionVoluntaria: records sent by a VERI*FACTU system
	Requirement    *Requirement // RemisionRequerimiento: records sent at the request of the AEAT
}

// Voluntary is the information of a voluntary submission
// (RemisionVoluntaria).
type Voluntary struct {
	EndDate  invoice.Date // FechaFinVeriFactu: date the system stops being VERI*FACTU
	Incident string       // Incidencia: S or N
}

// Requirement is the information of a submission required by the AEAT
// (RemisionRequerimiento).
type Requirement struct {
	Ref string // RefRequerimiento: reference of the requirement, 18 characters at most
	End string // FinRequerimiento: S or N, whether this submission ends the requirement
}

// Invoice returns the identification of the invoice registered.
func (a *Alta) Invoice() InvoiceID { return a.ID }

// Chain returns the reference to the previous record, nil for the first one.
func (a *Alta) Chain() *Link { return a.Previous }

// GeneratedAt returns the time of the generation of the record.
func (a *Alta) GeneratedAt() time.Time { return a.Generated }

// Fingerprint returns the hash that the record holds.
func (a *Alta) Fingerprint() string { return a.Hash }

// Invoice returns the identification of the invoice cancelled.
func (a *Anulacion) Invoice() InvoiceID { return a.ID }

// Chain returns the reference to the previous record, nil for the first one.
func (a *Anulacion) Chain() *Link { return a.Previous }

// GeneratedAt returns the time of the generation of the record.
func (a *Anulacion) GeneratedAt() time.Time { return a.Generated }

// Fingerprint returns the hash that the record holds.
func (a *Anulacion) Fingerprint() string { return a.Hash }

// lexical keeps the text of the values that Parse read in another form than
// the one Marshal writes: the hash of a record is computed on the text of
// its elements, so a record read is hashed and written back with that text
// as long as the value is not changed.
type lexical struct {
	taxTotal, total keptDecimal
	generated       keptTime
}

type keptDecimal struct {
	v    invoice.Decimal
	text string
}

// format returns the text read when d is still the value read, else the
// text of d.
func (k keptDecimal) format(d invoice.Decimal) string {
	if k.text != "" && k.v == d {
		return k.text
	}
	return d.String()
}

type keptTime struct {
	v    time.Time
	text string
}

func (k keptTime) format(t time.Time) string {
	if k.text != "" && k.v.Equal(t) && k.v.Location() == t.Location() {
		return k.text
	}
	return formatTime(t)
}

// timeLayout is the form in which Marshal writes FechaHoraHusoGenRegistro:
// an xs:dateTime to the second, with the offset of the time zone, as in the
// examples of the AEAT (2024-01-01T19:20:30+01:00).
const timeLayout = "2006-01-02T15:04:05-07:00"

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(timeLayout)
}

// formatDate writes a date of the schema, DD-MM-YYYY (type fecha).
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
