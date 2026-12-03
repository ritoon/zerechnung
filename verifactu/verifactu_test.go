package verifactu_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/verifactu"
)

// cet is the time zone of the examples of the specification of the hash.
var cet = time.FixedZone("", 3600)

func system() verifactu.System {
	return verifactu.System{
		Producer:           "Programas Ficticios SL",
		ProducerNIF:        "89890002E",
		Name:               "Facturador",
		ID:                 "FF",
		Version:            "1.0.0",
		InstallationNumber: "0001",
		OnlyVeriFactu:      "S",
		MultipleTaxpayers:  "N",
		SeveralTaxpayers:   "N",
	}
}

// alta returns a registration record with the values of the examples of
// section 6 of the specification of the hash: issuer 89890001K, issued on
// 1 January 2024, type F1, tax 12.35, total 123.45, generated at
// 19:20:<second> CET.
func alta(number string, second int) *verifactu.Alta {
	return &verifactu.Alta{
		ID:          verifactu.InvoiceID{Issuer: "89890001K", Number: number, Date: invoice.NewDate(2024, 1, 1)},
		IssuerName:  "Emisor Ficticio SL",
		Type:        "F1",
		Description: "Venta de material de oficina",
		Recipients:  []verifactu.Party{{Name: "Cliente Ficticio SA", NIF: "89890003T"}},
		Breakdown: []verifactu.Detail{
			{Tax: "01", Regime: "01", Qualification: "S1", Rate: invoice.MustDecimal("21"),
				Base: invoice.MustDecimal("58.81"), TaxAmount: invoice.MustDecimal("12.35")},
			{Tax: "01", Regime: "01", Exemption: "E1", Base: invoice.MustDecimal("52.29")},
		},
		TaxTotal:  invoice.MustDecimal("12.35"),
		Total:     invoice.MustDecimal("123.45"),
		System:    system(),
		Generated: time.Date(2024, 1, 1, 19, 20, second, 0, cet),
	}
}

// anulacion returns the cancellation record of the third example of the
// specification of the hash.
func anulacion() *verifactu.Anulacion {
	return &verifactu.Anulacion{
		ID:        verifactu.InvoiceID{Issuer: "89890001K", Number: "12345679/G34", Date: invoice.NewDate(2024, 1, 1)},
		System:    system(),
		Generated: time.Date(2024, 1, 1, 19, 20, 40, 0, cet),
	}
}

// chain returns the three records of the examples, sealed.
func chain(t *testing.T) []verifactu.Record {
	t.Helper()
	recs := []verifactu.Record{alta("12345678/G33", 30), alta("12345679/G34", 35), anulacion()}
	if err := verifactu.Seal(nil, recs...); err != nil {
		t.Fatal(err)
	}
	return recs
}

// TestHashExamples reproduces the three examples of section 6 of the
// specification of the hash, version 0.1.2: their input string and their
// hash, character for character.
func TestHashExamples(t *testing.T) {
	recs := chain(t)
	want := []struct{ input, hash string }{
		{"IDEmisorFactura=89890001K&NumSerieFactura=12345678/G33&FechaExpedicionFactura=01-01-2024&TipoFactura=F1&CuotaTotal=12.35&ImporteTotal=123.45&Huella=&FechaHoraHusoGenRegistro=2024-01-01T19:20:30+01:00",
			"3C464DAF61ACB827C65FDA19F352A4E3BDC2C640E9E9FC4CC058073F38F12F60"},
		{"IDEmisorFactura=89890001K&NumSerieFactura=12345679/G34&FechaExpedicionFactura=01-01-2024&TipoFactura=F1&CuotaTotal=12.35&ImporteTotal=123.45&Huella=3C464DAF61ACB827C65FDA19F352A4E3BDC2C640E9E9FC4CC058073F38F12F60&FechaHoraHusoGenRegistro=2024-01-01T19:20:35+01:00",
			"F7B94CFD8924EDFF273501B01EE5153E4CE8F259766F88CF6ACB8935802A2B97"},
		{"IDEmisorFacturaAnulada=89890001K&NumSerieFacturaAnulada=12345679/G34&FechaExpedicionFacturaAnulada=01-01-2024&Huella=F7B94CFD8924EDFF273501B01EE5153E4CE8F259766F88CF6ACB8935802A2B97&FechaHoraHusoGenRegistro=2024-01-01T19:20:40+01:00",
			"177547C0D57AC74748561D054A9CEC14B4C4EA23D1BEFD6F2E69E3A388F90C68"},
	}
	for i, r := range recs {
		if got := r.HashInput(); got != want[i].input {
			t.Errorf("example %d: input\n got %s\nwant %s", i+1, got, want[i].input)
		}
		if got := r.Fingerprint(); got != want[i].hash {
			t.Errorf("example %d: hash %s, want %s", i+1, got, want[i].hash)
		}
		if err := r.Check(); err != nil {
			t.Errorf("example %d: %v", i+1, err)
		}
	}
	if l := recs[0].Chain(); l != nil {
		t.Errorf("the first record links to %+v", l)
	}
	if l := recs[2].Chain(); l == nil || l.Number != "12345679/G34" || l.Hash != want[1].hash {
		t.Errorf("the cancellation links to %+v", l)
	}
	if err := verifactu.Verify(recs...); err != nil {
		t.Error(err)
	}
}

// TestHashTrimsValues checks that the values enter the hash without the
// spaces at either end, as in the example of section 3 (" 12345678 / G33 "
// gives "12345678 / G33"), and that a value with one decimal is hashed as
// written.
func TestHashTrimsValues(t *testing.T) {
	a := alta("  12345678 / G33 ", 30)
	a.Total = invoice.MustDecimal("123.1")
	if got := a.HashInput(); !strings.Contains(got, "&NumSerieFactura=12345678 / G33&") || !strings.Contains(got, "&ImporteTotal=123.1&") {
		t.Errorf("input %s", got)
	}
}

func TestSeal(t *testing.T) {
	recs := chain(t)
	next := alta("12345680/G35", 50)
	if err := verifactu.Seal(recs[2], next); err != nil {
		t.Fatal(err)
	}
	if l := next.Previous; l == nil || l.Number != "12345679/G34" || l.Hash != recs[2].Fingerprint() {
		t.Errorf("link %+v", l)
	}
	if err := verifactu.Verify(append(recs, next)...); err != nil {
		t.Error(err)
	}
	if err := verifactu.Seal(alta("1", 0), next); err == nil {
		t.Error("Seal accepted a previous record without hash")
	}
	if err := verifactu.Seal(nil, next, nil); err == nil {
		t.Error("Seal accepted a nil record")
	}
}

func TestVerify(t *testing.T) {
	tests := []struct {
		name   string
		change func(recs []verifactu.Record)
		want   string
	}{
		{"amount changed after sealing", func(recs []verifactu.Record) {
			recs[1].(*verifactu.Alta).Total = invoice.MustDecimal("1234.50")
		}, "record 2: the Huella"},
		{"hash of the previous record", func(recs []verifactu.Record) {
			recs[1].(*verifactu.Alta).Previous.Hash = strings.Repeat("0", 64)
			verifactu.Seal(recs[0], recs[1])
			recs[1].(*verifactu.Alta).Previous.Hash = strings.Repeat("0", 64)
		}, "the Huella of RegistroAnterior"},
		{"invoice of the previous record", func(recs []verifactu.Record) {
			a := recs[2].(*verifactu.Anulacion)
			a.Previous.Number = "12345678/G33"
			a.Hash = verifactu.Hash(a.HashInput())
		}, "record 3: RegistroAnterior identifies the invoice 89890001K 12345678/G33"},
		{"first record in the middle", func(recs []verifactu.Record) {
			verifactu.Seal(nil, recs[1])
		}, "record 2: the record declares itself the first"},
		{"generated before the previous record", func(recs []verifactu.Record) {
			a := recs[1].(*verifactu.Alta)
			a.Generated = a.Generated.Add(-2 * time.Minute)
			verifactu.Seal(recs[0], recs[1:]...)
		}, "more than one minute before the previous record"},
		{"other hash type", func(recs []verifactu.Record) {
			recs[0].(*verifactu.Alta).HashType = "02"
		}, `record 1: TipoHuella "02"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recs := chain(t)
			tt.change(recs)
			err := verifactu.Verify(recs...)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want %q", err, tt.want)
			}
			var ce *verifactu.ChainError
			if !errors.As(err, &ce) {
				t.Errorf("%T is not a *ChainError", err)
			}
		})
	}
	// A clock set back less than one minute is admitted (article 7, i, 2.º).
	recs := chain(t)
	a := recs[1].(*verifactu.Alta)
	a.Generated = recs[0].GeneratedAt().Add(-50 * time.Second)
	verifactu.Seal(recs[0], recs[1:]...)
	if err := verifactu.Verify(recs...); err != nil {
		t.Error(err)
	}
	// A fragment of a chain: the first record given follows one that is not.
	if err := verifactu.Verify(recs[1:]...); err != nil {
		t.Error(err)
	}
}

// full returns a registration record with every element.
func full(t *testing.T) *verifactu.Alta {
	a := alta("R-2024/0007", 30)
	a.ExternalRef = "ERP-7"
	a.Correction = "N"
	a.PreviousRejection = "N"
	a.Type = "R1"
	a.CorrectiveType = "S"
	a.Corrected = []verifactu.InvoiceID{{Issuer: "89890001K", Number: "2023/0099", Date: invoice.NewDate(2023, 12, 28)}}
	a.Replaced = []verifactu.InvoiceID{{Issuer: "89890001K", Number: "T-15", Date: invoice.NewDate(2023, 12, 20)}}
	a.CorrectionAmount = &verifactu.CorrectionAmount{Base: invoice.MustDecimal("100.00"), Tax: invoice.MustDecimal("21.00"), Surcharge: invoice.MustDecimal("5.20")}
	a.OperationDate = invoice.NewDate(2023, 12, 27)
	a.Simplified = "N"
	a.NoRecipient = "N"
	a.Macrodato = "N"
	a.IssuedBy = "T"
	a.ThirdParty = &verifactu.Party{Name: "Gestoría Ficticia & Cía", NIF: "89890004R"}
	a.Recipients = append(a.Recipients, verifactu.Party{Name: "Client Fictif SARL",
		Other: &verifactu.OtherID{Country: "FR", Type: "02", ID: "FR12345678901"}})
	a.Coupon = "N"
	a.Breakdown[0].CostBase = invoice.MustDecimal("50")
	a.Breakdown[0].SurchargeRate = invoice.MustDecimal("5.2")
	a.Breakdown[0].Surcharge = invoice.MustDecimal("3.06")
	a.System.ProducerNIF = ""
	a.System.ProducerOther = &verifactu.OtherID{Type: "06", ID: "ABC-1"}
	a.AgreementNumber = "AC-1"
	a.SystemAgreementID = "SIS-1"
	if err := verifactu.Seal(nil, alta("12345678/G33", 0), a); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestMarshalParse(t *testing.T) {
	a := full(t)
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	doc, err := verifactu.Marshal(a, &verifactu.MarshalOptions{Indent: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`<sum1:RegistroAlta xmlns:sum1="` + verifactu.NamespaceRecord + `">`,
		"<sum1:IDVersion>1.0</sum1:IDVersion>",
		"<sum1:FechaExpedicionFactura>01-01-2024</sum1:FechaExpedicionFactura>",
		"<sum1:NombreRazon>Gestoría Ficticia &amp; Cía</sum1:NombreRazon>",
		"<sum1:FechaHoraHusoGenRegistro>2024-01-01T19:20:30+01:00</sum1:FechaHoraHusoGenRegistro>",
		"<sum1:TipoHuella>01</sum1:TipoHuella>",
		"<sum1:Huella>" + a.Hash + "</sum1:Huella>",
	} {
		if !bytes.Contains(doc, []byte(s)) {
			t.Errorf("missing %s in\n%s", s, doc)
		}
	}
	rec, err := verifactu.ParseRecord(doc)
	if err != nil {
		t.Fatal(err)
	}
	b, ok := rec.(*verifactu.Alta)
	if !ok {
		t.Fatalf("%T", rec)
	}
	if b.HashInput() != a.HashInput() || b.Hash != a.Hash || b.ThirdParty.Name != a.ThirdParty.Name ||
		b.Recipients[1].Other.ID != "FR12345678901" || b.Breakdown[1].Exemption != "E1" || b.CorrectionAmount.Surcharge.String() != "5.20" {
		t.Errorf("read %+v", b)
	}
	again, err := verifactu.Marshal(b, &verifactu.MarshalOptions{Indent: true})
	if err != nil || !bytes.Equal(again, doc) {
		t.Errorf("written again (%v):\n%s\nwant\n%s", err, again, doc)
	}

	// A cancellation.
	n := anulacion()
	n.GeneratedBy = "E"
	n.NoPreviousRecord = "N"
	n.PreviousRejection = "N"
	n.Generator = &verifactu.Party{Name: "Emisor Ficticio SL", NIF: "89890001K"}
	verifactu.Seal(a, n)
	doc, _ = verifactu.Marshal(n, nil)
	if !bytes.Contains(doc, []byte("<sum1:IDEmisorFacturaAnulada>89890001K</sum1:IDEmisorFacturaAnulada>")) {
		t.Errorf("cancellation\n%s", doc)
	}
	rec, err = verifactu.ParseRecord(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifactu.Verify(a, rec); err != nil {
		t.Error(err)
	}
}

func TestBatch(t *testing.T) {
	recs := chain(t)
	b := &verifactu.Batch{
		Header: verifactu.Header{
			Taxpayer:       verifactu.Party{Name: "Emisor Ficticio SL", NIF: "89890001K"},
			Representative: &verifactu.Party{Name: "Gestoría Ficticia", NIF: "89890004R"},
			Voluntary:      &verifactu.Voluntary{EndDate: invoice.NewDate(2027, 12, 31), Incident: "N"},
		},
		Records: recs,
	}
	if err := b.Header.Check(); err != nil {
		t.Fatal(err)
	}
	doc, err := verifactu.MarshalBatch(b, &verifactu.MarshalOptions{Indent: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`<sum:RegFactuSistemaFacturacion xmlns:sum="` + verifactu.NamespaceBatch + `" xmlns:sum1="` + verifactu.NamespaceRecord + `">`,
		"<sum:Cabecera>",
		"<sum1:ObligadoEmision>",
		"<sum:RegistroFactura>",
		"<sum1:RegistroAnulacion>",
	} {
		if !bytes.Contains(doc, []byte(s)) {
			t.Errorf("missing %s in\n%s", s, doc)
		}
	}
	got, err := verifactu.ParseBatch(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Records) != 3 || got.Header.Representative.NIF != "89890004R" || got.Header.Voluntary.EndDate != invoice.NewDate(2027, 12, 31) {
		t.Fatalf("read %+v", got)
	}
	if err := verifactu.Verify(got.Records...); err != nil {
		t.Error(err)
	}
	again, _ := verifactu.MarshalBatch(got, &verifactu.MarshalOptions{Indent: true})
	if !bytes.Equal(again, doc) {
		t.Errorf("written again:\n%s\nwant\n%s", again, doc)
	}
	if _, err := verifactu.ParseRecord(doc); !errors.Is(err, verifactu.ErrNotRecord) {
		t.Errorf("ParseRecord of a batch: %v", err)
	}
	if _, err := verifactu.ParseBatch([]byte(`<RegistroAlta/>`)); !errors.Is(err, verifactu.ErrNotRecord) {
		t.Errorf("ParseBatch of another root: %v", err)
	}
}

// record is a registration record written by hand, with the values of the
// first example of the specification of the hash; texts are substituted in
// it with strings.NewReplacer.
const record = `<?xml version="1.0" encoding="UTF-8"?>
<RegistroAlta xmlns="` + verifactu.NamespaceRecord + `">
  <IDVersion>1.0</IDVersion>
  <IDFactura>
    <IDEmisorFactura>89890001K</IDEmisorFactura>
    <NumSerieFactura> 12345678/G33 </NumSerieFactura>
    <FechaExpedicionFactura>01-01-2024</FechaExpedicionFactura>
  </IDFactura>
  <NombreRazonEmisor>Emisor Ficticio SL</NombreRazonEmisor>
  <TipoFactura>F1</TipoFactura>
  <DescripcionOperacion>Venta</DescripcionOperacion>
  <Desglose>
    <DetalleDesglose>
      <ClaveRegimen>01</ClaveRegimen>
      <CalificacionOperacion>S1</CalificacionOperacion>
      <TipoImpositivo>21</TipoImpositivo>
      <BaseImponibleOimporteNoSujeto>58.81</BaseImponibleOimporteNoSujeto>
      <CuotaRepercutida>12.35</CuotaRepercutida>
    </DetalleDesglose>
  </Desglose>
  <CuotaTotal>CUOTA</CuotaTotal>
  <ImporteTotal>IMPORTE</ImporteTotal>
  <Encadenamiento><PrimerRegistro>S</PrimerRegistro></Encadenamiento>
  <SistemaInformatico>
    <NombreRazon>Programas Ficticios SL</NombreRazon>
    <NIF>89890002E</NIF>
    <NombreSistemaInformatico>Facturador</NombreSistemaInformatico>
    <IdSistemaInformatico>FF</IdSistemaInformatico>
    <Version>1.0.0</Version>
    <NumeroInstalacion>0001</NumeroInstalacion>
    <TipoUsoPosibleSoloVerifactu>S</TipoUsoPosibleSoloVerifactu>
    <TipoUsoPosibleMultiOT>N</TipoUsoPosibleMultiOT>
    <IndicadorMultiplesOT>N</IndicadorMultiplesOT>
  </SistemaInformatico>
  <FechaHoraHusoGenRegistro>GENERADO</FechaHoraHusoGenRegistro>
  <TipoHuella>01</TipoHuella>
  <Huella>HUELLA</Huella>
</RegistroAlta>`

func recordWith(oldnew ...string) []byte {
	return []byte(strings.NewReplacer(oldnew...).Replace(record))
}

// TestParseKeepsText checks that the hash of a record read is computed on
// the text of its elements, even when Marshal would write the values
// otherwise, and that Marshal writes that text back.
func TestParseKeepsText(t *testing.T) {
	input := "IDEmisorFactura=89890001K&NumSerieFactura=12345678/G33&FechaExpedicionFactura=01-01-2024&TipoFactura=F1" +
		"&CuotaTotal=+12.35&ImporteTotal=0123.45&Huella=&FechaHoraHusoGenRegistro=2024-01-01T18:20:30Z"
	doc := recordWith("CUOTA", "+12.35", "IMPORTE", "0123.45", "GENERADO", "2024-01-01T18:20:30Z", "HUELLA", verifactu.Hash(input))
	rec, err := verifactu.ParseRecord(doc)
	if err != nil {
		t.Fatal(err)
	}
	if got := rec.HashInput(); got != input {
		t.Errorf("input\n got %s\nwant %s", got, input)
	}
	if err := verifactu.Verify(rec); err != nil {
		t.Error(err)
	}
	out, _ := verifactu.Marshal(rec, nil)
	for _, s := range []string{">+12.35<", ">0123.45<", ">2024-01-01T18:20:30Z<"} {
		if !bytes.Contains(out, []byte(s)) {
			t.Errorf("missing %s in\n%s", s, out)
		}
	}
	// A value changed is hashed and written as Marshal writes it.
	a := rec.(*verifactu.Alta)
	a.Total = invoice.MustDecimal("200.00")
	a.Generated = time.Date(2024, 1, 1, 19, 20, 30, 0, cet)
	if got := a.HashInput(); !strings.Contains(got, "&CuotaTotal=+12.35&ImporteTotal=200.00&") || !strings.HasSuffix(got, "=2024-01-01T19:20:30+01:00") {
		t.Errorf("input %s", got)
	}
}

func TestParseIssues(t *testing.T) {
	doc := recordWith(
		"CUOTA", "12.35", "IMPORTE", "12,5", "GENERADO", "2024-01-01T19:20:30", "HUELLA", "X",
		"<FechaExpedicionFactura>01-01-2024</FechaExpedicionFactura>", "<FechaExpedicionFactura>2024-01-01</FechaExpedicionFactura>",
		"<TipoFactura>F1</TipoFactura>", `<TipoFactura a="1">F1</TipoFactura><TipoFactura>F2</TipoFactura><Otro>1</Otro>`,
		"<Encadenamiento><PrimerRegistro>S</PrimerRegistro></Encadenamiento>", "",
		"</RegistroAlta>", `<ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"/><x:Y xmlns:x="urn:x"/></RegistroAlta>`,
	)
	rec, err := verifactu.ParseRecord(doc)
	var ie *verifactu.IssuesError
	if !errors.As(err, &ie) || rec == nil {
		t.Fatalf("got %v", err)
	}
	var msgs []string
	for _, is := range ie.Issues {
		msgs = append(msgs, is.String())
	}
	all := strings.Join(msgs, "\n")
	for _, s := range []string{
		`invalid date "2024-01-01": the format is DD-MM-YYYY`,
		`attribute a of TipoFactura`,
		`TipoFactura occurs more than once`,
		`Otro is not an element of RegistroAlta`,
		`invalid amount "12,5"`,
		`has no time zone`,
		`Encadenamiento is missing`,
		`the signature of the record is not read`,
		`element Y in namespace "urn:x"`,
	} {
		if !strings.Contains(all, s) {
			t.Errorf("missing %q in\n%s", s, all)
		}
	}
	a := rec.(*verifactu.Alta)
	if a.Type != "F1" || a.ID.Number != "12345678/G33" || a.TaxTotal.String() != "12.35" {
		t.Errorf("read %+v", a)
	}

	for _, tt := range []struct{ name, doc string }{
		{"not XML", "<RegistroAlta>"},
		{"no namespace", "<RegistroAlta/>"},
		{"other root", `<Factura xmlns="` + verifactu.NamespaceRecord + `"/>`},
	} {
		if _, err := verifactu.ParseRecord([]byte(tt.doc)); err == nil {
			t.Errorf("%s: no error", tt.name)
		}
	}
}

func TestCheck(t *testing.T) {
	a := alta("", 30)
	a.ID.Issuer = "8989001K"
	a.Version = "2.0"
	a.Type = "F4"
	a.IssuerName = ""
	a.Breakdown = append(a.Breakdown, verifactu.Detail{Qualification: "S1", Exemption: "E1", Rate: invoice.MustDecimal("1000"), Base: invoice.MustDecimal("1.234")})
	a.Total = invoice.MustDecimal("1234567890123.00")
	a.Recipients[0].Other = &verifactu.OtherID{Type: "01", ID: "X"}
	a.Previous = &verifactu.Link{Issuer: "89890001K", Number: "1", Date: invoice.NewDate(2024, 1, 1), Hash: "3c464daf"}
	a.System.OnlyVeriFactu = "Y"
	err := a.Check()
	if err == nil {
		t.Fatal("no error")
	}
	for _, s := range []string{
		`IDVersion: "2.0" is not 1.0`,
		`IDFactura/IDEmisorFactura: "8989001K" is not a NIF: 9 characters`,
		`IDFactura/NumSerieFactura: missing`,
		`NombreRazonEmisor: missing`,
		`TipoFactura: "F4" is not one of the codes`,
		`Destinatarios/IDDestinatario: both a NIF and an IDOtro`,
		`Desglose/DetalleDesglose[3]: both CalificacionOperacion and OperacionExenta`,
		`Desglose/DetalleDesglose[3]/TipoImpositivo: 1000 has 4 digits before the point`,
		`Desglose/DetalleDesglose[3]/BaseImponibleOimporteNoSujeto: 1.234 has 3 decimals`,
		`ImporteTotal: 1234567890123.00 has 13 digits before the point`,
		`Encadenamiento/RegistroAnterior/Huella: "3c464daf" is not a SHA-256 hash`,
		`SistemaInformatico/TipoUsoPosibleSoloVerifactu: "Y" is not one of the codes`,
		`TipoHuella: missing`,
		`Huella: missing`,
	} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("missing %q in\n%v", s, err)
		}
	}
	var fe *verifactu.FieldError
	if !errors.As(err, &fe) {
		t.Errorf("%T is not a *FieldError", err)
	}

	n := &verifactu.Anulacion{}
	if err := n.Check(); err == nil || !strings.Contains(err.Error(), "IDFactura/IDEmisorFacturaAnulada: missing") {
		t.Errorf("cancellation: %v", err)
	}
	h := &verifactu.Header{Taxpayer: verifactu.Party{Name: "X", Other: &verifactu.OtherID{Type: "02", ID: "1"}}, Requirement: &verifactu.Requirement{}}
	if err := h.Check(); err == nil || !strings.Contains(err.Error(), "Cabecera/ObligadoEmision/IDOtro: only a NIF") ||
		!strings.Contains(err.Error(), "Cabecera/RemisionRequerimiento/RefRequerimiento: missing") {
		t.Errorf("header: %v", err)
	}
}

func FuzzParseRecord(f *testing.F) {
	f.Add(recordWith("CUOTA", "12.35", "IMPORTE", "123.45", "GENERADO", "2024-01-01T19:20:30+01:00", "HUELLA", "X"))
	f.Add(recordWith("CUOTA", "+1.", "IMPORTE", "007", "GENERADO", "2024-01-01T19:20:30.5Z", "HUELLA", ""))
	f.Fuzz(func(t *testing.T, data []byte) {
		rec, err := verifactu.ParseRecord(data)
		if rec == nil {
			if err == nil {
				t.Fatal("no record and no error")
			}
			return
		}
		// What Marshal writes reads back with the same hash input.
		doc, err := verifactu.Marshal(rec, nil)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := verifactu.ParseRecord(doc)
		if again == nil || again.HashInput() != rec.HashInput() {
			t.Fatalf("hash input %q, read again %v", rec.HashInput(), again)
		}
	})
}
