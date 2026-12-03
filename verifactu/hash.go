package verifactu

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Hash returns the hash of input as section 5 of the specification of the
// AEAT computes it: the SHA-256 of its bytes in UTF-8, in hexadecimal, in
// capitals, 64 characters.
func Hash(input string) string {
	sum := sha256.Sum256([]byte(input))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// HashInput returns the string whose hash is the hash of the registration
// record (section 3 a of the specification): IDEmisorFactura,
// NumSerieFactura, FechaExpedicionFactura, TipoFactura, CuotaTotal,
// ImporteTotal, the Huella of RegistroAnterior and FechaHoraHusoGenRegistro,
// in that order, each its name, an equals sign and its value, separated by
// ampersands. The values are those that the XML of the record holds,
// without the spaces at either end; an absent value, such as the hash of the
// previous record of the first record, leaves its name and the equals sign.
// The values that Parse read are written as the record held them, so that
// the hash of a record received is computed on its text: 123.1 and 123.10
// are both valid amounts, and each gives its own hash.
func (a *Alta) HashInput() string {
	var b hashInput
	b.add("IDEmisorFactura", a.ID.Issuer)
	b.add("NumSerieFactura", a.ID.Number)
	b.add("FechaExpedicionFactura", formatDate(a.ID.Date))
	b.add("TipoFactura", a.Type)
	b.add("CuotaTotal", a.read.taxTotal.format(a.TaxTotal))
	b.add("ImporteTotal", a.read.total.format(a.Total))
	b.add("Huella", previousHash(a.Previous))
	b.add("FechaHoraHusoGenRegistro", a.read.generated.format(a.Generated))
	return b.String()
}

// HashInput returns the string whose hash is the hash of the cancellation
// record (section 3 b of the specification): IDEmisorFacturaAnulada,
// NumSerieFacturaAnulada, FechaExpedicionFacturaAnulada, the Huella of
// RegistroAnterior and FechaHoraHusoGenRegistro, as for an Alta.
func (a *Anulacion) HashInput() string {
	var b hashInput
	b.add("IDEmisorFacturaAnulada", a.ID.Issuer)
	b.add("NumSerieFacturaAnulada", a.ID.Number)
	b.add("FechaExpedicionFacturaAnulada", formatDate(a.ID.Date))
	b.add("Huella", previousHash(a.Previous))
	b.add("FechaHoraHusoGenRegistro", a.read.generated.format(a.Generated))
	return b.String()
}

// hashInput builds the input of a hash: name=value pairs separated by
// ampersands, the values trimmed.
type hashInput struct{ strings.Builder }

func (b *hashInput) add(name, value string) {
	if b.Len() > 0 {
		b.WriteByte('&')
	}
	b.WriteString(name)
	b.WriteByte('=')
	b.WriteString(trim(value))
}

// trim removes the white space of XML at either end of s: the characters
// that the Java String.trim of the example of the specification removes
// and that XML admits.
func trim(s string) string { return strings.Trim(s, " \t\r\n") }

func previousHash(l *Link) string {
	if l == nil {
		return ""
	}
	return l.Hash
}

func (a *Alta) link(prev Record)      { a.Previous = linkTo(prev) }
func (a *Anulacion) link(prev Record) { a.Previous = linkTo(prev) }

func (a *Alta) seal()      { a.HashType, a.Hash = HashSHA256, Hash(a.HashInput()) }
func (a *Anulacion) seal() { a.HashType, a.Hash = HashSHA256, Hash(a.HashInput()) }

func linkTo(prev Record) *Link {
	if prev == nil {
		return nil
	}
	id := prev.Invoice()
	return &Link{Issuer: id.Issuer, Number: id.Number, Date: id.Date, Hash: prev.Fingerprint()}
}

// Seal chains records, in the order of their generation, and computes
// their hashes. The first record follows prev, the last record of the chain
// of the system, or starts the chain when prev is nil (PrimerRegistro);
// each other record follows the one before it. Each record gets in
// Encadenamiento the identification of the invoice of the previous record
// and its hash (Orden HAC/1177/2024, article 7, a), then its own hash:
// TipoHuella 01 and the SHA-256 of its HashInput (article 13). The fields
// that enter the hash must be set before: change them afterwards and the
// hash no longer matches.
func Seal(prev Record, records ...Record) error {
	if prev != nil && prev.Fingerprint() == "" {
		return errors.New("verifactu: the previous record has no hash: seal it first")
	}
	for i, r := range records {
		if r == nil {
			return fmt.Errorf("verifactu: record %d is nil", i+1)
		}
	}
	for _, r := range records {
		r.link(prev)
		r.seal()
		prev = r
	}
	return nil
}

// ChainError reports a record of a chain that Verify refuses.
type ChainError struct {
	Index int // index of the record in the records given to Verify, from 0
	Msg   string
}

// Error returns the position of the record, from 1, and what is wrong.
func (e *ChainError) Error() string {
	return fmt.Sprintf("verifactu: record %d: %s", e.Index+1, e.Msg)
}

// Verify checks a chain of records given in the order of their generation,
// as an invoicing system checks the last record before it generates the
// next one (Orden HAC/1177/2024, article 7, i) and as the AEAT checks the
// records it receives. It returns a *ChainError for each fault, joined:
//
//   - a record whose TipoHuella is not 01, or whose Huella is not the
//     SHA-256 of its HashInput in capitals (article 13 and section 5 of the
//     specification; the AEAT accepts such a record "with errors");
//   - a record after the first whose Encadenamiento does not identify the
//     invoice of the record before it, or does not hold its hash (article
//     7, a), or declares the record the first of the chain (article 7, b);
//   - a record generated more than one minute before the record before it
//     (article 7, i, 2.º).
//
// The first record given may follow a record that is not given: its
// Encadenamiento is not checked. Verify does not check the other values of
// the records: Check does.
func Verify(records ...Record) error {
	var errs []error
	fail := func(i int, format string, args ...any) {
		errs = append(errs, &ChainError{Index: i, Msg: fmt.Sprintf(format, args...)})
	}
	for i, r := range records {
		if r == nil {
			fail(i, "nil record")
			continue
		}
		verifyHash(r, func(format string, args ...any) { fail(i, format, args...) })
		if i == 0 || records[i-1] == nil {
			continue
		}
		prev := records[i-1]
		l := r.Chain()
		if l == nil {
			fail(i, "the record declares itself the first of the chain (PrimerRegistro), yet record %d precedes it (Orden HAC/1177/2024, article 7, b)", i)
		} else {
			id := prev.Invoice()
			if trim(l.Issuer) != trim(id.Issuer) || trim(l.Number) != trim(id.Number) || l.Date != id.Date {
				fail(i, "RegistroAnterior identifies the invoice %s %s of %s, not %s %s of %s, the invoice of the previous record (Orden HAC/1177/2024, article 7, a)",
					trim(l.Issuer), trim(l.Number), formatDate(l.Date), trim(id.Issuer), trim(id.Number), formatDate(id.Date))
			}
			if trim(l.Hash) != trim(prev.Fingerprint()) {
				fail(i, "the Huella of RegistroAnterior %q is not %q, the hash of the previous record (Orden HAC/1177/2024, article 7, a)", trim(l.Hash), trim(prev.Fingerprint()))
			}
		}
		if t, p := r.GeneratedAt(), prev.GeneratedAt(); !t.IsZero() && !p.IsZero() && p.Sub(t) > time.Minute {
			fail(i, "the record is generated at %s, more than one minute before the previous record, generated at %s (Orden HAC/1177/2024, article 7, i, 2.º)", formatTime(t), formatTime(p))
		}
	}
	return errors.Join(errs...)
}

// verifyHash checks the hash of r.
func verifyHash(r Record, fail func(format string, args ...any)) {
	var typ string
	switch r := r.(type) {
	case *Alta:
		typ = r.HashType
	case *Anulacion:
		typ = r.HashType
	}
	if trim(typ) != HashSHA256 {
		fail("TipoHuella %q is not 01 (SHA-256), the only algorithm of list L12 of the annex of Orden HAC/1177/2024: the hash is not checked", typ)
		return
	}
	got, want := trim(r.Fingerprint()), Hash(r.HashInput())
	if got != want {
		fail("the Huella %q is not %s, the SHA-256 of %q (Orden HAC/1177/2024, article 13, and section 5 of the specification of the hash)", got, want, r.HashInput())
	}
}
