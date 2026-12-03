package ticketbai

import "strconv"

// Territory is one of the three historical territories of the Basque
// Country, whose provincial council (diputación foral) sets the
// specifications of TicketBAI: the schemas are the same, the signature
// policy and the URL of the QR code differ.
type Territory int

// The territories.
const (
	Araba    Territory = iota + 1 // Álava: Orden Foral 802/2021, de 27 de diciembre
	Bizkaia                       // Bizkaia (Batuz): Orden Foral 1482/2020, de 9 de septiembre, as amended
	Gipuzkoa                      // Gipuzkoa: Orden Foral 521/2020, de 23 de diciembre, as amended
)

// Policy is the signature policy of a territory, which the signature of a
// TicketBAI file identifies (xades:SignaturePolicyIdentifier): its
// identifier and the SHA-256 digest, in base64, of its document.
type Policy struct {
	Identifier string
	Digest     string
}

// territories holds what differs between the territories: their name, the
// URL of the QR code in production and in test, the signature policy and
// the other digests of the policy that ReadSignature accepts.
var territories = [...]struct {
	name         string
	qr, qrTest   string
	policy       Policy
	otherDigests []string
	rsaOnly      bool
	minBits      int
}{
	Araba: {
		name: "Araba",
		// Annex V of Orden Foral 802/2021; the test URL of the guide of the
		// test environment of the Diputación Foral de Álava.
		qr:     "https://ticketbai.araba.eus/tbai/qrtbai/",
		qrTest: "https://pruebas-ticketbai.araba.eus/tbai/qrtbai/",
		// The page of the technical documentation of TicketBAI of the
		// Diputación Foral de Álava gives the identifier and the digest of
		// the policy (document of 30 May 2022). The examples of January 2022
		// carry the digest of the earlier document.
		policy:       Policy{"https://ticketbai.araba.eus/tbai/sinadura/", "4Vk3uExj7tGn9DyUCPDsV9HRmK6KZfYdRiW3StOjcQA="},
		otherDigests: []string{"d69VEBc4ED4QbwnDtCA2JESgJiw+rwzfutcaSl5gYvM="},
		// The policy of Álava admits the RSA algorithms of ETSI TS 119 312
		// only, with keys of more than 1024 bits.
		rsaOnly: true, minBits: 1025,
	},
	Bizkaia: {
		name: "Bizkaia",
		// Annex V of Orden Foral 1482/2020; Bizkaia publishes no URL for
		// tests.
		qr: "https://batuz.eus/QRTBAI/",
		// Orden Foral 1482/2020 as amended by Orden Foral 601/2025, de 5 de
		// diciembre (BOB of 16 December 2025): specifications of the
		// electronic signature, version 1.2.
		policy: Policy{"https://www.batuz.eus/fitxategiak/batuz/ticketbai/sinadura_elektronikoaren_zehaztapenak_especificaciones_de_la_firma_electronica_v1_2.pdf",
			"ODqaRy1UVthzP7SpiNP4f950jTxgYC63kTnPQHJGLZw="},
	},
	Gipuzkoa: {
		name: "Gipuzkoa",
		// Annex V of Orden Foral 521/2020 (consolidated text of 23 February
		// 2026); the test URL of the guide of the test environment of the
		// Diputación Foral de Gipuzkoa.
		qr:     "https://tbai.egoitza.gipuzkoa.eus/qr/",
		qrTest: "https://tbai.prep.gipuzkoa.eus/qr/",
		// TicketBAI_Política_firma_v_1_2.pdf, of 19 February 2026, to which
		// the identifier leads.
		policy: Policy{"https://www.gipuzkoa.eus/ticketbai/sinadura", "4LDJbY5hqHHHX858s9QV1P8yVGzo6H23P/iNRRv+PnQ="},
	},
}

func (t Territory) valid() bool { return t >= Araba && t <= Gipuzkoa }

// String returns the name of the territory in Basque: Araba, Bizkaia or
// Gipuzkoa.
func (t Territory) String() string {
	if !t.valid() {
		return "Territory(" + strconv.Itoa(int(t)) + ")"
	}
	return territories[t].name
}

// Policy returns the signature policy of the territory, under which Sign
// signs; the zero Policy for a value that is not a territory.
func (t Territory) Policy() Policy {
	if !t.valid() {
		return Policy{}
	}
	return territories[t].policy
}

// URL returns the URL of the service of the territory that the QR code
// leads to, with its final slash: that of production, or of the test
// environment when test is set. Bizkaia publishes no URL for tests: URL
// then returns "".
func (t Territory) URL(test bool) string {
	switch {
	case !t.valid():
		return ""
	case test:
		return territories[t].qrTest
	default:
		return territories[t].qr
	}
}
