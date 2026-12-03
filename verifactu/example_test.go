package verifactu_test

import (
	"fmt"
	"time"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/verifactu"
)

// The registration record of an invoice, chained to the last record of the
// system, its XML and the URL of its QR code.
func ExampleSeal() {
	a := &verifactu.Alta{
		ID:          verifactu.InvoiceID{Issuer: "89890001K", Number: "12345678/G33", Date: invoice.NewDate(2024, 1, 1)},
		IssuerName:  "Emisor Ficticio SL",
		Type:        "F1",
		Description: "Venta de material de oficina",
		Recipients:  []verifactu.Party{{Name: "Cliente Ficticio SA", NIF: "89890003T"}},
		Breakdown: []verifactu.Detail{{Tax: "01", Regime: "01", Qualification: "S1",
			Rate: invoice.MustDecimal("21"), Base: invoice.MustDecimal("58.81"), TaxAmount: invoice.MustDecimal("12.35")},
			{Tax: "01", Regime: "01", Exemption: "E1", Base: invoice.MustDecimal("52.29")}},
		TaxTotal: invoice.MustDecimal("12.35"),
		Total:    invoice.MustDecimal("123.45"),
		System: verifactu.System{Producer: "Programas Ficticios SL", ProducerNIF: "89890002E", Name: "Facturador",
			ID: "FF", Version: "1.0.0", InstallationNumber: "0001",
			OnlyVeriFactu: "S", MultipleTaxpayers: "N", SeveralTaxpayers: "N"},
		Generated: time.Date(2024, 1, 1, 19, 20, 30, 0, time.FixedZone("", 3600)),
	}
	var last verifactu.Record // the last record of the system; nil for the first one
	if err := verifactu.Seal(last, a); err != nil {
		panic(err)
	}
	if err := a.Check(); err != nil {
		panic(err)
	}
	doc, err := verifactu.Marshal(a, nil) // or verifactu.MarshalBatch to send it
	if err != nil {
		panic(err)
	}
	_ = doc
	fmt.Println(a.Hash)
	fmt.Println(verifactu.Heading)
	fmt.Println(a.QR().String()) // a.QR().Symbol() draws it, 30 to 40 mm wide
	fmt.Println(verifactu.Legend)
	// Output:
	// 3C464DAF61ACB827C65FDA19F352A4E3BDC2C640E9E9FC4CC058073F38F12F60
	// QR tributario:
	// https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/ValidarQR?nif=89890001K&numserie=12345678%2FG33&fecha=01-01-2024&importe=123.45
	// Factura verificable en la sede electrónica de la AEAT
}

// The check of a chain of records received.
func ExampleVerify() {
	batch, err := verifactu.ParseBatch([]byte(`<sum:RegFactuSistemaFacturacion
	xmlns:sum="https://www2.agenciatributaria.gob.es/static_files/common/internet/dep/aplicaciones/es/aeat/tike/cont/ws/SuministroLR.xsd"
	xmlns:sum1="https://www2.agenciatributaria.gob.es/static_files/common/internet/dep/aplicaciones/es/aeat/tike/cont/ws/SuministroInformacion.xsd">
<sum:Cabecera><sum1:ObligadoEmision><sum1:NombreRazon>Emisor Ficticio SL</sum1:NombreRazon><sum1:NIF>89890001K</sum1:NIF></sum1:ObligadoEmision></sum:Cabecera>
<sum:RegistroFactura><sum1:RegistroAnulacion>
	<sum1:IDVersion>1.0</sum1:IDVersion>
	<sum1:IDFactura><sum1:IDEmisorFacturaAnulada>89890001K</sum1:IDEmisorFacturaAnulada><sum1:NumSerieFacturaAnulada>12345679/G34</sum1:NumSerieFacturaAnulada><sum1:FechaExpedicionFacturaAnulada>01-01-2024</sum1:FechaExpedicionFacturaAnulada></sum1:IDFactura>
	<sum1:Encadenamiento><sum1:RegistroAnterior><sum1:IDEmisorFactura>89890001K</sum1:IDEmisorFactura><sum1:NumSerieFactura>12345679/G34</sum1:NumSerieFactura><sum1:FechaExpedicionFactura>01-01-2024</sum1:FechaExpedicionFactura><sum1:Huella>F7B94CFD8924EDFF273501B01EE5153E4CE8F259766F88CF6ACB8935802A2B97</sum1:Huella></sum1:RegistroAnterior></sum1:Encadenamiento>
	<sum1:SistemaInformatico><sum1:NombreRazon>Programas Ficticios SL</sum1:NombreRazon><sum1:NIF>89890002E</sum1:NIF><sum1:NombreSistemaInformatico>Facturador</sum1:NombreSistemaInformatico><sum1:IdSistemaInformatico>FF</sum1:IdSistemaInformatico><sum1:Version>1.0.0</sum1:Version><sum1:NumeroInstalacion>0001</sum1:NumeroInstalacion><sum1:TipoUsoPosibleSoloVerifactu>S</sum1:TipoUsoPosibleSoloVerifactu><sum1:TipoUsoPosibleMultiOT>N</sum1:TipoUsoPosibleMultiOT><sum1:IndicadorMultiplesOT>N</sum1:IndicadorMultiplesOT></sum1:SistemaInformatico>
	<sum1:FechaHoraHusoGenRegistro>2024-01-01T19:20:40+01:00</sum1:FechaHoraHusoGenRegistro>
	<sum1:TipoHuella>01</sum1:TipoHuella>
	<sum1:Huella>177547C0D57AC74748561D054A9CEC14B4C4EA23D1BEFD6F2E69E3A388F90C68</sum1:Huella>
</sum1:RegistroAnulacion></sum:RegistroFactura>
</sum:RegFactuSistemaFacturacion>`))
	if err != nil {
		panic(err)
	}
	fmt.Println(verifactu.Verify(batch.Records...))
	// Output:
	// <nil>
}
