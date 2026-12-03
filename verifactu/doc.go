// Package verifactu builds, reads and checks the billing records of the
// Spanish invoicing systems (sistemas informáticos de facturación, Real
// Decreto 1007/2023), their chained hash, and the QR code that the invoices
// they issue carry, VERI*FACTU systems included.
//
// Every invoice issued by such a system gives a registration record
// (registro de facturación de alta, Alta), and the cancellation of an
// invoice a cancellation record (registro de facturación de anulación,
// Anulacion). The records of a system form a single chain: each holds the
// identification of the invoice of the previous record and its hash, and
// its own hash, the SHA-256 of a few of its values (Orden HAC/1177/2024,
// articles 7 and 13). A VERI*FACTU system sends its records to the AEAT as
// it generates them; the others keep them, sign them and record their
// events.
//
// # Records
//
// Alta and Anulacion follow the record designs of the AEAT,
// SuministroInformacion.xsd (RegistroAlta, RegistroAnulacion, version 1.0),
// element by element, the comment of each field naming its element; Batch
// is a submission of records (RegFactuSistemaFacturacion of
// SuministroLR.xsd). Marshal and MarshalBatch write them, ParseRecord and
// ParseBatch read them, reporting the values they cannot read and the
// elements the schemas do not define. Check reports the values that the
// schema does not admit: missing elements, lengths, codes, amounts.
//
// # Hash and chain
//
// The hash follows the specification of the AEAT, "Detalle de las
// especificaciones técnicas para generación de la huella o hash de los
// registros de facturación", version 0.1.2 of 27 August 2024: HashInput
// writes the values of the record that enter the hash (section 3), each its
// name, an equals sign and its value, separated by ampersands, and Hash
// returns their SHA-256 in hexadecimal capitals (section 5). Seal chains new
// records to the last record of the system and computes their hashes;
// Verify checks a chain received: the hash of each record, the link of each
// record to the previous one, the order of their times of generation. The
// three examples of section 6 of the specification are reproduced by the
// tests of the package.
//
// # QR code
//
// The QR code follows article 21 of the Orden and the specification of the
// AEAT, "Detalle de las especificaciones técnicas del código «QR» de la
// factura y de la «URL» del servicio de cotejo o remisión de información
// por parte del receptor de la factura", version 0.5.0 of 10 December 2025.
// It holds the URL of the service of verification of the AEAT with the NIF
// of the issuer, the series and number of the invoice, its issue date and
// its total. QR holds them; Alta.QR fills them from a record, String writes
// the URL, ParseQR reads one and Check reports each parameter that does not
// follow the specification, with the code of the error that the service of
// the AEAT returns for it. Symbol encodes the URL at error correction level
// M; placing the symbol on the invoice, with the texts Heading and Legend,
// is the job of the software that renders it.
//
// # Beyond the package
//
// The package produces, reads and checks the records; it does not transmit
// them to the AEAT (the web services of SuministroLR), nor sign them (the
// XAdES signature of the records of the systems that are not VERI*FACTU,
// article 14 of the Orden), nor keep the register of events (registro de
// eventos). It does not fill a record from an invoice.Invoice, nor apply the
// business rules and error codes of the validations of the AEAT, nor check
// the control character of the NIF. The Basque TicketBAI is package
// ticketbai; the SII is out of the package. Package ubl reads and writes
// the UBL invoices of the public solution of the AEAT, whose QR code
// (invoice.Spain.QR, BT-ES-25) is the URL that QR builds and ParseQR
// checks.
package verifactu
