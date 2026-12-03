package ticketbai

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/qrcode"
)

// QR is the content of the QR code of an invoice (section 2 of annex V of
// the orders of the territories): the URL of the service of the territory
// that checks the invoices, with the identifier, the series, the number
// and the total of the invoice as parameters, and the CRC-8 of the whole.
type QR struct {
	Territory Territory // the territory, whose service the URL leads to
	// Test is set for the URL of the test environment of the territory
	// instead of production. Bizkaia publishes none.
	Test   bool
	ID     string // id: the identifier of the invoice, 39 characters
	Series string // s: the series of the invoice (SerieFactura), 20 characters at most
	Number string // nf: the number of the invoice (NumFactura), 20 characters at most
	// Amount is the total of the invoice (ImporteTotalFactura), "both the
	// value and the format" of the file: a sign or not, 12 digits at most
	// before the point and 2 after it.
	Amount string // i
}

// QR returns the content of the QR code of inv for territory t: its
// identifier, its series and number, and its total as the file writes it.
// It fails when inv has no signature value, of which the identifier is
// made. Set Test on the result for the test environment.
func (inv *Invoice) QR(t Territory) (*QR, error) {
	id, err := inv.Identifier()
	if err != nil {
		return nil, err
	}
	return &QR{Territory: t, ID: id.String(), Series: inv.Series, Number: inv.Number, Amount: inv.totalText()}, nil
}

// String returns the URL that the QR code holds: the URL of the service of
// the territory, then the parameters id, s, nf and i, in that order, their
// values encoded in UTF-8 as java.net.URLEncoder encodes them (letters,
// digits and .-*_ stay, a space becomes a plus sign, any other byte %XX),
// then the parameter cr, the CRC-8 of the URL up to it ("&cr=" excluded).
// The parameter s is written, empty, for an invoice without series. String
// does not check the values: Check does.
func (q *QR) String() string {
	s := q.withoutCRC()
	return s + "&cr=" + CRC8(s)
}

func (q *QR) withoutCRC() string {
	var b strings.Builder
	b.WriteString(q.Territory.URL(q.Test))
	b.WriteString("?id=")
	b.WriteString(encodeParam(q.ID))
	b.WriteString("&s=")
	b.WriteString(encodeParam(q.Series))
	b.WriteString("&nf=")
	b.WriteString(encodeParam(q.Number))
	b.WriteString("&i=")
	b.WriteString(encodeParam(q.Amount))
	return b.String()
}

// encodeParam encodes s as java.net.URLEncoder.encode(s, "UTF-8") does:
// letters, digits and the characters .-*_ stay, a space becomes a plus sign,
// any other byte of the UTF-8 encoding becomes %XX, in capitals.
func encodeParam(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case isLetter(c), isDigit(c), c == '.', c == '-', c == '*', c == '_':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

// Symbol checks q and encodes its URL in a QR Code symbol of ISO/IEC
// 18004:2015 at error correction level M, in byte mode, the URL in UTF-8
// (section 2 of annex V). Draw it with the PNG or SVG method of the symbol
// at 30 × 30 to 40 × 40 mm, with 6 mm of white around it as recommended,
// at the bottom of a page in portrait or on the right in landscape, under
// the identifier of the invoice (section 3).
func (q *QR) Symbol() (*qrcode.Symbol, error) {
	if err := q.Check(); err != nil {
		return nil, err
	}
	return qrcode.Encode([]byte(q.String()), qrcode.Options{Level: qrcode.Medium})
}

// ParseQR reads the URL of a QR code and checks it as Check does. It returns
// the values it could read with the error, which joins a *FieldError for
// each fault: a URL that is not that of the service of a territory, a part
// of the query without an equals sign, a parameter that is not one of the
// five of the specification or that is repeated, a value whose
// percent-encoding is broken, a parameter cr that is not the last one or
// not the CRC-8 of the URL that precedes it, then the findings of Check.
// The CRC is computed on the URL as it is written, whatever the encoding
// of its parameters; a missing s is read as an invoice without series.
func ParseQR(s string) (*QR, error) {
	q := new(QR)
	var c checker
	base, query, ok := strings.Cut(s, "?")
	found := false
	for t := Araba; t <= Gipuzkoa && !found; t++ {
		for _, test := range []bool{false, true} {
			if u := t.URL(test); u != "" && u == base {
				q.Territory, q.Test, found = t, test, true
				break
			}
		}
	}
	if !found {
		c.fail("", "%q is not the URL of the service of a territory: %s, %s or %s, or that of its test environment",
			base, Araba.URL(false), Bizkaia.URL(false), Gipuzkoa.URL(false))
	}
	if !ok {
		c.fail("", "the URL has no parameters: the QR code holds id, s, nf, i and cr")
		return q, errors.Join(c.errs...)
	}
	parts := strings.Split(query, "&")
	seen := make(map[string]bool)
	var crcText string
	for i, part := range parts {
		k, v, eq := strings.Cut(part, "=")
		if !eq {
			c.fail("", "the part %q of the query is not a parameter, an equals sign and its value", part)
			continue
		}
		key, err := url.QueryUnescape(k)
		if err != nil {
			c.fail("", "the name of the parameter %q is not percent-encoded: %v", k, err)
			continue
		}
		switch key {
		case "id", "s", "nf", "i", "cr":
		default:
			c.fail(key, "%q is not a parameter of the URL of the QR code: id, s, nf, i and cr only", key)
			continue
		}
		if seen[key] {
			c.fail(key, "the parameter appears twice")
			continue
		}
		seen[key] = true
		val, err := url.QueryUnescape(v)
		if err != nil {
			c.fail(key, "%q is not percent-encoded in UTF-8: %v", v, err)
			continue
		}
		switch key {
		case "id":
			q.ID = val
		case "s":
			q.Series = val
		case "nf":
			q.Number = val
		case "i":
			q.Amount = val
		case "cr":
			if i != len(parts)-1 {
				c.fail(key, "cr is not the last parameter of the URL")
			}
			crcText = val
			prefix := s[:len(s)-len(strings.Join(parts[i:], "&"))-1]
			if crc := CRC8(prefix); crc != val {
				c.fail(key, "%q is not the CRC-8 of the URL that precedes it, %s", val, crc)
			}
		}
	}
	if !seen["cr"] {
		c.fail("cr", "missing: the CRC-8 of the URL is mandatory")
	} else if len(crcText) != 3 || !isDigits(crcText) {
		c.fail("cr", "%q is not three decimal digits", crcText)
	}
	q.check(&c)
	return q, errors.Join(c.errs...)
}

// Check reports the parameters of q that annex V of the orders does not
// admit, as a *FieldError each, joined: a territory that is not one, the
// test environment of Bizkaia, which publishes none, an identifier that
// ParseIdentifier does not accept, a series longer than 20 characters, a
// number missing or longer than 20 characters, a total missing or that
// does not have the form of ImporteSgn12.2Type.
func (q *QR) Check() error {
	var c checker
	q.check(&c)
	return errors.Join(c.errs...)
}

func (q *QR) check(c *checker) {
	switch {
	case !q.Territory.valid():
		c.fail("", "%v is not a territory: Araba, Bizkaia or Gipuzkoa", q.Territory)
	case q.Test && q.Territory.URL(true) == "":
		c.fail("", "%v publishes no URL for tests", q.Territory)
	}
	if q.ID == "" {
		c.fail("id", "missing: the identifier of the invoice is mandatory")
	} else if _, err := ParseIdentifier(q.ID); err != nil {
		c.fail("id", "%v", strings.TrimPrefix(err.Error(), "ticketbai: "))
	}
	if n := utf8.RuneCountInString(q.Series); n > 20 {
		c.fail("s", "%q has %d characters, 20 at most", q.Series, n)
	}
	switch n := utf8.RuneCountInString(q.Number); {
	case strings.Trim(q.Number, " \t\r\n") == "":
		c.fail("nf", "missing: the number of the invoice is mandatory")
	case n > 20:
		c.fail("nf", "%q has %d characters, 20 at most", q.Number, n)
	}
	switch {
	case q.Amount == "":
		c.fail("i", "missing: the total of the invoice is mandatory")
	case !isAmount12_2(q.Amount):
		c.fail("i", "%q is not an amount of ImporteSgn12.2Type: a sign or not, 12 digits at most, a point and 2 decimals at most", q.Amount)
	}
}

// isAmount12_2 reports whether s matches ImporteSgn12.2Type:
// (\+|-)?\d{1,12}(\.\d{0,2})?.
func isAmount12_2(s string) bool {
	if !isDecimal(s, true) {
		return false
	}
	s = strings.TrimLeft(s, "+-")
	whole, frac, _ := strings.Cut(s, ".")
	return len(whole) <= 12 && len(frac) <= 2
}
