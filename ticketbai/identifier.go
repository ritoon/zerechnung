package ticketbai

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ritoon/zerechnung/invoice"
)

// crcTable is the table of the CRC-8 of the specifications: polynomial
// x⁸ + x² + x + 1 (0x07), initial value 0, input and output not reflected,
// no final XOR (CRC-8/SMBUS). It is the table of the Java class of section
// 4 of annex V of the orders of the territories.
var crcTable = func() (t [256]byte) {
	for i := range t {
		c := byte(i)
		for range 8 {
			if c&0x80 != 0 {
				c = c<<1 ^ 0x07
			} else {
				c <<= 1
			}
		}
		t[i] = c
	}
	return t
}()

// CRC8 returns the CRC-8 of the UTF-8 encoding of s, in three decimal
// digits padded with zeros on the left (000 to 255): the last part of the
// identifier of an invoice and the parameter cr of its QR code.
func CRC8(s string) string {
	var c byte
	for i := 0; i < len(s); i++ {
		c = crcTable[c^s[i]]
	}
	return string([]byte{'0' + c/100, '0' + c/10%10, '0' + c%10})
}

// Identifier is the identifier of an invoice (código TicketBAI or código
// identificativo), printed on the invoice above its QR code: 39
// characters, TBAI-NIF-DDMMYY-SIGNATURE-CRC.
type Identifier struct {
	NIF  string       // the NIF of the issuer, 9 characters
	Date invoice.Date // the issue date of the invoice (FechaExpedicionFactura), written DDMMYY
	// Signature is the first 13 characters of the value of the signature
	// of the file of the invoice (SignatureValue).
	Signature string
}

// IdentifierLength is the length of the identifier of an invoice.
const IdentifierLength = 39

// Identifier returns the identifier of inv, of its issuer, its issue date
// and the beginning of the value of its signature. It fails when inv has
// no signature value of 13 characters at least: sign the file and read it
// with Parse, or set SignatureValue.
func (inv *Invoice) Identifier() (Identifier, error) {
	if len(inv.SignatureValue) < 13 {
		return Identifier{}, errors.New("ticketbai: the invoice has no signature value of 13 characters at least: the identifier is made of its beginning")
	}
	return Identifier{NIF: inv.Issuer.NIF, Date: inv.Date, Signature: inv.SignatureValue[:13]}, nil
}

// String returns the identifier: TBAI, the NIF, the date DDMMYY and the 13
// characters of the signature, separated by hyphens, then a hyphen and the
// CRC-8 of these 36 characters. String does not check the values: Check
// does.
func (id Identifier) String() string {
	s := id.prefix()
	return s + CRC8(s)
}

// prefix returns the 36 first characters of the identifier, which the CRC
// covers.
func (id Identifier) prefix() string {
	var b strings.Builder
	b.Grow(IdentifierLength)
	b.WriteString("TBAI-")
	b.WriteString(id.NIF)
	b.WriteByte('-')
	if !id.Date.IsZero() {
		b.WriteString(formatDate(id.Date)[:2])
		b.WriteString(formatDate(id.Date)[3:5])
		b.WriteString(formatDate(id.Date)[8:])
	}
	b.WriteByte('-')
	b.WriteString(id.Signature)
	b.WriteByte('-')
	return b.String()
}

// Check reports the parts of id that annex V of the orders does not admit,
// as a *FieldError each, joined: a NIF that does not have the form of
// NIFType, a missing date or one out of the years 2000 to 2099 that DDMMYY
// holds, a signature that is not 13 characters of base64.
func (id Identifier) Check() error {
	var c checker
	id.check(&c)
	return errors.Join(c.errs...)
}

func (id Identifier) check(c *checker) {
	c.nif("NIF", id.NIF)
	switch {
	case id.Date.IsZero():
		c.fail("Date", "missing: the issue date is mandatory")
	case !id.Date.Valid() || id.Date.Year() < 2000 || id.Date.Year() > 2099:
		c.fail("Date", "%s is not a date of the years 2000 to 2099, which the identifier writes DDMMYY", formatDate(id.Date))
	}
	if len(id.Signature) != 13 || !isBase64(id.Signature) {
		c.fail("Signature", "%q is not the 13 first characters of a signature value: characters of base64", id.Signature)
	}
}

// isBase64 reports whether s is made of the characters of base64.
func isBase64(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; !isLetter(c) && !isDigit(c) && c != '+' && c != '/' && c != '=' {
			return false
		}
	}
	return true
}

// ParseIdentifier reads the identifier of an invoice and checks it: its
// length, its separators, its parts as Identifier.Check does, and its CRC.
// The line breaks of an identifier printed on several lines, each but the
// last ending with its hyphen (section 3 of annex V), are removed first.
// The year YY is read 20YY. ParseIdentifier returns the parts it could
// read with the error, which joins a *FieldError for each fault.
func ParseIdentifier(s string) (Identifier, error) {
	s = strings.NewReplacer("\r", "", "\n", "").Replace(s)
	var id Identifier
	var c checker
	if len(s) != IdentifierLength || !strings.HasPrefix(s, "TBAI-") || s[14] != '-' || s[21] != '-' || s[35] != '-' {
		c.fail("", "%q is not an identifier TicketBAI: 39 characters, TBAI-NNNNNNNNN-DDMMYY-FFFFFFFFFFFFF-CRC", s)
		return id, errors.Join(c.errs...)
	}
	id.NIF, id.Signature = s[5:14], s[22:35]
	if d := s[15:21]; isDigits(d) {
		day, _ := strconv.Atoi(d[:2])
		month, _ := strconv.Atoi(d[2:4])
		year, _ := strconv.Atoi(d[4:])
		if date := invoice.NewDate(2000+year, time.Month(month), day); date.Valid() {
			id.Date = date
		}
	}
	if id.Date.IsZero() {
		c.fail("Date", "%q is not a date DDMMYY", s[15:21])
	}
	var parts checker
	id.check(&parts)
	for _, err := range parts.errs {
		// The date that cannot be read is already reported.
		if fe := err.(*FieldError); fe.Field != "Date" || !id.Date.IsZero() {
			c.errs = append(c.errs, err)
		}
	}
	if crc := CRC8(s[:36]); crc != s[36:] {
		c.fail("CRC", "%q is not the CRC-8 of the 36 first characters, %s", s[36:], crc)
	}
	return id, errors.Join(c.errs...)
}
