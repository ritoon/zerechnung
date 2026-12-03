package ticketbai_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ritoon/zerechnung/ticketbai"
)

// FuzzParse reads any document: what Marshal writes of what Parse read
// reads back the same, but the value of the signature, which Marshal does
// not write, and the version, which it writes 1.2 when empty.
func FuzzParse(f *testing.F) {
	both := sample()
	both.ByOperation = &ticketbai.OperationBreakdown{Goods: &ticketbai.Breakdown{}}
	both.Recipients[0].Other = &ticketbai.OtherID{Type: "02"}
	for _, file := range []ticketbai.File{sample(), cancellation(), &ticketbai.Invoice{}, both} {
		out, err := ticketbai.Marshal(file, nil)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(out)
	}
	f.Add([]byte(`<T:TicketBai xmlns:T="urn:ticketbai:emision"><Factura><DatosFactura><ImporteTotalFactura>+1.</ImporteTotalFactura></DatosFactura></Factura>` +
		`<ds:Signature xmlns:ds="http://www.w3.org/2000/09/xmldsig#"><ds:SignatureValue>a b</ds:SignatureValue></ds:Signature></T:TicketBai>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := ticketbai.Parse(data)
		if file == nil {
			if err == nil {
				t.Fatal("no file and no error")
			}
			return
		}
		_ = file.Check()
		out, err := ticketbai.Marshal(file, &ticketbai.MarshalOptions{Indent: len(data)%2 == 0})
		if err != nil {
			t.Fatal(err)
		}
		again, err := ticketbai.Parse(out)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		switch f := file.(type) {
		case *ticketbai.Invoice:
			f.SignatureValue = ""
			if f.Version == "" {
				f.Version = ticketbai.Version
			}
		case *ticketbai.Cancellation:
			f.SignatureValue = ""
			if f.Version == "" {
				f.Version = ticketbai.Version
			}
		}
		if !reflect.DeepEqual(again, file) {
			t.Fatalf("read back\n%+v\nwant\n%+v\n%s", again, file, out)
		}
	})
}

// FuzzParseQR reads any URL: a URL read without error is written in a URL
// that reads back the same, without error.
func FuzzParseQR(f *testing.F) {
	for _, ex := range qrExamples {
		f.Add(ex.url)
	}
	f.Add("https://tbai.prep.gipuzkoa.eus/qr/?id=TBAI-00000006Y-251019-bt%2BpwP8dc%2FGAF-064&s=A+%26+B&nf=1%2F2026&i=-12.5&cr=001")
	f.Fuzz(func(t *testing.T, s string) {
		q, err := ticketbai.ParseQR(s)
		if q == nil {
			t.Fatal("nil QR")
		}
		if err != nil {
			return
		}
		r, err := ticketbai.ParseQR(q.String())
		if err != nil || *r != *q {
			t.Fatalf("%s read as %+v, written %s, read back %+v, %v", s, q, q, r, err)
		}
	})
}

// FuzzParseIdentifier reads any identifier: an identifier read without
// error is written as it was read, its line breaks removed.
func FuzzParseIdentifier(f *testing.F) {
	f.Add("TBAI-00000006Y-251019-btFpwP8dcLGAF-237")
	f.Add("TBAI-00000006Y-251019-\nbtFpwP8dcLGAF-237")
	f.Fuzz(func(t *testing.T, s string) {
		id, err := ticketbai.ParseIdentifier(s)
		if err != nil {
			return
		}
		if got, want := id.String(), strings.NewReplacer("\r", "", "\n", "").Replace(s); got != want {
			t.Fatalf("read %+v from %q, written %q", id, want, got)
		}
	})
}
