package ticketbai_test

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/ticketbai"
)

// sample returns a fictitious invoice that uses every element of the
// schema but those of a choice: an invoice with lines, two recipients, a
// corrective part and the three kinds of breakdown.
func sample() *ticketbai.Invoice {
	d := invoice.MustDecimal
	return &ticketbai.Invoice{
		Version: ticketbai.Version,
		Issuer:  ticketbai.Issuer{NIF: "B00000034", Name: "Ejemplo & Hijos, S.L."},
		Recipients: []ticketbai.Recipient{
			{NIF: "A00000000", Name: "Cliente <Uno>", PostalCode: "20001", Address: "Calle Mayor 1, Donostia"},
			{Other: &ticketbai.OtherID{Country: "FR", Type: "02", ID: "FR00000000000"}, Name: "Client Deux"},
		},
		SeveralRecipients:  "S",
		IssuedBy:           "N",
		Series:             "TB-2026",
		Number:             "000127",
		Date:               invoice.NewDate(2026, 12, 3),
		Time:               "10:20:30",
		Simplified:         "N",
		ReplacesSimplified: "N",
		Corrective: &ticketbai.Corrective{Code: "R1", Type: "S",
			Amount: &ticketbai.CorrectionAmount{Base: d("100.00"), Tax: d("21.00"), Surcharge: d("5.20")}},
		Corrected:     []ticketbai.InvoiceRef{{Series: "TB-2026", Number: "000100", Date: invoice.NewDate(2026, 11, 2)}},
		OperationDate: invoice.NewDate(2026, 12, 1),
		Description:   "Servicios de consultoría",
		Lines: []ticketbai.Line{
			{Description: "Consultoría", Quantity: d("2"), UnitPrice: d("50.12345678"), Discount: d("0.24691356"), Total: d("121.00")},
			{Description: "Desplazamiento", Quantity: d("1"), UnitPrice: d("10"), Total: d("10.00")},
		},
		Total:       d("131.00"),
		Withholding: d("-15.00"),
		CostBase:    d("0.00"),
		Regimes:     []string{"01", "51"},
		Breakdown: &ticketbai.Breakdown{
			Exempt: []ticketbai.Exempt{{Cause: "E1", Base: d("10.00")}},
			NotExempt: []ticketbai.NotExempt{{Type: "S1", VAT: []ticketbai.VAT{
				{Base: d("100.00"), Rate: d("21.00"), Tax: d("21.00"), SurchargeRate: d("5.2"), Surcharge: d("5.20"), SurchargeOrSimplified: "S"},
			}}},
			NotSubject: []ticketbai.NotSubject{{Cause: "OT", Amount: d("0.00")}},
		},
		Previous: &ticketbai.Link{Series: "TB-2026", Number: "000126", Date: invoice.NewDate(2026, 12, 2),
			Signature: strings.Repeat("AbC+/", 20)},
		Software:     ticketbai.Software{License: "TBAIGI00000000000000", DeveloperNIF: "B00000034", Name: "ZeRechnung", Version: "0.1"},
		DeviceSerial: "DEVICE-0001",
	}
}

func cancellation() *ticketbai.Cancellation {
	return &ticketbai.Cancellation{
		Version:      ticketbai.Version,
		Issuer:       ticketbai.Issuer{NIF: "B00000034", Name: "Ejemplo & Hijos, S.L."},
		Series:       "TB-2026",
		Number:       "000127",
		Date:         invoice.NewDate(2026, 12, 3),
		Software:     ticketbai.Software{License: "TBAIGI00000000000000", DeveloperOther: &ticketbai.OtherID{Country: "DE", Type: "02", ID: "DE000000000"}, Name: "ZeRechnung", Version: "0.1"},
		DeviceSerial: "DEVICE-0001",
	}
}

func marshal(t *testing.T, f ticketbai.File, indent bool) []byte {
	t.Helper()
	out, err := ticketbai.Marshal(f, &ticketbai.MarshalOptions{Indent: indent})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func parse(t *testing.T, data []byte) ticketbai.File {
	t.Helper()
	f, err := ticketbai.Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, data)
	}
	return f
}

func TestRoundTrip(t *testing.T) {
	byOp := sample()
	byOp.Breakdown = nil
	byOp.ByOperation = &ticketbai.OperationBreakdown{
		Services: &ticketbai.Breakdown{NotSubject: []ticketbai.NotSubject{{Cause: "RL", Amount: invoice.MustDecimal("50.00")}}},
		Goods:    &ticketbai.Breakdown{Exempt: []ticketbai.Exempt{{Cause: "E5", Base: invoice.MustDecimal("81.00")}}},
	}
	first := sample()
	first.Previous = nil
	first.Recipients = nil
	first.Corrective, first.Corrected = nil, nil
	for name, f := range map[string]ticketbai.File{"invoice": sample(), "by operation": byOp, "first": first, "cancellation": cancellation()} {
		if err := f.Check(); err != nil {
			t.Errorf("%s: Check: %v", name, err)
		}
		for _, indent := range []bool{false, true} {
			out := marshal(t, f, indent)
			if got := parse(t, out); !reflect.DeepEqual(got, f) {
				t.Errorf("%s, indent %v: read back\n%+v\nwant\n%+v", name, indent, got, f)
			}
			if again := marshal(t, parse(t, out), indent); !bytes.Equal(again, out) {
				t.Errorf("%s, indent %v: written again\n%s\nwant\n%s", name, indent, again, out)
			}
		}
	}
}

func TestMarshal(t *testing.T) {
	out := string(marshal(t, cancellation(), true))
	const want = `<?xml version="1.0" encoding="UTF-8"?>
<T:AnulaTicketBai xmlns:T="urn:ticketbai:anulacion">
  <Cabecera>
    <IDVersionTBAI>1.2</IDVersionTBAI>
  </Cabecera>
  <IDFactura>
    <Emisor>
      <NIF>B00000034</NIF>
      <ApellidosNombreRazonSocial>Ejemplo &amp; Hijos, S.L.</ApellidosNombreRazonSocial>
    </Emisor>
    <CabeceraFactura>
      <SerieFactura>TB-2026</SerieFactura>
      <NumFactura>000127</NumFactura>
      <FechaExpedicionFactura>03-12-2026</FechaExpedicionFactura>
    </CabeceraFactura>
  </IDFactura>
  <HuellaTBAI>
    <Software>
      <LicenciaTBAI>TBAIGI00000000000000</LicenciaTBAI>
      <EntidadDesarrolladora>
        <IDOtro>
          <CodigoPais>DE</CodigoPais>
          <IDType>02</IDType>
          <ID>DE000000000</ID>
        </IDOtro>
      </EntidadDesarrolladora>
      <Nombre>ZeRechnung</Nombre>
      <Version>0.1</Version>
    </Software>
    <NumSerieDispositivo>DEVICE-0001</NumSerieDispositivo>
  </HuellaTBAI>
</T:AnulaTicketBai>
`
	if out != want {
		t.Errorf("got\n%s\nwant\n%s", out, want)
	}
	// The mandatory elements are written, empty, and IDVersionTBAI 1.2.
	empty := string(marshal(t, &ticketbai.Invoice{}, false))
	for _, e := range []string{"<IDVersionTBAI>1.2</IDVersionTBAI>", "<NumFactura></NumFactura>", "<ImporteTotalFactura></ImporteTotalFactura>",
		"<Claves></Claves>", "<TipoDesglose></TipoDesglose>", "<LicenciaTBAI></LicenciaTBAI>", "<NIF></NIF>"} {
		if !strings.Contains(empty, e) {
			t.Errorf("no %s in\n%s", e, empty)
		}
	}
	for _, f := range []ticketbai.File{nil, (*ticketbai.Invoice)(nil), (*ticketbai.Cancellation)(nil)} {
		if _, err := ticketbai.Marshal(f, nil); err == nil {
			t.Errorf("Marshal(%#v) did not fail", f)
		}
	}
}

// TestCheck breaks the sample invoice one value at a time.
func TestCheck(t *testing.T) {
	d := invoice.MustDecimal
	for _, c := range []struct {
		field string
		edit  func(*ticketbai.Invoice)
	}{
		{"Cabecera/IDVersionTBAI", func(i *ticketbai.Invoice) { i.Version = "1.1" }},
		{"Sujetos/Emisor/NIF", func(i *ticketbai.Invoice) { i.Issuer.NIF = "B0000003" }},
		{"Sujetos/Emisor/NIF", func(i *ticketbai.Invoice) { i.Issuer.NIF = "BB0000003" }},
		{"Sujetos/Emisor/ApellidosNombreRazonSocial", func(i *ticketbai.Invoice) { i.Issuer.Name = "  " }},
		{"Sujetos/Emisor/ApellidosNombreRazonSocial", func(i *ticketbai.Invoice) { i.Issuer.Name = strings.Repeat("é", 121) }},
		{"Sujetos/Destinatarios", func(i *ticketbai.Invoice) { i.Recipients = make([]ticketbai.Recipient, 101) }},
		{"Sujetos/Destinatarios/IDDestinatario[1]", func(i *ticketbai.Invoice) { i.Recipients[0].Other = &ticketbai.OtherID{Type: "02"} }},
		{"Sujetos/Destinatarios/IDDestinatario[2]/IDOtro/CodigoPais", func(i *ticketbai.Invoice) { i.Recipients[1].Other.Country = "XX" }},
		{"Sujetos/Destinatarios/IDDestinatario[2]/IDOtro/IDType", func(i *ticketbai.Invoice) { i.Recipients[1].Other.Type = "07" }},
		{"Sujetos/Destinatarios/IDDestinatario[2]/IDOtro/ID", func(i *ticketbai.Invoice) { i.Recipients[1].Other.ID = strings.Repeat("1", 21) }},
		{"Sujetos/Destinatarios/IDDestinatario[1]/Direccion", func(i *ticketbai.Invoice) { i.Recipients[0].Address = strings.Repeat("a", 251) }},
		{"Sujetos/VariosDestinatarios", func(i *ticketbai.Invoice) { i.SeveralRecipients = "s" }},
		{"Sujetos/EmitidaPorTercerosODestinatario", func(i *ticketbai.Invoice) { i.IssuedBy = "E" }},
		{"Factura/CabeceraFactura/SerieFactura", func(i *ticketbai.Invoice) { i.Series = strings.Repeat("S", 21) }},
		{"Factura/CabeceraFactura/NumFactura", func(i *ticketbai.Invoice) { i.Number = "" }},
		{"Factura/CabeceraFactura/FechaExpedicionFactura", func(i *ticketbai.Invoice) { i.Date = invoice.Date{} }},
		{"Factura/CabeceraFactura/HoraExpedicionFactura", func(i *ticketbai.Invoice) { i.Time = "10:20" }},
		{"Factura/CabeceraFactura/HoraExpedicionFactura", func(i *ticketbai.Invoice) { i.Time = "24:00:00" }},
		{"Factura/CabeceraFactura/FacturaRectificativa/Codigo", func(i *ticketbai.Invoice) { i.Corrective.Code = "R6" }},
		{"Factura/CabeceraFactura/FacturaRectificativa/Tipo", func(i *ticketbai.Invoice) { i.Corrective.Type = "" }},
		{"Factura/CabeceraFactura/FacturaRectificativa/ImporteRectificacionSustitutiva/CuotaRectificada", func(i *ticketbai.Invoice) { i.Corrective.Amount.Tax = invoice.Decimal{} }},
		{"Factura/CabeceraFactura/FacturasRectificadasSustituidas/IDFacturaRectificadaSustituida/NumFactura", func(i *ticketbai.Invoice) { i.Corrected[0].Number = "" }},
		{"Factura/DatosFactura/DescripcionFactura", func(i *ticketbai.Invoice) { i.Description = strings.Repeat("d", 251) }},
		{"Factura/DatosFactura/DetallesFactura/IDDetalleFactura[1]/ImporteUnitario", func(i *ticketbai.Invoice) { i.Lines[0].UnitPrice = d("1.123456789") }},
		{"Factura/DatosFactura/DetallesFactura/IDDetalleFactura[2]/Cantidad", func(i *ticketbai.Invoice) { i.Lines[1].Quantity = d("1234567890123") }},
		{"Factura/DatosFactura/ImporteTotalFactura", func(i *ticketbai.Invoice) { i.Total = d("131.001") }},
		{"Factura/DatosFactura/ImporteTotalFactura", func(i *ticketbai.Invoice) { i.Total = invoice.Decimal{} }},
		{"Factura/DatosFactura/Claves", func(i *ticketbai.Invoice) { i.Regimes = nil }},
		{"Factura/DatosFactura/Claves", func(i *ticketbai.Invoice) { i.Regimes = []string{"01", "02", "03", "04"} }},
		{"Factura/DatosFactura/Claves/IDClave[2]/ClaveRegimenIvaOpTrascendencia", func(i *ticketbai.Invoice) { i.Regimes[1] = "16" }},
		{"Factura/TipoDesglose", func(i *ticketbai.Invoice) { i.Breakdown = nil }},
		{"Factura/TipoDesglose", func(i *ticketbai.Invoice) { i.ByOperation = &ticketbai.OperationBreakdown{} }},
		{"Factura/TipoDesglose/DesgloseFactura/Sujeta/Exenta/DetalleExenta/CausaExencion", func(i *ticketbai.Invoice) { i.Breakdown.Exempt[0].Cause = "E7" }},
		{"Factura/TipoDesglose/DesgloseFactura/Sujeta/Exenta", func(i *ticketbai.Invoice) { i.Breakdown.Exempt = make([]ticketbai.Exempt, 8) }},
		{"Factura/TipoDesglose/DesgloseFactura/Sujeta/NoExenta/DetalleNoExenta/DesgloseIVA", func(i *ticketbai.Invoice) { i.Breakdown.NotExempt[0].VAT = nil }},
		{"Factura/TipoDesglose/DesgloseFactura/Sujeta/NoExenta/DetalleNoExenta/DesgloseIVA/DetalleIVA/TipoImpositivo", func(i *ticketbai.Invoice) { i.Breakdown.NotExempt[0].VAT[0].Rate = d("-21") }},
		{"Factura/TipoDesglose/DesgloseFactura/Sujeta/NoExenta/DetalleNoExenta/DesgloseIVA/DetalleIVA/TipoRecargoEquivalencia", func(i *ticketbai.Invoice) { i.Breakdown.NotExempt[0].VAT[0].SurchargeRate = d("1000") }},
		{"Factura/TipoDesglose/DesgloseFactura/NoSujeta/DetalleNoSujeta/Causa", func(i *ticketbai.Invoice) { i.Breakdown.NotSubject[0].Cause = "XX" }},
		{"HuellaTBAI/EncadenamientoFacturaAnterior/SignatureValueFirmaFacturaAnterior", func(i *ticketbai.Invoice) { i.Previous.Signature += "x" }},
		{"HuellaTBAI/Software/LicenciaTBAI", func(i *ticketbai.Invoice) { i.Software.License = "" }},
		{"HuellaTBAI/Software/EntidadDesarrolladora/NIF", func(i *ticketbai.Invoice) { i.Software.DeveloperNIF = "" }},
		{"HuellaTBAI/NumSerieDispositivo", func(i *ticketbai.Invoice) { i.DeviceSerial = strings.Repeat("0", 31) }},
	} {
		inv := sample()
		c.edit(inv)
		err := inv.Check()
		var fe *ticketbai.FieldError
		if !errors.As(err, &fe) || fe.Field != c.field {
			t.Errorf("%s: %v", c.field, err)
		}
	}
}

func TestCheckCancellation(t *testing.T) {
	c := cancellation()
	c.Issuer.NIF = "123456789"
	c.Number = " "
	c.Software.DeveloperOther.Type = ""
	err := c.Check()
	for _, field := range []string{"IDFactura/Emisor/NIF", "IDFactura/CabeceraFactura/NumFactura", "HuellaTBAI/Software/EntidadDesarrolladora/IDOtro/IDType"} {
		if err == nil || !strings.Contains(err.Error(), field+":") {
			t.Errorf("no error on %s: %v", field, err)
		}
	}
}

// TestParseIssues reads documents with parts that the schemas do not
// define or values that cannot be read: Parse reads the rest and reports
// each of them.
func TestParseIssues(t *testing.T) {
	doc := string(marshal(t, sample(), true))
	for _, c := range []struct {
		name, old, new, msg string
		undefined           bool
	}{
		{"unknown element", "<Cabecera>", "<Cabecera><Otro/>", "Otro is not an element of Cabecera", true},
		{"element in a namespace", "<Cabecera>", `<Cabecera><x:Otro xmlns:x="urn:x"/>`, `element Otro in namespace "urn:x"`, true},
		{"qualified element", "<IDVersionTBAI>1.2</IDVersionTBAI>", `<T:IDVersionTBAI>1.2</T:IDVersionTBAI>`, `element IDVersionTBAI in namespace "urn:ticketbai:emision"`, true},
		{"unqualified signature", "</HuellaTBAI>", "</HuellaTBAI><Signature/>", "Signature is not an element of TicketBai", true},
		{"attribute", "<Factura>", `<Factura id="1">`, "attribute id of Factura", true},
		{"text", "<Factura>", "<Factura>texto", "Factura holds elements, not text", true},
		{"repeated", "<NumFactura>000127</NumFactura>", "<NumFactura>000127</NumFactura><NumFactura>2</NumFactura>", "NumFactura occurs more than once", true},
		{"date", "03-12-2026", "2026-12-03", `invalid date "2026-12-03"`, false},
		{"amount", "<ImporteTotalFactura>131.00", "<ImporteTotalFactura>131,00", `invalid amount "131,00"`, false},
		{"amount without digit before the point", "<ImporteTotalFactura>131.00", "<ImporteTotalFactura>.5", `invalid amount ".5"`, false},
		{"rate with a sign", "<TipoImpositivo>21.00", "<TipoImpositivo>+21.00", `invalid rate "+21.00"`, false},
	} {
		in := strings.Replace(doc, c.old, c.new, 1)
		if in == doc {
			t.Fatalf("%s: %q not found", c.name, c.old)
		}
		f, err := ticketbai.Parse([]byte(in))
		var ie *ticketbai.IssuesError
		if !errors.As(err, &ie) || f == nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(ie.Issues) != 1 || !strings.Contains(ie.Issues[0].Message, c.msg) || ie.Issues[0].Undefined != c.undefined {
			t.Errorf("%s: %+v", c.name, ie.Issues)
		}
	}
	if _, err := ticketbai.Parse([]byte(`<TicketBai xmlns="urn:other"/>`)); !errors.Is(err, ticketbai.ErrNotTicketBAI) {
		t.Errorf("other root: %v", err)
	}
	if _, err := ticketbai.Parse([]byte(`<TicketBai`)); err == nil || errors.Is(err, ticketbai.ErrNotTicketBAI) {
		t.Errorf("not XML: %v", err)
	}
}

// TestParseSignatureValue reads the value of a signature, its line breaks
// removed, and reports a signature without value.
func TestParseSignatureValue(t *testing.T) {
	doc := string(marshal(t, cancellation(), false))
	sig := `<ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"><ds:SignatureValue>AbCd
EfGh
</ds:SignatureValue></ds:Signature>`
	f := parse(t, []byte(strings.Replace(doc, "</T:AnulaTicketBai>", sig+"</T:AnulaTicketBai>", 1)))
	if got := f.Signature(); got != "AbCdEfGh" {
		t.Errorf("signature value %q", got)
	}
	_, err := ticketbai.Parse([]byte(strings.Replace(doc, "</T:AnulaTicketBai>", `<ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"/></T:AnulaTicketBai>`, 1)))
	var ie *ticketbai.IssuesError
	if !errors.As(err, &ie) || !strings.Contains(ie.Issues[0].Message, "no SignatureValue") {
		t.Errorf("signature without value: %v", err)
	}
}

// TestTotalText keeps the text of ImporteTotalFactura, which the parameter
// i of the QR code holds as the file does, value and format.
func TestTotalText(t *testing.T) {
	doc := strings.Replace(string(marshal(t, sample(), false)), "<ImporteTotalFactura>131.00<", "<ImporteTotalFactura>+131.0<", 1)
	inv := parse(t, []byte(doc)).(*ticketbai.Invoice)
	if !bytes.Contains(marshal(t, inv, false), []byte("<ImporteTotalFactura>+131.0<")) {
		t.Error("the text of the total is not written back")
	}
	inv.SignatureValue = strings.Repeat("A", 20)
	q, err := inv.QR(ticketbai.Gipuzkoa)
	if err != nil {
		t.Fatal(err)
	}
	if q.Amount != "+131.0" || !strings.Contains(q.String(), "&i=%2B131.0&cr=") {
		t.Errorf("QR %s", q)
	}
	inv.Total = invoice.MustDecimal("12.5")
	if !bytes.Contains(marshal(t, inv, false), []byte("<ImporteTotalFactura>12.5<")) {
		t.Error("the changed total is not written")
	}
}

func TestChain(t *testing.T) {
	first, second, third := sample(), sample(), sample()
	first.Number, second.Number, third.Number = "1", "2", "3"
	if err := second.Chain(first); err == nil {
		t.Error("chained to an invoice without signature value")
	}
	first.SignatureValue = strings.Repeat("0123456789", 12)
	second.SignatureValue = "short"
	if err := first.Chain(nil); err != nil || first.Previous != nil {
		t.Errorf("first: %v, %+v", err, first.Previous)
	}
	if err := second.Chain(first); err != nil {
		t.Fatal(err)
	}
	if err := third.Chain(second); err != nil {
		t.Fatal(err)
	}
	want := ticketbai.Link{Series: "TB-2026", Number: "1", Date: first.Date, Signature: first.SignatureValue[:100]}
	if *second.Previous != want {
		t.Errorf("link %+v", *second.Previous)
	}
	if err := second.Check(); err != nil {
		t.Error(err)
	}
	if err := ticketbai.VerifyChain(first, second, third); err != nil {
		t.Errorf("VerifyChain: %v", err)
	}
	third.Previous.Number = "1"
	second.Previous.Signature = second.Previous.Signature[1:]
	third.Issuer.NIF = "A00000000"
	err := ticketbai.VerifyChain(first, second, third)
	var ce *ticketbai.ChainError
	if !errors.As(err, &ce) || ce.Index != 1 {
		t.Errorf("VerifyChain: %v", err)
	}
	for _, msg := range []string{"invoice 2: the link does not hold", "invoice 3: the NIF of the issuer", "invoice 3: the link designates"} {
		if !strings.Contains(err.Error(), msg) {
			t.Errorf("no %q in %v", msg, err)
		}
	}
	second.Previous = nil
	if err := ticketbai.VerifyChain(first, second); err == nil || !strings.Contains(err.Error(), "no link") {
		t.Errorf("VerifyChain without link: %v", err)
	}
}
