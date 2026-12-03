package verifactu

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/ritoon/zerechnung/invoice"
	"github.com/ritoon/zerechnung/qrcode"
)

// The texts printed with the QR code (section 3 of the specification of the
// QR code): Heading always precedes it, above; Legend, or ShortLegend,
// follows it, below, on the invoices of a VERI*FACTU system (Orden
// HAC/1177/2024, article 20, 1, b), in letters as large as the rest of the
// invoice at least.
const (
	Heading     = "QR tributario:"
	Legend      = "Factura verificable en la sede electrónica de la AEAT"
	ShortLegend = "VERI*FACTU"
)

// The URLs of the service of verification of the AEAT (cotejo o remisión
// de información por parte del receptor de la factura), section 5 of the
// specification of the QR code.
const (
	urlProduction = "https://www2.agenciatributaria.gob.es/wlpl/TIKE-CONT/"
	urlTest       = "https://prewww2.aeat.es/wlpl/TIKE-CONT/"
	verifiable    = "ValidarQR"            // invoices of a VERI*FACTU system
	notVerifiable = "ValidarQRNoVerifactu" // invoices of another system
)

// QR is the content of the QR code of an invoice (Orden HAC/1177/2024,
// article 21, 2): the URL of the service of verification of the AEAT, with
// the identification and the total of the invoice as its four parameters
// (section 6 of the specification of the QR code).
type QR struct {
	NIF    string          // nif: NIF of the issuer, 9 characters
	Number string          // numserie: series and number of the invoice, 60 printable ASCII characters at most
	Date   invoice.Date    // fecha: issue date, written DD-MM-YYYY
	Amount invoice.Decimal // importe: total of the invoice (ImporteTotal), 12 digits at most before the point and 2 after it

	// NoVeriFactu is set for an invoice issued by a system that is not
	// VERI*FACTU, whose records are not sent to the AEAT (facturas no
	// verificables): the URL is that of the service ValidarQRNoVerifactu
	// instead of ValidarQR (section 5.2).
	NoVeriFactu bool
	// Test is set for the URL of the test environment of the AEAT (Portal
	// de Pruebas Externas, prewww2.aeat.es) instead of production.
	Test bool
}

// QR returns the content of the QR code of the invoice that a registers:
// the NIF of its issuer, its series and number, its issue date and its
// total (ImporteTotal). Set NoVeriFactu or Test on the result for a system
// that is not VERI*FACTU or for the test environment.
func (a *Alta) QR() *QR {
	return &QR{NIF: a.ID.Issuer, Number: a.ID.Number, Date: a.ID.Date, Amount: a.Total}
}

// String returns the URL that the QR code holds: the URL of the service,
// then the parameters nif, numserie, fecha and importe, in that order, their
// values encoded in UTF-8 as java.net.URLEncoder encodes them in the
// example of section 4.1 (12345678&G33 becomes 12345678%26G33, a space a
// plus sign). The amount keeps its decimals: 241.4 stays 241.4, as in the
// examples of section 8. String does not check the values: Check does.
func (q *QR) String() string {
	var b strings.Builder
	if q.Test {
		b.WriteString(urlTest)
	} else {
		b.WriteString(urlProduction)
	}
	if q.NoVeriFactu {
		b.WriteString(notVerifiable)
	} else {
		b.WriteString(verifiable)
	}
	b.WriteString("?nif=")
	b.WriteString(encodeParam(q.NIF))
	b.WriteString("&numserie=")
	b.WriteString(encodeParam(q.Number))
	b.WriteString("&fecha=")
	b.WriteString(encodeParam(formatDate(q.Date)))
	b.WriteString("&importe=")
	b.WriteString(encodeParam(q.Amount.String()))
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
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', isDigit(c), c == '.', c == '-', c == '*', c == '_':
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
// 18004:2015 at error correction level M (Orden HAC/1177/2024, article 21,
// 1). Draw it with the PNG or SVG method of the symbol at 30 × 30 to 40 × 40
// mm, with 2 mm of white around it at least, 6 mm recommended, at the top
// of the first page of the invoice, before its content, Heading above it
// and, for a VERI*FACTU system, Legend or ShortLegend below it (section 3
// of the specification of the QR code). An electronic invoice carries the
// URL itself too, in a field of its own (article 20, 2).
func (q *QR) Symbol() (*qrcode.Symbol, error) {
	if err := q.Check(); err != nil {
		return nil, err
	}
	return qrcode.Encode([]byte(q.String()), qrcode.Options{Level: qrcode.Medium})
}

// ParseQR reads the URL of a QR code and checks it as Check does. It returns
// the values it could read with the error, which joins a *FieldError for
// each fault: a URL that is not that of a service of section 5, a part of
// the query without an equals sign, a parameter that is not one of the four
// of section 6 (idioma and formato are parameters of the service, which the
// URL of the QR code does not hold), a parameter repeated, a value whose
// percent-encoding is broken, a date that is not DD-MM-YYYY (code 2004), an
// amount that is not digits with a point and two decimals at most (2005),
// then the findings of Check.
func ParseQR(s string) (*QR, error) {
	q := new(QR)
	var c qrChecker
	base, query, ok := strings.Cut(s, "?")
	switch base {
	case urlProduction + verifiable:
	case urlProduction + notVerifiable:
		q.NoVeriFactu = true
	case urlTest + verifiable:
		q.Test = true
	case urlTest + notVerifiable:
		q.Test, q.NoVeriFactu = true, true
	default:
		c.fail("", "", "%q is not the URL of a service of verification of the AEAT (section 5): %s or %s, followed by %s or %s",
			base, urlProduction, urlTest, verifiable, notVerifiable)
	}
	if !ok {
		c.fail("", "", "the URL has no parameters: the QR code holds nif, numserie, fecha and importe (section 6)")
	}
	seen := make(map[string]bool)
	for _, part := range strings.Split(query, "&") {
		if part == "" && !ok {
			continue
		}
		k, v, eq := strings.Cut(part, "=")
		if !eq {
			c.fail("", "", "the part %q of the query is not a parameter, an equals sign and its value", part)
			continue
		}
		key, err := url.QueryUnescape(k)
		if err != nil {
			c.fail("", "", "the name of the parameter %q is not percent-encoded: %v", k, err)
			continue
		}
		switch key {
		case "nif", "numserie", "fecha", "importe":
		case "idioma", "formato":
			c.fail(key, "", "%s is a parameter of the service, which the URL of the QR code does not hold: only nif, numserie, fecha and importe (sections 6 and 7)", key)
			continue
		default:
			c.fail(key, "", "%q is not a parameter of the URL of the QR code: only nif, numserie, fecha and importe (section 6)", key)
			continue
		}
		if seen[key] {
			c.fail(key, "", "the parameter appears twice")
			continue
		}
		seen[key] = true
		val, err := url.QueryUnescape(v)
		if err != nil {
			c.lexical(key, "", "%q is not percent-encoded in UTF-8 (section 4): %v", v, err)
			continue
		}
		switch key {
		case "nif":
			q.NIF = val
		case "numserie":
			q.Number = val
		case "fecha":
			d, ok := parseDate(val)
			if !ok {
				c.lexical(key, "2004", "%q is not a date DD-MM-YYYY", val)
				continue
			}
			q.Date = d
		case "importe":
			if !isAmount(val) {
				c.lexical(key, "2005", "%q is not an amount: digits, a point and 2 decimals at most, without thousands separator", val)
				continue
			}
			d, err := invoice.ParseDecimal(val)
			if err != nil {
				c.lexical(key, "2005", "%q is not an amount: %v", val, err)
				continue
			}
			q.Amount = d
		}
	}
	q.check(&c)
	return q, errors.Join(c.errs...)
}

// isAmount reports whether s is an amount of the URL: a minus sign for a
// negative total, digits, and a point followed by one or two digits.
func isAmount(s string) bool {
	s = strings.TrimPrefix(s, "-")
	whole, frac, dot := strings.Cut(s, ".")
	return isDigits(whole) && (!dot || len(frac) >= 1 && len(frac) <= 2 && isDigits(frac))
}

// Check reports the parameters of q that section 6 of the specification of
// the QR code does not admit, as a *FieldError each with the code of the
// error that the service of the AEAT returns (section 10): a parameter
// missing (1001 to 1004), a NIF that is not 9 digits and capital letters
// (2001), a series and number longer than 60 characters (2002) or with
// other characters than the printable ASCII characters, 32 to 126 (2003,
// section 4), a date that is not a day (2004), an amount with more than 2
// decimals (2005) or more than 12 digits before the point (2006). The amount
// may be negative, as ImporteTotal is, for a corrective invoice. Check does
// not check the control character of the NIF.
func (q *QR) Check() error {
	var c qrChecker
	q.check(&c)
	return errors.Join(c.errs...)
}

func (q *QR) check(c *qrChecker) {
	switch {
	case q.NIF == "":
		c.fail("nif", "1001", "missing: the NIF of the issuer is mandatory")
	case len(q.NIF) != 9 || !isNIFChars(q.NIF):
		c.fail("nif", "2001", "%q is not a NIF: 9 digits and capital letters", q.NIF)
	}
	switch n := utf8.RuneCountInString(q.Number); {
	case q.Number == "":
		c.fail("numserie", "1002", "missing: the series and number of the invoice are mandatory")
	case n > 60:
		c.fail("numserie", "2002", "%q has %d characters, 60 at most", q.Number, n)
	default:
		for _, r := range q.Number {
			if r < 32 || r > 126 {
				c.fail("numserie", "2003", "%q holds %q: printable ASCII characters only, 32 to 126 (section 4)", q.Number, r)
				break
			}
		}
	}
	switch {
	case q.Date.IsZero():
		c.fail("fecha", "1003", "missing: the issue date is mandatory")
	case !q.Date.Valid():
		c.fail("fecha", "2004", "%s is not a date", formatDate(q.Date))
	}
	switch d := q.Amount; {
	case !d.IsSet():
		c.fail("importe", "1004", "missing: the total of the invoice is mandatory")
	case d.Scale() > 2:
		c.fail("importe", "2005", "%s has %d decimals, 2 at most", d, d.Scale())
	case integerDigits(d) > 12:
		c.fail("importe", "2006", "%s has %d digits before the point, 12 at most", d, integerDigits(d))
	}
}

func isNIFChars(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) && (s[i] < 'A' || s[i] > 'Z') {
			return false
		}
	}
	return true
}

// qrChecker collects the errors of a QR code, except those of the
// parameters that skip holds, whose error is already recorded.
type qrChecker struct {
	errs []error
	skip map[string]bool
}

func (c *qrChecker) fail(field, code, format string, args ...any) {
	if field != "" && c.skip[field] {
		return
	}
	c.errs = append(c.errs, &FieldError{Field: field, Code: code, Msg: fmt.Sprintf(format, args...)})
}

// lexical records an error of the form of a parameter, which Check then
// does not report again.
func (c *qrChecker) lexical(field, code, format string, args ...any) {
	c.fail(field, code, format, args...)
	if c.skip == nil {
		c.skip = make(map[string]bool)
	}
	c.skip[field] = true
}
