// Package ticketbai builds, reads, checks and signs the files of TicketBAI,
// the system of the three historical territories of the Basque Country
// (Araba/Álava, Bizkaia and Gipuzkoa) under which an invoicing software
// generates and signs a file for each invoice before issuing it, and prints
// on the invoice its identifier and its QR code.
//
// The package is named after the system, as the three provincial councils
// (diputaciones forales) name it in the identifiers, schemas and URLs they
// publish: what it covers is common to them, and Territory holds what
// differs.
//
// # Files
//
// An invoice gives a file of the invoice (fichero de alta, Invoice), the
// cancellation of an invoice a file of cancellation (fichero de anulación,
// Cancellation). They follow the schemas 1.2.2 that the three territories
// publish, the same in the three of them (ticketBaiV1-2-2.xsd,
// Anula_ticketBaiV1-2-2.xsd, IDVersionTBAI 1.2), element by element, the
// comment of each field naming its element. Marshal writes them, Parse
// reads them, reporting the values it cannot read and the elements the
// schemas do not define, and reads the value of their signature. Check
// reports the values that the schemas do not admit: missing elements,
// lengths, codes, amounts, NIF, dates and times.
//
// # Chain and signature
//
// The files of the invoices of an issuer form a chain: each holds the
// series, the number and the issue date of the previous invoice and the
// first 100 characters of the value of its signature ("Functional and
// technical specifications of the TicketBAI system", version 1.1 of 12
// February 2020). Invoice.Chain links a file to the previous one;
// VerifyChain checks a chain of invoices.
//
// Each file is signed in XAdES-EPES, enveloped, under the signature policy
// of the territory: Sign signs a file, ReadSignature verifies the
// signature and describes it, Signature.Check checks it against the policy
// of a territory. The policies are those that the territories publish:
// Álava, https://ticketbai.araba.eus/tbai/sinadura/ (RSA keys of more than
// 1024 bits only); Bizkaia, version 1.2 of its specifications of the
// electronic signature (Orden Foral 1482/2020 as amended by Orden Foral
// 601/2025, de 5 de diciembre); Gipuzkoa,
// https://www.gipuzkoa.eus/ticketbai/sinadura, version 1.2 of 19 February
// 2026. The tests verify the signatures of the official examples of Álava
// and the policy of those of Gipuzkoa.
//
// # Identifier and QR code
//
// The identifier of an invoice (código TicketBAI) and its QR code follow
// annex V of the orders of the territories: Orden Foral 802/2021, de 27 de
// diciembre, of Álava; Orden Foral 1482/2020, de 9 de septiembre, of
// Bizkaia; Orden Foral 521/2020, de 23 de diciembre, of Gipuzkoa. The
// identifier, 39 characters, holds the NIF of the issuer, the issue date
// and the first 13 characters of the value of the signature, and their
// CRC-8 (CRC8); Identifier holds its parts, ParseIdentifier reads one. The
// QR code holds the URL of the service of the territory that checks the
// invoices, with the identifier, the series, the number and the total of
// the invoice, and the CRC-8 of the whole; QR holds them, String writes the
// URL, ParseQR reads one, Symbol encodes it at error correction level M.
// The tests reproduce the examples of the annexes.
//
// # Beyond the package
//
// The package produces, reads, checks and signs the files; it does not send
// them to the provincial councils: neither the web services of Álava and
// Gipuzkoa (alta, anulación, Zuzendu, Kontsulta) nor the LROE of Bizkaia
// (Batuz, models 140 and 240), which wraps the files in its own messages.
// It does not apply the validations of the territories between the values
// (the total against the breakdown, the address of the recipient that
// Gipuzkoa requires…), nor check the control character of the NIF, nor
// trust in the certificate of a signature and its revocation. It does not
// fill a file from an invoice.Invoice. VERI*FACTU, the system of the rest
// of Spain, is package verifactu.
package ticketbai
